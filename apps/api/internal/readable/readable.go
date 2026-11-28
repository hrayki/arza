// Package readable keeps a readable copy of a web article: the article's own text, pictures and links, without the
// site around it, cleaned so it is safe to show inside Arza.
package readable

import (
	"bytes"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/microcosm-cc/bluemonday"
)

type Copy struct {
	HTML string
	Text string
	// Picture is the first sizeable picture in the article (said to be at least 300 pixels wide), for a page that names
	// none of its own.
	Picture string
}

const maxHTML = 2 << 20

var ErrNoArticle = errors.New("no article found on the page")

var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowElements("figure", "figcaption", "picture", "section", "article", "aside", "details", "summary", "mark", "time")
	p.AllowAttrs("srcset", "sizes").OnElements("img", "source")
	p.AllowElements("source")
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.AllowURLSchemes("http", "https", "mailto")
	return p
}()

var (
	imgTag     = regexp.MustCompile(`(?i)<img\s[^>]*>`)
	imgSrc     = regexp.MustCompile(`(?i)\ssrc="(https://[^"]+)"`)
	imgWidth   = regexp.MustCompile(`(?i)\swidth="(\d+)"`)
	emptyParas = regexp.MustCompile(`(?s)<p>\s*</p>`)
	manyBlank  = regexp.MustCompile(`\n{3,}`)
)

// Extract finds the article in a page and returns it as clean HTML and as plain text.
func Extract(doc string, pageURL string) (*Copy, error) {
	u, err := url.Parse(pageURL)
	if err != nil {
		return nil, err
	}
	a, err := readability.FromReader(strings.NewReader(doc), u)
	if err != nil {
		return nil, err
	}
	if a.Node == nil {
		return nil, ErrNoArticle
	}
	var raw, text bytes.Buffer
	if err := a.RenderHTML(&raw); err != nil {
		return nil, err
	}
	if err := a.RenderText(&text); err != nil {
		return nil, err
	}
	clean := emptyParas.ReplaceAllString(policy.Sanitize(raw.String()), "")
	plain := strings.TrimSpace(manyBlank.ReplaceAllString(text.String(), "\n\n"))
	if len(strings.Fields(plain)) < 40 {
		return nil, ErrNoArticle
	}
	if len(clean) > maxHTML {
		return nil, errors.New("the article is too long to keep")
	}
	return &Copy{HTML: clean, Text: plain, Picture: picture(clean)}, nil
}

func picture(html string) string {
	for _, tag := range imgTag.FindAllString(html, 40) {
		src := imgSrc.FindStringSubmatch(tag)
		w := imgWidth.FindStringSubmatch(tag)
		if src == nil || w == nil {
			continue
		}
		if n, err := strconv.Atoi(w[1]); err == nil && n >= 300 {
			return src[1]
		}
	}
	return ""
}
