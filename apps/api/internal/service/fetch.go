package service

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	MaxFetchedFile = 100 << 20
	fetchTimeout   = 2 * time.Minute
)

var errFetchTooLarge = domain.Invalid("url", "the file is larger than %d MB", MaxFetchedFile>>20)

type capReader struct {
	r    io.Reader
	left int64
	err  error
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var one [1]byte
		if n, _ := c.r.Read(one[:]); n > 0 {
			return 0, c.err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if err != nil && !errors.Is(err, io.EOF) {
		err = outside(err)
	}
	return n, err
}

func (s *Service) noteFetch(ctx context.Context, address string) error {
	who, err := access.Writer(ctx)
	if err != nil || !who.IsAI() {
		return err
	}
	return s.library.Change(ctx, func(tx *store.Tx) error {
		return tx.Record(ctx, nil, domain.ActionFetched, domain.Changes{Type: domain.SubjectAddress, Title: address})
	})
}

func (s *Service) FetchFile(ctx context.Context, rawURL, name string, place FilePlace) (*domain.Entity, bool, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, false, err
	}
	if err := s.canUploadTo(ctx, place); err != nil {
		return nil, false, err
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false, domain.Invalid("url", "expected an http or https URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, domain.Invalid("url", "expected an http or https URL")
	}
	req.Header.Set("User-Agent", userAgent(s.cfg.Version))
	if err := s.noteFetch(ctx, u.String()); err != nil {
		return nil, false, err
	}
	res, err := outsideClient(s.cfg, fetchTimeout).Do(req)
	if err != nil {
		return nil, false, outside(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, false, domain.Refuse(domain.OutsideFailed, "%s answered with status %d", u.Host, res.StatusCode)
	}
	if res.ContentLength > MaxFetchedFile {
		return nil, false, errFetchTooLarge
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if _, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil {
			name = params["filename"]
		}
	}
	if name == "" {
		name = path.Base(res.Request.URL.Path)
		if name == "/" || name == "." {
			name = res.Request.URL.Hostname()
		}
	}
	ct, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	ct = strings.TrimSpace(ct)
	if filepath.Ext(name) == "" {
		if ct == "text/html" {
			name += ".html"
		} else if exts, _ := mime.ExtensionsByType(ct); len(exts) > 0 {
			name += exts[0]
		}
	}
	body := &capReader{r: res.Body, left: MaxFetchedFile, err: errFetchTooLarge}
	e, dup, err := s.uploadFile(ctx, name, ct, body, res.ContentLength, place, dedupeInFolder)
	if errors.Is(err, errFetchTooLarge) {
		return nil, false, errFetchTooLarge
	}
	return e, dup, err
}
