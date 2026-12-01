package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	sessionTTL     = 30 * 24 * time.Hour
	setupLinkTTL   = 7 * 24 * time.Hour
	resetLinkTTL   = time.Hour
	oauthCodeTTL   = 5 * time.Minute
	oauthAccessTTL = time.Hour
	challengeTTL   = 5 * time.Minute
	maxCodeTries   = 5
)

var (
	ErrLinkExpired = errors.New("invitation link has expired or already been used")
	ErrAlreadyInit = errors.New("server already has an account")
	ErrTOTPNeeded  = errors.New("two-factor code required")
)

type AuthStatus struct {
	HasAccount bool   `json:"has_account"`
	SignedIn   bool   `json:"signed_in"`
	Username   string `json:"username,omitempty"`
	TwoFactor  bool   `json:"two_factor,omitempty"`
}

func (s *Service) HasAccount(ctx context.Context) (bool, error) {
	return s.store.Q().HasAccount(ctx)
}

func (s *Service) CreateSetupInvite(ctx context.Context) (string, error) {
	has, err := s.store.Q().HasAccount(ctx)
	if err != nil {
		return "", err
	}
	if has {
		return "", ErrAlreadyInit
	}
	raw, hash, err := auth.RandomToken("arz_inv_")
	if err != nil {
		return "", err
	}
	if _, err := s.store.Q().CreateAccountLink(ctx, "setup", hash, time.Now().Add(setupLinkTTL)); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) ValidateSetupInvite(ctx context.Context, token string) error {
	has, err := s.store.Q().HasAccount(ctx)
	if err != nil {
		return err
	}
	if has {
		return ErrLinkExpired
	}
	link, err := s.store.Q().GetAccountLink(ctx, "setup", auth.HashToken(token))
	if err != nil || link.UsedAt != nil || time.Now().After(link.ExpiresAt) {
		return ErrLinkExpired
	}
	return nil
}

func (s *Service) AcceptSetupInvite(ctx context.Context, token, username, password, userAgent string) (string, *store.Account, error) {
	u, err := auth.NormalizeUsername(username)
	if err != nil {
		return "", nil, domain.Invalid("username", "%s", err.Error())
	}
	pwHash, err := auth.HashPassword(password)
	if err != nil {
		return "", nil, domain.Invalid("password", "%s", err.Error())
	}
	var rawSession string
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		has, err := q.HasAccount(ctx)
		if err != nil {
			return err
		}
		if has {
			return ErrLinkExpired
		}
		link, err := q.GetAccountLink(ctx, "setup", auth.HashToken(token))
		if err != nil || link.UsedAt != nil || time.Now().After(link.ExpiresAt) {
			return ErrLinkExpired
		}
		if err := q.CreateAccount(ctx, u, u, pwHash); err != nil {
			return err
		}
		if err := q.UseAccountLink(ctx, link.ID); err != nil {
			return err
		}
		if err := q.DropUnusedLinks(ctx, "setup"); err != nil {
			return err
		}
		var sessHash []byte
		rawSession, sessHash, err = auth.RandomToken("arz_s_")
		if err != nil {
			return err
		}
		_, err = q.CreateSession(ctx, sessHash, userAgent, time.Now().Add(sessionTTL))
		return err
	})
	if err != nil {
		return "", nil, err
	}
	_ = s.EnsureBuiltins(ctx)
	acc, err := s.store.Q().GetAccount(ctx)
	return rawSession, acc, err
}

func (s *Service) EnsureDevAccount(ctx context.Context, username, password string) error {
	has, err := s.store.Q().HasAccount(ctx)
	if err != nil || has {
		return err
	}
	u, err := auth.NormalizeUsername(username)
	if err != nil {
		return err
	}
	pwHash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if err := s.store.Q().CreateAccount(ctx, u, u, pwHash); err != nil {
		return err
	}
	return s.EnsureBuiltins(ctx)
}

type SignInResult struct {
	SessionToken   string `json:"-"`
	ChallengeToken string `json:"challenge_token,omitempty"`
	TwoFactor      bool   `json:"two_factor,omitempty"`
	Username       string `json:"username,omitempty"`
}

func (s *Service) SignIn(ctx context.Context, username, password, userAgent string) (*SignInResult, error) {
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if strings.ToLower(strings.TrimSpace(username)) != acc.Username || !auth.VerifyPassword(password, acc.PasswordHash) {
		return nil, domain.ErrUnauthorized
	}
	if acc.TOTPEnabledAt != nil && acc.TOTPSecret != "" {
		raw, hash, err := auth.RandomToken("arz_ch_")
		if err != nil {
			return nil, err
		}
		if err := s.store.Q().CreateLoginChallenge(ctx, hash, time.Now().Add(challengeTTL)); err != nil {
			return nil, err
		}
		return &SignInResult{ChallengeToken: raw, TwoFactor: true}, nil
	}
	raw, hash, err := auth.RandomToken("arz_s_")
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Q().CreateSession(ctx, hash, userAgent, time.Now().Add(sessionTTL)); err != nil {
		return nil, err
	}
	return &SignInResult{SessionToken: raw, Username: acc.Username}, nil
}

func (s *Service) VerifyLoginTOTP(ctx context.Context, challenge, code, userAgent string) (string, *store.Account, error) {
	hash := auth.HashToken(challenge)
	ok, err := s.store.Q().LoginChallengeValid(ctx, hash)
	if err != nil || !ok {
		return "", nil, domain.ErrUnauthorized
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return "", nil, domain.ErrUnauthorized
	}
	codeNorm := strings.ToUpper(strings.TrimSpace(code))
	verified := false
	if step, ok := auth.VerifyTOTP(acc.TOTPSecret, code, time.Now(), acc.TOTPLastStep); ok {
		_ = s.store.Q().SetTOTPLastStep(ctx, step)
		verified = true
	} else {
		codeHash := hex.EncodeToString(auth.HashToken(codeNorm))
		if idx := slices.Index(acc.RecoveryCodes, codeHash); idx >= 0 {
			remaining := append(slices.Clone(acc.RecoveryCodes[:idx]), acc.RecoveryCodes[idx+1:]...)
			_ = s.store.Q().SetAccountTOTP(ctx, acc.TOTPSecret, acc.TOTPEnabledAt, remaining)
			verified = true
		}
	}
	key := hex.EncodeToString(hash)
	s.codeMu.Lock()
	if verified {
		delete(s.codeTries, key)
	} else {
		s.codeTries[key]++
		if s.codeTries[key] >= maxCodeTries {
			delete(s.codeTries, key)
			_ = s.store.Q().DeleteLoginChallenge(ctx, hash)
		}
	}
	s.codeMu.Unlock()
	if !verified {
		return "", nil, domain.ErrUnauthorized
	}
	_ = s.store.Q().DeleteLoginChallenge(ctx, hash)
	raw, sessionHash, err := auth.RandomToken("arz_s_")
	if err != nil {
		return "", nil, err
	}
	if _, err := s.store.Q().CreateSession(ctx, sessionHash, userAgent, time.Now().Add(sessionTTL)); err != nil {
		return "", nil, err
	}
	return raw, acc, nil
}

func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (domain.Principal, error) {
	if rawToken == "" {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	sess, err := s.store.Q().GetSessionByHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	_ = s.store.Q().TouchSession(ctx, sess.ID)
	unlocked := sess.UnlockedUntil != nil && time.Now().Before(*sess.UnlockedUntil)
	return domain.Principal{
		Username:  acc.Username,
		Actor:     domain.Actor{Kind: domain.ActorUser, ID: acc.Username, Label: acc.Username},
		CanWrite:  true,
		SessionID: sess.ID,
		TwoFactor: acc.TOTPEnabledAt != nil,
		Unlocked:  unlocked,
	}, nil
}

func (s *Service) AuthenticateBearer(ctx context.Context, rawToken string) (domain.Principal, error) {
	if rawToken == "" {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	if strings.HasPrefix(rawToken, "arz_s_") {
		return s.AuthenticateSession(ctx, rawToken)
	}
	tok, err := s.store.Q().GetAPITokenByHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	_ = s.store.Q().TouchAPIToken(ctx, tok.ID)
	return domain.Principal{
		Username: acc.Username,
		Actor:    domain.Actor{Kind: domain.ActorClient, ID: tok.ID.String(), Label: tok.Name},
		CanWrite: tok.Scope == "write",
	}, nil
}

func (s *Service) SignOut(ctx context.Context) error {
	p, err := principal(ctx)
	if err != nil {
		return err
	}
	if p.SessionID != uuid.Nil {
		return s.store.Q().RevokeSession(ctx, p.SessionID)
	}
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, current, next string) error {
	p, err := owner(ctx)
	if err != nil {
		return err
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(current, acc.PasswordHash) {
		return domain.Invalid("current_password", "current password is incorrect")
	}
	h, err := auth.HashPassword(next)
	if err != nil {
		return domain.Invalid("new_password", "%s", err.Error())
	}
	return s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.UpdateAccountPassword(ctx, h); err != nil {
			return err
		}
		return q.RevokeOtherSessions(ctx, p.SessionID)
	})
}

type SessionInfo struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Current    bool      `json:"current"`
}

func (s *Service) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	p, err := owner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.Q().ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, SessionInfo{ID: r.ID, UserAgent: r.UserAgent, CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt, Current: r.ID == p.SessionID})
	}
	return out, nil
}

func (s *Service) RevokeSession(ctx context.Context, id uuid.UUID) error {
	if _, err := owner(ctx); err != nil {
		return err
	}
	return s.store.Q().RevokeSession(ctx, id)
}

func (s *Service) RevokeOtherSessions(ctx context.Context) error {
	p, err := owner(ctx)
	if err != nil {
		return err
	}
	return s.store.Q().RevokeOtherSessions(ctx, p.SessionID)
}

func (s *Service) CreatePasswordResetLink(ctx context.Context) (string, error) {
	if _, err := s.store.Q().GetAccount(ctx); err != nil {
		return "", err
	}
	raw, hash, err := auth.RandomToken("arz_rst_")
	if err != nil {
		return "", err
	}
	if _, err := s.store.Q().CreateAccountLink(ctx, "password_reset", hash, time.Now().Add(resetLinkTTL)); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) ValidatePasswordReset(ctx context.Context, token string) error {
	link, err := s.store.Q().GetAccountLink(ctx, "password_reset", auth.HashToken(token))
	if err != nil || link.UsedAt != nil || time.Now().After(link.ExpiresAt) {
		return ErrLinkExpired
	}
	return nil
}

func (s *Service) AcceptPasswordReset(ctx context.Context, token, newPassword string) error {
	pwHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return domain.Invalid("password", "%s", err.Error())
	}
	return s.store.InTx(ctx, func(q *store.Queries) error {
		link, err := q.GetAccountLink(ctx, "password_reset", auth.HashToken(token))
		if err != nil || link.UsedAt != nil || time.Now().After(link.ExpiresAt) {
			return ErrLinkExpired
		}
		if err := q.UpdateAccountPassword(ctx, pwHash); err != nil {
			return err
		}
		if err := q.RevokeOtherSessions(ctx, uuid.Nil); err != nil {
			return err
		}
		return q.UseAccountLink(ctx, link.ID)
	})
}

func (s *Service) CreateAPIToken(ctx context.Context, name, scope string) (string, *store.APIToken, error) {
	if _, err := owner(ctx); err != nil {
		return "", nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, domain.Invalid("name", "token name is required")
	}
	if scope != "read" && scope != "write" {
		scope = "write"
	}
	raw, hash, err := auth.RandomToken("arz_tok_")
	if err != nil {
		return "", nil, err
	}
	id, err := s.store.Q().CreateAPIToken(ctx, name, scope, hash, nil, nil)
	if err != nil {
		return "", nil, err
	}
	return raw, &store.APIToken{ID: id, Name: name, Scope: scope, CreatedAt: time.Now().UTC()}, nil
}

func (s *Service) CreateAPITokenCLI(ctx context.Context, name, scope string) (string, error) {
	if scope != "read" && scope != "write" {
		scope = "write"
	}
	raw, hash, err := auth.RandomToken("arz_tok_")
	if err != nil {
		return "", err
	}
	_, err = s.store.Q().CreateAPIToken(ctx, name, scope, hash, nil, nil)
	return raw, err
}

func (s *Service) ListAPITokens(ctx context.Context) ([]store.APIToken, error) {
	if _, err := owner(ctx); err != nil {
		return nil, err
	}
	return s.store.Q().ListAPITokens(ctx)
}

func (s *Service) RevokeAPIToken(ctx context.Context, id uuid.UUID) error {
	if _, err := owner(ctx); err != nil {
		return err
	}
	return s.store.Q().RevokeAPIToken(ctx, id)
}

func (s *Service) RegisterOAuthClient(ctx context.Context, name string, redirectURIs []string) (*store.OAuthClient, error) {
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
	c := store.OAuthClient{
		ID:           "arz_cli_" + uuid.NewString(),
		Name:         name,
		RedirectURIs: redirectURIs,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.Q().InsertOAuthClient(ctx, c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Service) OAuthClientName(ctx context.Context, clientID string) (string, error) {
	if _, err := owner(ctx); err != nil {
		return "", err
	}
	client, err := s.store.Q().GetOAuthClient(ctx, clientID)
	if err != nil {
		return "", domain.Invalid("client_id", "unknown client")
	}
	return client.Name, nil
}

func (s *Service) AuthorizeOAuth(ctx context.Context, clientID, redirectURI, scope, codeChallenge string) (string, error) {
	if _, err := owner(ctx); err != nil {
		return "", err
	}
	client, err := s.store.Q().GetOAuthClient(ctx, clientID)
	if err != nil {
		return "", domain.Invalid("client_id", "unknown client")
	}
	if !slices.Contains(client.RedirectURIs, redirectURI) {
		return "", domain.Invalid("redirect_uri", "redirect_uri not registered")
	}
	if scope != "read" && scope != "write" {
		scope = "write"
	}
	if codeChallenge == "" {
		return "", domain.Invalid("code_challenge", "PKCE code_challenge is required")
	}
	code, hash, err := auth.RandomToken("arz_code_")
	if err != nil {
		return "", err
	}
	if _, err := s.store.Q().CreateOAuthGrant(ctx, client.ID, client.Name, scope, redirectURI, hash, codeChallenge, time.Now().Add(oauthCodeTTL)); err != nil {
		return "", err
	}
	return code, nil
}

type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

func (s *Service) ExchangeOAuthCode(ctx context.Context, clientID, code, redirectURI, codeVerifier string) (*OAuthTokenResponse, error) {
	grant, err := s.store.Q().GetOAuthGrantByCode(ctx, auth.HashToken(code))
	if err != nil || grant.CodeExpires == nil || time.Now().After(*grant.CodeExpires) {
		return nil, domain.ErrUnauthorized
	}
	if clientID != "" && grant.ClientID != clientID {
		return nil, domain.ErrUnauthorized
	}
	if grant.RedirectURI != redirectURI {
		return nil, domain.ErrUnauthorized
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != grant.CodeChallenge {
		return nil, domain.ErrUnauthorized
	}
	refreshRaw, refreshHash, err := auth.RandomToken("arz_ref_")
	if err != nil {
		return nil, err
	}
	accessRaw, accessHash, err := auth.RandomToken("arz_oat_")
	if err != nil {
		return nil, err
	}
	exp := time.Now().Add(oauthAccessTTL)
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.ConsumeOAuthCode(ctx, grant.ID, refreshHash); err != nil {
			return err
		}
		_, err := q.CreateAPIToken(ctx, grant.ClientName, grant.Scope, accessHash, &grant.ID, &exp)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &OAuthTokenResponse{
		AccessToken:  accessRaw,
		TokenType:    "Bearer",
		ExpiresIn:    int(oauthAccessTTL.Seconds()),
		RefreshToken: refreshRaw,
		Scope:        grant.Scope,
	}, nil
}

func (s *Service) RefreshOAuthToken(ctx context.Context, clientID, refreshToken string) (*OAuthTokenResponse, error) {
	oldHash := auth.HashToken(refreshToken)
	grant, err := s.store.Q().GetOAuthGrantByRefresh(ctx, oldHash)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if clientID != "" && grant.ClientID != clientID {
		return nil, domain.ErrUnauthorized
	}
	nextRefresh, refreshHash, err := auth.RandomToken("arz_ref_")
	if err != nil {
		return nil, err
	}
	accessRaw, accessHash, err := auth.RandomToken("arz_oat_")
	if err != nil {
		return nil, err
	}
	exp := time.Now().Add(oauthAccessTTL)
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.RotateOAuthRefresh(ctx, grant.ID, oldHash, refreshHash); err != nil {
			return err
		}
		_, err := q.CreateAPIToken(ctx, grant.ClientName, grant.Scope, accessHash, &grant.ID, &exp)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &OAuthTokenResponse{
		AccessToken:  accessRaw,
		TokenType:    "Bearer",
		ExpiresIn:    int(oauthAccessTTL.Seconds()),
		RefreshToken: nextRefresh,
		Scope:        grant.Scope,
	}, nil
}

func (s *Service) ListOAuthGrants(ctx context.Context) ([]store.OAuthGrant, error) {
	if _, err := owner(ctx); err != nil {
		return nil, err
	}
	return s.store.Q().ListOAuthGrants(ctx)
}

func (s *Service) RevokeOAuthGrant(ctx context.Context, id uuid.UUID) error {
	if _, err := owner(ctx); err != nil {
		return err
	}
	return s.store.Q().RevokeOAuthGrant(ctx, id)
}

type TOTPSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

func (s *Service) SetupTOTP(ctx context.Context) (*TOTPSetup, error) {
	if _, err := owner(ctx); err != nil {
		return nil, err
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return nil, err
	}
	if acc.TOTPEnabledAt != nil {
		return nil, domain.Invalid("totp", "two-factor sign-in is already on; turn it off first")
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	if err := s.store.Q().SetAccountTOTP(ctx, secret, nil, nil); err != nil {
		return nil, err
	}
	return &TOTPSetup{
		Secret: secret,
		URI:    auth.TOTPUri(secret, acc.Username),
	}, nil
}

func (s *Service) EnableTOTP(ctx context.Context, code string) ([]string, error) {
	if _, err := owner(ctx); err != nil {
		return nil, err
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return nil, err
	}
	if acc.TOTPSecret == "" {
		return nil, domain.Invalid("code", "start authenticator setup first")
	}
	step, ok := auth.VerifyTOTP(acc.TOTPSecret, code, time.Now(), 0)
	if !ok {
		return nil, domain.Invalid("code", "invalid 6-digit authenticator code")
	}
	plain, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if err := s.store.Q().SetAccountTOTP(ctx, acc.TOTPSecret, &now, hashes); err != nil {
		return nil, err
	}
	_ = s.store.Q().SetTOTPLastStep(ctx, step)
	return plain, nil
}

func (s *Service) DisableTOTP(ctx context.Context, password string) error {
	if _, err := owner(ctx); err != nil {
		return err
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(password, acc.PasswordHash) {
		return domain.Invalid("password", "password is incorrect")
	}
	if err := s.store.Q().SetAccountTOTP(ctx, "", nil, nil); err != nil {
		return err
	}
	_ = s.store.Q().SetTOTPLastStep(ctx, 0)
	return nil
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
