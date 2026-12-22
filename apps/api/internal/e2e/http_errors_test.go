package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/service"
)

type problem struct {
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

func (o *ownerServer) problem(method, path, contentType, body string, cookies []*http.Cookie) (problem, string) {
	o.t.Helper()
	req, err := http.NewRequest(method, o.ts.URL+path, strings.NewReader(body))
	if err != nil {
		o.t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		o.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		o.t.Fatal(err)
	}
	got := problem{}
	if json.Unmarshal(raw, &got) != nil || got.Status != res.StatusCode || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/problem+json") {
		o.t.Errorf("%s %s answers %d %q, which isn't a problem document: %s", method, path, res.StatusCode, res.Header.Get("Content-Type"), short(string(raw)))
	}
	return got, string(raw)
}

func TestEveryRouteRefusesTheSameWay(t *testing.T) {
	o, cookies := newOwnerServer(t)
	missing := "01a29af8-0000-7000-8000-000000000000"
	big := strings.Repeat("x", 2<<20)
	for _, c := range []struct {
		method, path, kind, body string
		signedIn                 bool
		want                     problem
	}{
		{"GET", "/api/v1/entities/x", "", "", true, problem{422, "id: must be an id (UUID)"}},
		{"GET", "/api/v1/files/x/content", "", "", true, problem{422, "id: must be an id (UUID)"}},
		{"PUT", "/api/v1/uploads/x/parts/1", "", "", true, problem{422, "id: must be an id (UUID)"}},
		{"GET", "/api/v1/entities/" + missing, "", "", true, problem{404, "not found"}},
		{"GET", "/api/v1/files/" + missing + "/content", "", "", true, problem{404, "not found"}},
		{"GET", "/api/v1/nowhere", "", "", true, problem{404, "not found"}},
		{"GET", "/api/v1/entities", "", "", false, problem{401, "unauthorized"}},
		{"GET", "/api/v1/export", "", "", false, problem{401, "unauthorized"}},
		{"GET", "/api/v1/events", "", "", false, problem{401, "unauthorized"}},
		{"POST", "/mcp", "application/json", "{}", false, problem{401, "unauthorized"}},
		{"POST", "/oauth/authorize", "application/json", `{"client_id":"x","redirect_uri":"https://example.com/back","scope":"read","code_challenge":"x"}`, false, problem{401, "unauthorized"}},
		{"POST", "/api/v1/auth/login", "application/json", `{"username":"dev","password":"wrong"}`, false, problem{401, "that username and password don't match"}},
		{"POST", "/api/v1/auth/login/totp", "application/json", `{"challenge_token":"x","code":"000000"}`, false, problem{401, "that took too long, or too many tries. Go back and sign in again"}},
		{"GET", "/api/v1/auth/reset/x", "", "", false, problem{410, "this reset link has expired or was already used"}},
		{"GET", "/api/v1/file-links/x", "", "", false, problem{410, "this link has expired or was already used"}},
		{"POST", "/api/v1/import", "application/zip", "not a zip", true, problem{422, "file: not an Arza export: zip: not a valid zip file"}},
	} {
		var as []*http.Cookie
		if c.signedIn {
			as = cookies
		}
		if got, _ := o.problem(c.method, c.path, c.kind, c.body, as); got != c.want {
			t.Errorf("%s %s answers %+v, want %+v", c.method, c.path, got, c.want)
		}
	}
	if got, _ := o.problem("POST", "/api/v1/auth/reset", "application/json", `{"token":"`+big+`","password":"x"}`, nil); got.Status != 413 {
		t.Errorf("a huma route takes 2 MB: %+v", got)
	}
}

func TestAnUnexpectedErrorIsLoggedAndNotShown(t *testing.T) {
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	o, _ := newOwnerServer(t)
	if err := storeOf(o.svc).DB().Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/auth/status", "/api/v1/file-links/x"} {
		got, raw := o.problem("GET", path, "", "", nil)
		if got.Status != 500 || strings.Contains(raw, "sql") || strings.Contains(raw, "database") {
			t.Errorf("GET %s answers %s", path, raw)
		}
	}
	for _, want := range []string{"database is closed", "GET /api/v1/auth/status", "GET /api/v1/file-links/{token}"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log doesn't say %q:\n%s", want, log.String())
		}
	}
}

func TestOAuthErrorsUseItsOwnFormat(t *testing.T) {
	o, _ := newOwnerServer(t)
	for _, c := range []struct{ path, kind, body, want string }{
		{"/oauth/token", "application/x-www-form-urlencoded", "grant_type=refresh_token&refresh_token=x", "invalid_grant"},
		{"/oauth/token", "application/x-www-form-urlencoded", "grant_type=authorization_code&code=x", "invalid_grant"},
		{"/oauth/token", "application/x-www-form-urlencoded", "grant_type=password", "unsupported_grant_type"},
		{"/oauth/token", "application/json", "{", "invalid_request"},
		{"/oauth/register", "application/json", "{", "invalid_client_metadata"},
		{"/oauth/register", "application/json", `{"redirect_uris":["javascript:alert(1)"]}`, "invalid_redirect_uri"},
	} {
		res, err := http.Post(o.ts.URL+c.path, c.kind, strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
			t.Errorf("%s %s: %v", c.path, c.body, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest || got.Error != c.want {
			t.Errorf("%s %s answers %d %q, want 400 %q", c.path, c.body, res.StatusCode, got.Error, c.want)
		}
	}
}

func TestALongNoteCanBeSavedFromTheApps(t *testing.T) {
	o, cookies := newOwnerServer(t)
	id := add(t, o.svc, service.CreateEntityInput{Type: "note", Title: "Diary"})
	if got := o.status(http.MethodPatch, "/api/v1/entities/"+id.String(), map[string]any{"body": strings.Repeat("a line\n", 1<<18)}, cookies, ""); got != http.StatusOK {
		t.Fatalf("saving a note of 1.8 MB answers %d", got)
	}
}
