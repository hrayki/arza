package service

import (
	"context"
	"encoding/hex"
	"errors"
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
	sessionTTL   = 30 * 24 * time.Hour
	challengeTTL = 5 * time.Minute
	maxCodeTries = 5
)

func startSession(ctx context.Context, tx *store.Admin, userAgent string) (string, error) {
	raw, hash, err := auth.RandomToken("arz_s_")
	if err != nil {
		return "", err
	}
	_, err = tx.CreateSession(ctx, hash, userAgent, time.Now().Add(sessionTTL))
	return raw, err
}

type SignInResult struct {
	SessionToken   string `json:"-"`
	ChallengeToken string `json:"challenge_token,omitempty"`
	TwoFactor      bool   `json:"two_factor,omitempty"`
	Username       string `json:"username,omitempty"`
}

var (
	errNotSetUp      = domain.Refuse(domain.SignedOut, "Arza isn't set up yet. Run arza invite on the server for a link to set it up")
	errWrongPassword = domain.Refuse(domain.SignedOut, "that username and password don't match")
	errWrongCode     = domain.Refuse(domain.SignedOut, "that code is wrong, or was already used")
	errStartAgain    = domain.Refuse(domain.SignedOut, "that took too long, or too many tries. Go back and sign in again")
)

func (s *Service) SignIn(ctx context.Context, username, password, userAgent string) (*SignInResult, error) {
	acc, err := s.account(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, errNotSetUp
	}
	if err != nil {
		return nil, err
	}
	if strings.ToLower(strings.TrimSpace(username)) != acc.Username || !auth.VerifyPassword(password, acc.PasswordHash) {
		return nil, errWrongPassword
	}
	res := &SignInResult{}
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		now, err := tx.GetAccount(ctx)
		if err != nil {
			return unauthorized(err)
		}
		if now.PasswordHash != acc.PasswordHash {
			return errWrongPassword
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
			return errStartAgain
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
	if over || errors.Is(err, errStartAgain) {
		delete(s.codeTries, key)
	} else {
		s.codeTries[key] = tries
	}
	if err != nil {
		return "", nil, err
	}
	if !verified && over {
		return "", nil, errStartAgain
	}
	if !verified {
		return "", nil, errWrongCode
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
		CanWrite: tok.Scope == domain.ScopeWrite,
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
