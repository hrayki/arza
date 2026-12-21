package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const brokeDown = "The server ran into a problem. Its log says more."

var statusOf = map[domain.Reason]int{
	domain.BadInput:      http.StatusUnprocessableEntity,
	domain.SignedOut:     http.StatusUnauthorized,
	domain.NotAllowed:    http.StatusForbidden,
	domain.Missing:       http.StatusNotFound,
	domain.Gone:          http.StatusGone,
	domain.Changed:       http.StatusConflict,
	domain.CutShort:      http.StatusBadRequest,
	domain.OutsideFailed: http.StatusBadGateway,
}

func (s *Server) explain(ctx context.Context, err error) (int, string) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge, fmt.Sprintf("that is larger than %d MB, the most this server takes here", tooLarge.Limit>>20)
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return http.StatusRequestTimeout, "the request stopped arriving"
	}
	if status, known := statusOf[domain.ReasonOf(err)]; known {
		return status, err.Error()
	}
	if !errors.Is(err, context.Canceled) {
		s.svc.Log().Error("a request failed", "route", routeOf(ctx), "err", err)
	}
	return http.StatusInternalServerError, brokeDown
}

func (s *Server) refuse(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	status, detail := s.explain(ctx, err)
	return huma.NewError(status, detail)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, detail := s.explain(r.Context(), err)
	writeProblem(w, status, detail)
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"title": http.StatusText(status), "status": status, "detail": detail})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type askedKey struct{}

func withRoute(r *http.Request) *http.Request {
	asked := new(*http.Request)
	r = r.WithContext(context.WithValue(r.Context(), askedKey{}, asked))
	*asked = r
	return r
}

func routeOf(ctx context.Context) string {
	if asked, ok := ctx.Value(askedKey{}).(**http.Request); ok {
		return (*asked).Pattern
	}
	return ""
}
