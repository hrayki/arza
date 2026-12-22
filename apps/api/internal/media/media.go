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
	"io/fs"
	"iter"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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
	List(ctx context.Context, prefix string) iter.Seq2[Stored, error]
	Delete(ctx context.Context, key string) error
	Open(ctx context.Context, key string) (Reader, error)

	StartParts(ctx context.Context, key, contentType string) (string, error)
	PutPart(ctx context.Context, key, upload string, n int, r io.Reader, size int64) (string, error)
	FinishParts(ctx context.Context, key, upload string, parts []string) error
	AbortParts(ctx context.Context, key, upload string) error
	Unfinished(ctx context.Context) ([]Unfinished, error)
}

type Stored struct {
	Key     string
	Changed time.Time
}

type Unfinished struct {
	Key, Upload string
	Started     time.Time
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

const Partial = ".tmp"

func whole(path string, fill func(io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "*"+Partial)
	if err != nil {
		return err
	}
	err = errors.Join(fill(f), f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (d Dir) Put(ctx context.Context, key string, data []byte, contentType string) error {
	return d.PutStream(ctx, key, bytes.NewReader(data), contentType)
}

func (d Dir) PutStream(_ context.Context, key string, r io.Reader, _ string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	return whole(path, func(w io.Writer) error {
		_, err := io.Copy(w, r)
		return err
	})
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

func (d Dir) List(_ context.Context, prefix string) iter.Seq2[Stored, error] {
	return func(yield func(Stored, error) bool) {
		err := filepath.WalkDir(string(d), func(path string, e fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if e.IsDir() {
				if e.Name() == partsFolder {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(string(d), path)
			if err != nil {
				return err
			}
			info, err := e.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if key := filepath.ToSlash(rel); strings.HasPrefix(key, prefix) && !yield(Stored{key, info.ModTime()}, nil) {
				return filepath.SkipAll
			}
			return nil
		})
		if err != nil {
			yield(Stored{}, err)
		}
	}
}

func (d Dir) Delete(_ context.Context, key string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dir := filepath.Dir(path); dir != string(d) {
		os.Remove(dir)
	}
	return nil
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

const partsFolder = ".uploads"

func (d Dir) partsDir(upload string) string {
	return filepath.Join(string(d), partsFolder, filepath.Base(upload))
}

func (d Dir) StartParts(_ context.Context, _, _ string) (string, error) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	return id, os.MkdirAll(d.partsDir(id), 0o700)
}

func (d Dir) PutPart(_ context.Context, _, upload string, n int, r io.Reader, size int64) (string, error) {
	h := sha256.New()
	err := whole(filepath.Join(d.partsDir(upload), fmt.Sprint(n)), func(w io.Writer) error {
		written, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(r, size))
		if err == nil && written != size {
			err = fmt.Errorf("%w: part %d has %d bytes, expected %d", ErrStorage, n, written, size)
		}
		return err
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func (d Dir) FinishParts(_ context.Context, key, upload string, parts []string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	return whole(path, func(w io.Writer) error {
		for i := range parts {
			if err := appendTo(w, filepath.Join(d.partsDir(upload), fmt.Sprint(i+1))); err != nil {
				return err
			}
		}
		return nil
	})
}

func appendTo(w io.Writer, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(w, in)
	return err
}

func (d Dir) AbortParts(_ context.Context, _, upload string) error {
	return os.RemoveAll(d.partsDir(upload))
}

func (d Dir) Unfinished(_ context.Context) ([]Unfinished, error) {
	entries, err := os.ReadDir(filepath.Join(string(d), partsFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var out []Unfinished
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Unfinished{Upload: e.Name(), Started: info.ModTime()})
	}
	return out, nil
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
