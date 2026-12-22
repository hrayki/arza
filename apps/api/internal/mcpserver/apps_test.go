package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func testService(t *testing.T) (*service.Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mainDB.Close() })
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(mainDB)
	return service.New(config.Config{DataDir: dir}, st, mgr, live.NewHub(), nil), st
}

var owner = domain.WithPrincipal(context.Background(), domain.Principal{
	Username: "dev", CanWrite: true, Actor: domain.Actor{Kind: domain.ActorUser, ID: "dev", Label: "dev"},
})

func ai(canWrite bool) context.Context {
	return domain.WithPrincipal(context.Background(), domain.Principal{
		Username: "dev", CanWrite: canWrite, Actor: domain.Actor{Kind: domain.ActorClient, Label: "test-ai"},
	})
}

func connect(t *testing.T, svc *service.Service, canWrite, apps bool) *mcp.ClientSession {
	t.Helper()
	h := NewHandler(svc, "test")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := domain.PrincipalFrom(ai(canWrite))
		r.Header.Set("Authorization", "Bearer test")
		h.ServeHTTP(w, r.WithContext(domain.WithPrincipal(r.Context(), p)))
	}))
	t.Cleanup(ts.Close)
	caps := &mcp.ClientCapabilities{}
	if apps {
		caps.AddExtension(appsExtension, map[string]any{"mimeTypes": []string{appMIME}})
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ClientOptions{Capabilities: caps})
	s, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func create(t *testing.T, svc *service.Service, typ, title string, props map[string]any) *domain.Entity {
	t.Helper()
	e, err := svc.CreateEntity(owner, service.CreateEntityInput{Type: typ, Title: title, Properties: props})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func lock(t *testing.T, svc *service.Service, e *domain.Entity) {
	t.Helper()
	yes := true
	if _, err := svc.UpdateEntity(owner, e.ID, service.UpdateEntityInput{Locked: &yes}); err != nil {
		t.Fatal(err)
	}
}

func TestViewsAreOfferedOnlyToHostsThatRenderThem(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()

	apps := connect(t, svc, true, true)
	if _, ok := apps.InitializeResult().Capabilities.Extensions[appsExtension]; !ok {
		t.Fatalf("server does not declare %s: %+v", appsExtension, apps.InitializeResult().Capabilities)
	}
	tools, err := apps.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	views := map[string]string{}
	appOnlyTools := 0
	for _, tool := range tools.Tools {
		ui, _ := tool.Meta["ui"].(map[string]any)
		if vis, _ := ui["visibility"].([]any); len(vis) == 1 && vis[0] == "app" {
			appOnlyTools++
			continue
		}
		if uri, _ := ui["resourceUri"].(string); uri != "" {
			views[tool.Name] = uri
		}
	}
	if views["search_catalog"] != pickerURI || views["set_series"] != seriesURI || appOnlyTools != 1 {
		t.Fatalf("views %v, app-only tools %d", views, appOnlyTools)
	}
	for _, uri := range views {
		res, err := apps.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			t.Fatalf("read %s: %v", uri, err)
		}
		c := res.Contents[0]
		ui, _ := c.Meta["ui"].(map[string]any)
		if c.MIMEType != appMIME || !strings.HasPrefix(c.Text, "<!doctype html>") || ui["csp"] == nil {
			t.Fatalf("%s reads back as %q with meta %v", uri, c.MIMEType, c.Meta)
		}
	}

	plain := connect(t, svc, true, false)
	tools, err = plain.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if appOnly(tool) || tool.Name == "series_members" {
			t.Fatalf("a host without apps is offered the app-only tool %s", tool.Name)
		}
	}
	resources, err := plain.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range resources.Resources {
		if strings.HasPrefix(r.URI, "ui://") {
			t.Fatalf("a host without apps is offered %s", r.URI)
		}
	}
}

func TestPickerDataHidesLockedTitlesAndKnowsTheScope(t *testing.T) {
	svc, st := testService(t)
	kept := create(t, svc, "book", "Kept", map[string]any{"status": "in_progress"})
	hidden := create(t, svc, "book", "Hidden", nil)
	for id, ext := range map[*domain.Entity]string{kept: "OL1W", hidden: "OL2W"} {
		if err := st.Change(owner, domain.Server, func(tx *store.Tx) error { return tx.SetExternalID(owner, id.ID, "openlibrary", ext) }); err != nil {
			t.Fatal(err)
		}
	}
	lock(t, svc, hidden)
	results := []catalog.Result{{Provider: "openlibrary", ID: "OL1W"}, {Provider: "openlibrary", ID: "OL2W"}, {Provider: "openlibrary", ID: "OL3W"}}

	for _, canWrite := range []bool{true, false} {
		out, err := pickerMeta(ai(canWrite), svc, results)
		if err != nil {
			t.Fatal(err)
		}
		meta := out[pickerMetaKey].(map[string]any)
		inLibrary := meta["in_library"].(map[string]service.LibraryTitle)
		if meta["can_add"] != canWrite {
			t.Fatalf("can_add is %v for a token that can write: %v", meta["can_add"], canWrite)
		}
		if _, ok := inLibrary["OL2W"]; ok || len(inLibrary) != 1 {
			t.Fatalf("view data for an AI: %v", inLibrary)
		}
		if got := inLibrary["OL1W"]; got.Status != "in_progress" || got.ID != kept.ID {
			t.Fatalf("kept title: %v", got)
		}
	}
}

func TestSeriesViewHidesLockedMembersAndShowsCachedCovers(t *testing.T) {
	svc, st := testService(t)
	books := []*domain.Entity{
		create(t, svc, "book", "One", nil), create(t, svc, "book", "Two", nil), create(t, svc, "book", "Three", nil),
	}
	img := image.NewRGBA(image.Rect(0, 0, 342, 513))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	keys := media.Keys("https://covers.example/one.jpg")
	if err := svc.Storage().Files().Put(owner, keys["s"], buf.Bytes(), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if err := st.Change(owner, domain.Server, func(tx *store.Tx) error {
		return tx.SetMetadata(owner, books[0].ID, map[string]any{"poster": keys}, "test")
	}); err != nil {
		t.Fatal(err)
	}
	ser := create(t, svc, "series", "Trilogy", map[string]any{"kind": "book"})
	entries := []service.SeriesEntryInput{{ID: books[0].ID, Label: "Book 1"}, {ID: books[1].ID}, {ID: books[2].ID}}
	if _, err := svc.SetSeriesItems(owner, ser.ID, entries); err != nil {
		t.Fatal(err)
	}
	lock(t, svc, books[1])

	for _, canWrite := range []bool{true, false} {
		view, err := seriesMembers(ai(canWrite), svc, ser.ID)
		if err != nil {
			t.Fatal(err)
		}
		if view.CanEdit != canWrite || len(view.Members) != 2 || view.Members[0].ID != books[0].ID || view.Members[1].ID != books[2].ID {
			t.Fatalf("series view for an AI (write %v): %+v", canWrite, view)
		}
		if !strings.HasPrefix(view.Members[0].Cover, "data:image/jpeg;base64,") || len(view.Members[0].Cover) > 8000 || view.Members[0].Label != "Book 1" {
			t.Fatalf("first member: label %q, cover %d bytes", view.Members[0].Label, len(view.Members[0].Cover))
		}
	}

	before, err := svc.ListActivity(owner, nil, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := connect(t, svc, false, true).CallTool(context.Background(), &mcp.CallToolParams{Name: "set_series", Arguments: map[string]any{"id": ser.ID.String()}})
	if err != nil || res.IsError {
		t.Fatalf("a read-only token opening the series view: %v %+v", err, res)
	}
	var shown service.SeriesChangeResult
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &shown); err != nil || shown.Members != 2 {
		t.Fatalf("set_series with only id: %v %+v", err, shown)
	}
	after, err := svc.ListActivity(owner, nil, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("set_series with only id recorded activity: %d entries, then %d", len(before), len(after))
	}
}
