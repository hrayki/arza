package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

const saveCommandFor = 5 * time.Minute

func changing(ctx context.Context, change func(config.Config, *service.Service) error) (err error) {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return err
	}
	lock, err := datadir.Take(cfg.DataDir, datadir.Command)
	if errors.Is(err, datadir.ErrInUse) {
		return changeBesideServer(cfg, mgr, change)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	if err := takeBucket(ctx, mgr, 0); err != nil {
		return err
	}
	svc, closeDB, err := openForServer(ctx, cfg, mgr)
	if err != nil {
		return errors.Join(err, mgr.Release(ctx))
	}
	defer func() { err = errors.Join(err, closeDB()) }()
	err = change(cfg, svc)
	save, cancel := context.WithTimeout(ctx, saveCommandFor)
	defer cancel()
	return errors.Join(err, svc.Shutdown(save))
}

func changeBesideServer(cfg config.Config, mgr *storage.Manager, change func(config.Config, *service.Service) error) error {
	stillServing := func() error {
		if state, err := datadir.StateOf(cfg.DataDir); err != nil || state != datadir.Serving {
			return errors.Join(fmt.Errorf("the arza using %s is starting or stopping. Try again in a moment", cfg.DataDir), err)
		}
		return nil
	}
	if err := stillServing(); err != nil {
		return err
	}
	svc, closeDB, err := openBesideServer(cfg, mgr)
	if err != nil {
		return err
	}
	if err := errors.Join(change(cfg, svc), closeDB()); err != nil {
		return err
	}
	return stillServing()
}

func openBesideServer(cfg config.Config, mgr *storage.Manager) (*service.Service, func() error, error) {
	d, err := db.OpenAsIs(datadir.DB(cfg.DataDir))
	if err != nil {
		return nil, nil, err
	}
	svc, closeDB := with(cfg, mgr, d)
	return svc, closeDB, nil
}

func takeBucket(ctx context.Context, mgr *storage.Manager, wait time.Duration) error {
	err := mgr.Acquire(ctx, wait, func(why error) { fmt.Fprintf(os.Stderr, "waiting: %v\n", why) })
	if errors.Is(err, storage.ErrLeaseHeld) {
		return fmt.Errorf("%w. Run this command where that server runs, or stop that server and try again", err)
	}
	return err
}

func printing(ctx context.Context, make func(config.Config, *service.Service) (string, error)) error {
	var out string
	err := changing(ctx, func(cfg config.Config, svc *service.Service) (err error) {
		out, err = make(cfg, svc)
		return err
	})
	if err == nil {
		fmt.Println(out)
	}
	return err
}

func invite(ctx context.Context) error {
	return printing(ctx, func(cfg config.Config, svc *service.Service) (string, error) {
		token, err := svc.CreateSetupInvite(ctx)
		return linkBase(cfg) + "/join/" + token, err
	})
}

func resetPassword(ctx context.Context) error {
	return printing(ctx, func(cfg config.Config, svc *service.Service) (string, error) {
		token, err := svc.CreatePasswordResetLink(ctx)
		return linkBase(cfg) + "/reset/" + token, err
	})
}

func createToken(ctx context.Context, args []string) error {
	if len(args) < 2 || args[0] != "create" {
		return fmt.Errorf("%w: arza token create <name> [read|write]", errUsage)
	}
	scope := domain.ScopeWrite
	if len(args) >= 3 {
		scope = domain.Scope(args[2])
	}
	return printing(ctx, func(_ config.Config, svc *service.Service) (string, error) {
		return svc.CreateAPITokenCLI(ctx, args[1], scope)
	})
}

func restore(ctx context.Context, args []string) (err error) {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	newest := fs.Bool("bucket", false, "restore the newest snapshot in the bucket")
	wait := fs.Bool("wait", false, "wait up to 3 minutes while another server uses the bucket")
	if err := fs.Parse(args); err != nil || *newest == (fs.NArg() == 1) || fs.NArg() > 1 {
		return fmt.Errorf("%w: arza restore [-wait] [-bucket | FILE]", errUsage)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	lock, err := datadir.Take(cfg.DataDir, datadir.Command)
	if errors.Is(err, datadir.ErrInUse) {
		return fmt.Errorf("an arza server is running with the data directory %s. Stop it, then restore; restoring under a running server loses data", cfg.DataDir)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return err
	}
	if *newest && !mgr.Remote() {
		return errors.New("no storage bucket is set up")
	}
	var patience time.Duration
	if *wait {
		patience = leaseWait
	}
	if err := takeBucket(ctx, mgr, patience); err != nil {
		return err
	}
	from := fs.Arg(0)
	if *newest {
		from, err = mgr.Newest(ctx)
	}
	var replaced string
	if err == nil {
		replaced, err = mgr.Restore(ctx, from)
	}
	if err != nil {
		return errors.Join(err, mgr.Release(ctx))
	}
	svc, closeDB, err := open(cfg, mgr, datadir.DB(cfg.DataDir))
	if err != nil {
		return errors.Join(err, mgr.Release(ctx))
	}
	save, cancel := context.WithTimeout(ctx, saveCommandFor)
	defer cancel()
	if err := errors.Join(svc.Shutdown(save), closeDB()); err != nil {
		return err
	}
	fmt.Println("restored", from)
	if replaced != "" {
		fmt.Println("the database it replaced is kept as", replaced)
	}
	return nil
}

func reading(ctx context.Context, read func(config.Config, *service.Service) error) (err error) {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	mgr, err := storage.New(cfg.DataDir, cfg.S3)
	if err != nil {
		return err
	}
	if served, err := servedHere(cfg.DataDir); err != nil {
		return err
	} else if served {
		svc, closeDB, err := openBesideServer(cfg, mgr)
		if err != nil {
			return err
		}
		return errors.Join(read(cfg, svc), closeDB())
	}
	path := datadir.DB(cfg.DataDir)
	if mgr.Remote() {
		dir, err := os.MkdirTemp("", "arza-read-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		copied, err := mgr.CopyOfNewest(ctx, filepath.Join(dir, "arza.db"))
		if err != nil {
			return err
		}
		if copied {
			path = filepath.Join(dir, "arza.db")
		}
	}
	svc, closeDB, err := open(cfg, mgr, path)
	if err != nil {
		return err
	}
	return errors.Join(read(cfg, svc), closeDB())
}

func servedHere(dir string) (bool, error) {
	lock, err := datadir.Take(dir, datadir.Command)
	if err == nil {
		return false, lock.Release()
	}
	if !errors.Is(err, datadir.ErrInUse) {
		return false, err
	}
	state, err := datadir.StateOf(dir)
	return state == datadir.Serving, err
}

func snapshot(ctx context.Context, args []string) error {
	path := ""
	if len(args) > 0 {
		path = args[0]
	}
	return reading(ctx, func(_ config.Config, svc *service.Service) error {
		out, err := svc.Snapshot(ctx, path)
		if err == nil {
			fmt.Println(out)
		}
		return err
	})
}

func status(ctx context.Context) error {
	return reading(ctx, func(cfg config.Config, svc *service.Service) error {
		has, err := svc.HasAccount(ctx)
		if err != nil {
			return err
		}
		counts, err := svc.CountItems(ctx)
		if err != nil {
			return err
		}
		snapshots, err := svc.Storage().ListSnapshots(ctx)
		if err != nil {
			return err
		}
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		return out.Encode(map[string]any{
			"version":     httpapi.Version,
			"data_dir":    cfg.DataDir,
			"remote_s3":   svc.Storage().Remote(),
			"has_account": has,
			"counts":      counts,
			"snapshots":   len(snapshots),
		})
	})
}
