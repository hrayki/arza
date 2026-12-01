package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateCheckOffersOnlyNewerReleases(t *testing.T) {
	latest := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name": %q, "html_url": "https://example.invalid/release"}`, latest)
	}))
	defer srv.Close()
	t.Setenv("ARZA_RELEASES_URL", srv.URL)
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.2", "0.2.3", false},
		{"v0.2.3", "0.2.3", false},
		{"v0.2.10", "0.2.9", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.3.0", "dev", false},
	} {
		latest = c.latest
		info, err := svc.CheckUpdate(ctx, c.current, true)
		if err != nil {
			t.Fatal(err)
		}
		if info.UpdateAvailable != c.want {
			t.Errorf("%s offered to %s: %v, want %v", c.latest, c.current, info.UpdateAvailable, c.want)
		}
	}
}
