package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerTransfer() {
	s.mux.HandleFunc("GET /api/v1/export", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") == "readable" {
			s.export(w, r, "arza-readable", s.svc.ExportReadableZip)
			return
		}
		s.export(w, r, "arza-export", s.svc.ExportZip)
	})

	s.mux.HandleFunc("POST /api/v1/import", func(w http.ResponseWriter, r *http.Request) {
		n, err := s.svc.ImportZip(r.Context(), upload(w, r, service.MaxUpload))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": n})
	})
}

func (s *Server) export(w http.ResponseWriter, r *http.Request, prefix string, write func(context.Context, io.Writer) error) {
	tmp, err := os.CreateTemp("", "arza-export-*.zip")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := write(r.Context(), tmp); err != nil {
		s.fail(w, r, err)
		return
	}
	name := fmt.Sprintf("%s-%s.zip", prefix, time.Now().UTC().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeContent(w, r, name, time.Now(), tmp)
}
