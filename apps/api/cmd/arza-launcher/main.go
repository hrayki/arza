package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

var imageBinary = "/usr/local/bin/arza"

type launcher struct {
	cfg    config.Config
	keys   *ReleaseKeys
	bucket *storage.Manager
	said   string
}

func say(format string, args ...any) { fmt.Fprintf(os.Stderr, "launcher: "+format+"\n", args...) }

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	var err error
	switch args[0] {
	case "sign":
		err = runSign(args[1:])
	case "verify":
		err = runVerify(args[1:])
	case "keygen":
		err = runKeygen(args[1:], os.Stdout)
	default:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		l, err := newLauncher()
		if err != nil {
			say("%v", err)
			return 1
		}
		switch args[0] {
		case "serve":
			return l.serve(ctx, args)
		case "update":
			return l.updateNow(ctx)
		}
		return l.pass(ctx, args)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s failed: %v\n", args[0], err)
		return 1
	}
	return 0
}

func newLauncher() (*launcher, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	l := &launcher{cfg: cfg}
	if l.keys, err = ParseReleaseKeys(ReleasePublicKeyBase64, ReleaseMLDSAPublicKeyBase64); err != nil {
		l.keys = nil
		say("%v, so it runs only its own binary", err)
	}
	if cfg.S3.Enabled() {
		if l.bucket, err = storage.New(cfg.DataDir, cfg.S3); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *launcher) serve(ctx context.Context, args []string) int {
	if err := l.settle(ctx, previousEnd); err != nil {
		say("%v", err)
		return 1
	}
	var server *process
	for {
		if server == nil {
			var err error
			if server, err = start(ctx, l.active(ctx), args, l.env(), nil); err != nil {
				say("%v", err)
				return 1
			}
		}
		code := server.wait()
		server = nil
		if code == 0 || ctx.Err() != nil {
			return code
		}
		if code != updater.ExitCode {
			if !l.updatedElsewhere(ctx) {
				return code
			}
			continue
		}
		say("update requested")
		var err error
		if server, err = l.update(ctx); err != nil {
			say("the update failed: %v", err)
			if errors.Is(err, errNotUndone) {
				return 1
			}
			if ctx.Err() != nil {
				return 0
			}
		}
	}
}

func (l *launcher) updatedElsewhere(ctx context.Context) bool {
	before := l.active(ctx)
	if err := l.settle(ctx, previousEnd); err != nil {
		say("%v", err)
		return false
	}
	return l.active(ctx) != before
}

func (l *launcher) updateNow(ctx context.Context) int {
	err := l.settle(ctx, 0)
	if errors.Is(err, datadir.ErrInUse) {
		say("Arza is running with %s. Update it in Settings → Updates, or stop it first", l.cfg.DataDir)
		return 1
	}
	if err != nil {
		say("%v", err)
		return 1
	}
	server, err := l.update(ctx)
	if err != nil {
		say("the update failed: %v", err)
		return 1
	}
	if code := server.stop(); code != 0 {
		say("the new version is installed, but it ended with code %d when it was stopped", code)
		return 1
	}
	return 0
}

func (l *launcher) pass(ctx context.Context, args []string) int {
	if !slices.Contains([]string{"version", "openapi"}, args[0]) {
		if err := l.settle(ctx, 0); err != nil && !errors.Is(err, datadir.ErrInUse) {
			say("%v", err)
			return 1
		}
	}
	command, err := start(ctx, l.active(ctx), args, l.env(), nil)
	if err != nil {
		say("%v", err)
		return 1
	}
	return command.wait()
}

func (l *launcher) env() []string {
	key := ""
	if l.keys != nil {
		key = ReleasePublicKeyBase64
	}
	return append(os.Environ(), "ARZA_MANAGED=1", "ARZA_LAUNCHER_PUBKEY="+key)
}
