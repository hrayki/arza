package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (s *Server) registerOAuth() {
	s.mux.HandleFunc("GET /.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		base := s.publicBase(r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              base + "/mcp",
			"authorization_servers": []string{base},
			"scopes_supported":      []string{"read", "write"},
		})
	})

	s.mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		base := s.publicBase(r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                base,
			"authorization_endpoint":                base + "/oauth/authorize",
			"token_endpoint":                        base + "/oauth/token",
			"registration_endpoint":                 base + "/oauth/register",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
			"scopes_supported":                      []string{"read", "write"},
		})
	})

	s.mux.HandleFunc("POST /oauth/register", func(w http.ResponseWriter, r *http.Request) {
		if !s.allowRate("oauth-reg:"+s.clientIP(r), 10) {
			http.Error(w, "too many registrations", http.StatusTooManyRequests)
			return
		}
		var body struct {
			ClientName   string   `json:"client_name"`
			RedirectURIs []string `json:"redirect_uris"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		c, err := s.svc.RegisterOAuthClient(r.Context(), body.ClientName, body.RedirectURIs)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_id":                  c.ID,
			"client_name":                c.Name,
			"redirect_uris":              c.RedirectURIs,
			"token_endpoint_auth_method": "none",
		})
	})

	s.mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := domain.PrincipalFrom(r.Context()); !ok {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		q := r.URL.Query()
		http.Redirect(w, r, "/oauth/consent?"+q.Encode(), http.StatusFound)
	})

	s.mux.HandleFunc("POST /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := domain.PrincipalFrom(r.Context()); !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			ClientID      string `json:"client_id"`
			RedirectURI   string `json:"redirect_uri"`
			Scope         string `json:"scope"`
			State         string `json:"state"`
			CodeChallenge string `json:"code_challenge"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		code, err := s.svc.AuthorizeOAuth(r.Context(), body.ClientID, body.RedirectURI, body.Scope, body.CodeChallenge)
		if err != nil {
			writeErr(w, err)
			return
		}
		u, err := url.Parse(body.RedirectURI)
		if err != nil {
			http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
			return
		}
		q := u.Query()
		q.Set("code", code)
		if body.State != "" {
			q.Set("state", body.State)
		}
		u.RawQuery = q.Encode()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"redirect": u.String()})
	})

	s.mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		grantType := r.FormValue("grant_type")
		if grantType == "" && strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			var m map[string]string
			_ = json.NewDecoder(r.Body).Decode(&m)
			for k, v := range m {
				r.Form.Set(k, v)
			}
			grantType = r.FormValue("grant_type")
		}
		switch grantType {
		case "authorization_code":
			res, err := s.svc.ExchangeOAuthCode(r.Context(), r.FormValue("client_id"), r.FormValue("code"), r.FormValue("redirect_uri"), r.FormValue("code_verifier"))
			if err != nil {
				writeErr(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(res)
		case "refresh_token":
			res, err := s.svc.RefreshOAuthToken(r.Context(), r.FormValue("client_id"), r.FormValue("refresh_token"))
			if err != nil {
				writeErr(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(res)
		default:
			http.Error(w, "unsupported grant_type", http.StatusBadRequest)
		}
	})
}
