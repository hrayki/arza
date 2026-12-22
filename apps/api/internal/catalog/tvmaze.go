package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	tvmazeBase        = "https://api.tvmaze.com"
	tvmazeAttribution = "TV data from TVmaze (https://www.tvmaze.com), CC BY-SA."
)

// TVmaze needs no key and licenses its data under CC BY-SA, so every server can use it as it is.
type TVmaze struct {
	source
}

func (t *TVmaze) Name() string { return "tvmaze" }

func (t *TVmaze) Supports(kind Kind) bool { return kind == KindShow }

func (t *TVmaze) get(ctx context.Context, path string, query url.Values, out any) error {
	u := tvmazeBase + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	raw, err := fetchBody(ctx, t.client, u, http.Header{"Accept": {"application/json"}, "User-Agent": {t.appName}}, 32<<20)
	switch {
	case errors.Is(err, statusError(http.StatusNotFound)):
		return fmt.Errorf("tvmaze %s: not found", path)
	case err != nil:
		return fmt.Errorf("tvmaze %s: %w", path, err)
	}
	return json.Unmarshal(raw, out)
}

type tvmazeShow struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	Genres         []string `json:"genres"`
	Status         string   `json:"status"`
	Runtime        int      `json:"runtime"`
	AverageRuntime int      `json:"averageRuntime"`
	Premiered      string   `json:"premiered"`
	Summary        string   `json:"summary"`
	Image          *struct {
		Medium   string `json:"medium"`
		Original string `json:"original"`
	} `json:"image"`
	Network *struct {
		Name string `json:"name"`
	} `json:"network"`
	WebChannel *struct {
		Name string `json:"name"`
	} `json:"webChannel"`
	Externals struct {
		IMDb string `json:"imdb"`
	} `json:"externals"`
	Embedded struct {
		Episodes []struct {
			ID      int    `json:"id"`
			Name    string `json:"name"`
			Season  int    `json:"season"`
			Number  *int   `json:"number"`
			Airdate string `json:"airdate"`
			Runtime int    `json:"runtime"`
			Summary string `json:"summary"`
			Image   *struct {
				Medium   string `json:"medium"`
				Original string `json:"original"`
			} `json:"image"`
		} `json:"episodes"`
	} `json:"_embedded"`
}

func (s *tvmazeShow) poster() string {
	if s.Image == nil {
		return ""
	}
	return firstNonEmpty(s.Image.Original, s.Image.Medium)
}

func (t *TVmaze) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	var hits []struct {
		Show tvmazeShow `json:"show"`
	}
	if err := t.get(ctx, "/search/shows", url.Values{"q": {query}}, &hits); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(hits))
	for _, h := range hits {
		s := h.Show
		r := Result{Provider: t.Name(), ID: strconv.Itoa(s.ID), Kind: KindShow, Title: s.Name,
			Overview: truncate(plainText(s.Summary), 400), Image: s.poster()}
		if len(s.Premiered) >= 4 {
			r.Year = s.Premiered[:4]
		}
		if s.Image != nil {
			r.Image = firstNonEmpty(s.Image.Medium, s.Image.Original)
		}
		out = append(out, r)
	}
	return out, nil
}

func (t *TVmaze) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if _, err := strconv.Atoi(id); err != nil {
		return nil, domain.Invalid("provider_id", "%q is not a TVmaze id", id)
	}
	var s tvmazeShow
	if err := t.get(ctx, "/shows/"+id, url.Values{"embed": {"episodes"}}, &s); err != nil {
		return nil, err
	}
	title := &Title{Provider: t.Name(), ID: id, Kind: KindShow, Title: s.Name, Overview: plainText(s.Summary),
		Poster: s.poster(), Genres: s.Genres, AirStatus: s.Status, Released: s.Premiered, IMDbID: s.Externals.IMDb,
		Runtime: s.AverageRuntime, Attribution: tvmazeAttribution}
	if title.Runtime == 0 {
		title.Runtime = s.Runtime
	}
	if len(s.Premiered) >= 4 {
		title.Year, _ = strconv.Atoi(s.Premiered[:4])
	}
	switch {
	case s.Network != nil:
		title.Network = s.Network.Name
	case s.WebChannel != nil:
		title.Network = s.WebChannel.Name
	}
	for _, e := range s.Embedded.Episodes {
		if e.Number == nil {
			continue
		}
		ep := Episode{ID: strconv.Itoa(e.ID), Season: e.Season, Number: *e.Number, Title: e.Name,
			Overview: plainText(e.Summary), Aired: e.Airdate, Runtime: e.Runtime}
		if e.Image != nil {
			ep.Image = firstNonEmpty(e.Image.Original, e.Image.Medium)
		}
		title.Episodes = append(title.Episodes, ep)
	}
	return title, nil
}

var tags = regexp.MustCompile(`<[^>]*>`)

// plainText turns TVmaze's HTML summaries into plain text.
func plainText(s string) string {
	s = strings.NewReplacer("</p>", "\n\n", "<br>", "\n", "<br/>", "\n", "<br />", "\n").Replace(s)
	return strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(s, "")))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
