package service

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	MaxUpload        = 20 << 30
	DefaultChunkSize = 8 << 20
)

type FileBlob struct {
	Body media.Reader
	Size int64
	Mime string
	Name string
	Hash string
	Key  string
}

func fileKey(id uuid.UUID, variant, ext string) string {
	return fmt.Sprintf("files/%s/%s%s", id, variant, ext)
}

func (s *Service) UploadFile(ctx context.Context, name, contentType string, r io.Reader, size int64, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	return s.uploadFile(ctx, name, contentType, r, size, FilePlace{FolderID: folderID}, dedupeAnywhere)
}

type dedupe int

const (
	dedupeAnywhere dedupe = iota
	dedupeInFolder
	dedupeNever
)

type FilePlace struct {
	FolderID *uuid.UUID
	LinkTo   *uuid.UUID
	Label    string
}

func (s *Service) uploadFile(ctx context.Context, name, contentType string, r io.Reader, size int64, place FilePlace, dup dedupe) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	if err := s.canUploadTo(ctx, place); err != nil {
		return nil, false, err
	}
	if size == 0 {
		return nil, false, domain.Invalid("file", "empty file")
	}
	if size > MaxUpload {
		return nil, false, domain.Invalid("file", "file exceeds maximum size")
	}
	name = cleanFileName(name)
	br := bufio.NewReaderSize(r, 512)
	head, _ := br.Peek(512)
	contentType = detectMIME(name, contentType, head)
	id := domain.NewID()
	key := fileKey(id, "original", strings.ToLower(filepath.Ext(name)))

	h := sha256.New()
	cr := &countingReader{r: io.TeeReader(io.LimitReader(br, MaxUpload+1), h)}
	if err := s.storage.Files().PutStream(ctx, key, cr, contentType); err != nil {
		return nil, false, fmt.Errorf("store file: %w", err)
	}
	drop := func() { _ = s.storage.Files().Delete(context.WithoutCancel(ctx), key) }
	if cr.n == 0 || cr.n > MaxUpload {
		drop()
		return nil, false, domain.Invalid("file", "invalid file size")
	}
	e, isDup, err := s.recordFile(ctx, id, name, contentType, cr.n, hex.EncodeToString(h.Sum(nil)), key, place, dup)
	if err != nil || isDup {
		drop()
	}
	return e, isDup, err
}

func (place FilePlace) check(ctx context.Context, view *store.Queries) error {
	if place.FolderID != nil {
		f, err := view.GetEntity(ctx, *place.FolderID, false)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return domain.Invalid("folder_id", "there is no folder with this id")
		case err != nil:
			return err
		case f.Type != "file_folder":
			return domain.Invalid("folder_id", "files only go in a file_folder, and %q is of type %s", f.Title, f.Type)
		}
	}
	if place.LinkTo == nil {
		if place.Label != "" {
			return domain.Invalid("label", "a label describes the link to an item, so give link_to as well")
		}
		return nil
	}
	_, err := view.GetEntity(ctx, *place.LinkTo, false)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Invalid("link_to", "no item with id %s", *place.LinkTo)
	}
	return err
}

func (s *Service) canUploadTo(ctx context.Context, place FilePlace) error {
	view, err := s.library.View(ctx)
	if err != nil {
		return err
	}
	return place.check(ctx, view)
}

func (s *Service) StartUpload(ctx context.Context, name, contentType string, size int64, folderID *uuid.UUID) (*store.Upload, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	if err := s.canUploadTo(ctx, FilePlace{FolderID: folderID}); err != nil {
		return nil, err
	}
	if size <= 0 || size > MaxUpload {
		return nil, domain.Invalid("size", "invalid file size")
	}
	name = cleanFileName(name)
	if contentType == "" {
		contentType = detectMIME(name, "", nil)
	}
	id := domain.NewID()
	key := fileKey(id, "original", strings.ToLower(filepath.Ext(name)))
	su, err := s.storage.Files().StartParts(ctx, key, contentType)
	if err != nil {
		return nil, err
	}
	u := &store.Upload{
		ID: id, Name: name, Mime: contentType, Size: size, ChunkSize: DefaultChunkSize,
		FolderID: folderID, Key: key, StoreUpload: su, Parts: map[int]string{},
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error {
		if err := (FilePlace{FolderID: folderID}).check(ctx, &tx.Queries); err != nil {
			return err
		}
		return tx.InsertUpload(ctx, u)
	}); err != nil {
		if err := s.storage.Files().AbortParts(context.WithoutCancel(ctx), key, su); err != nil {
			s.log.Warn("drop a refused upload's parts", "id", id, "err", err)
		}
		return nil, err
	}
	return u, nil
}

func (s *Service) upload(ctx context.Context, id uuid.UUID) (*store.Upload, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.GetUpload(ctx, id)
}

func (s *Service) PutUploadPart(ctx context.Context, uploadID uuid.UUID, partNum int, r io.Reader, size int64) error {
	u, err := s.upload(ctx, uploadID)
	if err != nil {
		return err
	}
	if partNum > u.PartCount() {
		return domain.Invalid("part", "this upload has %d parts", u.PartCount())
	}
	etag, err := s.storage.Files().PutPart(ctx, u.Key, u.StoreUpload, partNum, r, size, false)
	if err != nil {
		return err
	}
	return s.library.Change(ctx, func(tx *store.Tx) error { return tx.RecordUploadPart(ctx, u.ID, partNum, etag) })
}

func (s *Service) FinishUpload(ctx context.Context, uploadID uuid.UUID) (*domain.Entity, bool, error) {
	u, err := s.upload(ctx, uploadID)
	if err != nil {
		return nil, false, err
	}
	parts := make([]string, u.PartCount())
	for i := 1; i <= len(parts); i++ {
		etag, ok := u.Parts[i]
		if !ok {
			return nil, false, domain.Invalid("parts", "missing part %d", i)
		}
		parts[i-1] = etag
	}
	if err := s.storage.Files().FinishParts(ctx, u.Key, u.StoreUpload, parts); err != nil {
		return nil, false, err
	}
	rc, actualSize, err := s.storage.Files().Get(ctx, u.Key)
	if err != nil {
		return nil, false, err
	}
	h := sha256.New()
	_, err = io.Copy(h, rc)
	rc.Close()
	if err != nil {
		return nil, false, err
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error { return tx.DeleteUpload(ctx, u.ID) }); err != nil {
		return nil, false, err
	}
	if actualSize != u.Size {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), u.Key)
		return nil, false, domain.Invalid("size", "the file arrived incomplete: %d of %d bytes", actualSize, u.Size)
	}
	e, dup, err := s.recordFile(ctx, u.ID, u.Name, u.Mime, actualSize, hex.EncodeToString(h.Sum(nil)), u.Key, FilePlace{FolderID: u.FolderID}, dedupeAnywhere)
	if err != nil || dup {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), u.Key)
	}
	return e, dup, err
}

func (s *Service) AbortUpload(ctx context.Context, uploadID uuid.UUID) error {
	u, err := s.upload(ctx, uploadID)
	if err != nil {
		return err
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error { return tx.DeleteUpload(ctx, u.ID) }); err != nil {
		return err
	}
	if err := s.storage.Files().AbortParts(ctx, u.Key, u.StoreUpload); err != nil {
		s.log.Warn("drop an aborted upload's parts", "id", u.ID, "err", err)
	}
	return nil
}

func findDuplicate(ctx context.Context, view *store.Queries, hash string, folderID *uuid.UUID, dup dedupe) (uuid.UUID, bool, error) {
	switch dup {
	case dedupeAnywhere:
		return view.FileByHash(ctx, hash)
	case dedupeInFolder:
		return view.FileByHashIn(ctx, hash, folderID)
	}
	return uuid.Nil, false, nil
}

func (s *Service) recordFile(ctx context.Context, id uuid.UUID, name, contentType string, size int64, hash, key string, place FilePlace, dup dedupe) (*domain.Entity, bool, error) {
	var e *domain.Entity
	existed := false
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		if err := place.check(ctx, &tx.Queries); err != nil {
			return err
		}
		old, found, err := findDuplicate(ctx, &tx.Queries, hash, place.FolderID, dup)
		if err != nil {
			return err
		}
		if found {
			id, existed = old, true
		} else if err := insertFile(ctx, tx, id, name, contentType, size, hash, key, place.FolderID); err != nil {
			return err
		}
		if place.LinkTo != nil {
			if _, err := linkEntities(ctx, tx, id, *place.LinkTo, domain.RelationAttachedTo, place.Label); err != nil {
				return err
			}
		}
		e, err = tx.GetEntity(ctx, id, false)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	switch {
	case !existed:
		s.nudgeFiles()
		s.publish("file", e.ID, e.ParentID, domain.ActionCreated)
	case place.LinkTo != nil:
		s.publish("file", e.ID, e.ParentID, domain.ActionUpdated)
	}
	return e, existed, nil
}

func insertFile(ctx context.Context, tx *store.Tx, id uuid.UUID, name, contentType string, size int64, hash, key string, folderID *uuid.UUID) error {
	empty, src := "", "upload"
	if err := tx.InsertEntity(ctx, &domain.Entity{
		ID: id, Type: "file", Title: name, Body: &empty, ParentID: folderID,
		Properties: map[string]any{},
		Metadata: map[string]any{
			"kind": files.KindOf(contentType, name), "mime": contentType, "size": size,
			"sha256": hash, "key": key, "original_name": name,
		},
		MetadataSource: &src,
	}); err != nil {
		return err
	}
	return tx.Record(ctx, &id, domain.ActionCreated, map[string]any{"type": "file", "title": name})
}

func (s *Service) FileVariant(ctx context.Context, id uuid.UUID, variant string) (*FileBlob, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	e, err := view.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.ErrNotFound
	}
	key, _ := e.Metadata["key"].(string)
	mimeType, _ := e.Metadata["mime"].(string)
	hash, _ := e.Metadata["sha256"].(string)
	switch variant {
	case "thumb":
		if strings.EqualFold(filepath.Ext(e.Title), ".svg") {
			// Clients render SVGs directly; serve original with script-blocking CSP.
		} else {
			key, _ = e.Metadata["thumb"].(string)
			mimeType, hash = "image/jpeg", ""
		}
	case "preview":
		if k, ok := e.Metadata["preview"].(string); ok && k != "" {
			key, mimeType, hash = k, "image/jpeg", ""
		}
	}
	if key == "" {
		return nil, domain.ErrNotFound
	}
	f, err := s.storage.Files().Open(ctx, key)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	return &FileBlob{Body: f, Size: f.Size(), Mime: mimeType, Name: e.Title, Hash: hash, Key: key}, nil
}

type FileTextPage struct {
	Text       string `json:"text"`
	Offset     int    `json:"offset"`
	NextOffset int    `json:"next_offset,omitempty"`
	Total      int    `json:"total"`
	Version    int    `json:"version"`
	Clipped    bool   `json:"-"`
}

func (s *Service) ReadFileText(ctx context.Context, id uuid.UUID, offset, limit int) (*FileTextPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	e, err := view.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "not a file")
	}
	raw, isText := "", false
	if kind := metaString(e.Metadata, "kind"); kind == "text" || kind == "other" || strings.EqualFold(filepath.Ext(e.Title), ".svg") {
		if raw, isText, err = s.fileText(ctx, e); err != nil {
			return nil, err
		}
	}
	text, err := view.GetFileText(ctx, id)
	if err != nil {
		return nil, err
	}
	if indexed, _ := e.Metadata["indexed"].(bool); text == "" && !indexed {
		s.indexOneFile(ctx, id)
		if text, err = view.GetFileText(ctx, id); err != nil {
			return nil, err
		}
	}
	if isText {
		text = raw
	}
	if limit <= 0 {
		limit = 20000
	}
	limit = min(limit, 30000)
	offset = max(0, min(offset, len(text)))
	for offset > 0 && offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset--
	}
	end := min(len(text), offset+limit)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	page := &FileTextPage{Text: text[offset:end], Offset: offset, Total: len(text), Version: e.Version, Clipped: !isText && len(text) > files.MaxText-200}
	if end < len(text) {
		page.NextOffset = end
	}
	return page, nil
}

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
		var ids []uuid.UUID
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			ids, err = tx.PendingFileIDs(ctx, 10)
			return err
		}); err != nil && ctx.Err() == nil {
			s.log.Warn("list files to index", "err", err)
		}
		for _, id := range ids {
			s.indexOneFile(ctx, id)
		}
		if len(ids) == 10 {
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

func (s *Service) indexOneFile(ctx context.Context, id uuid.UUID) {
	ctx = access.AsServer(ctx)
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	e, err := s.GetEntity(ctx, id)
	if err != nil || e.Type != "file" {
		return
	}
	if indexed, _ := e.Metadata["indexed"].(bool); indexed {
		return
	}
	md := e.Metadata
	key, _ := md["key"].(string)
	mimeType, _ := md["mime"].(string)
	name, _ := md["original_name"].(string)
	if name == "" {
		name = e.Title
	}
	save := func(text string) {
		md["indexed"] = true
		if err := s.library.Change(ctx, func(tx *store.Tx) error {
			if err := tx.SetMetadata(ctx, id, md, "upload"); err != nil || text == "" {
				return err
			}
			return tx.SetFileText(ctx, id, text)
		}); err != nil {
			s.log.Warn("index a file", "id", id, "err", err)
		}
	}
	rc, _, err := s.storage.Files().Get(ctx, key)
	if err != nil {
		save("")
		return
	}
	dir, err := os.MkdirTemp("", "arza-idx-")
	if err != nil {
		rc.Close()
		return
	}
	defer os.RemoveAll(dir)
	tmpPath := filepath.Join(dir, "in"+strings.ToLower(filepath.Ext(name)))
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		rc.Close()
		return
	}
	_, _ = io.Copy(f, rc)
	rc.Close()
	f.Close()

	res := files.Analyze(ctx, tmpPath, mimeType, name)
	md["kind"] = res.Kind
	if res.Width > 0 {
		md["width"], md["height"] = res.Width, res.Height
	}
	if res.Pages > 0 {
		md["pages"] = res.Pages
	}
	if res.Duration > 0 {
		md["duration"] = res.Duration
	}
	if res.TakenAt != nil {
		md["taken_at"] = res.TakenAt.UTC().Format(time.RFC3339)
	}
	if len(res.Tags) > 0 {
		md["tags"] = res.Tags
	}
	if len(res.Thumb) > 0 {
		tk := fileKey(id, "thumb", ".jpg")
		if s.storage.Files().Put(ctx, tk, res.Thumb, "image/jpeg") == nil {
			md["thumb"] = tk
		}
	}
	if len(res.Preview) > 0 {
		pk := fileKey(id, "preview", ".jpg")
		if s.storage.Files().Put(ctx, pk, res.Preview, "image/jpeg") == nil {
			md["preview"] = pk
		}
	}
	if res.DHash != "" {
		md["dhash"] = res.DHash
	}
	save(res.Text)
	if res.Kind == "audio" {
		if err := s.importAudioTrack(ctx, e, res); err != nil {
			s.log.Warn("add a music file's track", "id", id, "err", err)
		}
	}
}

func (s *Service) importAudioTrack(ctx context.Context, fileEntity *domain.Entity, res files.Result) error {
	title := strings.TrimSpace(res.Tags["title"])
	if title == "" {
		title = strings.TrimSuffix(fileEntity.Title, filepath.Ext(fileEntity.Title))
	}
	artistName := strings.TrimSpace(res.Tags["album_artist"])
	if artistName == "" {
		artistName = strings.TrimSpace(res.Tags["artist"])
	}
	albumName := strings.TrimSpace(res.Tags["album"])
	thumb, _ := fileEntity.Metadata["thumb"].(string)

	var id uuid.UUID
	action := ""
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		music, err := tx.BuiltinFolder(ctx, "music")
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if inside, err := tx.IsAncestor(ctx, music.ID, fileEntity.ID); err != nil || !inside {
			return err
		}
		uploader, err := tx.AsMakerOf(ctx, fileEntity.ID)
		if err != nil {
			return err
		}
		props := map[string]any{
			"file":     fileEntity.ID.String(),
			"duration": res.Duration,
		}
		if artistName != "" {
			artist, err := findOrCreateByTitle(ctx, uploader, "artist", artistName, map[string]any{})
			if err != nil {
				return err
			}
			props["artist"] = artist.String()
		}
		if albumName != "" {
			albumProps := map[string]any{}
			if artist, ok := props["artist"]; ok {
				albumProps["artist"] = artist
			}
			album, err := findOrCreateByTitle(ctx, uploader, "album", albumName, albumProps)
			if err != nil {
				return err
			}
			props["album"] = album.String()
		}
		if tn := parseLeadingInt(res.Tags["track"]); tn > 0 {
			props["track_number"] = tn
		}
		if dn := parseLeadingInt(res.Tags["disc"]); dn > 0 {
			props["disc_number"] = dn
		}
		if yr := parseLeadingInt(res.Tags["date"]); yr >= 1900 && yr <= 2100 {
			props["year"] = yr
		}
		if g := res.Tags["genre"]; g != "" {
			props["genre"] = g
		}
		existing, err := tx.TracksOfFile(ctx, fileEntity.ID, true)
		if err != nil {
			return err
		}
		if len(existing) == 0 {
			track := &domain.Entity{
				ID: domain.NewID(), Type: "track", Title: title,
				Properties: props, Metadata: map[string]any{},
			}
			if thumb != "" {
				track.Metadata["thumb"] = thumb
			}
			id, action = track.ID, domain.ActionCreated
			return tx.InsertEntity(ctx, track)
		}
		cur, err := tx.GetEntity(ctx, existing[0], false)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		cur.Title = title
		for k, v := range props {
			cur.Properties[k] = v
		}
		id, action = cur.ID, domain.ActionUpdated
		if err := tx.UpdateEntity(ctx, cur, nil); err != nil || thumb == "" {
			return err
		}
		cur.Metadata["thumb"] = thumb
		return tx.SetMetadata(ctx, cur.ID, cur.Metadata, "upload")
	})
	if err != nil || action == "" {
		return err
	}
	s.publish("track", id, nil, action)
	return nil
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

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	if len(name) > 200 {
		ext := filepath.Ext(name)
		name = name[:200-len(ext)] + ext
	}
	return name
}

func detectMIME(name, contentType string, head []byte) string {
	if contentType == "" || contentType == "application/octet-stream" {
		if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" {
			contentType = t
		} else if len(head) > 0 {
			contentType = http.DetectContentType(head)
		} else {
			contentType = "application/octet-stream"
		}
	}
	contentType, _, _ = strings.Cut(contentType, ";")
	return contentType
}
