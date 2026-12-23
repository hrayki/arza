package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func fileBytes(t *testing.T, svc *service.Service, id uuid.UUID) string {
	t.Helper()
	blob, err := svc.FileVariant(userCtx("dev"), id, "content")
	if err != nil {
		t.Fatal(err)
	}
	defer blob.Body.Close()
	b, _ := io.ReadAll(blob.Body)
	return string(b)
}

func TestAIEditsATextFileWithoutLosingAChange(t *testing.T) {
	svc, _ := newTestService(t)
	ai := aiCtx("Claude")
	f, _, err := svc.CreateFileFromContent(ai, service.CreateFileInput{Name: "plan.md", Content: "alpha\nbeta\n"})
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.ReadFileText(ai, f.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	read := page.Version
	if _, err := svc.EditText(ai, f.ID, service.FileEditInput{OldText: "beta", NewText: "gamma"}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if got := fileBytes(t, svc, f.ID); got != "alpha\ngamma\n" {
		t.Fatalf("after replace: %q", got)
	}
	if _, err := svc.EditText(ai, f.ID, service.FileEditInput{Mode: "overwrite", NewText: "lost"}); err == nil {
		t.Fatal("overwrote a file without saying which version it read")
	}
	var conflict *domain.ConflictError
	if _, err := svc.EditText(ai, f.ID, service.FileEditInput{Mode: "overwrite", NewText: "lost", Version: &read}); !errors.As(err, &conflict) {
		t.Fatalf("overwrote a file changed since it was read: %v", err)
	}
	if got := fileBytes(t, svc, f.ID); got != "alpha\ngamma\n" {
		t.Fatalf("a refused overwrite changed the file: %q", got)
	}
	cur := conflict.Current
	if _, err := svc.EditText(ai, f.ID, service.FileEditInput{Mode: "overwrite", NewText: "fresh\n", Version: &cur}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	acts, err := svc.ListActivity(ai, domain.ActivityFilter{EntityID: &f.ID, Action: domain.ActionUpdated}, 1, 0)
	if err != nil || len(acts) != 1 {
		t.Fatalf("the overwrite isn't in activity: %+v %v", acts, err)
	}
	if err := svc.UndoActivity(ai, acts[0].ID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got := fileBytes(t, svc, f.ID); got != "alpha\ngamma\n" {
		t.Fatalf("undo didn't bring the content back: %q", got)
	}
	if _, err := svc.ReadFileText(ai, f.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	if res, err := svc.Search(userCtx("dev"), "gamma", []domain.Type{"file"}, "", 5); err != nil || len(res) != 1 {
		t.Fatalf("search doesn't find the restored text: %+v %v", res, err)
	}

	locked, err := svc.CreateEntity(userCtx("dev"), service.CreateEntityInput{Type: "file_folder", Title: "Private", Locked: true})
	if err != nil {
		t.Fatal(err)
	}
	hidden, _, err := svc.CreateFileFromContent(userCtx("dev"), service.CreateFileInput{Name: "diary.txt", Content: "secret", FolderID: &locked.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EditText(ai, hidden.ID, service.FileEditInput{Mode: "append", NewText: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("AI edited a file in a locked folder: %v", err)
	}
	missing := domain.NewID()
	for name, reach := range map[string]func(file, folder uuid.UUID) service.CreateFileInput{
		"copy": func(file, _ uuid.UUID) service.CreateFileInput { return service.CreateFileInput{CopyOf: &file} },
		"zip": func(_, folder uuid.UUID) service.CreateFileInput {
			return service.CreateFileInput{ZipOf: []uuid.UUID{folder}}
		},
		"create": func(_, folder uuid.UUID) service.CreateFileInput {
			return service.CreateFileInput{Name: "x.txt", Content: "x", FolderID: &folder}
		},
	} {
		_, _, err := svc.CreateFileFromContent(ai, reach(hidden.ID, locked.ID))
		_, _, want := svc.CreateFileFromContent(ai, reach(missing, missing))
		if err == nil || want == nil || err.Error() != want.Error() {
			t.Fatalf("%s in a locked folder answers %v, and in a missing one %v", name, err, want)
		}
	}
	readOnly := domain.WithPrincipal(context.Background(), domain.Principal{Username: "dev", Actor: domain.Actor{Kind: domain.ActorClient, ID: "ro", Label: "Reader"}})
	if _, err := svc.EditText(readOnly, f.ID, service.FileEditInput{Mode: "append", NewText: "x"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a read-only token edited a file: %v", err)
	}
}

func TestZipHoldsWhatAnAICanSee(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("dev"), aiCtx("Claude")
	trip, err := svc.CreateEntity(owner, service.CreateEntityInput{Type: "file_folder", Title: "Trip"})
	if err != nil {
		t.Fatal(err)
	}
	private, err := svc.CreateEntity(owner, service.CreateEntityInput{Type: "file_folder", Title: "Private", ParentID: &trip.ID, Locked: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []service.CreateFileInput{
		{Name: "plan.md", Content: "day one", FolderID: &trip.ID},
		{Name: "passport.txt", Content: "number", FolderID: &private.ID},
	} {
		if _, _, err := svc.CreateFileFromContent(owner, f); err != nil {
			t.Fatal(err)
		}
	}
	zip, _, err := svc.CreateFileFromContent(ai, service.CreateFileInput{ZipOf: []uuid.UUID{trip.ID}})
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	info, err := svc.InspectFile(owner, zip.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range info.ArchiveEntries {
		names = append(names, e.Path)
	}
	if zip.Title != "Trip.zip" || !strings.Contains(strings.Join(names, ","), "Trip/plan.md") || strings.Contains(strings.Join(names, ","), "passport") {
		t.Fatalf("zip %q holds %v", zip.Title, names)
	}
}

func TestTheOwnerSeesEveryAddressAnAIChose(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gone" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<title>Bees</title><article><p>Bees dance to tell each other where the flowers are.</p></article>")
	}))
	defer page.Close()
	o, cookies := newOwnerServer(t)
	ai, reader := o.mcp(o.token(cookies, "write")), o.mcp(o.token(cookies, "read"))

	for _, try := range []struct {
		tool string
		args map[string]any
	}{
		{"fetch_file", map[string]any{"url": page.URL + "/scores?for=ada"}},
		{"add_title", map[string]any{"kind": "article", "provider_id": page.URL + "/bees"}},
		{"search_catalog", map[string]any{"kind": "article", "query": page.URL + "/peek"}},
	} {
		if answer, refused := callTool(t, reader, try.tool, try.args); !refused {
			t.Errorf("a read-only token made the server ask for an address with %s: %s", try.tool, answer)
		}
	}
	for _, try := range []struct {
		tool   string
		args   map[string]any
		failed bool
	}{
		{"fetch_file", map[string]any{"url": page.URL + "/scores?for=ada"}, false},
		{"fetch_file", map[string]any{"url": page.URL + "/gone"}, true},
		{"add_title", map[string]any{"kind": "article", "provider_id": page.URL + "/bees?utm_source=mail"}, false},
		{"add_title", map[string]any{"kind": "article", "provider_id": page.URL + "/bees?utm_source=feed"}, false},
		{"search_catalog", map[string]any{"kind": "article", "query": page.URL + "/peek"}, true},
	} {
		if answer, failed := callTool(t, ai, try.tool, try.args); failed != try.failed {
			t.Errorf("%s %v failed %v: %s", try.tool, try.args, failed, answer)
		}
	}
	fetched := func(ctx context.Context) (out []string) {
		acts, err := o.svc.ListActivity(ctx, domain.ActivityFilter{}, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range acts {
			if a.Action == domain.ActionFetched {
				out = append(out, strings.TrimPrefix(a.Changes["title"].(string), page.URL))
			}
		}
		return out
	}
	if got, want := fetched(userCtx("dev")), []string{"/bees", "/gone", "/scores?for=ada"}; !slices.Equal(got, want) {
		t.Errorf("the owner sees %v, and the AI went to %v", got, want)
	}
	if got := fetched(aiCtx("Another AI")); got != nil {
		t.Errorf("an AI client reads which addresses were fetched: %v", got)
	}
	articles, err := o.svc.ListEntities(userCtx("dev"), domain.ListFilter{Types: []domain.Type{"article"}})
	if err != nil || len(articles) != 1 {
		t.Errorf("one article added with two tracking links is kept %d times: %v", len(articles), err)
	}
}

func TestAFileIsMadeAndLinkedOrNotMade(t *testing.T) {
	o, cookies := newOwnerServer(t)
	ai := o.mcp(o.token(cookies, "write"))
	count := func() int {
		files, err := o.svc.ListEntities(userCtx("dev"), domain.ListFilter{Types: []domain.Type{"file"}})
		if err != nil {
			t.Fatal(err)
		}
		return len(files)
	}
	if answer, failed := callTool(t, ai, "create_file", map[string]any{"name": "a.txt", "content": "words", "link_to": domain.NewID().String()}); !failed || count() != 0 {
		t.Fatalf("a file whose link failed: %s, and %d files are kept", answer, count())
	}
	book := add(t, o.svc, service.CreateEntityInput{Type: "book", Title: "Dune"})
	for range 2 {
		if answer, failed := callTool(t, ai, "create_file", map[string]any{"name": "a.txt", "content": "words", "link_to": book.String(), "label": "notes"}); failed {
			t.Fatal(answer)
		}
	}
	links, err := o.svc.EntityLinks(userCtx("dev"), book)
	if err != nil || len(links.Relations) != 1 || links.Relations[0].Label != "notes" || count() != 1 {
		t.Fatalf("the book has the links %+v, and %d files are kept: %v", links, count(), err)
	}
}

func TestSavingFromAURLRefusesPrivateAddresses(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = io.WriteString(w, "name,score\nada,3\n")
	}))
	defer page.Close()
	guarded, _ := newTestServiceWith(t, func(cfg *config.Config) { cfg.AllowPrivateNetwork = false })
	if _, _, err := guarded.FetchFile(aiCtx("Claude"), page.URL+"/scores", "", service.FilePlace{}); err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("fetched a private address: %v", err)
	}
	open, _ := newTestService(t)
	f, _, err := open.FetchFile(aiCtx("Claude"), page.URL+"/scores", "", service.FilePlace{})
	if err != nil {
		t.Fatalf("with ARZA_ALLOW_PRIVATE_NETWORK: %v", err)
	}
	table, err := open.ReadFileTable(aiCtx("Claude"), f.ID, "1-10")
	if err != nil || f.Title != "scores.csv" || len(table.Columns) != 2 || len(table.Rows) != 1 || table.Rows[0][0] != "ada" {
		t.Fatalf("saved %q as %+v: %v", f.Title, table, err)
	}
}

func TestFileLinksPermissionEdges(t *testing.T) {
	o, cookies := newOwnerServerWith(t, func(cfg *config.Config, url string) { cfg.PublicURL = url })
	owner := userCtx("dev")
	writeToken, readToken := o.token(cookies, "write"), o.token(cookies, "read")
	ai, reader := o.mcp(writeToken), o.mcp(readToken)
	folder, err := o.svc.CreateEntity(owner, service.CreateEntityInput{Type: "file_folder", Title: "Inbox"})
	if err != nil {
		t.Fatal(err)
	}
	locked, err := o.svc.CreateEntity(owner, service.CreateEntityInput{Type: "file_folder", Title: "Private", Locked: true})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := o.svc.CreateFileFromContent(owner, service.CreateFileInput{Name: "page.html", Content: "<script>alert(1)</script>", FolderID: &folder.ID})
	if err != nil {
		t.Fatal(err)
	}
	secret, _, err := o.svc.CreateFileFromContent(owner, service.CreateFileInput{Name: "secret.txt", Content: "hidden", FolderID: &locked.ID})
	if err != nil {
		t.Fatal(err)
	}
	link := func(s *mcp.ClientSession, tool string, args map[string]any) (string, string) {
		t.Helper()
		text, isErr := callTool(t, s, tool, args)
		if isErr {
			return "", text
		}
		var out struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal([]byte(text), &out)
		return out.URL, ""
	}
	get := func(url string) (int, http.Header, string) {
		t.Helper()
		res, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header, string(b)
	}
	put := func(url, body string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPut, url, strings.NewReader(body))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	url, msg := link(ai, "download_link", map[string]any{"id": doc.ID.String()})
	if url == "" || !strings.HasPrefix(url, o.ts.URL+"/api/v1/file-links/") {
		t.Fatalf("download link: %q %s", url, msg)
	}
	code, h, body := get(url)
	if code != http.StatusOK || body != "<script>alert(1)</script>" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %v %q", code, h, body)
	}
	if code, _, _ := get(url); code != http.StatusGone {
		t.Fatalf("a download link worked twice: %d", code)
	}
	if code, _, _ := get(o.ts.URL + "/api/v1/file-links/arz_fl_made-up"); code != http.StatusGone {
		t.Fatalf("a made-up link: %d", code)
	}
	sum := sha256.Sum256([]byte(strings.TrimPrefix(url, o.ts.URL+"/api/v1/file-links/")))
	var hashed int
	if err := storeOf(o.svc).DB().QueryRow(`SELECT count(*) FROM file_links WHERE token_hash = ?`, sum[:]).Scan(&hashed); err != nil || hashed != 1 {
		t.Fatalf("the link isn't stored hashed: %d %v", hashed, err)
	}

	if _, msg := link(ai, "download_link", map[string]any{"id": secret.ID.String()}); msg == "" {
		t.Fatal("a link to a locked file was minted")
	}
	if _, msg := link(ai, "upload_link", map[string]any{"folder_id": locked.ID.String(), "name": "in.txt"}); msg == "" {
		t.Fatal("an upload link into a locked folder was minted")
	}
	if url, _ := link(reader, "download_link", map[string]any{"id": doc.ID.String()}); url == "" {
		t.Fatal("a read-only token can't get a download link")
	}
	if _, msg := link(reader, "upload_link", map[string]any{"folder_id": folder.ID.String(), "name": "in.txt"}); msg == "" {
		t.Fatal("a read-only token got an upload link")
	}

	up, msg := link(ai, "upload_link", map[string]any{"folder_id": folder.ID.String(), "name": "result.csv"})
	if up == "" {
		t.Fatalf("upload link: %s", msg)
	}
	if code := put(up, "a,b\n1,2\n"); code != http.StatusOK {
		t.Fatalf("upload: %d", code)
	}
	if code := put(up, "again\n"); code != http.StatusGone {
		t.Fatalf("an upload link worked twice: %d", code)
	}
	kids, err := o.svc.ListEntities(owner, domain.ListFilter{ParentID: &folder.ID})
	if err != nil {
		t.Fatal(err)
	}
	var uploaded *domain.EntitySummary
	for i := range kids {
		if kids[i].Title == "result.csv" {
			uploaded = &kids[i]
		}
	}
	if uploaded == nil || fileBytes(t, o.svc, uploaded.ID) != "a,b\n1,2\n" {
		t.Fatalf("the upload isn't in the folder: %+v", kids)
	}
	acts, err := o.svc.ListActivity(owner, domain.ActivityFilter{EntityID: &uploaded.ID, Action: domain.ActionCreated}, 1, 0)
	if err != nil || len(acts) != 1 || acts[0].ActorLabel != "Claude" {
		t.Fatalf("the upload isn't in activity as the AI's: %+v %v", acts, err)
	}

	expired, _ := link(ai, "download_link", map[string]any{"id": doc.ID.String()})
	if _, err := storeOf(o.svc).DB().Exec(`UPDATE file_links SET expires_at = '2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := get(expired); code != http.StatusGone {
		t.Fatalf("an expired link worked: %d", code)
	}

	late, _ := link(ai, "upload_link", map[string]any{"folder_id": folder.ID.String(), "name": "late.txt"})
	tokens, err := o.svc.ListAPITokens(owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range tokens {
		if err := o.svc.RevokeAPIToken(owner, tok.ID); err != nil {
			t.Fatal(err)
		}
	}
	if code := put(late, "late\n"); code != http.StatusGone {
		t.Fatalf("a link outlived its token: %d", code)
	}
}
