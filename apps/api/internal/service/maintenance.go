package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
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
		s.repairSearch(ctx),
		s.blobs.sweep(ctx, now),
	)
}

func (s *Service) purgeTrash(ctx context.Context, cutoff time.Time) error {
	for {
		var gone []domain.Entity
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			if gone, err = tx.TrashedBefore(ctx, cutoff, purgeBatch); err != nil {
				return err
			}
			ids := make([]uuid.UUID, 0, len(gone))
			for _, e := range gone {
				ids = append(ids, e.ID)
			}
			if err := rememberRemovedEpisodes(ctx, tx, gone); err != nil {
				return err
			}
			return tx.Purge(ctx, ids)
		}); err != nil {
			return err
		}
		var keys []string
		for _, e := range gone {
			keys = append(keys, blobKeys(e)...)
		}
		s.blobs.discard(ctx, keys...)
		if len(gone) < purgeBatch {
			return nil
		}
	}
}

func rememberRemovedEpisodes(ctx context.Context, tx *store.Admin, gone []domain.Entity) error {
	removed := map[uuid.UUID][]any{}
	for _, e := range gone {
		if key := metaString(e.Metadata, "provider_id"); e.Type == "episode" && e.ParentID != nil && key != "" {
			removed[*e.ParentID] = append(removed[*e.ParentID], key)
		}
	}
	for parent, keys := range removed {
		err := tx.ChangeMetadata(ctx, parent, func(md map[string]any) error {
			known, _ := md[store.RemovedEpisodes].([]any)
			md[store.RemovedEpisodes] = append(known, keys...)
			return nil
		})
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	return nil
}

func blobKeys(e domain.Entity) []string {
	if e.Type != "file" {
		return nil
	}
	versions, _ := e.Metadata["versions"].([]any)
	var keys []string
	for _, v := range append(slices.Clone(versions), e.Metadata["key"], e.Metadata["thumb"], e.Metadata["preview"]) {
		if k, ok := v.(string); ok && ownBlob(e.ID, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

func ownBlob(id uuid.UUID, key string) bool {
	return fileBlobKey.MatchString(key) && strings.HasPrefix(key, "files/"+id.String()+"/")
}

func (s *Service) purgeUploads(ctx context.Context, now time.Time) error {
	var expired []domain.Upload
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		expired, err = tx.ExpiredUploads(ctx, now)
		return err
	}); err != nil {
		return err
	}
	for _, u := range expired {
		if err := s.purgeUpload(ctx, u, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) purgeUpload(ctx context.Context, u domain.Upload, now time.Time) error {
	release, err := s.oneFile.take(ctx, u.ID)
	if err != nil {
		return err
	}
	defer release()
	expired := false
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		expired, err = tx.PurgeUpload(ctx, u.ID, now)
		return err
	}); err != nil || !expired {
		return err
	}
	s.dropParts(ctx, &u)
	s.blobs.discard(ctx, u.Key)
	return nil
}

const searchBatch = 200

func (s *Service) repairSearch(ctx context.Context) error {
	wrong := 0
	for last := uuid.Nil; ; {
		var repaired int
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			last, repaired, err = tx.RepairSearch(ctx, last, searchBatch)
			return err
		}); err != nil {
			return err
		}
		wrong += repaired
		if last == uuid.Nil {
			break
		}
	}
	return s.library.Server(ctx, func(tx *store.Admin) error {
		stray, err := tx.DropStraySearchRows(ctx)
		if wrong+stray > 0 {
			s.log.Warn("the search index didn't match the library and was repaired", "items", wrong, "stray", stray)
		}
		return err
	})
}
