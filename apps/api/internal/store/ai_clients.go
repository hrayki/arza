package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Admin) CreateAPIToken(ctx context.Context, name string, scope domain.Scope, tokenHash []byte, grantID *uuid.UUID, expiresAt *time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	var gid, exp any
	if grantID != nil {
		gid = grantID.String()
	}
	if expiresAt != nil {
		exp = domain.Timestamp(*expiresAt)
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, name, token_hash, scope, grant_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id.String(), name, tokenHash, scope, gid, domain.Timestamp(time.Now()), exp)
	return id, err
}

func (q *Admin) GetAPITokenByHash(ctx context.Context, tokenHash []byte) (*domain.APIToken, error) {
	return q.apiToken(ctx, `token_hash = ?`, tokenHash)
}

func (q *Admin) GetAPIToken(ctx context.Context, id string) (*domain.APIToken, error) {
	return q.apiToken(ctx, `id = ?`, id)
}

func (q *Admin) apiToken(ctx context.Context, where string, arg any) (*domain.APIToken, error) {
	var t domain.APIToken
	var created string
	var grant, lastUsed, expires sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, name, scope, grant_id, created_at, last_used_at, expires_at
		 FROM api_tokens WHERE `+where+` AND revoked_at IS NULL`, arg).
		Scan(&t.ID, &t.Name, &t.Scope, &grant, &created, &lastUsed, &expires)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.GrantID, t.CreatedAt, t.LastUsedAt, t.ExpiresAt = parseOptID(grant), parseTime(created), parseOptTime(lastUsed), parseOptTime(expires)
	if t.ExpiresAt != nil && !time.Now().Before(*t.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	return &t, nil
}

func (q *Admin) TouchAPIToken(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	return q.touch(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`,
		domain.Timestamp(now), id.String(), domain.Timestamp(now.Add(-touchEvery)))
}

func (q *Admin) ListAPITokens(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, name, scope, grant_id, created_at, last_used_at, expires_at
		 FROM api_tokens WHERE revoked_at IS NULL AND grant_id IS NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.APIToken{}
	for rows.Next() {
		var idStr, name, created string
		var scope domain.Scope
		var gid, lastUsed, exp sql.NullString
		if err := rows.Scan(&idStr, &name, &scope, &gid, &created, &lastUsed, &exp); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, domain.APIToken{
			ID: id, Name: name, Scope: scope,
			CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed), ExpiresAt: parseOptTime(exp),
		})
	}
	return out, rows.Err()
}

func (q *Admin) RevokeAPIToken(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Admin) InsertOAuthClient(ctx context.Context, c domain.OAuthClient) error {
	b, _ := json.Marshal(c.RedirectURIs)
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO oauth_clients (id, name, redirect_uris_json, created_at) VALUES (?, ?, ?, ?)`,
		c.ID, c.Name, string(b), domain.Timestamp(time.Now()))
	return err
}

func (q *Admin) GetOAuthClient(ctx context.Context, id string) (*domain.OAuthClient, error) {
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
	return &domain.OAuthClient{ID: id, Name: name, RedirectURIs: list, CreatedAt: parseTime(created)}, nil
}

func (q *Admin) CreateOAuthGrant(ctx context.Context, clientID, clientName string, scope domain.Scope, redirectURI string, codeHash []byte, codeChallenge string, codeExpires time.Time) (uuid.UUID, error) {
	id := domain.NewID()
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO oauth_grants (id, client_id, client_name, scope, redirect_uri, code_hash, code_challenge, code_expires, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id.String(), clientID, clientName, scope, redirectURI, codeHash, codeChallenge, domain.Timestamp(codeExpires), domain.Timestamp(time.Now()))
	return id, err
}

func (q *Admin) GetOAuthGrantByCode(ctx context.Context, codeHash []byte) (*domain.OAuthGrant, error) {
	var idStr, cid, cname, ruri, chall, created string
	var scope domain.Scope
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
	return &domain.OAuthGrant{
		ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
		CodeChallenge: chall, CodeExpires: parseOptTime(cexp), CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
	}, nil
}

func (q *Admin) ConsumeOAuthCode(ctx context.Context, grantID uuid.UUID, refreshHash []byte) error {
	now := domain.Timestamp(time.Now())
	res, err := q.db.ExecContext(ctx,
		`UPDATE oauth_grants SET code_hash = NULL, code_expires = NULL, refresh_hash = ?, last_used_at = ?
		 WHERE id = ? AND code_hash IS NOT NULL AND revoked_at IS NULL`,
		refreshHash, now, grantID.String())
	return exactlyOne(res, err)
}

func (q *Admin) GetOAuthGrantByRefresh(ctx context.Context, refreshHash []byte) (*domain.OAuthGrant, error) {
	var idStr, cid, cname, ruri, created string
	var scope domain.Scope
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
	return &domain.OAuthGrant{
		ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
		CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
	}, nil
}

func (q *Admin) RotateOAuthRefresh(ctx context.Context, grantID uuid.UUID, oldHash, refreshHash []byte) error {
	res, err := q.db.ExecContext(ctx,
		`UPDATE oauth_grants SET refresh_hash = ?, last_used_at = ? WHERE id = ? AND refresh_hash = ? AND revoked_at IS NULL`,
		refreshHash, domain.Timestamp(time.Now()), grantID.String(), oldHash)
	return exactlyOne(res, err)
}

func (q *Admin) ListOAuthGrants(ctx context.Context) ([]domain.OAuthGrant, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, client_id, client_name, scope, redirect_uri, created_at, last_used_at
		 FROM oauth_grants WHERE revoked_at IS NULL AND refresh_hash IS NOT NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.OAuthGrant{}
	for rows.Next() {
		var idStr, cid, cname, ruri, created string
		var scope domain.Scope
		var lastUsed sql.NullString
		if err := rows.Scan(&idStr, &cid, &cname, &scope, &ruri, &created, &lastUsed); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out = append(out, domain.OAuthGrant{
			ID: id, ClientID: cid, ClientName: cname, Scope: scope, RedirectURI: ruri,
			CreatedAt: parseTime(created), LastUsedAt: parseOptTime(lastUsed),
		})
	}
	return out, rows.Err()
}

func (q *Admin) RevokeOAuthGrant(ctx context.Context, id uuid.UUID) error {
	now := domain.Timestamp(time.Now())
	if _, err := q.db.ExecContext(ctx, `UPDATE oauth_grants SET revoked_at = ? WHERE id = ?`, now, id.String()); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE grant_id = ?`, now, id.String())
	return err
}
