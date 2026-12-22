package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	olBase         = "https://openlibrary.org"
	olCovers       = "https://covers.openlibrary.org/b/id/%d-L.jpg"
	olAttribution  = "Book data from Open Library (https://openlibrary.org), a project of the Internet Archive."
	olSearchFields = "key,title,subtitle,edition_count,author_name,author_key,first_publish_year,publish_year,cover_i," +
		"series_key,series_name,series_position,editions,editions.key,editions.title,editions.subtitle,editions.cover_i,editions.isbn,editions.language"
	olFetchFields = olSearchFields + ",number_of_pages_median,isbn,subject"
	olCheckBefore = 1950
	olYearGap     = 25
	olBirthWait   = 1500 * time.Millisecond
)

var (
	olWorkID   = regexp.MustCompile(`^OL\d+W$`)
	olAuthorID = regexp.MustCompile(`^OL\d+A$`)
	olBirth    = regexp.MustCompile(`\b(\d{3,4})\b`)
	olNotBirth = regexp.MustCompile(`(?i)\b(b\.?\s?c\.?|bce|fl|active|century|cent)\b`)
)

type OpenLibrary struct {
	source

	picks  kept[olPick]
	births kept[int]
}

type olPick struct {
	Title, Subtitle, Cover, ISBN string
}

func (o *OpenLibrary) Name() string { return "openlibrary" }

func (o *OpenLibrary) Supports(kind Kind) bool { return kind == KindBook }

func (o *OpenLibrary) get(ctx context.Context, path string, query url.Values, out any) error {
	u := olBase + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	raw, err := fetchBody(ctx, o.client, u, http.Header{"User-Agent": {o.appName}, "Accept": {"application/json"}}, 8<<20)
	if err != nil {
		return fmt.Errorf("openlibrary %s: %w", path, err)
	}
	return json.Unmarshal(raw, out)
}

type olDoc struct {
	Key              string   `json:"key"`
	Title            string   `json:"title"`
	Subtitle         string   `json:"subtitle"`
	EditionCount     int      `json:"edition_count"`
	AuthorName       []string `json:"author_name"`
	AuthorKey        []string `json:"author_key"`
	FirstPublishYear int      `json:"first_publish_year"`
	PublishYear      []int    `json:"publish_year"`
	CoverID          int      `json:"cover_i"`
	Pages            int      `json:"number_of_pages_median"`
	ISBN             []string `json:"isbn"`
	Subject          []string `json:"subject"`
	SeriesKey        []string `json:"series_key"`
	SeriesName       []string `json:"series_name"`
	SeriesPosition   []string `json:"series_position"`
	Editions         struct {
		Docs []olEditionDoc `json:"docs"`
	} `json:"editions"`
}

type olEditionDoc struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	CoverID  int      `json:"cover_i"`
	ISBN     []string `json:"isbn"`
	Language []string `json:"language"`
}

func (d olDoc) workID() string { return strings.TrimPrefix(d.Key, "/works/") }

func (d olDoc) cover() string { return olCover(d.CoverID) }

func olCover(id int) string {
	if id > 0 {
		return fmt.Sprintf(olCovers, id)
	}
	return ""
}

func (d olDoc) series() *Series {
	if len(d.SeriesName) == 0 || strings.TrimSpace(d.SeriesName[0]) == "" {
		return nil
	}
	s := &Series{Name: strings.TrimSpace(d.SeriesName[0])}
	if len(d.SeriesPosition) > 0 {
		s.Position = strings.TrimSpace(d.SeriesPosition[0])
	}
	if len(d.SeriesKey) > 0 {
		s.ID = strings.TrimPrefix(d.SeriesKey[0], "/series/")
	}
	return s
}

func (d olDoc) pick(query []string, shownBefore func(title string, authors []string) bool) olPick {
	p := olPick{Title: d.Title, Subtitle: d.Subtitle, Cover: d.cover()}
	if len(d.Editions.Docs) == 0 {
		return p
	}
	e := d.Editions.Docs[0]
	title := e.Title
	if parts := strings.Split(title, " / "); len(parts) == 2 {
		switch a, b := coverage(query, parts[0]), coverage(query, parts[1]); {
		case a > b:
			title = parts[0]
		case b > a:
			title = parts[1]
		}
	}
	work, ed := wordKey(d.Title), wordKey(title)
	if ed == "" || (work != "" && strings.Contains(" "+ed+" ", " "+work+" ")) ||
		(e.Subtitle != "" && wordKey(e.Subtitle) == work) || shownBefore(ed, d.AuthorKey) {
		return p
	}
	edMatch, workMatch := coverage(query, title+" "+e.Subtitle), coverage(query, d.Title+" "+d.Subtitle)
	if edMatch < workMatch || coverage(query, title) < coverage(query, d.Title) ||
		(edMatch == workMatch && !slices.Contains(e.Language, "eng")) {
		return p
	}
	p = olPick{Title: strings.TrimSpace(title), Subtitle: e.Subtitle, Cover: firstNonEmpty(olCover(e.CoverID), p.Cover)}
	if len(e.ISBN) > 0 {
		p.ISBN = preferISBN13(e.ISBN)
	}
	return p
}

func (d olDoc) doubtfulYear() bool {
	if d.FirstPublishYear <= 0 || d.FirstPublishYear >= olCheckBefore {
		return false
	}
	next := 0
	for _, y := range d.PublishYear {
		if y > d.FirstPublishYear && (next == 0 || y < next) {
			next = y
		}
	}
	return next == 0 || next-d.FirstPublishYear > olYearGap
}

func (d olDoc) bornBy(births map[string]int) int {
	earliest := 0
	for _, k := range d.AuthorKey {
		b := births[k]
		if b == 0 {
			return 0
		}
		if earliest == 0 || b < earliest {
			earliest = b
		}
	}
	return earliest
}

func (d olDoc) year(births map[string]int) int {
	floor, ceiling := 1, time.Now().Year()+1
	if born := d.bornBy(births); born > 0 {
		floor = born + 10
	}
	if d.FirstPublishYear >= floor && d.FirstPublishYear <= ceiling {
		return d.FirstPublishYear
	}
	best := 0
	for _, y := range d.PublishYear {
		if y >= floor && y <= ceiling && (best == 0 || y < best) {
			best = y
		}
	}
	return best
}

func birthYear(s string) int {
	if olNotBirth.MatchString(s) {
		return 0
	}
	m := olBirth.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	y, _ := strconv.Atoi(m[1])
	return y
}

func (o *OpenLibrary) authorBirths(ctx context.Context, docs []olDoc) map[string]int {
	known := map[string]int{}
	var missing []string
	for _, d := range docs {
		if !d.doubtfulYear() || len(d.AuthorKey) > 6 {
			continue
		}
		for _, k := range d.AuthorKey {
			if _, done := known[k]; done || slices.Contains(missing, k) || !olAuthorID.MatchString(k) {
				continue
			}
			if b, ok := o.births.get(k); ok {
				known[k] = b
			} else {
				missing = append(missing, k)
			}
		}
	}
	if len(missing) == 0 {
		return known
	}
	if len(missing) > 50 {
		missing = missing[:50]
	}
	terms := make([]string, len(missing))
	for i, k := range missing {
		terms[i] = "/authors/" + k
	}
	var out struct {
		Docs []struct {
			Key       string `json:"key"`
			BirthDate string `json:"birth_date"`
		} `json:"docs"`
	}
	wait, cancel := context.WithTimeout(ctx, olBirthWait)
	defer cancel()
	q := url.Values{"q": {"key:(" + strings.Join(terms, " OR ") + ")"}, "fields": {"key,birth_date"},
		"limit": {strconv.Itoa(len(missing))}}
	if err := o.get(wait, "/search/authors.json", q, &out); err != nil {
		return known
	}
	for _, k := range missing {
		known[k] = 0
	}
	for _, a := range out.Docs {
		if k := strings.TrimPrefix(a.Key, "/authors/"); slices.Contains(missing, k) {
			known[k] = birthYear(a.BirthDate)
		}
	}
	for _, k := range missing {
		o.births.put(k, known[k])
	}
	return known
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
	q := url.Values{"q": {query}, "fields": {olSearchFields}, "limit": {"20"}}
	if err := o.get(ctx, "/search.json", q, &out); err != nil {
		return nil, err
	}
	docs := slices.DeleteFunc(out.Docs, func(d olDoc) bool { return !olWorkID.MatchString(d.workID()) })
	births := o.authorBirths(ctx, docs)
	words := queryWords(query)
	type shown struct {
		title   string
		authors []string
	}
	var before []shown
	shownBefore := func(title string, authors []string) bool {
		for _, s := range before {
			if s.title == title && slices.ContainsFunc(authors, func(a string) bool { return slices.Contains(s.authors, a) }) {
				return true
			}
		}
		return false
	}
	list := make([]candidate, 0, len(docs))
	for _, d := range docs {
		p := d.pick(words, shownBefore)
		o.picks.put(d.workID(), p)
		before = append(before, shown{wordKey(p.Title), d.AuthorKey})
		r := Result{Provider: o.Name(), ID: d.workID(), Kind: KindBook, Title: p.Title, Image: p.Cover,
			Byline: byline(d.AuthorName), Subtitle: p.Subtitle, Editions: d.EditionCount, Series: d.series()}
		if y := d.year(births); y > 0 {
			r.Year = strconv.Itoa(y)
		}
		set := looksLikeSet(p.Title, p.Subtitle, d.Title, d.Subtitle)
		if s := r.Series; s != nil && rangePosition.MatchString(s.Position) {
			set = true
		}
		list = append(list, candidate{Result: r, set: set,
			match: max(coverage(words, p.Title+" "+p.Subtitle), coverage(words, d.Title+" "+d.Subtitle))})
	}
	return setsAfterBooks(list), nil
}

func (o *OpenLibrary) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if !olWorkID.MatchString(id) {
		return nil, domain.Invalid("provider_id", "%q is not an Open Library work id", id)
	}

	var found struct {
		Docs []olDoc `json:"docs"`
	}
	q := url.Values{"q": {`key:"/works/` + id + `"`}, "fields": {olFetchFields}, "limit": {"1"}}
	if err := o.get(ctx, "/search.json", q, &found); err != nil {
		return nil, err
	}
	if len(found.Docs) == 0 {
		return nil, domain.Invalid("provider_id", "Open Library has no work %s", id)
	}
	d := found.Docs[0]

	var work struct {
		Description json.RawMessage `json:"description"`
	}
	var births map[string]int
	var wg sync.WaitGroup
	wg.Go(func() { births = o.authorBirths(ctx, []olDoc{d}) })
	_ = o.get(ctx, "/works/"+id+".json", nil, &work)
	wg.Wait()

	t := &Title{
		Provider: o.Name(), ID: id, Kind: KindBook, Title: d.Title, Year: d.year(births),
		Overview: cleanOverview(olText(work.Description)), Poster: d.cover(), Authors: d.AuthorName, Pages: d.Pages,
		Genres: cleanSubjects(d.Subject), Attribution: olAttribution, Series: d.series(), Extra: map[string]any{},
	}
	if len(d.ISBN) > 0 {
		t.ISBN = preferISBN13(d.ISBN)
	}
	p, ok := o.picks.get(id)
	if !ok {
		p = d.pick(nil, func(string, []string) bool { return false })
	}
	t.Title = p.Title
	t.Poster = firstNonEmpty(p.Cover, t.Poster)
	t.ISBN = firstNonEmpty(p.ISBN, t.ISBN)
	t.Series.addTo(t.Extra)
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
		if s == "" || utf8.RuneCountInString(s) > 30 || strings.ContainsAny(s, ":=,()") || olNoise(lower) {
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
		first, size := utf8.DecodeRuneInString(s)
		out = append(out, string(unicode.ToUpper(first))+s[size:])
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
		return nil, domain.Invalid("provider_id", "%q is not an Open Library work id", workID)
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
		return nil, domain.Invalid("edition_id", "%q is not an Open Library edition id", editionID)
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
