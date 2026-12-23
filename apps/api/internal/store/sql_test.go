package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"modernc.org/sqlite"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/largetest"
	"github.com/hrayki/arza/apps/api/internal/store"
	"github.com/hrayki/arza/apps/api/internal/testtools"
)

var errUndo = errors.New("undo this call")

const sqliteError = 1

type caller struct {
	t        *testing.T
	store    *store.Store
	heard    *testtools.Statements
	ids      []uuid.UUID
	accepted map[string]bool
}

func (c *caller) sample(typ reflect.Type, turn int) reflect.Value {
	v := reflect.New(typ).Elem()
	if turn == 0 {
		if typ.Kind() == reflect.Pointer && typ.Elem().Kind() == reflect.Struct && typ.Elem() != reflect.TypeFor[time.Time]() {
			return reflect.New(typ.Elem())
		}
		return v
	}
	switch v.Addr().Interface().(type) {
	case *uuid.UUID:
		return reflect.ValueOf(c.ids[turn%len(c.ids)])
	case *time.Time:
		return reflect.ValueOf(time.Now())
	case *domain.FileSort:
		sorts := domain.FileSort("").Values()
		return reflect.ValueOf(domain.FileSort(sorts[turn%len(sorts)]))
	case *domain.TaskWhen:
		groups := domain.TaskWhen("").Values()
		return reflect.ValueOf(domain.TaskWhen(groups[turn%len(groups)]))
	}
	switch typ.Kind() {
	case reflect.Bool:
		v.SetBool(turn%2 == 1)
	case reflect.Int, reflect.Int64:
		v.SetInt(int64(turn % 3))
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.String:
		words := []string{"note", "music", string(domain.RelationInSeries), "harbor", "habror", "series", "created", string(domain.RelationInPlaylist), "read_only"}
		v.SetString(words[turn%len(words)])
	case reflect.Pointer:
		v.Set(reflect.New(typ.Elem()))
		v.Elem().Set(c.sample(typ.Elem(), turn))
	case reflect.Slice:
		v.Set(reflect.Append(v, c.sample(typ.Elem(), turn), c.sample(typ.Elem(), turn+1)))
	case reflect.Map:
		v.Set(reflect.MakeMap(typ))
		v.SetMapIndex(c.sample(typ.Key(), turn), c.sample(typ.Elem(), turn))
	case reflect.Interface:
		if typ.NumMethod() == 0 {
			v.Set(reflect.ValueOf("text"))
		}
	case reflect.Struct:
		for i := range typ.NumField() {
			if v.Field(i).CanSet() {
				v.Field(i).Set(c.sample(typ.Field(i).Type, turn))
			}
		}
	case reflect.Func:
		v.Set(reflect.MakeFunc(typ, func([]reflect.Value) []reflect.Value {
			out := make([]reflect.Value, typ.NumOut())
			for i := range out {
				out[i] = reflect.Zero(typ.Out(i))
			}
			return out
		}))
	}
	return v
}

func (c *caller) check(who string, ran []testtools.Statement) {
	for _, s := range ran {
		var refused *sqlite.Error
		if errors.As(s.Err, &refused) && refused.Code()&0xff == sqliteError {
			c.t.Fatalf("%s runs SQL the database doesn't understand: %v\n%s", who, s.Err, s.SQL)
		}
		c.accepted[s.SQL] = true
	}
}

func (c *caller) call(on any, turn int, each func(method string, ran []testtools.Statement)) {
	target := reflect.ValueOf(on)
	for i := range target.NumMethod() {
		name, method := target.Type().Method(i).Name, target.Method(i)
		if method.Type().NumIn() == 0 || method.Type().In(0) != reflect.TypeFor[context.Context]() {
			continue
		}
		args := []reflect.Value{reflect.ValueOf(context.Background())}
		for n := 1; n < method.Type().NumIn(); n++ {
			args = append(args, c.sample(method.Type().In(n), turn))
		}
		c.check("setting up", c.heard.Take())
		if method.Type().IsVariadic() {
			method.CallSlice(args)
		} else {
			method.Call(args)
		}
		ran := c.heard.Take()
		c.check(fmt.Sprintf("%T.%s", on, name), ran)
		each(name, ran)
	}
}

var hidesOtherwise = map[string]string{
	"InsertEntity":       "adds an item; the folder and the items it names are checked first, when it has any",
	"BuiltinFolder":      "finds a folder's id, then reads it with GetEntity",
	"IsAncestor":         "answers yes or no about ids the caller has",
	"AnyLocked":          "asks whether the ids are locked",
	"LastDeletion":       "reads activity by an id",
	"MarkActivityUndone": "marks what GetActivity or LastDeletion just gave",
	"FindByExternalID":   "says whether it may be seen, and looks for a visible one when it may not",
}

var (
	readsItems = regexp.MustCompile(`\b(FROM|JOIN|INTO|UPDATE) (entities|entities_fts|entities_trgm|file_texts|article_copies|activity|notifications|relations|external_ids|music_listens)\b`)
	hidesItems = regexp.MustCompile(`WITH RECURSIVE above\(`)

	asksAboutItems = regexp.MustCompile(`(?s)^SELECT e\.id FROM entities e WHERE e\.id IN \(SELECT value FROM json_each\(\?\)\) AND .*WITH RECURSIVE above\(`)
)

func TestEveryStatementRunsAndHidesWhatIsLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.New(d).Admin(context.Background(), domain.Server, func(tx *store.Admin) error {
		for _, name := range []string{"music", "photos"} {
			if err := tx.InsertEntity(context.Background(), &domain.Entity{ID: domain.NewID(), Type: "file_folder", Title: name, Metadata: map[string]any{"builtin": name}}); err != nil {
				return err
			}
		}
		return largetest.Fill(context.Background(), tx, largetest.Size{Photos: 6, Files: 6, Notes: 20, Scheduled: 6, Titles: 24, Episodes: 20, Tracks: 12, Listens: 12, Activity: 12})
	}); err != nil {
		t.Fatal(err)
	}
	ids := oneOfEach(t, d)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	listened, heard := testtools.Listen(t, path)
	c := &caller{t: t, store: store.New(listened), heard: heard, ids: ids, accepted: map[string]bool{}}

	ai := domain.Principal{Actor: domain.Actor{Kind: domain.ActorClient, ID: "client", Label: "Client"}, CanWrite: true}
	ran := func(string, []testtools.Statement) {}
	told := map[string]bool{}
	hides := func(method string, ran []testtools.Statement) {
		if hidesOtherwise[method] != "" {
			return
		}
		for _, s := range ran {
			if asksAboutItems.MatchString(s.SQL) {
				return
			}
			if hidesItems.MatchString(s.SQL) || !readsItems.MatchString(s.SQL) || told[method] {
				continue
			}
			told[method] = true
			t.Errorf("%s reaches items without asking whether an AI client may see them. Use q.sees, q.seesInScan or q.reach first:\n%s", method, s.SQL)
		}
	}
	for turn := range len(ids) + 1 {
		for _, who := range []domain.Principal{domain.Server, ai} {
			each := ran
			if !who.SeesLocked() {
				each = hides
			}
			c.call(c.store.For(who), turn, each)
			inside := func(run func(tx *store.Admin)) {
				t.Helper()
				if err := c.store.Admin(context.Background(), who, func(tx *store.Admin) error { run(tx); return errUndo }); !errors.Is(err, errUndo) {
					t.Fatal(err)
				}
			}
			inside(func(tx *store.Admin) { c.call(&tx.Tx, turn, each) })
			if who.SeesLocked() {
				inside(func(tx *store.Admin) { c.call(tx, turn, ran) })
			}
		}
	}
	c.rareCases(ai)
	if err := c.store.Frozen(context.Background(), func(lib *store.Whole) error { c.call(lib, 1, ran); return nil }); err != nil {
		t.Fatal(err)
	}
	c.check("Store.Frozen", heard.Take())
	c.everyLiteralRan()
}

func (c *caller) rareCases(ai domain.Principal) {
	ctx := context.Background()
	if err := c.store.Admin(ctx, domain.Server, func(tx *store.Admin) error {
		artist := &domain.Entity{ID: domain.NewID(), Type: "artist", Title: "Artist"}
		locked := &domain.Entity{ID: domain.NewID(), Type: "movie", Title: "Hidden", Locked: true}
		file := &domain.Entity{ID: domain.NewID(), Type: "file", Title: "a.txt", Metadata: map[string]any{"key": "a"}}
		var seen *store.KnownTitle
		for _, step := range []func() error{
			func() error { return tx.InsertEntity(ctx, artist) },
			func() error {
				return tx.As(ai).InsertEntity(ctx, &domain.Entity{ID: domain.NewID(), Type: "album", Title: "Album", Properties: map[string]any{"artist": artist.ID.String()}})
			},
			func() error { return tx.InsertEntity(ctx, locked) },
			func() error { return tx.SetExternalID(ctx, locked.ID, "catalog", "1") },
			func() (err error) { seen, err = tx.As(ai).FindByExternalID(ctx, "catalog", "1"); return err },
			func() error { return tx.InsertEntity(ctx, file) },
			func() error { return tx.ChangeContent(ctx, file.ID, "a", func(map[string]any) error { return nil }) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		if seen != nil {
			c.t.Errorf("an AI client learns that a locked title is here: %+v", seen)
		}
		return errUndo
	}); !errors.Is(err, errUndo) {
		c.t.Fatal(err)
	}
	if _, err := c.store.Mark(ctx); err != nil {
		c.t.Fatal(err)
	}
	c.check("a rare case", c.heard.Take())
}

func oneOfEach(t *testing.T, d *sql.DB) (ids []uuid.UUID) {
	t.Helper()
	rows, err := d.Query(`SELECT min(id) FROM entities WHERE locked = 0 GROUP BY type, deleted_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

var looksLikeSQL = regexp.MustCompile(`(?i)^\s*(select|insert|update|delete|with|pragma|create|order by|and|where|join)\s`)

func (c *caller) everyLiteralRan() {
	c.t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		c.t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			c.t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.StructType:
				return false
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					c.literalRan(fset.Position(n.Pos()), n.Value)
				}
			}
			return true
		})
	}
}

func (c *caller) literalRan(at token.Position, literal string) {
	text, err := strconv.Unquote(literal)
	if err != nil {
		c.t.Fatal(err)
	}
	if !strings.HasPrefix(literal, "`") {
		if looksLikeSQL.MatchString(text) {
			c.t.Errorf("%s: write SQL between backquotes, so this test sees it: %s", at, literal)
		}
		return
	}
	for ran := range c.accepted {
		if strings.Contains(ran, text) {
			return
		}
	}
	c.t.Errorf("%s: this SQL never ran, so a mistake in it would show only in use:\n%s", at, text)
}
