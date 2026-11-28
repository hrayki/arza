// Package exercise is Arza's list of common exercises: names people use for them, equipment, the muscles they work
// and how a set is measured. Written for Arza and public domain (CC0).
package exercise

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
)

// How a set of the exercise is measured.
const (
	Weight     = "weight"     // weight × reps
	Bodyweight = "bodyweight" // reps, with weight added optional
	Time       = "time"       // seconds held
	Cardio     = "cardio"     // distance and time
)

type Exercise struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Aliases   []string `json:"aliases,omitempty"`
	Equipment string   `json:"equipment"`
	Muscles   []string `json:"muscles"`
	Secondary []string `json:"secondary,omitempty"`
	Measure   string   `json:"measure"`
}

//go:embed exercises.tsv
var data string

var all = sync.OnceValue(func() []Exercise {
	var out []Exercise
	for _, line := range strings.Split(data, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		c := strings.Split(line, "\t")
		if len(c) != 7 {
			continue
		}
		out = append(out, Exercise{ID: "ex:" + c[0], Name: c[1], Aliases: list(c[2]), Equipment: c[3],
			Muscles: list(c[4]), Secondary: list(c[5]), Measure: c[6]})
	}
	return out
})

func list(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// All returns every exercise, in the list's order.
func All() []Exercise { return all() }

// Get finds an exercise by its id (ex:…).
func Get(id string) (Exercise, bool) {
	for _, e := range all() {
		if e.ID == id {
			return e, true
		}
	}
	return Exercise{}, false
}

// Search ranks exercises by how well their names match q; an exact name or other name comes first.
func Search(q string, limit int) []Exercise {
	words := tokens(q)
	if len(words) == 0 {
		return nil
	}
	nq := strings.Join(words, " ")
	type hit struct {
		e     Exercise
		score float64
	}
	var hits []hit
	for i, e := range all() {
		best := 0.0
		for j, name := range append([]string{e.Name}, e.Aliases...) {
			nn := strings.Join(tokens(name), " ")
			s := 0.0
			switch {
			case nn == nq:
				s = 100
			default:
				nt := tokens(name)
				matched := 0
				for _, w := range words {
					for _, t := range nt {
						if t == w || (len(w) >= 3 && strings.HasPrefix(t, w)) {
							matched++
							break
						}
					}
				}
				if matched == 0 {
					continue
				}
				s = 10*float64(matched)/float64(len(words)) - 0.5*float64(len(nt)-matched)
				if matched == len(words) {
					s += 5
				}
			}
			if j == 0 {
				s += 0.5
			}
			best = max(best, s)
		}
		if best > 0 {
			hits = append(hits, hit{e, best - float64(i)*1e-4})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score > hits[b].score })
	out := make([]Exercise, 0, min(limit, len(hits)))
	for _, h := range hits {
		if len(out) == limit || h.score < 5 {
			break
		}
		out = append(out, h.e)
	}
	return out
}

// Match finds the exercise a name means: the best match whose name or other name holds every word of it (so
// "incline db press" finds the incline dumbbell press, and a name not in the list matches nothing).
func Match(name string) (Exercise, bool) {
	words := tokens(name)
	for _, e := range Search(name, 5) {
		for _, n := range append([]string{e.Name}, e.Aliases...) {
			if covers(tokens(n), words) {
				return e, true
			}
		}
	}
	return Exercise{}, false
}

func covers(name, words []string) bool {
	for _, w := range words {
		found := false
		for _, t := range name {
			if t == w || (len(w) >= 3 && strings.HasPrefix(t, w)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return len(words) > 0
}

func tokens(s string) []string {
	s = strings.ToLower(strings.NewReplacer("-", " ", "'", "", "’", "", "(", " ", ")", " ", "/", " ").Replace(s))
	var out []string
	for _, w := range strings.Fields(s) {
		if w == "the" || w == "a" || w == "with" {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "es") && !strings.HasSuffix(w, "ses") {
			w = strings.TrimSuffix(w, "es")
		} else if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out = append(out, w)
	}
	return out
}

// E1RM estimates a one-rep max from a set (Epley), for comparing sets of different reps.
func E1RM(weight float64, reps int) float64 {
	if reps <= 0 || weight <= 0 {
		return 0
	}
	if reps == 1 {
		return weight
	}
	return weight * (1 + float64(reps)/30)
}
