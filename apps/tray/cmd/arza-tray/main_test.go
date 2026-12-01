package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/hrayki/arza/apps/tray/internal/agent"
	"github.com/hrayki/arza/apps/tray/internal/config"
)

func TestLargeMessagesAndReplacement(t *testing.T) {
	home := t.TempDir()
	big := strings.Repeat("x", 3<<20)
	results := make(chan agent.Response, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer arz_dev_test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ws.SetReadLimit(16 << 20)
		ctx := r.Context()
		for _, req := range []agent.Request{
			{ID: "w", Method: "write_file", Params: map[string]any{"path": "~/big.txt", "content": big}},
			{ID: "r", Method: "read_file", Params: map[string]any{"path": "~/big.txt"}},
		} {
			if err := wsjson.Write(ctx, ws, req); err != nil {
				t.Errorf("send %s: %v", req.ID, err)
				return
			}
			var resp agent.Response
			if err := wsjson.Read(ctx, ws, &resp); err != nil {
				t.Errorf("read %s: %v", req.ID, err)
				return
			}
			results <- resp
		}
		_ = ws.Close(statusReplaced, "replaced by a newer connection")
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	connected, err := connectAndServe(ctx, config.WebsocketURL(srv.URL), "arz_dev_test", agent.New(home), log)
	var stopped *stopError
	if !connected || !errors.As(err, &stopped) {
		t.Fatalf("connectAndServe = %v, %v; want a stop after being replaced", connected, err)
	}

	w, r := <-results, <-results
	if w.Error != "" {
		t.Fatalf("write_file: %s", w.Error)
	}
	if r.Error != "" {
		t.Fatalf("read_file: %s", r.Error)
	}
	content, _ := r.Result.(map[string]any)["content"].(string)
	if !strings.HasPrefix(content, strings.Repeat("x", agent.ReadMax)) || !strings.Contains(content, "truncated") {
		t.Fatalf("read back %d bytes without the truncation marker", len(content))
	}

	_, err = connectAndServe(ctx, config.WebsocketURL(srv.URL), "arz_dev_wrong", agent.New(home), log)
	if !errors.As(err, &stopped) {
		t.Fatalf("a rejected token should stop the tray, got %v", err)
	}
}

func TestPairingIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza-tray", "config.json")
	if err := config.Save(path, config.Config{Server: "https://arza.example.com", Token: "arz_dev_x"}); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || c.Token != "arz_dev_x" {
		t.Fatalf("load = %+v, %v", c, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if st, err := os.Stat(p); err != nil || st.Mode().Perm() != want {
			t.Fatalf("%s mode = %v, want %v", p, st.Mode().Perm(), want)
		}
	}
}
