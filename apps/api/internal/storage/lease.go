package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hrayki/arza/apps/api/internal/media"
)

const (
	leaseKey = "snapshots/lease.json"
	probeKey = "snapshots/conditions.json"

	LeaseTTL     = 90 * time.Second
	renewEvery   = 30 * time.Second
	renewAgain   = 5 * time.Second
	pollEvery    = 2 * time.Second
	settle       = time.Second
	leaseRequest = 20 * time.Second
)

var (
	ErrLeaseHeld = errors.New("another server is using this bucket")
	ErrLeaseLost = errors.New("another server took over this bucket")

	errLeaseChanged = errors.New("the lease changed")
)

type Lease struct {
	InstanceID string    `json:"instance_id"`
	UpdatedAt  time.Time `json:"updated_at"`
	Released   bool      `json:"released,omitempty"`
	Snapshot   string    `json:"snapshot,omitempty"`
}

type storedLease struct {
	Lease
	tag  string
	idle time.Duration
}

func (l storedLease) free() bool { return l.tag == "" || l.Released || l.idle >= LeaseTTL }

type hold struct {
	turn         chan struct{}
	lease        storedLease
	held         bool
	checksWrites bool
	stopRenewing func()
	lost         chan struct{}
}

func newHold() hold { return hold{turn: make(chan struct{}, 1), lost: make(chan struct{})} }

func (h *hold) lock(ctx context.Context) error {
	select {
	case h.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *hold) unlock() { <-h.turn }

func (m *Manager) Lost() <-chan struct{} { return m.hold.lost }

func (m *Manager) readLease(ctx context.Context) (storedLease, error) {
	ctx, cancel := context.WithTimeout(ctx, leaseRequest)
	defer cancel()
	got, err := m.bucket.GetStamped(ctx, leaseKey)
	if errors.Is(err, media.ErrNotFound) {
		return storedLease{}, nil
	}
	if err != nil {
		return storedLease{}, err
	}
	out := storedLease{tag: got.Tag, idle: got.Age}
	if err := json.Unmarshal(got.Data, &out.Lease); err != nil || out.InstanceID == "" {
		return storedLease{}, errUnreadableLease
	}
	return out, nil
}

var errUnreadableLease = fmt.Errorf("%s in the bucket doesn't say which server holds it. Make sure no other server uses this bucket, then delete that file", leaseKey)

func (m *Manager) writeLease(ctx context.Context, was storedLease, next Lease) (storedLease, error) {
	next.InstanceID, next.UpdatedAt = m.id, time.Now().UTC()
	data, err := json.Marshal(next)
	if err != nil {
		return storedLease{}, err
	}
	if m.hold.checksWrites {
		tag, err := m.putIf(ctx, leaseKey, data, was.tag)
		if err == nil {
			return storedLease{Lease: next, tag: tag}, nil
		}
		if !errors.Is(err, media.ErrConditionFailed) {
			return storedLease{}, err
		}
	} else {
		now, err := m.readLease(ctx)
		if err != nil {
			return storedLease{}, err
		}
		if now.tag != was.tag {
			return now, errLeaseChanged
		}
		if err := m.bucket.PutOnce(ctx, leaseKey, data); err != nil {
			return storedLease{}, err
		}
		if was.InstanceID != m.id {
			if err := sleep(ctx, settle); err != nil {
				return storedLease{}, err
			}
		}
	}
	now, err := m.readLease(ctx)
	if err != nil {
		return storedLease{}, err
	}
	if now.InstanceID == m.id && now.UpdatedAt.Equal(next.UpdatedAt) {
		return now, nil
	}
	return now, errLeaseChanged
}

func (m *Manager) putIf(ctx context.Context, key string, data []byte, tag string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, leaseRequest)
	defer cancel()
	return m.bucket.PutIf(ctx, key, data, tag)
}

func (m *Manager) learnConditions(ctx context.Context) error {
	for range 2 {
		_, err := m.putIf(ctx, probeKey, []byte("{}"), "")
		if errors.Is(err, media.ErrConditionFailed) {
			_, err = m.putIf(ctx, probeKey, []byte("{}"), "00000000000000000000000000000000")
			m.hold.checksWrites = errors.Is(err, media.ErrConditionFailed)
			if m.hold.checksWrites || err == nil {
				break
			}
		}
		if err != nil {
			if !media.Unsupported(err) {
				return err
			}
			slog.Debug("the bucket refused a conditional write", "err", err)
			break
		}
	}
	if !m.hold.checksWrites {
		slog.Warn("this bucket doesn't support conditional writes (If-Match and If-None-Match), so two servers started in the same second could both use it. Start only one at a time")
	}
	return nil
}

func (m *Manager) Acquire(ctx context.Context, wait time.Duration, waiting func(why error)) error {
	if !m.Remote() {
		return nil
	}
	err := m.acquire(ctx, wait, waiting)
	if err != nil {
		m.letGoOfUnfinishedTake()
	}
	return err
}

func (m *Manager) letGoOfUnfinishedTake() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if lease, err := m.readLease(ctx); err == nil && lease.InstanceID == m.id {
		if _, err := m.writeLease(ctx, lease, Lease{Snapshot: lease.Snapshot, Released: true}); err != nil {
			slog.Warn("couldn't hand the storage bucket back; the next server waits until this lease is "+LeaseTTL.String()+" old", "err", err)
		}
	}
}

func (m *Manager) acquire(ctx context.Context, wait time.Duration, waiting func(why error)) error {
	began := time.Now()
	var seen string
	var since time.Time
	var told error
	learned := false
	for {
		var why error
		lease, err := m.readLease(ctx)
		if err == nil && !learned {
			err = m.learnConditions(ctx)
			learned = err == nil
		}
		if err == nil {
			if lease.tag != seen || since.IsZero() {
				seen, since = lease.tag, time.Now()
			}
			lease.idle = max(lease.idle, time.Since(since))
			if lease.free() || lease.InstanceID == m.id {
				if err = m.take(ctx, lease); err == nil {
					return nil
				}
			} else {
				why = fmt.Errorf("%w (it was last seen %s ago)", ErrLeaseHeld, lease.idle.Round(time.Second))
			}
		}
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, errUnreadableLease):
			return err
		case err != nil && media.Refused(err):
			return fmt.Errorf("the storage bucket refused this server: %w", err)
		case err != nil && !errors.Is(err, errLeaseChanged):
			why = fmt.Errorf("the storage bucket can't be reached: %w", err)
		}
		if why != nil {
			if time.Since(began) >= wait {
				return why
			}
			if waiting != nil && (told == nil || errors.Is(told, ErrLeaseHeld) != errors.Is(why, ErrLeaseHeld)) {
				waiting(why)
				told = why
			}
		}
		if err := sleep(ctx, pollEvery); err != nil {
			return err
		}
	}
}

func (m *Manager) take(ctx context.Context, was storedLease) error {
	next := Lease{Snapshot: was.Snapshot}
	if next.Snapshot == "" {
		var err error
		if next.Snapshot, err = m.newestByName(ctx); err != nil {
			return err
		}
	}
	got, err := m.writeLease(ctx, was, next)
	if err != nil {
		return err
	}
	if err := m.hold.lock(ctx); err != nil {
		return err
	}
	defer m.hold.unlock()
	renewing, stop := context.WithCancel(context.Background())
	m.hold.lease, m.hold.held, m.hold.stopRenewing = got, true, stop
	go m.renew(renewing)
	return nil
}

func (m *Manager) change(ctx context.Context, edit func(*Lease)) error {
	if err := m.hold.lock(ctx); err != nil {
		return err
	}
	defer m.hold.unlock()
	if !m.hold.held {
		return ErrLeaseLost
	}
	for {
		next := m.hold.lease.Lease
		edit(&next)
		got, err := m.writeLease(ctx, m.hold.lease, next)
		switch {
		case err == nil:
			m.hold.lease = got
			if got.Released {
				m.hold.held = false
				m.hold.stopRenewing()
			}
			return nil
		case !errors.Is(err, errLeaseChanged):
			return err
		case got.tag == "":
			m.hold.lease.tag = ""
		case got.InstanceID == m.id:
			m.hold.lease = got
		default:
			m.hold.held = false
			m.hold.stopRenewing()
			close(m.hold.lost)
			return ErrLeaseLost
		}
	}
}

func (m *Manager) Release(ctx context.Context) error {
	if !m.Remote() {
		return nil
	}
	return m.change(ctx, func(l *Lease) { l.Released = true })
}

func (m *Manager) ReleaseSaved(ctx context.Context) error {
	if err := m.Release(ctx); err != nil {
		return err
	}
	from := m.origin()
	from.Saved = true
	if err := m.remember(from); err != nil {
		slog.Warn("couldn't note that this database is saved", "err", err)
	}
	return nil
}

func (m *Manager) renew(ctx context.Context) {
	renewed, warned, overdue := time.Now(), false, false
	next := renewEvery
	for sleep(ctx, next) == nil {
		err := m.change(ctx, func(*Lease) {})
		if err == nil {
			if warned {
				slog.Info("the storage bucket answers again, and this server still holds it")
			}
			renewed, warned, overdue, next = time.Now(), false, false, renewEvery
			continue
		}
		if ctx.Err() != nil || errors.Is(err, ErrLeaseLost) {
			return
		}
		next = renewAgain
		if !warned {
			warned = true
			slog.Warn("couldn't renew the lease on the storage bucket, trying again", "err", err)
		}
		if !overdue && time.Since(renewed) >= LeaseTTL {
			overdue = true
			slog.Error("the storage bucket hasn't answered for "+LeaseTTL.String()+": another server may take it over, and new changes are only on this server's disk until it answers", "err", err)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
