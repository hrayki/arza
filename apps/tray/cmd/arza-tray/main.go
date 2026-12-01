package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/hrayki/arza/apps/tray/internal/agent"
	"github.com/hrayki/arza/apps/tray/internal/autostart"
	"github.com/hrayki/arza/apps/tray/internal/config"
)

var version = "dev"

const (
	readLimit      = 64 << 20
	dialTimeout    = 30 * time.Second
	pingInterval   = 30 * time.Second
	pingTimeout    = 20 * time.Second
	writeTimeout   = 30 * time.Second
	maxBackoff     = 30 * time.Second
	logFileMax     = 1 << 20
	statusReplaced = websocket.StatusCode(4001)
	statusRemoved  = websocket.StatusCode(4002)
)

type stopError struct{ msg string }

func (e *stopError) Error() string { return e.msg }

func main() {
	os.Exit(run(os.Args[1:]))
}

func usage(defaultConfig string) {
	fmt.Fprintf(os.Stderr, `arza-tray lets the AI clients connected to your Arza server use this computer,
while "Can use my computers" is on in Arza's Settings.

Usage:
  arza-tray pair SERVER   Pair this computer: asks for the token Arza showed when you paired it
  arza-tray install       Run arza-tray now and every time you log in
  arza-tray uninstall     Stop it and stop starting it at login
  arza-tray               Run in this terminal
  arza-tray version       Print the version

Flags:
  --config PATH   Where the pairing is kept (default %s)
`, defaultConfig)
}

func run(args []string) int {
	cmd := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	defaultConfig, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "arza-tray:", err)
		return 1
	}
	for _, a := range args {
		if a == "-token" || a == "--token" || strings.HasPrefix(a, "-token=") || strings.HasPrefix(a, "--token=") {
			fmt.Fprintln(os.Stderr, "arza-tray: the token no longer goes on the command line, where other programs and your shell history can see it. Run: arza-tray pair SERVER")
			return 2
		}
	}
	configPath := defaultConfig
	if env := os.Getenv("ARZA_TRAY_CONFIG"); env != "" {
		configPath = env
	}
	flags := flag.NewFlagSet("arza-tray", flag.ContinueOnError)
	flags.Usage = func() { usage(defaultConfig) }
	flags.StringVar(&configPath, "config", configPath, "where the pairing is kept")
	background := flags.Bool("background", false, "detach from the console and log to a file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	configPath, _ = filepath.Abs(configPath)

	switch cmd {
	case "run":
		return runTray(configPath, *background)
	case "pair":
		return pair(configPath, flags.Arg(0))
	case "install":
		return install(configPath, configPath != defaultConfig)
	case "uninstall":
		msg, err := autostart.Uninstall()
		if err != nil {
			fmt.Fprintln(os.Stderr, "arza-tray:", err)
			return 1
		}
		fmt.Println(msg)
		return 0
	case "version":
		fmt.Println(version)
		return 0
	case "help":
		usage(defaultConfig)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "arza-tray: unknown command %q\n\n", cmd)
		usage(defaultConfig)
		return 2
	}
}

func settings(configPath string) (config.Config, error) {
	token := strings.TrimSpace(os.Getenv("ARZA_TRAY_TOKEN"))
	_ = os.Unsetenv("ARZA_TRAY_TOKEN")
	server := os.Getenv("ARZA_SERVER")
	if token != "" && server != "" {
		s, err := config.NormalizeServer(server)
		return config.Config{Server: s, Token: token}, err
	}
	c, err := config.Load(configPath)
	if err != nil {
		return c, err
	}
	if token != "" {
		c.Token = token
	}
	if server != "" {
		if c.Server, err = config.NormalizeServer(server); err != nil {
			return c, err
		}
	}
	return c, nil
}

func openLog(configPath string, background bool) *slog.Logger {
	var w io.Writer = os.Stderr
	if background {
		detachConsole()
		path := filepath.Join(filepath.Dir(configPath), "arza-tray.log")
		flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
		if st, err := os.Stat(path); err == nil && st.Size() > logFileMax {
			flags |= os.O_TRUNC
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
			if f, err := os.OpenFile(path, flags, 0o600); err == nil {
				w = f
			}
		}
	}
	return slog.New(slog.NewTextHandler(w, nil))
}

func runTray(configPath string, background bool) int {
	log := openLog(configPath, background)
	cfg, err := settings(configPath)
	if errors.Is(err, config.ErrNotPaired) {
		log.Error("this computer isn't paired yet: pair it in Arza's Settings → Computers, then run: arza-tray pair SERVER", "config", configPath)
		return 2
	}
	if err != nil {
		log.Error("can't read the pairing", "err", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info("arza-tray starting", "version", version, "server", cfg.Server)
	ag := agent.New("", filepath.Dir(configPath))
	wsURL := config.WebsocketURL(cfg.Server)
	backoff := time.Second
	for {
		connected, err := connectAndServe(ctx, wsURL, cfg.Token, ag, log)
		if ctx.Err() != nil {
			return 0
		}
		var stopped *stopError
		if errors.As(err, &stopped) {
			log.Error(stopped.msg)
			return 0
		}
		if connected {
			backoff = time.Second
		}
		log.Warn("disconnected from Arza, reconnecting", "err", err, "wait", backoff)
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func dial(ctx context.Context, wsURL, token string) (*websocket.Conn, error) {
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+token)
	hdr.Set("X-Arza-Tray-Version", version)
	hdr.Set("X-Arza-Tray-Platform", runtime.GOOS)
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, wsURL, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, &stopError{"Arza doesn't accept this computer's token: it was removed in Settings or never paired. Pair it again, then run: arza-tray pair SERVER"}
		}
		return nil, err
	}
	conn.SetReadLimit(readLimit)
	return conn, nil
}

func connectAndServe(ctx context.Context, wsURL, token string, ag *agent.Agent, log *slog.Logger) (bool, error) {
	conn, err := dial(ctx, wsURL, token)
	if err != nil {
		return false, err
	}
	defer conn.CloseNow()
	log.Info("connected to Arza")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pctx, pcancel := context.WithTimeout(ctx, pingTimeout)
				err := conn.Ping(pctx)
				pcancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	for {
		var req agent.Request
		if err := wsjson.Read(ctx, conn, &req); err != nil {
			switch websocket.CloseStatus(err) {
			case statusReplaced:
				return true, &stopError{"another arza-tray connected with this computer's token, so this one stops"}
			case statusRemoved:
				return true, &stopError{"this computer was removed in Arza, so arza-tray stops; pair it again to reconnect"}
			}
			return true, err
		}
		go func(r agent.Request) {
			resp := ag.Handle(ctx, r)
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			defer wcancel()
			if err := wsjson.Write(wctx, conn, resp); err != nil {
				log.Warn("couldn't send a result to Arza", "method", r.Method, "err", err)
			}
		}(req)
	}
}

func pair(configPath, rawServer string) int {
	if rawServer == "" {
		fmt.Fprintln(os.Stderr, "Usage: arza-tray pair SERVER   (the address you open Arza at, like https://arza.example.com)")
		return 2
	}
	server, err := config.NormalizeServer(rawServer)
	if err != nil {
		fmt.Fprintln(os.Stderr, "arza-tray:", err)
		return 2
	}
	token := strings.TrimSpace(os.Getenv("ARZA_TRAY_TOKEN"))
	_ = os.Unsetenv("ARZA_TRAY_TOKEN")
	if token == "" {
		if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprint(os.Stderr, "Paste the token Arza showed when you paired this computer: ")
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			fmt.Fprintln(os.Stderr, "arza-tray: no token given")
			return 2
		}
		token = strings.TrimSpace(line)
	}
	if !strings.HasPrefix(token, "arz_dev_") {
		fmt.Fprintln(os.Stderr, "arza-tray: that isn't a computer token (those start with arz_dev_). Pair the computer in Arza's Settings → Computers to get one.")
		return 2
	}
	conn, err := dial(context.Background(), config.WebsocketURL(server), token)
	if err != nil {
		var stopped *stopError
		if errors.As(err, &stopped) {
			fmt.Fprintln(os.Stderr, "arza-tray: Arza didn't accept that token. Pair the computer again in Settings and use the new token.")
			return 1
		}
		fmt.Fprintf(os.Stderr, "arza-tray: couldn't reach Arza at %s: %v\n", server, err)
		return 1
	}
	_ = conn.Close(websocket.StatusNormalClosure, "paired")
	if err := config.Save(configPath, config.Config{Server: server, Token: token}); err != nil {
		fmt.Fprintln(os.Stderr, "arza-tray: couldn't save the pairing:", err)
		return 1
	}
	fmt.Printf("Paired with %s (saved in %s).\n", server, configPath)
	fmt.Println("Next: run `arza-tray install` to keep it running and start it at every login, or `arza-tray` to run it in this terminal.")
	return 0
}

func install(configPath string, custom bool) int {
	if _, err := config.Load(configPath); err != nil {
		if errors.Is(err, config.ErrNotPaired) {
			fmt.Fprintln(os.Stderr, "arza-tray: pair this computer first: arza-tray pair SERVER")
			return 2
		}
		fmt.Fprintln(os.Stderr, "arza-tray:", err)
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "arza-tray:", err)
		return 1
	}
	exe, _ = filepath.Abs(exe)
	args := []string{"run"}
	if runtime.GOOS == "windows" {
		args = append(args, "--background")
	}
	if custom {
		args = append(args, "--config", configPath)
	}
	msg, err := autostart.Install(autostart.Spec{Exe: exe, Args: args, Path: os.Getenv("PATH")})
	if err != nil {
		fmt.Fprintln(os.Stderr, "arza-tray:", err)
		return 1
	}
	fmt.Println(msg)
	return 0
}
