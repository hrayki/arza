package httpapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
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

	s.registerAccount()
	s.registerSystem()
	s.registerItems()
	s.registerHistory()
	s.registerFiles()
	s.registerSchedule()
	s.registerMedia()
	s.registerSeries()
	s.registerMusic()
	s.registerPhotos()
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

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(s.attachPrincipal(r))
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
