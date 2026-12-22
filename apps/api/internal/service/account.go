package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	setupLinkTTL = 7 * 24 * time.Hour
	resetLinkTTL = time.Hour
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

func (s *Service) account(ctx context.Context) (acc *domain.Account, err error) {
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		acc, err = tx.GetAccount(ctx)
		return err
	})
	return acc, err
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
