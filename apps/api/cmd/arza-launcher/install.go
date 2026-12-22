package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

func binaryName() string { return fmt.Sprintf("arza-%s-%s", runtime.GOOS, runtime.GOARCH) }

func (l *launcher) at(name string) string { return filepath.Join(l.cfg.DataDir, "bin", name) }

const installedRecord = "installed.json"

func binaryVersion(ctx context.Context, bin string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		say("ask %s for its version: %v", bin, err)
	}
	return strings.TrimSpace(string(out))
}

func (l *launcher) readRecord(name string) (*storage.Binary, error) {
	raw, err := os.ReadFile(l.at(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b storage.Binary
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("%s: %w", l.at(name), err)
	}
	return &b, nil
}

func (l *launcher) writeRecord(name string, b storage.Binary) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return datadir.Write(l.at(name), raw)
}

func (l *launcher) installedByV050() (*storage.Binary, error) {
	b := &storage.Binary{File: "arza"}
	if _, err := os.Stat(l.at(b.File)); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	sigs, err := readSignatures(l.at(b.File))
	b.Ed25519, b.MLDSA = sigs.Ed25519, sigs.MLDSA
	return b, err
}

func (l *launcher) installed() (*storage.Binary, error) {
	b, err := l.readRecord(installedRecord)
	if b == nil && err == nil {
		b, err = l.installedByV050()
	}
	if b == nil || err != nil {
		return nil, err
	}
	return b, verifyFile(l.keys, l.at(b.File), signaturesOf(*b))
}

func signaturesOf(b storage.Binary) Signatures { return Signatures{Ed25519: b.Ed25519, MLDSA: b.MLDSA} }

func (l *launcher) active(ctx context.Context) string {
	b, err := l.installed()
	if err != nil {
		if why := err.Error(); why != l.said {
			l.said = why
			say("not running the installed update: %v", err)
		}
		return imageBinary
	}
	if b == nil {
		return imageBinary
	}
	bin := l.at(b.File)
	if _, err := os.Stat(imageBinary); err == nil && !updater.Newer(binaryVersion(ctx, bin), binaryVersion(ctx, imageBinary)) {
		return imageBinary
	}
	return bin
}

func (l *launcher) install(b storage.Binary) error {
	if err := l.writeRecord(installedRecord, b); err != nil {
		return err
	}
	return l.keepOnly(installedRecord, b.File)
}

func (l *launcher) clean() {
	keep := []string{"arza", "arza" + ed25519SigSuffix, "arza" + mldsaSigSuffix}
	b, err := l.readRecord(installedRecord)
	if b != nil {
		keep = []string{installedRecord, b.File}
	}
	if err == nil {
		err = l.keepOnly(keep...)
	}
	if err != nil {
		say("clean up after an update: %v", err)
	}
}

func (l *launcher) keepOnly(names ...string) error {
	entries, err := os.ReadDir(l.at(""))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		if !slices.Contains(names, e.Name()) {
			err = errors.Join(err, os.RemoveAll(l.at(e.Name())))
		}
	}
	return err
}

func (l *launcher) matchBucket(ctx context.Context) {
	if l.bucket == nil || l.keys == nil {
		return
	}
	reading, cancel := context.WithTimeout(ctx, noteWithin)
	defer cancel()
	kept, err := l.bucket.KeptBinary(reading, binaryName())
	if err != nil {
		say("couldn't read which update the bucket keeps: %v", err)
		return
	}
	bin := l.active(ctx)
	running := binaryVersion(ctx, bin)
	switch {
	case kept != nil && updater.Newer(kept.Version, running):
		if err := l.fetch(ctx, *kept); err != nil {
			say("not running %s, the update kept in the bucket: %v", kept.Version, err)
			return
		}
		say("using arza %s from the storage bucket (this was %s)", kept.Version, running)
		if last, err := updater.ReadStatus(l.cfg.DataDir); err == nil && last != nil && last.Version == kept.Version {
			l.setStatus(updater.Status{Status: updater.Updated, Version: kept.Version})
		}
	case bin != imageBinary && (kept == nil || updater.Newer(running, kept.Version)):
		if err := l.share(ctx, running); err != nil {
			say("couldn't store arza %s in the bucket, so a fresh disk may run an older one: %v", running, err)
			return
		}
		l.dropUnused(ctx, kept)
	}
}

func (l *launcher) share(ctx context.Context, version string) error {
	b, err := l.installed()
	if err != nil {
		return err
	}
	local := l.at(b.File)
	b.Version = "v" + strings.TrimPrefix(version, "v")
	uploaded, err := l.bucket.UploadBinary(ctx, binaryName(), *b, local)
	if err != nil {
		return err
	}
	return l.bucket.KeepBinary(ctx, binaryName(), &uploaded)
}

func (l *launcher) fetch(ctx context.Context, kept storage.Binary) error {
	if err := os.MkdirAll(l.at(""), 0o700); err != nil {
		return err
	}
	local := kept
	local.File = "arza-" + kept.Version
	partial := l.at(local.File) + ".partial"
	if err := l.bucket.FetchBinary(ctx, kept, partial); err != nil {
		return err
	}
	if err := l.accept(partial, local); err != nil {
		return err
	}
	return l.install(local)
}

func (l *launcher) accept(partial string, b storage.Binary) error {
	err := verifyFile(l.keys, partial, signaturesOf(b))
	if err == nil {
		err = os.Chmod(partial, 0o700)
	}
	if err == nil {
		err = os.Rename(partial, l.at(b.File))
	}
	if err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	return nil
}
