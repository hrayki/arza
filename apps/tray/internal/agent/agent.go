package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type Request struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type Response struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func Handle(ctx context.Context, req Request) Response {
	res, err := dispatch(ctx, req.Method, req.Params)
	if err != nil {
		return Response{ID: req.ID, Error: err.Error()}
	}
	return Response{ID: req.ID, Result: res}
}

func dispatch(ctx context.Context, method string, params map[string]any) (any, error) {
	str := func(k string) string {
		v, _ := params[k].(string)
		return v
	}
	switch method {
	case "shell":
		cmdStr := str("command")
		if cmdStr == "" {
			return nil, errors.New("command is required")
		}
		return runShell(ctx, cmdStr, str("cwd"))
	case "read_file":
		p := str("path")
		if p == "" {
			return nil, errors.New("path is required")
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		const maxRead = 1 << 20
		truncated := false
		if len(data) > maxRead {
			data = data[:maxRead]
			truncated = true
		}
		return map[string]any{"path": p, "content": string(data), "truncated": truncated}, nil
	case "write_file":
		p := str("path")
		if p == "" {
			return nil, errors.New("path is required")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		content := str("content")
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"path": p, "bytes": len(content)}, nil
	case "list_dir":
		p := str("path")
		if p == "" {
			p, _ = os.UserHomeDir()
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			info, _ := e.Info()
			var size int64
			if info != nil {
				size = info.Size()
			}
			out = append(out, map[string]any{
				"name": e.Name(),
				"dir":  e.IsDir(),
				"size": size,
			})
		}
		return map[string]any{"path": p, "entries": out}, nil
	default:
		return nil, fmt.Errorf("unknown method %q", method)
	}
}

func runShell(ctx context.Context, command, cwd string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	if cwd != "" {
		cmd.Dir = cwd
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			return nil, err
		}
	}
	return map[string]any{
		"exit_code": code,
		"stdout":    stdout.String(),
		"stderr":    stderr.String(),
	}, nil
}
