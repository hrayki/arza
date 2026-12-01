package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	ReadMax       = 1 << 20
	WriteMax      = 8 << 20
	OutputHead    = 32 << 10
	OutputTail    = 32 << 10
	ListMax       = 1000
	ShellTimeout  = 55 * time.Second
	shellWaitPipe = 2 * time.Second
)

var hiddenEnv = []string{"ARZA_TRAY_TOKEN"}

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

type Agent struct {
	protect      *protector
	shellTimeout time.Duration
}

func New(home string, protected ...string) *Agent {
	if home == "" {
		home = homeDir()
	}
	return &Agent{protect: newProtector(home, protected), shellTimeout: ShellTimeout}
}

func (a *Agent) Handle(ctx context.Context, req Request) Response {
	res, err := a.dispatch(ctx, req.Method, req.Params)
	if err != nil {
		return Response{ID: req.ID, Error: err.Error()}
	}
	return Response{ID: req.ID, Result: res}
}

func (a *Agent) dispatch(ctx context.Context, method string, params map[string]any) (any, error) {
	str := func(k string) string {
		v, _ := params[k].(string)
		return v
	}
	switch method {
	case "shell":
		return a.shell(ctx, str("command"), str("cwd"))
	case "read_file":
		return a.readFile(str("path"))
	case "write_file":
		return a.writeFile(str("path"), str("content"))
	case "list_dir":
		return a.listDir(str("path"))
	default:
		return nil, fmt.Errorf("unknown method %q (update arza-tray?)", method)
	}
}

func (a *Agent) readFile(given string) (any, error) {
	if strings.TrimSpace(given) == "" {
		return nil, errors.New("path is required")
	}
	path, err := a.protect.resolve(given)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder: use list_dir", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, ReadMax+1))
	if err != nil {
		return nil, err
	}
	truncated := len(data) > ReadMax
	if truncated {
		data = data[:ReadMax]
	}
	if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
		return nil, fmt.Errorf("%s is not a text file (%d bytes)", path, st.Size())
	}
	content := strings.ToValidUTF8(string(data), "�")
	if truncated {
		content += fmt.Sprintf("\n… [truncated: showing the first %d of %d bytes]", ReadMax, st.Size())
	}
	return map[string]any{"path": path, "size": st.Size(), "content": content, "truncated": truncated}, nil
}

func (a *Agent) writeFile(given, content string) (any, error) {
	if strings.TrimSpace(given) == "" {
		return nil, errors.New("path is required")
	}
	if len(content) > WriteMax {
		return nil, fmt.Errorf("content is larger than %d MiB", WriteMax>>20)
	}
	path, err := a.protect.resolve(given)
	if err != nil {
		return nil, err
	}
	mode := fs.FileMode(0o644)
	existed := false
	if st, err := os.Stat(path); err == nil {
		if st.IsDir() {
			return nil, fmt.Errorf("%s is a folder", path)
		}
		mode, existed = st.Mode().Perm(), true
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	tmp := filepath.Join(dir, "."+filepath.Base(path)+".arza-"+hex.EncodeToString(suffix))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return nil, err
	}
	_, werr := f.WriteString(content)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	_ = os.Chmod(tmp, mode)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return map[string]any{"path": path, "bytes": len(content), "replaced": existed}, nil
}

func (a *Agent) listDir(given string) (any, error) {
	path, err := a.protect.resolve(given)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, min(len(entries), ListMax))
	hidden := 0
	for _, e := range entries {
		if full := filepath.Join(path, e.Name()); a.protect.blocks(full) || a.protect.blocks(realPath(full)) {
			hidden++
			continue
		}
		if len(out) == ListMax {
			break
		}
		var size int64
		if info, err := e.Info(); err == nil {
			size = info.Size()
		}
		out = append(out, map[string]any{"name": e.Name(), "dir": e.IsDir(), "size": size})
	}
	res := map[string]any{"path": path, "entries": out}
	if shown := len(out) + hidden; shown < len(entries) {
		res["truncated"] = true
		res["total"] = len(entries)
	}
	return res, nil
}

func (a *Agent) shell(ctx context.Context, command, cwd string) (any, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New("command is required")
	}
	if err := a.protect.checkCommand(command); err != nil {
		return nil, err
	}
	dir, err := a.protect.resolve(cwd)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder on this computer", dir)
	}

	ctx, cancel := context.WithTimeout(ctx, a.shellTimeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd.exe")
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}
	setProcessGroup(cmd, command)
	killed := false
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		killed = true
		return kill()
	}
	cmd.Dir = dir
	cmd.Env = childEnv()
	cmd.WaitDelay = shellWaitPipe
	stdout, stderr := newCapped(OutputHead, OutputTail), newCapped(OutputHead, OutputTail)
	cmd.Stdout, cmd.Stderr = stdout, stderr

	started := time.Now()
	err = cmd.Run()
	timedOut := killed && errors.Is(ctx.Err(), context.DeadlineExceeded)
	code := 0
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code = ee.ExitCode()
	case errors.Is(err, exec.ErrWaitDelay):
		code = cmd.ProcessState.ExitCode()
	default:
		return nil, err
	}
	res := map[string]any{
		"exit_code": code,
		"stdout":    stdout.String(),
		"stderr":    stderr.String(),
		"seconds":   time.Since(started).Round(100 * time.Millisecond).Seconds(),
	}
	if timedOut {
		res["timed_out"] = true
		res["exit_code"] = -1
	}
	if stdout.truncated() || stderr.truncated() {
		res["truncated"] = true
	}
	return res, nil
}

func childEnv() []string {
	env := os.Environ()
	out := env[:0]
	for _, kv := range env {
		hide := false
		for _, k := range hiddenEnv {
			if strings.HasPrefix(kv, k+"=") {
				hide = true
			}
		}
		if !hide {
			out = append(out, kv)
		}
	}
	return out
}
