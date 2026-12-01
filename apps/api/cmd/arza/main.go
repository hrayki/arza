package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		runServe()
		return
	}
	switch os.Args[1] {
	case "serve":
		runServe()
	case "invite":
		runInvite()
	case "reset-password":
		runResetPassword()
	case "token":
		runToken(os.Args[2:])
	case "snapshot":
		runSnapshot(os.Args[2:])
	case "restore":
		runRestore(os.Args[2:])
	case "status":
		runStatus()
	case "openapi":
		runOpenAPI()
	case "version":
		fmt.Println(httpapi.Version)
	default:
		fmt.Fprintf(os.Stderr, "usage: arza [serve|invite|reset-password|token|snapshot|restore|status|openapi|version]\n")
		os.Exit(2)
	}
}

const leaseWait = 3 * time.Minute

var errDataDirInUse = errors.New("data directory in use")

func boot(cfg config.Config) (*service.Service, func(), error) {
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return nil, nil, err
	}
	return bootWith(cfg, mgr)
}

func bootWith(cfg config.Config, mgr *storage.Manager) (*service.Service, func(), error) {
	cfg.Version = httpapi.Version
	dbPath := filepath.Join(cfg.DataDir, "arza.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) && mgr.Remote() {
		if _, err := mgr.RestoreLatestRemote(context.Background(), dbPath); err != nil {
			return nil, nil, fmt.Errorf("restore latest snapshot from bucket: %w", err)
		}
	}
	mainDB, err := db.Open(dbPath)
	if err != nil {
		return nil, nil, err
	}
	openDB, err := db.OpenData(filepath.Join(cfg.DataDir, "opendata.db"))
	if err != nil {
		mainDB.Close()
		return nil, nil, err
	}
	svc := service.New(cfg, store.New(mainDB, openDB), mgr, live.NewHub(), newLogger(cfg))
	cleanup := func() {
		openDB.Close()
		mainDB.Close()
	}
	return svc, cleanup, nil
}

func newLogger(cfg config.Config) *slog.Logger {
	if cfg.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}

type switchHandler struct{ h atomic.Pointer[http.Handler] }

func (s *switchHandler) set(h http.Handler) { s.h.Store(&h) }

func (s *switchHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h := s.h.Load(); h != nil {
		(*h).ServeHTTP(w, r)
		return
	}
	w.Header().Set("Retry-After", "5")
	if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ok":false,"starting":true,"version":"` + httpapi.Version + `"}`))
		return
	}
	http.Error(w, "Arza is starting, try again in a few seconds.", http.StatusServiceUnavailable)
}

func runServe() {
	cfg := config.Load()
	log := newLogger(cfg)

	unlock, err := lockDataDir(cfg.DataDir)
	if errors.Is(err, errDataDirInUse) {
		fmt.Fprintf(os.Stderr, "boot: another arza server is already running with the data directory %s\n", cfg.DataDir)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "boot: lock the data directory: %v\n", err)
		os.Exit(1)
	}
	defer unlock()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		fmt.Fprintf(os.Stderr, "boot: %v\n", err)
		os.Exit(1)
	}

	handler := &switchHandler{}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()

	if err := mgr.AcquireLease(ctx, leaseWait, func(l storage.Lease) {
		log.Info("waiting for the previous server to hand over the storage bucket", "holder", l.InstanceID, "last_seen", l.UpdatedAt)
	}); err != nil {
		if ctx.Err() != nil {
			return
		}
		fmt.Fprintf(os.Stderr, "boot: %v\n", err)
		os.Exit(1)
	}

	svc, cleanup, err := bootWith(cfg, mgr)
	if err != nil {
		_ = mgr.ReleaseLease(context.Background())
		fmt.Fprintf(os.Stderr, "boot: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()

	updateRequested := false
	updateCtx, cancelUpdate := context.WithCancel(ctx)
	defer cancelUpdate()
	svc.SetUpdateTrigger(func() {
		updateRequested = true
		cancelUpdate()
	})
	leaseLost := false
	svc.OnLeaseLost(func() {
		leaseLost = true
		cancelUpdate()
	})

	if os.Getenv("ARZA_DEV_AUTO_ACCOUNT") == "1" {
		_ = svc.EnsureDevAccount(updateCtx, "dev", "arza-dev-password")
	} else if has, err := svc.HasAccount(updateCtx); err == nil && !has {
		if tok, err := svc.CreateSetupInvite(updateCtx); err == nil {
			base := linkBase(cfg)
			fmt.Fprintf(os.Stderr, "\nFirst-time setup link: %s/join/%s\n\n", base, tok)
		}
	}

	svc.StartBackground(updateCtx)
	handler.set(httpapi.New(svc))
	fmt.Fprintf(os.Stderr, "arza %s listening on %s (data: %s)\n", httpapi.Version, cfg.Addr, cfg.DataDir)

	select {
	case err := <-serveErr:
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		os.Exit(1)
	case <-updateCtx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	_ = srv.Shutdown(shutCtx)
	cancel()

	finalCtx, cancelFinal := context.WithTimeout(context.Background(), 30*time.Second)
	if err := svc.Shutdown(finalCtx); err != nil {
		log.Error("shutdown", "err", err)
	}
	cancelFinal()

	switch {
	case updateRequested:
		cleanup()
		os.Exit(42)
	case leaseLost:
		cleanup()
		os.Exit(1)
	}
}

func runInvite() {
	cfg := config.Load()
	svc, cleanup, err := boot(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()
	tok, err := svc.CreateSetupInvite(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	base := linkBase(cfg)
	fmt.Printf("%s/join/%s\n", base, tok)
}

func runResetPassword() {
	cfg := config.Load()
	svc, cleanup, err := boot(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()
	tok, err := svc.CreatePasswordResetLink(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	base := linkBase(cfg)
	fmt.Printf("%s/reset/%s\n", base, tok)
}

func runToken(args []string) {
	if len(args) < 2 || args[0] != "create" {
		fmt.Fprintf(os.Stderr, "usage: arza token create <name> [read|write]\n")
		os.Exit(2)
	}
	scope := "write"
	if len(args) >= 3 {
		scope = args[2]
	}
	cfg := config.Load()
	svc, cleanup, err := boot(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()
	tok, err := svc.CreateAPITokenCLI(context.Background(), args[1], scope)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(tok)
}

func runSnapshot(args []string) {
	cfg := config.Load()
	svc, cleanup, err := boot(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()
	if len(args) > 0 {
		if err := db.Snapshot(context.Background(), svc.Store().DB(), args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(args[0])
		return
	}
	out, err := svc.Storage().WriteSnapshot(context.Background(), svc.Store().DB(), "manual")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(out)
}

func runRestore(args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	bucket := fs.Bool("bucket", false, "restore latest snapshot from configured S3 bucket")
	_ = fs.Parse(args)
	cfg := config.Load()
	unlock, err := lockDataDir(cfg.DataDir)
	if errors.Is(err, errDataDirInUse) {
		fmt.Fprintf(os.Stderr, "error: an arza server is running with the data directory %s. Stop it, then restore; restoring under a running server loses data.\n", cfg.DataDir)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: lock the data directory: %v\n", err)
		os.Exit(1)
	}
	defer unlock()
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	dst := filepath.Join(cfg.DataDir, "arza.db")
	if *bucket {
		ok, err := mgr.RestoreLatestRemote(context.Background(), dst)
		if err != nil || !ok {
			fmt.Fprintf(os.Stderr, "error restoring from bucket: %v (found=%v)\n", err, ok)
			os.Exit(1)
		}
		fmt.Println("restored latest snapshot from bucket")
		return
	}
	if fs.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "usage: arza restore [-bucket | FILE]\n")
		os.Exit(2)
	}
	if err := mgr.RestoreFromKey(context.Background(), fs.Arg(0), dst); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("restored", fs.Arg(0))
}

func runStatus() {
	cfg := config.Load()
	svc, cleanup, err := boot(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()
	ctx := context.Background()
	has, _ := svc.HasAccount(ctx)
	counts, _ := svc.Store().Q().EntityCounts(ctx)
	snaps, _ := svc.Storage().ListSnapshots(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"version":     httpapi.Version,
		"data_dir":    cfg.DataDir,
		"remote_s3":   svc.Storage().Remote(),
		"has_account": has,
		"counts":      counts,
		"snapshots":   len(snaps),
	})
}

func runOpenAPI() {
	dir, _ := os.MkdirTemp("", "arza-openapi-")
	defer os.RemoveAll(dir)
	mainDB, _ := db.Open(filepath.Join(dir, "arza.db"))
	defer mainDB.Close()
	openDB, _ := db.OpenData(filepath.Join(dir, "opendata.db"))
	defer openDB.Close()
	mgr, _ := storage.New(dir, storage.S3Config{})
	svc := service.New(config.Config{DataDir: dir}, store.New(mainDB, openDB), mgr, live.NewHub(), nil)
	srv := httpapi.New(svc)
	b, err := srv.API().OpenAPI().MarshalJSON()
	if err != nil {
		fmt.Fprintf(os.Stderr, "openapi: %v\n", err)
		os.Exit(1)
	}
	_, _ = os.Stdout.Write(b)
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
