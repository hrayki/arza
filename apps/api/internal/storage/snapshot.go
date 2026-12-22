package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/media"
)

const (
	snapshotPrefix = "snapshots/"
	asidePrefix    = "set-aside/"
	encrypted      = ".age"
)

func isSnapshot(name string) bool {
	return strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".db"+encrypted)
}

func (m *Manager) snapshotsDir() string { return filepath.Join(m.dataDir, "snapshots") }

func (m *Manager) ListSnapshots(ctx context.Context) ([]string, error) {
	var out []string
	if m.Remote() {
		for blob, err := range m.files.List(ctx, snapshotPrefix) {
			if err != nil {
				return nil, err
			}
			if isSnapshot(blob.Key) {
				out = append(out, blob.Key)
			}
		}
	} else {
		entries, err := os.ReadDir(m.snapshotsDir())
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && isSnapshot(e.Name()) {
				out = append(out, filepath.Join(m.snapshotsDir(), e.Name()))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

func (m *Manager) newestByName(ctx context.Context) (string, error) {
	snaps, err := m.ListSnapshots(ctx)
	if err != nil || len(snaps) == 0 {
		return "", err
	}
	return snaps[len(snaps)-1], nil
}

func (m *Manager) Newest(ctx context.Context) (string, error) {
	if err := m.hold.lock(ctx); err != nil {
		return "", err
	}
	held, key := m.hold.held, m.hold.lease.Snapshot
	m.hold.unlock()
	if !held {
		lease, err := m.readLease(ctx)
		if err != nil {
			return "", err
		}
		key = lease.Snapshot
	}
	if key != "" {
		there, err := m.files.Has(ctx, key)
		if err != nil || there {
			return key, err
		}
		slog.Error("the newest snapshot is missing from the bucket, using the one before it", "missing", key)
	}
	return m.newestByName(ctx)
}

func (m *Manager) nextName(ctx context.Context, label string) (string, error) {
	at := time.Now().UTC().Truncate(time.Second)
	if m.Remote() {
		last, err := m.newestByName(ctx)
		if err != nil {
			return "", err
		}
		if t, ok := snapshotTime(last); ok && !at.After(t) {
			at = t.Add(time.Second)
		}
	}
	return at.Format(snapshotTimeLayout) + "-" + label + "-" + m.id[:8] + ".db", nil
}

func (m *Manager) write(ctx context.Context, d *sql.DB, prefix, label string) (string, error) {
	name, err := m.nextName(ctx, label)
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp("", "arza-snap-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	path := filepath.Join(work, "arza.db")
	if err := db.Snapshot(ctx, d, path); err != nil {
		return "", err
	}
	if m.passphrase != "" {
		if err := encryptFile(path, path+encrypted, m.passphrase); err != nil {
			return "", err
		}
		path, name = path+encrypted, name+encrypted
	}
	if m.Remote() {
		return prefix + name, m.bucket.PutFile(ctx, prefix+name, path)
	}
	to := filepath.Join(m.dataDir, filepath.FromSlash(prefix), name)
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return "", err
	}
	if err := datadir.Copy(path, to+".partial"); err != nil {
		return "", errors.Join(err, os.Remove(to+".partial"))
	}
	return to, os.Rename(to+".partial", to)
}

func (m *Manager) WriteSnapshot(ctx context.Context, d *sql.DB, label string) (string, error) {
	return m.write(ctx, d, snapshotPrefix, label)
}

func (m *Manager) KeepLost(ctx context.Context, d *sql.DB) (string, error) {
	return m.write(ctx, d, asidePrefix, "lost")
}

func (m *Manager) Commit(ctx context.Context, d *sql.DB, label string, last bool) error {
	select {
	case <-m.hold.lost:
		return ErrLeaseLost
	default:
	}
	key, err := m.write(ctx, d, snapshotPrefix, label)
	if err != nil {
		return err
	}
	from := m.origin()
	if err := m.remember(origin{Snapshots: append(from.Snapshots, key)}); err != nil {
		return err
	}
	err = m.change(ctx, func(l *Lease) { l.Snapshot, l.Released = key, last })
	if errors.Is(err, ErrLeaseLost) {
		next, unread := m.readLease(ctx)
		switch {
		case unread != nil || next.Snapshot > key || next.Snapshot == key && !last:
			return err
		case next.Snapshot < key:
			return errors.Join(err, m.files.Delete(ctx, key))
		}
		err = nil
	}
	if err != nil {
		return err
	}
	if err := m.remember(origin{Snapshots: []string{key}, Saved: last}); err != nil {
		slog.Warn("couldn't note which snapshot this database was saved as", "err", err)
	}
	if last {
		return nil
	}
	if err := m.pruneSnapshots(ctx, key); err != nil {
		slog.Warn("couldn't delete old snapshots", "err", err)
	}
	return nil
}

type origin struct {
	Snapshots []string `json:"snapshots"`
	Saved     bool     `json:"saved"`
}

func (m *Manager) origin() (o origin) {
	b, err := os.ReadFile(datadir.Origin(m.dataDir))
	if err == nil {
		err = json.Unmarshal(b, &o)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("couldn't read which snapshot this database came from", "err", err)
	}
	return o
}

func (m *Manager) remember(o origin) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return datadir.Write(datadir.Origin(m.dataDir), b)
}

func (m *Manager) changing(from origin) error {
	if !from.Saved {
		return nil
	}
	from.Saved = false
	return m.remember(from)
}

func (m *Manager) hasDB() bool {
	st, err := os.Stat(datadir.DB(m.dataDir))
	return err == nil && st.Size() > 0
}

func (m *Manager) UseNewest(ctx context.Context) (saved bool, err error) {
	from := m.origin()
	if err := m.changing(from); err != nil || !m.Remote() {
		return false, err
	}
	newest, err := m.Newest(ctx)
	if err != nil {
		return false, err
	}
	if newest == "" {
		return false, nil
	}
	if m.hasDB() && slices.Contains(from.Snapshots, newest) {
		return from.Saved, nil
	}
	aside, err := m.Restore(ctx, newest)
	if err != nil {
		return false, fmt.Errorf("restore %s from the bucket: %w", newest, err)
	}
	if aside != "" {
		slog.Warn("the database in the data folder isn't the one the bucket's newest snapshot came from, so this server uses the snapshot and keeps the other file", "snapshot", newest, "kept", aside)
	}
	return true, m.remember(origin{Snapshots: []string{newest}})
}

func (m *Manager) CopyOfNewest(ctx context.Context, path string) (bool, error) {
	newest, err := m.Newest(ctx)
	if err != nil || newest == "" || m.hasDB() && slices.Contains(m.origin().Snapshots, newest) {
		return false, err
	}
	return true, m.fetch(ctx, newest, path)
}

func (m *Manager) Restore(ctx context.Context, keyOrPath string) (aside string, err error) {
	if keyOrPath == "" {
		return "", errors.New("there is no snapshot to restore")
	}
	incoming := datadir.DB(m.dataDir) + ".incoming"
	clear := func() (err error) {
		for _, left := range []string{"", "-wal", "-shm", encrypted} {
			if rm := os.Remove(incoming + left); rm != nil && !errors.Is(rm, os.ErrNotExist) {
				err = errors.Join(err, rm)
			}
		}
		return err
	}
	if err := clear(); err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, clear()) }()
	if err := m.fetch(ctx, keyOrPath, incoming); err != nil {
		return "", err
	}
	if err := m.changing(m.origin()); err != nil {
		return "", err
	}
	aside, err = datadir.SetAside(m.dataDir, time.Now())
	if err != nil {
		return aside, err
	}
	return aside, os.Rename(incoming, datadir.DB(m.dataDir))
}

func (m *Manager) fetch(ctx context.Context, from, to string) error {
	fromBucket := m.Remote() && (strings.HasPrefix(from, snapshotPrefix) || strings.HasPrefix(from, asidePrefix))
	got := to
	if strings.HasSuffix(from, encrypted) {
		if m.passphrase == "" {
			return errors.New("snapshot is encrypted: set ARZA_SNAPSHOT_PASSPHRASE")
		}
		got = to + encrypted
	}
	var err error
	if fromBucket {
		err = m.bucket.GetFile(ctx, from, got)
	} else {
		err = datadir.Copy(from, got)
	}
	if errors.Is(err, media.ErrNotFound) {
		return fmt.Errorf("the bucket has no %s", from)
	}
	if err != nil {
		return err
	}
	if got != to {
		if err := decryptFile(got, to, m.passphrase); err != nil {
			return fmt.Errorf("decrypt snapshot: %w", err)
		}
	} else if !fromBucket {
		err := datadir.Copy(from+"-wal", to+"-wal")
		if err == nil {
			err = db.FoldWAL(ctx, to)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := db.CheckIntegrity(ctx, to); err != nil {
		return fmt.Errorf("%s isn't a whole database: %w", from, err)
	}
	d, err := db.Open(to)
	if err != nil {
		return err
	}
	return errors.Join(d.Close(), db.FoldWAL(ctx, to))
}

func (m *Manager) pruneSnapshots(ctx context.Context, newest string) error {
	snaps, err := m.ListSnapshots(ctx)
	if err != nil {
		return err
	}
	for _, s := range snapshotsToPrune(snaps, time.Now().UTC()) {
		if s != newest {
			err = errors.Join(err, m.files.Delete(ctx, s))
		}
	}
	return err
}

const snapshotTimeLayout = "20060102T150405Z"

func snapshotTime(name string) (time.Time, bool) {
	base := filepath.Base(name)
	if len(base) < len(snapshotTimeLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(snapshotTimeLayout, base[:len(snapshotTimeLayout)])
	return t, err == nil
}

func snapshotsToPrune(sorted []string, now time.Time) []string {
	const keepNewest = 24
	hours := map[string]bool{}
	days := map[string]bool{}
	var prune []string
	for i := len(sorted) - 1; i >= 0; i-- {
		name := sorted[i]
		t, ok := snapshotTime(name)
		if !ok {
			continue
		}
		hour, day, age := t.Format("2006010215"), t.Format("20060102"), now.Sub(t)
		keep := len(sorted)-i <= keepNewest ||
			(age < 48*time.Hour && !hours[hour]) ||
			(age < 30*24*time.Hour && !days[day])
		if !keep {
			prune = append(prune, name)
			continue
		}
		hours[hour] = true
		days[day] = true
	}
	return prune
}

func encryptFile(from, to, passphrase string) error {
	who, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return datadir.Fill(to, func(out io.Writer) error {
		w, err := age.Encrypt(out, who)
		if err != nil {
			return err
		}
		debug.FreeOSMemory()
		if _, err := io.Copy(w, in); err != nil {
			return err
		}
		return w.Close()
	})
}

func decryptFile(from, to, passphrase string) error {
	who, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	r, err := age.Decrypt(in, who)
	if err != nil {
		return err
	}
	debug.FreeOSMemory()
	return datadir.Fill(to, func(out io.Writer) error {
		_, err := io.Copy(out, r)
		return err
	})
}
