package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/hrayki/arza/apps/tray/internal/agent"
)

var version = "dev"

func main() {
	serverURL := flag.String("server", os.Getenv("ARZA_SERVER"), "Arza server URL (e.g. https://arza.example.com)")
	token := flag.String("token", os.Getenv("ARZA_TRAY_TOKEN"), "Paired computer token from Arza Settings")
	flag.Parse()

	if *serverURL == "" || *token == "" {
		fmt.Fprintf(os.Stderr, "usage: arza-tray --server URL --token TOKEN\n")
		os.Exit(2)
	}

	wsURL := strings.TrimRight(*serverURL, "/") + "/api/v1/tray/ws"
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	log.Info("arza-tray starting", "version", version, "server", *serverURL)

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := connectAndServe(ctx, wsURL, *token, log)
		if ctx.Err() != nil {
			return
		}
		log.Warn("disconnected from server, reconnecting", "err", err, "wait", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func connectAndServe(ctx context.Context, wsURL, token string, log *slog.Logger) error {
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+token)
	hdr.Set("X-Arza-Tray-Version", version)

	ag := agent.New("")
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	log.Info("connected to Arza server")

	for {
		var req agent.Request
		if err := wsjson.Read(ctx, conn, &req); err != nil {
			return err
		}
		go func(r agent.Request) {
			resp := ag.Handle(ctx, r)
			_ = wsjson.Write(ctx, conn, resp)
		}(req)
	}
}
