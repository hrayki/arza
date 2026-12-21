package storage

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/media"
)

func testManager(t *testing.T, bucket media.Store, id string) *Manager {
	t.Helper()
	return &Manager{dataDir: t.TempDir(), files: bucket, remote: true, id: id, poll: 10 * time.Millisecond, ttl: time.Minute}
}

type watchedBucket struct {
	media.Store
	reads chan struct{}
}

func (b watchedBucket) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	select {
	case b.reads <- struct{}{}:
	default:
	}
	return b.Store.Get(ctx, key)
}

func countNotes(t *testing.T, path string) int {
	t.Helper()
	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer d.Close()
	var n int
	if err := d.QueryRow(`SELECT count(*) FROM entities WHERE type = 'note'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestNextServerWaitsForFinalSnapshot(t *testing.T) {
	ctx := context.Background()
	bucket := media.Dir(t.TempDir())
	old := testManager(t, bucket, "old")
	reads := make(chan struct{}, 1)
	next := testManager(t, watchedBucket{bucket, reads}, "next")

	if err := old.AcquireLease(ctx, time.Second, nil); err != nil {
		t.Fatalf("old acquire: %v", err)
	}
	oldDB, err := db.Open(filepath.Join(old.dataDir, "arza.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer oldDB.Close()
	add := func(id string) {
		if _, err := oldDB.Exec(`INSERT INTO entities (id, type, title, properties, metadata, version, locked, created_at, updated_at)
			VALUES (?, 'note', 'n', '{}', '{}', 1, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, id); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	add("a")
	if _, err := old.WriteSnapshot(ctx, oldDB, "auto"); err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	acquired := make(chan error, 1)
	waited := make(chan struct{}, 1)
	go func() {
		acquired <- next.AcquireLease(ctx, 5*time.Second, func(Lease) { waited <- struct{}{} })
	}()
	select {
	case <-waited:
	case err := <-acquired:
		t.Fatalf("next server took the bucket while the old one still held it: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("next server neither waited nor acquired")
	}

	add("b")
	for range 4 {
		select {
		case <-reads:
		case err := <-acquired:
			t.Fatalf("next server acquired before the old one let go: %v", err)
		}
	}
	if _, err := old.WriteSnapshot(ctx, oldDB, "shutdown"); err != nil {
		t.Fatalf("final snapshot: %v", err)
	}
	if err := old.ReleaseLease(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := <-acquired; err != nil {
		t.Fatalf("next acquire: %v", err)
	}

	dst := filepath.Join(next.dataDir, "arza.db")
	if ok, err := next.RestoreLatestRemote(ctx, dst); err != nil || !ok {
		t.Fatalf("restore: ok=%v err=%v", ok, err)
	}
	if n := countNotes(t, dst); n != 2 {
		t.Fatalf("next server restored %d notes, want the 2 written before the handover", n)
	}
	if err := old.TouchLease(ctx); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("old server should see it lost the bucket, got %v", err)
	}
}

func TestCrashedServerLeaseGoesStale(t *testing.T) {
	ctx := context.Background()
	bucket := media.Dir(t.TempDir())
	crashed := testManager(t, bucket, "crashed")
	crashed.ttl = 100 * time.Millisecond
	next := testManager(t, bucket, "next")
	next.ttl = 100 * time.Millisecond

	if err := crashed.AcquireLease(ctx, time.Second, nil); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := next.AcquireLease(ctx, 2*time.Second, nil); err != nil {
		t.Fatalf("next should take over a stale lease: %v", err)
	}
	if err := crashed.TouchLease(ctx); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("crashed server coming back should see it lost the bucket, got %v", err)
	}
}

func TestSecondServerGivesUpWhileFirstIsAlive(t *testing.T) {
	ctx := context.Background()
	bucket := media.Dir(t.TempDir())
	first := testManager(t, bucket, "first")
	second := testManager(t, bucket, "second")
	if err := first.AcquireLease(ctx, time.Second, nil); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := second.AcquireLease(ctx, 100*time.Millisecond, nil); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("second server should refuse to start, got %v", err)
	}
	if err := first.TouchLease(ctx); err != nil {
		t.Fatalf("first server should still own the bucket: %v", err)
	}
}

func TestSnapshotRetention(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var names []string
	for ts := now.Add(-40 * 24 * time.Hour); !ts.After(now); ts = ts.Add(10 * time.Minute) {
		names = append(names, snapshotPrefix+ts.Format("20060102T150405Z")+"-auto.db")
	}
	pruned := map[string]bool{}
	for _, p := range snapshotsToPrune(names, now) {
		pruned[p] = true
	}
	var kept []time.Time
	for _, n := range names {
		if !pruned[n] {
			ts, _ := snapshotTime(n)
			kept = append(kept, ts)
		}
	}
	for _, n := range names[len(names)-24:] {
		if pruned[n] {
			t.Fatalf("newest snapshot %s was pruned", n)
		}
	}
	hours := map[string]bool{}
	days := map[string]bool{}
	for _, ts := range kept {
		hours[ts.Format("2006010215")] = true
		days[ts.Format("20060102")] = true
		if now.Sub(ts) > 30*24*time.Hour {
			t.Fatalf("kept a snapshot older than 30 days: %s", ts)
		}
	}
	for h := now.Add(-47 * time.Hour); h.Before(now); h = h.Add(time.Hour) {
		if !hours[h.Format("2006010215")] {
			t.Fatalf("no snapshot kept for hour %s", h.Format("2006-01-02 15h"))
		}
	}
	for d := now.Add(-29 * 24 * time.Hour); d.Before(now); d = d.Add(24 * time.Hour) {
		if !days[d.Format("20060102")] {
			t.Fatalf("no snapshot kept for day %s", d.Format("2006-01-02"))
		}
	}
	if len(kept) > 24+48+30 {
		t.Fatalf("kept %d snapshots, expected at most %d", len(kept), 24+48+30)
	}
}
