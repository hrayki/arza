package e2e

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func dialTray(t *testing.T, ctx context.Context, url, token string) *websocket.Conn {
	t.Helper()
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+token)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"/api/v1/tray/ws", &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		t.Fatalf("dial tray: %v", err)
	}
	conn.SetReadLimit(64 << 20)
	return conn
}

func serveFakeTray(ctx context.Context, conn *websocket.Conn, name string, big string) error {
	for {
		var req service.TrayRequest
		if err := wsjson.Read(ctx, conn, &req); err != nil {
			return err
		}
		resp := service.TrayResponse{ID: req.ID}
		switch req.Method {
		case "read_file":
			resp.Result = map[string]any{"path": req.Params["path"], "content": big, "from": name}
		case "write_file":
			content, _ := req.Params["content"].(string)
			resp.Result = map[string]any{"path": req.Params["path"], "bytes": len(content), "from": name}
		default:
			resp.Error = "unknown method"
		}
		if err := wsjson.Write(ctx, conn, resp); err != nil {
			return err
		}
	}
}

func waitOnline(t *testing.T, svc *service.Service, want bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		devs, _ := svc.ListDevices(userCtx("owner"))
		if len(devs) == 1 && devs[0].Online == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("device online never became %v", want)
}

func TestTrayLargeMessagesAndReconnect(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	uctx := userCtx("owner")
	actx := aiCtx("Claude")
	if err := svc.UpdateSetting(uctx, "allow_computers", true); err != nil {
		t.Fatalf("allow computers: %v", err)
	}
	token, dev, err := svc.RegisterDevice(uctx, "laptop", "", "")
	if err != nil {
		t.Fatalf("register device: %v", err)
	}
	if dev.LastSeen != nil {
		t.Fatalf("a computer that never connected has last_seen %v", dev.LastSeen)
	}
	devs, _ := svc.ListDevices(uctx)
	if len(devs) != 1 || devs[0].LastSeen != nil {
		t.Fatalf("listed device should not be seen yet: %+v", devs)
	}

	ts := httptest.NewServer(httpapi.New(svc))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	big := strings.Repeat("0123456789abcdef", 200<<10/16)

	first := dialTray(t, ctx, ts.URL, token)
	defer first.CloseNow()
	firstDone := make(chan error, 1)
	go func() { firstDone <- serveFakeTray(ctx, first, "first", big) }()
	waitOnline(t, svc, true)

	res, err := svc.CallComputer(actx, "", "read_file", map[string]any{"path": "/tmp/big"})
	if err != nil {
		t.Fatalf("read big file: %v", err)
	}
	if got, _ := res["content"].(string); len(got) != len(big) {
		t.Fatalf("read_file content length = %d, want %d", len(got), len(big))
	}
	if res["computer"] != "laptop" {
		t.Fatalf("result does not say which computer answered: %v", res["computer"])
	}

	res, err = svc.CallComputer(actx, "laptop", "write_file", map[string]any{"path": "/tmp/out", "content": big})
	if err != nil {
		t.Fatalf("write big file: %v", err)
	}
	if n, _ := res["bytes"].(float64); int(n) != len(big) {
		t.Fatalf("write_file bytes = %v, want %d", res["bytes"], len(big))
	}

	second := dialTray(t, ctx, ts.URL, token)
	defer second.CloseNow()
	secondDone := make(chan error, 1)
	go func() { secondDone <- serveFakeTray(ctx, second, "second", "small") }()

	select {
	case err := <-firstDone:
		if websocket.CloseStatus(err) != 4001 {
			t.Fatalf("replaced connection closed with %v, want status 4001", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("replaced connection was not closed")
	}

	for range 3 {
		res, err = svc.CallComputer(actx, "", "read_file", map[string]any{"path": "/tmp/x"})
		if err != nil {
			t.Fatalf("call after reconnect: %v", err)
		}
		if res["from"] != "second" {
			t.Fatalf("call after reconnect went to %v", res["from"])
		}
	}
	waitOnline(t, svc, true)

	devs, _ = svc.ListDevices(uctx)
	if devs[0].LastSeen == nil {
		t.Fatal("connected device has no last_seen")
	}

	acts, err := svc.ListActivity(uctx, nil, "", 50, 0)
	if err != nil {
		t.Fatalf("list activity: %v", err)
	}
	var reads, writes int
	for _, a := range acts {
		if a.Changes["type"] != "computer" {
			continue
		}
		if a.ActorLabel != "Claude" || a.Changes["computer"] != "laptop" {
			t.Fatalf("computer activity misattributed: %+v", a)
		}
		switch a.Action {
		case "read":
			reads++
		case "wrote":
			writes++
			if a.Changes["title"] != "/tmp/out" {
				t.Fatalf("write activity title = %v", a.Changes["title"])
			}
		}
		if err := svc.UndoActivity(uctx, a.ID); err == nil {
			t.Fatal("a computer action should not be undoable")
		}
	}
	if reads != 4 || writes != 1 {
		t.Fatalf("activity has %d reads and %d writes, want 4 and 1", reads, writes)
	}

	if err := svc.RemoveDevice(uctx, dev.ID); err != nil {
		t.Fatalf("remove device: %v", err)
	}
	_, err = svc.CallComputer(actx, "", "read_file", map[string]any{"path": "/tmp/x"})
	if err == nil || !strings.Contains(err.Error(), "no computer") {
		t.Fatalf("call after removal: %v", err)
	}
	select {
	case err := <-secondDone:
		if websocket.CloseStatus(err) != 4002 {
			t.Fatalf("removed computer's connection closed with %v, want status 4002", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("removed computer's connection was not closed")
	}
}
