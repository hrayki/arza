package domain

import (
	"regexp"

	"github.com/google/uuid"
)

var linkPattern = regexp.MustCompile(`\]\(arza:([0-9a-fA-F-]{36})\)`)

func ExtractLinks(markdown string) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, m := range linkPattern.FindAllStringSubmatch(markdown, -1) {
		id, err := uuid.Parse(m[1])
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
