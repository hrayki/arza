package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

const (
	cacheForever    = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
	cacheDay        = "public, max-age=86400"
	compressMinSize = 1024
)

type staticFile struct {
	raw   []byte
	br    []byte
	gz    []byte
	etag  string
	ctype string
}

type staticSite struct {
	fsys  fs.FS
	mu    sync.Mutex
	files map[string]*staticFile
}

func newStaticSite(fsys fs.FS) *staticSite {
	return &staticSite{fsys: fsys, files: map[string]*staticFile{}}
}

func (s *staticSite) load(name string) *staticFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.files[name]; ok {
		return f
	}
	var f *staticFile
	if st, err := fs.Stat(s.fsys, name); err == nil && !st.IsDir() && !strings.HasSuffix(name, ".br") {
		if raw, err := fs.ReadFile(s.fsys, name); err == nil {
			sum := sha256.Sum256(raw)
			f = &staticFile{raw: raw, etag: hex.EncodeToString(sum[:8]), ctype: mime.TypeByExtension(path.Ext(name))}
			if path.Ext(name) == ".webmanifest" {
				f.ctype = "application/manifest+json"
			}
			if f.ctype == "" {
				f.ctype = http.DetectContentType(raw)
			}
			if compressibleType(f.ctype) && len(raw) >= compressMinSize {
				f.br, _ = fs.ReadFile(s.fsys, name+".br")
				var buf bytes.Buffer
				zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
				_, _ = zw.Write(raw)
				_ = zw.Close()
				if buf.Len() < len(raw) {
					f.gz = buf.Bytes()
				}
			}
		}
	}
	if f != nil {
		s.files[name] = f
	}
	return f
}

func (s *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	f := s.load(name)
	policy := cacheDay
	switch {
	case f == nil && (strings.HasPrefix(name, "api/") || strings.HasPrefix(name, "assets/")):
		writeProblem(w, http.StatusNotFound, "not found")
		return
	case f == nil:
		name, policy = "index.html", cacheRevalidate
		if f = s.load(name); f == nil {
			writeProblem(w, http.StatusNotFound, "not found")
			return
		}
	case strings.HasPrefix(name, "assets/"):
		policy = cacheForever
	case strings.HasSuffix(name, ".html"):
		policy = cacheRevalidate
	}

	body, etag := f.raw, f.etag
	h := w.Header()
	if f.br != nil || f.gz != nil {
		h.Add("Vary", "Accept-Encoding")
		switch {
		case f.br != nil && acceptsEncoding(r, "br"):
			body, etag = f.br, etag+"-br"
			h.Set("Content-Encoding", "br")
		case f.gz != nil && acceptsEncoding(r, "gzip"):
			body, etag = f.gz, etag+"-gz"
			h.Set("Content-Encoding", "gzip")
		}
	}
	h.Set("Content-Type", f.ctype)
	if strings.HasPrefix(f.ctype, "text/html") {
		h.Set("Content-Security-Policy", pagePolicy)
	}
	h.Set("Cache-Control", policy)
	h.Set("ETag", `"`+etag+`"`)
	if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, `"`+etag+`"`) {
		h.Del("Content-Encoding")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func compressibleType(ctype string) bool {
	base, _, _ := strings.Cut(ctype, ";")
	base = strings.TrimSpace(base)
	return strings.HasPrefix(base, "text/") || strings.HasSuffix(base, "json") || strings.HasSuffix(base, "+xml") ||
		base == "application/javascript" || base == "application/manifest+json"
}

func acceptsEncoding(r *http.Request, enc string) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), enc) {
			continue
		}
		q := strings.TrimSpace(params)
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

type gzipResponse struct {
	http.ResponseWriter
	buf     []byte
	zw      *gzip.Writer
	status  int
	decided bool
	plain   bool
}

func (g *gzipResponse) WriteHeader(status int) {
	if g.status == 0 {
		g.status = status
	}
}

func (g *gzipResponse) Write(p []byte) (int, error) {
	if g.status == 0 {
		g.status = http.StatusOK
	}
	if !g.decided {
		g.buf = append(g.buf, p...)
		if len(g.buf) < compressMinSize {
			return len(p), nil
		}
		return len(p), g.decide(true)
	}
	if g.plain {
		return g.ResponseWriter.Write(p)
	}
	return g.zw.Write(p)
}

func (g *gzipResponse) decide(large bool) error {
	g.decided = true
	h := g.Header()
	g.plain = !large || h.Get("Content-Encoding") != "" || !compressibleType(h.Get("Content-Type")) ||
		g.status == http.StatusNoContent || g.status == http.StatusNotModified || g.status == http.StatusPartialContent
	buf := g.buf
	g.buf = nil
	if g.plain {
		g.ResponseWriter.WriteHeader(g.status)
		if len(buf) == 0 {
			return nil
		}
		_, err := g.ResponseWriter.Write(buf)
		return err
	}
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	g.ResponseWriter.WriteHeader(g.status)
	g.zw = gzipWriters.Get().(*gzip.Writer)
	g.zw.Reset(g.ResponseWriter)
	_, err := g.zw.Write(buf)
	return err
}

func (g *gzipResponse) Flush() {
	if !g.decided {
		_ = g.decide(len(g.buf) >= compressMinSize)
	}
	if g.zw != nil {
		_ = g.zw.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponse) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipResponse) finish() {
	if g.status == 0 {
		g.status = http.StatusOK
	}
	if !g.decided {
		_ = g.decide(false)
	}
	if g.zw != nil {
		_ = g.zw.Close()
		g.zw.Reset(io.Discard)
		gzipWriters.Put(g.zw)
		g.zw = nil
	}
}

func compressesAPI(r *http.Request) bool {
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/") || !acceptsEncoding(r, "gzip") {
		return false
	}
	for _, skip := range []string{"/api/v1/events", "/api/v1/files/", "/api/v1/file-links/", "/api/v1/export", "/api/v1/uploads/"} {
		if strings.HasPrefix(p, skip) {
			return false
		}
	}
	return true
}
