package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestOnlyAStoredPDFCanBeFramed(t *testing.T) {
	o, cookies := newOwnerServer(t)
	stored := func(name, mime, content string) string {
		e, _, err := o.svc.UploadFile(userCtx("dev"), name, mime, strings.NewReader(content), int64(len(content)), nil)
		if err != nil {
			t.Fatal(err)
		}
		return "/api/v1/files/" + e.ID.String() + "/content"
	}
	note := add(t, o.svc, service.CreateEntityInput{Type: "note", Title: "x"})
	pdf := stored("a.pdf", "application/pdf", "%PDF-1.4\n")
	for _, path := range []string{pdf, stored("a.svg", "image/svg+xml", "<svg><script>1</script></svg>"), stored("a.html", "text/html", "<script>1</script>"),
		"/api/v1/entities/" + note.String(), "/api/v1/nowhere", "/healthz", "/mcp"} {
		res := o.do(http.MethodGet, path, nil, cookies, "")
		res.Body.Close()
		policy, frame := "frame-ancestors 'none'", "DENY"
		if path == pdf {
			policy, frame = "frame-ancestors 'self'", "SAMEORIGIN"
		}
		h := res.Header
		if !strings.Contains(h.Get("Content-Security-Policy"), policy) || h.Get("X-Frame-Options") != frame || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") == "" {
			t.Errorf("%s is sent with %v", path, h)
		}
		if path != pdf && !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s could run what it holds: %s", path, h.Get("Content-Security-Policy"))
		}
	}
}

func TestHTTPSIsPromisedOnlyWhereTheServerKnowsIt(t *testing.T) {
	for _, c := range []struct {
		publicURL, host string
		want            bool
	}{
		{"https://arza.example.com", "arza.example.com", true},
		{"https://arza.example.com", "192.168.1.5:7700", false},
		{"https://home.example.com:8443", "home.example.com:8443", false},
		{"http://arza.example.com", "arza.example.com", false},
		{"", "arza.example.com", false},
	} {
		o, _ := newOwnerServerWith(t, func(cfg *config.Config, _ string) { cfg.PublicURL = c.publicURL })
		req, err := http.NewRequest(http.MethodGet, o.ts.URL+"/healthz", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = c.host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Strict-Transport-Security") != ""; got != c.want {
			t.Errorf("public address %q asked as %q: HTTPS promised %v, want %v", c.publicURL, c.host, got, c.want)
		}
	}
}
