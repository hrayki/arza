package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

//go:embed opendata.sql
var opendataSQL string

const CurrentSchemaVersion = 1

func openSQLite(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("mkdir db dir: %w", err)
		}
	}
	dsn := "file:" + path + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	if path == ":memory:" {
		dsn = "file:arza_mem_" + url.QueryEscape(path) + "?mode=memory&cache=shared&_txlock=immediate&_pragma=foreign_keys(1)"
	}
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single connection prevents SQLITE_BUSY write contention across goroutines in pure-Go SQLite.
	d.SetMaxOpenConns(1)
	d.SetMaxIdleConns(1)
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func Open(path string) (*sql.DB, error) {
	d, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	if err := migrate(d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func OpenData(path string) (*sql.DB, error) {
	d, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	if _, err := d.Exec(opendataSQL); err != nil {
		d.Close()
		return nil, fmt.Errorf("init opendata schema: %w", err)
	}
	return d, nil
}

func migrate(d *sql.DB) error {
	var ver int
	if err := d.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}
	if ver == 0 {
		if _, err := d.Exec(schemaSQL); err != nil {
			return fmt.Errorf("apply initial schema: %w", err)
		}
		if _, err := d.Exec(fmt.Sprintf("PRAGMA user_version = %d", CurrentSchemaVersion)); err != nil {
			return fmt.Errorf("set user_version: %w", err)
		}
		return nil
	}
	if ver > CurrentSchemaVersion {
		return fmt.Errorf("database schema version %d is newer than supported version %d", ver, CurrentSchemaVersion)
	}
	return nil
}

func Snapshot(ctx context.Context, d *sql.DB, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(dstPath)
	escaped := strings.ReplaceAll(dstPath, "'", "''")
	if _, err := d.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	return nil
}

func CheckIntegrity(ctx context.Context, d *sql.DB) error {
	var res string
	if err := d.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", res)
	}
	return nil
}

func RestoreFile(srcPath, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dstPath + ".restore.tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	_ = os.Remove(dstPath + "-wal")
	_ = os.Remove(dstPath + "-shm")
	return os.Rename(tmp, dstPath)
}
