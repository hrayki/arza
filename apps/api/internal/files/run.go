package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	analyzeLimit = 2 * time.Minute
	opsLimit     = 90 * time.Second
	mediaLimit   = 2 * time.Minute
	heicQuality  = "92"
)

type passing struct{ error }

func (p passing) Unwrap() error { return p.error }

func MayPass(err error) bool {
	var p passing
	var disk *fs.PathError
	return errors.As(err, &p) || errors.As(err, &disk)
}

func Have(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

var passedOn = []string{"PATH", "HOME", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "SYSTEMROOT", "WINDIR", "PATHEXT"}

func cleanEnv() []string {
	out := []string{}
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && slices.Contains(passedOn, strings.ToUpper(k)) {
			out = append(out, kv)
		}
	}
	return out
}

func run(ctx context.Context, limit time.Duration, program string, args ...string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(limited, program, args...)
	cmd.Env = cleanEnv()
	cmd.WaitDelay = time.Second
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	var ended *exec.ExitError
	switch {
	case err == nil:
		return out, nil
	case ctx.Err() != nil:
		return nil, passing{ctx.Err()}
	case limited.Err() != nil:
		return nil, passing{fmt.Errorf("%s took longer than %s", program, limit)}
	case !errors.As(err, &ended) || !ended.Exited():
		return nil, passing{fmt.Errorf("%s: %w", program, err)}
	}
	why := strings.TrimSpace(said.String())
	for _, a := range args {
		if filepath.IsAbs(a) {
			why = strings.ReplaceAll(why, a, filepath.Base(a))
		}
	}
	if why != "" {
		return nil, fmt.Errorf("%s: %s", program, why)
	}
	return nil, fmt.Errorf("%s: %w", program, err)
}

func made(ctx context.Context, limit time.Duration, ext, program string, args func(out string) []string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "arza-file-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out"+ext)
	if _, err := run(ctx, limit, program, args(out)...); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func converted(ctx context.Context, data []byte, inExt, outExt, program string, args func(in, out string) []string) ([]byte, error) {
	in, err := os.CreateTemp("", "arza-file-*"+inExt)
	if err != nil {
		return nil, err
	}
	defer os.Remove(in.Name())
	_, err = in.Write(data)
	if err := errors.Join(err, in.Close()); err != nil {
		return nil, err
	}
	return made(ctx, opsLimit, outExt, program, func(out string) []string { return args(in.Name(), out) })
}

func withoutHEIC(ctx context.Context, data []byte, ext string) ([]byte, error) {
	if ext != ".heic" && ext != ".heif" {
		return data, nil
	}
	i := slices.IndexFunc([]string{"heif-dec", "heif-convert"}, Have)
	if i < 0 {
		return nil, errors.New("HEIC pictures need the libheif tools, which aren't installed on this server")
	}
	jpg, err := converted(ctx, data, ext, ".jpg", []string{"heif-dec", "heif-convert"}[i], func(in, out string) []string {
		return []string{"-q", heicQuality, in, out}
	})
	if err != nil {
		return nil, fmt.Errorf("read the HEIC picture: %w", err)
	}
	return jpg, nil
}
