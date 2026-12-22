package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	snapshotCheckEvery = 15 * time.Second
	snapshotQuietFor   = 30 * time.Second
	snapshotMaxDelay   = 2 * time.Minute
	snapshotLimit      = 10 * time.Minute
	lastSaveRetry      = 2 * time.Second
)

func (s *Service) MatchesBucket(ctx context.Context) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	now, err := s.library.Mark(ctx)
	if err != nil {
		return err
	}
	s.saved = &now
	return nil
}

func (s *Service) runSnapshots(ctx context.Context) {
	if !s.storage.Remote() {
		return
	}
	tick := time.NewTicker(snapshotCheckEvery)
	defer tick.Stop()
	var seen store.Mark
	var changed, unsavedSince time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		mark, unsaved, err := s.unsaved(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Error("look for changes to save", "err", err)
			continue
		}
		if !unsaved {
			unsavedSince = time.Time{}
			continue
		}
		now := time.Now()
		if unsavedSince.IsZero() {
			unsavedSince, changed = now, now
		}
		if mark != seen {
			seen, changed = mark, now
		}
		if now.Sub(changed) < snapshotQuietFor && now.Sub(unsavedSince) < snapshotMaxDelay {
			continue
		}
		limited, cancel := context.WithTimeout(ctx, snapshotLimit)
		err = s.save(limited, "auto", false)
		cancel()
		switch {
		case err == nil:
			unsavedSince = time.Time{}
		case errors.Is(err, storage.ErrLeaseLost):
			return
		case ctx.Err() == nil:
			s.log.Warn("couldn't save a snapshot to the bucket, trying again", "err", err)
		}
	}
}

func (s *Service) unsaved(ctx context.Context) (mark store.Mark, unsaved bool, err error) {
	mark, err = s.library.Mark(ctx)
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	return mark, s.saved == nil || *s.saved != mark, err
}

func (s *Service) save(ctx context.Context, label string, last bool) error {
	mark, unsaved, err := s.unsaved(ctx)
	if err != nil {
		return err
	}
	if !unsaved {
		if last {
			return s.storage.ReleaseSaved(ctx)
		}
		return nil
	}
	if err := s.storage.Commit(ctx, s.library.ForSnapshot(), label, last); err != nil {
		return err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.saved = &mark
	return nil
}

func (s *Service) Shutdown(ctx context.Context) error {
	s.waitForBackground(ctx)
	if !s.storage.Remote() {
		return nil
	}
	return retry(ctx, func() error {
		err := s.save(ctx, "shutdown", true)
		if errors.Is(err, storage.ErrLeaseLost) {
			return s.keepLostChanges(ctx)
		}
		if err != nil {
			return fmt.Errorf("save the last snapshot to the bucket: %w", err)
		}
		return nil
	})
}

func (s *Service) keepLostChanges(ctx context.Context) error {
	_, unsaved, err := s.unsaved(ctx)
	if err != nil {
		return err
	}
	if !unsaved {
		s.log.Error("another server took over the storage bucket; this one had saved everything")
		return nil
	}
	kept, err := s.storage.KeepLost(ctx, s.library.ForSnapshot())
	if err != nil {
		return fmt.Errorf("another server took over the storage bucket, and the changes since the last snapshot can't be kept there: %w", err)
	}
	s.log.Error("another server took over the storage bucket. The changes this one hadn't saved are kept in the bucket; arza restore brings that database back", "kept", kept)
	return nil
}

func retry(ctx context.Context, try func() error) error {
	for {
		err := try()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(lastSaveRetry):
		}
	}
}

func (s *Service) waitForBackground(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		s.background.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		s.log.Warn("a background job is still running while the server stops")
	}
}

func (s *Service) Snapshot(ctx context.Context, path string) (string, error) {
	if err := access.Console(ctx); err != nil {
		return "", err
	}
	if path == "" {
		return s.storage.WriteSnapshot(ctx, s.library.ForSnapshot(), "manual")
	}
	return path, db.Snapshot(ctx, s.library.ForSnapshot(), path)
}
