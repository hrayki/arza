package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

var (
	version string
	fault   string
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if err := serve(); err != nil {
		fmt.Fprintf(os.Stderr, "arza: %v\n", err)
		os.Exit(1)
	}
}

func serve() error {
	if fault == "always" {
		return errors.New("the new schema can't be applied")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(filepath.Join(cfg.DataDir, "bin"))
	real := statErr == nil
	if !real && mgr.Remote() {
		return errors.New("the test run was given the real bucket")
	}
	ctx := context.Background()
	if err := mgr.Acquire(ctx, 0, nil); err != nil {
		return err
	}
	if _, err := mgr.UseNewest(ctx); err != nil {
		return err
	}
	d, err := db.Open(filepath.Join(cfg.DataDir, "arza.db"))
	if err != nil {
		return err
	}
	if err := upgrade(d); err != nil {
		return err
	}
	stop, done := signal.NotifyContext(ctx, syscall.SIGTERM)
	defer done()
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		health := updater.Health{OK: !cfg.FirstStart, Ready: cfg.FirstStart, Version: version}
		if real && fault != "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			health.OK, health.Ready = false, false
		}
		if err := json.NewEncoder(w).Encode(health); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	go func() { fmt.Fprintln(os.Stderr, http.ListenAndServe(cfg.Addr, nil)) }()
	if real && fault == "real start" {
		time.Sleep(time.Second)
		return errors.Join(mgr.Release(ctx), d.Close(), errors.New("the real folder is too strange"))
	}
	<-stop.Done()
	return errors.Join(mgr.Release(ctx), d.Close())
}

func upgrade(d *sql.DB) error {
	_, err := d.Exec(`PRAGMA user_version = 9000; DELETE FROM entities; CREATE TABLE only_in_the_next_version (x)`)
	return err
}
