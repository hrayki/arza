package service

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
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

func fileOf(metadata map[string]any) domain.FileMetadata {
	return domain.Read[domain.FileMetadata](metadata)
}

func unread(f domain.FileMetadata, now time.Time) bool {
	return !f.Indexed && string(f.IndexAfter) <= domain.Timestamp(now)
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
	if err != nil || e.Type != domain.TypeFile || !unread(fileOf(e.Metadata), time.Now()) {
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
	tries := fileOf(e.Metadata).IndexTries
	if tries == len(readAgainAfter) {
		s.log.Warn("gave up reading a file", "id", id, "tries", tries+1, "err", readErr)
		if inStore(readErr) {
			found.Thumb, found.Preview = nil, nil
		}
		return s.saveReading(ctx, e, found, readErr)
	}
	s.log.Warn("read a file; trying again later", "id", id, "in", readAgainAfter[tries], "err", readErr)
	return s.changeReading(ctx, e, func(f *domain.FileMetadata) {
		f.IndexTries, f.IndexAfter = tries+1, domain.Moment(domain.Timestamp(time.Now().Add(readAgainAfter[tries])))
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
	file := fileOf(e.Metadata)
	name := cmp.Or(file.OriginalName, e.Title)
	none := files.Result{Kind: files.KindOf(file.Mime, name)}
	rc, _, err := s.storage.Files().Get(ctx, file.Key)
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
	return files.Analyze(ctx, path, file.Mime, name, s.ownersZone(ctx))
}

func (s *Service) saveReading(ctx context.Context, e *domain.Entity, found files.Result, failed error) error {
	made := s.blobs.begin()
	defer made.settle(ctx)
	was := fileOf(e.Metadata)
	keep := func(variant, old string, picture []byte) (string, error) {
		if len(picture) == 0 {
			return "", nil
		}
		key := fileKey(e.ID, variant+"-"+versionTag(), ".jpg")
		if err := made.put(ctx, key, bytes.NewReader(picture), "image/jpeg"); err != nil {
			return "", storeTrouble{err}
		}
		made.replaces(old)
		return key, nil
	}
	thumb, err := keep("thumb", was.Thumb, found.Thumb)
	if err != nil {
		return err
	}
	preview, err := keep("preview", was.Preview, found.Preview)
	if err != nil {
		return err
	}
	track, action := uuid.Nil, live.Action("")
	err = s.changeReading(ctx, e, func(f *domain.FileMetadata) {
		learn(f, found)
		f.Thumb, f.Preview = cmp.Or(thumb, f.Thumb), cmp.Or(preview, f.Preview)
		f.Indexed, f.IndexFailed, f.IndexTries, f.IndexAfter = true, failed != nil, 0, ""
	}, func(tx *store.Admin) (err error) {
		if err := tx.SetFileText(ctx, e.ID, found.Text); err != nil || found.Kind != domain.FileAudio || failed != nil {
			return err
		}
		track, action, err = importAudioTrack(ctx, tx, e, found, thumb)
		return err
	})
	if err != nil {
		return err
	}
	s.publish(domain.TypeFile, e.ID, e.ParentID, live.Updated)
	if action != "" {
		s.publish(domain.TypeTrack, track, nil, action)
	}
	return nil
}

func learn(f *domain.FileMetadata, found files.Result) {
	f.Kind = found.Kind
	if found.Width > 0 {
		f.Width, f.Height = found.Width, found.Height
	}
	f.Pages, f.Duration, f.DHash = cmp.Or(found.Pages, f.Pages), cmp.Or(found.Duration, f.Duration), cmp.Or(found.DHash, f.DHash)
	if found.TakenAt != nil {
		f.TakenAt = domain.Moment(domain.Timestamp(*found.TakenAt))
	}
	if len(found.Tags) > 0 {
		f.Tags = found.Tags
	}
}

var errContentChanged = errors.New("the file's content changed while it was read")

func (s *Service) changeReading(ctx context.Context, e *domain.Entity, change func(*domain.FileMetadata), along func(tx *store.Admin) error) error {
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		if live, err := tx.IsLive(ctx, e.ID); err != nil || !live {
			return cmp.Or(err, errContentChanged)
		}
		if err := tx.ChangeMetadata(ctx, e.ID, domain.Edit(func(f *domain.FileMetadata) error {
			if f.Key != fileOf(e.Metadata).Key {
				return errContentChanged
			}
			change(f)
			return nil
		})); err != nil || along == nil {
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

func importAudioTrack(ctx context.Context, tx *store.Admin, file *domain.Entity, found files.Result, thumb string) (uuid.UUID, live.Action, error) {
	music, err := tx.BuiltinFolder(ctx, domain.BuiltinMusic)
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
		return existing[0], live.Updated, tx.ChangeMetadata(ctx, existing[0], domain.Edit(func(t *domain.TrackMetadata) error {
			t.Thumb = thumb
			return nil
		}))
	}
	uploader, err := tx.AsMakerOf(ctx, file.ID)
	if err != nil {
		return uuid.Nil, "", err
	}
	tag := func(name string) string { return strings.TrimSpace(found.Tags[name]) }
	track := domain.TrackProperties{
		File: domain.Ref(file.ID.String()), Duration: found.Duration, Genre: tag("genre"),
		TrackNumber: max(0, parseLeadingInt(tag("track"))), DiscNumber: max(0, parseLeadingInt(tag("disc"))),
	}
	if year := parseLeadingInt(tag("date")); year >= 1900 && year <= 2100 {
		track.Year = year
	}
	if artist := cmp.Or(tag("album_artist"), tag("artist")); artist != "" {
		if track.Artist, err = findOrCreateArtist(ctx, uploader, artist); err != nil {
			return uuid.Nil, "", err
		}
	}
	if album := tag("album"); album != "" {
		song := domain.Song{
			Artist: cmp.Or(tag("album_artist"), tag("artist")), AlbumArtist: tag("album_artist"),
			Disc: track.DiscNumber, Number: track.TrackNumber, Compilation: tag("compilation") == "1",
		}
		if file.ParentID != nil {
			song.Folder = file.ParentID.String()
		}
		if track.Album, err = findOrCreateAlbum(ctx, uploader, album, song, track.Artist); err != nil {
			return uuid.Nil, "", err
		}
	}
	e := &domain.Entity{
		ID: domain.NewID(), Type: domain.TypeTrack, Title: cmp.Or(tag("title"), strings.TrimSuffix(file.Title, filepath.Ext(file.Title))),
		Properties: domain.Fields(track), Metadata: domain.Fields(domain.TrackMetadata{Thumb: thumb}),
	}
	return e.ID, live.Created, tx.InsertEntity(ctx, e)
}

func findOrCreateArtist(ctx context.Context, tx *store.Tx, name string) (domain.Ref, error) {
	if id, ok, err := tx.FindByTitle(ctx, domain.TypeArtist, name); err != nil || ok {
		return domain.Ref(id.String()), err
	}
	return createTitled(ctx, tx, domain.TypeArtist, name, nil)
}

func findOrCreateAlbum(ctx context.Context, tx *store.Tx, title string, song domain.Song, artist domain.Ref) (domain.Ref, error) {
	albums, err := tx.AlbumsTitled(ctx, title)
	if err != nil {
		return "", err
	}
	if id, ok := domain.AlbumFor(song, albums); ok {
		return id, nil
	}
	return createTitled(ctx, tx, domain.TypeAlbum, title, domain.Fields(domain.AlbumProperties{Artist: artist}))
}

func createTitled(ctx context.Context, tx *store.Tx, typ domain.Type, title string, props map[string]any) (domain.Ref, error) {
	e := &domain.Entity{ID: domain.NewID(), Type: typ, Title: title, Properties: props}
	return domain.Ref(e.ID.String()), tx.InsertEntity(ctx, e)
}

func parseLeadingInt(s string) int {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "/")
	s, _, _ = strings.Cut(s, "-")
	n, _ := strconv.Atoi(s)
	return n
}
