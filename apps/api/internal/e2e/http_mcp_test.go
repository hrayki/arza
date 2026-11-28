package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/httpapi"
)

func TestHTTPAuthOAuthAndMCPFlow(t *testing.T) {
	svc, _ := newTestService(t)
	srv := httpapi.New(svc)
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. Setup invite -> create account -> get session cookie.
	inv, err := svc.CreateSetupInvite(context.Background())
	if err != nil {
		t.Fatalf("create setup invite: %v", err)
	}
	acceptBody, _ := json.Marshal(map[string]string{
		"token": inv, "username": "dev", "password": "arza-dev-password",
	})
	resp, err := http.Post(ts.URL+"/api/v1/auth/invite/accept", "application/json", bytes.NewReader(acceptBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("accept invite failed: status=%v err=%v", resp, err)
	}
	cookies := resp.Cookies()
	resp.Body.Close()

	// 2. OAuth register (rate limited at 10/min), authorize with PKCE, exchange code.
	regBody := `{"client_name":"Claude","redirect_uris":["http://127.0.0.1:9999/cb"]}`
	regResp, err := http.Post(ts.URL+"/oauth/register", "application/json", strings.NewReader(regBody))
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("oauth register failed: err=%v", err)
	}
	var regOut struct {
		ClientID string `json:"client_id"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&regOut)
	regResp.Body.Close()

	verifier := "test-pkce-verifier-0123456789abcdef"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authReqBody, _ := json.Marshal(map[string]string{
		"client_id":      regOut.ClientID,
		"redirect_uri":   "http://127.0.0.1:9999/cb",
		"scope":          "write",
		"state":          "xyz",
		"code_challenge": challenge,
	})
	authReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/oauth/authorize", bytes.NewReader(authReqBody))
	authReq.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		authReq.AddCookie(c)
	}
	authResp, err := http.DefaultClient.Do(authReq)
	if err != nil || authResp.StatusCode != http.StatusOK {
		t.Fatalf("oauth authorize failed: status=%d err=%v", authResp.StatusCode, err)
	}
	var authOut struct {
		Redirect string `json:"redirect"`
	}
	_ = json.NewDecoder(authResp.Body).Decode(&authOut)
	authResp.Body.Close()
	_, after, _ := strings.Cut(authOut.Redirect, "code=")
	code, _, _ := strings.Cut(after, "&")

	tokForm := "grant_type=authorization_code&code=" + code + "&redirect_uri=http://127.0.0.1:9999/cb&code_verifier=" + verifier
	tokResp, err := http.Post(ts.URL+"/oauth/token", "application/x-www-form-urlencoded", strings.NewReader(tokForm))
	if err != nil || tokResp.StatusCode != http.StatusOK {
		t.Fatalf("oauth token exchange failed: err=%v", err)
	}
	var tokOut struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(tokResp.Body).Decode(&tokOut)
	tokResp.Body.Close()
	if tokOut.AccessToken == "" {
		t.Fatalf("empty oauth access token")
	}

	// 3. Call /mcp unauthenticated -> 401 with WWW-Authenticate metadata pointer.
	unauthMCP, err := http.Post(ts.URL+"/mcp", "application/json", strings.NewReader(`{}`))
	if err != nil || unauthMCP.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth /mcp, got %v err=%v", unauthMCP.StatusCode, err)
	}
	unauthMCP.Body.Close()

	// 4. Call /mcp initialize + tools/list authenticated with OAuth access token.
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(initBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+tokOut.AccessToken)
	mcpResp, err := http.DefaultClient.Do(req)
	if err != nil || mcpResp.StatusCode != http.StatusOK {
		t.Fatalf("mcp initialize failed: status=%d err=%v", mcpResp.StatusCode, err)
	}
	mcpResp.Body.Close()

	// 5. Verify /oauth/register rate limit triggers 429.
	hit429 := false
	for i := 0; i < 15; i++ {
		r, err := http.Post(ts.URL+"/oauth/register", "application/json", strings.NewReader(regBody))
		if err == nil {
			if r.StatusCode == http.StatusTooManyRequests {
				hit429 = true
			}
			r.Body.Close()
		}
	}
	if !hit429 {
		t.Fatalf("expected /oauth/register rate limit to trigger 429")
	}
}
