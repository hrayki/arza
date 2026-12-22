package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/service/access"
)

const MaxInlineCreateFile = 10 << 20

type CreateFileInput struct {
	Name     string
	Content  string
	Encoding string
	Mime     string
	FolderID *uuid.UUID
	LinkTo   *uuid.UUID
	Label    string
	CopyOf   *uuid.UUID
	ZipOf    []uuid.UUID
}

type FileInspection struct {
	ID             uuid.UUID            `json:"id"`
	Title          string               `json:"title"`
	FolderID       *uuid.UUID           `json:"folder_id,omitempty"`
	Kind           string               `json:"kind"`
	Mime           string               `json:"mime"`
	Size           int64                `json:"size"`
	Width          int                  `json:"width,omitempty"`
	Height         int                  `json:"height,omitempty"`
	Pages          int                  `json:"pages,omitempty"`
	Duration       float64              `json:"duration,omitempty"`
	TakenAt        string               `json:"taken_at,omitempty"`
	Tags           map[string]any       `json:"tags,omitempty"`
	ArchiveEntries []files.ArchiveEntry `json:"archive_entries,omitempty"`
	Notes          []string             `json:"notes,omitempty"`
	ImagePreview   []byte               `json:"-"`
}

type PDFRenderResult struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	PageCount int       `json:"page_count"`
	Pages     []int     `json:"pages"`
	Images    [][]byte  `json:"-"`
}

type ArchiveExtractResult struct {
	FolderID *uuid.UUID      `json:"folder_id,omitempty"`
	Files    []domain.Entity `json:"files"`
	Count    int             `json:"count"`
	Skipped  []string        `json:"skipped,omitempty"`
}

func (s *Service) CreateFileFromContent(ctx context.Context, in CreateFileInput) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	sources := 0
	for _, given := range []bool{in.Content != "", in.CopyOf != nil, len(in.ZipOf) > 0} {
		if given {
			sources++
		}
	}
	if sources > 1 {
		return nil, false, domain.Invalid("content", "give only one of content, copy_of and zip_of")
	}
	if in.CopyOf == nil && len(in.ZipOf) == 0 {
		return s.createFromContent(ctx, in)
	}
	if in.Encoding != "" || in.Mime != "" {
		return nil, false, domain.Invalid("content", "encoding and mime describe content, so leave them out with copy_of or zip_of")
	}
	var e *domain.Entity
	var err error
	if in.CopyOf != nil {
		e, err = s.copyFile(ctx, *in.CopyOf, in.Name, in.place())
	} else {
		e, err = s.zipFiles(ctx, in.ZipOf, in.Name, in.place())
	}
	return e, false, err
}

func (in CreateFileInput) place() FilePlace {
	return FilePlace{FolderID: in.FolderID, LinkTo: in.LinkTo, Label: in.Label}
}

func (s *Service) createFromContent(ctx context.Context, in CreateFileInput) (*domain.Entity, bool, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, false, domain.Invalid("name", "filename is required")
	}
	var raw []byte
	switch strings.ToLower(strings.TrimSpace(in.Encoding)) {
	case "", "utf8", "utf-8", "text":
		raw = []byte(in.Content)
	case "base64":
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.Content))
		if err != nil {
			return nil, false, domain.Invalid("content", "invalid base64 content")
		}
		raw = b
	default:
		return nil, false, domain.Invalid("encoding", "encoding must be utf8 or base64")
	}
	if len(raw) == 0 {
		return nil, false, domain.Invalid("content", "file content cannot be empty")
	}
	if len(raw) > MaxInlineCreateFile {
		return nil, false, domain.Invalid("content", "inline file exceeds %d MB limit", MaxInlineCreateFile>>20)
	}
	return s.uploadFile(ctx, name, strings.TrimSpace(in.Mime), bytes.NewReader(raw), int64(len(raw)), in.place(), dedupeInFolder)
}

func (s *Service) materializeFile(ctx context.Context, id uuid.UUID, maxBytes int64) (*domain.Entity, string, func(), error) {
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, "", nil, err
	}
	if e.Type != "file" {
		return nil, "", nil, domain.Invalid("id", "item is not a file")
	}
	blob, err := s.FileVariant(ctx, id, "content")
	if err != nil {
		return nil, "", nil, err
	}
	defer blob.Body.Close()
	if maxBytes > 0 && blob.Size > maxBytes {
		return nil, "", nil, domain.Invalid("id", "file exceeds %d MB operation limit", maxBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(e.Title))
	if ext == "" || len(ext) > 12 {
		ext = ".bin"
	}
	tmp, err := os.CreateTemp("", "arza-op-*"+ext)
	if err != nil {
		return nil, "", nil, err
	}
	cleanup := func() { os.Remove(tmp.Name()) }
	var r io.Reader = blob.Body
	if maxBytes > 0 {
		r = io.LimitReader(blob.Body, maxBytes+1)
	}
	n, err := io.Copy(tmp, r)
	tmp.Close()
	if err != nil {
		cleanup()
		return nil, "", nil, err
	}
	if maxBytes > 0 && n > maxBytes {
		cleanup()
		return nil, "", nil, domain.Invalid("id", "file exceeds %d MB operation limit", maxBytes>>20)
	}
	return e, tmp.Name(), cleanup, nil
}

func (s *Service) InspectFile(ctx context.Context, id uuid.UUID, includeImage bool) (*FileInspection, error) {
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "item is not a file")
	}
	kind, _ := e.Metadata["kind"].(string)
	mimeType, _ := e.Metadata["mime"].(string)
	out := &FileInspection{
		ID:       e.ID,
		Title:    e.Title,
		FolderID: e.ParentID,
		Kind:     kind,
		Mime:     mimeType,
		Size:     metaInt64(e.Metadata, "size"),
		Width:    int(metaInt64(e.Metadata, "width")),
		Height:   int(metaInt64(e.Metadata, "height")),
		Pages:    int(metaInt64(e.Metadata, "pages")),
		Duration: metaFloat(e.Metadata, "duration"),
	}
	if t, ok := e.Metadata["taken_at"].(string); ok {
		out.TakenAt = t
	}
	if tags, ok := e.Metadata["tags"].(map[string]any); ok && len(tags) > 0 {
		out.Tags = tags
	}

	note := func(what string, err error) {
		_, why := s.Explain(ctx, what, unreadable("", err))
		out.Notes = append(out.Notes, what+": "+why)
	}
	ext := strings.ToLower(filepath.Ext(e.Title))
	if ext == ".zip" || mimeType == "application/zip" {
		if err := s.withFile(ctx, id, files.MaxArchiveBytes, func(p string) (err error) {
			out.ArchiveEntries, err = files.ListZip(p)
			return err
		}); err != nil {
			note("couldn't list the archive", err)
		}
	}
	if kind == "pdf" && out.Pages == 0 {
		if err := s.withFile(ctx, id, 250<<20, func(p string) (err error) {
			out.Pages, err = files.PDFPageCount(ctx, p)
			return err
		}); err != nil {
			note("couldn't count the pages", err)
		}
	}

	if includeImage && kind == "image" && ext != ".svg" {
		if preview, err := s.FileVariant(ctx, id, "preview"); err == nil {
			raw, rerr := io.ReadAll(io.LimitReader(preview.Body, 4<<20))
			preview.Body.Close()
			if rerr == nil && len(raw) > 0 {
				if shrunk, serr := files.PreviewJPEG(raw, 1280, 82); serr == nil {
					out.ImagePreview = shrunk
				} else {
					out.ImagePreview = raw
				}
			}
		}
		if len(out.ImagePreview) == 0 {
			if err := s.withFile(ctx, id, 50<<20, func(p string) error {
				raw, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				out.ImagePreview, _, _, err = files.TransformImage(ctx, raw, e.Title, files.ImageTransformSpec{
					Format: "jpeg", MaxWidth: 1280, MaxHeight: 1280, Quality: 82,
				})
				return err
			}); err != nil {
				note("couldn't make a preview", err)
			}
		}
	}
	return out, nil
}

func (s *Service) withFile(ctx context.Context, id uuid.UUID, maxBytes int64, use func(path string) error) error {
	_, p, cleanup, err := s.materializeFile(ctx, id, maxBytes)
	if err != nil {
		return err
	}
	defer cleanup()
	return use(p)
}

func (s *Service) RenderPDFPages(ctx context.Context, id uuid.UUID, pageSpec string, dpi int) (*PDFRenderResult, error) {
	e, p, cleanup, err := s.materializeFile(ctx, id, 250<<20)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if files.KindOf(metaString(e.Metadata, "mime"), e.Title) != "pdf" {
		return nil, domain.Invalid("id", "file is not a pdf")
	}
	total, err := files.PDFPageCount(ctx, p)
	if err != nil {
		return nil, unreadable("id", err)
	}
	pages, err := files.ParsePageSpec(pageSpec, total, files.MaxPDFRenderPages)
	if err != nil {
		return nil, domain.Invalid("pages", "%s", err.Error())
	}
	imgs, err := files.RenderPDFPages(ctx, p, pages, dpi)
	if err != nil {
		return nil, unreadable("id", err)
	}
	return &PDFRenderResult{
		ID:        e.ID,
		Title:     e.Title,
		PageCount: total,
		Pages:     pages,
		Images:    imgs,
	}, nil
}

func (s *Service) ExtractPDFPages(ctx context.Context, id uuid.UUID, pageSpec, outName string, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	e, p, cleanup, err := s.materializeFile(ctx, id, 250<<20)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()
	if files.KindOf(metaString(e.Metadata, "mime"), e.Title) != "pdf" {
		return nil, false, domain.Invalid("id", "file is not a pdf")
	}
	total, err := files.PDFPageCount(ctx, p)
	if err != nil {
		return nil, false, unreadable("id", err)
	}
	pages, err := files.ParsePageSpec(pageSpec, total, 500)
	if err != nil {
		return nil, false, domain.Invalid("pages", "%s", err.Error())
	}
	outBytes, err := files.ExtractPDFPages(ctx, p, pages)
	if err != nil {
		return nil, false, unreadable("id", err)
	}
	if folderID == nil {
		folderID = e.ParentID
	}
	name := strings.TrimSpace(outName)
	if name == "" {
		stem := strings.TrimSuffix(e.Title, filepath.Ext(e.Title))
		name = fmt.Sprintf("%s-pages-%s.pdf", stem, strings.ReplaceAll(strings.TrimSpace(pageSpec), " ", ""))
	} else if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	return s.uploadFile(ctx, name, "application/pdf", bytes.NewReader(outBytes), int64(len(outBytes)), FilePlace{FolderID: folderID}, dedupeInFolder)
}

func (s *Service) MergePDFs(ctx context.Context, ids []uuid.UUID, outName string, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	if len(ids) < 2 {
		return nil, false, domain.Invalid("ids", "provide at least two pdf file ids")
	}
	if len(ids) > files.MaxPDFMergeFiles {
		return nil, false, domain.Invalid("ids", "at most %d pdfs can be merged at once", files.MaxPDFMergeFiles)
	}
	name := strings.TrimSpace(outName)
	if name == "" {
		name = "merged.pdf"
	} else if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}

	paths := make([]string, 0, len(ids))
	cleanups := make([]func(), 0, len(ids))
	defer func() {
		for _, fn := range cleanups {
			fn()
		}
	}()

	for i, id := range ids {
		e, p, cleanup, err := s.materializeFile(ctx, id, 100<<20)
		if err != nil {
			return nil, false, err
		}
		cleanups = append(cleanups, cleanup)
		if files.KindOf(metaString(e.Metadata, "mime"), e.Title) != "pdf" {
			return nil, false, domain.Invalid("ids", "file %s is not a pdf", id)
		}
		if i == 0 && folderID == nil {
			folderID = e.ParentID
		}
		paths = append(paths, p)
	}
	merged, err := files.MergePDFs(ctx, paths)
	if err != nil {
		return nil, false, unreadable("ids", err)
	}
	return s.uploadFile(ctx, name, "application/pdf", bytes.NewReader(merged), int64(len(merged)), FilePlace{FolderID: folderID}, dedupeInFolder)
}

func (s *Service) TransformImageFile(ctx context.Context, id uuid.UUID, spec files.ImageTransformSpec, outName string, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	e, p, cleanup, err := s.materializeFile(ctx, id, 100<<20)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()
	if files.KindOf(metaString(e.Metadata, "mime"), e.Title) != "image" {
		return nil, false, domain.Invalid("id", "file is not an image")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false, err
	}
	outBytes, outMime, outExt, err := files.TransformImage(ctx, raw, e.Title, spec)
	if err != nil {
		return nil, false, unreadable("", err)
	}
	if folderID == nil {
		folderID = e.ParentID
	}
	name := strings.TrimSpace(outName)
	if name == "" {
		stem := strings.TrimSuffix(e.Title, filepath.Ext(e.Title))
		name = stem + "-edited" + outExt
	} else if !strings.EqualFold(filepath.Ext(name), outExt) {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + outExt
	}
	return s.uploadFile(ctx, name, outMime, bytes.NewReader(outBytes), int64(len(outBytes)), FilePlace{FolderID: folderID}, dedupeInFolder)
}

func (s *Service) ExtractArchiveFile(ctx context.Context, id uuid.UUID, parentFolderID *uuid.UUID, subfolder string, onlyPaths []string) (*ArchiveExtractResult, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	e, p, cleanup, err := s.materializeFile(ctx, id, files.MaxArchiveBytes)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if !strings.EqualFold(filepath.Ext(e.Title), ".zip") && metaString(e.Metadata, "mime") != "application/zip" {
		return nil, domain.Invalid("id", "only .zip archives are supported")
	}
	unzipped, err := files.ReadZipBounded(p, onlyPaths)
	if err != nil {
		return nil, unreadable("", err)
	}
	if len(unzipped.Files) == 0 {
		return nil, domain.Invalid("id", "the archive holds nothing to extract")
	}

	if parentFolderID == nil {
		parentFolderID = e.ParentID
	}
	rootName := strings.TrimSpace(subfolder)
	if rootName == "" {
		rootName = strings.TrimSuffix(e.Title, filepath.Ext(e.Title))
		if rootName == "" {
			rootName = "extracted"
		}
	}
	root, err := s.CreateEntity(ctx, CreateEntityInput{Type: "file_folder", Title: rootName, ParentID: parentFolderID})
	if err != nil {
		return nil, err
	}
	created, err := s.fillFolder(ctx, root.ID, unzipped.Files)
	if err != nil {
		if undone := s.DeleteEntity(context.WithoutCancel(ctx), root.ID); undone != nil {
			s.log.Warn("clear away a half-extracted archive", "folder", root.ID, "err", undone)
		}
		return nil, err
	}
	return &ArchiveExtractResult{FolderID: &root.ID, Files: created, Count: len(created), Skipped: unzipped.Skipped}, nil
}

func (s *Service) fillFolder(ctx context.Context, root uuid.UUID, contents map[string][]byte) ([]domain.Entity, error) {
	folders := map[string]uuid.UUID{".": root}
	var folder func(dir string) (uuid.UUID, error)
	folder = func(dir string) (uuid.UUID, error) {
		if id, ok := folders[dir]; ok {
			return id, nil
		}
		parent, err := folder(path.Dir(dir))
		if err != nil {
			return uuid.Nil, err
		}
		f, err := s.CreateEntity(ctx, CreateEntityInput{Type: "file_folder", Title: path.Base(dir), ParentID: &parent})
		if err != nil {
			return uuid.Nil, err
		}
		folders[dir] = f.ID
		return f.ID, nil
	}
	created := make([]domain.Entity, 0, len(contents))
	for _, name := range slices.Sorted(maps.Keys(contents)) {
		dir, err := folder(path.Dir(name))
		if err != nil {
			return nil, err
		}
		data := contents[name]
		f, _, err := s.uploadFile(ctx, path.Base(name), "", bytes.NewReader(data), int64(len(data)), FilePlace{FolderID: &dir}, dedupeNever)
		if err != nil {
			return nil, err
		}
		created = append(created, *f)
	}
	return created, nil
}

func (s *Service) TransformMediaFile(ctx context.Context, id uuid.UUID, spec files.MediaTransformSpec, outName string, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	e, inPath, cleanupIn, err := s.materializeFile(ctx, id, 500<<20)
	if err != nil {
		return nil, false, err
	}
	defer cleanupIn()
	kind := files.KindOf(metaString(e.Metadata, "mime"), e.Title)
	if kind != "audio" && kind != "video" {
		return nil, false, domain.Invalid("id", "file is not audio or video")
	}
	outPath, outMime, outExt, cleanupOut, err := files.TransformMedia(ctx, inPath, spec)
	if err != nil {
		return nil, false, unreadable("", err)
	}
	defer cleanupOut()

	f, err := os.Open(outPath)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if folderID == nil {
		folderID = e.ParentID
	}
	name := strings.TrimSpace(outName)
	if name == "" {
		stem := strings.TrimSuffix(e.Title, filepath.Ext(e.Title))
		name = stem + "-clip" + outExt
	} else if !strings.EqualFold(filepath.Ext(name), outExt) {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + outExt
	}
	return s.uploadFile(ctx, name, outMime, f, info.Size(), FilePlace{FolderID: folderID}, dedupeInFolder)
}

func metaInt64(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

func metaFloat(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}

func metaString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}
