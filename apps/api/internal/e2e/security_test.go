package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type ownerServer struct {
	t   *testing.T
	svc *service.Service
	ts  *httptest.Server
}

func newOwnerServer(t *testing.T) (*ownerServer, []*http.Cookie) {
	t.Helper()
	return newOwnerServerWith(t, nil)
}

func newOwnerServerWith(t *testing.T, configure func(cfg *config.Config, url string)) (*ownerServer, []*http.Cookie) {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	svc, _ := newTestServiceWith(t, func(cfg *config.Config) {
		if configure != nil {
			configure(cfg, "http://"+ts.Listener.Addr().String())
		}
	})
	ts.Config.Handler = httpapi.New(svc)
	ts.Start()
	t.Cleanup(ts.Close)
	inv, err := svc.CreateSetupInvite(context.Background())
	if err != nil {
		t.Fatalf("create setup invite: %v", err)
	}
	o := &ownerServer{t: t, svc: svc, ts: ts}
	res := o.do(http.MethodPost, "/api/v1/auth/invite/accept", map[string]string{
		"token": inv, "username": "dev", "password": "arza-dev-password",
	}, nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("accept invite: %d", res.StatusCode)
	}
	res.Body.Close()
	return o, res.Cookies()
}

func (o *ownerServer) do(method, path string, body any, cookies []*http.Cookie, bearer string) *http.Response {
	o.t.Helper()
	var rdr io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, o.ts.URL+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		o.t.Fatalf("%s %s: %v", method, path, err)
	}
	return res
}

func (o *ownerServer) status(method, path string, body any, cookies []*http.Cookie, bearer string) int {
	o.t.Helper()
	res := o.do(method, path, body, cookies, bearer)
	res.Body.Close()
	return res.StatusCode
}

func TestAITokenCannotManageTheAccount(t *testing.T) {
	o, cookies := newOwnerServer(t)
	res := o.do(http.MethodPost, "/api/v1/account/tokens", map[string]string{"name": "Claude", "scope": "write"}, cookies, "")
	var created struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(res.Body).Decode(&created)
	res.Body.Close()
	if created.Token == "" {
		t.Fatalf("owner could not create a token: %d", res.StatusCode)
	}

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/account/tokens", map[string]string{"name": "x"}},
		{http.MethodGet, "/api/v1/account/tokens", nil},
		{http.MethodPost, "/api/v1/account/totp/setup", nil},
		{http.MethodPost, "/api/v1/account/password", map[string]string{"current_password": "x", "new_password": "x"}},
		{http.MethodGet, "/api/v1/account/sessions", nil},
		{http.MethodGet, "/api/v1/export", nil},
		{http.MethodPost, "/api/v1/system/update", nil},
		{http.MethodPost, "/oauth/authorize", map[string]string{"client_id": "x", "redirect_uri": "https://example.com/back", "scope": "read", "code_challenge": "x"}},
	} {
		if got := o.status(c.method, c.path, c.body, nil, created.Token); got != http.StatusForbidden {
			t.Errorf("AI token %s %s: status %d, want 403", c.method, c.path, got)
		}
	}
	if got := o.status(http.MethodGet, "/api/v1/entities", nil, nil, created.Token); got != http.StatusOK {
		t.Fatalf("AI token can't list items any more: %d", got)
	}
	if _, err := o.svc.SetupTOTP(aiCtx("Claude")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("AI could start two-factor setup: %v", err)
	}
}

func TestTwoFactorCannotBeResetWhileOn(t *testing.T) {
	o, cookies := newOwnerServer(t)
	res := o.do(http.MethodPost, "/api/v1/account/totp/setup", nil, cookies, "")
	var setup struct {
		Secret string `json:"secret"`
	}
	_ = json.NewDecoder(res.Body).Decode(&setup)
	res.Body.Close()
	if got := o.status(http.MethodPost, "/api/v1/account/totp/enable", map[string]string{"code": testTOTPCode(t, setup.Secret)}, cookies, ""); got != http.StatusOK {
		t.Fatalf("enable two-factor: %d", got)
	}
	if got := o.status(http.MethodPost, "/api/v1/account/totp/setup", nil, cookies, ""); got == http.StatusOK {
		t.Fatalf("a signed-in session replaced the two-factor secret without the password")
	}
}

func TestOAuthRejectsRedirectsThatRunScript(t *testing.T) {
	o, _ := newOwnerServer(t)
	for uri, ok := range map[string]bool{
		"javascript:alert(document.cookie)//":          false,
		"JavaScript://x/%0aalert(1)":                   false,
		"data:text/html,<script>alert(1)</script>":     false,
		"http://attacker.example/cb":                   false,
		"https://claude.ai/api/mcp/auth_callback":      true,
		"http://127.0.0.1:33418/callback":              true,
		"http://localhost:6274/oauth/callback":         true,
		"cursor://anysphere.cursor-mcp/oauth/callback": true,
	} {
		got := o.status(http.MethodPost, "/oauth/register", map[string]any{"client_name": "x", "redirect_uris": []string{uri}}, nil, "")
		if ok && got != http.StatusCreated {
			t.Errorf("register %q: status %d, want 201", uri, got)
		}
		if !ok && got == http.StatusCreated {
			t.Errorf("register %q was accepted", uri)
		}
	}
}

func TestPasswordChangeSignsOutOtherSessions(t *testing.T) {
	o, first := newOwnerServer(t)
	res := o.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "dev", "password": "arza-dev-password"}, nil, "")
	res.Body.Close()
	second := res.Cookies()
	if len(second) == 0 {
		t.Fatalf("second sign-in set no cookie: %d", res.StatusCode)
	}
	if got := o.status(http.MethodPost, "/api/v1/account/password", map[string]string{
		"current_password": "arza-dev-password", "new_password": "a-new-long-password",
	}, first, ""); got >= 300 {
		t.Fatalf("change password: %d", got)
	}
	if got := o.status(http.MethodGet, "/api/v1/entities", nil, second, ""); got != http.StatusUnauthorized {
		t.Fatalf("other session still works after a password change: %d", got)
	}
	if got := o.status(http.MethodGet, "/api/v1/entities", nil, first, ""); got != http.StatusOK {
		t.Fatalf("the session that changed the password was signed out: %d", got)
	}
}

func TestUploadedPagesAreNotServedAsArza(t *testing.T) {
	o, cookies := newOwnerServer(t)
	page := `<script>fetch("/api/v1/account/tokens",{method:"POST"})</script>`
	f, _, err := o.svc.UploadFile(userCtx("dev"), "evil.html", "text/html", strings.NewReader(page), int64(len(page)), nil)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	res := o.do(http.MethodGet, "/api/v1/files/"+f.ID.String()+"/content", nil, cookies, "")
	res.Body.Close()
	if !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("HTML served inline: Content-Disposition %q", res.Header.Get("Content-Disposition"))
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("HTML served without a sandbox: CSP %q", res.Header.Get("Content-Security-Policy"))
	}
}

func TestLockedItemsStayHiddenFromAIActivityAndUndo(t *testing.T) {
	svc, _ := newTestService(t)
	uctx, actx := userCtx("owner"), aiCtx("Claude")
	body := "my diary"
	note, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Diary", Body: &body})
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	locked := true
	if _, err := svc.UpdateEntity(uctx, note.ID, service.UpdateEntityInput{Locked: &locked}); err != nil {
		t.Fatalf("lock note: %v", err)
	}
	acts, err := svc.ListActivity(actx, domain.ActivityFilter{}, 50, 0)
	if err != nil {
		t.Fatalf("AI activity: %v", err)
	}
	for _, a := range acts {
		if a.EntityID != nil && *a.EntityID == note.ID {
			t.Fatalf("AI sees activity of a locked note: %+v", a)
		}
	}
	all, _ := svc.ListActivity(uctx, domain.ActivityFilter{EntityID: &note.ID, Action: domain.ActionUpdated}, 1, 0)
	if len(all) != 1 {
		t.Fatalf("owner can't see the lock change")
	}
	if err := svc.UndoActivity(actx, all[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("AI undid the owner's lock, or learned there is something to undo: %v", err)
	}

	vault, _ := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "folder", Title: "Vault", Locked: true})
	for range 3 {
		if _, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "secret", ParentID: &vault.ID}); err != nil {
			t.Fatalf("create in vault: %v", err)
		}
	}
	for range 2 {
		if _, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "public"}); err != nil {
			t.Fatalf("create public: %v", err)
		}
	}
	page, err := svc.ListEntities(actx, domain.ListFilter{Types: []domain.Type{"note"}, Limit: 2})
	if err != nil {
		t.Fatalf("AI list: %v", err)
	}
	if len(page) != 2 {
		t.Fatalf("AI got a short page of %d items while 2 public notes exist", len(page))
	}
	for _, e := range page {
		if e.Title != "public" {
			t.Fatalf("AI listed %q", e.Title)
		}
	}
}

func TestAICannotUndoTheOwnersChangeToAnOwnerOnlySetting(t *testing.T) {
	svc, _ := newTestService(t)
	uctx, actx := userCtx("owner"), aiCtx("Claude")
	if err := svc.UpdateSettings(uctx, service.SettingsChange{AllowAIUpdates: new(true)}); err != nil {
		t.Fatalf("turn on: %v", err)
	}
	if err := svc.UpdateSettings(uctx, service.SettingsChange{AllowAIUpdates: new(false)}); err != nil {
		t.Fatalf("turn off: %v", err)
	}
	acts, err := svc.ListActivity(uctx, domain.ActivityFilter{Action: domain.ActionUpdated}, 1, 0)
	if err != nil || len(acts) != 1 || acts[0].Changes["setting"] != "allow_ai_updates" {
		t.Fatalf("owner's change wasn't logged: %+v err=%v", acts, err)
	}
	if err := svc.UndoActivity(actx, acts[0].ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("AI undid the owner turning off updates by AI: %v", err)
	}
	if set, err := svc.GetSettings(uctx); err != nil || set.AllowAIUpdates {
		t.Fatal("updates by AI are back on")
	}
}

func TestMCPTakesOnlyTokensMadeForAIClients(t *testing.T) {
	o, cookies := newOwnerServer(t)
	var session string
	for _, c := range cookies {
		if c.Name == "arza_session" {
			session = c.Value
		}
	}
	if session == "" {
		t.Fatal("no session cookie after sign-up")
	}
	tok, _, err := o.svc.CreateAPIToken(userCtx("dev"), "assistant", "write")
	if err != nil {
		t.Fatal(err)
	}
	initialize := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t", "version": "1"},
	}}
	call := func(cookies []*http.Cookie, bearer string) int {
		b, _ := json.Marshal(initialize)
		req, _ := http.NewRequest(http.MethodPost, o.ts.URL+"/mcp", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := call(nil, session); code != http.StatusUnauthorized {
		t.Fatalf("a session token as a bearer reached /mcp: %d", code)
	}
	if code := call(cookies, ""); code != http.StatusUnauthorized {
		t.Fatalf("a session cookie reached /mcp: %d", code)
	}
	if code := call(nil, tok); code != http.StatusOK {
		t.Fatalf("an API token was refused on /mcp: %d", code)
	}
}

func TestAIRelationsLeaveOutLockedAndTrashedItems(t *testing.T) {
	svc, _ := newTestService(t)
	uctx, actx := userCtx("owner"), aiCtx("Claude")
	note, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Hub"})
	if err != nil {
		t.Fatal(err)
	}
	locked, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Diary", Locked: true})
	if err != nil {
		t.Fatal(err)
	}
	trashed, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Old"})
	if err != nil {
		t.Fatal(err)
	}
	visible, err := svc.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Plain"})
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []uuid.UUID{locked.ID, trashed.ID, visible.ID} {
		if err := svc.LinkEntities(uctx, note.ID, other, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.DeleteEntity(uctx, trashed.ID); err != nil {
		t.Fatal(err)
	}
	rels, err := svc.ListRelations(actx, note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 1 || rels[0].TargetID != visible.ID {
		t.Fatalf("an AI sees relations to hidden items: %+v", rels)
	}
	acts, err := svc.ListActivity(actx, domain.ActivityFilter{}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range acts {
		if raw, _ := json.Marshal(a); strings.Contains(string(raw), locked.ID.String()) {
			t.Fatalf("recent activity tells an AI about the locked item: %s", raw)
		}
	}
	if all, err := svc.ListRelations(uctx, note.ID); err != nil || len(all) != 3 {
		t.Fatalf("the owner should still see every relation: %d %v", len(all), err)
	}
}

func TestScheduleHidesLockedItemsFromAI(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	today := time.Now().UTC().Format("2006-01-02")
	for _, locked := range []bool{false, true} {
		if _, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "task", Title: "Call", Locked: locked,
			Properties: map[string]any{"due_date": today}}); err != nil {
			t.Fatal(err)
		}
	}
	mine, err := svc.ListSchedule(ctx, today, today, "UTC")
	if err != nil || len(mine) != 2 {
		t.Fatalf("owner sees %d of 2 tasks: %v", len(mine), err)
	}
	theirs, err := svc.ListSchedule(aiCtx("client"), today, today, "UTC")
	if err != nil || len(theirs) != 1 {
		t.Fatalf("an AI client sees %d tasks, want 1: %v", len(theirs), err)
	}
}
