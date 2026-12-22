package domain

import (
	"regexp"
	"strings"
	"unicode"
)

var siteAtTheEnd = regexp.MustCompile(`^(.*\S)\s+[-–—|·•»:]+\s+(\S.*)$`)

func TitleWithoutSite(title, site string) (withoutSite, siteName string) {
	parts := siteAtTheEnd.FindStringSubmatch(title)
	if parts == nil || !namesSite(parts[2], site) {
		return title, site
	}
	if strings.Contains(site, ".") {
		site = parts[2]
	}
	return parts[1], site
}

func namesSite(name, site string) bool {
	name = onlyLetters(name)
	if name == "" {
		return false
	}
	if name == onlyLetters(site) {
		return true
	}
	labels := strings.Split(site, ".")
	for _, label := range labels[:len(labels)-1] {
		if name == onlyLetters(label) {
			return true
		}
	}
	return false
}

func onlyLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func QuotesIn(markdown string) []string {
	var out, quote []string
	end := func() {
		if said := strings.TrimSpace(strings.Join(quote, " ")); len([]rune(said)) >= 3 {
			out = append(out, said)
		}
		quote = nil
	}
	for line := range strings.Lines(markdown) {
		if words, quoted := strings.CutPrefix(strings.TrimSpace(line), ">"); quoted {
			if words = strings.TrimSpace(words); words != "" {
				quote = append(quote, words)
			}
		} else {
			end()
		}
	}
	end()
	return out
}
