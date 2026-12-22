package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

const (
	leaseWait   = 3 * time.Minute
	finishFor   = 8 * time.Second
	lastSaveFor = 30 * time.Second
	previousEnd = 2 * time.Second
)

type switchHandler struct {
	h     atomic.Pointer[http.Handler]
	ready atomic.Bool
}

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
		if err := json.NewEncoder(w).Encode(updater.Health{Starting: true, Ready: s.ready.Load(), Version: httpapi.Version}); err != nil {
			slog.Debug("answer a health check", "err", err)
		}
		return
	}
	http.Error(w, "Arza is starting, try again in a few seconds.", http.StatusServiceUnavailable)
}

func serve() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := serveUntil(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "arza: %v\n", err)
		return 1
	}
	return code
}

func serveUntil(ctx context.Context) (code int, err error) {
	cfg, err := loadConfig()
	if err != nil {
		return 1, err
	}
	for _, u := range cfg.Unused {
		slog.Warn("a setting isn't used: " + u)
	}
	lock, err := lockForServer(ctx, cfg)
	if err != nil {
		return 1, err
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	if os.Getenv("TMPDIR") == "" {
		scratch, err := datadir.Scratch(cfg.DataDir)
		if err == nil {
			err = os.Setenv("TMPDIR", scratch)
		}
		if err != nil {
			return 1, fmt.Errorf("make a folder for temporary files: %w", err)
		}
	}

	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return 1, err
	}
	handler := &switchHandler{}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	defer srv.Close()

	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return 1, err
	}
	err = mgr.Acquire(ctx, leaseWait, func(why error) { slog.Info("waiting for the storage bucket", "why", why.Error()) })
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil
		}
		return 1, err
	}
	svc, closeDB, err := openForServer(ctx, cfg, mgr)
	if err == nil && cfg.FirstStart {
		handler.ready.Store(true)
		if err = updater.WaitForGoAhead(ctx, os.Stdin); err != nil {
			err = errors.Join(err, closeDB())
		}
	}
	if err != nil {
		release, cancel := context.WithTimeout(context.Background(), lastSaveFor)
		defer cancel()
		if err = errors.Join(err, mgr.Release(release)); ctx.Err() != nil {
			return 0, nil
		}
		return 1, err
	}
	defer func() { err = errors.Join(err, closeDB()) }()

	running, end := context.WithCancel(ctx)
	defer end()
	var updating atomic.Bool
	svc.SetUpdateTrigger(func() {
		updating.Store(true)
		end()
	})
	if err := printSetupLink(running, cfg, svc); err != nil {
		slog.Error("prepare the first account", "err", err)
	}
	srv.RegisterOnShutdown(svc.EndStreams)
	svc.StartBackground(running)
	handler.set(httpapi.New(svc))
	if err := lock.Say(datadir.Serving); err != nil {
		slog.Error("say that this data folder is in use", "err", err)
	}
	fmt.Fprintf(os.Stderr, "arza %s listening on %s (data: %s)\n", httpapi.Version, cfg.Addr, cfg.DataDir)

	select {
	case <-running.Done():
	case <-mgr.Lost():
		slog.Error("another server took over the storage bucket, so this one stops")
		code = 1
	case err := <-stopped:
		slog.Error("the server stopped listening", "err", err)
		code = 1
	}
	end()
	if updating.Load() {
		code = updater.ExitCode
	}
	if err := finish(srv, svc, lock); err != nil {
		slog.Error("some changes are only in this data folder", "folder", cfg.DataDir, "err", err)
		if code == 0 {
			code = 1
		}
	}
	return code, nil
}

func lockForServer(ctx context.Context, cfg config.Config) (*datadir.Lock, error) {
	dir := cfg.DataDir
	if cfg.FirstStart {
		return datadir.Handed(dir)
	}
	giveUp := time.Now().Add(previousEnd)
	for {
		lock, err := datadir.Take(dir, datadir.Starting)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, datadir.ErrInUse) {
			return nil, fmt.Errorf("lock the data directory: %w", err)
		}
		if time.Now().After(giveUp) || ctx.Err() != nil {
			return nil, fmt.Errorf("another arza is already running with the data directory %s", dir)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func openForServer(ctx context.Context, cfg config.Config, mgr *storage.Manager) (*service.Service, func() error, error) {
	saved, err := mgr.UseNewest(ctx)
	if err != nil {
		return nil, nil, err
	}
	svc, closeDB, err := open(cfg, mgr, datadir.DB(cfg.DataDir))
	if err != nil {
		return nil, nil, err
	}
	if saved {
		if err := svc.MatchesBucket(ctx); err != nil {
			return nil, nil, errors.Join(err, closeDB())
		}
	}
	return svc, closeDB, nil
}

func printSetupLink(ctx context.Context, cfg config.Config, svc *service.Service) error {
	if cfg.DevAccount {
		return svc.EnsureDevAccount(ctx, "dev", "arza-dev-password")
	}
	if has, err := svc.HasAccount(ctx); has || err != nil {
		return err
	}
	token, err := svc.CreateSetupInvite(ctx)
	if err == nil {
		fmt.Fprintf(os.Stderr, "\nFirst-time setup link: %s/join/%s\n\n", linkBase(cfg), token)
	}
	return err
}

func finish(srv *http.Server, svc *service.Service, lock *datadir.Lock) error {
	requests, cancel := context.WithTimeout(context.Background(), finishFor)
	defer cancel()
	if err := srv.Shutdown(requests); err != nil {
		slog.Warn("some requests were still running, so they were cut off", "err", errors.Join(err, srv.Close()))
	}
	if err := lock.Say(datadir.Stopping); err != nil {
		slog.Error("say that this data folder is closing", "err", err)
	}
	save, cancelSave := context.WithTimeout(context.Background(), lastSaveFor)
	defer cancelSave()
	return svc.Shutdown(save)
}
