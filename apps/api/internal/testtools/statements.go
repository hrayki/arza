package testtools

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sync"
	"testing"
)

type Statement struct {
	SQL string
	Err error
}

type Statements struct {
	mu   sync.Mutex
	list []Statement
}

func (s *Statements) heard(query string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, Statement{query, err})
}

func (s *Statements) Take() []Statement {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.list
	s.list = nil
	return list
}

func Listen(t *testing.T, path string) (*sql.DB, *Statements) {
	t.Helper()
	plain, err := sql.Open("sqlite", "")
	if err != nil {
		t.Fatal(err)
	}
	heard := &Statements{}
	d := sql.OpenDB(connector{heardDriver{plain.Driver(), heard}, "file:" + path + "?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=synchronous(OFF)"})
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close(); plain.Close() })
	return d, heard
}

type connector struct {
	driver heardDriver
	dsn    string
}

func (c connector) Connect(context.Context) (driver.Conn, error) { return c.driver.Open(c.dsn) }
func (c connector) Driver() driver.Driver                        { return c.driver }

type heardDriver struct {
	driver.Driver
	statements *Statements
}

func (d heardDriver) Open(dsn string) (driver.Conn, error) {
	opened, err := d.Driver.Open(dsn)
	if err != nil {
		return nil, err
	}
	full, ok := opened.(connection)
	if !ok {
		return nil, fmt.Errorf("the SQLite driver's %T can't be listened to", opened)
	}
	return heardConn{full, d.statements}, nil
}

type connection interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
}

type heardConn struct {
	connection
	statements *Statements
}

func (c heardConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.connection.QueryContext(ctx, query, args)
	c.statements.heard(query, err)
	return rows, err
}

func (c heardConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	res, err := c.connection.ExecContext(ctx, query, args)
	c.statements.heard(query, err)
	return res, err
}
