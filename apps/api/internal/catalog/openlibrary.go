package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	olBase        = "https://openlibrary.org"
	olCovers      = "https://covers.openlibrary.org/b/id/%d-L.jpg"
	olAttribution = "Book data from Open Library (https://openlibrary.org), a project of the Internet Archive."
	olSearchField = "key,title,subtitle,edition_count,author_name,first_publish_year,cover_i,number_of_pages_median,isbn,subject"
)

var olWorkID = regexp.MustCompile(`^OL\d+W$`)

type OpenLibrary struct {
	AppName      string
	ContactEmail string
	Client       *http.Client
}

func (o *OpenLibrary) Name() string { return "openlibrary" }

func (o *OpenLibrary) Supports(kind Kind) bool { return kind == KindBook }

func (o *OpenLibrary) get(ctx context.Context, path string, query url.Values, out any) error {
	u := olBase + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s (%s)", o.AppName, o.ContactEmail))
	req.Header.Set("Accept", "application/json")
	client := o.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("openlibrary %s: %w", path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("openlibrary %s: status %d", path, res.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

type olDoc struct {
	Key              string   `json:"key"`
	Title            string   `json:"title"`
	Subtitle         string   `json:"subtitle"`
	EditionCount     int      `json:"edition_count"`
	AuthorName       []string `json:"author_name"`
	FirstPublishYear int      `json:"first_publish_year"`
	CoverID          int      `json:"cover_i"`
	Pages            int      `json:"number_of_pages_median"`
	ISBN             []string `json:"isbn"`
	Subject          []string `json:"subject"`
}

func (d olDoc) workID() string { return strings.TrimPrefix(d.Key, "/works/") }

func (d olDoc) cover() string {
	if d.CoverID > 0 {
		return fmt.Sprintf(olCovers, d.CoverID)
	}
	return ""
}

func byline(authors []string) string {
	switch len(authors) {
	case 0:
		return ""
	case 1, 2:
		return strings.Join(authors, " & ")
	}
	return authors[0] + " et al."
}

func (o *OpenLibrary) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	var out struct {
		Docs []olDoc `json:"docs"`
	}
	q := url.Values{"q": {query}, "fields": {olSearchField}, "limit": {"20"}}
	if err := o.get(ctx, "/search.json", q, &out); err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(out.Docs))
	for _, d := range out.Docs {
		if !olWorkID.MatchString(d.workID()) {
			continue
		}
		r := Result{Provider: o.Name(), ID: d.workID(), Kind: KindBook, Title: d.Title,
			Image: d.cover(), Byline: byline(d.AuthorName), Subtitle: d.Subtitle, Editions: d.EditionCount}
		if d.FirstPublishYear > 0 {
			r.Year = strconv.Itoa(d.FirstPublishYear)
		}
		results = append(results, r)
	}
	return results, nil
}

func (o *OpenLibrary) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if !olWorkID.MatchString(id) {
		return nil, fmt.Errorf("openlibrary: invalid work id %q", id)
	}

	var found struct {
		Docs []olDoc `json:"docs"`
	}
	q := url.Values{"q": {`key:"/works/` + id + `"`}, "fields": {olSearchField}, "limit": {"1"}}
	if err := o.get(ctx, "/search.json", q, &found); err != nil {
		return nil, err
	}
	if len(found.Docs) == 0 {
		return nil, fmt.Errorf("openlibrary: work %s not found", id)
	}
	d := found.Docs[0]

	var work struct {
		Description json.RawMessage `json:"description"`
	}
	_ = o.get(ctx, "/works/"+id+".json", nil, &work)

	t := &Title{
		Provider: o.Name(), ID: id, Kind: KindBook, Title: d.Title, Year: d.FirstPublishYear,
		Overview: cleanOverview(olText(work.Description)), Poster: d.cover(), Authors: d.AuthorName, Pages: d.Pages,
		Genres: cleanSubjects(d.Subject), Attribution: olAttribution,
	}
	if len(d.ISBN) > 0 {
		t.ISBN = preferISBN13(d.ISBN)
	}
	return t, nil
}

func olText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.Value)
	}
	return ""
}

func cleanSubjects(subjects []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range subjects {
		s = strings.TrimSpace(s)
		lower := strings.ToLower(s)
		if s == "" || len(s) > 30 || strings.ContainsAny(s, ":=,()") || olNoise(lower) {
			continue
		}

		key := strings.Map(func(r rune) rune {
			if r == ' ' || r == '-' || r == '_' {
				return -1
			}
			return r
		}, lower)
		key = strings.ReplaceAll(key, "scifi", "sciencefiction")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, strings.ToUpper(s[:1])+s[1:])
		if len(out) == 5 {
			break
		}
	}
	return out
}

func olNoise(lower string) bool {
	for _, n := range []string{"new york times", "accessible book", "protected daisy", "in library", "lending library",
		"large type", "open library", "staff picks", "reading level", "award", "bestseller", "fiction, general"} {
		if strings.Contains(lower, n) {
			return true
		}
	}
	return lower == "fiction" || lower == "general"
}

func preferISBN13(isbns []string) string {
	for _, i := range isbns {
		if len(i) == 13 && strings.HasPrefix(i, "97") {
			return i
		}
	}
	return isbns[0]
}

var olEditionID = regexp.MustCompile(`^OL\d+M$`)

type olEdition struct {
	Key            string   `json:"key"`
	Title          string   `json:"title"`
	NumberOfPages  int      `json:"number_of_pages"`
	Covers         []int    `json:"covers"`
	ISBN13         []string `json:"isbn_13"`
	ISBN10         []string `json:"isbn_10"`
	Publishers     []string `json:"publishers"`
	PublishDate    string   `json:"publish_date"`
	PhysicalFormat string   `json:"physical_format"`
	Subtitle       string   `json:"subtitle"`
	Series         []string `json:"series"`
	Languages      []struct {
		Key string `json:"key"`
	} `json:"languages"`
}

func (e olEdition) toEdition() Edition {
	out := Edition{
		ID: strings.TrimPrefix(e.Key, "/books/"), Title: e.Title, Pages: e.NumberOfPages,
		Published: e.PublishDate, Format: e.PhysicalFormat, Subtitle: e.Subtitle, Series: strings.Join(e.Series, "; "),
	}
	for _, c := range e.Covers {
		if c > 0 {
			out.Cover = fmt.Sprintf(olCovers, c)
			break
		}
	}
	switch {
	case len(e.ISBN13) > 0:
		out.ISBN = e.ISBN13[0]
	case len(e.ISBN10) > 0:
		out.ISBN = e.ISBN10[0]
	}
	if len(e.Publishers) > 0 {
		out.Publisher = e.Publishers[0]
	}
	if len(e.Languages) > 0 {
		out.Language = strings.TrimPrefix(e.Languages[0].Key, "/languages/")
	}
	return out
}

func (o *OpenLibrary) Editions(ctx context.Context, workID string) ([]Edition, error) {
	if !olWorkID.MatchString(workID) {
		return nil, fmt.Errorf("openlibrary: invalid work id %q", workID)
	}
	var out struct {
		Entries []olEdition `json:"entries"`
	}
	if err := o.get(ctx, "/works/"+workID+"/editions.json", url.Values{"limit": {"100"}}, &out); err != nil {
		return nil, err
	}
	eds := make([]Edition, 0, len(out.Entries))
	for _, e := range out.Entries {
		eds = append(eds, e.toEdition())
	}
	score := func(e Edition) int {
		s := 0
		if e.Cover != "" {
			s += 2
		}
		if e.Pages > 0 {
			s++
		}
		return s
	}
	sort.SliceStable(eds, func(i, j int) bool { return score(eds[i]) > score(eds[j]) })
	return eds, nil
}

func (o *OpenLibrary) Edition(ctx context.Context, editionID string) (*Edition, error) {
	if !olEditionID.MatchString(editionID) {
		return nil, fmt.Errorf("openlibrary: invalid edition id %q", editionID)
	}
	var e olEdition
	if err := o.get(ctx, "/books/"+editionID+".json", nil, &e); err != nil {
		return nil, err
	}
	ed := e.toEdition()
	return &ed, nil
}

func cleanOverview(s string) string {
	for _, marker := range []string{"\r\n----", "\n----", "\r\n---\r\n", "\n---\n", "Also contained in:"} {
		if i := strings.Index(s, marker); i > 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}
