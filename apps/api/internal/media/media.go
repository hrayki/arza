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

	"github.com/hrayki/arza/apps/api/internal/netguard"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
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

func (d Dir) Put(_ context.Context, key string, data []byte, _ string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (d Dir) PutStream(_ context.Context, key string, r io.Reader, _ string) error {
	path, err := d.at(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path + ".tmp")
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
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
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
	return id, os.MkdirAll(d.partsDir(id), 0o755)
}

func (d Dir) PutPart(_ context.Context, _, upload string, n int, r io.Reader, size int64, _ bool) (string, error) {
	path := filepath.Join(d.partsDir(upload), fmt.Sprint(n))
	f, err := os.Create(path + ".tmp")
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
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst + ".tmp")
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

type S3 struct {
	client *minio.Client
	bucket string
}

func NewS3(endpoint, region, bucket, accessKey, secretKey string) (*S3, error) {
	if endpoint == "" {
		endpoint = "https://s3.amazonaws.com"
	}
	host := regexp.MustCompile(`^https?://`).ReplaceAllString(strings.TrimRight(endpoint, "/"), "")
	c, err := minio.New(host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: !strings.HasPrefix(endpoint, "http://"),
		Region: region,
	})
	if err != nil {
		return nil, err
	}
	return &S3{client: c, bucket: bucket}, nil
}

func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType, CacheControl: "public, max-age=31536000, immutable"})
	return err
}

func (s *S3) PutStream(ctx context.Context, key string, r io.Reader, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, -1,
		minio.PutObjectOptions{ContentType: contentType, PartSize: 16 << 20})
	return err
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, err
	}
	st, err := obj.Stat()
	if err != nil {
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	return obj, st.Size, nil
}

func (s *S3) Has(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *S3) List(ctx context.Context, prefix string) ([]string, error) {
	var keys []string
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		keys = append(keys, obj.Key)
	}
	sort.Strings(keys)
	return keys, nil
}

func (s *S3) Move(ctx context.Context, from, to string) error {
	if _, err := s.client.CopyObject(ctx, minio.CopyDestOptions{Bucket: s.bucket, Object: to},
		minio.CopySrcOptions{Bucket: s.bucket, Object: from}); err != nil {
		return err
	}
	return s.Delete(ctx, from)
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

type s3Object struct {
	*minio.Object
	info minio.ObjectInfo
}

func (o s3Object) Size() int64        { return o.info.Size }
func (o s3Object) ModTime() time.Time { return o.info.LastModified }

func (s *S3) Open(ctx context.Context, key string) (Reader, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	st, err := obj.Stat()
	if err != nil {
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s3Object{obj, st}, nil
}

func (s *S3) StartParts(ctx context.Context, key, contentType string) (string, error) {
	return minio.Core{Client: s.client}.NewMultipartUpload(ctx, s.bucket, key,
		minio.PutObjectOptions{ContentType: contentType, CacheControl: "public, max-age=31536000, immutable"})
}

func (s *S3) PutPart(ctx context.Context, key, upload string, n int, r io.Reader, size int64, _ bool) (string, error) {
	part, err := minio.Core{Client: s.client}.PutObjectPart(ctx, s.bucket, key, upload, n, r, size, minio.PutObjectPartOptions{})
	return part.ETag, err
}

func (s *S3) FinishParts(ctx context.Context, key, upload string, parts []string) error {
	done := make([]minio.CompletePart, len(parts))
	for i, etag := range parts {
		done[i] = minio.CompletePart{PartNumber: i + 1, ETag: etag}
	}
	_, err := minio.Core{Client: s.client}.CompleteMultipartUpload(ctx, s.bucket, key, upload, done, minio.PutObjectOptions{})
	return err
}

func (s *S3) AbortParts(ctx context.Context, key, upload string) error {
	return minio.Core{Client: s.client}.AbortMultipartUpload(ctx, s.bucket, key, upload)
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
	client := c.Client
	if client == nil {

		client = imageClient
	}
	res, err := client.Do(req)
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

var imageClient = netguard.Client(0)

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
			http.Error(w, "media unavailable", http.StatusBadGateway)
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
