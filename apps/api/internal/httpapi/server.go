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
	s.registerLive()
	s.registerTransfer()
	s.registerOAuth()
	s.registerMCP()
	s.mux.Handle("/", newStaticSite(webui.FS()))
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
	s.secure(w.Header(), r.Host)
	if compressesAPI(r) {
		gz := &gzipResponse{ResponseWriter: w}
		defer gz.finish()
		w = gz
	}
	ctx, err := s.attachPrincipal(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.Method == http.MethodPost && signInPaths[r.URL.Path] {
		if !s.allowRate("signin:"+s.clientIP(r), 10) || !s.allowRate("signin", 60) {
			w.Header().Set("Retry-After", "60")
			writeProblem(w, http.StatusTooManyRequests, "Too many sign-in attempts. Wait a minute and try again.")
			return
		}
	}
	s.mux.ServeHTTP(w, withRoute(r.WithContext(ctx)))
}

func (s *Server) attachPrincipal(r *http.Request) (context.Context, error) {
	ctx := r.Context()
	if authz := r.Header.Get("Authorization"); strings.HasPrefix(authz, "Bearer ") {
		p, err := s.svc.AuthenticateBearer(ctx, strings.TrimSpace(strings.TrimPrefix(authz, "Bearer ")))
		if err == nil {
			return domain.WithPrincipal(ctx, p), nil
		}
		if domain.ReasonOf(err) != domain.SignedOut {
			return nil, err
		}
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		p, err := s.svc.AuthenticateSession(ctx, c.Value)
		if err == nil {
			return domain.WithPrincipal(ctx, p), nil
		}
		if domain.ReasonOf(err) != domain.SignedOut {
			return nil, err
		}
	}
	return ctx, nil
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

func (s *Server) registerMCP() {
	mcp := mcpserver.NewHandler(s.svc, Version)
	s.mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if p, ok := domain.PrincipalFrom(r.Context()); !ok || !p.IsAI() {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, s.publicBase(r)))
			s.fail(w, r, domain.ErrUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			ctx, stop := s.svc.Streaming(r.Context())
			defer stop()
			r = r.WithContext(ctx)
		}
		r.Body = upload(w, r, mcpserver.MaxRequest)
		mcp.ServeHTTP(w, r)
	})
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
