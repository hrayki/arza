package food

import (
	"sort"
	"strings"
	"sync"
)

// Index keeps the plain foods in memory and searches them by word.
type Index struct {
	mu      sync.RWMutex
	entries []entry
	byID    map[string]*Food
}

type entry struct {
	f      *Food
	tokens []string
	first  map[string]bool
}

func (ix *Index) Set(foods []*Food) {
	entries := make([]entry, 0, len(foods))
	byID := make(map[string]*Food, len(foods))
	for _, f := range foods {
		e := entry{f: f, tokens: words(f.Name + " " + f.Brand), first: map[string]bool{}}
		head, _, _ := strings.Cut(f.Name, ",")
		for _, w := range words(head) {
			e.first[w] = true
		}
		entries = append(entries, e)
		byID[f.ID] = f
	}
	ix.mu.Lock()
	ix.entries, ix.byID = entries, byID
	ix.mu.Unlock()
}

func (ix *Index) Len() int {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return len(ix.entries)
}

func (ix *Index) Get(id string) (*Food, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	f, ok := ix.byID[id]
	return f, ok
}

var generic = map[string]bool{"nfs": true, "ns": true, "as": true, "to": true, "or": true, "type": true, "raw": true, "cooked": true,
	"plain": true, "regular": true, "whole": true, "fresh": true, "prepared": true}

var sourceRank = map[string]int{"survey": 0, "foundation": 0, "sr_legacy": 1}

var aliases = map[string][]string{
	"coke": {"soft", "drink", "cola"}, "coca": {"soft", "drink", "cola"}, "pepsi": {"soft", "drink", "cola"},
	"cola": {"soft", "drink", "cola"}, "soda": {"soft", "drink"}, "pop": {"soft", "drink"}, "fizzy": {"soft", "drink"},
	"fry": {"french", "fry"}, "shawarma": {"gyro"}, "kebab": {"gyro"}, "doner": {"gyro"}, "kebap": {"gyro"},
	"bolognese": {"meat", "sauce"}, "latte": {"coffee", "latte"}, "cappuccino": {"coffee", "cappuccino"}, "espresso": {"coffee", "espresso"},
}

func queryWords(query string) (out []string, strong map[string]bool) {
	strong = map[string]bool{}
	for _, w := range words(query) {
		expanded := []string{w}
		if a, ok := aliases[w]; ok {
			expanded = a
			strong[a[len(a)-1]] = true
		}
		for _, x := range expanded {
			if !contains(out, x) {
				out = append(out, x)
			}
		}
	}
	return out, strong
}

// Search ranks foods by how many of the query's words they have, the first part of the name counting most, and the
// fewest words besides.
func (ix *Index) Search(query string, limit int) []*Food {
	q, strong := queryWords(query)
	if len(q) == 0 {
		return nil
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	type hit struct {
		e       *entry
		matched int
		score   float64
	}
	var hits []hit
	best := 0
	for i := range ix.entries {
		e := &ix.entries[i]
		matched, score := 0, 0.0
		for _, w := range q {
			switch {
			case e.first[w]:
				matched++
				score += 3
				if strong[w] {
					score += 5
				}
			case contains(e.tokens, w):
				matched++
				score += 2
			case len(w) >= 3 && hasPrefix(e.tokens, w):
				matched++
				score++
			}
		}
		if matched == 0 {
			continue
		}
		if subset(e.first, q) {
			score += 3
		}
		if contains(e.tokens, "nfs") || contains(e.tokens, "ns") {
			score++
		}
		for _, t := range e.tokens {
			if !generic[t] && !contains(q, t) {
				score -= 0.5
			}
		}
		best = max(best, matched)
		hits = append(hits, hit{e, matched, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.matched != b.matched {
			return a.matched > b.matched
		}
		if a.score != b.score {
			return a.score > b.score
		}
		if ra, rb := sourceRank[a.e.f.Source], sourceRank[b.e.f.Source]; ra != rb {
			return ra < rb
		}
		return len(a.e.tokens) < len(b.e.tokens)
	})
	out := []*Food{}
	for _, h := range hits {
		if h.matched < best || len(out) == limit {
			break
		}
		out = append(out, h.e.f)
	}
	return out
}

func subset(set map[string]bool, q []string) bool {
	for w := range set {
		if !contains(q, w) {
			return false
		}
	}
	return true
}

func contains(list []string, w string) bool {
	for _, t := range list {
		if t == w {
			return true
		}
	}
	return false
}

func hasPrefix(list []string, w string) bool {
	for _, t := range list {
		if strings.HasPrefix(t, w) {
			return true
		}
	}
	return false
}
