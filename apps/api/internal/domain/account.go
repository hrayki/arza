package domain

import (
	"time"

	"github.com/google/uuid"
)

type Account struct {
	Username      string     `json:"username"`
	PasswordHash  string     `json:"-"`
	TOTPSecret    string     `json:"-"`
	TOTPEnabledAt *time.Time `json:"totp_enabled_at,omitempty"`
	TOTPLastStep  int64      `json:"-"`
	RecoveryCodes []string   `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type APIToken struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Scope      string     `json:"scope"`
	GrantID    *uuid.UUID `json:"grant_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
	CreatedAt    time.Time
}

type OAuthGrant struct {
	ID            uuid.UUID  `json:"id"`
	ClientID      string     `json:"client_id"`
	ClientName    string     `json:"client_name"`
	Scope         string     `json:"scope"`
	RedirectURI   string     `json:"redirect_uri"`
	CodeChallenge string     `json:"-"`
	CodeExpires   *time.Time `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
}
