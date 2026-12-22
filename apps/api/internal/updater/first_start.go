package updater

import (
	"context"
	"errors"
	"io"
)

const (
	FirstStart = "ARZA_FIRST_START"
	goAhead    = "go ahead\n"
)

var errNotFinal = errors.New("the launcher ended before this update was final")

func GoAhead(to io.WriteCloser) error {
	_, err := io.WriteString(to, goAhead)
	return errors.Join(err, to.Close())
}

func WaitForGoAhead(ctx context.Context, from io.Reader) error {
	heard := make(chan error, 1)
	go func() {
		said, err := io.ReadAll(from)
		if err == nil && string(said) != goAhead {
			err = errNotFinal
		}
		heard <- err
	}()
	select {
	case err := <-heard:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type Health struct {
	OK       bool   `json:"ok"`
	Starting bool   `json:"starting,omitempty"`
	Ready    bool   `json:"ready,omitempty"`
	Version  string `json:"version"`
}

func (h Health) Started(version string) bool { return (h.OK || h.Ready) && Same(h.Version, version) }
