package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerFiles() {
	huma.Register(s.api, huma.Operation{OperationID: "startUpload", Method: http.MethodPost, Path: "/api/v1/uploads"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name     string `json:"name"`
				Mime     string `json:"mime,omitempty"`
				Size     int64  `json:"size"`
				FolderID string `json:"folder_id,omitempty"`
			}
		}) (*struct {
			Body struct {
				ID        uuid.UUID `json:"id"`
				ChunkSize int       `json:"chunk_size"`
			}
		}, error) {
			fid, err := domain.ParseOptionalID("folder_id", in.Body.FolderID)
			if err != nil {
				return nil, mapErr(err)
			}
			u, err := s.svc.StartUpload(ctx, in.Body.Name, in.Body.Mime, in.Body.Size, fid)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					ID        uuid.UUID `json:"id"`
					ChunkSize int       `json:"chunk_size"`
				}
			}{}
			out.Body.ID = u.ID
			out.Body.ChunkSize = u.ChunkSize
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "finishUpload", Method: http.MethodPost, Path: "/api/v1/uploads/{id}/finish"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Entity    *domain.Entity `json:"entity"`
				Duplicate bool           `json:"duplicate"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			ent, dup, err := s.svc.FinishUpload(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Entity    *domain.Entity `json:"entity"`
					Duplicate bool           `json:"duplicate"`
				}
			}{}
			out.Body.Entity = ent
			out.Body.Duplicate = dup
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "abortUpload", Method: http.MethodDelete, Path: "/api/v1/uploads/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.AbortUpload(ctx, id))
		})
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	f, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer f.Close()
	folderID, err := domain.ParseOptionalID("folder_id", r.FormValue("folder_id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	ent, dup, err := s.svc.UploadFile(r.Context(), header.Filename, header.Header.Get("Content-Type"), f, header.Size, folderID)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"entity": ent, "duplicate": dup})
}

func (s *Server) handleUploadPart(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := domain.ParseID("id", r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	var part int
	if _, err := fmt.Sscanf(r.PathValue("part"), "%d", &part); err != nil || part < 1 {
		http.Error(w, "invalid part number", http.StatusBadRequest)
		return
	}
	if err := s.svc.PutUploadPart(r.Context(), id, part, r.Body, r.ContentLength); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request, variant string) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	blob, err := s.svc.FileVariant(r.Context(), id, variant)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer blob.Body.Close()
	if service.EditableFile(blob.Mime, blob.Name) {
		w.Header().Set("Cache-Control", "private, no-cache")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	w.Header().Set("ETag", `"`+blob.Key+`"`)
	serveBlob(w, r, blob, r.URL.Query().Get("download") == "1")
}

func serveBlob(w http.ResponseWriter, r *http.Request, blob *service.FileBlob, download bool) {
	w.Header().Set("Content-Type", blob.Mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !isPDF(blob.Mime) {
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'")
	}
	if download || !servesInline(blob.Mime) {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", blob.Name))
	}
	http.ServeContent(w, r, blob.Name, blob.Body.ModTime(), blob.Body)
}

func (s *Server) handleFileLinkDownload(w http.ResponseWriter, r *http.Request) {
	blob, err := s.svc.OpenFileLink(r.Context(), r.PathValue("token"), r.Method == http.MethodGet)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer blob.Body.Close()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	serveBlob(w, r, blob, true)
}

func (s *Server) handleFileLinkUpload(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > service.MaxLinkUpload {
		writeErrStatus(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB", service.MaxLinkUpload>>20))
		return
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, service.MaxLinkUpload)
	size := r.ContentLength
	if mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mt == "multipart/form-data" {
		mr := multipart.NewReader(body, params["boundary"])
		part, err := mr.NextPart()
		for err == nil && part.FormName() != "file" {
			part, err = mr.NextPart()
		}
		if err != nil {
			writeErrStatus(w, http.StatusBadRequest, "send the file as the request body, or as the form field \"file\"")
			return
		}
		body, size = part, -1
	}
	e, err := s.svc.UseUploadLink(r.Context(), r.PathValue("token"), body, size)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErrStatus(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB", service.MaxLinkUpload>>20))
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": e.ID, "title": e.Title, "size": e.Metadata["size"]})
}

func isPDF(mime string) bool {
	return strings.EqualFold(strings.TrimSpace(strings.Split(mime, ";")[0]), "application/pdf")
}

func servesInline(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	switch {
	case m == "application/pdf", m == "text/plain":
		return true
	case strings.HasPrefix(m, "image/"), strings.HasPrefix(m, "audio/"), strings.HasPrefix(m, "video/"):
		return true
	}
	return false
}
