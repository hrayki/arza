package e2e

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/testtools"
)

type call struct {
	at, body string
	refused  bool
}

var placeholder = regexp.MustCompile(`\$[a-z][a-z_0-9]*`)

func (l *library) fill(t *testing.T, c call) []call {
	t.Helper()
	out := []call{c}
	for {
		name := placeholder.FindString(out[0].at + " " + out[0].body)
		if name == "" {
			return out
		}
		values := l.groups[name[1:]]
		if v, ok := l.names[name[1:]]; ok {
			values = []string{v}
		}
		if len(values) == 0 {
			t.Fatalf("the library has nothing called %s", name)
		}
		var next []call
		for _, c := range out {
			for _, v := range values {
				put := func(s string) string {
					return placeholder.ReplaceAllStringFunc(s, func(found string) string {
						if found == name {
							return v
						}
						return found
					})
				}
				next = append(next, call{put(c.at), put(c.body), c.refused})
			}
		}
		out = next
	}
}

type asker func(t *testing.T, c call) string

type pair struct {
	real, clean       *ownerServer
	askReal, askClean asker
}

var (
	timePattern    = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)
	tokenPattern   = regexp.MustCompile(`arz_[a-z]+_[A-Za-z0-9_-]+`)
	hostPattern    = regexp.MustCompile(`127\.0\.0\.1:\d+`)
	versionPattern = regexp.MustCompile(`("(?:cover_)?version":")([0-9a-f]{8})`)
	suffixPattern  = regexp.MustCompile(`/(original|thumb|preview)-[0-9a-f]{8}\.`)
	sizePattern    = regexp.MustCompile(`(NEW-HASH,|"mime":"application/pdf",)"size":\d+`)
	hashPattern    = regexp.MustCompile(`"sha256":"([0-9a-f]{64})"`)
)

func (l *library) plain(answer string) string {
	answer = uuidPattern.ReplaceAllStringFunc(answer, func(id string) string {
		if l.known[id] {
			return id
		}
		return "NEW-ID"
	})
	answer = timePattern.ReplaceAllStringFunc(answer, func(at string) string {
		if parsed, err := time.Parse(time.RFC3339Nano, at); err == nil && !parsed.Before(l.builtAt.Truncate(time.Second)) {
			return "NOW"
		}
		return at
	})
	answer = hashPattern.ReplaceAllStringFunc(answer, func(hash string) string {
		if l.known[hash] {
			return hash
		}
		return "NEW-HASH"
	})
	answer = versionPattern.ReplaceAllStringFunc(answer, func(version string) string {
		if m := versionPattern.FindStringSubmatch(version); !l.known[m[2]] {
			return m[1] + "SOME"
		}
		return version
	})
	answer = suffixPattern.ReplaceAllString(answer, "/$1-SOME.")
	answer = sizePattern.ReplaceAllString(answer, `$1"size":SOME`)
	return hostPattern.ReplaceAllString(tokenPattern.ReplaceAllString(answer, "TOKEN"), "SERVER")
}

func (l *library) leaks(c call, answer string) []string {
	asked := strings.ToLower(c.at + c.body)
	answer = strings.ToLower(answer)
	var out []string
	for _, s := range slices.Concat([]string{secret, l.cover}, l.hidden) {
		if strings.Contains(answer, s) && !strings.Contains(asked, s) {
			out = append(out, s)
		}
	}
	return out
}

func dump(t *testing.T, d *sql.DB, skip map[string]bool) []string {
	t.Helper()
	var out []string
	for _, table := range column(t, d, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'entities_%' AND name NOT LIKE 'sqlite_%' ORDER BY name`) {
		if !skip[table] {
			out = append(out, rowsOf(t, d, table, "1")...)
		}
	}
	return out
}

func rowsOf(t *testing.T, d *sql.DB, table, where string) []string {
	t.Helper()
	cols := column(t, d, `SELECT quote(name) FROM pragma_table_info(?) WHERE name NOT IN ('last_used_at', 'last_seen_at')
		AND NOT (?1 = 'relations' AND name = 'position')`, table)
	for i, c := range cols {
		cols[i] = `quote("` + strings.Trim(c, "'") + `")`
	}
	return column(t, d, `SELECT '`+table+`' || ' ' || `+strings.Join(cols, ` || ' ' || `)+` FROM `+table+` WHERE `+where+` ORDER BY 1`)
}

func (l *library) hiddenRows(t *testing.T, d *sql.DB) []string {
	t.Helper()
	in := inList(l.hidden)
	return slices.Concat(
		rowsOf(t, d, "entities", `id IN `+in),
		rowsOf(t, d, "relations", `source_id IN `+in+` OR target_id IN `+in),
		rowsOf(t, d, "external_ids", `entity_id IN `+in),
		rowsOf(t, d, "article_copies", `entity_id IN `+in),
		rowsOf(t, d, "file_texts", `entity_id IN `+in),
		rowsOf(t, d, "music_listens", `track_id IN `+in),
		rowsOf(t, d, "notifications", `entity_id IN `+in),
		rowsOf(t, d, "uploads", `folder_id IN `+in),
		rowsOf(t, d, "activity", `id IN `+inList(l.groups["hidden_activity"])),
	)
}

func difference(before, after []string) []string {
	var out []string
	for _, line := range before {
		if !slices.Contains(after, line) {
			out = append(out, "- "+line)
		}
	}
	for _, line := range after {
		if !slices.Contains(before, line) {
			out = append(out, "+ "+line)
		}
	}
	return out
}

func apart(got, want string) string {
	i := 0
	for i < min(len(got), len(want)) && got[i] == want[i] {
		i++
	}
	from := max(0, i-200)
	return fmt.Sprintf("with locked items the answer is\n%s\nand without them\n%s", short(got[from:]), short(want[from:]))
}

func short(s string) string {
	if len(s) > 700 {
		return s[:700] + "…"
	}
	return s
}

func (l *library) walk(t *testing.T, p pair, scope string, calls []call) {
	t.Helper()
	real := storeOf(p.real.svc).DB()
	hiddenBefore := l.hiddenRows(t, real)
	ownTables := map[string]bool{"file_links": true, "activity": true, "oauth_clients": true}
	libraryBefore := dump(t, real, ownTables)
	for _, c := range calls {
		for _, c := range l.fill(t, c) {
			var all []string
			if c.refused {
				all = dump(t, real, nil)
			}
			got := p.askReal(t, c)
			if found := l.leaks(c, got); len(found) > 0 {
				t.Errorf("%s %s\nthe answer holds %v:\n%s", c.at, c.body, found, short(got))
			}
			if c.refused && scope == "write" {
				if !strings.Contains(got, "holds something you have no access to") {
					t.Errorf("%s %s\nwasn't refused: %s", c.at, c.body, short(got))
				}
				if changed := difference(all, dump(t, real, nil)); len(changed) > 0 {
					t.Errorf("%s %s\nwas refused and still changed:\n%s", c.at, c.body, strings.Join(changed, "\n"))
				}
				continue
			}
			want := p.askClean(t, c)
			if l.plain(got) != l.plain(want) {
				t.Errorf("%s %s\n%s", c.at, c.body, apart(l.plain(got), l.plain(want)))
			}
		}
	}
	if scope == "write" {
		l.lookAround(t, p)
	}
	if changed := difference(hiddenBefore, l.hiddenRows(t, real)); len(changed) > 0 {
		t.Errorf("a %s token changed what is locked:\n%s", scope, strings.Join(changed, "\n"))
	}
	if scope == "read" {
		if changed := difference(libraryBefore, dump(t, real, ownTables)); len(changed) > 0 {
			t.Errorf("a read-only token changed the library:\n%s", strings.Join(changed, "\n"))
		}
	}
}

func (l *library) lookAround(t *testing.T, p pair) {
	t.Helper()
	inReal, inClean := l.overHTTP(p.real, http.MethodGet, l.tokens["write"]), l.overHTTP(p.clean, http.MethodGet, l.tokens["write"])
	for _, c := range afterwards {
		for _, c := range l.fill(t, c) {
			got, want := inReal(t, c), inClean(t, c)
			if found := l.leaks(c, got); len(found) > 0 {
				t.Errorf("afterwards %s\nthe answer holds %v:\n%s", c.at, found, short(got))
			}
			if l.plain(got) != l.plain(want) {
				t.Errorf("afterwards %s\n%s", c.at, apart(l.plain(got), l.plain(want)))
			}
		}
	}
}

func (l *library) overHTTP(o *ownerServer, method, token string) asker {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(t *testing.T, c call) string {
		t.Helper()
		body, kind := io.Reader(strings.NewReader(c.body)), "application/json"
		if form, ok := strings.CutPrefix(c.body, "form:"); ok {
			body, kind = formOf(t, form)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, o.ts.URL+c.at, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", kind)
		req.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, c.at, err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		h := res.Header
		return fmt.Sprintf("%d %s %s %s %s\n%s", res.StatusCode, h.Get("Content-Type"), h.Get("Content-Disposition"), h.Get("ETag"), h.Get("Location"), data)
	}
}

func formOf(t *testing.T, form string) (io.Reader, string) {
	t.Helper()
	folder, content, _ := strings.Cut(form, "|")
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", "sent.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = w.WriteField("folder_id", folder)
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

func (l *library) overMCP(t *testing.T, o *ownerServer, token string) *mcp.ClientSession {
	t.Helper()
	caps := &mcp.ClientCapabilities{}
	caps.AddExtension("io.modelcontextprotocol/ui", map[string]any{"mimeTypes": []string{"text/html;profile=mcp-app"}})
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ClientOptions{Capabilities: caps}).
		Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: o.ts.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}}}, nil)
	if err != nil {
		t.Fatalf("connect to /mcp: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func toolAsker(session *mcp.ClientSession) asker {
	return func(t *testing.T, c call) string {
		t.Helper()
		args := map[string]any{}
		if c.body != "" {
			if err := json.Unmarshal([]byte(c.body), &args); err != nil {
				t.Fatalf("%s: %v", c.body, err)
			}
		}
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: c.at, Arguments: args})
		if err != nil {
			t.Fatalf("%s %s: %v", c.at, c.body, err)
		}
		out := fmt.Sprintf("error=%v ", res.IsError)
		for _, part := range res.Content {
			if text, ok := part.(*mcp.TextContent); ok {
				out += text.Text
				continue
			}
			b, err := json.Marshal(part)
			if err != nil {
				t.Fatal(err)
			}
			out += string(b)
		}
		meta, err := json.Marshal(res.Meta)
		if err != nil {
			t.Fatal(err)
		}
		return out + string(meta)
	}
}

func servedRoutes(t *testing.T, server http.Handler) []string {
	t.Helper()
	var out []string
	for path, item := range server.(*httpapi.Server).API().OpenAPI().Paths {
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		var methods map[string]json.RawMessage
		if err := json.Unmarshal(raw, &methods); err != nil {
			t.Fatal(err)
		}
		for method := range methods {
			out = append(out, strings.ToUpper(method)+" "+path)
		}
	}
	registered := regexp.MustCompile(`\.Handle(?:Func)?\(("[^"]*")?`)
	const describesWhatItRegisters = "/httpapi/describe.go"
	err := filepath.WalkDir("..", func(path string, _ os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, describesWhatItRegisters) {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range registered.FindAllStringSubmatch(string(src), -1) {
			if m[1] == "" {
				t.Errorf("%s registers a route whose pattern isn't written in place, so this test can't see it", path)
			}
			out = append(out, strings.Trim(m[1], `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func sameNames(t *testing.T, what string, served []string, walked []string) {
	t.Helper()
	for _, name := range served {
		if !slices.Contains(walked, name) {
			t.Errorf("%s %s isn't walked: add what an AI client could try with it to the table in walk_table_test.go", what, name)
		}
	}
	for _, name := range walked {
		if !slices.Contains(served, name) {
			t.Errorf("%s %s is walked and doesn't exist", what, name)
		}
	}
}

func startReleases(t *testing.T) string {
	t.Helper()
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tag_name": "v0.0.1", "html_url": "https://example.invalid/release"}`)
	}))
	t.Cleanup(releases.Close)
	return releases.URL
}

func TestAIClientsCannotTellThatLockedItemsExist(t *testing.T) {
	testtools.Need(t, "pdfinfo", "pdftoppm", "pdfseparate", "pdfunite", "ffmpeg", "ffprobe")
	lib := buildLibrary(t)
	reading := pair{real: lib.copyOf(t, lib.withSecrets), clean: lib.copyOf(t, lib.without)}
	sameNames(t, "route", servedRoutes(t, reading.real.ts.Config.Handler), slices.Collect(maps.Keys(walkedRoutes)))

	readReal, readClean := lib.overMCP(t, reading.real, lib.tokens["read"]), lib.overMCP(t, reading.clean, lib.tokens["read"])
	listed, err := readReal.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range listed.Tools {
		tools = append(tools, tool.Name)
	}
	sameNames(t, "tool", tools, slices.Collect(maps.Keys(walkedTools)))

	t.Run("resources", func(t *testing.T) {
		list, err := readReal.ListResources(t.Context(), nil)
		if err != nil || len(list.Resources) == 0 {
			t.Fatalf("resources: %v", err)
		}
		for _, r := range list.Resources {
			var texts []string
			for _, s := range []*mcp.ClientSession{readReal, readClean} {
				res, err := s.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: r.URI})
				if err != nil {
					t.Fatal(err)
				}
				texts = append(texts, res.Contents[0].Text)
			}
			if texts[0] != texts[1] || len(lib.leaks(call{}, texts[0])) > 0 {
				t.Errorf("%s: with locked items %s\nand without them %s", r.URI, short(texts[0]), short(texts[1]))
			}
		}
	})
	writing := func(t *testing.T) pair {
		return pair{real: lib.copyOf(t, lib.withSecrets), clean: lib.copyOf(t, lib.without)}
	}
	for name, calls := range walkedTools {
		for i := range calls {
			calls[i].at = name
		}
		t.Run("read "+name, func(t *testing.T) {
			p := reading
			p.askReal, p.askClean = toolAsker(readReal), toolAsker(readClean)
			lib.walk(t, p, "read", calls)
		})
		t.Run("write "+name, func(t *testing.T) {
			t.Parallel()
			p := writing(t)
			p.askReal, p.askClean = toolAsker(lib.overMCP(t, p.real, lib.tokens["write"])), toolAsker(lib.overMCP(t, p.clean, lib.tokens["write"]))
			lib.walk(t, p, "write", calls)
		})
	}
	for route, r := range walkedRoutes {
		method, _, ok := strings.Cut(route, " ")
		if !ok {
			method = http.MethodPost
		}
		ask := func(p pair, scope string) pair {
			p.askReal, p.askClean = lib.overHTTP(p.real, method, lib.tokens[scope]), lib.overHTTP(p.clean, method, lib.tokens[scope])
			return p
		}
		if !r.carriesAccess {
			t.Run("read "+route, func(t *testing.T) { lib.walk(t, ask(reading, "read"), "read", r.calls) })
		}
		t.Run("write "+route, func(t *testing.T) {
			t.Parallel()
			lib.walk(t, ask(writing(t), "write"), "write", r.calls)
		})
	}
}
