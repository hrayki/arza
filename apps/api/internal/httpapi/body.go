package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	maxForm    = 1 << 20
	maxNote    = 16 << 20
	formLimit  = 5 * time.Second
	quietLimit = time.Minute
)

type steadyBody struct {
	io.ReadCloser
	conn *http.ResponseController
}

func (b steadyBody) Read(p []byte) (int, error) {
	if err := readBy(b.conn, time.Now().Add(quietLimit)); err != nil {
		return 0, err
	}
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		if failed := readBy(b.conn, time.Time{}); failed != nil {
			return n, failed
		}
	}
	return n, err
}

func readBy(conn *http.ResponseController, deadline time.Time) error {
	if err := conn.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

func upload(w http.ResponseWriter, r *http.Request, limit int64) io.ReadCloser {
	return http.MaxBytesReader(w, steadyBody{ReadCloser: r.Body, conn: http.NewResponseController(w)}, limit)
}

func readForm(w http.ResponseWriter, r *http.Request, read func() error) error {
	conn := http.NewResponseController(w)
	if err := readBy(conn, time.Now().Add(formLimit)); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	return errors.Join(read(), readBy(conn, time.Time{}))
}

func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	return readForm(w, r, func() error {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		if json.Unmarshal(raw, into) != nil {
			return domain.Refuse(domain.CutShort, "the request isn't valid JSON")
		}
		return nil
	})
}
