package service

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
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
	maxFileVersions = 10
	MaxZipFiles     = 500
	maxTableBytes   = 30000
	maxTableRows    = 500
)

func versionTag() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func metaSize(md map[string]any) int64 {
	switch v := md["size"].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return -1
}

func (s *Service) fileText(ctx context.Context, e *domain.Entity) (string, bool, error) {
	if size := metaSize(e.Metadata); size < 0 || size > MaxInlineCreateFile {
		return "", false, nil
	}
	rc, _, err := s.storage.Files().Get(ctx, metaString(e.Metadata, "key"))
	if errors.Is(err, media.ErrNotFound) {
		return "", false, domain.ErrNotFound
	}
	if err != nil {
		return "", false, fmt.Errorf("read file: %w", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, MaxInlineCreateFile+1))
	if err != nil {
		return "", false, err
	}
	if len(data) > MaxInlineCreateFile || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false, nil
	}
	return string(data), true, nil
}

type FileEditInput struct {
	Mode       string
	OldText    string
	NewText    string
	ReplaceAll bool
	Version    *int
}

func EditableFile(mimeType, name string) bool {
	kind := files.KindOf(mimeType, name)
	return kind == "text" || kind == "other" || strings.EqualFold(filepath.Ext(name), ".svg")
}

func (s *Service) EditText(ctx context.Context, id uuid.UUID, in FileEditInput) (*domain.Entity, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type == "file" {
		return s.editFileText(ctx, e, in)
	}
	return s.editBody(ctx, id, in)
}

func (s *Service) editFileText(ctx context.Context, e *domain.Entity, in FileEditInput) (*domain.Entity, error) {
	id := e.ID
	if in.Version != nil && *in.Version != e.Version {
		return nil, &domain.ConflictError{Current: e.Version}
	}
	switch in.Mode {
	case "", "replace", "append", "prepend":
	case "overwrite":
		if in.Version == nil {
			return nil, domain.Invalid("version", "overwriting a file needs the version read_file returned")
		}
	default:
		return nil, domain.Invalid("mode", "mode must be replace, append, prepend, or overwrite")
	}
	var err error
	text, ok := "", false
	if EditableFile(metaString(e.Metadata, "mime"), e.Title) {
		if text, ok, err = s.fileText(ctx, e); err != nil {
			return nil, err
		}
	}
	if !ok {
		return nil, domain.Invalid("id", "only UTF-8 text files up to %d MB can be edited", MaxInlineCreateFile>>20)
	}
	next, err := applyTextEdit(text, in, "the file")
	if err != nil {
		return nil, err
	}
	if next == "" {
		return nil, domain.Invalid("new_text", "file content cannot be empty")
	}
	if len(next) > MaxInlineCreateFile {
		return nil, domain.Invalid("new_text", "the file would exceed the %d MB limit", MaxInlineCreateFile>>20)
	}
	if next == text {
		return e, nil
	}
	oldKey := metaString(e.Metadata, "key")
	after := fileContent{Key: fileKey(id, "original-"+versionTag(), strings.ToLower(path.Ext(oldKey))), Size: int64(len(next))}
	sum := sha256.Sum256([]byte(next))
	after.Hash = hex.EncodeToString(sum[:])
	made := s.blobs.begin()
	defer made.settle(ctx)
	if err := made.put(ctx, after.Key, strings.NewReader(next), metaString(e.Metadata, "mime")); err != nil {
		return nil, fmt.Errorf("store file: %w", err)
	}
	if err := s.library.Change(ctx, func(tx *store.Tx) error {
		dropped, err := replaceContent(ctx, tx, e, oldKey, after, func(versions []string) ([]string, error) {
			return append(versions, oldKey), nil
		})
		if err != nil {
			return err
		}
		made.replaces(dropped...)
		e, err = tx.GetEntity(ctx, id, false)
		return err
	}); err != nil {
		return nil, err
	}
	s.nudgeFiles()
	s.publish("file", id, e.ParentID, domain.ActionUpdated)
	return e, nil
}

type fileContent struct {
	Key  string `json:"key"`
	Size int64  `json:"size"`
	Hash string `json:"sha256"`
}

func contentOf(md map[string]any) fileContent {
	return fileContent{Key: metaString(md, "key"), Size: metaSize(md), Hash: metaString(md, "sha256")}
}

func replaceContent(ctx context.Context, tx *store.Tx, e *domain.Entity, from string, to fileContent, keep func(versions []string) ([]string, error)) (dropped []string, err error) {
	var before fileContent
	if err := tx.ChangeContent(ctx, e.ID, from, func(md map[string]any) error {
		before = contentOf(md)
		all, _ := md["versions"].([]any)
		versions := make([]string, 0, len(all)+1)
		for _, v := range all {
			if k, ok := v.(string); ok && k != "" {
				versions = append(versions, k)
			}
		}
		if versions, err = keep(versions); err != nil {
			return err
		}
		if cut := len(versions) - maxFileVersions; cut > 0 {
			versions, dropped = versions[cut:], versions[:cut]
		}
		md["key"], md["size"], md["sha256"], md["versions"] = to.Key, to.Size, to.Hash, versions
		for _, field := range []string{"indexed", "index_failed", "index_tries", "index_after"} {
			delete(md, field)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return dropped, tx.Record(ctx, &e.ID, domain.ActionUpdated, map[string]any{
		"type": e.Type, "title": e.Title, "content_before": before, "content_after": to,
	})
}

func undoFileContent(ctx context.Context, tx *store.Tx, cur *domain.Entity, before map[string]any) error {
	back, current := contentOf(before), metaString(cur.Metadata, "key")
	_, err := replaceContent(ctx, tx, cur, current, back, func(versions []string) ([]string, error) {
		at := slices.Index(versions, back.Key)
		if at < 0 {
			return nil, errVersionGone
		}
		return append(slices.Delete(versions, at, at+1), current), nil
	})
	return err
}

func (s *Service) copyFile(ctx context.Context, id uuid.UUID, name string, place FilePlace) (*domain.Entity, error) {
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("copy_of", "item is not a file")
	}
	if place.FolderID == nil {
		place.FolderID = e.ParentID
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = e.Title
		if sameParent(place.FolderID, e.ParentID) {
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(name, ext) + " copy" + ext
		}
	}
	blob, err := s.FileVariant(ctx, id, "content")
	if err != nil {
		return nil, err
	}
	defer blob.Body.Close()
	created, _, err := s.uploadFile(ctx, name, blob.Mime, blob.Body, blob.Size, place, dedupeNever)
	return created, err
}

func sameParent(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

type zipEntry struct {
	path string
	id   uuid.UUID
	mime string
	dir  bool
}

func (s *Service) zipFiles(ctx context.Context, ids []uuid.UUID, name string, place FilePlace) (*domain.Entity, error) {
	if len(ids) == 0 {
		return nil, domain.Invalid("zip_of", "give at least one file or folder")
	}
	var entries []zipEntry
	var total int64
	count := 0
	used := map[string]bool{}
	unique := func(p string) string {
		out := p
		ext := path.Ext(p)
		for i := 2; used[strings.ToLower(out)]; i++ {
			out = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, ext), i, ext)
		}
		used[strings.ToLower(out)] = true
		return out
	}
	seen := map[uuid.UUID]bool{}
	var add func(e domain.EntitySummary, prefix string, depth int) error
	add = func(e domain.EntitySummary, prefix string, depth int) error {
		if seen[e.ID] {
			return nil
		}
		seen[e.ID] = true
		base := strings.NewReplacer("/", "_", "\\", "_").Replace(strings.TrimSpace(e.Title))
		if base == "" || base == "." || base == ".." {
			base = "untitled"
		}
		switch e.Type {
		case "file":
			count++
			if count > MaxZipFiles {
				return domain.Invalid("zip_of", "a zip can hold at most %d files", MaxZipFiles)
			}
			total += max(metaSize(e.Metadata), 0)
			if total > files.MaxArchiveBytes {
				return domain.Invalid("zip_of", "the files add up to more than %d MB", files.MaxArchiveBytes>>20)
			}
			entries = append(entries, zipEntry{path: unique(prefix + base), id: e.ID, mime: metaString(e.Metadata, "mime")})
		case "file_folder":
			if depth > 32 {
				return domain.Invalid("zip_of", "folders are nested too deeply")
			}
			dir := unique(prefix+base) + "/"
			entries = append(entries, zipEntry{path: dir, dir: true})
			fid := e.ID
			for offset := 0; ; offset += 500 {
				kids, err := s.ListEntities(ctx, domain.ListFilter{ParentID: &fid, Types: []string{"file", "file_folder"}, Limit: 500, Offset: offset})
				if err != nil {
					return err
				}
				for _, k := range kids {
					if err := add(k, dir, depth+1); err != nil {
						return err
					}
				}
				if len(kids) < 500 {
					break
				}
			}
		default:
			return domain.Invalid("zip_of", "%q is not a file or folder", e.Title)
		}
		return nil
	}
	var first *domain.Entity
	for _, id := range ids {
		e, err := s.GetEntity(ctx, id)
		if err != nil {
			return nil, err
		}
		if first == nil {
			first = e
		}
		if err := add(summaryFromEntity(e), "", 0); err != nil {
			return nil, err
		}
	}
	if count == 0 {
		return nil, domain.Invalid("zip_of", "there are no files to zip")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "archive.zip"
		if len(ids) == 1 {
			name = strings.TrimSuffix(first.Title, filepath.Ext(first.Title)) + ".zip"
			if first.Type == "file_folder" {
				name = first.Title + ".zip"
			}
		}
	} else if !strings.EqualFold(filepath.Ext(name), ".zip") {
		name += ".zip"
	}
	if place.FolderID == nil {
		place.FolderID = first.ParentID
	}
	tmp, err := os.CreateTemp("", "arza-zip-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	zw := zip.NewWriter(tmp)
	for _, en := range entries {
		if en.dir {
			if _, err := zw.Create(en.path); err != nil {
				return nil, err
			}
			continue
		}
		method := zip.Deflate
		if m := strings.ToLower(en.mime); strings.HasPrefix(m, "image/") || strings.HasPrefix(m, "video/") || strings.HasPrefix(m, "audio/") || m == "application/zip" {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: en.path, Method: method, Modified: time.Now()})
		if err != nil {
			return nil, err
		}
		blob, err := s.FileVariant(ctx, en.id, "content")
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(w, io.LimitReader(blob.Body, files.MaxArchiveBytes+1))
		blob.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	created, _, err := s.uploadFile(ctx, name, "application/zip", tmp, size, place, dedupeInFolder)
	return created, err
}

type FileTable struct {
	Columns   []string   `json:"columns,omitempty"`
	Rows      [][]string `json:"rows"`
	From      int        `json:"from"`
	NextRow   int        `json:"next_row,omitempty"`
	TotalRows int        `json:"total_rows"`
	Version   int        `json:"version"`
}

func parseRowRange(spec string) (int, int, error) {
	spec = strings.TrimSpace(spec)
	lo, hi, ranged := strings.Cut(spec, "-")
	from, err := strconv.Atoi(strings.TrimSpace(lo))
	if err != nil || from < 1 {
		return 0, 0, domain.Invalid("rows", "expected a row range like 1-100")
	}
	to := from
	if ranged {
		to = from + maxTableRows - 1
		if hi = strings.TrimSpace(hi); hi != "" {
			if to, err = strconv.Atoi(hi); err != nil || to < from {
				return 0, 0, domain.Invalid("rows", "expected a row range like 1-100")
			}
		}
	}
	return from, min(to, from+maxTableRows-1), nil
}

func tableDelimiter(name, mimeType string, head []byte) (rune, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case ext == ".tsv" || ext == ".tab" || mimeType == "text/tab-separated-values":
		return '\t', true
	case ext == ".csv" || mimeType == "text/csv":
		line, _, _ := bytes.Cut(head, []byte("\n"))
		if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
			return ';', true
		}
		return ',', true
	}
	return 0, false
}

func looksLikeHeader(rec []string) bool {
	seen := map[string]bool{}
	for _, c := range rec {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			return false
		}
		if _, err := strconv.ParseFloat(strings.ReplaceAll(c, ",", ""), 64); err == nil {
			return false
		}
		seen[c] = true
	}
	return len(rec) > 0
}

func (s *Service) ReadFileTable(ctx context.Context, id uuid.UUID, spec string) (*FileTable, error) {
	if _, err := access.Asker(ctx); err != nil {
		return nil, err
	}
	from, to, err := parseRowRange(spec)
	if err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "item is not a file")
	}
	blob, err := s.FileVariant(ctx, id, "content")
	if err != nil {
		return nil, err
	}
	defer blob.Body.Close()
	br := bufio.NewReaderSize(blob.Body, 64<<10)
	head, _ := br.Peek(4096)
	delim, ok := tableDelimiter(e.Title, blob.Mime, head)
	if !ok {
		return nil, domain.Invalid("rows", "rows works on CSV and TSV files")
	}
	if bytes.HasPrefix(head, []byte("\xef\xbb\xbf")) {
		_, _ = br.Discard(3)
	}
	r := csv.NewReader(br)
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = delim, -1, true
	out := &FileTable{Rows: [][]string{}, From: from, Version: e.Version}
	n, size := 0, 0
	for i := 0; ; i++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, domain.Invalid("id", "couldn't read the table: %s", err.Error())
		}
		if i == 0 && looksLikeHeader(rec) {
			out.Columns = rec
			continue
		}
		n++
		if n < from || n > to || out.NextRow > 0 {
			continue
		}
		cost := 4
		for _, c := range rec {
			cost += len(c) + 3
		}
		if len(out.Rows) > 0 && size+cost > maxTableBytes {
			out.NextRow = n
			continue
		}
		size += cost
		out.Rows = append(out.Rows, rec)
	}
	out.TotalRows = n
	if out.NextRow == 0 && to < n {
		out.NextRow = to + 1
	}
	return out, nil
}
