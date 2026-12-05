package catalog

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	steamPoster = "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%s/library_600x900_2x.jpg"
	steamHeader = "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%s/header.jpg"
)

func (w *Wikipedia) steamArt(ctx context.Context, steamID string) string {
	poster := fmt.Sprintf(steamPoster, steamID)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, poster, nil)
	if err != nil {
		return poster
	}
	req.Header.Set("User-Agent", w.AppName)
	client := w.Client
	if client == nil {
		client = &http.Client{Timeout: defaultClient}
	}
	res, err := client.Do(req)
	if err != nil {
		return poster
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusForbidden {
		return fmt.Sprintf(steamHeader, steamID)
	}
	return poster
}

type wdGame struct {
	Result
	names []string
	links int
	addOn bool
}

func (w *Wikipedia) searchGames(ctx context.Context, query string) ([]Result, error) {
	var found []string
	var articles []Result
	var foundErr, articlesErr error
	var wg sync.WaitGroup
	wg.Go(func() { found, foundErr = w.searchWikidataGames(ctx, query) })
	wg.Go(func() { articles, articlesErr = w.searchArticles(ctx, query, KindGame, 10) })
	wg.Wait()
	if foundErr != nil && articlesErr != nil {
		return nil, foundErr
	}
	ids := slices.Clone(found)
	images := map[string]string{}
	for i, r := range articles {
		if i < 6 && !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
		images[r.ID] = r.Image
	}
	games := map[string]wdGame{}
	var missing []string
	for _, id := range ids {
		if g, ok := w.games.get(id); ok {
			games[id] = g
		} else {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		fetched, err := w.gameEntities(ctx, missing, images)
		if err != nil && len(games) == 0 {
			if articlesErr != nil {
				return nil, err
			}
			return articles, nil
		}
		for id, g := range fetched {
			games[id] = g
			w.games.put(id, g)
		}
	}

	want := looseKey(query)
	var list []wdGame
	for _, id := range ids {
		if g, ok := games[id]; ok {
			list = append(list, g)
		}
	}
	tier := func(g wdGame) int {
		switch {
		case slices.Contains(g.names, want):
			return 0
		case g.addOn:
			return 2
		}
		return 1
	}
	slices.SortStableFunc(list, func(a, b wdGame) int {
		ta, tb := tier(a), tier(b)
		if ta == 0 && tb == 0 {
			return b.links - a.links
		}
		return ta - tb
	})
	results := make([]Result, len(list))
	for i, g := range list {
		results[i] = g.Result
	}
	return results, nil
}

func (w *Wikipedia) gameEntities(ctx context.Context, ids []string, images map[string]string) (map[string]wdGame, error) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	got := map[string]wdEntity{}
	var errs []error
	for chunk := range slices.Chunk(ids, 6) {
		wg.Go(func() {
			ents, err := w.entities(ctx, chunk, "labels|aliases|descriptions|claims|sitelinks")
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
			}
			maps.Copy(got, ents)
		})
	}
	wg.Wait()
	if len(got) == 0 && len(errs) > 0 {
		return nil, errs[0]
	}
	var ents []wdEntity
	var pages []string
	for _, id := range ids {
		e, ok := got[id]
		if !ok || e.title(KindGame) == "" {
			continue
		}
		ents = append(ents, e)
		if page := e.Sitelinks["enwiki"].Title; page != "" && images[id] == "" {
			pages = append(pages, page)
		}
	}
	var thumbs map[string]string
	var series map[string]*Series
	wg.Go(func() { thumbs = w.thumbnails(ctx, pages) })
	wg.Go(func() { series = w.series(ctx, ents) })
	wg.Wait()

	out := map[string]wdGame{}
	for _, e := range ents {
		g := wdGame{links: len(e.Sitelinks)}
		g.Result = Result{Provider: w.Name(), ID: e.ID, Kind: KindGame, Title: e.title(KindGame), Overview: e.description(),
			Image: firstNonEmpty(images[e.ID], thumbs[e.Sitelinks["enwiki"].Title]), Series: series[e.ID]}
		if g.Image == "" {
			if steamID := e.text("P1733"); steamID != "" {
				g.Image = fmt.Sprintf(steamPoster, steamID)
			}
		}
		if year, _ := e.released(); year > 0 {
			g.Year = strconv.Itoa(year)
		}
		for _, n := range e.names(KindGame) {
			if k := looseKey(n); k != "" && !slices.Contains(g.names, k) {
				g.names = append(g.names, k)
			}
		}
		kinds := e.items("P31")
		g.addOn = !slices.Contains(kinds, "Q7889") &&
			slices.ContainsFunc(kinds, func(c string) bool { return slices.Contains(gameAddOnClasses, c) })
		out[e.ID] = g
	}
	return out, nil
}

func (w *Wikipedia) searchWikidataGames(ctx context.Context, query string) ([]string, error) {
	filter := make([]string, len(gameSearchClasses))
	for i, c := range gameSearchClasses {
		filter[i] = "P31=" + c
	}
	var found struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	q := url.Values{
		"action": {"query"}, "list": {"search"}, "srsearch": {query + " haswbstatement:" + strings.Join(filter, "|")},
		"srnamespace": {"0"}, "srlimit": {"20"}, "srprop": {""},
	}
	if err := w.get(ctx, wikidataAPI, q, &found); err != nil {
		return nil, err
	}
	var out []string
	for _, s := range found.Query.Search {
		if wikidataID.MatchString(s.Title) && !slices.Contains(out, s.Title) {
			out = append(out, s.Title)
		}
	}
	return out, nil
}

func (w *Wikipedia) thumbnails(ctx context.Context, pages []string) map[string]string {
	out := map[string]string{}
	if len(pages) == 0 {
		return out
	}
	var got struct {
		Query struct {
			Normalized []struct{ From, To string } `json:"normalized"`
			Redirects  []struct{ From, To string } `json:"redirects"`
			Pages      []struct {
				Title     string `json:"title"`
				Thumbnail struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			} `json:"pages"`
		} `json:"query"`
	}
	q := url.Values{
		"action": {"query"}, "titles": {strings.Join(pages, "|")}, "redirects": {"1"}, "prop": {"pageimages"},
		"piprop": {"thumbnail"}, "pithumbsize": {"342"}, "pilimit": {"50"}, "pilicense": {"any"},
	}
	if err := w.get(ctx, wikipediaAPI, q, &got); err != nil {
		return out
	}
	moved := map[string]string{}
	for _, m := range append(got.Query.Normalized, got.Query.Redirects...) {
		moved[m.From] = m.To
	}
	byTitle := map[string]string{}
	for _, p := range got.Query.Pages {
		byTitle[p.Title] = p.Thumbnail.Source
	}
	for _, page := range pages {
		t := page
		for range 3 {
			if to, ok := moved[t]; ok {
				t = to
			}
		}
		if src := byTitle[t]; src != "" {
			out[page] = src
		}
	}
	return out
}
