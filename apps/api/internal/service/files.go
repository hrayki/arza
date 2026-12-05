package service

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	return s.uploadFile(ctx, name, contentType, r, size, folderID, dedupeAnywhere)
}

type dedupe int

const (
	dedupeAnywhere dedupe = iota
	dedupeInFolder
	dedupeNever
)

func (s *Service) uploadFile(ctx context.Context, name, contentType string, r io.Reader, size int64, folderID *uuid.UUID, dup dedupe) (*domain.Entity, bool, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := s.checkLockedForAI(ctx, p, folderID); err != nil {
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
	e, isDup, err := s.recordFile(ctx, p, id, name, contentType, cr.n, hex.EncodeToString(h.Sum(nil)), key, folderID, dup)
	if err != nil || isDup {
		drop()
	}
	return e, isDup, err
}

func (s *Service) StartUpload(ctx context.Context, name, contentType string, size int64, folderID *uuid.UUID) (*store.Upload, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, folderID); err != nil {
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
	if err := s.store.Q().InsertUpload(ctx, u); err != nil {
		_ = s.storage.Files().AbortParts(ctx, key, su)
		return nil, err
	}
	return u, nil
}

func (s *Service) PutUploadPart(ctx context.Context, uploadID uuid.UUID, partNum int, r io.Reader, size int64) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	u, err := s.store.Q().GetUpload(ctx, uploadID)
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
	return s.store.Q().RecordUploadPart(ctx, u.ID, partNum, etag)
}

func (s *Service) FinishUpload(ctx context.Context, uploadID uuid.UUID) (*domain.Entity, bool, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, false, err
	}
	u, err := s.store.Q().GetUpload(ctx, uploadID)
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
	_, _ = io.Copy(h, rc)
	rc.Close()
	_ = s.store.Q().DeleteUpload(ctx, u.ID)
	if actualSize != u.Size {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), u.Key)
		return nil, false, domain.Invalid("size", "the file arrived incomplete: %d of %d bytes", actualSize, u.Size)
	}
	e, dup, err := s.recordFile(ctx, p, u.ID, u.Name, u.Mime, actualSize, hex.EncodeToString(h.Sum(nil)), u.Key, u.FolderID, dedupeAnywhere)
	if err != nil || dup {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), u.Key)
	}
	return e, dup, err
}

func (s *Service) AbortUpload(ctx context.Context, uploadID uuid.UUID) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	u, err := s.store.Q().GetUpload(ctx, uploadID)
	if err != nil {
		return err
	}
	_ = s.storage.Files().AbortParts(ctx, u.Key, u.StoreUpload)
	return s.store.Q().DeleteUpload(ctx, u.ID)
}

func (s *Service) recordFile(ctx context.Context, p domain.Principal, id uuid.UUID, name, contentType string, size int64, hash, key string, folderID *uuid.UUID, dup dedupe) (*domain.Entity, bool, error) {
	findDup := s.store.Q().FileByHash
	switch dup {
	case dedupeInFolder:
		findDup = func(ctx context.Context, hash string) (uuid.UUID, bool, error) {
			return s.store.Q().FileByHashIn(ctx, hash, folderID)
		}
	case dedupeNever:
		findDup = func(context.Context, string) (uuid.UUID, bool, error) { return uuid.Nil, false, nil }
	}
	if old, ok, err := findDup(ctx, hash); err != nil {
		return nil, false, err
	} else if ok {
		hidden, err := s.lockedForAI(ctx, p, old)
		if err != nil {
			return nil, false, err
		}
		if !hidden {
			e, err := s.store.Q().GetEntity(ctx, old, false)
			return e, true, err
		}
	}
	empty := ""
	src := "upload"
	e := &domain.Entity{
		ID: id, Type: "file", Title: name, Body: &empty, ParentID: folderID,
		Properties: map[string]any{},
		Metadata: map[string]any{
			"kind": files.KindOf(contentType, name), "mime": contentType, "size": size,
			"sha256": hash, "key": key, "original_name": name,
		},
		MetadataSource: &src,
	}
	err := s.store.InTx(ctx, func(q *store.Queries) error {
		if folderID != nil {
			parent, err := q.GetEntity(ctx, *folderID, false)
			if err != nil || parent.Type != "file_folder" {
				return domain.Invalid("folder_id", "folder not found")
			}
		}
		if err := q.InsertEntity(ctx, e); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &e.ID,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionCreated,
			Changes:    map[string]any{"type": "file", "title": name},
		})
	})
	if err != nil {
		return nil, false, err
	}
	s.nudgeFiles()
	s.publish("file", e.ID, e.ParentID, domain.ActionCreated)
	out, err := s.store.Q().GetEntity(ctx, e.ID, false)
	return out, false, err
}

func (s *Service) FileVariant(ctx context.Context, id uuid.UUID, variant string) (*FileBlob, error) {
	p, err := principal(ctx)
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
}

func (s *Service) ReadFileText(ctx context.Context, id uuid.UUID, offset, limit int) (*FileTextPage, error) {
	p, err := principal(ctx)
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
	raw, isText := "", false
	if kind := metaString(e.Metadata, "kind"); kind == "text" || kind == "other" || strings.EqualFold(filepath.Ext(e.Title), ".svg") {
		if raw, isText, err = s.fileText(ctx, e); err != nil {
			return nil, err
		}
	}
	text, err := s.store.Q().GetFileText(ctx, id)
	if err != nil {
		return nil, err
	}
	if indexed, _ := e.Metadata["indexed"].(bool); text == "" && !indexed {
		s.indexOneFile(ctx, id)
		text, _ = s.store.Q().GetFileText(ctx, id)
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
	page := &FileTextPage{Text: text[offset:end], Offset: offset, Total: len(text), Version: e.Version}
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
		ids, _ := s.store.Q().PendingFileIDs(ctx, 10)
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
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	e, err := s.store.Q().GetEntity(ctx, id, false)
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
	rc, _, err := s.storage.Files().Get(ctx, key)
	if err != nil {
		md["indexed"] = true
		_ = s.store.Q().SetMetadata(ctx, id, md, "upload")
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
	md["indexed"] = true
	_ = s.store.Q().SetMetadata(ctx, id, md, "upload")
	if res.Text != "" {
		_ = s.store.Q().SetFileText(ctx, id, res.Text)
	}
	if res.Kind == "audio" && s.isInBuiltin(ctx, id, "music") {
		s.importAudioTrack(ctx, e, res)
	}
}

func (s *Service) isInBuiltin(ctx context.Context, entityID uuid.UUID, builtin string) bool {
	target, err := s.store.Q().BuiltinFolder(ctx, builtin)
	if err != nil {
		return false
	}
	curID := &entityID
	for depth := 0; curID != nil && depth < 16; depth++ {
		if *curID == target.ID {
			return true
		}
		e, err := s.store.Q().GetEntity(ctx, *curID, false)
		if err != nil {
			return false
		}
		curID = e.ParentID
	}
	return false
}

func (s *Service) importAudioTrack(ctx context.Context, fileEntity *domain.Entity, res files.Result) {
	title := strings.TrimSpace(res.Tags["title"])
	if title == "" {
		title = strings.TrimSuffix(fileEntity.Title, filepath.Ext(fileEntity.Title))
	}
	artistName := strings.TrimSpace(res.Tags["album_artist"])
	if artistName == "" {
		artistName = strings.TrimSpace(res.Tags["artist"])
	}
	albumName := strings.TrimSpace(res.Tags["album"])

	var artistID, albumID *uuid.UUID
	if artistName != "" {
		if id := s.findOrCreateByTitle(ctx, "artist", artistName, map[string]any{}); id != uuid.Nil {
			artistID = &id
		}
	}
	if albumName != "" {
		props := map[string]any{}
		if artistID != nil {
			props["artist"] = artistID.String()
		}
		if id := s.findOrCreateByTitle(ctx, "album", albumName, props); id != uuid.Nil {
			albumID = &id
		}
	}
	props := map[string]any{
		"file":     fileEntity.ID.String(),
		"duration": res.Duration,
	}
	if artistID != nil {
		props["artist"] = artistID.String()
	}
	if albumID != nil {
		props["album"] = albumID.String()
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
	thumb, _ := fileEntity.Metadata["thumb"].(string)
	existing, err := s.store.Q().TracksOfFile(ctx, fileEntity.ID, true)
	if err != nil {
		return
	}
	if len(existing) > 0 {
		cur, err := s.store.Q().GetEntity(ctx, existing[0], false)
		if err != nil {
			return
		}
		cur.Title = title
		for k, v := range props {
			cur.Properties[k] = v
		}
		if s.store.Q().UpdateEntity(ctx, cur, nil) == nil {
			if thumb != "" {
				cur.Metadata["thumb"] = thumb
				_ = s.store.Q().SetMetadata(ctx, cur.ID, cur.Metadata, "upload")
			}
			s.publish("track", cur.ID, nil, domain.ActionUpdated)
		}
		return
	}
	track := &domain.Entity{
		ID: domain.NewID(), Type: "track", Title: title,
		Properties: props, Metadata: map[string]any{},
	}
	if thumb != "" {
		track.Metadata["thumb"] = thumb
	}
	if s.store.Q().InsertEntity(ctx, track) == nil {
		s.publish("track", track.ID, nil, domain.ActionCreated)
	}
}

func (s *Service) findOrCreateByTitle(ctx context.Context, typ, title string, props map[string]any) uuid.UUID {
	if id, ok, err := s.store.Q().FindByTitle(ctx, typ, title); err != nil {
		return uuid.Nil
	} else if ok {
		return id
	}
	e := &domain.Entity{ID: domain.NewID(), Type: typ, Title: title, Properties: props, Metadata: map[string]any{}}
	if s.store.Q().InsertEntity(ctx, e) != nil {
		return uuid.Nil
	}
	return e.ID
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
