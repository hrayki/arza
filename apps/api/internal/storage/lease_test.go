package storage_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

func manager(t *testing.T, cfg storage.S3Config) *storage.Manager {
	t.Helper()
	m, err := storage.New(t.TempDir(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func hold(t *testing.T, m *storage.Manager) {
	t.Helper()
	if err := m.Acquire(t.Context(), 0, nil); err != nil {
		t.Fatalf("take the bucket: %v", err)
	}
}

func isLost(m *storage.Manager) bool {
	select {
	case <-m.Lost():
		return true
	default:
		return false
	}
}

func isLeaseWrite(r *http.Request) bool {
	return r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/lease.json")
}

func TestOneOfSeveralServersStartedAtOnceGetsTheBucket(t *testing.T) {
	released := `{"instance_id":"6a1f6f0e-1f3b-4a52-9d43-3f2d6c1f7b10","updated_at":"2026-12-01T10:00:00Z","released":true}`
	for _, c := range []struct {
		name       string
		conditions s3test.Writes
		lease      string
		slowWrite  time.Duration
	}{
		{"an empty bucket", s3test.Honoured, "", 0},
		{"a bucket handed over", s3test.Honoured, released, 0},
		{"the first write takes five seconds to arrive", s3test.Honoured, released, 5 * time.Second},
		{"a bucket that ignores conditions", s3test.Ignored, released, 0},
		{"a bucket that refuses conditions", s3test.NotSupported, released, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				bucket.Answer(c.conditions)
				if c.lease != "" {
					bucket.Put(t, "snapshots/lease.json", []byte(c.lease))
				}
				var writes atomic.Int32
				bucket.OnRequest(func(r *http.Request) {
					if isLeaseWrite(r) && writes.Add(1) == 1 {
						synctest.Sleep(c.slowWrite)
					}
				})
				servers := make([]*storage.Manager, 4)
				got := make([]error, len(servers))
				var all sync.WaitGroup
				for i := range servers {
					servers[i] = manager(t, bucket.Link().Config())
					all.Go(func() { got[i] = servers[i].Acquire(t.Context(), 20*time.Second, nil) })
				}
				all.Wait()
				synctest.Sleep(time.Minute)

				holders := 0
				for i, err := range got {
					switch {
					case err == nil && !isLost(servers[i]):
						holders++
						if err := servers[i].Release(t.Context()); err != nil {
							t.Errorf("the server that got the bucket can't hand it back: %v", err)
						}
					case err == nil:
						t.Error("a server was told it holds the bucket and lost it a moment later")
					case !errors.Is(err, storage.ErrLeaseHeld):
						t.Errorf("a server that didn't get the bucket says %v", err)
					}
				}
				if holders != 1 {
					t.Fatalf("%d of %d servers hold the bucket", holders, len(servers))
				}
			})
		})
	}
}

func TestALeaseIsJudgedByTheBucketsClock(t *testing.T) {
	const holder = `{"instance_id":"6a1f6f0e-1f3b-4a52-9d43-3f2d6c1f7b10","updated_at":"`
	for _, c := range []struct {
		name  string
		clock time.Duration
	}{
		{"the holder's clock is an hour slow", -time.Hour},
		{"the holder's clock is an hour fast", time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				write := func() {
					bucket.Put(t, "snapshots/lease.json", []byte(holder+time.Now().Add(c.clock).UTC().Format(time.RFC3339Nano)+`"}`))
				}
				next := manager(t, bucket.Link().Config())
				write()
				for range 5 {
					if err := next.Acquire(t.Context(), 25*time.Second, nil); !errors.Is(err, storage.ErrLeaseHeld) {
						t.Fatalf("a server took the bucket from one that still renews its lease: %v", err)
					}
					write()
				}
				stopped := time.Now()
				if err := next.Acquire(t.Context(), 3*time.Minute, nil); err != nil {
					t.Fatalf("nobody can take the bucket after its server died: %v", err)
				}
				if waited := time.Since(stopped); waited < storage.LeaseTTL || waited > storage.LeaseTTL+5*time.Second {
					t.Fatalf("took over after %s, want about %s", waited, storage.LeaseTTL)
				}
				if err := next.Release(t.Context()); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestALeaseThatCantBeReadIsNotAFreeBucket(t *testing.T) {
	for name, lease := range map[string]string{
		"cut short":     `{"instance_id":"6a1f6f0e-1f3b-4a52-9d43-3f2d`,
		"empty":         ``,
		"without an id": `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := s3test.New(t)
				bucket.Put(t, "snapshots/lease.json", []byte(lease))
				err := manager(t, bucket.Link().Config()).Acquire(t.Context(), time.Minute, nil)
				if err == nil || !strings.Contains(err.Error(), "snapshots/lease.json") {
					t.Fatalf("starting on it answers %v", err)
				}
				if got := string(bucket.Get(t, "snapshots/lease.json")); got != lease {
					t.Fatalf("the lease was changed to %s", got)
				}
			})
		})
	}
}

func TestAServerStartedWhileTheBucketIsAwayWaitsForIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		bucket.Down(true)
		time.AfterFunc(2*time.Minute, func() { bucket.Down(false) })
		var told []string
		m := manager(t, bucket.Link().Config())
		if err := m.Acquire(t.Context(), 3*time.Minute, func(why error) { told = append(told, why.Error()) }); err != nil {
			t.Fatalf("the bucket is back and the server didn't take it: %v", err)
		}
		if len(told) != 1 || !strings.Contains(told[0], "can't be reached") {
			t.Fatalf("while it waited it said %q, want the reason once", told)
		}
		if err := m.Release(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAKeyThatCantWriteFailsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		bucket.Answer(s3test.ReadOnly)
		began := time.Now()
		err := manager(t, bucket.Link().Config()).Acquire(t.Context(), 3*time.Minute, nil)
		if err == nil || !strings.Contains(err.Error(), "refused this server: Access Denied") {
			t.Fatalf("starting with a key that can't write answers %v", err)
		}
		if waited := time.Since(began); waited > time.Second {
			t.Fatalf("it took %s to say so", waited)
		}
	})
}

func TestAServerStoppedWhileTakingTheBucketDoesntKeepIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		bucket.Answer(s3test.NotSupported)
		stopped, stop := context.WithCancel(t.Context())
		bucket.OnRequest(func(r *http.Request) {
			if isLeaseWrite(r) {
				time.AfterFunc(100*time.Millisecond, stop)
			}
		})
		if err := manager(t, bucket.Link().Config()).Acquire(stopped, time.Minute, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("stopping a server that is taking the bucket answers %v", err)
		}
		next := manager(t, bucket.Link().Config())
		hold(t, next)
		if err := next.Release(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}
