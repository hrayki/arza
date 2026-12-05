package catalog

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("status %d", int(e)) }

const (
	retries       = 2
	retryFirst    = time.Second
	retryLongest  = 5 * time.Second
	defaultClient = 20 * time.Second
)

func retryable(code int) bool {
	return code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable ||
		code == http.StatusBadGateway || code == http.StatusGatewayTimeout
}

func retryAfter(res *http.Response, attempt int) (time.Duration, bool) {
	wait := retryFirst << attempt
	if v := res.Header.Get("Retry-After"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			wait = time.Duration(s) * time.Second
		} else if t, err := http.ParseTime(v); err == nil {
			wait = time.Until(t)
		}
	}
	return max(wait, 0), wait <= retryLongest
}

func fetchBody(ctx context.Context, client *http.Client, link string, header http.Header, limit int64) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: defaultClient}
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
		if err != nil {
			return nil, err
		}
		req.Header = header.Clone()
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, limit))
		res.Body.Close()
		if res.StatusCode == http.StatusOK {
			return raw, err
		}
		wait, ok := retryAfter(res, attempt)
		if !retryable(res.StatusCode) || attempt >= retries || !ok {
			return nil, statusError(res.StatusCode)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}
