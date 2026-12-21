package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	TrashRetention   = 30 * 24 * time.Hour
	maintenanceEvery = 6 * time.Hour
	purgeBatch       = 200
)

func (s *Service) runMaintenance(ctx context.Context) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if err := s.RunMaintenance(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Warn("maintenance", "err", err)
		}
		timer.Reset(maintenanceEvery)
	}
}

func (s *Service) RunMaintenance(ctx context.Context, now time.Time) error {
	if err := access.Console(ctx); err != nil {
		return err
	}
	return errors.Join(
		s.purgeTrash(ctx, now.Add(-TrashRetention)),
		s.purgeUploads(ctx, now),
		s.library.Server(ctx, func(tx *store.Admin) error { return tx.PurgeExpiredAccess(ctx, now) }),
	)
}

func (s *Service) purgeTrash(ctx context.Context, cutoff time.Time) error {
	for {
		var batch []store.TrashedEntity
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			if batch, err = tx.TrashedBefore(ctx, cutoff, purgeBatch); err != nil {
				return err
			}
			ids := make([]uuid.UUID, 0, len(batch))
			for _, e := range batch {
				ids = append(ids, e.ID)
			}
			return tx.Purge(ctx, ids)
		}); err != nil {
			return err
		}
		for _, k := range blobKeys(batch) {
			if err := s.dropBlob(ctx, k); err != nil {
				s.log.Warn("delete purged file", "key", k, "err", err)
			}
		}
		if len(batch) < purgeBatch {
			return nil
		}
	}
}

func blobKeys(batch []store.TrashedEntity) []string {
	var keys []string
	for _, e := range batch {
		if e.Type != "file" {
			continue
		}
		for _, field := range []string{"key", "thumb", "preview"} {
			if k, ok := e.Metadata[field].(string); ok && importedFileKey.MatchString(k) {
				keys = append(keys, k)
			}
		}
		versions, _ := keepVersions(e.Metadata["versions"])
		for _, k := range versions {
			if importedFileKey.MatchString(k) && strings.HasPrefix(k, "files/"+e.ID.String()+"/") {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

func (s *Service) dropBlob(ctx context.Context, key string) error {
	used := false
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		used, err = tx.BlobInUse(ctx, key)
		return err
	}); err != nil || used {
		return err
	}
	if err := s.storage.Files().Delete(ctx, key); err != nil && !errors.Is(err, media.ErrNotFound) {
		return err
	}
	return nil
}

func (s *Service) purgeUploads(ctx context.Context, now time.Time) error {
	var uploads []store.Upload
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		uploads, err = tx.ExpiredUploads(ctx, now)
		return err
	}); err != nil {
		return err
	}
	for _, u := range uploads {
		if err := s.storage.Files().AbortParts(ctx, u.Key, u.StoreUpload); err != nil {
			s.log.Warn("abort expired upload", "id", u.ID, "err", err)
		}
		if err := s.library.Server(ctx, func(tx *store.Admin) error { return tx.DeleteUpload(ctx, u.ID) }); err != nil {
			return err
		}
	}
	return nil
}
