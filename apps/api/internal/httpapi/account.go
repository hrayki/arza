package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type signedIn[T any] = struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      T
}

type session = struct {
	Username string `json:"username"`
	Token    string `json:"token"`
}

type validLink = struct {
	Valid bool `json:"valid"`
}

type byToken = struct {
	Token string `path:"token"`
}

func (s *Server) registerAccount() {
	huma.Register(s.api, huma.Operation{OperationID: "authStatus", Method: http.MethodGet, Path: "/api/v1/auth/status"},
		read(s, func(ctx context.Context) (service.AuthStatus, error) {
			has, err := s.svc.HasAccount(ctx)
			st := service.AuthStatus{HasAccount: has}
			if p, ok := domain.PrincipalFrom(ctx); ok {
				st.SignedIn, st.Username, st.TwoFactor = true, p.Username, p.TwoFactor
			}
			return st, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "validateInvite", Method: http.MethodGet, Path: "/api/v1/auth/invite/{token}"},
		func(ctx context.Context, in *byToken) (*out[validLink], error) {
			return answer(ctx, s, validLink{Valid: true}, s.svc.ValidateSetupInvite(ctx, in.Token))
		})

	huma.Register(s.api, huma.Operation{OperationID: "acceptInvite", Method: http.MethodPost, Path: "/api/v1/auth/invite/accept"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Token    string `json:"token"`
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*signedIn[session], error) {
			tok, acc, err := s.svc.AcceptSetupInvite(ctx, in.Body.Token, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			return &signedIn[session]{SetCookie: s.makeCookie(tok), Body: session{Username: acc.Username, Token: tok}}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "validatePasswordReset", Method: http.MethodGet, Path: "/api/v1/auth/reset/{token}"},
		func(ctx context.Context, in *byToken) (*out[validLink], error) {
			return answer(ctx, s, validLink{Valid: true}, s.svc.ValidatePasswordReset(ctx, in.Token))
		})

	huma.Register(s.api, huma.Operation{OperationID: "resetPassword", Method: http.MethodPost, Path: "/api/v1/auth/reset"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token    string `json:"token"`
				Password string `json:"password"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.AcceptPasswordReset(ctx, in.Body.Token, in.Body.Password))
		})

	huma.Register(s.api, huma.Operation{OperationID: "signIn", Method: http.MethodPost, Path: "/api/v1/auth/login"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*signedIn[struct {
			Username       string `json:"username,omitempty"`
			Token          string `json:"token,omitempty"`
			TwoFactor      bool   `json:"two_factor,omitempty"`
			ChallengeToken string `json:"challenge_token,omitempty"`
		}], error) {
			res, err := s.svc.SignIn(ctx, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			out := &signedIn[struct {
				Username       string `json:"username,omitempty"`
				Token          string `json:"token,omitempty"`
				TwoFactor      bool   `json:"two_factor,omitempty"`
				ChallengeToken string `json:"challenge_token,omitempty"`
			}]{}
			if res.SessionToken != "" {
				out.SetCookie = s.makeCookie(res.SessionToken)
			}
			out.Body.Token, out.Body.Username = res.SessionToken, res.Username
			out.Body.TwoFactor, out.Body.ChallengeToken = res.TwoFactor, res.ChallengeToken
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "verifyTOTP", Method: http.MethodPost, Path: "/api/v1/auth/login/totp"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				ChallengeToken string `json:"challenge_token"`
				Code           string `json:"code"`
			}
		}) (*signedIn[session], error) {
			tok, acc, err := s.svc.VerifyLoginTOTP(ctx, in.Body.ChallengeToken, in.Body.Code, in.UserAgent)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			return &signedIn[session]{SetCookie: s.makeCookie(tok), Body: session{Username: acc.Username, Token: tok}}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "signOut", Method: http.MethodPost, Path: "/api/v1/auth/logout"},
		func(ctx context.Context, _ *nothing) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
		}, error) {
			if err := s.svc.SignOut(ctx); err != nil && !errors.Is(err, domain.ErrUnauthorized) {
				return nil, s.refuse(ctx, err)
			}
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
		}) (*nothing, error) {
			return done(ctx, s, s.svc.ChangePassword(ctx, in.Body.CurrentPassword, in.Body.NewPassword))
		})

	huma.Register(s.api, huma.Operation{OperationID: "setupTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/setup"}, read(s, s.svc.SetupTOTP))

	huma.Register(s.api, huma.Operation{OperationID: "enableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/enable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Code string `json:"code"`
			}
		}) (*out[struct {
			RecoveryCodes []string `json:"recovery_codes"`
		}], error) {
			codes, err := s.svc.EnableTOTP(ctx, in.Body.Code)
			return answer(ctx, s, struct {
				RecoveryCodes []string `json:"recovery_codes"`
			}{codes}, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "disableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/disable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Password string `json:"password"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.DisableTOTP(ctx, in.Body.Password))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listTokens", Method: http.MethodGet, Path: "/api/v1/account/tokens"}, read(s, s.svc.ListAPITokens))

	huma.Register(s.api, huma.Operation{OperationID: "createToken", Method: http.MethodPost, Path: "/api/v1/account/tokens"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name  string `json:"name"`
				Scope string `json:"scope,omitempty"`
			}
		}) (*out[struct {
			Token string          `json:"token"`
			Item  *store.APIToken `json:"item"`
		}], error) {
			raw, item, err := s.svc.CreateAPIToken(ctx, in.Body.Name, in.Body.Scope)
			return answer(ctx, s, struct {
				Token string          `json:"token"`
				Item  *store.APIToken `json:"item"`
			}{raw, item}, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "revokeToken", Method: http.MethodDelete, Path: "/api/v1/account/tokens/{id}"}, changeOne(s, s.svc.RevokeAPIToken))
	huma.Register(s.api, huma.Operation{OperationID: "listSessions", Method: http.MethodGet, Path: "/api/v1/account/sessions"}, read(s, s.svc.ListSessions))
	huma.Register(s.api, huma.Operation{OperationID: "revokeSession", Method: http.MethodDelete, Path: "/api/v1/account/sessions/{id}"}, changeOne(s, s.svc.RevokeSession))
	huma.Register(s.api, huma.Operation{OperationID: "revokeOtherSessions", Method: http.MethodDelete, Path: "/api/v1/account/sessions"},
		func(ctx context.Context, _ *nothing) (*nothing, error) {
			return done(ctx, s, s.svc.RevokeOtherSessions(ctx))
		})
	huma.Register(s.api, huma.Operation{OperationID: "listOAuthGrants", Method: http.MethodGet, Path: "/api/v1/account/oauth-grants"}, read(s, s.svc.ListOAuthGrants))
	huma.Register(s.api, huma.Operation{OperationID: "revokeOAuthGrant", Method: http.MethodDelete, Path: "/api/v1/account/oauth-grants/{id}"}, changeOne(s, s.svc.RevokeOAuthGrant))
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
