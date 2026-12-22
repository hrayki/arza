package service

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type PhotoItem struct {
	ID        uuid.UUID       `json:"id"`
	Title     string          `json:"title"`
	Kind      domain.FileKind `json:"kind"`
	TakenAt   domain.Moment   `json:"taken_at"`
	Width     int             `json:"width,omitempty"`
	Height    int             `json:"height,omitempty"`
	Duration  float64         `json:"duration,omitempty"`
	AlbumID   *uuid.UUID      `json:"album_id,omitempty"`
	Favourite bool            `json:"favourite,omitempty"`
	Thumb     bool            `json:"thumb"`
	Version   string          `json:"version,omitempty"`
	Locked    bool            `json:"locked,omitempty"`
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

func toPhotoItem(p store.Photo, rootID uuid.UUID) PhotoItem {
	file := fileOf(p.Metadata)
	item := PhotoItem{
		ID: p.ID, Title: p.Title, TakenAt: domain.Moment(p.TakenAt), Locked: p.Locked,
		Kind: file.Kind, Width: file.Width, Height: file.Height, Duration: file.Duration,
		Thumb: file.Thumb != "", Version: pictureVersion(p.Entity),
		Favourite: domain.Read[domain.FileProperties](p.Properties).Favourite,
	}
	if p.ParentID != nil && *p.ParentID != rootID {
		item.AlbumID = p.ParentID
	}
	return item
}

func pictureVersion(e domain.Entity) string {
	file := fileOf(e.Metadata)
	src := cmp.Or(file.Thumb, file.Key)
	if src == "" {
		return fmt.Sprintf("%d", e.UpdatedAt.Unix())
	}
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:4])
}

func (s *Service) ListPhotos(ctx context.Context, q PhotosQuery) (*PhotosPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	rootID, err := s.builtinRoot(ctx, domain.BuiltinPhotos)
	if err != nil {
		return nil, err
	}
	folders, err := view.FileFolders(ctx)
	if err != nil {
		return nil, err
	}
	albums, err := photoAlbums(ctx, view, rootID, folders)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	f := store.PhotoFilter{Folders: chosenFolders(q, rootID, folders), Favourite: q.Favourite}
	zone := s.ownersZone(ctx)
	if q.Year > 0 {
		f.Taken = yearIn(zone, q.Year)
	}
	total, err := view.CountPhotos(ctx, f)
	if err != nil {
		return nil, err
	}
	f.Before, f.BeforeID, _ = strings.Cut(q.Cursor, "|")
	f.Limit = limit + 1
	rows, err := view.Photos(ctx, f)
	if err != nil {
		return nil, err
	}
	page := &PhotosPage{RootID: rootID, Photos: []PhotoItem{}, Albums: albums, Total: total, Years: []int{}}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextCursor = rows[limit-1].TakenAt + "|" + rows[limit-1].ID.String()
	}
	for _, r := range rows {
		page.Photos = append(page.Photos, toPhotoItem(r, rootID))
	}
	thisYear := time.Now().In(zone).Year()
	var spans []store.Span
	for year := thisYear + 1; year > firstPhotoYear; year-- {
		spans = append(spans, yearIn(zone, year))
	}
	found, err := view.SpansWithPhotos(ctx, insideOf(rootID, folders), spans)
	if err != nil {
		return nil, err
	}
	for _, i := range found {
		page.Years = append(page.Years, thisYear+1-i)
	}
	return page, nil
}

const firstPhotoYear = 1900

func yearIn(zone *time.Location, year int) store.Span {
	return store.Span{From: time.Date(year, 1, 1, 0, 0, 0, 0, zone), To: time.Date(year+1, 1, 1, 0, 0, 0, 0, zone)}
}

type PhotoMonth struct {
	Month string `json:"month" doc:"Like 2026-05."`
	Count int    `json:"count"`
}

const (
	yearAndMonth = "2006-01"
	everyPhoto   = -1
)

func (s *Service) PhotoMonths(ctx context.Context, q PhotosQuery, tz string) ([]PhotoMonth, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, tz)
	if err != nil {
		return nil, err
	}
	filter, _, err := s.photosIn(ctx, view, q)
	if err != nil {
		return nil, err
	}
	taken, err := view.PhotosByMinute(ctx, filter)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for minute, n := range taken {
		if at, err := time.Parse("2006-01-02T15:04", minute); err == nil {
			counts[at.In(zone).Format(yearAndMonth)] += n
		}
	}
	out := make([]PhotoMonth, 0, len(counts))
	for _, month := range slices.Backward(slices.Sorted(maps.Keys(counts))) {
		out = append(out, PhotoMonth{Month: month, Count: counts[month]})
	}
	return out, nil
}

func (s *Service) PhotosOfMonth(ctx context.Context, month string, q PhotosQuery, tz string) ([]PhotoItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, tz)
	if err != nil {
		return nil, err
	}
	first, err := time.ParseInLocation(yearAndMonth, month, zone)
	if err != nil {
		return nil, domain.Invalid("month", "expected a month like 2026-05")
	}
	filter, rootID, err := s.photosIn(ctx, view, q)
	if err != nil {
		return nil, err
	}
	filter.Taken, filter.Limit = store.Span{From: first, To: first.AddDate(0, 1, 0)}, everyPhoto
	rows, err := view.Photos(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]PhotoItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPhotoItem(r, rootID))
	}
	return out, nil
}

func (s *Service) photosIn(ctx context.Context, view *store.Queries, q PhotosQuery) (store.PhotoFilter, uuid.UUID, error) {
	rootID, err := s.builtinRoot(ctx, domain.BuiltinPhotos)
	if err != nil {
		return store.PhotoFilter{}, rootID, err
	}
	folders, err := view.FileFolders(ctx)
	return store.PhotoFilter{Folders: chosenFolders(q, rootID, folders), Favourite: q.Favourite}, rootID, err
}

func insideOf(root uuid.UUID, folders []domain.EntitySummary) []uuid.UUID {
	inside := map[uuid.UUID]bool{root: true}
	for grew := true; grew; {
		grew = false
		for _, f := range folders {
			if f.ParentID != nil && inside[*f.ParentID] && !inside[f.ID] {
				inside[f.ID], grew = true, true
			}
		}
	}
	return slices.Collect(maps.Keys(inside))
}

func chosenFolders(q PhotosQuery, root uuid.UUID, folders []domain.EntitySummary) []uuid.UUID {
	switch {
	case q.AlbumID != nil:
		return insideOf(*q.AlbumID, folders)
	case q.Loose:
		return []uuid.UUID{root}
	}
	return insideOf(root, folders)
}

func photoAlbums(ctx context.Context, view *store.Queries, root uuid.UUID, folders []domain.EntitySummary) ([]PhotoAlbum, error) {
	inEach, err := view.PhotosByFolder(ctx)
	if err != nil {
		return nil, err
	}
	parentOf := map[uuid.UUID]*uuid.UUID{}
	for _, f := range folders {
		parentOf[f.ID] = f.ParentID
	}
	withSubfolders := map[uuid.UUID]store.FolderPhotos{}
	for folder, in := range inEach {
		seen := map[uuid.UUID]bool{}
		for at := &folder; at != nil && !seen[*at]; at = parentOf[*at] {
			seen[*at] = true
			sum := withSubfolders[*at]
			withSubfolders[*at] = store.FolderPhotos{Count: sum.Count + in.Count, Newest: max(sum.Newest, in.Newest)}
		}
	}
	inside := insideOf(root, folders)
	albums := []PhotoAlbum{}
	var covers []uuid.UUID
	for _, f := range folders {
		if f.ID == root || !slices.Contains(inside, f.ID) {
			continue
		}
		album := PhotoAlbum{ID: f.ID, Title: f.Title, ParentID: f.ParentID, Count: withSubfolders[f.ID].Count}
		if newest, ok := withSubfolders[f.ID].NewestID(); ok {
			album.CoverID, covers = &newest, append(covers, newest)
		}
		albums = append(albums, album)
	}
	pictures, err := view.PhotosOf(ctx, covers)
	if err != nil {
		return nil, err
	}
	for i, a := range albums {
		if a.CoverID != nil {
			albums[i].CoverVersion = pictureVersion(pictures[*a.CoverID].Entity)
		}
	}
	return albums, nil
}

func (s *Service) PhotosOnThisDay(ctx context.Context, tz string) ([]PhotoItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, tz)
	if err != nil {
		return nil, err
	}
	return s.photosTakenIn(ctx, view, thisDayInEarlierYears(time.Now().In(zone)), maxOnThisDay)
}

func (s *Service) photosTakenIn(ctx context.Context, view *store.Queries, spans []store.Span, atMost int) ([]PhotoItem, error) {
	rootID, err := s.builtinRoot(ctx, domain.BuiltinPhotos)
	if err != nil {
		return nil, err
	}
	folders, err := view.FileFolders(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := view.PhotosTakenIn(ctx, insideOf(rootID, folders), spans, atMost)
	if err != nil {
		return nil, err
	}
	out := make([]PhotoItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPhotoItem(r, rootID))
	}
	return out, nil
}

const maxOnThisDay = 60

func thisDayInEarlierYears(now time.Time) []store.Span {
	var days []store.Span
	for year := now.Year() - 1; year > firstPhotoYear; year-- {
		if day := time.Date(year, now.Month(), now.Day(), 0, 0, 0, 0, now.Location()); day.Day() == now.Day() {
			days = append(days, store.Span{From: day, To: day.AddDate(0, 0, 1)})
		}
	}
	return days
}

func (s *Service) RotatePhoto(ctx context.Context, id uuid.UUID, degrees int) (*PhotoItem, error) {
	e, err := s.rotate(ctx, id, degrees, nil)
	if err != nil {
		return nil, err
	}
	rootID, err := s.builtinRoot(ctx, domain.BuiltinPhotos)
	if err != nil {
		return nil, err
	}
	taken := cmp.Or(string(fileOf(e.Metadata).TakenAt), domain.Timestamp(e.CreatedAt))
	item := toPhotoItem(store.Photo{Entity: *e, TakenAt: taken}, rootID)
	return &item, nil
}

const maxRotated = 100 << 20

func (s *Service) rotate(ctx context.Context, id uuid.UUID, degrees int, also func(tx *store.Tx) error) (*domain.Entity, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	release, err := s.oneFile.take(ctx, id)
	if err != nil {
		return nil, err
	}
	defer release()
	if _, err := s.GetEntity(ctx, id); err != nil {
		return nil, err
	}
	if err := s.readFileAlone(access.AsServer(ctx), id); err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != domain.TypeFile {
		return nil, domain.Invalid("id", "not a file")
	}
	file := fileOf(e.Metadata)
	if file.Kind != domain.FileImage {
		return nil, domain.Invalid("id", "only images can be rotated")
	}
	if degrees%90 != 0 || degrees%360 == 0 {
		return nil, domain.Invalid("degrees", "rotation must be 90, 180, or 270 degrees, got %d", degrees)
	}
	from, before := uploadedPicture(file)
	turned := ((before.Degrees+degrees)%360 + 360) % 360
	rot, err := s.rotated(ctx, from, turned)
	if err != nil {
		return nil, err
	}
	if turned == 0 {
		rot.Mime = before.Mime
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	tag, keys := versionTag(), map[string]string{}
	for _, b := range []struct {
		variant, ext, mime string
		data               []byte
	}{
		{"original", rot.Ext, rot.Mime, rot.Data},
		{"thumb", ".jpg", "image/jpeg", rot.Thumb},
		{"preview", ".jpg", "image/jpeg", rot.Preview},
	} {
		if len(b.data) == 0 || (turned == 0 && b.variant == "original") {
			continue
		}
		key := fileKey(id, b.variant+"-"+tag, b.ext)
		if err := made.put(ctx, key, bytes.NewReader(b.data), b.mime); err != nil {
			return nil, fmt.Errorf("store the rotated photo: %w", err)
		}
		keys[b.variant] = key
	}
	if turned == 0 {
		keys["original"] = from
	}
	sum := sha256.Sum256(rot.Data)
	var updated *domain.Entity
	if err := s.library.Change(ctx, func(tx *store.Tx) error {
		if err := tx.ChangeContent(ctx, id, file.Key, domain.Edit(func(f *domain.FileMetadata) error {
			made.replaces(f.Key, f.Thumb, f.Preview)
			f.Key, f.Mime, f.Size, f.SHA256 = keys["original"], rot.Mime, int64(len(rot.Data)), hex.EncodeToString(sum[:])
			f.Width, f.Height, f.DHash = rot.Width, rot.Height, rot.DHash
			f.Thumb, f.Preview, f.Turned, f.Versions = keys["thumb"], keys["preview"], nil, nil
			if turned != 0 {
				f.Turned, f.Versions = &domain.Turned{Degrees: turned, Mime: before.Mime}, []string{from}
			}
			return nil
		})); err != nil {
			return err
		}
		changes := subject(e)
		changes.Rotated = degrees
		if err := tx.Record(ctx, &id, domain.ActionUpdated, changes); err != nil {
			return err
		}
		if also != nil {
			if err := also(tx); err != nil {
				return err
			}
		}
		updated, err = tx.GetEntity(ctx, id, false)
		return err
	}); err != nil {
		return nil, err
	}
	s.publish(domain.TypeFile, id, e.ParentID, live.Updated)
	return updated, nil
}

func uploadedPicture(f domain.FileMetadata) (key string, turned domain.Turned) {
	if f.Turned != nil && len(f.Versions) == 1 {
		return f.Versions[0], *f.Turned
	}
	return f.Key, domain.Turned{Mime: f.Mime}
}

func (s *Service) rotated(ctx context.Context, key string, degrees int) (*files.RotatedImage, error) {
	rc, size, err := s.storage.Files().Get(ctx, key)
	if errors.Is(err, media.ErrNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read photo: %w", err)
	}
	defer rc.Close()
	if size > maxRotated {
		return nil, domain.Invalid("id", "only images up to %d MB can be rotated", maxRotated>>20)
	}
	raw, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("read photo: %w", err)
	}
	rot, err := files.RotateImage(ctx, raw, path.Base(key), degrees)
	if err != nil && !files.MayPass(err) {
		return nil, domain.Invalid("id", "%s", err)
	}
	return rot, err
}
