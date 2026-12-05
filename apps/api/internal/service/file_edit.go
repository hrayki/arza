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
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/netguard"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	maxFileVersions = 10
	MaxZipFiles     = 500
	MaxFetchedFile  = 100 << 20
	fetchTimeout    = 2 * time.Minute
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
	if err != nil {
		return "", false, domain.ErrNotFound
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
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type == "file" {
		return s.EditFileText(ctx, id, in)
	}
	if in.Version != nil && *in.Version != e.Version {
		return nil, &domain.ConflictError{Current: e.Version}
	}
	return s.EditEntityBody(ctx, id, in.OldText, in.NewText, in.ReplaceAll, in.Mode)
}

func (s *Service) EditFileText(ctx context.Context, id uuid.UUID, in FileEditInput) (*domain.Entity, error) {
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
		return nil, domain.Invalid("id", "item is not a file")
	}
	if in.Version != nil && *in.Version != e.Version {
		return nil, &domain.ConflictError{Current: e.Version}
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	switch mode {
	case "", "replace", "append", "prepend":
	case "overwrite":
		if in.Version == nil {
			return nil, domain.Invalid("version", "overwriting a file needs the version read_file returned")
		}
	default:
		return nil, domain.Invalid("mode", "mode must be replace, append, prepend, or overwrite")
	}
	text, ok := "", false
	if EditableFile(metaString(e.Metadata, "mime"), e.Title) {
		if text, ok, err = s.fileText(ctx, e); err != nil {
			return nil, err
		}
	}
	if !ok {
		return nil, domain.Invalid("id", "only UTF-8 text files up to %d MB can be edited", MaxInlineCreateFile>>20)
	}
	next, err := applyTextEdit(text, in.OldText, in.NewText, in.ReplaceAll, mode, "the file")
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
	newKey := fileKey(id, "original-"+versionTag(), strings.ToLower(path.Ext(oldKey)))
	if err := s.storage.Files().Put(ctx, newKey, []byte(next), metaString(e.Metadata, "mime")); err != nil {
		return nil, fmt.Errorf("store file: %w", err)
	}
	sum := sha256.Sum256([]byte(next))
	md := make(map[string]any, len(e.Metadata)+1)
	for k, v := range e.Metadata {
		md[k] = v
	}
	before := map[string]any{"key": oldKey, "size": e.Metadata["size"], "sha256": e.Metadata["sha256"]}
	md["key"], md["size"], md["sha256"] = newKey, int64(len(next)), hex.EncodeToString(sum[:])
	delete(md, "indexed")
	versions, dropped := keepVersions(md["versions"], oldKey)
	md["versions"] = versions
	s.indexMu.Lock()
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.SetFileContent(ctx, id, md, e.Version); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID: &id, ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action: domain.ActionUpdated,
			Changes: map[string]any{"type": "file", "title": e.Title, "content_before": before,
				"content_after": map[string]any{"key": newKey, "size": md["size"], "sha256": md["sha256"]}},
		})
	})
	s.indexMu.Unlock()
	if err != nil {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), newKey)
		return nil, err
	}
	for _, k := range dropped {
		_ = s.storage.Files().Delete(context.WithoutCancel(ctx), k)
	}
	s.nudgeFiles()
	s.publish("file", id, e.ParentID, domain.ActionUpdated)
	return s.store.Q().GetEntity(ctx, id, false)
}

func keepVersions(raw any, add ...string) ([]string, []string) {
	var keys []string
	if list, ok := raw.([]any); ok {
		for _, v := range list {
			if k, ok := v.(string); ok && k != "" {
				keys = append(keys, k)
			}
		}
	} else if list, ok := raw.([]string); ok {
		keys = append(keys, list...)
	}
	keys = append(keys, add...)
	if len(keys) <= maxFileVersions {
		return keys, nil
	}
	cut := len(keys) - maxFileVersions
	return keys[cut:], keys[:cut]
}

func (s *Service) undoFileContent(ctx context.Context, q *store.Queries, id uuid.UUID, before map[string]any) error {
	cur, err := q.GetEntity(ctx, id, false)
	if err != nil {
		return err
	}
	key, _ := before["key"].(string)
	if ok, err := s.storage.Files().Has(ctx, key); err != nil || !ok {
		return domain.Invalid("id", "that version of the file is no longer kept")
	}
	md := make(map[string]any, len(cur.Metadata))
	for k, v := range cur.Metadata {
		md[k] = v
	}
	current := metaString(md, "key")
	md["key"], md["size"], md["sha256"] = key, before["size"], before["sha256"]
	delete(md, "indexed")
	versions, _ := keepVersions(md["versions"])
	kept := versions[:0]
	for _, k := range versions {
		if k != key {
			kept = append(kept, k)
		}
	}
	md["versions"] = append(kept, current)
	return q.SetFileContent(ctx, id, md, cur.Version)
}

func (s *Service) CopyFile(ctx context.Context, id uuid.UUID, name string, folderID *uuid.UUID) (*domain.Entity, error) {
	if _, err := writer(ctx); err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("copy_of", "item is not a file")
	}
	if folderID == nil {
		folderID = e.ParentID
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = e.Title
		if sameParent(folderID, e.ParentID) {
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(name, ext) + " copy" + ext
		}
	}
	blob, err := s.FileVariant(ctx, id, "content")
	if err != nil {
		return nil, err
	}
	defer blob.Body.Close()
	created, _, err := s.uploadFile(ctx, name, blob.Mime, blob.Body, blob.Size, folderID, dedupeNever)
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

func (s *Service) CreateArchive(ctx context.Context, ids []uuid.UUID, name string, folderID *uuid.UUID) (*domain.Entity, error) {
	if _, err := writer(ctx); err != nil {
		return nil, err
	}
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
				kids, err := s.ListEntities(ctx, store.ListFilter{ParentID: &fid, Types: []string{"file", "file_folder"}, Limit: 500, Offset: offset})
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
	if folderID == nil {
		folderID = first.ParentID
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
	created, _, err := s.uploadFile(ctx, name, "application/zip", tmp, size, folderID, dedupeInFolder)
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

var errFetchTooLarge = fmt.Errorf("the file is larger than %d MB", MaxFetchedFile>>20)

type capReader struct {
	r    io.Reader
	left int64
	err  error
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var one [1]byte
		if n, _ := c.r.Read(one[:]); n > 0 {
			return 0, c.err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err
}

func (s *Service) fetchClient() *http.Client {
	if s.cfg.AllowPrivateNetwork {
		return &http.Client{Timeout: fetchTimeout}
	}
	return netguard.Client(fetchTimeout)
}

func (s *Service) SaveFromURL(ctx context.Context, rawURL, name string, folderID *uuid.UUID) (*domain.Entity, bool, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := s.checkLockedForAI(ctx, p, folderID); err != nil {
		return nil, false, err
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false, domain.Invalid("url", "expected an http or https URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, domain.Invalid("url", "expected an http or https URL")
	}
	req.Header.Set("User-Agent", userAgent(s.cfg.Version))
	res, err := s.fetchClient().Do(req)
	if errors.Is(err, netguard.ErrPrivate) {
		return nil, false, domain.Invalid("url", "refusing to fetch a private or local address")
	}
	if err != nil {
		return nil, false, domain.Invalid("url", "couldn't fetch it: %s", err.Error())
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, false, domain.Invalid("url", "the server answered HTTP %d", res.StatusCode)
	}
	if res.ContentLength > MaxFetchedFile {
		return nil, false, domain.Invalid("url", "%s", errFetchTooLarge.Error())
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if _, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil {
			name = params["filename"]
		}
	}
	if name == "" {
		name = path.Base(res.Request.URL.Path)
		if name == "/" || name == "." {
			name = res.Request.URL.Hostname()
		}
	}
	ct, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	ct = strings.TrimSpace(ct)
	if filepath.Ext(name) == "" {
		if ct == "text/html" {
			name += ".html"
		} else if exts, _ := mime.ExtensionsByType(ct); len(exts) > 0 {
			name += exts[0]
		}
	}
	body := &capReader{r: res.Body, left: MaxFetchedFile, err: errFetchTooLarge}
	e, dup, err := s.uploadFile(ctx, name, ct, body, res.ContentLength, folderID, dedupeInFolder)
	if errors.Is(err, errFetchTooLarge) {
		return nil, false, domain.Invalid("url", "%s", errFetchTooLarge.Error())
	}
	if err != nil && ctx.Err() == nil && !isValidation(err) {
		return nil, false, domain.Invalid("url", "couldn't fetch it: %s", err.Error())
	}
	return e, dup, err
}

func isValidation(err error) bool {
	var ve *domain.ValidationError
	return errors.As(err, &ve) || errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden)
}
