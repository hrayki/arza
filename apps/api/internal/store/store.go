package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
}

func New(mainDB, openDataDB *sql.DB) *Store {
	return &Store{db: mainDB, opendata: openDataDB}
}

func (s *Store) DB() *sql.DB       { return s.db }
func (s *Store) OpenData() *sql.DB { return s.opendata }
func (s *Store) Q() *Queries       { return &Queries{db: s.db, opendata: s.opendata} }

func (s *Store) InTx(ctx context.Context, fn func(q *Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	q := &Queries{db: tx, opendata: s.opendata}
	if err := fn(q); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type Queries struct {
	db       DBTX
	opendata *sql.DB
}

func (q *Queries) NextSeq(ctx context.Context) (int64, error) {
	if _, err := q.db.ExecContext(ctx, `UPDATE meta_seq SET val = val + 1 WHERE id = 1`); err != nil {
		return 0, err
	}
	var seq int64
	if err := q.db.QueryRowContext(ctx, `SELECT val FROM meta_seq WHERE id = 1`).Scan(&seq); err != nil {
		return 0, err
	}
	return seq, nil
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
