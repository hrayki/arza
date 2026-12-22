package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
)

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (o *ownerServer) token(cookies []*http.Cookie, scope string) string {
	o.t.Helper()
	res := o.do(http.MethodPost, "/api/v1/account/tokens", map[string]string{"name": "Claude", "scope": scope}, cookies, "")
	defer res.Body.Close()
	var created struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(res.Body).Decode(&created)
	if created.Token == "" {
		o.t.Fatalf("create a %s token: %d", scope, res.StatusCode)
	}
	return created.Token
}

func (o *ownerServer) mcp(token string) *mcp.ClientSession {
	o.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: o.ts.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}},
	}, nil)
	if err != nil {
		o.t.Fatalf("connect to /mcp: %v", err)
	}
	o.t.Cleanup(func() { session.Close() })
	return session
}

func callTool(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

func TestAICannotAllowItselfToInstallUpdates(t *testing.T) {
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tag_name": "v9.9.9", "html_url": "https://example.invalid/release"}`)
	}))
	defer releases.Close()
	old := httpapi.Version
	httpapi.Version = "0.4.0"
	t.Cleanup(func() { httpapi.Version = old })

	o, cookies := newOwnerServerWith(t, func(cfg *config.Config, _ string) { cfg.ReleasesURL, cfg.CanUpdate = releases.URL, true })
	started := make(chan struct{}, 2)
	o.svc.SetUpdateTrigger(func() { started <- struct{}{} })
	token := o.token(cookies, "write")
	ai := o.mcp(token)

	if got := o.status(http.MethodPatch, "/api/v1/settings", map[string]any{"key": "allow_ai_updates", "value": true}, nil, token); got != http.StatusForbidden {
		t.Fatalf("AI token PATCH allow_ai_updates: %d, want 403", got)
	}
	if _, isErr := callTool(t, ai, "change_setting", map[string]any{"key": "allow_ai_updates", "value": true}); !isErr {
		t.Fatal("change_setting turned on allow_ai_updates for an AI")
	}
	if got := o.status(http.MethodPatch, "/api/v1/settings", map[string]any{"key": "allow_ai_updates", "value": true}, cookies, ""); got != http.StatusNoContent && got != http.StatusOK {
		t.Fatalf("owner couldn't turn it on: %d", got)
	}
	if got := o.status(http.MethodPatch, "/api/v1/settings", map[string]any{"key": "allow_ai_updates", "value": false}, cookies, ""); got != http.StatusNoContent && got != http.StatusOK {
		t.Fatalf("owner couldn't turn it off: %d", got)
	}
	acts, err := o.svc.ListActivity(userCtx("dev"), nil, domain.ActionUpdated, 1, 0)
	if err != nil || len(acts) != 1 || acts[0].Changes["setting"] != "allow_ai_updates" {
		t.Fatalf("turning it off wasn't logged: %+v %v", acts, err)
	}
	if got := o.status(http.MethodPost, "/api/v1/activity/"+acts[0].ID.String()+"/undo", nil, nil, token); got != http.StatusForbidden {
		t.Fatalf("AI token undid turning it off over HTTP: %d", got)
	}
	if _, isErr := callTool(t, ai, "undo_activity", map[string]any{"id": acts[0].ID.String()}); !isErr {
		t.Fatal("undo_activity let an AI turn allow_ai_updates back on")
	}

	check, _ := callTool(t, ai, "check_update", nil)
	if !strings.Contains(check, `"update_available":true`) || !strings.Contains(check, `"can_update":true`) || !strings.Contains(check, `"apply_allowed":false`) {
		t.Fatalf("check_update: %s", check)
	}
	if text, isErr := callTool(t, ai, "apply_update", nil); !isErr || !strings.Contains(text, "Settings") {
		t.Fatalf("apply_update ran while it is off: %s", text)
	}
	if acts, err = o.svc.ListActivity(userCtx("dev"), nil, "", 1, 0); err != nil || len(acts) != 1 || acts[0].Action == "started" {
		t.Fatalf("the update started while it is off: %+v %v", acts, err)
	}

	if got := o.status(http.MethodPatch, "/api/v1/settings", map[string]any{"key": "allow_ai_updates", "value": true}, cookies, ""); got != http.StatusNoContent && got != http.StatusOK {
		t.Fatalf("owner couldn't turn it on: %d", got)
	}
	if text, isErr := callTool(t, ai, "apply_update", nil); isErr {
		t.Fatalf("apply_update refused once allowed: %s", text)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the update didn't start")
	}
	acts, err = o.svc.ListActivity(userCtx("dev"), nil, "", 1, 0)
	if err != nil || len(acts) != 1 || acts[0].Action != "started" || acts[0].ActorLabel != "Claude" {
		t.Fatalf("who started the update isn't in Recent activity: %+v %v", acts, err)
	}
}
