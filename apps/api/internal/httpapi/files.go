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

type uploaded struct {
	Entity    *domain.Entity `json:"entity" of:"file"`
	Duplicate bool           `json:"duplicate" doc:"True when this very file was already here; that one is the answer."`
}

type linkUpload struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	Size  int64     `json:"size"`
}

func (s *Server) registerFiles() {
	huma.Register(s.api, op("listFiles", "GET /api/v1/files", "List files"),
		func(ctx context.Context, in *struct {
			FolderID string          `query:"folder_id" doc:"Only files right in this folder."`
			Top      bool            `query:"top" doc:"Only files that aren't in a folder."`
			Kind     domain.FileKind `query:"kind" doc:"Only files of this kind."`
			Sort     domain.FileSort `query:"sort" doc:"Defaults to newest."`
			Limit    int             `query:"limit" doc:"Defaults to 100, at most 500."`
			Offset   int             `query:"offset"`
		}) (*out[*service.FilesPage], error) {
			folder, err := domain.ParseOptionalID("folder_id", in.FolderID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListFiles(ctx, service.FilesQuery{FolderID: folder, Top: in.Top, Kind: in.Kind, Sort: in.Sort, Limit: in.Limit, Offset: in.Offset})
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listFileFolders", "GET /api/v1/files/folders", "List folders with what is inside each"),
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

	huma.Register(s.api, op("getFileTable", "GET /api/v1/files/{id}/table", "Read rows of a CSV or TSV file"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Rows string `query:"rows" default:"1-200" doc:"Which rows, like 1-200. next_row in the answer says where to go on."`
		}) (*out[*service.FileTable], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.FileTable, error) {
				return s.svc.ReadFileTable(ctx, id, in.Rows)
			})
		})

	huma.Register(s.api, op("getFileText", "GET /api/v1/files/{id}/text", "Read the words in a file", "A document's or PDF's words as Arza read them, or a text file as it is."),
		func(ctx context.Context, in *struct {
			ID     string `path:"id"`
			Offset int    `query:"offset" doc:"Where to go on, from next_offset."`
		}) (*out[*service.FileTextPage], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.FileTextPage, error) {
				return s.svc.ReadFileText(ctx, id, in.Offset, 0)
			})
		})

	huma.Register(s.api, op("startUpload", "POST /api/v1/uploads", "Start an upload in parts", "Send the parts with putUploadPart, then call finishUpload."),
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

	huma.Register(s.api, op("finishUpload", "POST /api/v1/uploads/{id}/finish", "Make a file from an upload's parts"),
		readOne(s, func(ctx context.Context, id uuid.UUID) (made uploaded, err error) {
			made.Entity, made.Duplicate, err = s.svc.FinishUpload(ctx, id)
			return made, err
		}))

	huma.Register(s.api, op("abortUpload", "DELETE /api/v1/uploads/{id}", "Throw an upload away"), changeOne(s, s.svc.AbortUpload))

	s.raw("POST /api/v1/files/upload", rawOperation{
		id: "uploadFile", summary: "Upload a whole file", form: map[string]*huma.Schema{"folder_id": {Type: huma.TypeString}},
		answer: "application/json", schema: schemaOf[uploaded](s),
	}, s.handleFileUpload)
	s.raw("PUT /api/v1/uploads/{id}/parts/{part}", rawOperation{
		id: "putUploadPart", summary: "Send one part of an upload", description: "Parts count from 1 and are chunk_size bytes each, save the last.", body: "application/octet-stream",
	}, s.handleUploadPart)

	bytes := []*huma.Param{
		{Name: "v", In: "query", Description: "Any text that changes with the file: the answer may then be kept forever.", Schema: &huma.Schema{Type: huma.TypeString}},
		{Name: "download", In: "query", Description: "Save it, don't show it.", Schema: &huma.Schema{Type: huma.TypeString, Enum: []any{"1"}}},
	}
	s.raw("GET /api/v1/files/{id}/content", rawOperation{id: "getFileContent", summary: "Read a file", query: bytes, answer: "*/*"}, s.serveFile("content"))
	s.raw("GET /api/v1/files/{id}/thumb", rawOperation{id: "getFileThumb", summary: "Read a file's thumbnail", query: bytes, answer: "image/*"}, s.serveFile("thumb"))
	s.raw("GET /api/v1/files/{id}/preview", rawOperation{id: "getFilePreview", summary: "Read a photo as large as a screen", query: bytes, answer: "image/*"}, s.serveFile("preview"))

	link := rawOperation{answer: "application/json", schema: schemaOf[linkUpload](s), description: "The link itself is the permission. It works once."}
	link.id, link.summary, link.body = "uploadToLink", "Upload to a one-time link", "application/octet-stream"
	s.raw("PUT /api/v1/file-links/{token}", link, s.handleFileLinkUpload)
	link.id, link.body, link.form = "uploadFormToLink", "", map[string]*huma.Schema{}
	s.raw("POST /api/v1/file-links/{token}", link, s.handleFileLinkUpload)
	s.raw("GET /api/v1/file-links/{token}", rawOperation{id: "downloadFromLink", summary: "Download from a one-time link", description: link.description, answer: "*/*"}, s.handleFileLinkDownload)

	s.raw("GET /media/{key}", rawOperation{id: "getCover", summary: "Read a cover kept on this server", answer: "image/*"},
		media.Handler(func() media.Store { return s.svc.Storage().Files() }).ServeHTTP)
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
	writeJSON(w, http.StatusOK, uploaded{Entity: e, Duplicate: dup})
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
	writeJSON(w, http.StatusOK, linkUpload{ID: e.ID, Title: e.Title, Size: domain.Read[domain.FileMetadata](e.Metadata).Size})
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
