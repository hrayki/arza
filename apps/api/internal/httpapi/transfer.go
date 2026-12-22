package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerTransfer() {
	s.raw("GET /api/v1/export", rawOperation{
		id: "exportLibrary", summary: "Download everything",
		query:  []*huma.Param{{Name: "format", In: "query", Description: "readable: notes as Markdown and files in folders, to read without Arza. It can't be imported.", Schema: &huma.Schema{Type: huma.TypeString, Enum: []any{"readable"}}}},
		answer: "application/zip",
	}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") == "readable" {
			s.export(w, r, "arza-readable", s.svc.ExportReadableZip)
			return
		}
		s.export(w, r, "arza-export", s.svc.ExportZip)
	})

	s.raw("POST /api/v1/import", rawOperation{
		id: "importLibrary", summary: "Add what an export has", description: "What is already here stays as it is.",
		body: "application/zip", answer: "application/json", schema: schemaOf[service.ImportResult](s),
	}, func(w http.ResponseWriter, r *http.Request) {
		res, err := s.svc.ImportZip(r.Context(), upload(w, r, service.MaxUpload))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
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
