package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type Account struct {
	Username      string     `json:"username"`
	DisplayName   string     `json:"display_name"`
	PasswordHash  string     `json:"-"`
	TOTPSecret    string     `json:"-"`
	TOTPEnabledAt *time.Time `json:"totp_enabled_at,omitempty"`
	TOTPLastStep  int64      `json:"-"`
	RecoveryCodes []string   `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (q *Queries) GetAccount(ctx context.Context) (*Account, error) {
	var a Account
	var totpAt sql.NullString
	var recJSON, created, updated string
	err := q.db.QueryRowContext(ctx,
		`SELECT username, display_name, password_hash, totp_secret, totp_enabled_at, totp_last_step, recovery_codes_json, created_at, updated_at
		 FROM account WHERE id = 1`).
		Scan(&a.Username, &a.DisplayName, &a.PasswordHash, &a.TOTPSecret, &totpAt, &a.TOTPLastStep, &recJSON, &created, &updated)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.TOTPEnabledAt = parseOptTime(totpAt)
	_ = json.Unmarshal([]byte(recJSON), &a.RecoveryCodes)
	a.CreatedAt = parseTime(created)
	a.UpdatedAt = parseTime(updated)
	return &a, nil
}

func (q *Queries) HasAccount(ctx context.Context) (bool, error) {
	var n int
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account WHERE id = 1`).Scan(&n)
	return n > 0, err
}

func (q *Queries) CreateAccount(ctx context.Context, username, displayName, passwordHash string) error {
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO account (id, username, display_name, password_hash, created_at, updated_at) VALUES (1, ?, ?, ?, ?, ?)`,
		username, displayName, passwordHash, now, now)
	return err
}

func (q *Queries) UpdateAccountProfile(ctx context.Context, username, displayName string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE account SET username = ?, display_name = ?, updated_at = ? WHERE id = 1`,
		username, displayName, formatTime(time.Now()))
	return err
}

func (q *Queries) UpdateAccountPassword(ctx context.Context, passwordHash string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE account SET password_hash = ?, updated_at = ? WHERE id = 1`,
		passwordHash, formatTime(time.Now()))
	return err
}

func (q *Queries) SetAccountTOTP(ctx context.Context, secret string, enabledAt *time.Time, recovery []string) error {
	var at any
	if enabledAt != nil {
		at = formatTime(*enabledAt)
	}
	rec, _ := json.Marshal(recovery)
	_, err := q.db.ExecContext(ctx,
		`UPDATE account SET totp_secret = ?, totp_enabled_at = ?, totp_last_step = 0, recovery_codes_json = ?, updated_at = ? WHERE id = 1`,
		secret, at, string(rec), formatTime(time.Now()))
	return err
}

func (q *Queries) SetTOTPLastStep(ctx context.Context, step int64) error {
	_, err := q.db.ExecContext(ctx, `UPDATE account SET totp_last_step = ? WHERE id = 1`, step)
	return err
}

type AccountLink struct {
	ID        uuid.UUID
	Purpose   string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (q *Queries) CreateAccountLink(ctx context.Context, purpose string, tokenHash []byte, expiresAt time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO account_links (id, purpose, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		id.String(), purpose, tokenHash, formatTime(expiresAt), formatTime(time.Now()))
	return id, err
}

func (q *Queries) GetAccountLink(ctx context.Context, purpose string, tokenHash []byte) (*AccountLink, error) {
	var idStr, exp, created string
	var used sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, expires_at, used_at, created_at FROM account_links WHERE purpose = ? AND token_hash = ?`,
		purpose, tokenHash).Scan(&idStr, &exp, &used, &created)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	return &AccountLink{
		ID: id, Purpose: purpose, ExpiresAt: parseTime(exp),
		UsedAt: parseOptTime(used), CreatedAt: parseTime(created),
	}, nil
}

func (q *Queries) UseAccountLink(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE account_links SET used_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) DropUnusedLinks(ctx context.Context, purpose string) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM account_links WHERE purpose = ? AND used_at IS NULL`, purpose)
	return err
}

type Session struct {
	ID            uuid.UUID  `json:"id"`
	UserAgent     string     `json:"user_agent"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	LastSeenAt    time.Time  `json:"last_seen_at"`
	UnlockedUntil *time.Time `json:"unlocked_until,omitempty"`
}

func (q *Queries) CreateSession(ctx context.Context, tokenHash []byte, userAgent string, expiresAt time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO sessions (id, token_hash, user_agent, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id.String(), tokenHash, userAgent, now, formatTime(expiresAt), now)
	return id, err
}

func (q *Queries) GetSessionByHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	var idStr, ua, created, exp, seen string
	var unlocked sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, user_agent, created_at, expires_at, last_seen_at, unlocked_until
		 FROM sessions WHERE token_hash = ? AND revoked_at IS NULL`, tokenHash).
		Scan(&idStr, &ua, &created, &exp, &seen, &unlocked)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	s := &Session{
		ID: id, UserAgent: ua, CreatedAt: parseTime(created),
		ExpiresAt: parseTime(exp), LastSeenAt: parseTime(seen), UnlockedUntil: parseOptTime(unlocked),
	}
	if time.Now().After(s.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	return s, nil
}

func (q *Queries) TouchSession(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) UnlockSession(ctx context.Context, id uuid.UUID, until *time.Time) error {
	var v any
	if until != nil {
		v = formatTime(*until)
	}
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET unlocked_until = ? WHERE id = ?`, v, id.String())
	return err
}

func (q *Queries) RevokeSession(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) RevokeOtherSessions(ctx context.Context, keep uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id != ? AND revoked_at IS NULL`,
		formatTime(time.Now()), keep.String())
	return err
}

func (q *Queries) ListSessions(ctx context.Context) ([]Session, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, user_agent, created_at, expires_at, last_seen_at, unlocked_until
		 FROM sessions WHERE revoked_at IS NULL ORDER BY last_seen_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	now := time.Now()
	for rows.Next() {
		var idStr, ua, created, exp, seen string
		var unlocked sql.NullString
		if err := rows.Scan(&idStr, &ua, &created, &exp, &seen, &unlocked); err != nil {
			return nil, err
		}
		if now.After(parseTime(exp)) {
			continue
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, Session{
			ID: id, UserAgent: ua, CreatedAt: parseTime(created),
			ExpiresAt: parseTime(exp), LastSeenAt: parseTime(seen), UnlockedUntil: parseOptTime(unlocked),
		})
	}
	return out, rows.Err()
}

func (q *Queries) CreateLoginChallenge(ctx context.Context, tokenHash []byte, expiresAt time.Time) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO login_challenges (token_hash, expires_at) VALUES (?, ?)`,
		tokenHash, formatTime(expiresAt))
	return err
}

func (q *Queries) LoginChallengeValid(ctx context.Context, tokenHash []byte) (bool, error) {
	var exp string
	err := q.db.QueryRowContext(ctx, `SELECT expires_at FROM login_challenges WHERE token_hash = ?`, tokenHash).Scan(&exp)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !time.Now().Before(parseTime(exp)) {
		_ = q.DeleteLoginChallenge(ctx, tokenHash)
		return false, nil
	}
	return true, nil
}

func (q *Queries) DeleteLoginChallenge(ctx context.Context, tokenHash []byte) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ?`, tokenHash)
	return err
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

func (q *Queries) CreateAPIToken(ctx context.Context, name, scope string, tokenHash []byte, grantID *uuid.UUID, expiresAt *time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	var gid, exp any
	if grantID != nil {
		gid = grantID.String()
	}
	if expiresAt != nil {
		exp = formatTime(*expiresAt)
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, name, token_hash, scope, grant_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id.String(), name, tokenHash, scope, gid, formatTime(time.Now()), exp)
	return id, err
}

func (q *Queries) GetAPITokenByHash(ctx context.Context, tokenHash []byte) (*APIToken, error) {
	var idStr, name, scope, created string
	var gid, lastUsed, exp sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, name, scope, grant_id, created_at, last_used_at, expires_at
		 FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL`, tokenHash).
		Scan(&idStr, &name, &scope, &gid, &created, &lastUsed, &exp)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	t := &APIToken{
		ID: id, Name: name, Scope: scope,
		CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed), ExpiresAt: parseOptTime(exp),
	}
	if gid.Valid && gid.String != "" {
		g, _ := uuid.Parse(gid.String)
		t.GrantID = &g
	}
	if t.ExpiresAt != nil && time.Now().After(*t.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	return t, nil
}

func (q *Queries) TouchAPIToken(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, name, scope, grant_id, created_at, last_used_at, expires_at
		 FROM api_tokens WHERE revoked_at IS NULL AND grant_id IS NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		var idStr, name, scope, created string
		var gid, lastUsed, exp sql.NullString
		if err := rows.Scan(&idStr, &name, &scope, &gid, &created, &lastUsed, &exp); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, APIToken{
			ID: id, Name: name, Scope: scope,
			CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed), ExpiresAt: parseOptTime(exp),
		})
	}
	return out, rows.Err()
}

func (q *Queries) RevokeAPIToken(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
	CreatedAt    time.Time
}

func (q *Queries) InsertOAuthClient(ctx context.Context, c OAuthClient) error {
	b, _ := json.Marshal(c.RedirectURIs)
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO oauth_clients (id, name, redirect_uris_json, created_at) VALUES (?, ?, ?, ?)`,
		c.ID, c.Name, string(b), formatTime(time.Now()))
	return err
}

func (q *Queries) GetOAuthClient(ctx context.Context, id string) (*OAuthClient, error) {
	var name, uris, created string
	err := q.db.QueryRowContext(ctx,
		`SELECT name, redirect_uris_json, created_at FROM oauth_clients WHERE id = ?`, id).
		Scan(&name, &uris, &created)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var list []string
	_ = json.Unmarshal([]byte(uris), &list)
	return &OAuthClient{ID: id, Name: name, RedirectURIs: list, CreatedAt: parseTime(created)}, nil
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

func (q *Queries) CreateOAuthGrant(ctx context.Context, clientID, clientName, scope, redirectURI string, codeHash []byte, codeChallenge string, codeExpires time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO oauth_grants (id, client_id, client_name, scope, redirect_uri, code_hash, code_challenge, code_expires, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id.String(), clientID, clientName, scope, redirectURI, codeHash, codeChallenge, formatTime(codeExpires), formatTime(time.Now()))
	return id, err
}

func (q *Queries) GetOAuthGrantByCode(ctx context.Context, codeHash []byte) (*OAuthGrant, error) {
	var idStr, cid, cname, scope, ruri, chall, created string
	var cexp, lastUsed sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, client_id, client_name, scope, redirect_uri, code_challenge, code_expires, created_at, last_used_at
		 FROM oauth_grants WHERE code_hash = ? AND revoked_at IS NULL`, codeHash).
		Scan(&idStr, &cid, &cname, &scope, &ruri, &chall, &cexp, &created, &lastUsed)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	return &OAuthGrant{
		ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
		CodeChallenge: chall, CodeExpires: parseOptTime(cexp), CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
	}, nil
}

func (q *Queries) ConsumeOAuthCode(ctx context.Context, grantID uuid.UUID, refreshHash []byte) error {
	now := formatTime(time.Now())
	res, err := q.db.ExecContext(ctx,
		`UPDATE oauth_grants SET code_hash = NULL, code_expires = NULL, refresh_hash = ?, last_used_at = ?
		 WHERE id = ? AND code_hash IS NOT NULL AND revoked_at IS NULL`,
		refreshHash, now, grantID.String())
	return exactlyOne(res, err)
}

func (q *Queries) GetOAuthGrantByRefresh(ctx context.Context, refreshHash []byte) (*OAuthGrant, error) {
	var idStr, cid, cname, scope, ruri, created string
	var lastUsed sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, client_id, client_name, scope, redirect_uri, created_at, last_used_at
		 FROM oauth_grants WHERE refresh_hash = ? AND revoked_at IS NULL`, refreshHash).
		Scan(&idStr, &cid, &cname, &scope, &ruri, &created, &lastUsed)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	return &OAuthGrant{
		ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
		CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
	}, nil
}

func (q *Queries) RotateOAuthRefresh(ctx context.Context, grantID uuid.UUID, oldHash, refreshHash []byte) error {
	res, err := q.db.ExecContext(ctx,
		`UPDATE oauth_grants SET refresh_hash = ?, last_used_at = ? WHERE id = ? AND refresh_hash = ? AND revoked_at IS NULL`,
		refreshHash, formatTime(time.Now()), grantID.String(), oldHash)
	return exactlyOne(res, err)
}

func exactlyOne(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrUnauthorized
	}
	return nil
}

func (q *Queries) ListOAuthGrants(ctx context.Context) ([]OAuthGrant, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, client_id, client_name, scope, redirect_uri, created_at, last_used_at
		 FROM oauth_grants WHERE revoked_at IS NULL AND refresh_hash IS NOT NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OAuthGrant{}
	for rows.Next() {
		var idStr, cid, cname, scope, ruri, created string
		var lastUsed sql.NullString
		if err := rows.Scan(&idStr, &cid, &cname, &scope, &ruri, &created, &lastUsed); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, OAuthGrant{
			ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
			CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
		})
	}
	return out, rows.Err()
}

func (q *Queries) RevokeOAuthGrant(ctx context.Context, id uuid.UUID) error {
	now := formatTime(time.Now())
	if _, err := q.db.ExecContext(ctx, `UPDATE oauth_grants SET revoked_at = ? WHERE id = ?`, now, id.String()); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE grant_id = ?`, now, id.String())
	return err
}

type Device struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Platform  string     `json:"platform"`
	Version   string     `json:"version"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (q *Queries) UpsertDevice(ctx context.Context, name, platform, version string, tokenHash []byte) (uuid.UUID, error) {
	id := domain.NewID()
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO devices (id, name, platform, version, token_hash, last_seen, created_at) VALUES (?, ?, ?, ?, ?, '', ?)`,
		id.String(), name, platform, version, tokenHash, now)
	return id, err
}

func (q *Queries) GetDeviceByHash(ctx context.Context, tokenHash []byte) (*Device, error) {
	var idStr, name, platform, version, created string
	var lastSeen sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, name, platform, version, last_seen, created_at FROM devices WHERE token_hash = ? AND removed_at IS NULL`,
		tokenHash).Scan(&idStr, &name, &platform, &version, &lastSeen, &created)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	return &Device{
		ID: id, Name: name, Platform: platform, Version: version,
		LastSeen: parseOptTime(lastSeen), CreatedAt: parseTime(created),
	}, nil
}

func (q *Queries) TouchDevice(ctx context.Context, id uuid.UUID, platform, version string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE devices SET last_seen = ?,
		   platform = CASE WHEN ? != '' THEN ? ELSE platform END,
		   version = CASE WHEN ? != '' THEN ? ELSE version END
		 WHERE id = ?`,
		formatTime(time.Now()), platform, platform, version, version, id.String())
	return err
}

func (q *Queries) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, name, platform, version, last_seen, created_at FROM devices WHERE removed_at IS NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var idStr, name, platform, version, created string
		var lastSeen sql.NullString
		if err := rows.Scan(&idStr, &name, &platform, &version, &lastSeen, &created); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, Device{
			ID: id, Name: name, Platform: platform, Version: version,
			LastSeen: parseOptTime(lastSeen), CreatedAt: parseTime(created),
		})
	}
	return out, rows.Err()
}

func (q *Queries) RemoveDevice(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE devices SET removed_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) GetSettings(ctx context.Context) (map[string]any, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT key, value_json FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		var val any
		if json.Unmarshal([]byte(v), &val) == nil {
			out[k] = val
		}
	}
	return out, rows.Err()
}

func (q *Queries) SetSetting(ctx context.Context, key string, value any) error {
	if value == nil {
		_, err := q.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
		return err
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value_json, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		key, string(b), formatTime(time.Now()))
	return err
}

func (q *Queries) UpsertPushDevice(ctx context.Context, token string, sessionID uuid.UUID, name string) error {
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO push_devices (token, session_id, name, created_at, last_seen_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(token) DO UPDATE SET session_id = excluded.session_id, name = excluded.name, last_seen_at = excluded.last_seen_at`,
		token, sessionID.String(), name, now, now)
	return err
}

func (q *Queries) ListPushTokens(ctx context.Context) ([]string, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT d.token, s.expires_at FROM push_devices d JOIN sessions s ON s.id = d.session_id WHERE s.revoked_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []string
	for rows.Next() {
		var t, exp string
		if err := rows.Scan(&t, &exp); err != nil {
			return nil, err
		}
		if now.Before(parseTime(exp)) {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (q *Queries) DeleteSignedOutPushDevices(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM push_devices WHERE session_id IN (SELECT id FROM sessions WHERE revoked_at IS NOT NULL OR expires_at < ?)`,
		formatTime(time.Now().Add(-time.Minute)))
	return err
}

func (q *Queries) DeletePushDevice(ctx context.Context, token string) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM push_devices WHERE token = ?`, token)
	return err
}
