package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var ErrConditionFailed = errors.New("media: the object isn't the one the condition names")

type S3 struct {
	client *minio.Client
	once   *minio.Client
	bucket string
}

func NewS3(endpoint, region, bucket, accessKey, secretKey string, transport http.RoundTripper) (*S3, error) {
	if endpoint == "" {
		endpoint = "https://s3.amazonaws.com"
	}
	host := regexp.MustCompile(`^https?://`).ReplaceAllString(strings.TrimRight(endpoint, "/"), "")
	options := minio.Options{
		Creds:     credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:    !strings.HasPrefix(endpoint, "http://"),
		Region:    region,
		Transport: transport,
	}
	c, err := minio.New(host, &options)
	if err != nil {
		return nil, err
	}
	options.MaxRetries = 1
	once, err := minio.New(host, &options)
	if err != nil {
		return nil, err
	}
	return &S3{client: c, once: once, bucket: bucket}, nil
}

func answered(err error) minio.ErrorResponse {
	var res minio.ErrorResponse
	errors.As(err, &res)
	return res
}

func Refused(err error) bool {
	code := answered(err).StatusCode
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests ||
		code == http.StatusNotImplemented
}

func Unsupported(err error) bool {
	code := answered(err).StatusCode
	return code == http.StatusNotImplemented || code == http.StatusBadRequest
}

type Stamped struct {
	Data []byte
	Tag  string
	Age  time.Duration
}

const maxStamped = 1 << 20

func (s *S3) GetStamped(ctx context.Context, key string) (Stamped, error) {
	body, info, header, err := minio.Core{Client: s.client}.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		if answered(err).Code == minio.NoSuchKey {
			return Stamped{}, ErrNotFound
		}
		return Stamped{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxStamped))
	if err != nil {
		return Stamped{}, err
	}
	out := Stamped{Data: data, Tag: info.ETag}
	if now, err := http.ParseTime(header.Get("Date")); err == nil && !info.LastModified.IsZero() {
		out.Age = max(0, now.Sub(info.LastModified))
	}
	return out, nil
}

func (s *S3) PutIf(ctx context.Context, key string, data []byte, tag string) (string, error) {
	opts := minio.PutObjectOptions{ContentType: "application/json", CacheControl: "no-store"}
	if tag == "" {
		opts.SetMatchETagExcept("*")
	} else {
		opts.SetMatchETag(tag)
	}
	info, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), opts)
	switch code := answered(err).Code; {
	case code == minio.PreconditionFailed, code == "ConditionalRequestConflict", tag != "" && code == minio.NoSuchKey:
		return "", ErrConditionFailed
	}
	return info.ETag, err
}

func (s *S3) PutOnce(ctx context.Context, key string, data []byte) error {
	_, err := s.once.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: "application/json", CacheControl: "no-store"})
	return err
}

func (s *S3) PutFile(ctx context.Context, key, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	_, err = s.client.PutObject(ctx, s.bucket, key, f, st.Size(), minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}

func (s *S3) GetFile(ctx context.Context, key, path string) error {
	body, size, err := s.Get(ctx, key)
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := createPrivate(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, body)
	if err == nil && n != size {
		err = fmt.Errorf("%s stopped after %d of %d bytes", key, n, size)
	}
	return errors.Join(err, f.Close())
}

func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType, CacheControl: "public, max-age=31536000, immutable"})
	return err
}

func (s *S3) PutStream(ctx context.Context, key string, r io.Reader, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, uncut{r}, -1,
		minio.PutObjectOptions{ContentType: contentType, PartSize: 16 << 20})
	return err
}

type uncut struct{ r io.Reader }

func (u uncut) Read(p []byte) (int, error) {
	n, err := u.r.Read(p)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = fmt.Errorf("the content was cut short: %w", err)
	}
	return n, err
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

func (s *S3) List(ctx context.Context, prefix string) iter.Seq2[Stored, error] {
	return func(yield func(Stored, error) bool) {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
			if !yield(Stored{obj.Key, obj.LastModified}, obj.Err) || obj.Err != nil {
				return
			}
		}
	}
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

func (s *S3) PutPart(ctx context.Context, key, upload string, n int, r io.Reader, size int64) (string, error) {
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
	err := minio.Core{Client: s.client}.AbortMultipartUpload(ctx, s.bucket, key, upload)
	if answered(err).Code == minio.NoSuchUpload {
		return nil
	}
	return err
}

func (s *S3) Unfinished(ctx context.Context) ([]Unfinished, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var out []Unfinished
	for u := range s.client.ListIncompleteUploads(ctx, s.bucket, "files/", true) {
		if u.Err != nil {
			return nil, u.Err
		}
		out = append(out, Unfinished{Key: u.Key, Upload: u.UploadID, Started: u.Initiated})
	}
	return out, nil
}
