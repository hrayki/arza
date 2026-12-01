package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type PhotoItem struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Kind      string     `json:"kind"`
	TakenAt   string     `json:"taken_at"`
	Width     int        `json:"width,omitempty"`
	Height    int        `json:"height,omitempty"`
	Duration  float64    `json:"duration,omitempty"`
	AlbumID   *uuid.UUID `json:"album_id,omitempty"`
	Favourite bool       `json:"favourite,omitempty"`
	Thumb     bool       `json:"thumb"`
	Version   string     `json:"version,omitempty"`
	Locked    bool       `json:"locked,omitempty"`
}

type PhotoAlbum struct {
	ID           uuid.UUID  `json:"id"`
	Title        string     `json:"title"`
	ParentID     *uuid.UUID `json:"parent_id,omitempty"`
	Count        int        `json:"count"`
	CoverID      *uuid.UUID `json:"cover_id,omitempty"`
	CoverVersion string     `json:"cover_version,omitempty"`
}

type PhotosPage struct {
	RootID     uuid.UUID    `json:"root_id"`
	Photos     []PhotoItem  `json:"photos"`
	Albums     []PhotoAlbum `json:"albums"`
	Years      []int        `json:"years"`
	Total      int          `json:"total"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type PhotosQuery struct {
	AlbumID   *uuid.UUID
	Loose     bool
	Favourite bool
	Year      int
	Cursor    string
	Limit     int
}

type PhotoDuplicateGroup struct {
	Reason string      `json:"reason"`
	Photos []PhotoItem `json:"photos"`
}

func (s *Service) photosRootID(ctx context.Context) (uuid.UUID, error) {
	f, err := s.store.Q().BuiltinFolder(ctx, "photos")
	if err != nil {
		if err := s.EnsureBuiltins(ctx); err != nil {
			return uuid.Nil, err
		}
		f, err = s.store.Q().BuiltinFolder(ctx, "photos")
		if err != nil {
			return uuid.Nil, err
		}
	}
	return f.ID, nil
}

func toPhotoItem(r store.PhotoRow, rootID uuid.UUID) PhotoItem {
	kind, _ := r.Metadata["kind"].(string)
	width := intMeta(r.Metadata["width"])
	height := intMeta(r.Metadata["height"])
	dur, _ := r.Metadata["duration"].(float64)
	thumbKey, _ := r.Metadata["thumb"].(string)
	key, _ := r.Metadata["key"].(string)
	fav, _ := r.Properties["favourite"].(bool)
	var albumID *uuid.UUID
	if r.ParentID != nil && *r.ParentID != rootID {
		albumID = r.ParentID
	}
	ver := photoVersionToken(thumbKey, key, r.UpdatedAt)
	return PhotoItem{
		ID:        r.ID,
		Title:     r.Title,
		Kind:      kind,
		TakenAt:   r.TakenAt,
		Width:     width,
		Height:    height,
		Duration:  dur,
		AlbumID:   albumID,
		Favourite: fav,
		Thumb:     thumbKey != "",
		Version:   ver,
		Locked:    r.Locked,
	}
}

func photoVersionToken(thumbKey, key string, updatedAt time.Time) string {
	src := thumbKey
	if src == "" {
		src = key
	}
	if src == "" {
		return fmt.Sprintf("%d", updatedAt.Unix())
	}
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:4])
}

func intMeta(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}

func (s *Service) ListPhotos(ctx context.Context, q PhotosQuery) (*PhotosPage, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	rootID, err := s.photosRootID(ctx)
	if err != nil {
		return nil, err
	}
	if q.AlbumID != nil {
		if err := s.checkLockedForAI(ctx, p, q.AlbumID); err != nil {
			return nil, err
		}
	}
	var beforeAt, beforeID string
	if q.Cursor != "" {
		beforeAt, beforeID, _ = strings.Cut(q.Cursor, "|")
	}
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	rows, total, err := s.store.Q().ListPhotos(ctx, store.PhotoFilter{
		RootID:        rootID,
		AlbumID:       q.AlbumID,
		Loose:         q.Loose,
		Favourite:     q.Favourite,
		Year:          q.Year,
		BeforeTakenAt: beforeAt,
		BeforeID:      beforeID,
		ExcludeLocked: p.IsAI(),
		Limit:         limit + 1,
	})
	if err != nil {
		return nil, err
	}
	nextCursor := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		nextCursor = last.TakenAt + "|" + last.ID.String()
	}
	photos := make([]PhotoItem, 0, len(rows))
	for _, r := range rows {
		photos = append(photos, toPhotoItem(r, rootID))
	}
	albumRows, err := s.store.Q().PhotoAlbums(ctx, rootID, p.IsAI())
	if err != nil {
		return nil, err
	}
	albums := make([]PhotoAlbum, 0, len(albumRows))
	for _, a := range albumRows {
		cv := ""
		if a.CoverKey != "" {
			sum := sha256.Sum256([]byte(a.CoverKey))
			cv = hex.EncodeToString(sum[:4])
		}
		albums = append(albums, PhotoAlbum{
			ID:           a.ID,
			Title:        a.Title,
			ParentID:     a.ParentID,
			Count:        a.Count,
			CoverID:      a.CoverID,
			CoverVersion: cv,
		})
	}
	years, err := s.store.Q().PhotoYears(ctx, rootID, p.IsAI())
	if err != nil {
		return nil, err
	}
	return &PhotosPage{
		RootID:     rootID,
		Photos:     photos,
		Albums:     albums,
		Years:      years,
		Total:      total,
		NextCursor: nextCursor,
	}, nil
}

func (s *Service) PhotosOnThisDay(ctx context.Context, tz string) ([]PhotoItem, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	rootID, err := s.photosRootID(ctx)
	if err != nil {
		return nil, err
	}
	loc := time.UTC
	if tz == "" {
		tz = s.GetSettingString(ctx, "time_zone", "UTC")
	}
	if parsed, err := time.LoadLocation(tz); err == nil {
		loc = parsed
	}
	now := time.Now().In(loc)
	rows, err := s.store.Q().PhotosOnThisDay(ctx, rootID, now.Format("01-02"), now.Year(), p.IsAI())
	if err != nil {
		return nil, err
	}
	out := make([]PhotoItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPhotoItem(r, rootID))
	}
	return out, nil
}

func (s *Service) RotatePhoto(ctx context.Context, id uuid.UUID, degrees int) (*PhotoItem, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	e, err := s.store.Q().GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "not a file")
	}
	if kind, _ := e.Metadata["kind"].(string); kind != "image" {
		return nil, domain.Invalid("id", "only images can be rotated")
	}
	oldKey, _ := e.Metadata["key"].(string)
	oldThumb, _ := e.Metadata["thumb"].(string)
	oldPreview, _ := e.Metadata["preview"].(string)
	if oldKey == "" {
		return nil, domain.ErrNotFound
	}
	rc, _, err := s.storage.Files().Get(ctx, oldKey)
	if err != nil {
		return nil, fmt.Errorf("read photo: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(rc, (100<<20)+1))
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("read photo: %w", err)
	}
	rot, err := files.RotateImage(ctx, raw, e.Title, degrees)
	if err != nil {
		return nil, domain.Invalid("degrees", "%s", err.Error())
	}

	tag := domain.NewID().String()[:8]
	newKey := fileKey(id, "original-"+tag, rot.Ext)
	if err := s.storage.Files().Put(ctx, newKey, rot.Data, rot.Mime); err != nil {
		return nil, fmt.Errorf("store rotated photo: %w", err)
	}
	sum := sha256.Sum256(rot.Data)
	md := make(map[string]any, len(e.Metadata)+4)
	for k, v := range e.Metadata {
		md[k] = v
	}
	md["key"] = newKey
	md["mime"] = rot.Mime
	md["size"] = int64(len(rot.Data))
	md["sha256"] = hex.EncodeToString(sum[:])
	md["width"] = rot.Width
	md["height"] = rot.Height
	if rot.DHash != "" {
		md["dhash"] = rot.DHash
	}
	var newThumb, newPreview string
	if len(rot.Thumb) > 0 {
		newThumb = fileKey(id, "thumb-"+tag, ".jpg")
		if err := s.storage.Files().Put(ctx, newThumb, rot.Thumb, "image/jpeg"); err == nil {
			md["thumb"] = newThumb
		}
	}
	if len(rot.Preview) > 0 {
		newPreview = fileKey(id, "preview-"+tag, ".jpg")
		if err := s.storage.Files().Put(ctx, newPreview, rot.Preview, "image/jpeg"); err == nil {
			md["preview"] = newPreview
		}
	} else {
		delete(md, "preview")
	}

	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.SetMetadata(ctx, id, md, "upload"); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &id,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionUpdated,
			Changes:    map[string]any{"type": "file", "title": e.Title, "rotated": degrees},
		})
	})
	if err != nil {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), newKey)
		if newThumb != "" {
			_ = s.storage.Files().Delete(context.WithoutCancel(ctx), newThumb)
		}
		if newPreview != "" {
			_ = s.storage.Files().Delete(context.WithoutCancel(ctx), newPreview)
		}
		return nil, err
	}
	for _, k := range []string{oldKey, oldThumb, oldPreview} {
		if k != "" {
			_ = s.storage.Files().Delete(context.WithoutCancel(ctx), k)
		}
	}
	s.publish("file", id, e.ParentID, domain.ActionUpdated)
	rootID, _ := s.photosRootID(ctx)
	updated, err := s.store.Q().GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	takenAt, _ := updated.Metadata["taken_at"].(string)
	if takenAt == "" {
		takenAt = updated.CreatedAt.UTC().Format(time.RFC3339)
	}
	item := toPhotoItem(store.PhotoRow{
		ID:         updated.ID,
		Title:      updated.Title,
		ParentID:   updated.ParentID,
		Properties: updated.Properties,
		Metadata:   updated.Metadata,
		Locked:     updated.Locked,
		TakenAt:    takenAt,
		CreatedAt:  updated.CreatedAt,
		UpdatedAt:  updated.UpdatedAt,
	}, rootID)
	return &item, nil
}

func (s *Service) ListPhotoDuplicates(ctx context.Context) ([]PhotoDuplicateGroup, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	rootID, err := s.photosRootID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.Q().AllPhotoImages(ctx, rootID, p.IsAI())
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return []PhotoDuplicateGroup{}, nil
	}
	backfilled := 0
	for i := range rows {
		if dh, _ := rows[i].Metadata["dhash"].(string); dh != "" {
			continue
		}
		if backfilled >= 150 {
			break
		}
		key, _ := rows[i].Metadata["thumb"].(string)
		if key == "" {
			key, _ = rows[i].Metadata["key"].(string)
		}
		if key == "" {
			continue
		}
		rc, _, err := s.storage.Files().Get(ctx, key)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, 20<<20))
		rc.Close()
		if err != nil {
			continue
		}
		if dh := files.ComputeDHash(ctx, data, rows[i].Title); dh != "" {
			rows[i].Metadata["dhash"] = dh
			_ = s.store.Q().SetMetadata(ctx, rows[i].ID, rows[i].Metadata, "upload")
			backfilled++
		}
	}

	parent := make([]int, len(rows))
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}

	exactGroups := map[string][]int{}
	dhashes := make([]string, len(rows))
	for i, r := range rows {
		if h, _ := r.Metadata["sha256"].(string); h != "" {
			exactGroups[h] = append(exactGroups[h], i)
		}
		dhashes[i], _ = r.Metadata["dhash"].(string)
	}
	exactPair := map[int]bool{}
	for _, idxs := range exactGroups {
		if len(idxs) > 1 {
			for _, j := range idxs[1:] {
				union(idxs[0], j)
				exactPair[idxs[0]] = true
				exactPair[j] = true
			}
		}
	}
	const maxHamming = 5
	for i := 0; i < len(rows); i++ {
		if dhashes[i] == "" {
			continue
		}
		for j := i + 1; j < len(rows); j++ {
			if dhashes[j] == "" {
				continue
			}
			if files.DHashDistance(dhashes[i], dhashes[j]) <= maxHamming {
				union(i, j)
			}
		}
	}

	clusters := map[int][]int{}
	for i := range rows {
		root := find(i)
		clusters[root] = append(clusters[root], i)
	}
	groups := []PhotoDuplicateGroup{}
	for _, idxs := range clusters {
		if len(idxs) < 2 {
			continue
		}
		allExact := true
		firstHash, _ := rows[idxs[0]].Metadata["sha256"].(string)
		items := make([]PhotoItem, 0, len(idxs))
		for _, idx := range idxs {
			h, _ := rows[idx].Metadata["sha256"].(string)
			if firstHash == "" || h != firstHash {
				allExact = false
			}
			items = append(items, toPhotoItem(rows[idx], rootID))
		}
		sort.Slice(items, func(a, b int) bool {
			if items[a].Favourite != items[b].Favourite {
				return items[a].Favourite
			}
			pa := items[a].Width * items[a].Height
			pb := items[b].Width * items[b].Height
			if pa != pb {
				return pa > pb
			}
			return items[a].TakenAt < items[b].TakenAt
		})
		reason := "similar"
		if allExact {
			reason = "exact"
		}
		groups = append(groups, PhotoDuplicateGroup{Reason: reason, Photos: items})
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Reason != groups[j].Reason {
			return groups[i].Reason == "exact"
		}
		return len(groups[i].Photos) > len(groups[j].Photos)
	})
	return groups, nil
}
