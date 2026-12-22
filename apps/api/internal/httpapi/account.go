package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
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
	huma.Register(s.api, op("getAuthStatus", "GET /api/v1/auth/status", "Read whether this server has an account and who is signed in"),
		read(s, func(ctx context.Context) (service.AuthStatus, error) {
			has, err := s.svc.HasAccount(ctx)
			st := service.AuthStatus{HasAccount: has}
			if p, ok := domain.PrincipalFrom(ctx); ok {
				st.SignedIn, st.Username, st.TwoFactor = true, p.Username, p.TwoFactor
			}
			return st, err
		}))

	huma.Register(s.api, op("checkInvite", "GET /api/v1/auth/invite/{token}", "Check that an invite still works"),
		func(ctx context.Context, in *byToken) (*out[validLink], error) {
			return answer(ctx, s, validLink{Valid: true}, s.svc.ValidateSetupInvite(ctx, in.Token))
		})

	huma.Register(s.api, op("acceptInvite", "POST /api/v1/auth/invite/accept", "Create the account from an invite and sign in"),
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

	huma.Register(s.api, op("checkPasswordReset", "GET /api/v1/auth/reset/{token}", "Check that a password reset link still works"),
		func(ctx context.Context, in *byToken) (*out[validLink], error) {
			return answer(ctx, s, validLink{Valid: true}, s.svc.ValidatePasswordReset(ctx, in.Token))
		})

	huma.Register(s.api, op("resetPassword", "POST /api/v1/auth/reset", "Set a new password with a reset link"),
		func(ctx context.Context, in *struct {
			Body struct {
				Token    string `json:"token"`
				Password string `json:"password"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.AcceptPasswordReset(ctx, in.Body.Token, in.Body.Password))
		})

	huma.Register(s.api, op("signIn", "POST /api/v1/auth/login", "Sign in with a password", "With two-factor sign-in on, the answer has a challenge_token for verifyTOTP instead of a session."),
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

	huma.Register(s.api, op("verifyTOTP", "POST /api/v1/auth/login/totp", "Finish signing in with a two-factor or recovery code"),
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

	type signedOut struct {
		SetCookie     http.Cookie `header:"Set-Cookie"`
		ClearSiteData string      `header:"Clear-Site-Data" doc:"Tells the browser to drop the files and pictures it kept."`
	}
	huma.Register(s.api, op("signOut", "POST /api/v1/auth/logout", "End this session"),
		func(ctx context.Context, _ *nothing) (*signedOut, error) {
			if err := s.svc.SignOut(ctx); err != nil && !errors.Is(err, domain.ErrUnauthorized) {
				return nil, s.refuse(ctx, err)
			}
			ended := http.Cookie{Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1}
			return &signedOut{SetCookie: ended, ClearSiteData: `"cache"`}, nil
		})

	huma.Register(s.api, op("changePassword", "POST /api/v1/account/password", "Change the password"),
		func(ctx context.Context, in *struct {
			Body struct {
				CurrentPassword string `json:"current_password"`
				NewPassword     string `json:"new_password"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.ChangePassword(ctx, in.Body.CurrentPassword, in.Body.NewPassword))
		})

	huma.Register(s.api, op("setupTOTP", "POST /api/v1/account/totp/setup", "Make a two-factor secret", "It only counts once enableTOTP gets a code made with it."), read(s, s.svc.SetupTOTP))

	huma.Register(s.api, op("enableTOTP", "POST /api/v1/account/totp/enable", "Turn two-factor sign-in on"),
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

	huma.Register(s.api, op("disableTOTP", "POST /api/v1/account/totp/disable", "Turn two-factor sign-in off"),
		func(ctx context.Context, in *struct {
			Body struct {
				Password string `json:"password"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.DisableTOTP(ctx, in.Body.Password))
		})

	huma.Register(s.api, op("listTokens", "GET /api/v1/account/tokens", "List access tokens"), read(s, s.svc.ListAPITokens))

	huma.Register(s.api, op("createToken", "POST /api/v1/account/tokens", "Make an access token", "This answer is the only one that has the token itself."),
		func(ctx context.Context, in *struct {
			Body struct {
				Name  string       `json:"name"`
				Scope domain.Scope `json:"scope,omitempty" doc:"Missing means write."`
			}
		}) (*out[struct {
			Token string           `json:"token"`
			Item  *domain.APIToken `json:"item"`
		}], error) {
			raw, item, err := s.svc.CreateAPIToken(ctx, in.Body.Name, in.Body.Scope)
			return answer(ctx, s, struct {
				Token string           `json:"token"`
				Item  *domain.APIToken `json:"item"`
			}{raw, item}, err)
		})

	huma.Register(s.api, op("revokeToken", "DELETE /api/v1/account/tokens/{id}", "Revoke an access token"), changeOne(s, s.svc.RevokeAPIToken))
	huma.Register(s.api, op("listSessions", "GET /api/v1/account/sessions", "List signed-in sessions"), read(s, s.svc.ListSessions))
	huma.Register(s.api, op("revokeSession", "DELETE /api/v1/account/sessions/{id}", "End a session"), changeOne(s, s.svc.RevokeSession))
	huma.Register(s.api, op("revokeOtherSessions", "DELETE /api/v1/account/sessions", "End every session but this one"),
		func(ctx context.Context, _ *nothing) (*nothing, error) {
			return done(ctx, s, s.svc.RevokeOtherSessions(ctx))
		})
	huma.Register(s.api, op("listOAuthGrants", "GET /api/v1/account/oauth-grants", "List connected AI clients"), read(s, s.svc.ListOAuthGrants))
	huma.Register(s.api, op("revokeOAuthGrant", "DELETE /api/v1/account/oauth-grants/{id}", "Disconnect an AI client"), changeOne(s, s.svc.RevokeOAuthGrant))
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
