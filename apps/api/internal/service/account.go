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
	"github.com/hrayki/arza/apps/api/internal/service/access"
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
	ErrLinkExpired      = domain.Refuse(domain.Gone, "this setup link has expired or was already used")
	ErrResetLinkExpired = domain.Refuse(domain.Gone, "this reset link has expired or was already used")
	ErrAlreadyInit      = errors.New("server already has an account")
)

type AuthStatus struct {
	HasAccount bool   `json:"has_account"`
	SignedIn   bool   `json:"signed_in"`
	Username   string `json:"username,omitempty"`
	TwoFactor  bool   `json:"two_factor,omitempty"`
}

func (s *Service) HasAccount(ctx context.Context) (has bool, err error) {
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		has, err = tx.HasAccount(ctx)
		return err
	})
	return has, err
}

func (s *Service) CreateSetupInvite(ctx context.Context) (string, error) {
	raw, hash, err := auth.RandomToken("arz_inv_")
	if err != nil {
		return "", err
	}
	err = s.library.Console(ctx, func(tx *store.Admin) error {
		if has, err := tx.HasAccount(ctx); err != nil {
			return err
		} else if has {
			return ErrAlreadyInit
		}
		_, err := tx.CreateAccountLink(ctx, "setup", hash, time.Now().Add(setupLinkTTL))
		return err
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

func usableLink(ctx context.Context, tx *store.Admin, purpose, token string, expired error) (*store.AccountLink, error) {
	link, err := tx.GetAccountLink(ctx, purpose, auth.HashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, expired
	}
	if err != nil {
		return nil, err
	}
	if link.UsedAt != nil || time.Now().After(link.ExpiresAt) {
		return nil, expired
	}
	return link, nil
}

func setupLink(ctx context.Context, tx *store.Admin, token string) (*store.AccountLink, error) {
	if has, err := tx.HasAccount(ctx); err != nil {
		return nil, err
	} else if has {
		return nil, ErrLinkExpired
	}
	return usableLink(ctx, tx, "setup", token, ErrLinkExpired)
}

func (s *Service) ValidateSetupInvite(ctx context.Context, token string) error {
	return s.library.Server(ctx, func(tx *store.Admin) error {
		_, err := setupLink(ctx, tx, token)
		return err
	})
}

func (s *Service) AcceptSetupInvite(ctx context.Context, token, username, password, userAgent string) (string, *domain.Account, error) {
	u, err := auth.NormalizeUsername(username)
	if err != nil {
		return "", nil, domain.Invalid("username", "%s", err.Error())
	}
	pwHash, err := auth.HashPassword(password)
	if err != nil {
		return "", nil, domain.Invalid("password", "%s", err.Error())
	}
	rawSession := ""
	var acc *domain.Account
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		link, err := setupLink(ctx, tx, token)
		if err != nil {
			return err
		}
		if err := tx.CreateAccount(ctx, u, pwHash); err != nil {
			return err
		}
		if err := tx.UseAccountLink(ctx, link.ID); err != nil {
			return err
		}
		if err := tx.DropUnusedLinks(ctx, "setup"); err != nil {
			return err
		}
		if rawSession, err = startSession(ctx, tx, userAgent); err != nil {
			return err
		}
		acc, err = tx.GetAccount(ctx)
		return err
	})
	if err != nil {
		return "", nil, err
	}
	if err := s.EnsureBuiltins(ctx); err != nil {
		s.log.Error("create the built-in folders", "err", err)
	}
	return rawSession, acc, nil
}

func startSession(ctx context.Context, tx *store.Admin, userAgent string) (string, error) {
	raw, hash, err := auth.RandomToken("arz_s_")
	if err != nil {
		return "", err
	}
	_, err = tx.CreateSession(ctx, hash, userAgent, time.Now().Add(sessionTTL))
	return raw, err
}

func (s *Service) EnsureDevAccount(ctx context.Context, username, password string) error {
	if err := access.Console(ctx); err != nil {
		return err
	}
	has, err := s.HasAccount(ctx)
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
	if err := s.library.Console(ctx, func(tx *store.Admin) error { return tx.CreateAccount(ctx, u, pwHash) }); err != nil {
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

func (s *Service) account(ctx context.Context) (acc *domain.Account, err error) {
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		acc, err = tx.GetAccount(ctx)
		return err
	})
	return acc, err
}

func (s *Service) SignIn(ctx context.Context, username, password, userAgent string) (*SignInResult, error) {
	acc, err := s.account(ctx)
	if err != nil {
		return nil, unauthorized(err)
	}
	if strings.ToLower(strings.TrimSpace(username)) != acc.Username || !auth.VerifyPassword(password, acc.PasswordHash) {
		return nil, domain.ErrUnauthorized
	}
	res := &SignInResult{}
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		now, err := tx.GetAccount(ctx)
		if err != nil {
			return unauthorized(err)
		}
		if now.PasswordHash != acc.PasswordHash {
			return domain.ErrUnauthorized
		}
		if now.TOTPEnabledAt == nil || now.TOTPSecret == "" {
			res.Username = now.Username
			res.SessionToken, err = startSession(ctx, tx, userAgent)
			return err
		}
		raw, hash, err := auth.RandomToken("arz_ch_")
		if err != nil {
			return err
		}
		res.ChallengeToken, res.TwoFactor = raw, true
		return tx.CreateLoginChallenge(ctx, hash, time.Now().Add(challengeTTL))
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func unauthorized(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrUnauthorized
	}
	return err
}

func (s *Service) VerifyLoginTOTP(ctx context.Context, challenge, code, userAgent string) (string, *domain.Account, error) {
	hash := auth.HashToken(challenge)
	key := hex.EncodeToString(hash)
	s.codeMu.Lock()
	defer s.codeMu.Unlock()
	session := ""
	var acc *domain.Account
	verified, tries := false, s.codeTries[key]+1
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		if ok, err := tx.LoginChallengeValid(ctx, hash); err != nil {
			return err
		} else if !ok {
			return domain.ErrUnauthorized
		}
		var err error
		if acc, err = tx.GetAccount(ctx); err != nil {
			return unauthorized(err)
		}
		if verified, err = useLoginCode(ctx, tx, acc, code); err != nil {
			return err
		}
		if verified || tries >= maxCodeTries {
			if err := tx.DeleteLoginChallenge(ctx, hash); err != nil {
				return err
			}
		}
		if verified {
			session, err = startSession(ctx, tx, userAgent)
		}
		return err
	})
	over := err == nil && (verified || tries >= maxCodeTries)
	if over || errors.Is(err, domain.ErrUnauthorized) {
		delete(s.codeTries, key)
	} else {
		s.codeTries[key] = tries
	}
	if err != nil {
		return "", nil, err
	}
	if !verified {
		return "", nil, domain.ErrUnauthorized
	}
	return session, acc, nil
}

func useLoginCode(ctx context.Context, tx *store.Admin, acc *domain.Account, code string) (bool, error) {
	if step, ok := auth.VerifyTOTP(acc.TOTPSecret, code, time.Now(), acc.TOTPLastStep); ok {
		return true, tx.SetTOTPLastStep(ctx, step)
	}
	used := slices.Index(acc.RecoveryCodes, hex.EncodeToString(auth.HashToken(strings.ToUpper(strings.TrimSpace(code)))))
	if used < 0 {
		return false, nil
	}
	return true, tx.SetRecoveryCodes(ctx, slices.Delete(slices.Clone(acc.RecoveryCodes), used, used+1))
}

func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (domain.Principal, error) {
	if rawToken == "" {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	var who domain.Principal
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		sess, err := tx.GetSessionByHash(ctx, auth.HashToken(rawToken))
		if err != nil {
			return unauthorized(err)
		}
		acc, err := tx.GetAccount(ctx)
		if err != nil {
			return unauthorized(err)
		}
		who = ownerPrincipal(acc)
		who.SessionID = sess.ID
		return tx.TouchSession(ctx, sess.ID)
	})
	if err != nil {
		return domain.Principal{}, err
	}
	return who, nil
}

func (s *Service) AuthenticateBearer(ctx context.Context, rawToken string) (domain.Principal, error) {
	if strings.HasPrefix(rawToken, "arz_s_") {
		return s.AuthenticateSession(ctx, rawToken)
	}
	if rawToken == "" {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	var who domain.Principal
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		tok, err := tx.GetAPITokenByHash(ctx, auth.HashToken(rawToken))
		if err != nil {
			return unauthorized(err)
		}
		acc, err := tx.GetAccount(ctx)
		if err != nil {
			return unauthorized(err)
		}
		who = clientPrincipal(acc, tok)
		return tx.TouchAPIToken(ctx, tok.ID)
	})
	if err != nil {
		return domain.Principal{}, err
	}
	return who, nil
}

func ownerPrincipal(acc *domain.Account) domain.Principal {
	return domain.Principal{
		Username:  acc.Username,
		Actor:     domain.Actor{Kind: domain.ActorUser, ID: acc.Username, Label: acc.Username},
		CanWrite:  true,
		TwoFactor: acc.TOTPEnabledAt != nil,
	}
}

func clientPrincipal(acc *domain.Account, tok *domain.APIToken) domain.Principal {
	return domain.Principal{
		Username: acc.Username,
		Actor:    domain.Actor{Kind: domain.ActorClient, ID: tok.ID.String(), Label: tok.Name},
		CanWrite: tok.Scope == "write",
	}
}

func (s *Service) SignOut(ctx context.Context) error {
	who, err := access.Asker(ctx)
	if err != nil || who.SessionID == uuid.Nil {
		return err
	}
	defer s.sessionsChanged.ring()
	return s.library.Server(ctx, func(tx *store.Admin) error { return tx.RevokeSession(ctx, who.SessionID) })
}

func (s *Service) checkPassword(ctx context.Context, field, password string) error {
	if _, err := access.Owner(ctx); err != nil {
		return err
	}
	acc, err := s.account(ctx)
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(password, acc.PasswordHash) {
		return domain.Invalid(field, "%s is incorrect", strings.ReplaceAll(field, "_", " "))
	}
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, current, next string) error {
	if err := s.checkPassword(ctx, "current_password", current); err != nil {
		return err
	}
	h, err := auth.HashPassword(next)
	if err != nil {
		return domain.Invalid("new_password", "%s", err.Error())
	}
	defer s.sessionsChanged.ring()
	return s.library.Owner(ctx, func(tx *store.Admin) error {
		if err := tx.UpdateAccountPassword(ctx, h); err != nil {
			return err
		}
		return tx.RevokeOtherSessions(ctx, tx.Who().SessionID)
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
	out := []SessionInfo{}
	err := s.library.Owner(ctx, func(tx *store.Admin) error {
		rows, err := tx.ListSessions(ctx)
		for _, r := range rows {
			out = append(out, SessionInfo{ID: r.ID, UserAgent: r.UserAgent, CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt, Current: r.ID == tx.Who().SessionID})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) RevokeSession(ctx context.Context, id uuid.UUID) error {
	defer s.sessionsChanged.ring()
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.RevokeSession(ctx, id) })
}

func (s *Service) RevokeOtherSessions(ctx context.Context) error {
	defer s.sessionsChanged.ring()
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.RevokeOtherSessions(ctx, tx.Who().SessionID) })
}

func (s *Service) CreatePasswordResetLink(ctx context.Context) (string, error) {
	raw, hash, err := auth.RandomToken("arz_rst_")
	if err != nil {
		return "", err
	}
	err = s.library.Console(ctx, func(tx *store.Admin) error {
		if _, err := tx.GetAccount(ctx); err != nil {
			return err
		}
		_, err := tx.CreateAccountLink(ctx, "password_reset", hash, time.Now().Add(resetLinkTTL))
		return err
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) ValidatePasswordReset(ctx context.Context, token string) error {
	return s.library.Server(ctx, func(tx *store.Admin) error {
		_, err := usableLink(ctx, tx, "password_reset", token, ErrResetLinkExpired)
		return err
	})
}

func (s *Service) AcceptPasswordReset(ctx context.Context, token, newPassword string) error {
	pwHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return domain.Invalid("password", "%s", err.Error())
	}
	defer s.sessionsChanged.ring()
	return s.library.Server(ctx, func(tx *store.Admin) error {
		link, err := usableLink(ctx, tx, "password_reset", token, ErrResetLinkExpired)
		if err != nil {
			return err
		}
		if err := tx.UpdateAccountPassword(ctx, pwHash); err != nil {
			return err
		}
		if err := tx.RevokeOtherSessions(ctx, uuid.Nil); err != nil {
			return err
		}
		return tx.UseAccountLink(ctx, link.ID)
	})
}

func (s *Service) CreateAPIToken(ctx context.Context, name, scope string) (string, *domain.APIToken, error) {
	if _, err := access.Owner(ctx); err != nil {
		return "", nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, domain.Invalid("name", "token name is required")
	}
	return s.newAPIToken(ctx, s.library.Owner, name, scope)
}

func (s *Service) CreateAPITokenCLI(ctx context.Context, name, scope string) (string, error) {
	raw, _, err := s.newAPIToken(ctx, s.library.Console, name, scope)
	return raw, err
}

func (s *Service) newAPIToken(ctx context.Context, by func(context.Context, func(*store.Admin) error) error, name, scope string) (string, *domain.APIToken, error) {
	if scope != "read" && scope != "write" {
		scope = "write"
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

func (s *Service) AuthorizeOAuth(ctx context.Context, clientID, redirectURI, scope, codeChallenge string) (string, error) {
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
		if scope != "read" && scope != "write" {
			scope = "write"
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
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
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

type TOTPSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

func (s *Service) SetupTOTP(ctx context.Context) (*TOTPSetup, error) {
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	setup := &TOTPSetup{Secret: secret}
	err = s.library.Owner(ctx, func(tx *store.Admin) error {
		acc, err := tx.GetAccount(ctx)
		if err != nil {
			return err
		}
		if acc.TOTPEnabledAt != nil {
			return domain.Invalid("totp", "two-factor sign-in is already on; turn it off first")
		}
		setup.URI = auth.TOTPUri(secret, acc.Username)
		return tx.SetAccountTOTP(ctx, secret, nil, nil)
	})
	if err != nil {
		return nil, err
	}
	return setup, nil
}

func (s *Service) EnableTOTP(ctx context.Context, code string) ([]string, error) {
	plain, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	err = s.library.Owner(ctx, func(tx *store.Admin) error {
		acc, err := tx.GetAccount(ctx)
		if err != nil {
			return err
		}
		if acc.TOTPSecret == "" {
			return domain.Invalid("code", "start authenticator setup first")
		}
		step, ok := auth.VerifyTOTP(acc.TOTPSecret, code, time.Now(), acc.TOTPLastStep)
		if !ok {
			return domain.Invalid("code", "invalid 6-digit authenticator code")
		}
		now := time.Now().UTC()
		if err := tx.SetAccountTOTP(ctx, acc.TOTPSecret, &now, hashes); err != nil {
			return err
		}
		return tx.SetTOTPLastStep(ctx, step)
	})
	if err != nil {
		return nil, err
	}
	return plain, nil
}

func (s *Service) DisableTOTP(ctx context.Context, password string) error {
	if err := s.checkPassword(ctx, "password", password); err != nil {
		return err
	}
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.SetAccountTOTP(ctx, "", nil, nil) })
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
