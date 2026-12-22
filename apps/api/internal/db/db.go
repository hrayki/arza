package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

func openSQLite(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("mkdir db dir: %w", err)
	}
	if err := private(path); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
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

func OpenReader(ctx context.Context, main *sql.DB) (*sql.DB, error) {
	var path string
	if err := main.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		return nil, err
	}
	d := sql.OpenDB(reader{main.Driver(), "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=query_only(1)"})
	d.SetMaxOpenConns(1)
	return d, nil
}

type reader struct {
	driver driver.Driver
	dsn    string
}

func (r reader) Connect(context.Context) (driver.Conn, error) { return r.driver.Open(r.dsn) }
func (r reader) Driver() driver.Driver                        { return r.driver }

func private(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(f.Chmod(0o600), f.Close())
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

var ErrNewer = errors.New("this database was written by a newer version of Arza")

func OpenAsIs(path string) (*sql.DB, error) {
	d, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	ver, err := schemaVersion(d)
	if err == nil && ver != CurrentSchemaVersion {
		err = errors.New("the arza that is running is another version than this one. Restart it first")
	}
	if err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

func schemaVersion(d *sql.DB) (ver int, err error) {
	if err := d.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return 0, fmt.Errorf("read user_version: %w", err)
	}
	return ver, nil
}

func migrate(d *sql.DB) error {
	ver, err := schemaVersion(d)
	if err != nil {
		return err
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
		return fmt.Errorf("%w (its schema is version %d, and this Arza knows up to %d). Run that version or a newer one, or restore an older snapshot", ErrNewer, ver, CurrentSchemaVersion)
	}
	if ver < oldestSchemaVersion {
		return fmt.Errorf("this database is from before Arza 0.5.0 (its schema is version %d). Start Arza 0.5.0 on it once, then this version", ver)
	}
	if ver == CurrentSchemaVersion {
		return nil
	}
	if err := upgrade(d, ver); err != nil {
		return fmt.Errorf("upgrade from schema version %d: %w", ver, err)
	}
	return nil
}

func upgrade(d *sql.DB, from int) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	for version := from + 1; version <= CurrentSchemaVersion && err == nil; version++ {
		if migration, ok := migrations[version]; ok {
			err = migration(tx)
		}
	}
	if err == nil {
		_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", CurrentSchemaVersion))
	}
	if err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

func Snapshot(ctx context.Context, d *sql.DB, dstPath string) error {
	partial := dstPath + ".partial"
	if err := vacuumInto(ctx, d, partial); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	return os.Rename(partial, dstPath)
}

func vacuumInto(ctx context.Context, d *sql.DB, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0o600); err != nil {
		return err
	}
	if _, err := d.ExecContext(ctx, "VACUUM INTO '"+strings.ReplaceAll(path, "'", "''")+"'"); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	return f.Sync()
}

func FoldWAL(ctx context.Context, path string) error {
	d, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer d.Close()
	var busy, frames, folded int
	if err := d.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &folded); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("something else is using this database")
	}
	return nil
}

func CheckIntegrity(ctx context.Context, path string) error {
	d, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer d.Close()
	var bytes int64
	if err := d.QueryRowContext(ctx, "SELECT page_count * page_size FROM pragma_page_count, pragma_page_size").Scan(&bytes); err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() != bytes || bytes == 0 {
		return fmt.Errorf("it is cut short: %d of %d bytes", st.Size(), bytes)
	}
	var res string
	if err := d.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", res)
	}
	return nil
}
