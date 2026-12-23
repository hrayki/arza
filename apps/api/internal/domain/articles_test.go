package domain

import (
	"slices"
	"testing"
)

func TestATitleDropsItsSiteOnlyWhenItRepeatsIt(t *testing.T) {
	for _, c := range []struct{ title, site, want, wantSite string }{
		{"Garamond - Wikipedia", "en.wikipedia.org", "Garamond", "Wikipedia"},
		{"Why we walk | The New Yorker", "The New Yorker", "Why we walk", "The New Yorker"},
		{"Go 1.26 is released – The Go Blog", "go.dev", "Go 1.26 is released – The Go Blog", "go.dev"},
		{"The well-made book", "example.com", "The well-made book", "example.com"},
		{"Slow bread - a guide - King Arthur Baking", "King Arthur Baking", "Slow bread - a guide", "King Arthur Baking"},
		{"Wikipedia", "en.wikipedia.org", "Wikipedia", "en.wikipedia.org"},
		{"- Wikipedia", "en.wikipedia.org", "- Wikipedia", "en.wikipedia.org"},
		{"Notes on 山 | 山の日記", "山の日記", "Notes on 山", "山の日記"},
		{"What is .org - Org", "example.org", "What is .org - Org", "example.org"},
	} {
		if got, site := TitleWithoutSite(c.title, c.site); got != c.want || site != c.wantSite {
			t.Errorf("%q of %q became %q of %q, want %q of %q", c.title, c.site, got, site, c.want, c.wantSite)
		}
	}
}

func TestQuotesAreReadOutOfTheWordsAroundThem(t *testing.T) {
	body := "Good on type.\n\n> The first\n> passage.\n>\n> It goes on.\n\nMy own words > here\n> Second one\nafter\n\n> a\n"
	if got, want := QuotesIn(body), []string{"The first passage. It goes on.", "Second one"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
