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
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	MaxUpload        = 20 << 30
	DefaultChunkSize = 8 << 20
	uploadLives      = 24 * time.Hour
	maxNameBytes     = 200
	maxExtBytes      = 32
	indexBatch       = 10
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
	in := arrived{ID: id, Name: name, Mime: contentType, Key: fileKey(id, "original", extOf(name))}

	h := sha256.New()
	cr := &countingReader{r: io.TeeReader(io.LimitReader(br, MaxUpload+1), h)}
	made := s.blobs.begin()
	defer made.settle(ctx)
	if err := made.put(ctx, in.Key, cr, contentType); err != nil {
		return nil, false, fmt.Errorf("store file: %w", err)
	}
	if cr.n == 0 || cr.n > MaxUpload {
		return nil, false, domain.Invalid("file", "invalid file size")
	}
	in.Size, in.Hash = cr.n, hex.EncodeToString(h.Sum(nil))
	return s.recordFile(ctx, in, place, dup, nil)
}

type arrived struct {
	ID         uuid.UUID
	Name, Mime string
	Size       int64
	Hash, Key  string
}

func (place FilePlace) check(ctx context.Context, view *store.Queries) error {
	if place.FolderID != nil {
		f, err := view.GetEntity(ctx, *place.FolderID, false)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return domain.Invalid("folder_id", "there is no folder with this id")
		case err != nil:
			return err
		case f.Type != domain.TypeFileFolder:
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

func (s *Service) StartUpload(ctx context.Context, name, contentType string, size int64, folderID *uuid.UUID) (*domain.Upload, error) {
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
	key := fileKey(id, "original", extOf(name))
	su, err := s.storage.Files().StartParts(ctx, key, contentType)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	u := &domain.Upload{
		ID: id, Name: name, Mime: contentType, Size: size, ChunkSize: DefaultChunkSize,
		FolderID: folderID, Key: key, StoreUpload: su, Parts: map[int]string{},
		CreatedAt: now, ExpiresAt: now.Add(uploadLives),
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error {
		if err := (FilePlace{FolderID: folderID}).check(ctx, &tx.Queries); err != nil {
			return err
		}
		return tx.InsertUpload(ctx, u)
	}); err != nil {
		s.dropParts(ctx, u)
		return nil, err
	}
	return u, nil
}

func (s *Service) dropParts(ctx context.Context, u *domain.Upload) {
	if err := s.storage.Files().AbortParts(context.WithoutCancel(ctx), u.Key, u.StoreUpload); err != nil {
		s.log.Warn("drop an upload's parts; the next cleanup tries again", "id", u.ID, "err", err)
	}
}

func (s *Service) upload(ctx context.Context, id uuid.UUID) (*domain.Upload, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.GetUpload(ctx, id)
}

type exactly struct {
	r           io.Reader
	want, seen  int64
	wrongLength error
}

func (b *exactly) Read(p []byte) (int, error) {
	if b.seen == b.want {
		return 0, io.EOF
	}
	n, err := b.r.Read(p[:min(int64(len(p)), b.want-b.seen)])
	b.seen += int64(n)
	ended := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
	switch {
	case ended && b.seen < b.want:
		err = domain.Invalid("part", "this part stopped after %d of %d bytes", b.seen, b.want)
		b.wrongLength = err
	case b.seen == b.want && (err == nil || ended):
		if more, _ := io.ReadFull(b.r, make([]byte, 1)); more > 0 {
			err = domain.Invalid("part", "this part is longer than %d bytes", b.want)
			b.wrongLength = err
		}
	}
	return n, err
}

func (s *Service) PutUploadPart(ctx context.Context, uploadID uuid.UUID, partNum int, r io.Reader) error {
	u, err := s.upload(ctx, uploadID)
	if err != nil {
		return err
	}
	if u.FileID != nil {
		return domain.Invalid("upload_id", "this upload is already finished")
	}
	if partNum < 1 || partNum > u.PartCount() {
		return domain.Invalid("part", "this upload has parts 1 to %d", u.PartCount())
	}
	body := &exactly{r: r, want: u.PartSize(partNum)}
	etag, err := s.storage.Files().PutPart(ctx, u.Key, u.StoreUpload, partNum, body, body.want)
	if body.wrongLength != nil {
		return body.wrongLength
	}
	if err != nil {
		return err
	}
	return s.library.Change(ctx, func(tx *store.Tx) error {
		return tx.RecordUploadPart(ctx, u.ID, partNum, etag, time.Now().Add(uploadLives))
	})
}

func (s *Service) FinishUpload(ctx context.Context, uploadID uuid.UUID) (*domain.Entity, bool, error) {
	release, err := s.oneFile.take(ctx, uploadID)
	if err != nil {
		return nil, false, err
	}
	defer release()
	u, err := s.upload(ctx, uploadID)
	if err != nil {
		return nil, false, err
	}
	if u.FileID != nil {
		e, err := s.GetEntity(ctx, *u.FileID)
		return e, *u.FileID != u.ID, err
	}
	in := arrived{ID: u.ID, Name: u.Name, Mime: u.Mime, Key: u.Key}
	made := s.blobs.begin()
	defer made.settle(ctx)
	if in.Size, in.Hash, err = s.joinParts(ctx, u); err != nil {
		return nil, false, err
	}
	made.replaces(u.Key)
	if in.Size != u.Size {
		s.dropParts(ctx, u)
		if err := s.library.Change(ctx, func(tx *store.Tx) error { return tx.DeleteUpload(ctx, u.ID) }); err != nil {
			return nil, false, err
		}
		return nil, false, domain.Invalid("size", "the file arrived incomplete: %d of %d bytes", in.Size, u.Size)
	}
	e, dup, err := s.recordFile(ctx, in, FilePlace{FolderID: u.FolderID}, dedupeAnywhere, func(tx *store.Tx, became uuid.UUID) error {
		return tx.UploadBecame(ctx, u.ID, became)
	})
	if err == nil {
		s.dropParts(ctx, u)
	}
	return e, dup, err
}

func (s *Service) joinParts(ctx context.Context, u *domain.Upload) (int64, string, error) {
	joined, err := s.storage.Files().Has(ctx, u.Key)
	if err != nil {
		return 0, "", err
	}
	if !joined {
		parts := make([]string, u.PartCount())
		for i := range parts {
			etag, ok := u.Parts[i+1]
			if !ok {
				return 0, "", domain.Invalid("parts", "missing part %d", i+1)
			}
			parts[i] = etag
		}
		if err := s.storage.Files().FinishParts(ctx, u.Key, u.StoreUpload, parts); err != nil {
			return 0, "", err
		}
	}
	rc, _, err := s.storage.Files().Get(ctx, u.Key)
	if err != nil {
		return 0, "", err
	}
	defer rc.Close()
	h := sha256.New()
	size, err := io.Copy(h, rc)
	return size, hex.EncodeToString(h.Sum(nil)), err
}

func (s *Service) AbortUpload(ctx context.Context, uploadID uuid.UUID) error {
	release, err := s.oneFile.take(ctx, uploadID)
	if err != nil {
		return err
	}
	defer release()
	u, err := s.upload(ctx, uploadID)
	if err != nil || u.FileID != nil {
		return err
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error { return tx.DeleteUpload(ctx, u.ID) }); err != nil {
		return err
	}
	s.dropParts(ctx, u)
	s.blobs.discard(ctx, u.Key)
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

func (s *Service) recordFile(ctx context.Context, in arrived, place FilePlace, dup dedupe, along func(tx *store.Tx, became uuid.UUID) error) (*domain.Entity, bool, error) {
	var e *domain.Entity
	existed := false
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		if err := place.check(ctx, &tx.Queries); err != nil {
			return err
		}
		old, found, err := findDuplicate(ctx, &tx.Queries, in.Hash, place.FolderID, dup)
		if err != nil {
			return err
		}
		id := in.ID
		if found {
			id, existed = old, true
		} else if err := insertFile(ctx, tx, in, place.FolderID); err != nil {
			return err
		}
		if place.LinkTo != nil {
			if _, err := linkEntities(ctx, tx, id, *place.LinkTo, place.Label); err != nil {
				return err
			}
		}
		if along != nil {
			if err := along(tx, id); err != nil {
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
		s.publish(domain.TypeFile, e.ID, e.ParentID, live.Created)
	case place.LinkTo != nil:
		s.publish(domain.TypeFile, e.ID, e.ParentID, live.Updated)
	}
	return e, existed, nil
}

func insertFile(ctx context.Context, tx *store.Tx, in arrived, folderID *uuid.UUID) error {
	empty, src := "", "upload"
	if err := tx.InsertEntity(ctx, &domain.Entity{
		ID: in.ID, Type: domain.TypeFile, Title: in.Name, Body: &empty, ParentID: folderID,
		Metadata: domain.Fields(domain.FileMetadata{
			Kind: files.KindOf(in.Mime, in.Name), Mime: in.Mime, Size: in.Size, SHA256: in.Hash, Key: in.Key, OriginalName: in.Name,
		}),
		MetadataSource: &src,
	}); err != nil {
		return err
	}
	return tx.Record(ctx, &in.ID, domain.ActionCreated, domain.Changes{Type: domain.Subject(domain.TypeFile), Title: in.Name})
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
	if e.Type != domain.TypeFile {
		return nil, domain.ErrNotFound
	}
	file := fileOf(e.Metadata)
	key, mimeType, hash := file.Key, file.Mime, file.SHA256
	switch variant {
	case "thumb":
		if !strings.EqualFold(filepath.Ext(e.Title), ".svg") {
			key, mimeType, hash = file.Thumb, "image/jpeg", ""
		}
	case "preview":
		if file.Preview != "" {
			key, mimeType, hash = file.Preview, "image/jpeg", ""
		}
	}
	if key == "" {
		return nil, domain.ErrNotFound
	}
	f, err := s.storage.Files().Open(ctx, key)
	if errors.Is(err, media.ErrNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", key, err)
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
	if e.Type != domain.TypeFile {
		return nil, domain.Invalid("id", "not a file")
	}
	raw, isText := "", false
	file := fileOf(e.Metadata)
	if file.Kind == domain.FileText || file.Kind == domain.FileOther || strings.EqualFold(filepath.Ext(e.Title), ".svg") {
		if raw, isText, err = s.fileText(ctx, e); err != nil {
			return nil, err
		}
	}
	text, err := view.GetFileText(ctx, id)
	if err != nil {
		return nil, err
	}
	if text == "" && unread(file, time.Now()) {
		if err := s.readFile(ctx, id); err != nil {
			return nil, err
		}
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

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

func extOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > maxExtBytes || !utf8.ValidString(ext) {
		return ""
	}
	return ext
}

func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(strings.ToValidUTF8(name, "\uFFFD"), "\\", "/"))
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
	if len(name) > maxNameBytes {
		ext := filepath.Ext(name)
		if len(ext) > maxExtBytes {
			ext = ""
		}
		name = strings.TrimSpace(strings.ToValidUTF8(name[:maxNameBytes-len(ext)], "")) + ext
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

func (s *Service) builtinRoot(ctx context.Context, name domain.BuiltinFolder) (uuid.UUID, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	f, err := view.BuiltinFolder(ctx, name)
	if errors.Is(err, domain.ErrNotFound) {
		if err := s.EnsureBuiltins(ctx); err != nil {
			return uuid.Nil, err
		}
		if f, err = view.BuiltinFolder(ctx, name); errors.Is(err, domain.ErrNotFound) {
			return uuid.Nil, nil
		}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return f.ID, nil
}

type FilesQuery struct {
	FolderID *uuid.UUID
	Top      bool
	Kind     domain.FileKind
	Limit    int
	Offset   int
}

type FilesPage struct {
	Files []domain.EntitySummary `json:"files" of:"file"`
	Total int                    `json:"total" doc:"How many files match, not only the ones listed here."`
}

func (s *Service) ListFiles(ctx context.Context, in FilesQuery) (*FilesPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := view.NewestIDs(ctx, domain.ListFilter{Types: []domain.Type{domain.TypeFile}, ParentID: in.FolderID, RootOnly: in.Top, Kind: in.Kind})
	if err != nil {
		return nil, err
	}
	shown := pageIn(ids, in.Limit, in.Offset)
	found, err := view.SummariesOf(ctx, shown)
	if err != nil {
		return nil, err
	}
	page := &FilesPage{Files: []domain.EntitySummary{}, Total: len(ids)}
	for _, id := range shown {
		if file, still := found[id]; still {
			page.Files = append(page.Files, file)
		}
	}
	return page, nil
}

func (s *Service) FoldersIn(ctx context.Context, parent *uuid.UUID) ([]domain.FolderContents, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.FoldersIn(ctx, parent)
}
