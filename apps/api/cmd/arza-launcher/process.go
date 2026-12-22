package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const stopWithin = 50 * time.Second

type process struct {
	cmd  *exec.Cmd
	done chan struct{}
	code int
	end  context.CancelFunc
}

func start(ctx context.Context, bin string, args, env []string, output io.Writer) (*process, error) {
	return startWith(ctx, bin, args, env, output, func(*exec.Cmd) error { return nil })
}

func startWith(ctx context.Context, bin string, args, env []string, output io.Writer, setUp func(*exec.Cmd) error) (*process, error) {
	ctx, end := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopWithin
	cmd.Env = env
	if output == nil {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	} else {
		cmd.Stdout, cmd.Stderr = output, output
	}
	err := setUp(cmd)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		end()
		return nil, err
	}
	p := &process{cmd: cmd, done: make(chan struct{}), end: end}
	go func() {
		err := cmd.Wait()
		p.code = cmd.ProcessState.ExitCode()
		if err != nil && p.code == 0 && !errors.Is(err, context.Canceled) {
			say("%s: %v", bin, err)
		}
		if p.code < 0 {
			p.code = 1
		}
		close(p.done)
		end()
	}()
	return p, nil
}

func (p *process) wait() int {
	<-p.done
	return p.code
}

func (p *process) stop() int {
	p.end()
	return p.wait()
}

func output(ctx context.Context, bin string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		if why := lastWords(out); why != "" {
			return "", errors.New(why)
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

type tail struct{ kept []byte }

const tailSize = 4 << 10

func (t *tail) Write(b []byte) (int, error) {
	t.kept = append(t.kept, b...)
	if extra := len(t.kept) - tailSize; extra > 0 {
		t.kept = append([]byte(nil), t.kept[extra:]...)
	}
	return len(b), nil
}

func lastWords(out []byte) string {
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	last := strings.TrimSpace(string(lines[len(lines)-1]))
	for _, prefix := range []string{"arza: ", "boot: ", "error: "} {
		last = strings.TrimPrefix(last, prefix)
	}
	if len(last) > 300 {
		last = last[:300] + "…"
	}
	return strings.TrimRight(last, ".")
}
