package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service"
)

const formInMemory = 32 << 20

func (s *Server) registerFiles() {
	huma.Register(s.api, huma.Operation{OperationID: "listFileFolders", Method: http.MethodGet, Path: "/api/v1/files/folders"},
		func(ctx context.Context, in *struct {
			ParentID string `query:"parent_id"`
		}) (*out[[]domain.FolderContents], error) {
			parent, err := domain.ParseOptionalID("parent_id", in.ParentID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.FoldersIn(ctx, parent)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "startUpload", Method: http.MethodPost, Path: "/api/v1/uploads"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name     string `json:"name"`
				Mime     string `json:"mime,omitempty"`
				Size     int64  `json:"size"`
				FolderID string `json:"folder_id,omitempty"`
			}
		}) (*out[struct {
			ID        uuid.UUID `json:"id"`
			ChunkSize int       `json:"chunk_size"`
		}], error) {
			folder, err := domain.ParseOptionalID("folder_id", in.Body.FolderID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			u, err := s.svc.StartUpload(ctx, in.Body.Name, in.Body.Mime, in.Body.Size, folder)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			return &out[struct {
				ID        uuid.UUID `json:"id"`
				ChunkSize int       `json:"chunk_size"`
			}]{Body: struct {
				ID        uuid.UUID `json:"id"`
				ChunkSize int       `json:"chunk_size"`
			}{u.ID, u.ChunkSize}}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "finishUpload", Method: http.MethodPost, Path: "/api/v1/uploads/{id}/finish"},
		readOne(s, func(ctx context.Context, id uuid.UUID) (made struct {
			Entity    *domain.Entity `json:"entity"`
			Duplicate bool           `json:"duplicate"`
		}, err error) {
			made.Entity, made.Duplicate, err = s.svc.FinishUpload(ctx, id)
			return made, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "abortUpload", Method: http.MethodDelete, Path: "/api/v1/uploads/{id}"}, changeOne(s, s.svc.AbortUpload))

	s.mux.HandleFunc("POST /api/v1/files/upload", s.handleFileUpload)
	s.mux.HandleFunc("PUT /api/v1/uploads/{id}/parts/{part}", s.handleUploadPart)
	s.mux.HandleFunc("GET /api/v1/files/{id}/content", s.serveFile("content"))
	s.mux.HandleFunc("GET /api/v1/files/{id}/thumb", s.serveFile("thumb"))
	s.mux.HandleFunc("GET /api/v1/files/{id}/preview", s.serveFile("preview"))
	s.mux.HandleFunc("GET /api/v1/file-links/{token}", s.handleFileLinkDownload)
	s.mux.HandleFunc("PUT /api/v1/file-links/{token}", s.handleFileLinkUpload)
	s.mux.HandleFunc("POST /api/v1/file-links/{token}", s.handleFileLinkUpload)
	s.mux.Handle("GET /media/{key}", media.Handler(func() media.Store { return s.svc.Storage().Files() }))
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		s.fail(w, r, domain.ErrUnauthorized)
		return
	}
	r.Body = upload(w, r, service.MaxUpload)
	if err := r.ParseMultipartForm(formInMemory); err != nil {
		s.fail(w, r, formError(err))
		return
	}
	f, header, err := r.FormFile("file")
	if err != nil {
		s.fail(w, r, domain.Refuse(domain.CutShort, `send the file as the form field "file"`))
		return
	}
	defer f.Close()
	folder, err := domain.ParseOptionalID("folder_id", r.FormValue("folder_id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, dup, err := s.svc.UploadFile(r.Context(), header.Filename, header.Header.Get("Content-Type"), f, header.Size, folder)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entity": e, "duplicate": dup})
}

func formError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return err
	}
	return domain.Refuse(domain.CutShort, "the upload didn't arrive as a whole form")
}

func (s *Server) handleUploadPart(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		s.fail(w, r, domain.ErrUnauthorized)
		return
	}
	id, err := domain.ParseID("id", r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	part, err := strconv.Atoi(r.PathValue("part"))
	if err != nil {
		s.fail(w, r, domain.Invalid("part", "must be a number from 1"))
		return
	}
	if err := s.svc.PutUploadPart(r.Context(), id, part, upload(w, r, service.DefaultChunkSize+1)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) serveFile(variant string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := domain.ParseID("id", r.PathValue("id"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		blob, err := s.svc.FileVariant(r.Context(), id, variant)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer blob.Body.Close()
		if r.URL.Query().Has("v") {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, no-cache")
		}
		w.Header().Set("ETag", `"`+blob.Key+`"`)
		serveBlob(w, r, blob, r.URL.Query().Get("download") == "1")
	}
}

func serveBlob(w http.ResponseWriter, r *http.Request, blob *service.FileBlob, download bool) {
	w.Header().Set("Content-Type", blob.Mime)
	switch kind := bareType(blob.Mime); {
	case kind == "application/pdf":
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	case playable(kind):
		w.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	default:
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; frame-ancestors 'none'")
	}
	if download || !servesInline(blob.Mime) {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", blob.Name))
	}
	http.ServeContent(w, r, blob.Name, blob.Body.ModTime(), blob.Body)
}

func (s *Server) handleFileLinkDownload(w http.ResponseWriter, r *http.Request) {
	blob, err := s.svc.OpenFileLink(r.Context(), r.PathValue("token"), r.Method == http.MethodGet)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer blob.Body.Close()
	w.Header().Set("Cache-Control", "no-store")
	serveBlob(w, r, blob, true)
}

func (s *Server) handleFileLinkUpload(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > service.MaxLinkUpload {
		s.fail(w, r, &http.MaxBytesError{Limit: service.MaxLinkUpload})
		return
	}
	var body io.Reader = upload(w, r, service.MaxLinkUpload)
	size := r.ContentLength
	if mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mt == "multipart/form-data" {
		form := multipart.NewReader(body, params["boundary"])
		part, err := form.NextPart()
		for err == nil && part.FormName() != "file" {
			part, err = form.NextPart()
		}
		if err != nil {
			s.fail(w, r, domain.Refuse(domain.CutShort, `send the file as the request body, or as the form field "file"`))
			return
		}
		body, size = part, -1
	}
	e, err := s.svc.UseUploadLink(r.Context(), r.PathValue("token"), body, size)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": e.ID, "title": e.Title, "size": e.Metadata["size"]})
}

func bareType(mime string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
}

func playable(kind string) bool {
	return strings.HasPrefix(kind, "audio/") || strings.HasPrefix(kind, "video/")
}

func servesInline(mime string) bool {
	kind := bareType(mime)
	return kind == "application/pdf" || kind == "text/plain" || strings.HasPrefix(kind, "image/") || playable(kind)
}
