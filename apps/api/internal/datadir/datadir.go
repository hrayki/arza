package datadir

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type State string

const (
	Starting State = "starting"
	Serving  State = "serving"
	Stopping State = "stopping"
	Command  State = "command"
)

var ErrInUse = errors.New("the data folder is in use")

type Lock struct{ file *os.File }

func Take(dir string, as State) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "arza.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	l := &Lock{f}
	if err := lock(f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if err := l.Say(as); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return l, nil
}

func (l *Lock) Say(s State) error {
	if err := l.file.Truncate(0); err != nil {
		return err
	}
	_, err := l.file.WriteAt([]byte(s), 0)
	return err
}

func (l *Lock) Release() error { return l.file.Close() }

func (l *Lock) HandTo(cmd *exec.Cmd) { cmd.ExtraFiles = []*os.File{l.file} }

func Handed(dir string) (*Lock, error) {
	const firstExtraFile = 3
	f := os.NewFile(firstExtraFile, "arza.lock")
	got, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("the launcher didn't hand over %s: %w", dir, err)
	}
	if want, err := os.Stat(filepath.Join(dir, "arza.lock")); err != nil || !os.SameFile(got, want) {
		return nil, errors.Join(fmt.Errorf("the launcher handed over another folder than %s", dir), err)
	}
	keepFromChildren(f)
	return &Lock{f}, nil
}

func Scratch(dir string) (string, error) {
	path := filepath.Join(dir, "tmp")
	return path, errors.Join(os.RemoveAll(path), os.MkdirAll(path, 0o700))
}

func StateOf(dir string) (State, error) {
	b, err := os.ReadFile(filepath.Join(dir, "arza.lock"))
	return State(strings.TrimSpace(string(b))), err
}

func Fill(path string, with func(io.Writer) error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(with(f), f.Sync(), f.Close())
}

func Copy(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return Fill(to, func(out io.Writer) error {
		_, err := io.Copy(out, in)
		return err
	})
}

func Write(path string, data []byte) error {
	err := Fill(path+".new", func(out io.Writer) error {
		_, err := out.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

func DB(dir string) string { return filepath.Join(dir, "arza.db") }

func Origin(dir string) string { return filepath.Join(dir, "bucket.json") }

func Keep(dir, in string) error {
	if err := os.RemoveAll(in); err != nil {
		return err
	}
	if err := os.MkdirAll(in, 0o700); err != nil {
		return err
	}
	return copyDatabase(dir, in)
}

func PutBack(dir, from string) error {
	if _, err := os.Stat(from); err != nil {
		return err
	}
	for _, f := range []string{Origin(dir), DB(dir) + "-shm", DB(dir) + "-wal", DB(dir)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return copyDatabase(from, dir)
}

func copyDatabase(from, to string) error {
	for f, copied := range map[string]string{DB(from): DB(to), DB(from) + "-wal": DB(to) + "-wal", Origin(from): Origin(to)} {
		if err := Copy(f, copied); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func SetAside(dir string, now time.Time) (string, error) {
	var found []string
	for _, suffix := range []string{"-wal", "-shm", ""} {
		if _, err := os.Stat(DB(dir) + suffix); err == nil {
			found = append(found, "arza.db"+suffix)
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	parent := filepath.Join(dir, "set-aside")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	name := now.UTC().Format("20060102T150405Z")
	to := filepath.Join(parent, name)
	for n := 2; ; n++ {
		err := os.Mkdir(to, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		to = filepath.Join(parent, fmt.Sprintf("%s-%d", name, n))
	}
	for _, f := range found {
		if err := os.Rename(filepath.Join(dir, f), filepath.Join(to, f)); err != nil {
			return "", err
		}
	}
	return filepath.Join(to, "arza.db"), nil
}
