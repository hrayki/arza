package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	_ "time/tzdata"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

var errUsage = errors.New("usage")

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	if command == "serve" {
		return serve()
	}
	ctx := context.Background()
	var err error
	switch command {
	case "invite":
		err = invite(ctx)
	case "reset-password":
		err = resetPassword(ctx)
	case "token":
		err = createToken(ctx, args)
	case "snapshot":
		err = snapshot(ctx, args)
	case "restore":
		err = restore(ctx, args)
	case "status":
		err = status(ctx)
	case "openapi":
		err = openAPI()
	case "version":
		fmt.Println(httpapi.Version)
	default:
		err = fmt.Errorf("%w: arza [serve|invite|reset-password|token|snapshot|restore|status|openapi|version]", errUsage)
	}
	switch {
	case errors.Is(err, errUsage):
		fmt.Fprintln(os.Stderr, err)
		return 2
	case err != nil:
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func loadConfig() (config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return cfg, err
	}
	cfg.Version = httpapi.Version
	var handler slog.Handler = slog.NewJSONHandler(os.Stderr, nil)
	if cfg.LogFormat == "text" {
		handler = slog.NewTextHandler(os.Stderr, nil)
	}
	slog.SetDefault(slog.New(handler))
	return cfg, nil
}

func open(cfg config.Config, mgr *storage.Manager, path string) (*service.Service, func() error, error) {
	d, err := db.Open(path)
	if err != nil {
		return nil, nil, err
	}
	svc, closeDB := with(cfg, mgr, d)
	return svc, closeDB, nil
}

func with(cfg config.Config, mgr *storage.Manager, d *sql.DB) (*service.Service, func() error) {
	return service.New(cfg, store.New(d), mgr, live.NewHub(), slog.Default()), d.Close
}

func linkBase(cfg config.Config) string {
	if cfg.PublicURL != "" {
		return cfg.PublicURL
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return "http://" + cfg.Addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func openAPI() (err error) {
	dir, err := os.MkdirTemp("", "arza-openapi-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		return err
	}
	svc, closeDB, err := open(config.Config{DataDir: dir}, mgr, filepath.Join(dir, "arza.db"))
	if err != nil {
		return err
	}
	b, err := httpapi.New(svc).API().OpenAPI().MarshalJSON()
	if err == nil {
		_, err = os.Stdout.Write(b)
	}
	return errors.Join(err, closeDB())
}
