package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerOAuth() {
	huma.Register(s.api, op("getOAuthClient", "GET /api/v1/oauth/clients/{id}", "Read the name of an AI client that asks to connect"),
		func(ctx context.Context, in *byID) (*out[struct {
			Name string `json:"name"`
		}], error) {
			name, err := s.svc.OAuthClientName(ctx, in.ID)
			return answer(ctx, s, struct {
				Name string `json:"name"`
			}{name}, err)
		})

	s.mux.HandleFunc("GET /.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		base := s.publicBase(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"resource":              base + "/mcp",
			"authorization_servers": []string{base},
			"scopes_supported":      domain.Scope("").Values(),
		})
	})

	s.mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		base := s.publicBase(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                base,
			"authorization_endpoint":                base + "/oauth/authorize",
			"token_endpoint":                        base + "/oauth/token",
			"registration_endpoint":                 base + "/oauth/register",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
			"scopes_supported":                      domain.Scope("").Values(),
		})
	})

	s.mux.HandleFunc("POST /oauth/register", s.handleOAuthRegister)
	s.mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := domain.PrincipalFrom(r.Context()); !ok {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		http.Redirect(w, r, "/oauth/consent?"+r.URL.Query().Encode(), http.StatusFound)
	})
	huma.Register(s.api, op("allowOAuthClient", "POST /oauth/authorize", "Let an AI client connect", "The answer is the client's address to go back to."),
		func(ctx context.Context, in *struct {
			Body struct {
				ClientID      string       `json:"client_id"`
				RedirectURI   string       `json:"redirect_uri"`
				Scope         domain.Scope `json:"scope"`
				State         string       `json:"state,omitempty"`
				CodeChallenge string       `json:"code_challenge"`
			}
		}) (*out[struct {
			Redirect string `json:"redirect"`
		}], error) {
			ask := in.Body
			to, err := s.allowOAuth(ctx, ask.ClientID, ask.RedirectURI, ask.Scope, ask.CodeChallenge, ask.State)
			return answer(ctx, s, struct {
				Redirect string `json:"redirect"`
			}{to}, err)
		})
	s.mux.HandleFunc("POST /oauth/token", s.handleOAuthToken)
}

func (s *Server) oauthFail(w http.ResponseWriter, r *http.Request, badInput string, err error) {
	status, why := s.explain(r.Context(), err)
	code := badInput
	switch domain.ReasonOf(err) {
	case domain.SignedOut:
		status, code, why = http.StatusBadRequest, "invalid_grant", "the code or refresh token is wrong, used or expired"
	case domain.BadInput:
		status = http.StatusBadRequest
	case domain.Unexpected:
		if status >= http.StatusInternalServerError {
			code = "server_error"
		}
	}
	writeJSON(w, status, map[string]string{"error": code, "error_description": why})
}

func (s *Server) handleOAuthRegister(w http.ResponseWriter, r *http.Request) {
	if !s.allowRate("oauth-reg:"+s.clientIP(r), 10) {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "Too many registrations. Wait a minute and try again.")
		return
	}
	var ask struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := readJSON(w, r, &ask); err != nil {
		s.oauthFail(w, r, "invalid_client_metadata", err)
		return
	}
	c, err := s.svc.RegisterOAuthClient(r.Context(), ask.ClientName, ask.RedirectURIs)
	if err != nil {
		s.oauthFail(w, r, "invalid_redirect_uri", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"token_endpoint_auth_method": "none",
	})
}

func (s *Server) allowOAuth(ctx context.Context, clientID, redirectURI string, scope domain.Scope, challenge, state string) (string, error) {
	if _, ok := domain.PrincipalFrom(ctx); !ok {
		return "", domain.ErrUnauthorized
	}
	code, err := s.svc.AuthorizeOAuth(ctx, clientID, redirectURI, scope, challenge)
	if err != nil {
		return "", err
	}
	back, err := url.Parse(redirectURI)
	if err != nil {
		return "", domain.Invalid("redirect_uri", "is not an address")
	}
	q := back.Query()
	q.Set("code", code)
	if state != "" {
		q.Set("state", state)
	}
	back.RawQuery = q.Encode()
	return back.String(), nil
}

func (s *Server) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var ask url.Values
	err := readForm(w, r, func() error {
		if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			var given map[string]string
			if json.NewDecoder(r.Body).Decode(&given) != nil {
				return domain.Refuse(domain.CutShort, "the request isn't valid JSON")
			}
			ask = r.URL.Query()
			for k, v := range given {
				ask.Set(k, v)
			}
			return nil
		}
		err := r.ParseForm()
		ask = r.Form
		return err
	})
	if err != nil {
		s.oauthFail(w, r, "invalid_request", err)
		return
	}
	var tokens *service.OAuthTokenResponse
	switch ask.Get("grant_type") {
	case "authorization_code":
		tokens, err = s.svc.ExchangeOAuthCode(r.Context(), ask.Get("client_id"), ask.Get("code"), ask.Get("redirect_uri"), ask.Get("code_verifier"))
	case "refresh_token":
		tokens, err = s.svc.RefreshOAuthToken(r.Context(), ask.Get("client_id"), ask.Get("refresh_token"))
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	if err != nil {
		s.oauthFail(w, r, "invalid_request", err)
		return
	}
	writeJSON(w, http.StatusOK, tokens)
}
