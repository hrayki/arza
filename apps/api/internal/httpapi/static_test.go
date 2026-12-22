package httpapi

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func staticGet(t *testing.T, h http.Handler, path string, header ...string) *http.Response {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func TestStaticSite(t *testing.T) {
	script := strings.Repeat("console.log('arza');\n", 200)
	site := newStaticSite(fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>Arza</title>")},
		"assets/app-abc.js":    {Data: []byte(script)},
		"assets/app-abc.js.br": {Data: []byte("brotli-bytes")},
		"icon.svg":             {Data: []byte("<svg/>")},
	})

	res := staticGet(t, site, "/assets/app-abc.js", "Accept-Encoding", "gzip, deflate, br")
	body, _ := io.ReadAll(res.Body)
	if res.Header.Get("Content-Encoding") != "br" || string(body) != "brotli-bytes" {
		t.Fatalf("want the prebuilt brotli file, got %q %q", res.Header.Get("Content-Encoding"), body)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("hashed asset must be cached for good, got %q", cc)
	}

	res = staticGet(t, site, "/assets/app-abc.js", "Accept-Encoding", "gzip, deflate")
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatalf("want gzip without brotli support: %v", err)
	}
	if body, _ = io.ReadAll(zr); string(body) != script {
		t.Fatal("gzip body does not decode to the file")
	}

	res = staticGet(t, site, "/assets/app-abc.js")
	if body, _ = io.ReadAll(res.Body); res.Header.Get("Content-Encoding") != "" || string(body) != script {
		t.Fatal("a client that accepts no encoding must get the file itself")
	}

	for _, path := range []string{"/assets/app-old.js", "/assets/app-abc.js.br", "/api/v1/nope"} {
		if res = staticGet(t, site, path); res.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: want 404 so a missing script is never the page cached as a script, got %d", path, res.StatusCode)
		}
	}

	res = staticGet(t, site, "/calendar")
	body, _ = io.ReadAll(res.Body)
	if !strings.Contains(string(body), "<title>Arza</title>") || res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("a page's address must answer the app, revalidated each time; got %q %q", res.Header.Get("Cache-Control"), body)
	}
	if res = staticGet(t, site, "/notes/1", "If-None-Match", res.Header.Get("ETag")); res.StatusCode != http.StatusNotModified {
		t.Fatalf("unchanged page: want 304, got %d", res.StatusCode)
	}
	if res = staticGet(t, site, "/icon.svg"); strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatal("a file without a hash in its name must not be cached for good")
	}
}

func TestAPICompression(t *testing.T) {
	big := `{"items":"` + strings.Repeat("arza ", 1000) + `"}`
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/big", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, big)
	})
	mux.HandleFunc("/api/v1/small", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	mux.HandleFunc("/api/v1/none", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		_, streams := w.(*gzipResponse)
		if streams {
			t.Error("the event stream must not be wrapped")
		}
	})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if compressesAPI(r) {
			gz := &gzipResponse{ResponseWriter: w}
			defer gz.finish()
			w = gz
		}
		mux.ServeHTTP(w, r)
	})

	res := staticGet(t, h, "/api/v1/big", "Accept-Encoding", "gzip")
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatalf("large JSON must be gzipped: %v", err)
	}
	if body, _ := io.ReadAll(zr); string(body) != big {
		t.Fatal("gzipped JSON does not decode to what was written")
	}
	if res = staticGet(t, h, "/api/v1/big"); res.Header.Get("Content-Encoding") != "" {
		t.Fatal("a client that did not ask for gzip must not get it")
	}
	res = staticGet(t, h, "/api/v1/small", "Accept-Encoding", "gzip")
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusCreated || string(body) != `{"ok":true}` {
		t.Fatalf("small answer must pass through with its status, got %d %q", res.StatusCode, body)
	}
	if res = staticGet(t, h, "/api/v1/none", "Accept-Encoding", "gzip"); res.StatusCode != http.StatusNoContent {
		t.Fatalf("want 204, got %d", res.StatusCode)
	}
	staticGet(t, h, "/api/v1/events", "Accept-Encoding", "gzip")
}

func TestMadeUpAddressesAreNotRemembered(t *testing.T) {
	site := newStaticSite(fstest.MapFS{"index.html": {Data: []byte("<p>Arza</p>")}, "assets/app.js": {Data: []byte("run()")}})
	for i := range 100 {
		staticGet(t, site, fmt.Sprintf("/made-up/%d", i))
		staticGet(t, site, fmt.Sprintf("/assets/made-up-%d.js", i))
	}
	staticGet(t, site, "/assets/app.js")
	if len(site.files) != 2 {
		t.Fatalf("after 200 made-up addresses the server remembers %d files, and there are 2", len(site.files))
	}
}
