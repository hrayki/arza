package catalog

import (
	"strings"
	"testing"
)

const sampleFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel>
  <title>The Show</title>
  <description>About the show</description>
  <item>
    <title>Third, the newest</title>
    <guid isPermaLink="false">ep-3</guid>
    <pubDate>Wed, 18 Nov 2026 06:00:00 +0000</pubDate>
    <itunes:duration>1:02:03</itunes:duration>
    <description><![CDATA[<p>With <b>markup</b> &amp; an entity.</p>]]></description>
    <enclosure url="https://example.com/3.mp3" type="audio/mpeg" length="1"/>
  </item>
  <item>
    <title>First</title>
    <pubDate>Wed, 04 Nov 2026 06:00:00 +0000</pubDate>
    <itunes:duration>1800</itunes:duration>
    <itunes:summary>Only a summary</itunes:summary>
  </item>
  <item>
    <title>Second</title>
    <guid>ep-2</guid>
    <pubDate>Wed, 11 Nov 2026 06:00:00 +0000</pubDate>
    <itunes:duration>45:30</itunes:duration>
    <itunes:title>Ignored other title</itunes:title>
  </item>
</channel>
</rss>`

func TestFeedEpisodes(t *testing.T) {
	f, err := parseFeed(strings.NewReader(sampleFeed))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if f.Title != "The Show" || f.Episodes != 3 {
		t.Fatalf("show fields changed: title %q, %d episodes", f.Title, f.Episodes)
	}
	eps := f.episodes()
	if len(eps) != 3 {
		t.Fatalf("got %d episodes, want 3", len(eps))
	}
	want := []Episode{
		{ID: "2026-11-04 First", Title: "First", Aired: "2026-11-04", Runtime: 30, Overview: "Only a summary", Season: 1},
		{ID: "ep-2", Title: "Second", Aired: "2026-11-11", Runtime: 46, Season: 1},
		{ID: "ep-3", Title: "Third, the newest", Aired: "2026-11-18", Runtime: 62, Overview: "With markup & an entity.", Season: 1},
	}
	for i, w := range want {
		if eps[i] != w {
			t.Errorf("episode %d:\n got %+v\nwant %+v", i, eps[i], w)
		}
	}
}
