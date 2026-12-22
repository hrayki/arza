package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Admin) GetAccount(ctx context.Context) (*domain.Account, error) {
	var a domain.Account
	var totpAt sql.NullString
	var recJSON, created, updated string
	err := q.db.QueryRowContext(ctx,
		`SELECT username, password_hash, totp_secret, totp_enabled_at, totp_last_step, recovery_codes_json, created_at, updated_at
		 FROM account WHERE id = 1`).
		Scan(&a.Username, &a.PasswordHash, &a.TOTPSecret, &totpAt, &a.TOTPLastStep, &recJSON, &created, &updated)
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

func (q *Admin) HasAccount(ctx context.Context) (bool, error) {
	var n int
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account WHERE id = 1`).Scan(&n)
	return n > 0, err
}

func (q *Admin) CreateAccount(ctx context.Context, username, passwordHash string) error {
	now := domain.Timestamp(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO account (id, username, password_hash, created_at, updated_at) VALUES (1, ?, ?, ?, ?)`,
		username, passwordHash, now, now)
	return err
}

func (q *Admin) UpdateAccountPassword(ctx context.Context, passwordHash string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE account SET password_hash = ?, updated_at = ? WHERE id = 1`,
		passwordHash, domain.Timestamp(time.Now()))
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, `DELETE FROM login_challenges`)
	return err
}

func (q *Admin) SetAccountTOTP(ctx context.Context, secret string, enabledAt *time.Time, recovery []string) error {
	var at any
	if enabledAt != nil {
		at = domain.Timestamp(*enabledAt)
	}
	rec, _ := json.Marshal(recovery)
	_, err := q.db.ExecContext(ctx,
		`UPDATE account SET totp_secret = ?, totp_enabled_at = ?, totp_last_step = 0, recovery_codes_json = ?, updated_at = ? WHERE id = 1`,
		secret, at, string(rec), domain.Timestamp(time.Now()))
	return err
}

func (q *Admin) SetRecoveryCodes(ctx context.Context, hashes []string) error {
	rec, err := json.Marshal(hashes)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, `UPDATE account SET recovery_codes_json = ?, updated_at = ? WHERE id = 1`, string(rec), domain.Timestamp(time.Now()))
	return err
}

func (q *Admin) SetTOTPLastStep(ctx context.Context, step int64) error {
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

func (q *Admin) CreateAccountLink(ctx context.Context, purpose string, tokenHash []byte, expiresAt time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO account_links (id, purpose, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		id.String(), purpose, tokenHash, domain.Timestamp(expiresAt), domain.Timestamp(time.Now()))
	return id, err
}

func (q *Admin) GetAccountLink(ctx context.Context, purpose string, tokenHash []byte) (*AccountLink, error) {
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

func (q *Admin) UseAccountLink(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE account_links SET used_at = ? WHERE id = ?`, domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Admin) DropUnusedLinks(ctx context.Context, purpose string) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM account_links WHERE purpose = ? AND used_at IS NULL`, purpose)
	return err
}

type Session struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

func (q *Admin) CreateSession(ctx context.Context, tokenHash []byte, userAgent string, expiresAt time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	now := domain.Timestamp(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO sessions (id, token_hash, user_agent, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id.String(), tokenHash, userAgent, now, domain.Timestamp(expiresAt), now)
	return id, err
}

func (q *Admin) GetSessionByHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	return q.session(ctx, "token_hash", tokenHash)
}

func (q *Admin) GetSession(ctx context.Context, id uuid.UUID) (*Session, error) {
	return q.session(ctx, "id", id.String())
}

func (q *Admin) session(ctx context.Context, by string, value any) (*Session, error) {
	var idStr, ua, created, exp, seen string
	err := q.db.QueryRowContext(ctx,
		`SELECT id, user_agent, created_at, expires_at, last_seen_at
		 FROM sessions WHERE `+by+` = ? AND revoked_at IS NULL`, value).
		Scan(&idStr, &ua, &created, &exp, &seen)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	s := &Session{
		ID: id, UserAgent: ua, CreatedAt: parseTime(created),
		ExpiresAt: parseTime(exp), LastSeenAt: parseTime(seen),
	}
	if time.Now().After(s.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	return s, nil
}

func (q *Admin) TouchSession(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	return q.touch(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ? AND last_seen_at < ?`,
		domain.Timestamp(now), id.String(), domain.Timestamp(now.Add(-touchEvery)))
}

func (q *Admin) RevokeSession(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id = ?`, domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Admin) RevokeOtherSessions(ctx context.Context, keep uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id != ? AND revoked_at IS NULL`,
		domain.Timestamp(time.Now()), keep.String())
	return err
}

func (q *Admin) ListSessions(ctx context.Context) ([]Session, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, user_agent, created_at, expires_at, last_seen_at
		 FROM sessions WHERE revoked_at IS NULL ORDER BY last_seen_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	now := time.Now()
	for rows.Next() {
		var idStr, ua, created, exp, seen string
		if err := rows.Scan(&idStr, &ua, &created, &exp, &seen); err != nil {
			return nil, err
		}
		if now.After(parseTime(exp)) {
			continue
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, Session{
			ID: id, UserAgent: ua, CreatedAt: parseTime(created),
			ExpiresAt: parseTime(exp), LastSeenAt: parseTime(seen),
		})
	}
	return out, rows.Err()
}

func (q *Admin) CreateLoginChallenge(ctx context.Context, tokenHash []byte, expiresAt time.Time) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO login_challenges (token_hash, expires_at) VALUES (?, ?)`,
		tokenHash, domain.Timestamp(expiresAt))
	return err
}

func (q *Admin) LoginChallengeValid(ctx context.Context, tokenHash []byte) (bool, error) {
	var exp string
	err := q.db.QueryRowContext(ctx, `SELECT expires_at FROM login_challenges WHERE token_hash = ?`, tokenHash).Scan(&exp)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Now().Before(parseTime(exp)), nil
}

func (q *Admin) DeleteLoginChallenge(ctx context.Context, tokenHash []byte) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ?`, tokenHash)
	return err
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
