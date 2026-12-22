package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	New  = "new"
	Read = "read"
)

var ErrGone = errors.New("push: the device is gone")

var ErrBusy = errors.New("push: too many messages")

type Sender interface {
	Send(ctx context.Context, token, kind string) error
}

var client = &http.Client{Timeout: 15 * time.Second}

type Relay struct {
	URL string
}

func (r *Relay) Send(ctx context.Context, token, kind string) error {
	body, err := json.Marshal(map[string]string{"token": token, "kind": kind})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(r.URL, "/")+"/api/v1/push/relay", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	switch res.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusGone:
		return ErrGone
	case http.StatusTooManyRequests:
		return ErrBusy
	}
	return fmt.Errorf("push: the relay answered %d", res.StatusCode)
}
