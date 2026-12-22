package service

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

var readAgainAfter = []time.Duration{time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour}

func (s *Service) nudgeFiles() {
	select {
	case s.fileNudge <- struct{}{}:
	default:
	}
}

func (s *Service) runFileIndexer(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		more, err := s.readNewFiles(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.Warn("read new files; trying again in a minute", "err", err)
		}
		if more && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.fileNudge:
		case <-tick.C:
		}
	}
}

func (s *Service) readNewFiles(ctx context.Context) (more bool, err error) {
	var ids []uuid.UUID
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		ids, err = tx.UnreadFiles(ctx, time.Now(), indexBatch)
		return err
	}); err != nil {
		return false, err
	}
	for _, id := range ids {
		if err := s.readFile(ctx, id); err != nil {
			return false, fmt.Errorf("file %s: %w", id, err)
		}
	}
	return len(ids) == indexBatch, nil
}

func unread(md map[string]any, now time.Time) bool {
	done, _ := md["indexed"].(bool)
	after, _ := md["index_after"].(string)
	return !done && after <= domain.Timestamp(now)
}

func (s *Service) readFile(ctx context.Context, id uuid.UUID) error {
	release, err := s.oneFile.take(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	return s.readFileAlone(access.AsServer(ctx), id)
}

func (s *Service) readFileAlone(ctx context.Context, id uuid.UUID) error {
	e, err := s.GetEntity(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil || e.Type != "file" || !unread(e.Metadata, time.Now()) {
		return err
	}
	found, readErr := s.analyze(ctx, e)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if readErr == nil || !passes(readErr) {
		readErr = errors.Join(readErr, s.saveReading(ctx, e, found, readErr))
	}
	if readErr == nil || errors.Is(readErr, domain.ErrNotFound) {
		return nil
	}
	if !passes(readErr) {
		s.log.Info("a file can't be read, so it has no text or picture", "id", id, "why", readErr)
		return nil
	}
	tries := intMeta(e.Metadata["index_tries"])
	if tries == len(readAgainAfter) {
		s.log.Warn("gave up reading a file", "id", id, "tries", tries+1, "err", readErr)
		if inStore(readErr) {
			found.Thumb, found.Preview = nil, nil
		}
		return s.saveReading(ctx, e, found, readErr)
	}
	s.log.Warn("read a file; trying again later", "id", id, "in", readAgainAfter[tries], "err", readErr)
	return s.changeReading(ctx, e, func(md map[string]any) {
		md["index_tries"] = tries + 1
		md["index_after"] = domain.Timestamp(time.Now().Add(readAgainAfter[tries]))
	}, nil)
}

type storeTrouble struct{ error }

func (t storeTrouble) Unwrap() error { return t.error }

func inStore(err error) bool {
	var trouble storeTrouble
	return errors.As(err, &trouble)
}

func passes(err error) bool { return inStore(err) || files.MayPass(err) }

func (s *Service) analyze(ctx context.Context, e *domain.Entity) (files.Result, error) {
	name := metaString(e.Metadata, "original_name")
	if name == "" {
		name = e.Title
	}
	mimeType := metaString(e.Metadata, "mime")
	none := files.Result{Kind: files.KindOf(mimeType, name)}
	rc, _, err := s.storage.Files().Get(ctx, metaString(e.Metadata, "key"))
	if errors.Is(err, media.ErrNotFound) {
		return none, errors.New("its content is missing from the storage")
	}
	if err != nil {
		return none, storeTrouble{err}
	}
	defer rc.Close()
	dir, err := os.MkdirTemp("", "arza-idx-")
	if err != nil {
		return none, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "in"+extOf(name))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return none, err
	}
	_, err = io.Copy(f, rc)
	if err := errors.Join(err, f.Close()); err != nil {
		return none, storeTrouble{err}
	}
	return files.Analyze(ctx, path, mimeType, name, s.ownersZone(ctx))
}

func (s *Service) saveReading(ctx context.Context, e *domain.Entity, found files.Result, failed error) error {
	made := s.blobs.begin()
	defer made.settle(ctx)
	learned := learnedFrom(found)
	learned["indexed"] = true
	if failed != nil {
		learned["index_failed"] = true
	}
	for variant, picture := range map[string][]byte{"thumb": found.Thumb, "preview": found.Preview} {
		if len(picture) == 0 {
			continue
		}
		key := fileKey(e.ID, variant+"-"+versionTag(), ".jpg")
		if err := made.put(ctx, key, bytes.NewReader(picture), "image/jpeg"); err != nil {
			return storeTrouble{err}
		}
		made.replaces(metaString(e.Metadata, variant))
		learned[variant] = key
	}
	track, action := uuid.Nil, ""
	err := s.changeReading(ctx, e, func(md map[string]any) {
		delete(md, "index_tries")
		delete(md, "index_after")
		delete(md, "index_failed")
		maps.Copy(md, learned)
	}, func(tx *store.Admin) (err error) {
		if err := tx.SetFileText(ctx, e.ID, found.Text); err != nil || found.Kind != "audio" || failed != nil {
			return err
		}
		thumb, _ := learned["thumb"].(string)
		track, action, err = importAudioTrack(ctx, tx, e, found, thumb)
		return err
	})
	if err != nil {
		return err
	}
	if action != "" {
		s.publish("track", track, nil, action)
	}
	return nil
}

func learnedFrom(found files.Result) map[string]any {
	md := map[string]any{"kind": found.Kind}
	if found.Width > 0 {
		md["width"], md["height"] = found.Width, found.Height
	}
	if found.Pages > 0 {
		md["pages"] = found.Pages
	}
	if found.Duration > 0 {
		md["duration"] = found.Duration
	}
	if found.TakenAt != nil {
		md["taken_at"] = domain.Timestamp(*found.TakenAt)
	}
	if len(found.Tags) > 0 {
		md["tags"] = found.Tags
	}
	if found.DHash != "" {
		md["dhash"] = found.DHash
	}
	return md
}

var errContentChanged = errors.New("the file's content changed while it was read")

func (s *Service) changeReading(ctx context.Context, e *domain.Entity, change func(md map[string]any), along func(tx *store.Admin) error) error {
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		if live, err := tx.IsLive(ctx, e.ID); err != nil || !live {
			return cmp.Or(err, errContentChanged)
		}
		if err := tx.ChangeMetadata(ctx, e.ID, func(md map[string]any) error {
			if md["key"] != e.Metadata["key"] {
				return errContentChanged
			}
			change(md)
			return nil
		}); err != nil || along == nil {
			return err
		}
		return along(tx)
	})
	if errors.Is(err, errContentChanged) || errors.Is(err, domain.ErrNotFound) {
		return domain.ErrNotFound
	}
	if err != nil {
		return storeTrouble{err}
	}
	return nil
}

func importAudioTrack(ctx context.Context, tx *store.Admin, file *domain.Entity, found files.Result, thumb string) (uuid.UUID, string, error) {
	music, err := tx.BuiltinFolder(ctx, "music")
	if errors.Is(err, domain.ErrNotFound) {
		return uuid.Nil, "", nil
	} else if err != nil {
		return uuid.Nil, "", err
	}
	if inside, err := tx.IsAncestor(ctx, music.ID, file.ID); err != nil || !inside {
		return uuid.Nil, "", err
	}
	existing, err := tx.TracksOfFile(ctx, file.ID, true)
	if err != nil {
		return uuid.Nil, "", err
	}
	if len(existing) > 0 {
		if live, err := tx.IsLive(ctx, existing[0]); err != nil || !live || thumb == "" {
			return uuid.Nil, "", err
		}
		return existing[0], domain.ActionUpdated, tx.ChangeMetadata(ctx, existing[0], func(md map[string]any) error {
			md["thumb"] = thumb
			return nil
		})
	}
	uploader, err := tx.AsMakerOf(ctx, file.ID)
	if err != nil {
		return uuid.Nil, "", err
	}
	tag := func(name string) string { return strings.TrimSpace(found.Tags[name]) }
	track := &domain.Entity{
		ID: domain.NewID(), Type: "track", Title: tag("title"), Metadata: map[string]any{},
		Properties: map[string]any{"file": file.ID.String(), "duration": found.Duration},
	}
	if track.Title == "" {
		track.Title = strings.TrimSuffix(file.Title, filepath.Ext(file.Title))
	}
	if thumb != "" {
		track.Metadata["thumb"] = thumb
	}
	artist := tag("album_artist")
	if artist == "" {
		artist = tag("artist")
	}
	album := map[string]any{}
	if artist != "" {
		id, err := findOrCreateByTitle(ctx, uploader, "artist", artist, map[string]any{})
		if err != nil {
			return uuid.Nil, "", err
		}
		track.Properties["artist"], album["artist"] = id.String(), id.String()
	}
	if name := tag("album"); name != "" {
		id, err := findOrCreateByTitle(ctx, uploader, "album", name, album)
		if err != nil {
			return uuid.Nil, "", err
		}
		track.Properties["album"] = id.String()
	}
	for property, name := range map[string]string{"track_number": "track", "disc_number": "disc"} {
		if n := parseLeadingInt(tag(name)); n > 0 {
			track.Properties[property] = n
		}
	}
	if year := parseLeadingInt(tag("date")); year >= 1900 && year <= 2100 {
		track.Properties["year"] = year
	}
	if genre := tag("genre"); genre != "" {
		track.Properties["genre"] = genre
	}
	return track.ID, domain.ActionCreated, tx.InsertEntity(ctx, track)
}

func findOrCreateByTitle(ctx context.Context, tx *store.Tx, typ, title string, props map[string]any) (uuid.UUID, error) {
	if id, ok, err := tx.FindByTitle(ctx, typ, title); err != nil || ok {
		return id, err
	}
	e := &domain.Entity{ID: domain.NewID(), Type: typ, Title: title, Properties: props, Metadata: map[string]any{}}
	return e.ID, tx.InsertEntity(ctx, e)
}

func parseLeadingInt(s string) int {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "/")
	s, _, _ = strings.Cut(s, "-")
	n, _ := strconv.Atoi(s)
	return n
}
