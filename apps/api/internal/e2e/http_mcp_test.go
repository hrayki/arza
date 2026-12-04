package e2e

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

func testTOTPCode(t *testing.T, secret string) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		t.Fatalf("decode totp secret: %v", err)
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := (uint32(sum[off]&0x7f) << 24) |
		(uint32(sum[off+1]) << 16) |
		(uint32(sum[off+2]) << 8) |
		uint32(sum[off+3])
	return fmt.Sprintf("%06d", n%1_000_000)
}

func TestTOTPAndSystemUpdate(t *testing.T) {
	svc, _ := newTestService(t)
	prevVer := httpapi.Version
	httpapi.Version = "0.1.0"
	defer func() { httpapi.Version = prevVer }()

	relSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/hrayki/arza/releases/tag/v0.2.0","draft":false,"prerelease":false}`))
	}))
	defer relSrv.Close()
	t.Setenv("ARZA_RELEASES_URL", relSrv.URL)

	var triggered atomic.Bool
	svc.SetUpdateTrigger(func() { triggered.Store(true) })

	srv := httpapi.New(svc)
	ts := httptest.NewServer(srv)
	defer ts.Close()

	inv, err := svc.CreateSetupInvite(context.Background())
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	acceptBody, _ := json.Marshal(map[string]string{"token": inv, "username": "dev", "password": "arza-dev-password"})
	resp, err := http.Post(ts.URL+"/api/v1/auth/invite/accept", "application/json", bytes.NewReader(acceptBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("accept invite: status=%v err=%v", resp, err)
	}
	cookies := resp.Cookies()
	resp.Body.Close()

	doJSON := func(method, path string, body any) *http.Response {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return res
	}

	r := doJSON(http.MethodPost, "/api/v1/account/totp/setup", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("totp setup: %d", r.StatusCode)
	}
	var setupOut struct {
		Secret string `json:"secret"`
		URI    string `json:"uri"`
	}
	_ = json.NewDecoder(r.Body).Decode(&setupOut)
	r.Body.Close()
	if setupOut.Secret == "" || !strings.HasPrefix(setupOut.URI, "otpauth://totp/") {
		t.Fatalf("unexpected totp setup: %+v", setupOut)
	}

	r = doJSON(http.MethodPost, "/api/v1/account/totp/enable", map[string]string{"code": testTOTPCode(t, setupOut.Secret)})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("totp enable: %d", r.StatusCode)
	}
	var enOut struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&enOut)
	r.Body.Close()
	if len(enOut.RecoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(enOut.RecoveryCodes))
	}

	loginBody, _ := json.Marshal(map[string]string{"username": "dev", "password": "arza-dev-password"})
	lr, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || lr.StatusCode != http.StatusOK {
		t.Fatalf("login with 2fa: err=%v", err)
	}
	var lout struct {
		TwoFactor      bool   `json:"two_factor"`
		ChallengeToken string `json:"challenge_token"`
	}
	_ = json.NewDecoder(lr.Body).Decode(&lout)
	lr.Body.Close()
	if !lout.TwoFactor || lout.ChallengeToken == "" {
		t.Fatalf("expected 2fa challenge, got %+v", lout)
	}

	tryCode := func(challenge, code string) int {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"challenge_token": challenge, "code": code})
		res, err := http.Post(ts.URL+"/api/v1/auth/login/totp", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("verify code: %v", err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := tryCode(lout.ChallengeToken, "000000"); code != http.StatusUnauthorized {
		t.Fatalf("a wrong code got status %d", code)
	}
	if code := tryCode(lout.ChallengeToken, enOut.RecoveryCodes[0]); code != http.StatusOK {
		t.Fatalf("the right code after one mistyped code got status %d", code)
	}

	lr, err = http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || lr.StatusCode != http.StatusOK {
		t.Fatalf("second login with 2fa: err=%v", err)
	}
	_ = json.NewDecoder(lr.Body).Decode(&lout)
	lr.Body.Close()
	for range 5 {
		tryCode(lout.ChallengeToken, "000000")
	}
	if code := tryCode(lout.ChallengeToken, enOut.RecoveryCodes[1]); code == http.StatusOK {
		t.Fatalf("a sign-in attempt still took a code after five wrong ones: status %d", code)
	}

	r = doJSON(http.MethodPost, "/api/v1/account/totp/disable", map[string]string{"password": "arza-dev-password"})
	if r.StatusCode != http.StatusNoContent && r.StatusCode != http.StatusOK {
		t.Fatalf("disable totp: %d", r.StatusCode)
	}
	r.Body.Close()

	r = doJSON(http.MethodGet, "/api/v1/system/update?refresh=true", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("check update: %d", r.StatusCode)
	}
	var uout struct {
		CurrentVersion  string `json:"current_version"`
		LatestVersion   string `json:"latest_version"`
		UpdateAvailable bool   `json:"update_available"`
		Managed         bool   `json:"managed"`
	}
	_ = json.NewDecoder(r.Body).Decode(&uout)
	r.Body.Close()
	if !uout.UpdateAvailable || uout.LatestVersion != "v0.2.0" || uout.Managed {
		t.Fatalf("unexpected update info: %+v", uout)
	}

	r = doJSON(http.MethodPost, "/api/v1/system/update", nil)
	if r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when unmanaged, got %d", r.StatusCode)
	}
	r.Body.Close()

	t.Setenv("ARZA_MANAGED", "1")
	t.Setenv("ARZA_LAUNCHER_PUBKEY", "AAAA")
	r = doJSON(http.MethodPost, "/api/v1/system/update", nil)
	if r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 under a launcher that checks only Ed25519, got %d", r.StatusCode)
	}
	r.Body.Close()
	if triggered.Load() {
		t.Fatalf("an update was handed to a launcher that checks only Ed25519")
	}

	t.Setenv("ARZA_LAUNCHER_SIGNATURES", "ed25519+ml-dsa-87")
	r = doJSON(http.MethodPost, "/api/v1/system/update", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("trigger managed update: %d", r.StatusCode)
	}
	r.Body.Close()

	deadline := time.Now().Add(2 * time.Second)
	for !triggered.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !triggered.Load() {
		t.Fatalf("expected update trigger callback to fire")
	}
}
