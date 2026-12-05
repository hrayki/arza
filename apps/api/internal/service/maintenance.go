package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/media"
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
	return errors.Join(
		s.purgeTrash(ctx, now.Add(-TrashRetention)),
		s.purgeUploads(ctx, now),
		s.store.Q().PurgeExpiredAccess(ctx, now),
	)
}

func (s *Service) purgeTrash(ctx context.Context, cutoff time.Time) error {
	for {
		batch, err := s.store.Q().TrashedBefore(ctx, cutoff, purgeBatch)
		if err != nil || len(batch) == 0 {
			return err
		}
		var keys []string
		err = s.store.InTx(ctx, func(q *store.Queries) error {
			for _, e := range batch {
				if err := q.PurgeEntity(ctx, e.ID); err != nil {
					return err
				}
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
			return nil
		})
		if err != nil {
			return err
		}
		for _, k := range keys {
			if used, err := s.store.Q().BlobInUse(ctx, k); err != nil || used {
				continue
			}
			if err := s.storage.Files().Delete(ctx, k); err != nil && !errors.Is(err, media.ErrNotFound) {
				s.log.Warn("delete purged file", "key", k, "err", err)
			}
		}
		if len(batch) < purgeBatch {
			return nil
		}
	}
}

func (s *Service) purgeUploads(ctx context.Context, now time.Time) error {
	uploads, err := s.store.Q().ExpiredUploads(ctx, now)
	if err != nil {
		return err
	}
	for _, u := range uploads {
		if err := s.storage.Files().AbortParts(ctx, u.Key, u.StoreUpload); err != nil {
			s.log.Warn("abort expired upload", "id", u.ID, "err", err)
		}
		if err := s.store.Q().DeleteUpload(ctx, u.ID); err != nil {
			return err
		}
	}
	return nil
}
