package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"
)

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	db       *sql.DB
	opendata *sql.DB
	quiet    *atomic.Int64
}

func New(mainDB, openDataDB *sql.DB) *Store {
	return &Store{db: mainDB, opendata: openDataDB, quiet: &atomic.Int64{}}
}

func (s *Store) QuietChanges() int64 { return s.quiet.Load() }

func (s *Store) DB() *sql.DB       { return s.db }
func (s *Store) OpenData() *sql.DB { return s.opendata }
func (s *Store) Q() *Queries       { return &Queries{db: s.db, opendata: s.opendata, quiet: s.quiet} }

func (s *Store) InTx(ctx context.Context, fn func(q *Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	q := &Queries{db: tx, opendata: s.opendata, quiet: s.quiet}
	if err := fn(q); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type Queries struct {
	db       DBTX
	opendata *sql.DB
	quiet    *atomic.Int64
}

const touchEvery = time.Minute

func (q *Queries) touch(ctx context.Context, query string, args ...any) error {
	res, err := q.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && q.quiet != nil {
		q.quiet.Add(n)
	}
	return nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t, _ = time.Parse(time.RFC3339, s)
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

func mustJSON(v any) string {
	if v == nil {
		return "{}"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func parseJSONMap(s string) map[string]any {
	out := map[string]any{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &out)
	}
	return out
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
