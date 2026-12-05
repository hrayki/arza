package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

type recorded map[string]json.RawMessage

func (r recorded) RoundTrip(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	key := req.URL.Host + req.URL.Path + "|"
	for _, p := range []string{"q", "srsearch", "gsrsearch", "ids", "titles"} {
		if q.Has(p) {
			key += q.Get(p)
			break
		}
	}
	body, ok := r[key]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
}

func recordedClient(t *testing.T, file string) *http.Client {
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var r recorded
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return &http.Client{Transport: r}
}

func TestOpenLibrarySearch(t *testing.T) {
	ol := &OpenLibrary{AppName: "test", Client: recordedClient(t, "testdata/openlibrary.json")}

	got, err := ol.Search(context.Background(), "The Last Wish", KindBook)
	if err != nil {
		t.Fatal(err)
	}
	first := got[0]
	if first.ID != "OL2577482W" || first.Title != "The Last Wish" {
		t.Fatalf("first result %s %q, want the Witcher work under its English title", first.ID, first.Title)
	}
	if first.Series == nil || first.Series.Name != "The Witcher" || first.Series.Position != "0.5" {
		t.Errorf("series %+v", first.Series)
	}
	if last := got[len(got)-1]; last.ID != "OL21909292W" {
		t.Errorf("last result %s %q, want the boxed set after the single books", last.ID, last.Title)
	}
	if p, ok := ol.picks.get("OL2577482W"); !ok || p.Title != "The Last Wish" || p.ISBN == "" {
		t.Errorf("kept pick %+v, want the shown edition's title and ISBN for adding", p)
	}

	got, err = ol.Search(context.Background(), "Within a Budding Grove", KindBook)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got, func(r Result) bool { return r.ID == "OL29549062W" })
	if i < 0 || got[i].Title != "Within a Budding Grove" || got[i].Year != "1913" {
		t.Fatalf("Proust volume %+v, want its English title and 1913 instead of 1657", got[i])
	}
}

func TestWikidataGameSearch(t *testing.T) {
	w := &Wikipedia{AppName: "test", Client: recordedClient(t, "testdata/wikidata.json")}
	got, err := w.Search(context.Background(), "Don't Starve Together", KindGame)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(got))
	for i, r := range got {
		ids[i] = r.ID
	}
	if !slices.Equal(ids, []string{"Q22344573", "Q3208174", "Q122982200"}) {
		t.Fatalf("order %v, want the exact title, then the base game, then the mod", ids)
	}
	dst := got[0]
	if dst.Title != "Don't Starve Together" || dst.Year != "2014" ||
		dst.Image != "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/322330/library_600x900_2x.jpg" {
		t.Errorf("game without an English article %+v", dst)
	}
	if dst.Series == nil || dst.Series.Name != "Don't Starve" {
		t.Errorf("series %+v", dst.Series)
	}
	if !strings.HasPrefix(got[1].Image, "https://upload.wikimedia.org/") {
		t.Errorf("game with an article should keep its Wikipedia cover, got %q", got[1].Image)
	}
}

func TestFetchBodyRetriesBusyAnswers(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/missing":
			calls.Add(1)
			http.NotFound(w, r)
		case calls.Add(1) == 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.Write([]byte("ok"))
		}
	}))
	defer srv.Close()
	body, err := fetchBody(context.Background(), srv.Client(), srv.URL, http.Header{}, 1<<10)
	if err != nil || string(body) != "ok" || calls.Load() != 2 {
		t.Fatalf("got %q, %v after %d calls; want ok after one retry", body, err, calls.Load())
	}
	calls.Store(0)
	if _, err := fetchBody(context.Background(), srv.Client(), srv.URL+"/missing", http.Header{}, 1<<10); err == nil || calls.Load() != 1 {
		t.Fatalf("404: err %v after %d calls; want an error without retrying", err, calls.Load())
	}
}
