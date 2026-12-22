package httpapi

import (
	"net/http"
	"strings"
)

const answerPolicy = "default-src 'none'; frame-ancestors 'none'"

var pagePolicy = strings.Join([]string{
	"default-src 'none'",
	"script-src 'self'",
	"style-src 'self' 'unsafe-inline'",
	"font-src 'self'",
	"img-src 'self' data: https:",
	"media-src 'self'",
	"connect-src 'self'",
	"frame-src 'self'",
	"manifest-src 'self'",
	"base-uri 'none'",
	"form-action 'none'",
	"frame-ancestors 'none'",
}, "; ")

func (s *Server) secure(h http.Header, host string) {
	h.Set("Content-Security-Policy", answerPolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	if public, ok := strings.CutPrefix(s.svc.Config().PublicURL, "https://"); ok && public == host && !strings.Contains(host, ":") {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}
