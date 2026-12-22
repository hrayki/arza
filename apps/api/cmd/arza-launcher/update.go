package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

const (
	pendingRecord = "pending.json"
	beforeUpdate  = "before-update"

	maxBinary      = 256 << 20
	previousEnd    = 2 * time.Second
	folderWithin   = 30 * time.Second
	noteWithin     = 30 * time.Second
	cleanWithin    = 10 * time.Second
	downloadWithin = 5 * time.Minute
	trialWithin    = 2 * time.Minute
	startWithin    = 5 * time.Minute
)

var errNotUndone = errors.New("the database from before the update isn't back yet, so the next start tries that again")

func (l *launcher) setStatus(st updater.Status) {
	if err := updater.WriteStatus(l.cfg.DataDir, st); err != nil {
		say("note how the update went: %v", err)
	}
}

func (l *launcher) takeFolder(ctx context.Context, patience time.Duration) (*datadir.Lock, error) {
	giveUp := time.Now().Add(patience)
	for {
		lock, err := datadir.Take(l.cfg.DataDir, datadir.Starting)
		if err == nil || !errors.Is(err, datadir.ErrInUse) {
			return lock, err
		}
		if time.Now().After(giveUp) || ctx.Err() != nil {
			return nil, fmt.Errorf("another arza is using %s: %w", l.cfg.DataDir, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (l *launcher) update(ctx context.Context) (*process, error) {
	lock, err := l.takeFolder(ctx, folderWithin)
	var server *process
	var version string
	if err == nil {
		server, version, err = l.tryUpdate(ctx, lock)
		if !errors.Is(err, errNotUndone) {
			l.clean()
		}
		if err := lock.Release(); err != nil {
			say("let go of %s: %v", l.cfg.DataDir, err)
		}
	}
	if err != nil {
		if ctx.Err() != nil && !errors.Is(err, errNotUndone) {
			err = errors.New("Arza was stopped during the update, so the version and database from before it stay")
		}
		l.setStatus(updater.Status{Status: updater.Failed, Version: version, Error: err.Error()})
		return nil, err
	}
	say("updated to %s", version)
	return server, nil
}

func (l *launcher) tryUpdate(ctx context.Context, lock *datadir.Lock) (server *process, version string, err error) {
	if l.keys == nil {
		return nil, "", errors.New("this image has no release keys, so it can't update itself")
	}
	rel, err := updater.Latest(ctx, l.cfg.ReleasesURL, "arza-launcher")
	if err != nil {
		return nil, "", fmt.Errorf("the latest release couldn't be looked up: %w", plain(err))
	}
	if rel == nil {
		return nil, "", errors.New("there is no published release")
	}
	old := l.active(ctx)
	if running := binaryVersion(ctx, old); !updater.Newer(rel.Version, running) {
		return nil, rel.Version, fmt.Errorf("the latest release, %s, is not newer than the running %s", rel.Version, running)
	}
	b, err := l.download(ctx, rel)
	if err != nil {
		return nil, rel.Version, err
	}
	server, err = l.replace(ctx, old, b, lock)
	return server, rel.Version, err
}

func (l *launcher) replace(ctx context.Context, old string, b storage.Binary, lock *datadir.Lock) (*process, error) {
	if err := l.trial(ctx, old, b); err != nil {
		return nil, fmt.Errorf("%s failed its test on a copy of the database (%w), so nothing was changed", b.Version, err)
	}
	if err := datadir.Keep(l.cfg.DataDir, l.at(beforeUpdate)); err != nil {
		return nil, fmt.Errorf("the database couldn't be copied before the update (%w), so nothing was changed", err)
	}
	var uploaded storage.Binary
	if l.bucket != nil {
		var err error
		if uploaded, err = l.bucket.UploadBinary(ctx, binaryName(), b, l.at(b.File)); err != nil {
			return nil, fmt.Errorf("%s couldn't be stored in the bucket (%w), so nothing was changed", b.Version, plain(err))
		}
	}
	if err := l.writeRecord(pendingRecord, b); err != nil {
		l.dropUnused(ctx, &uploaded)
		return nil, fmt.Errorf("the update couldn't be noted (%w), so nothing was changed", err)
	}
	server, goAhead, err := l.firstStart(ctx, b, lock)
	var before *storage.Binary
	if err != nil {
		err = fmt.Errorf("%s didn't start (%w)", b.Version, err)
	} else if before, err = l.commit(ctx, server, b.Version, uploaded); err != nil {
		err = fmt.Errorf("%s couldn't be installed (%w)", b.Version, err)
		server.stop()
	}
	if err != nil {
		say("%v", err)
		if notUndone := l.undo(); notUndone != nil {
			return nil, fmt.Errorf("%w, and %w", err, notUndone)
		}
		l.dropUnused(ctx, &uploaded)
		return nil, fmt.Errorf("%w, so the version and database from before it are back", err)
	}
	if err := goAhead(); err != nil {
		say("tell %s that it is installed: %v", b.Version, err)
	}
	l.dropUnused(ctx, before)
	return server, nil
}

func (l *launcher) commit(ctx context.Context, server *process, version string, uploaded storage.Binary) (before *storage.Binary, err error) {
	if l.bucket == nil {
		return nil, l.finish(server, version)
	}
	noting, cancel := context.WithTimeout(ctx, noteWithin)
	defer cancel()
	if before, err = l.bucket.KeptBinary(noting, binaryName()); err != nil {
		return nil, fmt.Errorf("the bucket can't be read: %w", plain(err))
	}
	if err = l.bucket.KeepBinary(noting, binaryName(), &uploaded); err != nil {
		err = fmt.Errorf("the bucket didn't take the note about it: %w", plain(err))
	} else if err = l.finish(server, version); err == nil {
		return before, nil
	}
	cleaning, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanWithin)
	defer cancel()
	if kept := l.bucket.KeepBinary(cleaning, binaryName(), before); kept != nil {
		say("the bucket may still name %s, so a fresh disk may run it: %v", version, kept)
	}
	return before, err
}

func (l *launcher) finish(server *process, version string) error {
	select {
	case <-server.done:
		return errStopped(server.code)
	default:
	}
	l.setStatus(updater.Status{Status: updater.Updated, Version: version})
	return os.Rename(l.at(pendingRecord), l.at(installedRecord))
}

func (l *launcher) dropUnused(ctx context.Context, b *storage.Binary) {
	if l.bucket == nil || b == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanWithin)
	defer cancel()
	used, err := l.bucket.KeptBinary(ctx, binaryName())
	if err == nil && (used == nil || used.File != b.File) {
		err = l.bucket.DropBinary(ctx, *b)
	}
	if err != nil {
		say("delete %s from the bucket: %v", b.Version, err)
	}
}

func (l *launcher) undo() error {
	err := datadir.PutBack(l.cfg.DataDir, l.at(beforeUpdate))
	if err == nil {
		err = os.Remove(l.at(pendingRecord))
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errNotUndone, err)
	}
	return nil
}

func (l *launcher) settle(ctx context.Context, patience time.Duration) error {
	lock, err := l.takeFolder(ctx, patience)
	if err != nil {
		return err
	}
	defer func() {
		if err := lock.Release(); err != nil {
			say("let go of %s: %v", l.cfg.DataDir, err)
		}
	}()
	last, err := updater.ReadStatus(l.cfg.DataDir)
	if err != nil {
		say("read how the last update went: %v", err)
	}
	_, err = os.Stat(l.at(pendingRecord))
	switch {
	case err == nil:
		pending, err := l.readRecord(pendingRecord)
		if err != nil {
			say("read which update was interrupted: %v", err)
			pending = &storage.Binary{}
		}
		say("the update to %s was interrupted, so the version and database from before it come back", pending.Version)
		if err := l.undo(); err != nil {
			return err
		}
		l.setStatus(updater.Status{Status: updater.Failed, Version: pending.Version, Error: "it was interrupted, so the version and database from before it are back"})
	case !errors.Is(err, os.ErrNotExist):
		return err
	case last != nil && last.Status == updater.Updating:
		l.setStatus(updater.Status{Status: updater.Failed, Version: last.Version, Error: "it was interrupted, so nothing was changed"})
	}
	l.clean()
	l.matchBucket(ctx)
	return nil
}

func (l *launcher) download(ctx context.Context, rel *updater.Release) (storage.Binary, error) {
	b := storage.Binary{Version: rel.Version, File: "arza-" + rel.Version}
	ctx, cancel := context.WithTimeout(ctx, downloadWithin)
	defer cancel()
	if err := os.MkdirAll(l.at(""), 0o700); err != nil {
		return b, err
	}
	name, partial := binaryName(), l.at(b.File)+".partial"
	defer os.Remove(partial)
	for _, part := range []struct {
		name string
		into *[]byte
	}{{name + ed25519SigSuffix, &b.Ed25519}, {name + mldsaSigSuffix, &b.MLDSA}, {name, nil}} {
		if err := downloadAsset(ctx, rel, part.name, partial); err != nil {
			return b, err
		}
		if part.into != nil {
			var err error
			if *part.into, err = os.ReadFile(partial); err != nil {
				return b, err
			}
		}
	}
	if err := l.accept(partial, b); err != nil {
		return b, fmt.Errorf("%s wasn't installed: %w", rel.Version, err)
	}
	if got := binaryVersion(ctx, l.at(b.File)); !updater.Same(got, rel.Version) {
		return b, errors.Join(fmt.Errorf("release %s holds a binary that says it is %q", rel.Version, got), os.Remove(l.at(b.File)))
	}
	return b, nil
}

func downloadAsset(ctx context.Context, rel *updater.Release, name, path string) error {
	var asset updater.Asset
	for _, a := range rel.Assets {
		if a.Name == name {
			asset = a
		}
	}
	if asset.URL == "" {
		return fmt.Errorf("release %s has no %s", rel.Version, name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "arza-launcher")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s couldn't be downloaded: %w", name, plain(err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s couldn't be downloaded: %s answered %s", name, req.URL.Host, res.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, maxBinary+1))
	if closed := f.Close(); closed != nil {
		return closed
	}
	want := max(asset.Size, res.ContentLength)
	switch {
	case n > maxBinary:
		return fmt.Errorf("%s is larger than %d MB, so it can't be right", name, maxBinary>>20)
	case want > 0 && n < want:
		return fmt.Errorf("the download of %s stopped after %d of %d bytes", name, n, want)
	case err != nil:
		return fmt.Errorf("the download of %s stopped after %d bytes: %w", name, n, plain(err))
	}
	return nil
}

func (l *launcher) trial(ctx context.Context, old string, b storage.Binary) error {
	dir, err := os.MkdirTemp("", "arza-trial-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			say("clean up after the test: %v", err)
		}
	}()
	if _, err := output(ctx, old, "snapshot", datadir.DB(dir)); err != nil {
		return fmt.Errorf("the copy couldn't be made: %w", err)
	}
	settings := filepath.Join(dir, "settings.env")
	if err := os.WriteFile(settings, nil, 0o600); err != nil {
		return err
	}
	addr, err := freeAddress()
	if err != nil {
		return err
	}
	env := append(withoutBucket(l.env()), "ARZA_DATA_DIR="+dir, "ARZA_ADDR="+addr, "ARZA_ENV_FILE="+settings, "ARZA_PUSH_RELAY=off")
	var heard tail
	candidate, err := start(ctx, l.at(b.File), []string{"serve"}, env, &heard)
	if err != nil {
		return err
	}
	err = l.waitHealthy(ctx, candidate, addr, b.Version, trialWithin)
	code := candidate.stop()
	if err == nil && code != 0 {
		err = errStopped(code)
	}
	return because(err, heard)
}

func (l *launcher) firstStart(ctx context.Context, b storage.Binary, lock *datadir.Lock) (server *process, goAhead func() error, err error) {
	say("first start of %s", b.Version)
	var heard tail
	server, err = startWith(ctx, l.at(b.File), []string{"serve"}, append(l.env(), updater.FirstStart+"=1"), io.MultiWriter(os.Stderr, &heard),
		func(cmd *exec.Cmd) error {
			lock.HandTo(cmd)
			in, err := cmd.StdinPipe()
			goAhead = func() error { return updater.GoAhead(in) }
			return err
		})
	if err != nil {
		return nil, nil, err
	}
	if err := l.waitHealthy(ctx, server, l.cfg.Addr, b.Version, startWithin); err != nil {
		server.stop()
		return nil, nil, because(err, heard)
	}
	return server, goAhead, nil
}

type errStopped int

func (code errStopped) Error() string { return fmt.Sprintf("it stopped with code %d", int(code)) }

func because(err error, heard tail) error {
	var stopped errStopped
	if why := lastWords(heard.kept); why != "" && errors.As(err, &stopped) {
		return errors.New(why)
	}
	return err
}

func withoutBucket(env []string) []string {
	var out []string
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); name != "PORT" && name != "ARZA_SNAPSHOT_PASSPHRASE" && !strings.HasPrefix(name, "ARZA_S3_") {
			out = append(out, kv)
		}
	}
	return out
}

func freeAddress() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	return listener.Addr().String(), listener.Close()
}

func (l *launcher) waitHealthy(ctx context.Context, server *process, addr, version string, limit time.Duration) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-server.done:
			return errStopped(server.code)
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("it didn't answer within %s", limit)
			}
			return errors.New("Arza was stopped before it answered")
		case <-tick.C:
			if healthy(ctx, "http://"+net.JoinHostPort(host, port)+"/healthz", version) {
				return nil
			}
		}
	}
}

func healthy(ctx context.Context, url, version string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var said updater.Health
	return json.NewDecoder(res.Body).Decode(&said) == nil && said.Started(version)
}

func plain(err error) error {
	var request *url.Error
	if !errors.As(err, &request) {
		return err
	}
	where := request.URL
	if u, bad := url.Parse(request.URL); bad == nil && u.Host != "" {
		where = u.Host
	}
	if request.Timeout() {
		return fmt.Errorf("%s took too long to answer", where)
	}
	return fmt.Errorf("couldn't reach %s: %w", where, request.Err)
}
