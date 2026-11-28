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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mbBase        = "https://musicbrainz.org/ws/2"
	caaBase       = "https://coverartarchive.org"
	mbAttribution = "Music data from MusicBrainz (https://musicbrainz.org), cover art from the Cover Art Archive."
)

var mbID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type MusicBrainz struct {
	AppName      string
	ContactEmail string
	Client       *http.Client
	mu           sync.Mutex
	last         time.Time
}

func (m *MusicBrainz) Name() string { return "musicbrainz" }

func (m *MusicBrainz) Supports(kind Kind) bool { return kind == KindAlbum }

func (m *MusicBrainz) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// get asks MusicBrainz, about once a second as it asks, trying again a little later when it's busy (503).
func (m *MusicBrainz) get(ctx context.Context, path string, q url.Values, out any) error {
	var err error
	for try := 0; try < 3; try++ {
		if try > 0 {
			select {
			case <-time.After(time.Duration(try*2) * time.Second):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if err = m.getOnce(ctx, path, q, out); !errors.Is(err, errMBBusy) {
			return err
		}
	}
	return err
}

var errMBBusy = errors.New("musicbrainz is busy")

func (m *MusicBrainz) getOnce(ctx context.Context, path string, q url.Values, out any) error {
	m.mu.Lock()
	if wait := 1100*time.Millisecond - time.Since(m.last); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			m.mu.Unlock()
			return ctx.Err()
		}
	}
	m.last = time.Now()
	m.mu.Unlock()

	q.Set("fmt", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mbBase+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s ( %s )", m.AppName, m.ContactEmail))
	req.Header.Set("Accept", "application/json")
	res, err := m.client().Do(req)
	if err != nil {
		return fmt.Errorf("musicbrainz %s: %w", path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode == http.StatusServiceUnavailable {
		return fmt.Errorf("musicbrainz %s: %w", path, errMBBusy)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("musicbrainz %s: status %d", path, res.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

type mbArtistCredit []struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
}

func (c mbArtistCredit) String() string {
	var b strings.Builder
	for _, a := range c {
		b.WriteString(a.Name + a.JoinPhrase)
	}
	return b.String()
}

type mbReleaseGroup struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	PrimaryType      string         `json:"primary-type"`
	SecondaryTypes   []string       `json:"secondary-types"`
	FirstReleaseDate string         `json:"first-release-date"`
	ArtistCredit     mbArtistCredit `json:"artist-credit"`
	Score            int            `json:"score"`
	Genres           []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	} `json:"genres"`
	Releases []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Date   string `json:"date"`
	} `json:"releases"`
}

func (r mbReleaseGroup) kindLabel() string {
	parts := []string{}
	if r.PrimaryType != "" {
		parts = append(parts, r.PrimaryType)
	}
	parts = append(parts, r.SecondaryTypes...)
	return strings.Join(parts, " · ")
}

func (m *MusicBrainz) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	var out struct {
		ReleaseGroups []mbReleaseGroup `json:"release-groups"`
	}

	q := url.Values{"query": {query}, "limit": {"25"}}
	if err := m.get(ctx, "/release-group", q, &out); err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(out.ReleaseGroups))
	for _, rg := range out.ReleaseGroups {
		r := Result{Provider: m.Name(), ID: rg.ID, Kind: KindAlbum, Title: rg.Title,
			Byline: rg.ArtistCredit.String(), Subtitle: rg.kindLabel(),

			Image: caaBase + "/release-group/" + rg.ID + "/front-250"}
		if len(rg.FirstReleaseDate) >= 4 {
			r.Year = rg.FirstReleaseDate[:4]
		}
		results = append(results, r)
	}
	return results, nil
}

type mbRelease struct {
	Media []struct {
		Format string `json:"format"`
		Tracks []struct {
			Number string `json:"number"`
			Title  string `json:"title"`
			Length int    `json:"length"`
		} `json:"tracks"`
	} `json:"media"`
	LabelInfo []struct {
		Label *struct {
			Name string `json:"name"`
		} `json:"label"`
	} `json:"label-info"`
}

func (m *MusicBrainz) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	if !mbID.MatchString(id) {
		return nil, fmt.Errorf("musicbrainz: invalid release group id %q", id)
	}
	var rg mbReleaseGroup
	if err := m.get(ctx, "/release-group/"+id, url.Values{"inc": {"artist-credits+genres+releases"}}, &rg); err != nil {
		return nil, err
	}
	t := &Title{
		Provider: m.Name(), ID: id, Kind: KindAlbum, Title: rg.Title, Released: rg.FirstReleaseDate,
		Attribution: mbAttribution, Extra: map[string]any{"album_type": rg.kindLabel(), "musicbrainz_id": id},
	}
	if a := rg.ArtistCredit.String(); a != "" {
		t.Authors = []string{a}
	}
	if len(rg.FirstReleaseDate) >= 4 {
		t.Year, _ = strconv.Atoi(rg.FirstReleaseDate[:4])
	}

	sort.SliceStable(rg.Genres, func(i, j int) bool { return rg.Genres[i].Count > rg.Genres[j].Count })
	for i, g := range rg.Genres {
		if i == 5 {
			break
		}
		t.Genres = append(t.Genres, strings.ToUpper(g.Name[:1])+g.Name[1:])
	}

	var pick string
	best := ""
	for _, r := range rg.Releases {
		if r.Status != "" && r.Status != "Official" {
			continue
		}
		if pick == "" || (r.Date != "" && (best == "" || r.Date < best)) {
			pick, best = r.ID, r.Date
		}
	}
	if pick != "" {
		var rel mbRelease
		if err := m.get(ctx, "/release/"+pick, url.Values{"inc": {"recordings+labels"}}, &rel); err == nil {
			var tracks []map[string]any
			total := 0
			for _, med := range rel.Media {
				for _, tr := range med.Tracks {
					tracks = append(tracks, map[string]any{"n": tr.Number, "title": tr.Title, "ms": tr.Length})
					total += tr.Length
				}
			}
			if len(tracks) > 0 {
				t.Extra["tracks"] = tracks
				t.Extra["track_count"] = len(tracks)
				t.Runtime = total / 60000
			}
			for _, li := range rel.LabelInfo {
				if li.Label != nil && li.Label.Name != "" {
					t.Extra["label"] = li.Label.Name
					break
				}
			}
		}
	}

	if m.hasCover(ctx, id) {
		t.Poster = caaBase + "/release-group/" + id + "/front-500"
	}
	return t, nil
}

func (m *MusicBrainz) hasCover(ctx context.Context, id string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, caaBase+"/release-group/"+id+"/front-250", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s ( %s )", m.AppName, m.ContactEmail))
	client := *m.client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK || (res.StatusCode >= 300 && res.StatusCode < 400)
}
