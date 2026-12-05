package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/mcpserver"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/webui"
)

var Version = "dev"

const sessionCookieName = "arza_session"

type Server struct {
	svc      *service.Service
	mux      *http.ServeMux
	api      huma.API
	limitMu  sync.Mutex
	limiters map[string]*rate.Limiter
}

func New(svc *service.Service) *Server {
	s := &Server{
		svc:      svc,
		mux:      http.NewServeMux(),
		limiters: map[string]*rate.Limiter{},
	}
	cfg := huma.DefaultConfig("Arza API", Version)
	cfg.DocsPath = "/api/docs"
	cfg.OpenAPIPath = "/api/openapi"
	cfg.SchemasPath = "/api/schemas"
	s.api = humago.New(s.mux, cfg)

	s.registerRoutes()
	s.registerOAuth()
	s.registerRawRoutes()
	return s
}

func (s *Server) API() huma.API { return s.api }

var signInPaths = map[string]bool{
	"/api/v1/auth/login":         true,
	"/api/v1/auth/login/totp":    true,
	"/api/v1/auth/invite/accept": true,
	"/api/v1/auth/reset":         true,
}

var ownerOnlyPaths = []string{
	"/api/v1/account/",
	"/api/v1/devices",
	"/api/v1/system/",
	"/api/v1/export",
	"/api/v1/import",
	"/api/v1/push/",
	"/oauth/authorize",
}

func ownerOnly(path string) bool {
	for _, p := range ownerOnlyPaths {
		if path == p || strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(s.attachPrincipal(r))
	if p, ok := domain.PrincipalFrom(r.Context()); ok && p.IsAI() && ownerOnly(r.URL.Path) {
		writeErr(w, domain.ErrForbidden)
		return
	}
	if r.Method == http.MethodPost && signInPaths[r.URL.Path] {
		if !s.allowRate("signin:"+s.clientIP(r), 10) || !s.allowRate("signin", 60) {
			w.Header().Set("Retry-After", "60")
			writeProblem(w, http.StatusTooManyRequests, "Too many sign-in attempts. Wait a minute and try again.")
			return
		}
	}
	if compressesAPI(r) {
		gz := &gzipResponse{ResponseWriter: w}
		defer gz.finish()
		w = gz
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) attachPrincipal(r *http.Request) context.Context {
	ctx := r.Context()
	if authz := r.Header.Get("Authorization"); strings.HasPrefix(authz, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
		if p, err := s.svc.AuthenticateBearer(ctx, tok); err == nil {
			return domain.WithPrincipal(ctx, p)
		}
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if p, err := s.svc.AuthenticateSession(ctx, c.Value); err == nil {
			return domain.WithPrincipal(ctx, p)
		}
	}
	return ctx
}

func (s *Server) clientIP(r *http.Request) string {
	if h := s.svc.Config().ClientIPHeader; h != "" {
		if v := r.Header.Get(h); v != "" {
			parts := strings.Split(v, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) allowRate(key string, perMin int) bool {
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	l, ok := s.limiters[key]
	if !ok {
		if len(s.limiters) > 10000 {
			s.limiters = map[string]*rate.Limiter{}
		}
		l = rate.NewLimiter(rate.Every(time.Minute/time.Duration(perMin)), perMin)
		s.limiters[key] = l
	}
	return l.Allow()
}

func (s *Server) registerRawRoutes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"version":"` + Version + `"}`))
	})

	s.mux.Handle("GET /media/{key}", media.Handler(func() media.Store {
		return s.svc.Storage().Files()
	}))

	mcpHandler := mcpserver.NewHandler(s.svc, Version)
	s.mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if p, ok := domain.PrincipalFrom(r.Context()); !ok || !p.IsAI() {
			pub := s.publicBase(r)
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, pub))
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	})

	s.mux.HandleFunc("GET /api/v1/events", s.handleSSE)
	s.mux.HandleFunc("GET /api/v1/tray/ws", s.handleTrayWS)
	s.mux.HandleFunc("POST /api/v1/files/upload", s.handleFileUpload)
	s.mux.HandleFunc("PUT /api/v1/uploads/{id}/parts/{part}", s.handleUploadPart)
	s.mux.HandleFunc("GET /api/v1/files/{id}/content", func(w http.ResponseWriter, r *http.Request) {
		s.handleFileDownload(w, r, "content")
	})
	s.mux.HandleFunc("GET /api/v1/files/{id}/thumb", func(w http.ResponseWriter, r *http.Request) {
		s.handleFileDownload(w, r, "thumb")
	})
	s.mux.HandleFunc("GET /api/v1/files/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		s.handleFileDownload(w, r, "preview")
	})
	s.mux.HandleFunc("GET /api/v1/file-links/{token}", s.handleFileLinkDownload)
	s.mux.HandleFunc("PUT /api/v1/file-links/{token}", s.handleFileLinkUpload)
	s.mux.HandleFunc("POST /api/v1/file-links/{token}", s.handleFileLinkUpload)
	s.mux.HandleFunc("GET /api/v1/export", s.handleExportZip)
	s.mux.HandleFunc("POST /api/v1/import", s.handleImportZip)

	s.mux.Handle("/", newStaticSite(webui.FS()))
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, cancel := s.svc.Hub().Subscribe()
	defer cancel()
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		case ev := <-ch:
			b, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

const (
	trayReadLimit     = 16 << 20
	trayPingInterval  = 30 * time.Second
	trayPingTimeout   = 20 * time.Second
	trayWriteTimeout  = 30 * time.Second
	trayStatusReplace = websocket.StatusCode(4001)
	trayStatusRemoved = websocket.StatusCode(4002)
)

func (s *Server) handleTrayWS(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	dev, err := s.svc.AuthenticateDevice(r.Context(), strings.TrimSpace(tok),
		r.Header.Get("X-Arza-Tray-Platform"), r.Header.Get("X-Arza-Tray-Version"))
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(trayReadLimit)

	conn, detach := s.svc.AttachTray(*dev)
	defer detach()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		defer cancel()
		ping := time.NewTicker(trayPingInterval)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-conn.Done():
				switch conn.Reason() {
				case service.TrayReplaced:
					_ = ws.Close(trayStatusReplace, "replaced by a newer connection")
				case service.TrayRemoved:
					_ = ws.Close(trayStatusRemoved, "computer removed")
				}
				return
			case <-ping.C:
				go func() {
					pctx, pcancel := context.WithTimeout(ctx, trayPingTimeout)
					defer pcancel()
					if ws.Ping(pctx) != nil {
						cancel()
					}
				}()
			case req := <-conn.SendCh():
				wctx, wcancel := context.WithTimeout(ctx, trayWriteTimeout)
				err := wsjson.Write(wctx, ws, req)
				wcancel()
				if err != nil {
					return
				}
			}
		}
	}()

	for {
		var resp service.TrayResponse
		if err := wsjson.Read(ctx, ws, &resp); err != nil {
			return
		}
		conn.Deliver(resp)
	}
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

func (s *Server) handleExportZip(w http.ResponseWriter, r *http.Request) {
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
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
	if _, ok := domain.PrincipalFrom(r.Context()); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	tmp, err := os.CreateTemp("", "arza-import-*.zip")
	if err != nil {
		writeErr(w, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, http.MaxBytesReader(w, r.Body, service.MaxUpload))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErrStatus(w, http.StatusRequestEntityTooLarge, "the export is larger than this server accepts")
		return
	}
	if err != nil {
		writeErrStatus(w, http.StatusBadRequest, "the upload didn't finish")
		return
	}
	n, err := s.svc.ImportZip(r.Context(), tmp, size)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"imported": n})
}

func writeErrStatus(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) publicBase(r *http.Request) string {
	if u := s.svc.Config().PublicURL; u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrLinkExpired), errors.Is(err, service.ErrResetLinkExpired), errors.Is(err, service.ErrFileLinkGone):
		status = http.StatusGone
	default:
		var ve *domain.ValidationError
		var ce *domain.ConflictError
		if errors.As(err, &ve) {
			status = http.StatusUnprocessableEntity
		} else if errors.As(err, &ce) {
			status = http.StatusConflict
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"title": http.StatusText(status), "status": status, "detail": detail})
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return huma.Error401Unauthorized(err.Error())
	case errors.Is(err, domain.ErrForbidden):
		return huma.Error403Forbidden(err.Error())
	case errors.Is(err, domain.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, service.ErrLinkExpired), errors.Is(err, service.ErrResetLinkExpired):
		return huma.Error410Gone(err.Error())
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	var ce *domain.ConflictError
	if errors.As(err, &ce) {
		return huma.Error409Conflict(err.Error())
	}
	return huma.Error500InternalServerError(err.Error())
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
