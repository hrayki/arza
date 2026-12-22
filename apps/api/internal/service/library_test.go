package service

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

var owner = domain.WithPrincipal(context.Background(), domain.Principal{
	Username: "owner", Actor: domain.Actor{Kind: domain.ActorUser, ID: "owner", Label: "owner"}, CanWrite: true,
})

type testLibrary struct {
	*Service
	t  *testing.T
	db *sql.DB
}

func newLibrary(t *testing.T) *testLibrary {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	l := &testLibrary{New(config.Config{DataDir: dir}, store.New(d), mgr, live.NewHub(), nil), t, d}
	l.catalogs = nil
	l.ok(l.EnsureBuiltins(context.Background()))
	return l
}

func (l *testLibrary) ok(err error) {
	l.t.Helper()
	if err != nil {
		l.t.Fatal(err)
	}
}

func (l *testLibrary) trash(id uuid.UUID) {
	l.t.Helper()
	_, err := l.DeleteEntity(owner, id)
	l.ok(err)
}

func (l *testLibrary) sql(query string, args ...any) {
	l.t.Helper()
	_, err := l.db.Exec(query, args...)
	l.ok(err)
}

func (l *testLibrary) one(query string, args ...any) string {
	l.t.Helper()
	var out sql.NullString
	l.ok(l.db.QueryRow(query, args...).Scan(&out))
	return out.String
}

func (l *testLibrary) refuse(table string) (allow func()) {
	l.t.Helper()
	l.sql(`CREATE TRIGGER refused BEFORE INSERT ON ` + table + ` BEGIN SELECT RAISE(ABORT, 'the disk is full'); END`)
	return func() { l.sql(`DROP TRIGGER refused`) }
}

func (l *testLibrary) blobKeys() string {
	l.t.Helper()
	var keys []string
	for blob, err := range l.blobs.List(owner, "") {
		l.ok(err)
		keys = append(keys, blob.Key)
	}
	return strings.Join(keys, " ")
}

func (l *testLibrary) item(typ domain.Type, title string, props map[string]any) *domain.Entity {
	l.t.Helper()
	e, err := l.CreateEntity(owner, CreateEntityInput{Type: typ, Title: title, Properties: props})
	l.ok(err)
	return e
}

func (l *testLibrary) upload(name string, data []byte) *domain.Entity {
	l.t.Helper()
	photos, err := l.builtinRoot(owner, domain.BuiltinPhotos)
	l.ok(err)
	e, _, err := l.UploadFile(owner, name, "", bytes.NewReader(data), int64(len(data)), &photos)
	l.ok(err)
	return e
}

func (l *testLibrary) read(id uuid.UUID) *domain.Entity {
	l.t.Helper()
	l.ok(l.readFile(owner, id))
	return l.get(id)
}

func (l *testLibrary) get(id uuid.UUID) *domain.Entity {
	l.t.Helper()
	e, err := l.GetEntity(owner, id)
	l.ok(err)
	return e
}

func (l *testLibrary) last(id uuid.UUID) domain.Activity {
	l.t.Helper()
	list, err := l.ListActivity(owner, domain.ActivityFilter{EntityID: &id}, 1, 0)
	l.ok(err)
	return list[0]
}

func picture(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{uint8(x * 255 / width), uint8(y * 255 / height), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type troubledStore struct {
	media.Store
	trouble string
}

var errTrouble = errors.New("the storage doesn't answer")

func (s *troubledStore) PutStream(ctx context.Context, key string, r io.Reader, mime string) error {
	if s.trouble != "" && strings.Contains(key, s.trouble) {
		return errTrouble
	}
	return s.Store.PutStream(ctx, key, r, mime)
}

type shelf struct {
	kind    catalog.Kind
	title   func() *catalog.Title
	edition *catalog.Edition
}

func (s *shelf) Name() string                 { return "shelf" }
func (s *shelf) Supports(k catalog.Kind) bool { return k == s.kind }
func (s *shelf) Search(context.Context, string, catalog.Kind) ([]catalog.Result, error) {
	return nil, nil
}
func (s *shelf) Fetch(context.Context, catalog.Kind, string) (*catalog.Title, error) {
	return s.title(), nil
}
func (s *shelf) Editions(context.Context, string) ([]catalog.Edition, error) { return nil, nil }
func (s *shelf) Edition(context.Context, string) (*catalog.Edition, error)   { return s.edition, nil }

func after(d time.Duration) time.Time { return time.Now().Add(d) }

func mustID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
