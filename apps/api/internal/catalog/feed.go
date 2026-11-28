package catalog

import (
	"encoding/xml"
	"io"
	"strings"
	"time"

	"golang.org/x/text/encoding/htmlindex"
)

const itunesNS = "http://www.itunes.com/dtds/podcast-1.0.dtd"

type feedInfo struct {
	Title, Description, Summary, Link, Language, Author, Image string
	Categories                                                 []string
	Episodes                                                   int
	Oldest, Newest                                             time.Time
	// Complete is false when the feed ended early (too long, or broken): its episodes weren't all counted.
	Complete bool
}

var feedDates = []string{
	time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 MST", "Mon, 2 Jan 2006 15:04 -0700", "Mon, 2 Jan 2006 15:04 MST",
	time.RFC3339, "Mon, 2 Jan 2006", "2006-01-02",
}

func feedDate(s string) time.Time {
	s = strings.Join(strings.Fields(s), " ")
	for _, layout := range feedDates {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// parseFeed reads a podcast's RSS as it streams, keeping the show's own fields and only each episode's date, so a
// feed of thousands of episodes takes little memory.
func parseFeed(r io.Reader) (*feedInfo, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(label string, in io.Reader) (io.Reader, error) {
		e, err := htmlindex.Get(label)
		if err != nil {
			return nil, err
		}
		return e.NewDecoder().Reader(in), nil
	}
	f := &feedInfo{}
	var stack []xml.Name
	var text strings.Builder
	capture, captureAt := "", 0
	sawChannel := false
	isItunes := func(n xml.Name) bool { return strings.EqualFold(n.Space, itunesNS) }
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			f.Complete = sawChannel
			break
		}
		if err != nil {
			if !sawChannel {
				return nil, err
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name)
			depth := len(stack)
			inChannel := depth >= 3 && stack[1].Local == "channel"
			if depth == 2 && t.Name.Local == "channel" {
				sawChannel = true
			}
			if !inChannel || capture != "" {
				continue
			}
			switch {
			case depth == 3 && t.Name.Space == "" && t.Name.Local == "item":
				f.Episodes++
			case depth == 4 && stack[2].Local == "item" && t.Name.Space == "" && t.Name.Local == "pubDate":
				capture, captureAt = "pubDate", depth
			case depth == 3 && t.Name.Space == "" && (t.Name.Local == "title" || t.Name.Local == "description" ||
				t.Name.Local == "link" || t.Name.Local == "language"):
				capture, captureAt = t.Name.Local, depth
			case depth == 3 && isItunes(t.Name) && (t.Name.Local == "author" || t.Name.Local == "summary"):
				capture, captureAt = "itunes:"+t.Name.Local, depth
			case depth == 4 && stack[2].Local == "image" && stack[2].Space == "" && t.Name.Local == "url":
				capture, captureAt = "image", depth
			case depth == 3 && isItunes(t.Name) && t.Name.Local == "image":
				for _, a := range t.Attr {
					if a.Name.Local == "href" && f.Image == "" {
						f.Image = strings.TrimSpace(a.Value)
					}
				}
			case depth == 3 && isItunes(t.Name) && t.Name.Local == "category":
				for _, a := range t.Attr {
					if a.Name.Local == "text" && a.Value != "" && len(f.Categories) < 5 {
						f.Categories = append(f.Categories, a.Value)
					}
				}
			}
			if capture != "" {
				text.Reset()
			}
		case xml.CharData:
			if capture != "" && text.Len() < 64<<10 {
				text.Write(t)
			}
		case xml.EndElement:
			if capture != "" && len(stack) == captureAt {
				v := strings.TrimSpace(text.String())
				switch capture {
				case "pubDate":
					if d := feedDate(v); !d.IsZero() {
						if f.Oldest.IsZero() || d.Before(f.Oldest) {
							f.Oldest = d
						}
						if d.After(f.Newest) {
							f.Newest = d
						}
					}
				case "title":
					f.Title = firstNonEmpty(f.Title, v)
				case "description":
					f.Description = firstNonEmpty(f.Description, v)
				case "link":
					f.Link = firstNonEmpty(f.Link, v)
				case "language":
					f.Language = firstNonEmpty(f.Language, v)
				case "itunes:author":
					f.Author = firstNonEmpty(f.Author, v)
				case "itunes:summary":
					f.Summary = firstNonEmpty(f.Summary, v)
				case "image":
					f.Image = firstNonEmpty(f.Image, v)
				}
				capture = ""
			}
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].Local == t.Name.Local {
					stack = stack[:i]
					break
				}
			}
			if capture != "" && len(stack) < captureAt {
				capture = ""
			}
		}
	}
	return f, nil
}

// tidyText trims each line of a feed's description and keeps at most one blank line between paragraphs.
func tidyText(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
