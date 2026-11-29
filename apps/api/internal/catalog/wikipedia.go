package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	wikipediaAPI         = "https://en.wikipedia.org/w/api.php"
	wikidataAPI          = "https://www.wikidata.org/w/api.php"
	wikipediaAttribution = "From Wikipedia (https://en.wikipedia.org), under CC BY-SA, and Wikidata (https://www.wikidata.org)."
)

type Wikipedia struct {
	AppName string
	Client  *http.Client
}

func (w *Wikipedia) Name() string { return "wikipedia" }

func (w *Wikipedia) Supports(kind Kind) bool { return kind == KindMovie || kind == KindGame }

func (w *Wikipedia) http() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (w *Wikipedia) get(ctx context.Context, api string, q url.Values, out any) error {
	q.Set("format", "json")
	q.Set("formatversion", "2")
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", w.AppName)
		res, err := w.http().Do(req)
		if err != nil {
			return fmt.Errorf("wikipedia %s: %w", q.Get("action"), err)
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
		res.Body.Close()
		switch {
		case (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable) && attempt < 2:
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 2 * time.Second):
			}
			continue
		case res.StatusCode != http.StatusOK:
			return fmt.Errorf("wikipedia %s: status %d", q.Get("action"), res.StatusCode)
		}
		return json.Unmarshal(raw, out)
	}
}

var (
	filmSuffix = regexp.MustCompile(`\s*\(([^()]*\s)?film\)$`)
	gameSuffix = regexp.MustCompile(`\s*\(([^()]*\s)?video game\)$`)
	yearIn     = regexp.MustCompile(`\b(1[89]\d\d|20\d\d)\b`)
	wikidataID = regexp.MustCompile(`^Q[1-9]\d*$`)
	emptyParen = regexp.MustCompile(`\s*\(\s*[;,]?\s*\)`)
)

func cleanPageTitle(page string, kind Kind) string {
	if kind == KindGame {
		return gameSuffix.ReplaceAllString(page, "")
	}
	return filmSuffix.ReplaceAllString(page, "")
}

func titleKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (w *Wikipedia) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	tmpl := `Infobox film`
	suffixRe := filmSuffix
	if kind == KindGame {
		tmpl = `Infobox video game`
		suffixRe = gameSuffix
	}
	var out struct {
		Query struct {
			Pages []struct {
				Title       string `json:"title"`
				Index       int    `json:"index"`
				Length      int    `json:"length"`
				Description string `json:"description"`
				Thumbnail   struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
				PageProps struct {
					Item string `json:"wikibase_item"`
				} `json:"pageprops"`
			} `json:"pages"`
		} `json:"query"`
	}
	q := url.Values{
		"action": {"query"}, "generator": {"search"}, "gsrsearch": {query + ` hastemplate:"` + tmpl + `"`}, "gsrlimit": {"20"},
		"prop": {"pageprops|pageimages|description|info"}, "ppprop": {"wikibase_item"},
		"piprop": {"thumbnail"}, "pithumbsize": {"342"}, "pilimit": {"20"}, "pilicense": {"any"},
	}
	if err := w.get(ctx, wikipediaAPI, q, &out); err != nil {
		return nil, err
	}
	pages := out.Query.Pages
	sort.Slice(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	want := titleKey(query)
	sort.SliceStable(pages, func(i, j int) bool {
		ei, ej := titleKey(cleanPageTitle(pages[i].Title, kind)) == want, titleKey(cleanPageTitle(pages[j].Title, kind)) == want
		if ei != ej {
			return ei
		}
		return ei && pages[i].Length > pages[j].Length
	})
	results := make([]Result, 0, len(pages))
	for _, p := range pages {
		if !wikidataID.MatchString(p.PageProps.Item) {
			continue
		}
		r := Result{
			Provider: w.Name(), ID: p.PageProps.Item, Kind: kind,
			Title: cleanPageTitle(p.Title, kind), Overview: p.Description, Image: p.Thumbnail.Source,
		}
		if m := suffixRe.FindString(p.Title); yearIn.MatchString(m) {
			r.Year = yearIn.FindString(m)
		} else {
			r.Year = yearIn.FindString(p.Description)
		}
		results = append(results, r)
	}
	return results, nil
}

type wdEntity struct {
	ID     string `json:"id"`
	Labels map[string]struct {
		Value string `json:"value"`
	} `json:"labels"`
	Claims    map[string][]wdClaim `json:"claims"`
	Sitelinks map[string]struct {
		Title string `json:"title"`
	} `json:"sitelinks"`
}

type wdClaim struct {
	Rank     string `json:"rank"`
	Mainsnak struct {
		Snaktype  string `json:"snaktype"`
		Datavalue struct {
			Value json.RawMessage `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

func (e wdEntity) label() string {
	for _, lang := range []string{"en", "mul"} {
		if l := e.Labels[lang].Value; l != "" {
			return l
		}
	}
	return ""
}

func (e wdEntity) values(prop string) []json.RawMessage {
	var preferred, normal []json.RawMessage
	for _, c := range e.Claims[prop] {
		if c.Mainsnak.Snaktype != "value" || len(c.Mainsnak.Datavalue.Value) == 0 {
			continue
		}
		switch c.Rank {
		case "preferred":
			preferred = append(preferred, c.Mainsnak.Datavalue.Value)
		case "normal":
			normal = append(normal, c.Mainsnak.Datavalue.Value)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return normal
}

var filmClasses = []string{"Q11424", "Q24869", "Q202866", "Q29168811", "Q93204", "Q24862", "Q506240", "Q226730",
	"Q20650540", "Q17123180", "Q229390"}

var gameClasses = []string{"Q7889", "Q7058673", "Q209163", "Q1066707", "Q865493", "Q744038", "Q1140363"}

func (e wdEntity) isFilm() bool {
	for _, c := range e.items("P31") {
		if slices.Contains(filmClasses, c) {
			return true
		}
	}
	return len(e.values("P57")) > 0 && len(e.values("P2047")) > 0
}

func (e wdEntity) isGame() bool {
	for _, c := range e.items("P31") {
		if slices.Contains(gameClasses, c) {
			return true
		}
	}
	return len(e.values("P1733")) > 0 || (len(e.values("P178")) > 0 && len(e.values("P400")) > 0)
}

func (e wdEntity) items(prop string) []string {
	var out []string
	for _, v := range e.values(prop) {
		var it struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(v, &it) == nil && wikidataID.MatchString(it.ID) {
			out = append(out, it.ID)
		}
	}
	return out
}

func (e wdEntity) text(prop string) string {
	for _, v := range e.values(prop) {
		var s string
		if json.Unmarshal(v, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

func (e wdEntity) released() (year int, date string) {
	best := ""
	for _, v := range e.values("P577") {
		var t struct {
			Time      string `json:"time"`
			Precision int    `json:"precision"`
		}
		if json.Unmarshal(v, &t) != nil || !strings.HasPrefix(t.Time, "+") || len(t.Time) < 11 {
			continue
		}
		ymd := t.Time[1:11]
		if t.Precision < 11 {
			ymd = ymd[:4] + "-00-00"
		}
		if best == "" || ymd < best {
			best = ymd
		}
	}
	if best == "" {
		return 0, ""
	}
	year, _ = strconv.Atoi(best[:4])
	if strings.HasSuffix(best, "-00") {
		return year, ""
	}
	return year, best
}

func (e wdEntity) minutes() int {
	for _, v := range e.values("P2047") {
		var q struct {
			Amount string `json:"amount"`
			Unit   string `json:"unit"`
		}
		if json.Unmarshal(v, &q) != nil {
			continue
		}
		n, err := strconv.ParseFloat(strings.TrimPrefix(q.Amount, "+"), 64)
		if err != nil || n <= 0 {
			continue
		}
		switch strings.TrimPrefix(q.Unit, "http://www.wikidata.org/entity/") {
		case "Q7727":
		case "Q11574":
			n /= 60
		case "Q25235":
			n *= 60
		default:
			continue
		}
		return int(math.Round(n))
	}
	return 0
}

func (w *Wikipedia) entities(ctx context.Context, ids []string, props string) (map[string]wdEntity, error) {
	var out struct {
		Entities map[string]wdEntity `json:"entities"`
	}
	q := url.Values{"action": {"wbgetentities"}, "ids": {strings.Join(ids, "|")}, "props": {props}, "languages": {"en|mul"}}
	if err := w.get(ctx, wikidataAPI, q, &out); err != nil {
		return nil, err
	}
	return out.Entities, nil
}

func (w *Wikipedia) labels(ctx context.Context, ids []string, limit int) []string {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}
	ents, err := w.entities(ctx, ids, "labels")
	if err != nil {
		return nil
	}
	var out []string
	for _, id := range ids {
		if l := strings.TrimSpace(ents[id].label()); l != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

func (w *Wikipedia) genres(ctx context.Context, ids []string, suffix string) []string {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 12 {
		ids = ids[:12]
	}
	ents, err := w.entities(ctx, ids, "labels")
	if err != nil {
		return nil
	}
	var out []string
	for _, id := range ids {
		g := strings.TrimSuffix(ents[id].label(), suffix)
		if g == "" || strings.Contains(g, strings.TrimSpace(suffix)) {
			continue
		}
		r, n := utf8.DecodeRuneInString(g)
		g = string(unicode.ToUpper(r)) + g[n:]
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
		if len(out) == 5 {
			break
		}
	}
	return out
}

func opening(extract string) string {
	var out []string
	n := 0
	for _, p := range strings.Split(extract, "\n") {
		p = strings.TrimSpace(emptyParen.ReplaceAllString(p, ""))
		if p == "" {
			continue
		}
		out = append(out, p)
		if n += len(p); n >= 250 {
			break
		}
	}
	return strings.Join(out, "\n\n")
}

func (w *Wikipedia) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if !wikidataID.MatchString(id) {
		return nil, fmt.Errorf("wikipedia: invalid id %q", id)
	}
	ents, err := w.entities(ctx, []string{id}, "labels|claims|sitelinks")
	if err != nil {
		return nil, err
	}
	e, ok := ents[id]
	if !ok && len(ents) == 1 {
		for _, only := range ents {
			e, ok = only, true
		}
	}
	if !ok || (len(e.Claims) == 0 && len(e.Sitelinks) == 0) {
		return nil, fmt.Errorf("wikipedia: %s not found", id)
	}
	switch kind {
	case KindGame:
		if !e.isGame() {
			return nil, fmt.Errorf("wikipedia: %s is not a video game", id)
		}
	default:
		kind = KindMovie
		if !e.isFilm() {
			return nil, fmt.Errorf("wikipedia: %s is not a film", id)
		}
	}
	t := &Title{
		Provider: w.Name(), ID: id, Kind: kind, Title: e.label(),
		Attribution: wikipediaAttribution, Extra: map[string]any{},
	}
	t.Year, t.Released = e.released()
	if series := e.items("P179"); len(series) > 0 {
		if names := w.labels(ctx, series[:1], 1); len(names) > 0 {
			t.Extra["series"] = names[0]
			t.Extra["series_id"] = series[0]
		}
	}
	if kind == KindMovie {
		t.Runtime = e.minutes()
		t.IMDbID = e.text("P345")
		t.Genres = w.genres(ctx, e.items("P136"), " film")
	} else {
		t.Genres = w.genres(ctx, e.items("P136"), " game")
		if devs := w.labels(ctx, e.items("P178"), 4); len(devs) > 0 {
			t.Authors = devs
			t.Extra["developers"] = devs
		}
		if pubs := w.labels(ctx, e.items("P123"), 4); len(pubs) > 0 {
			t.Extra["publishers"] = pubs
		}
		if plats := w.labels(ctx, e.items("P400"), 8); len(plats) > 0 {
			t.Extra["platforms"] = plats
		}
		if steamID := e.text("P1733"); steamID != "" {
			t.Extra["steam_app_id"] = steamID
		}
	}
	if page := e.Sitelinks["enwiki"].Title; page != "" {
		var out struct {
			Query struct {
				Pages []struct {
					Extract   string `json:"extract"`
					FullURL   string `json:"fullurl"`
					Thumbnail struct {
						Source string `json:"source"`
					} `json:"thumbnail"`
				} `json:"pages"`
			} `json:"query"`
		}
		q := url.Values{
			"action": {"query"}, "titles": {page}, "redirects": {"1"}, "prop": {"extracts|pageimages|info"},
			"exintro": {"1"}, "explaintext": {"1"}, "piprop": {"thumbnail"}, "pithumbsize": {"780"}, "pilicense": {"any"},
			"inprop": {"url"},
		}
		if err := w.get(ctx, wikipediaAPI, q, &out); err != nil {
			return nil, err
		}
		if len(out.Query.Pages) > 0 {
			p := out.Query.Pages[0]
			t.Overview, t.Poster = opening(p.Extract), p.Thumbnail.Source
			if p.FullURL != "" {
				t.Extra["wikipedia"] = p.FullURL
			}
		}
		if t.Title == "" {
			t.Title = cleanPageTitle(page, kind)
		}
	}
	if t.Poster == "" && kind == KindGame {
		if steamID, ok := t.Extra["steam_app_id"].(string); ok && steamID != "" {
			t.Poster = fmt.Sprintf("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%s/library_600x900_2x.jpg", steamID)
		}
	}
	if t.Title == "" {
		return nil, fmt.Errorf("wikipedia: %s has no title", id)
	}
	return t, nil
}
