package catalog

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/netguard"
	"github.com/hrayki/arza/apps/api/internal/readable"
)

type Web struct {
	AppName string
	Client  *http.Client
}

func (w *Web) Name() string { return "web" }

func (w *Web) Supports(kind Kind) bool { return kind == KindArticle }

func (w *Web) client() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	return netguard.Client(20 * time.Second)
}

func CanonicalURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("web: %q is not an http(s) link", raw)
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "fbclid" || lk == "gclid" || lk == "ref" || lk == "mc_cid" || lk == "mc_eid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type page struct {
	url, title, description, image, site, author, published string
	words                                                   int
	doc                                                     string
}

var (
	metaTag    = regexp.MustCompile(`(?is)<meta\s[^>]*>`)
	attr       = regexp.MustCompile(`(?is)([a-z:_-]+)\s*=\s*("([^"]*)"|'([^']*)')`)
	titleTag   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	dropBlocks = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|header|footer|aside|form)[^>]*>.*?</(script|style|noscript|svg|nav|header|footer|aside|form)>`)
	articleTag = regexp.MustCompile(`(?is)<article[^>]*>(.*?)</article>`)
)

func (w *Web) read(ctx context.Context, link string) (*page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; "+w.AppName+")")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	res, err := w.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("web: %s answered %d", link, res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "html") {
		return nil, fmt.Errorf("web: %s is not a web page (%s)", link, ct)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	doc := string(raw)
	p := &page{url: res.Request.URL.String(), doc: doc}
	meta := map[string]string{}
	for _, tag := range metaTag.FindAllString(doc, -1) {
		attrs := map[string]string{}
		for _, m := range attr.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(m[1])] = html.UnescapeString(m[3] + m[4])
		}
		key := attrs["property"]
		if key == "" {
			key = attrs["name"]
		}
		if key = strings.ToLower(key); key != "" && attrs["content"] != "" {
			if _, seen := meta[key]; !seen {
				meta[key] = strings.TrimSpace(attrs["content"])
			}
		}
	}
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := meta[k]; v != "" {
				return v
			}
		}
		return ""
	}
	p.title = first("og:title", "twitter:title")
	if p.title == "" {
		if m := titleTag.FindStringSubmatch(doc); m != nil {
			p.title = strings.TrimSpace(html.UnescapeString(stripTags(m[1])))
		}
	}
	p.description = first("og:description", "twitter:description", "description")
	p.image = first("og:image", "og:image:url", "twitter:image", "twitter:image:src")
	if p.image != "" {
		if iu, err := res.Request.URL.Parse(p.image); err == nil {
			p.image = iu.String()
		}
	}
	p.site = first("og:site_name", "application-name")
	if p.site == "" {
		p.site = strings.TrimPrefix(res.Request.URL.Hostname(), "www.")
	}
	p.author = first("author", "article:author", "twitter:creator", "parsely-author", "sailthru.author")
	if strings.HasPrefix(p.author, "http") {
		p.author = ""
	}
	p.published = first("article:published_time", "og:published_time", "date", "parsely-pub-date", "dc.date")

	body := doc
	if m := articleTag.FindStringSubmatch(doc); m != nil {
		body = m[1]
	}
	body = dropBlocks.ReplaceAllString(body, " ")
	p.words = len(strings.Fields(stripTags(body)))
	return p, nil
}

func (w *Web) Search(ctx context.Context, query string, kind Kind) ([]Result, error) {
	link, err := CanonicalURL(query)
	if err != nil {
		return []Result{}, nil
	}
	p, err := w.read(ctx, link)
	if err != nil {
		return nil, err
	}
	r := Result{Provider: w.Name(), ID: link, Kind: KindArticle, Title: p.title, Image: p.image, Overview: p.description}
	if r.Title == "" {
		r.Title = link
	}
	r.Byline = strings.Trim(strings.Join([]string{p.site, p.author}, " · "), " ·")
	if p.words > 0 {
		r.Subtitle = fmt.Sprintf("%d min read", readingMinutes(p.words))
	}
	if len(p.published) >= 4 {
		r.Year = p.published[:4]
	}
	return []Result{r}, nil
}

func readingMinutes(words int) int { return max(1, (words+115)/230) }

func (w *Web) Fetch(ctx context.Context, kind Kind, id string) (*Title, error) {
	link, err := CanonicalURL(id)
	if err != nil {
		return nil, err
	}
	p, err := w.read(ctx, link)
	if err != nil {
		return nil, err
	}
	t := &Title{
		Provider: w.Name(), ID: link, Kind: KindArticle, Title: p.title, Overview: p.description, Poster: p.image,
		Attribution: "Saved from " + p.site + ".",
		Extra:       map[string]any{"url": p.url, "site": p.site, "words": p.words, "reading_minutes": readingMinutes(p.words)},
	}
	if t.Title == "" {
		t.Title = link
	}
	if c, err := readable.Extract(p.doc, p.url); err == nil {
		t.Copy = c
		if t.Poster == "" {
			t.Poster = c.Picture
		}
	}
	if p.author != "" {
		t.Authors = []string{p.author}
	}
	if len(p.published) >= 10 {
		t.Released = p.published[:10]
	}
	if len(p.published) >= 4 {
		fmt.Sscanf(p.published[:4], "%d", &t.Year)
	}
	return t, nil
}

var tagPattern = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string {
	s = tagPattern.ReplaceAllString(s, " ")
	for _, r := range [][2]string{{"&amp;", "&"}, {"&quot;", `"`}, {"&#39;", "'"}, {"&lt;", "<"}, {"&gt;", ">"}, {"&nbsp;", " "}} {
		s = strings.ReplaceAll(s, r[0], r[1])
	}
	return strings.Join(strings.Fields(s), " ")
}
