package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hrayki/arza/apps/api/internal/netguard"
)

const (
	appleSearch           = "https://itunes.apple.com/search"
	appleLookup           = "https://itunes.apple.com/lookup"
	applePodcastsCredit   = "Found with Apple Podcasts (https://podcasts.apple.com); details from the show's own feed."
	appleCallsPerMinute   = 18
	appleSearchesKeptFor  = 10 * time.Minute
	appleSearchesKeptMost = 200
)

var ErrAppleBusy = errors.New("apple podcasts: too many searches this minute; try again in a minute")

// ApplePodcasts finds podcasts in Apple's directory, which needs no key, and reads the rest from each show's own feed.
// Apple allows about 20 calls a minute from one address and blocks it for a while past that, so the server counts its
// calls and keeps recent searches.
type ApplePodcasts struct {
	AppName string
	Client  *http.Client

	mu       sync.Mutex
	calls    []time.Time
	searches map[string]appleSearchKept
}

type appleSearchKept struct {
	results []Result
	at      time.Time
}

var appleID = regexp.MustCompile(`^[1-9]\d{0,14}$`)

func (a *ApplePodcasts) Name() string { return "applepodcasts" }

func (a *ApplePodcasts) Supports(kind Kind) bool { return kind == KindPodcast }

// client is netguard's: a feed's address is anyone's to choose.
func (a *ApplePodcasts) client() *http.Client {
	if a.Client != nil {
		return a.Client
	}
	return netguard.Client(30 * time.Second)
}

func (a *ApplePodcasts) take() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	kept := a.calls[:0]
	for _, t := range a.calls {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	a.calls = kept
	if len(a.calls) >= appleCallsPerMinute {
		return false
	}
	a.calls = append(a.calls, now)
	return true
}

type appleShow struct {
	CollectionID   int64    `json:"collectionId"`
	CollectionName string   `json:"collectionName"`
	ArtistName     string   `json:"artistName"`
	FeedURL        string   `json:"feedUrl"`
	Artwork600     string   `json:"artworkUrl600"`
	Artwork100     string   `json:"artworkUrl100"`
	ReleaseDate    string   `json:"releaseDate"`
	TrackCount     int      `json:"trackCount"`
	Genres         []string `json:"genres"`
	Kind           string   `json:"kind"`
	ViewURL        string   `json:"collectionViewUrl"`
}

func (s appleShow) art() string { return firstNonEmpty(s.Artwork600, s.Artwork100) }

func (s appleShow) genres() []string {
	var out []string
	for _, g := range s.Genres {
		if g != "Podcasts" && len(out) < 5 {
			out = append(out, g)
		}
	}
	return out
}

func (a *ApplePodcasts) get(ctx context.Context, endpoint string, q url.Values) ([]appleShow, error) {
	if !a.take() {
		return nil, ErrAppleBusy
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", a.AppName)
	res, err := a.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("apple podcasts: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		return nil, ErrAppleBusy
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("apple podcasts: status %d", res.StatusCode)
	}
	var out struct {
		Results []appleShow `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("apple podcasts: %w", err)
	}
	shows := out.Results[:0]
	for _, s := range out.Results {
		if s.CollectionID > 0 && s.Kind == "podcast" {
			shows = append(shows, s)
		}
	}
	return shows, nil
}

func (a *ApplePodcasts) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	key := strings.ToLower(strings.Join(strings.Fields(query), " "))
	a.mu.Lock()
	if k, ok := a.searches[key]; ok && time.Since(k.at) < appleSearchesKeptFor {
		a.mu.Unlock()
		return k.results, nil
	}
	a.mu.Unlock()
	shows, err := a.get(ctx, appleSearch, url.Values{"media": {"podcast"}, "entity": {"podcast"}, "term": {query}, "limit": {"20"}})
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(shows))
	for _, s := range shows {
		r := Result{Provider: a.Name(), ID: strconv.FormatInt(s.CollectionID, 10), Kind: KindPodcast,
			Title: strings.TrimSpace(s.CollectionName), Image: s.art(), Byline: s.ArtistName}
		if s.TrackCount > 0 {
			r.Subtitle = fmt.Sprintf("%d episodes", s.TrackCount)
		}
		if len(s.ReleaseDate) >= 4 {
			r.Year = s.ReleaseDate[:4]
		}
		results = append(results, r)
	}
	a.mu.Lock()
	if a.searches == nil || len(a.searches) >= appleSearchesKeptMost {
		a.searches = map[string]appleSearchKept{}
	}
	a.searches[key] = appleSearchKept{results: results, at: time.Now()}
	a.mu.Unlock()
	return results, nil
}

func (a *ApplePodcasts) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if !appleID.MatchString(id) {
		return nil, fmt.Errorf("apple podcasts: invalid id %q", id)
	}
	shows, err := a.get(ctx, appleLookup, url.Values{"id": {id}, "entity": {"podcast"}})
	if err != nil {
		return nil, err
	}
	var s *appleShow
	for i := range shows {
		if strconv.FormatInt(shows[i].CollectionID, 10) == id {
			s = &shows[i]
		}
	}
	if s == nil {
		return nil, fmt.Errorf("apple podcasts: %s not found", id)
	}
	t := &Title{Provider: a.Name(), ID: id, Kind: KindPodcast, Title: strings.TrimSpace(s.CollectionName),
		Poster: s.art(), Genres: s.genres(), Attribution: applePodcastsCredit,
		Extra: map[string]any{"feed_url": s.FeedURL, "apple_url": s.ViewURL}}
	if s.ArtistName != "" {
		t.Authors = []string{s.ArtistName}
	}
	if s.TrackCount > 0 {
		t.Extra["episode_count"] = s.TrackCount
	}
	if len(s.ReleaseDate) >= 10 {
		t.Extra["latest_episode"] = s.ReleaseDate[:10]
	}
	if s.FeedURL == "" {
		return t, nil
	}
	f, err := a.readFeed(ctx, s.FeedURL)
	if err != nil {
		return t, nil
	}
	t.Overview = tidyText(plainText(firstNonEmpty(f.Description, f.Summary)))
	t.Episodes = f.episodes()
	if f.Language != "" {
		t.Extra["language"] = strings.ToLower(f.Language)
	}
	if f.Link != "" {
		t.Extra["website"] = f.Link
	}
	if t.Poster == "" {
		t.Poster = f.Image
	}
	if len(t.Genres) == 0 {
		t.Genres = f.Categories
	}
	if len(t.Authors) == 0 && f.Author != "" {
		t.Authors = []string{f.Author}
	}
	if !f.Newest.IsZero() {
		t.Extra["latest_episode"] = f.Newest.UTC().Format("2006-01-02")
	}
	// Some feeds keep only their latest episodes (The Daily's, its last 71 of thousands): then the oldest one isn't
	// when the show began, and Apple's count is the right one. Apple's count runs a little over a whole feed's.
	if f.Complete && f.Episodes*10 >= s.TrackCount*9 {
		t.Extra["episode_count"] = f.Episodes
		if !f.Oldest.IsZero() {
			t.Year, t.Released = f.Oldest.UTC().Year(), f.Oldest.UTC().Format("2006-01-02")
		}
	}
	return t, nil
}

func (a *ApplePodcasts) FeedEpisodes(ctx context.Context, feed string) ([]Episode, error) {
	f, err := a.readFeed(ctx, feed)
	if err != nil {
		return nil, err
	}
	return f.episodes(), nil
}

func (a *ApplePodcasts) readFeed(ctx context.Context, feed string) (*feedInfo, error) {
	u, err := url.Parse(feed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("feed: not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", a.AppName)
	res, err := a.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed: status %d", res.StatusCode)
	}
	return parseFeed(io.LimitReader(res.Body, 64<<20))
}
