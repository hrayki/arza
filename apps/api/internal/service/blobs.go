package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	strayRetention = TrashRetention
	abandonedAfter = 7 * 24 * time.Hour
	blobsAtOnce    = 500
)

var fileBlobKey = regexp.MustCompile(`^files/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/(original|thumb|preview)(-[0-9a-f]{8})?(\.[^/\\\x00]{0,255})?$`)

type blobs struct {
	media.Store
	library *access.Library
	log     *slog.Logger
	mu      sync.Mutex
	held    map[string]int
	going   map[string]chan struct{}
	frozen  int
	waiting []string
}

func newBlobs(files media.Store, library *access.Library, log *slog.Logger) *blobs {
	return &blobs{Store: files, library: library, log: log, held: map[string]int{}, going: map[string]chan struct{}{}}
}

type batch struct {
	b           *blobs
	keys, holds []string
}

func (b *blobs) begin() *batch { return &batch{b: b} }

func (n *batch) hold(ctx context.Context, key string) error {
	for {
		n.b.mu.Lock()
		gone, going := n.b.going[key]
		if !going {
			n.b.held[key]++
			n.holds = append(n.holds, key)
		}
		n.b.mu.Unlock()
		if !going {
			return nil
		}
		select {
		case <-gone:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (n *batch) put(ctx context.Context, key string, r io.Reader, mime string) error {
	if err := n.hold(ctx, key); err != nil {
		return err
	}
	n.replaces(key)
	return n.b.PutStream(ctx, key, r, mime)
}

func (n *batch) replaces(keys ...string) {
	for _, k := range keys {
		if k != "" {
			n.keys = append(n.keys, k)
		}
	}
}

func (n *batch) settle(ctx context.Context) {
	n.b.mu.Lock()
	for _, k := range n.holds {
		if n.b.held[k]--; n.b.held[k] == 0 {
			delete(n.b.held, k)
		}
	}
	n.b.mu.Unlock()
	n.b.discard(ctx, n.keys...)
}

func (b *blobs) freeze() (thaw func(context.Context)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.frozen++
	return func(ctx context.Context) {
		b.mu.Lock()
		b.frozen--
		var due []string
		if b.frozen == 0 {
			due, b.waiting = b.waiting, nil
		}
		b.mu.Unlock()
		b.discard(ctx, due...)
	}
}

func (b *blobs) discard(ctx context.Context, keys ...string) {
	ctx = context.WithoutCancel(ctx)
	free := b.letGo(keys)
	if len(free) == 0 {
		return
	}
	unused, err := b.unused(ctx, free)
	for _, k := range unused {
		err = errors.Join(err, b.Delete(ctx, k))
	}
	b.mu.Lock()
	for _, k := range free {
		close(b.going[k])
		delete(b.going, k)
	}
	b.mu.Unlock()
	if err != nil {
		b.log.Warn("delete stored files nothing uses; a later cleanup tries again", "err", err)
	}
}

func (b *blobs) letGo(keys []string) (free []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.frozen > 0 {
		b.waiting = append(b.waiting, keys...)
		return nil
	}
	for _, k := range keys {
		if _, going := b.going[k]; !going && b.held[k] == 0 {
			b.going[k] = make(chan struct{})
			free = append(free, k)
		}
	}
	return free
}

func (b *blobs) unused(ctx context.Context, keys []string) ([]string, error) {
	var files []uuid.UUID
	covers := false
	for _, k := range keys {
		if fileBlobKey.MatchString(k) {
			files = append(files, uuid.MustParse(strings.Split(k, "/")[1]))
		} else if media.KeyPattern.MatchString(k) {
			covers = true
		}
	}
	var used, usedCovers map[string]bool
	err := b.library.Server(ctx, func(tx *store.Admin) (err error) {
		if used, err = tx.BlobsOf(ctx, files); err != nil || !covers {
			return err
		}
		usedCovers, err = tx.CoversInUse(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, k := range keys {
		if (fileBlobKey.MatchString(k) && !used[k]) || (media.KeyPattern.MatchString(k) && !usedCovers[k]) {
			out = append(out, k)
		}
	}
	return out, nil
}

func (b *blobs) sweep(ctx context.Context, now time.Time) error {
	var strays, files, covers []string
	look := func(keys []string) error {
		found, err := b.unused(ctx, keys)
		strays = append(strays, found...)
		return err
	}
	for blob, err := range b.List(ctx, "") {
		if err != nil {
			return err
		}
		switch {
		case fileBlobKey.MatchString(blob.Key):
			files = append(files, blob.Key)
		case media.KeyPattern.MatchString(blob.Key):
			covers = append(covers, blob.Key)
		case strings.HasSuffix(blob.Key, media.Partial) && now.Sub(blob.Changed) > abandonedAfter:
			if err := b.Delete(ctx, blob.Key); err != nil {
				return err
			}
		}
		if len(files) == blobsAtOnce {
			if err := look(files); err != nil {
				return err
			}
			files = files[:0]
		}
	}
	if err := errors.Join(look(files), look(covers)); err != nil {
		return err
	}
	var due []string
	if err := b.library.Server(ctx, func(tx *store.Admin) (err error) {
		due, err = tx.StrayBlobs(ctx, strays, now, now.Add(-strayRetention))
		return err
	}); err != nil {
		return err
	}
	if len(due) > 0 {
		b.log.Info("delete stored files nothing has used for a month", "count", len(due), "first", due[0])
		b.discard(ctx, due...)
	}
	return b.sweepParts(ctx, now)
}

func (b *blobs) sweepParts(ctx context.Context, now time.Time) error {
	unfinished, err := b.Unfinished(ctx)
	if err != nil {
		return err
	}
	var known map[string]bool
	if err := b.library.Server(ctx, func(tx *store.Admin) (err error) {
		known, err = tx.UploadsInStore(ctx)
		return err
	}); err != nil {
		return err
	}
	for _, u := range unfinished {
		if !known[u.Upload] && now.Sub(u.Started) > abandonedAfter {
			err = errors.Join(err, b.AbortParts(ctx, u.Key, u.Upload))
		}
	}
	return err
}

type oneAtATime struct {
	mu   sync.Mutex
	busy map[uuid.UUID]chan struct{}
}

func (l *oneAtATime) take(ctx context.Context, id uuid.UUID) (release func(), err error) {
	for {
		l.mu.Lock()
		wait, taken := l.busy[id]
		if !taken {
			done := make(chan struct{})
			if l.busy == nil {
				l.busy = map[uuid.UUID]chan struct{}{}
			}
			l.busy[id] = done
			l.mu.Unlock()
			return func() {
				l.mu.Lock()
				defer l.mu.Unlock()
				delete(l.busy, id)
				close(done)
			}, nil
		}
		l.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
