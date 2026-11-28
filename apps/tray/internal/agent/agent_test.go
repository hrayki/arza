package agent

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleFileAndShellOps(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	target := filepath.Join(dir, "hello.txt")

	w := Handle(ctx, Request{
		ID:     "1",
		Method: "write_file",
		Params: map[string]any{"path": target, "content": "hello from tray"},
	})
	if w.Error != "" {
		t.Fatalf("write_file error: %s", w.Error)
	}

	r := Handle(ctx, Request{ID: "2", Method: "read_file", Params: map[string]any{"path": target}})
	if r.Error != "" {
		t.Fatalf("read_file error: %s", r.Error)
	}
	res := r.Result.(map[string]any)
	if res["content"] != "hello from tray" {
		t.Fatalf("unexpected content: %v", res["content"])
	}

	sh := Handle(ctx, Request{ID: "3", Method: "shell", Params: map[string]any{"command": "echo ok", "cwd": dir}})
	if sh.Error != "" {
		t.Fatalf("shell error: %s", sh.Error)
	}
	sres := sh.Result.(map[string]any)
	if strings.TrimSpace(sres["stdout"].(string)) != "ok" {
		t.Fatalf("unexpected stdout: %v", sres["stdout"])
	}
}
