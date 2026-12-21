package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Server) registerAccount() {
	huma.Register(s.api, huma.Operation{OperationID: "authStatus", Method: http.MethodGet, Path: "/api/v1/auth/status"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body service.AuthStatus }, error) {
			has, err := s.svc.HasAccount(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			st := service.AuthStatus{HasAccount: has}
			if p, ok := domain.PrincipalFrom(ctx); ok {
				st.SignedIn = true
				st.Username = p.Username
				st.TwoFactor = p.TwoFactor
			}
			return &struct{ Body service.AuthStatus }{Body: st}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "validateInvite", Method: http.MethodGet, Path: "/api/v1/auth/invite/{token}"},
		func(ctx context.Context, in *struct {
			Token string `path:"token"`
		}) (*struct {
			Body struct {
				Valid bool `json:"valid"`
			}
		}, error) {
			if err := s.svc.ValidateSetupInvite(ctx, in.Token); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Valid bool `json:"valid"`
				}
			}{}
			out.Body.Valid = true
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "acceptInvite", Method: http.MethodPost, Path: "/api/v1/auth/invite/accept"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Token    string `json:"token"`
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username string `json:"username"`
				Token    string `json:"token"`
			}
		}, error) {
			tok, acc, err := s.svc.AcceptSetupInvite(ctx, in.Body.Token, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username string `json:"username"`
					Token    string `json:"token"`
				}
			}{
				SetCookie: s.makeCookie(tok),
			}
			out.Body.Username = acc.Username
			out.Body.Token = tok
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "validatePasswordReset", Method: http.MethodGet, Path: "/api/v1/auth/reset/{token}"},
		func(ctx context.Context, in *struct {
			Token string `path:"token"`
		}) (*struct {
			Body struct {
				Valid bool `json:"valid"`
			}
		}, error) {
			if err := s.svc.ValidatePasswordReset(ctx, in.Token); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Valid bool `json:"valid"`
				}
			}{}
			out.Body.Valid = true
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "resetPassword", Method: http.MethodPost, Path: "/api/v1/auth/reset"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token    string `json:"token"`
				Password string `json:"password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.AcceptPasswordReset(ctx, in.Body.Token, in.Body.Password))
		})

	huma.Register(s.api, huma.Operation{OperationID: "signIn", Method: http.MethodPost, Path: "/api/v1/auth/login"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username       string `json:"username,omitempty"`
				Token          string `json:"token,omitempty"`
				TwoFactor      bool   `json:"two_factor,omitempty"`
				ChallengeToken string `json:"challenge_token,omitempty"`
			}
		}, error) {
			res, err := s.svc.SignIn(ctx, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username       string `json:"username,omitempty"`
					Token          string `json:"token,omitempty"`
					TwoFactor      bool   `json:"two_factor,omitempty"`
					ChallengeToken string `json:"challenge_token,omitempty"`
				}
			}{}
			if res.SessionToken != "" {
				out.SetCookie = s.makeCookie(res.SessionToken)
				out.Body.Token = res.SessionToken
			}
			out.Body.Username = res.Username
			out.Body.TwoFactor = res.TwoFactor
			out.Body.ChallengeToken = res.ChallengeToken
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "verifyTOTP", Method: http.MethodPost, Path: "/api/v1/auth/login/totp"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				ChallengeToken string `json:"challenge_token"`
				Code           string `json:"code"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username string `json:"username"`
				Token    string `json:"token"`
			}
		}, error) {
			tok, acc, err := s.svc.VerifyLoginTOTP(ctx, in.Body.ChallengeToken, in.Body.Code, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username string `json:"username"`
					Token    string `json:"token"`
				}
			}{SetCookie: s.makeCookie(tok)}
			out.Body.Username = acc.Username
			out.Body.Token = tok
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "signOut", Method: http.MethodPost, Path: "/api/v1/auth/logout"},
		func(ctx context.Context, _ *struct{}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
		}, error) {
			_ = s.svc.SignOut(ctx)
			return &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
			}{SetCookie: http.Cookie{Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1}}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "changePassword", Method: http.MethodPost, Path: "/api/v1/account/password"},
		func(ctx context.Context, in *struct {
			Body struct {
				CurrentPassword string `json:"current_password"`
				NewPassword     string `json:"new_password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.ChangePassword(ctx, in.Body.CurrentPassword, in.Body.NewPassword))
		})

	huma.Register(s.api, huma.Operation{OperationID: "setupTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/setup"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body *service.TOTPSetup }, error) {
			res, err := s.svc.SetupTOTP(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.TOTPSetup }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "enableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/enable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Code string `json:"code"`
			}
		}) (*struct {
			Body struct {
				RecoveryCodes []string `json:"recovery_codes"`
			}
		}, error) {
			codes, err := s.svc.EnableTOTP(ctx, in.Body.Code)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					RecoveryCodes []string `json:"recovery_codes"`
				}
			}{}
			out.Body.RecoveryCodes = codes
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "disableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/disable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Password string `json:"password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.DisableTOTP(ctx, in.Body.Password))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listTokens", Method: http.MethodGet, Path: "/api/v1/account/tokens"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.APIToken }, error) {
			res, err := s.svc.ListAPITokens(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.APIToken }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "createToken", Method: http.MethodPost, Path: "/api/v1/account/tokens"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name  string `json:"name"`
				Scope string `json:"scope,omitempty"`
			}
		}) (*struct {
			Body struct {
				Token string          `json:"token"`
				Item  *store.APIToken `json:"item"`
			}
		}, error) {
			raw, item, err := s.svc.CreateAPIToken(ctx, in.Body.Name, in.Body.Scope)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Token string          `json:"token"`
					Item  *store.APIToken `json:"item"`
				}
			}{}
			out.Body.Token = raw
			out.Body.Item = item
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "revokeToken", Method: http.MethodDelete, Path: "/api/v1/account/tokens/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeAPIToken(ctx, id))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listSessions", Method: http.MethodGet, Path: "/api/v1/account/sessions"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.SessionInfo }, error) {
			res, err := s.svc.ListSessions(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.SessionInfo }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "revokeSession", Method: http.MethodDelete, Path: "/api/v1/account/sessions/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeSession(ctx, id))
		})

	huma.Register(s.api, huma.Operation{OperationID: "revokeOtherSessions", Method: http.MethodDelete, Path: "/api/v1/account/sessions"},
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.RevokeOtherSessions(ctx))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listOAuthGrants", Method: http.MethodGet, Path: "/api/v1/account/oauth-grants"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.OAuthGrant }, error) {
			res, err := s.svc.ListOAuthGrants(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.OAuthGrant }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "revokeOAuthGrant", Method: http.MethodDelete, Path: "/api/v1/account/oauth-grants/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeOAuthGrant(ctx, id))
		})

	huma.Register(s.api, huma.Operation{OperationID: "getOAuthClient", Method: http.MethodGet, Path: "/api/v1/oauth/clients/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Name string `json:"name"`
			}
		}, error) {
			name, err := s.svc.OAuthClientName(ctx, in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Name string `json:"name"`
				}
			}{}
			out.Body.Name = name
			return out, nil
		})
}

func (s *Server) makeCookie(token string) http.Cookie {
	secure := strings.HasPrefix(s.svc.Config().PublicURL, "https://")
	return http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	}
}
