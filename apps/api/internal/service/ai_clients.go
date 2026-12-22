package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	oauthCodeTTL   = 5 * time.Minute
	oauthAccessTTL = time.Hour
)

func (s *Service) CreateAPIToken(ctx context.Context, name string, scope domain.Scope) (string, *domain.APIToken, error) {
	if _, err := access.Owner(ctx); err != nil {
		return "", nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, domain.Invalid("name", "token name is required")
	}
	return s.newAPIToken(ctx, s.library.Owner, name, scope)
}

func (s *Service) CreateAPITokenCLI(ctx context.Context, name string, scope domain.Scope) (string, error) {
	raw, _, err := s.newAPIToken(ctx, s.library.Console, name, scope)
	return raw, err
}

func askedScope(scope domain.Scope) (domain.Scope, error) {
	if scope == "" {
		return domain.ScopeWrite, nil
	}
	if known := scope.Values(); !slices.Contains(known, string(scope)) {
		return "", domain.Invalid("scope", "expected one of: %s", strings.Join(known, ", "))
	}
	return scope, nil
}

func (s *Service) newAPIToken(ctx context.Context, by func(context.Context, func(*store.Admin) error) error, name string, scope domain.Scope) (string, *domain.APIToken, error) {
	scope, err := askedScope(scope)
	if err != nil {
		return "", nil, err
	}
	raw, hash, err := auth.RandomToken("arz_tok_")
	if err != nil {
		return "", nil, err
	}
	tok := &domain.APIToken{Name: name, Scope: scope, CreatedAt: time.Now().UTC()}
	if err := by(ctx, func(tx *store.Admin) (err error) {
		tok.ID, err = tx.CreateAPIToken(ctx, name, scope, hash, nil, nil)
		return err
	}); err != nil {
		return "", nil, err
	}
	return raw, tok, nil
}

func (s *Service) ListAPITokens(ctx context.Context) (list []domain.APIToken, err error) {
	err = s.library.Owner(ctx, func(tx *store.Admin) error {
		list, err = tx.ListAPITokens(ctx)
		return err
	})
	return list, err
}

func (s *Service) RevokeAPIToken(ctx context.Context, id uuid.UUID) error {
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.RevokeAPIToken(ctx, id) })
}

func (s *Service) RegisterOAuthClient(ctx context.Context, name string, redirectURIs []string) (*domain.OAuthClient, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "MCP Client"
	}
	if len(redirectURIs) == 0 {
		return nil, domain.Invalid("redirect_uris", "at least one redirect_uri is required")
	}
	for _, u := range redirectURIs {
		if err := checkRedirectURI(u); err != nil {
			return nil, err
		}
	}
	c := domain.OAuthClient{
		ID:           "arz_cli_" + uuid.NewString(),
		Name:         name,
		RedirectURIs: redirectURIs,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.library.Server(ctx, func(tx *store.Admin) error { return tx.InsertOAuthClient(ctx, c) }); err != nil {
		return nil, err
	}
	return &c, nil
}

func oauthClient(ctx context.Context, tx *store.Admin, id string) (*domain.OAuthClient, error) {
	client, err := tx.GetOAuthClient(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.Invalid("client_id", "unknown client")
	}
	return client, err
}

func (s *Service) OAuthClientName(ctx context.Context, clientID string) (string, error) {
	name := ""
	err := s.library.Owner(ctx, func(tx *store.Admin) error {
		client, err := oauthClient(ctx, tx, clientID)
		if err != nil {
			return err
		}
		name = client.Name
		return nil
	})
	return name, err
}

func (s *Service) AuthorizeOAuth(ctx context.Context, clientID, redirectURI string, scope domain.Scope, codeChallenge string) (string, error) {
	code, hash, err := auth.RandomToken("arz_code_")
	if err != nil {
		return "", err
	}
	err = s.library.Owner(ctx, func(tx *store.Admin) error {
		client, err := oauthClient(ctx, tx, clientID)
		if err != nil {
			return err
		}
		if !slices.Contains(client.RedirectURIs, redirectURI) {
			return domain.Invalid("redirect_uri", "redirect_uri not registered")
		}
		if scope, err = askedScope(scope); err != nil {
			return err
		}
		if codeChallenge == "" {
			return domain.Invalid("code_challenge", "PKCE code_challenge is required")
		}
		_, err = tx.CreateOAuthGrant(ctx, client.ID, client.Name, scope, redirectURI, hash, codeChallenge, time.Now().Add(oauthCodeTTL))
		return err
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

type OAuthTokenResponse struct {
	AccessToken  string       `json:"access_token"`
	TokenType    string       `json:"token_type"`
	ExpiresIn    int          `json:"expires_in"`
	RefreshToken string       `json:"refresh_token"`
	Scope        domain.Scope `json:"scope"`
}

func (s *Service) ExchangeOAuthCode(ctx context.Context, clientID, code, redirectURI, codeVerifier string) (*OAuthTokenResponse, error) {
	return s.grantOAuthTokens(ctx, func(tx *store.Admin, refreshHash []byte) (*domain.OAuthGrant, error) {
		grant, err := tx.GetOAuthGrantByCode(ctx, auth.HashToken(code))
		if err != nil {
			return nil, unauthorized(err)
		}
		sum := sha256.Sum256([]byte(codeVerifier))
		if grant.CodeExpires == nil || time.Now().After(*grant.CodeExpires) || (clientID != "" && grant.ClientID != clientID) ||
			grant.RedirectURI != redirectURI || base64.RawURLEncoding.EncodeToString(sum[:]) != grant.CodeChallenge {
			return nil, domain.ErrUnauthorized
		}
		return grant, tx.ConsumeOAuthCode(ctx, grant.ID, refreshHash)
	})
}

func (s *Service) RefreshOAuthToken(ctx context.Context, clientID, refreshToken string) (*OAuthTokenResponse, error) {
	oldHash := auth.HashToken(refreshToken)
	return s.grantOAuthTokens(ctx, func(tx *store.Admin, refreshHash []byte) (*domain.OAuthGrant, error) {
		grant, err := tx.GetOAuthGrantByRefresh(ctx, oldHash)
		if err != nil {
			return nil, unauthorized(err)
		}
		if clientID != "" && grant.ClientID != clientID {
			return nil, domain.ErrUnauthorized
		}
		return grant, tx.RotateOAuthRefresh(ctx, grant.ID, oldHash, refreshHash)
	})
}

func (s *Service) grantOAuthTokens(ctx context.Context, claim func(tx *store.Admin, refreshHash []byte) (*domain.OAuthGrant, error)) (*OAuthTokenResponse, error) {
	refreshRaw, refreshHash, err := auth.RandomToken("arz_ref_")
	if err != nil {
		return nil, err
	}
	accessRaw, accessHash, err := auth.RandomToken("arz_oat_")
	if err != nil {
		return nil, err
	}
	res := &OAuthTokenResponse{AccessToken: accessRaw, TokenType: "Bearer", ExpiresIn: int(oauthAccessTTL.Seconds()), RefreshToken: refreshRaw}
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		grant, err := claim(tx, refreshHash)
		if err != nil {
			return err
		}
		res.Scope = grant.Scope
		expires := time.Now().Add(oauthAccessTTL)
		_, err = tx.CreateAPIToken(ctx, grant.ClientName, grant.Scope, accessHash, &grant.ID, &expires)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) ListOAuthGrants(ctx context.Context) (list []domain.OAuthGrant, err error) {
	err = s.library.Owner(ctx, func(tx *store.Admin) error {
		list, err = tx.ListOAuthGrants(ctx)
		return err
	})
	return list, err
}

func (s *Service) RevokeOAuthGrant(ctx context.Context, id uuid.UUID) error {
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.RevokeOAuthGrant(ctx, id) })
}

func checkRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return domain.Invalid("redirect_uris", "%q is not an absolute URL", raw)
	}
	if u.Fragment != "" {
		return domain.Invalid("redirect_uris", "%q must not have a fragment", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Host == "" {
			return domain.Invalid("redirect_uris", "%q has no host", raw)
		}
		return nil
	case "http":
		switch u.Hostname() {
		case "localhost", "127.0.0.1", "::1":
			return nil
		}
		return domain.Invalid("redirect_uris", "%q must use https unless it points at localhost", raw)
	case "javascript", "data", "vbscript", "file", "blob", "about", "filesystem", "view-source", "ws", "wss", "ftp":
		return domain.Invalid("redirect_uris", "%q uses a scheme that can't receive a sign-in", raw)
	}
	if !strings.Contains(u.Scheme, ".") && u.Host == "" && u.Opaque != "" {
		return domain.Invalid("redirect_uris", "%q is not a redirect address", raw)
	}
	return nil
}
