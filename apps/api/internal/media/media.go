package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var ErrNotFound = errors.New("media: not found")

var ErrStorage = errors.New("media storage")

type Store interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error

	PutStream(ctx context.Context, key string, r io.Reader, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Has(ctx context.Context, key string) (bool, error)

	List(ctx context.Context, prefix string) ([]string, error)
	Move(ctx context.Context, from, to string) error
	Delete(ctx context.Context, key string) error

	Open(ctx context.Context, key string) (Reader, error)

	StartParts(ctx context.Context, key, contentType string) (string, error)
	PutPart(ctx context.Context, key, upload string, n int, r io.Reader, size int64, last bool) (string, error)
	FinishParts(ctx context.Context, key, upload string, parts []string) error
	AbortParts(ctx context.Context, key, upload string) error
}

type Reader interface {
	io.ReadSeekCloser
	Size() int64
	ModTime() time.Time
}

type Dir string

func (d Dir) at(key string) (string, error) {
	local := filepath.FromSlash(key)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("%w: key %q is outside the store", ErrStorage, key)
	}
	return filepath.Join(string(d), local), nil
}

func createPrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
}

func (d Dir) Put(_ context.Context, key string, data []byte, _ string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (d Dir) PutStream(_ context.Context, key string, r io.Reader, _ string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := createPrivate(path + ".tmp")
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(path + ".tmp")
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path + ".tmp")
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (d Dir) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	path, err := d.at(key)
	if err != nil {
		return nil, 0, ErrNotFound
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

func (d Dir) Has(_ context.Context, key string) (bool, error) {
	path, err := d.at(key)
	if err != nil {
		return false, nil
	}
	_, err = os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (d Dir) List(_ context.Context, prefix string) ([]string, error) {
	var keys []string
	root := string(d)
	start := root
	if prefix != "" {
		var err error
		if start, err = d.at(prefix); err != nil {
			return nil, err
		}
	}
	err := filepath.WalkDir(start, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(path, ".tmp") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		keys = append(keys, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(keys)
	return keys, err
}

func (d Dir) Move(_ context.Context, from, to string) error {
	src, err := d.at(from)
	if err != nil {
		return err
	}
	dst, err := d.at(to)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

func (d Dir) Delete(_ context.Context, key string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type dirFile struct {
	*os.File
	info os.FileInfo
}

func (f dirFile) Size() int64        { return f.info.Size() }
func (f dirFile) ModTime() time.Time { return f.info.ModTime() }

func (d Dir) Open(_ context.Context, key string) (Reader, error) {
	path, err := d.at(key)
	if err != nil {
		return nil, ErrNotFound
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return dirFile{f, st}, nil
}

func (d Dir) partsDir(upload string) string {
	return filepath.Join(string(d), ".uploads", filepath.Base(upload))
}

func (d Dir) StartParts(_ context.Context, _, _ string) (string, error) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	return id, os.MkdirAll(d.partsDir(id), 0o700)
}

func (d Dir) PutPart(_ context.Context, _, upload string, n int, r io.Reader, size int64, _ bool) (string, error) {
	path := filepath.Join(d.partsDir(upload), fmt.Sprint(n))
	f, err := createPrivate(path + ".tmp")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && written != size {
		err = fmt.Errorf("%w: part %d has %d bytes, expected %d", ErrStorage, n, written, size)
	}
	if err != nil {
		os.Remove(path + ".tmp")
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), os.Rename(path+".tmp", path)
}

func (d Dir) FinishParts(_ context.Context, key, upload string, parts []string) error {
	dst, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := createPrivate(dst + ".tmp")
	if err != nil {
		return err
	}
	for i := range parts {
		in, err := os.Open(filepath.Join(d.partsDir(upload), fmt.Sprint(i+1)))
		if err == nil {
			_, err = io.Copy(out, in)
			in.Close()
		}
		if err != nil {
			out.Close()
			os.Remove(dst + ".tmp")
			return err
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(dst + ".tmp")
		return err
	}
	if err := os.Rename(dst+".tmp", dst); err != nil {
		return err
	}
	return os.RemoveAll(d.partsDir(upload))
}

func (d Dir) AbortParts(_ context.Context, _, upload string) error {
	return os.RemoveAll(d.partsDir(upload))
}

var Sizes = map[string]int{"s": 342, "l": 780}

const MaxCoverPixels = 40_000_000

var KeyPattern = regexp.MustCompile(`^[0-9a-f]{40}-[sl]\.jpg$`)

func Keys(src string) map[string]string {
	sum := sha256.Sum256([]byte(src))
	h := hex.EncodeToString(sum[:20])
	out := map[string]string{}
	for size := range Sizes {
		out[size] = fmt.Sprintf("%s-%s.jpg", h, size)
	}
	return out
}

type Cacher struct {
	Store     Store
	UserAgent string
	Client    *http.Client
}

func (c *Cacher) Cache(ctx context.Context, src string) (map[string]string, error) {
	keys := Keys(src)
	if ok, err := c.has(ctx, keys); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStorage, err)
	} else if ok {
		return keys, nil
	}
	data, err := c.download(ctx, src)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", src, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxCoverPixels {
		return nil, fmt.Errorf("decode %s: %dx%d is too large for a cover", src, cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", src, err)
	}
	for size, width := range Sizes {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, resize(img, width), &jpeg.Options{Quality: 82}); err != nil {
			return nil, err
		}
		if err := c.Store.Put(ctx, keys[size], buf.Bytes(), "image/jpeg"); err != nil {
			return nil, fmt.Errorf("%w: put %s: %v", ErrStorage, keys[size], err)
		}
	}
	return keys, nil
}

func (c *Cacher) has(ctx context.Context, keys map[string]string) (bool, error) {
	for _, k := range keys {
		if ok, err := c.Store.Has(ctx, k); !ok || err != nil {
			return false, err
		}
	}
	return true, nil
}

func (c *Cacher) download(ctx context.Context, src string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: status %d", src, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return nil, err
	}

	if len(data) < 1024 {
		return nil, fmt.Errorf("download %s: placeholder image", src)
	}
	return data, nil
}

func resize(img image.Image, width int) image.Image {
	b := img.Bounds()
	if b.Dx() <= width {
		return img
	}
	height := b.Dy() * width / b.Dx()
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

func Handler(store func() Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		st := store()
		if st == nil || !KeyPattern.MatchString(key) {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("If-None-Match") == `"`+key+`"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		body, size, err := st.Get(r.Context(), key)
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "The picture couldn't be read.", http.StatusBadGateway)
			return
		}
		defer body.Close()
		h := w.Header()
		h.Set("Content-Type", "image/jpeg")
		h.Set("Content-Length", fmt.Sprint(size))
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Set("ETag", `"`+key+`"`)
		_, _ = io.Copy(w, body)
	})
}
