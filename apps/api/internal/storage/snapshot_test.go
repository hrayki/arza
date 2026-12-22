package storage_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

type server struct {
	*storage.Manager
	t   *testing.T
	dir string
	db  *sql.DB
}

func start(t *testing.T, dir string, cfg storage.S3Config) *server {
	t.Helper()
	m, err := storage.New(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Acquire(t.Context(), 5*time.Minute, nil); err != nil {
		t.Fatalf("take the bucket: %v", err)
	}
	if _, err := m.UseNewest(t.Context()); err != nil {
		t.Fatalf("use the newest snapshot: %v", err)
	}
	s := &server{Manager: m, t: t, dir: dir}
	s.open()
	return s
}

func (s *server) open() {
	s.t.Helper()
	d, err := db.Open(filepath.Join(s.dir, "arza.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	s.db = d
	s.t.Cleanup(func() { d.Close() })
}

func (s *server) add(title string) {
	s.t.Helper()
	if _, err := s.db.Exec(`INSERT INTO entities (id, type, title, properties, metadata, version, locked, created_at, updated_at)
		VALUES (?, 'note', ?, '{}', '{}', 1, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, title, title); err != nil {
		s.t.Fatal(err)
	}
}

func (s *server) save(last bool) {
	s.t.Helper()
	if err := s.Commit(s.t.Context(), s.db, "auto", last); err != nil {
		s.t.Fatalf("save a snapshot: %v", err)
	}
}

func (s *server) stop() {
	s.t.Helper()
	s.save(true)
	s.db.Close()
}

func (s *server) has(want ...string) {
	s.t.Helper()
	if got := notes(s.t, filepath.Join(s.dir, "arza.db")); !slices.Equal(got, want) {
		s.t.Fatalf("the server has %v, want %v", got, want)
	}
}

func notes(t *testing.T, path string) []string {
	t.Helper()
	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer d.Close()
	rows, err := d.Query(`SELECT title FROM entities WHERE type = 'note' ORDER BY title`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			t.Fatal(err)
		}
		out = append(out, title)
	}
	return out
}

func setAside(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "set-aside", "*", "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAnOldDataFolderNeverOverwritesANewerBucket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		oldDir := t.TempDir()
		first := start(t, oldDir, bucket.Link().Config())
		first.add("both servers")
		first.stop()

		second := start(t, t.TempDir(), bucket.Link().Config())
		second.has("both servers")
		second.add("written elsewhere")
		second.stop()

		back := start(t, oldDir, bucket.Link().Config())
		back.has("both servers", "written elsewhere")
		aside := setAside(t, oldDir)
		if len(aside) != 1 {
			t.Fatalf("the old file isn't kept: %v", aside)
		}
		if got := notes(t, aside[0]); !slices.Equal(got, []string{"both servers"}) {
			t.Fatalf("the file set aside has %v", got)
		}
		back.stop()
	})
}

func TestARestartOnTheSameFolderKeepsWhatWasntSavedYet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		dir := t.TempDir()
		crashed := start(t, dir, bucket.Link().Config())
		crashed.add("saved")
		crashed.save(false)
		crashed.add("only on disk")
		crashed.db.Close()
		if err := crashed.Release(t.Context()); err != nil {
			t.Fatal(err)
		}

		again := start(t, dir, bucket.Link().Config())
		again.has("only on disk", "saved")
		if aside := setAside(t, dir); len(aside) != 0 {
			t.Fatalf("set its own database aside: %v", aside)
		}
		again.stop()
		fresh := start(t, t.TempDir(), bucket.Link().Config())
		fresh.has("only on disk", "saved")
		fresh.stop()
	})
}

func TestWhatWasWrittenWithoutTheBucketIsSavedOnceItIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		dir := t.TempDir()
		s := start(t, dir, bucket.Link().Config())
		s.add("with the bucket")
		s.stop()
		alone := start(t, dir, storage.S3Config{})
		alone.add("without it")
		alone.db.Close()

		m, err := storage.New(dir, bucket.Link().Config())
		if err != nil {
			t.Fatal(err)
		}
		hold(t, m)
		saved, err := m.UseNewest(t.Context())
		if err != nil || saved {
			t.Fatalf("a database that changed without the bucket counts as saved (%v)", err)
		}
		back := &server{Manager: m, t: t, dir: dir}
		back.has("with the bucket", "without it")
		if err := m.Release(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestASnapshotWhoseConfirmationWasLostStillCountsAsThisDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		link := bucket.Link()
		dir := t.TempDir()
		s := start(t, dir, link.Config())
		s.add("saved")
		s.save(false)
		s.add("saved, but the answer got lost")
		bucket.OnRequest(func(r *http.Request) {
			if isLeaseWrite(r) {
				link.Down(true)
			}
		})
		if err := s.Commit(t.Context(), s.db, "auto", true); err == nil {
			t.Fatal("the bucket went away and the snapshot counts as confirmed")
		}
		s.db.Close()
		link.Down(false)
		bucket.OnRequest(func(*http.Request) {})

		again := start(t, dir, bucket.Link().Config())
		again.has("saved", "saved, but the answer got lost")
		if aside := setAside(t, dir); len(aside) != 0 {
			t.Fatalf("set its own database aside: %v", aside)
		}
		again.stop()
		if s.Release(t.Context()) == nil {
			t.Fatal("the first server still thinks it holds the bucket")
		}
	})
}

func TestASnapshotTheNextServerWasGivenStays(t *testing.T) {
	for _, conditions := range []s3test.Writes{s3test.Honoured, s3test.NotSupported} {
		t.Run(fmt.Sprint(conditions), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				bucket.Answer(conditions)
				link := bucket.Link()
				old := start(t, t.TempDir(), link.Config())
				old.add("early")
				old.save(false)
				old.add("just before the handover")
				dir := t.TempDir()
				taken := manager(t, bucket.Link().Config())
				next, err := storage.New(dir, bucket.Link().Config())
				if err != nil {
					t.Fatal(err)
				}
				link.LoseAnswer(func(r *http.Request) bool {
					if !isLeaseWrite(r) || next == nil {
						return false
					}
					taken, next = next, nil
					hold(t, taken)
					return true
				})
				if err := old.Commit(t.Context(), old.db, "shutdown", true); err != nil && !errors.Is(err, storage.ErrLeaseLost) {
					t.Logf("handing over answers %v", err)
				}
				synctest.Sleep(time.Minute)
				if isLost(taken) {
					t.Fatal("the next server lost the bucket it was handed")
				}
				if _, err := taken.UseNewest(t.Context()); err != nil {
					t.Fatal(err)
				}
				got := &server{Manager: taken, t: t, dir: dir}
				got.has("early", "just before the handover")
				if err := taken.Release(t.Context()); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestAnInterruptedRestoreDoesntChangeTheNextOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		s := start(t, t.TempDir(), bucket.Link().Config())
		s.add("in the snapshot")
		s.stop()

		other := &server{t: t, dir: t.TempDir()}
		other.open()
		other.add("from the interrupted restore")
		wal, err := os.ReadFile(filepath.Join(other.dir, "arza.db-wal"))
		if err != nil || len(wal) == 0 {
			t.Fatalf("this test needs a write-ahead log: %v", err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "arza.db.incoming-wal"), wal, 0o600); err != nil {
			t.Fatal(err)
		}
		fresh := start(t, dir, bucket.Link().Config())
		fresh.has("in the snapshot")
		fresh.stop()
	})
}

func TestAServerThatLostTheBucketCantChangeWhatComesNext(t *testing.T) {
	for _, conditions := range []s3test.Writes{s3test.Honoured, s3test.NotSupported} {
		t.Run(fmt.Sprint(conditions), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				bucket.Answer(conditions)
				link := bucket.Link()
				cut := start(t, t.TempDir(), link.Config())
				cut.add("shared")
				cut.save(false)
				link.Down(true)
				cut.add("written while cut off")

				next := start(t, t.TempDir(), bucket.Link().Config())
				next.add("written by the next server")
				next.save(false)
				link.Down(false)

				if err := cut.Commit(t.Context(), cut.db, "auto", false); !errors.Is(err, storage.ErrLeaseLost) {
					t.Fatalf("saving to a bucket another server has answers %v", err)
				}
				if !isLost(cut.Manager) {
					t.Fatal("the server isn't told that it lost the bucket")
				}
				kept, err := cut.KeepLost(t.Context(), cut.db)
				if err != nil {
					t.Fatalf("keep the lost changes: %v", err)
				}
				next.stop()

				third := start(t, t.TempDir(), bucket.Link().Config())
				third.has("shared", "written by the next server")
				third.db.Close()
				if _, err := third.Restore(t.Context(), kept); err != nil {
					t.Fatalf("restore %s: %v", kept, err)
				}
				third.open()
				third.has("shared", "written while cut off")
				third.stop()
			})
		})
	}
}

func TestARestoredOldSnapshotIsWhatAFreshServerStartsWith(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		s := start(t, t.TempDir(), bucket.Link().Config())
		s.add("old")
		s.save(false)
		old := newest(t, bucket)
		s.add("new")
		s.stop()

		tool := start(t, t.TempDir(), bucket.Link().Config())
		tool.db.Close()
		if _, err := tool.Restore(t.Context(), old); err != nil {
			t.Fatal(err)
		}
		tool.open()
		tool.stop()

		fresh := start(t, t.TempDir(), bucket.Link().Config())
		fresh.has("old")
		fresh.stop()
	})
}

func newest(t *testing.T, bucket *s3test.Bucket) string {
	t.Helper()
	keys := slices.DeleteFunc(bucket.Keys(t, "snapshots/"), func(k string) bool { return strings.HasSuffix(k, ".json") })
	return keys[len(keys)-1]
}

func TestAnIncompleteSnapshotChangesNothing(t *testing.T) {
	for _, passphrase := range []string{"", "a passphrase"} {
		t.Run("passphrase "+passphrase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				cfg := bucket.Link().Config()
				cfg.SnapshotPassphrase = passphrase
				s := start(t, t.TempDir(), cfg)
				s.add("a note")
				s.stop()

				bucket.CutGets(filepath.Base(newest(t, bucket)))
				dir := t.TempDir()
				next, err := storage.New(dir, cfg)
				if err != nil {
					t.Fatal(err)
				}
				hold(t, next)
				if _, err := next.UseNewest(t.Context()); err == nil {
					t.Fatal("half a snapshot was taken for a whole one")
				}
				if left, err := filepath.Glob(filepath.Join(dir, "arza.db*")); err != nil || len(left) != 0 {
					t.Fatalf("half a snapshot left %v behind (%v)", left, err)
				}
				bucket.CutGets("")
				if _, err := next.UseNewest(t.Context()); err != nil {
					t.Fatalf("the whole snapshot isn't used once it arrives: %v", err)
				}
				if got := notes(t, filepath.Join(dir, "arza.db")); !slices.Equal(got, []string{"a note"}) {
					t.Fatalf("restored %v", got)
				}
				if err := next.Release(t.Context()); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestRestoringAFile(t *testing.T) {
	src := t.TempDir()
	d, err := db.Open(filepath.Join(src, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &server{t: t, dir: src, db: d}
	s.add("in the file")
	whole := filepath.Join(t.TempDir(), "whole.db")
	if err := db.Snapshot(t.Context(), d, whole); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(src, "arza.db-wal")); err != nil || st.Size() == 0 {
		t.Fatalf("this test needs changes that are only in the write-ahead log: %v", err)
	}
	newer := filepath.Join(t.TempDir(), "newer.db")
	if err := os.WriteFile(newer, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := sql.Open("sqlite", "file:"+newer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Exec(`PRAGMA user_version = 9000`); err != nil {
		t.Fatal(err)
	}
	n.Close()
	cut := filepath.Join(t.TempDir(), "cut.db")
	if err := os.WriteFile(cut, raw[:len(raw)-1], 0o600); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, file string
		want       string
	}{
		{"a snapshot", whole, "in the file"},
		{"a data folder's database with its write-ahead log", filepath.Join(src, "arza.db"), "in the file"},
		{"a file missing its last byte", cut, "before"},
		{"a database from a newer Arza", newer, "before"},
		{"a file that isn't there", filepath.Join(src, "nope.db"), "before"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			m, err := storage.New(dir, storage.S3Config{})
			if err != nil {
				t.Fatal(err)
			}
			here := &server{Manager: m, t: t, dir: dir}
			here.open()
			here.add("before")
			here.db.Close()
			aside, err := m.Restore(context.Background(), c.file)
			if (err == nil) != (c.want == "in the file") {
				t.Fatalf("restoring it answers %v", err)
			}
			here.has(c.want)
			if err != nil {
				return
			}
			if got := notes(t, aside); !slices.Equal(got, []string{"before"}) {
				t.Fatalf("the replaced database, kept as %s, has %v", aside, got)
			}
		})
	}
}
