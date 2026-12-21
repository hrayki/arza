package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) handleExportZip(w http.ResponseWriter, r *http.Request) {
	tmp, err := os.CreateTemp("", "arza-export-*.zip")
	if err != nil {
		writeErr(w, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	readable := r.URL.Query().Get("format") == "readable"
	if readable {
		err = s.svc.ExportReadableZip(r.Context(), tmp)
	} else {
		err = s.svc.ExportZip(r.Context(), tmp)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	prefix := "arza-export"
	if readable {
		prefix = "arza-readable"
	}
	name := fmt.Sprintf("%s-%s.zip", prefix, time.Now().UTC().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeContent(w, r, name, time.Now(), tmp)
}

func (s *Server) handleImportZip(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.ImportZip(r.Context(), http.MaxBytesReader(w, r.Body, service.MaxUpload))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErrStatus(w, http.StatusRequestEntityTooLarge, "the export is larger than this server accepts")
		return
	}
	if errors.Is(err, service.ErrUploadCut) {
		writeErrStatus(w, http.StatusBadRequest, service.ErrUploadCut.Error())
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"imported": n})
}
