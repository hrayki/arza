package s3test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/hrayki/arza/apps/api/internal/storage"
)

const (
	name   = "arza-test"
	key    = "test-key"
	secret = "test-secret"
)

type Writes int32

const (
	Honoured Writes = iota
	Ignored
	NotSupported
	ReadOnly
)

type Bucket struct {
	backend    *s3mem.Backend
	s3         http.Handler
	down       atomic.Bool
	conditions atomic.Int32
	ahead      atomic.Int64
	onRequest  atomic.Pointer[func(*http.Request)]
	cutGets    atomic.Pointer[string]
	refusePuts atomic.Pointer[string]
}

type clock struct{ b *Bucket }

func (c clock) Now() time.Time {
	return time.Now().Add(time.Duration(c.b.ahead.Load())).In(time.FixedZone("GMT", 0))
}
func (c clock) Since(t time.Time) time.Duration { return c.Now().Sub(t) }

func New(t *testing.T) *Bucket {
	t.Helper()
	b := &Bucket{}
	b.backend = s3mem.New(s3mem.WithTimeSource(clock{b}))
	if err := b.backend.CreateBucket(name); err != nil {
		t.Fatal(err)
	}
	b.s3 = gofakes3.New(b.backend, gofakes3.WithTimeSource(clock{b}), gofakes3.WithTimeSkewLimit(0)).Server()
	return b
}

type Link struct {
	bucket     *Bucket
	down       atomic.Bool
	loseAnswer atomic.Pointer[func(*http.Request) bool]
}

func (b *Bucket) Link() *Link { return &Link{bucket: b} }

func (l *Link) Down(down bool) { l.down.Store(down) }

func (l *Link) LoseAnswer(to func(*http.Request) bool) { l.loseAnswer.Store(&to) }

func (l *Link) Config() storage.S3Config {
	return storage.S3Config{Endpoint: "http://bucket.test", Region: "auto", Bucket: name, AccessKeyID: key, SecretAccessKey: secret, Transport: l}
}

func (b *Bucket) Serve(t *testing.T) []string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b.down.Load() {
			panic(http.ErrAbortHandler)
		}
		b.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	return []string{"ARZA_S3_ENDPOINT=" + srv.URL, "ARZA_S3_BUCKET=" + name, "ARZA_S3_ACCESS_KEY_ID=" + key, "ARZA_S3_SECRET_ACCESS_KEY=" + secret}
}

func (b *Bucket) Down(down bool)          { b.down.Store(down) }
func (b *Bucket) Answer(c Writes)         { b.conditions.Store(int32(c)) }
func (b *Bucket) Advance(d time.Duration) { b.ahead.Add(int64(d)) }

func (b *Bucket) OnRequest(f func(*http.Request)) { b.onRequest.Store(&f) }

func (b *Bucket) CutGets(suffix string) { b.cutGets.Store(&suffix) }

func (b *Bucket) RefusePuts(suffix string) { b.refusePuts.Store(&suffix) }

func (l *Link) RoundTrip(r *http.Request) (*http.Response, error) {
	b := l.bucket
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	if l.down.Load() || b.down.Load() {
		return nil, errors.New("connection refused")
	}
	w := httptest.NewRecorder()
	if r.Body == nil {
		r.Body = http.NoBody
	}
	b.serve(w, r)
	if lose := l.loseAnswer.Load(); l.down.Load() || lose != nil && (*lose)(r) {
		return nil, io.ErrUnexpectedEOF
	}
	res := w.Result()
	res.Request = r
	return res, r.Body.Close()
}

func (b *Bucket) serve(w http.ResponseWriter, r *http.Request) {
	if f := b.onRequest.Load(); f != nil {
		(*f)(r)
	}
	r = r.Clone(r.Context())
	refused := b.refusePuts.Load()
	if r.Method == http.MethodPut && (Writes(b.conditions.Load()) == ReadOnly || refused != nil && strings.HasSuffix(r.URL.Path, *refused)) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>Access Denied.</Message></Error>`)
		return
	}
	if r.Method == http.MethodPut && (r.Header.Get("If-Match") != "" || r.Header.Get("If-None-Match") != "") {
		switch Writes(b.conditions.Load()) {
		case Ignored:
			r.Header.Del("If-Match")
			r.Header.Del("If-None-Match")
		case NotSupported:
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = io.WriteString(w, `<Error><Code>NotImplemented</Code><Message>A header you provided implies functionality that is not implemented</Message></Error>`)
			return
		}
	}
	w.Header().Set("Date", clock{b}.Now().Format(http.TimeFormat))
	if cut := b.cutGets.Load(); cut != nil && *cut != "" && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, *cut) {
		whole := httptest.NewRecorder()
		b.s3.ServeHTTP(whole, r)
		for k, v := range whole.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(whole.Code)
		body := whole.Body.Bytes()
		_, _ = w.Write(body[:len(body)/2])
		return
	}
	b.s3.ServeHTTP(w, r)
}

func (b *Bucket) Keys(t *testing.T, prefix string) []string {
	t.Helper()
	found, err := b.backend.ListBucket(name, &gofakes3.Prefix{Prefix: prefix, HasPrefix: true}, gofakes3.ListBucketPage{})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, c := range found.Contents {
		keys = append(keys, c.Key)
	}
	return keys
}

func (b *Bucket) Get(t *testing.T, key string) []byte {
	t.Helper()
	obj, err := b.backend.GetObject(name, key, nil)
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	defer obj.Contents.Close()
	data, err := io.ReadAll(obj.Contents)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (b *Bucket) Put(t *testing.T, key string, data []byte) {
	t.Helper()
	if _, err := b.backend.PutObject(name, key, map[string]string{"Last-Modified": clock{b}.Now().Format(http.TimeFormat)}, strings.NewReader(string(data)), int64(len(data)), nil); err != nil {
		t.Fatal(err)
	}
}
