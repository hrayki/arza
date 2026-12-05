package catalog

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func words(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’':
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '&':
			flush()
			out = append(out, "and")
		default:
			flush()
		}
	}
	flush()
	return out
}

func wordKey(s string) string { return strings.Join(words(s), " ") }

func looseKey(s string) string { return strings.Join(words(s), "") }

func queryWords(q string) []string {
	var out []string
	for _, w := range words(q) {
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func coverage(query []string, title string) float64 {
	if len(query) == 0 {
		return 0
	}
	have := words(title)
	n := 0
	for _, w := range query {
		if slices.Contains(have, w) {
			n++
		}
	}
	return float64(n) / float64(len(query))
}

var (
	setTitle = regexp.MustCompile(`(?i)\bbox(ed)?[\s-]*sets?\b|\bboxsets?\b|\bcoffret\b|\bschuber\b|\bestuche\b|` +
		`\b(books?|vol(ume)?s?\.?|tomes?|parts?|bände|bd\.?)\s*\d+\s*(-|–|—|to|&|and|through|bis|à|a)\s*\d+\b|` +
		`\b\d+[\s-]*(books?|volumes?|novels?|titles?)[\s-]*(set|collection|bundle|box)\b|` +
		`\b(trilogy|tetralogy|quartet|omnibus|bundle|trilogie|trilogía|trilogia|intégrale|integrale|sammelband|gesamtausgabe)\b|` +
		`\bcomplete (series|collection|saga|novels|works)\b|\[[^\]]*\b(collection|set|box)\b[^\]]*\]|\bcollection\b.*\bbooks?\b`)
	listedWorks   = regexp.MustCompile(`\([^()]*\s/\s[^()]*\)|[^;]+;[^;]+;|^[^/]+/[^/]+/[^/]+$`)
	rangePosition = regexp.MustCompile(`^\s*\d+(\.\d+)?\s*[-–—]\s*\d+`)
)

func looksLikeSet(texts ...string) bool {
	for _, t := range texts {
		if setTitle.MatchString(t) || listedWorks.MatchString(t) {
			return true
		}
	}
	return false
}

type candidate struct {
	Result
	set   bool
	match float64
}

func setsAfterBooks(list []candidate) []Result {
	var books []candidate
	type placed struct {
		after int
		c     candidate
	}
	var sets []placed
	for _, c := range list {
		if !c.set {
			books = append(books, c)
			continue
		}
		sets = append(sets, placed{len(books), c})
	}
	for i := range sets {
		for j := len(books) - 1; j >= sets[i].after; j-- {
			if books[j].match >= sets[i].c.match {
				sets[i].after = j + 1
				break
			}
		}
	}
	slices.SortStableFunc(sets, func(a, b placed) int { return a.after - b.after })
	out := make([]Result, 0, len(list))
	next := 0
	for i, b := range books {
		for next < len(sets) && sets[next].after <= i {
			out = append(out, sets[next].c.Result)
			next++
		}
		out = append(out, b.Result)
	}
	for ; next < len(sets); next++ {
		out = append(out, sets[next].c.Result)
	}
	return out
}
