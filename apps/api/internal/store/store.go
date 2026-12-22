package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	db    *sql.DB
	quiet *atomic.Int64
}

func New(db *sql.DB) *Store {
	return &Store{db: db, quiet: &atomic.Int64{}}
}

type Mark struct {
	connection      any
	here, elsewhere int64
}

func (s *Store) Mark(ctx context.Context) (m Mark, err error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return m, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := conn.Raw(func(driver any) error { m.connection = driver; return nil }); err != nil {
		return m, err
	}
	err = conn.QueryRowContext(ctx, `SELECT total_changes(), data_version FROM pragma_data_version`).Scan(&m.here, &m.elsewhere)
	m.here -= s.quiet.Load()
	return m, err
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) For(who domain.Principal) *Queries {
	return &Queries{db: s.db, who: who}
}

func (s *Store) Change(ctx context.Context, who domain.Principal, fn func(*Tx) error) error {
	return s.Admin(ctx, who, func(a *Admin) error { return fn(&a.Tx) })
}

func (s *Store) Admin(ctx context.Context, who domain.Principal, fn func(*Admin) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&Admin{Tx{Queries{db: tx, who: who}}, s.quiet}); err != nil {
		if undo := tx.Rollback(); undo != nil && !errors.Is(undo, sql.ErrTxDone) {
			return errors.Join(err, undo)
		}
		return err
	}
	return tx.Commit()
}

type Queries struct {
	db  DBTX
	who domain.Principal
}

func (q *Queries) Who() domain.Principal { return q.who }

type Tx struct {
	Queries
}

type Admin struct {
	Tx
	quiet *atomic.Int64
}

func (a *Admin) As(who domain.Principal) *Tx {
	return &Tx{Queries{db: a.db, who: who}}
}

const touchEvery = time.Minute

func (q *Admin) touch(ctx context.Context, query string, args ...any) error {
	res, err := q.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil {
		q.quiet.Add(n)
	}
	return nil
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func parseOptTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t := parseTime(ns.String)
	return &t
}

func optTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return domain.Timestamp(*t)
}

func optID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func objectJSON(v map[string]any) (string, error) {
	if v == nil {
		return "{}", nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}

func parseJSONMap(s string) map[string]any {
	out := map[string]any{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &out)
	}
	maps.DeleteFunc(out, func(_ string, value any) bool { return value == nil })
	return out
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
