package domain

import (
	"regexp"
	"strings"
)

type Excerpt struct {
	Words   string
	Picture string
}

var (
	excerptPicture = regexp.MustCompile(`!\[[^\]]*\]\(\s*([^)\s]+)[^)]*\)`)
	excerptLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	excerptStrong  = regexp.MustCompile(`(\*\*|__|~~)(\S(?:.*?\S)?)(\*\*|__|~~)`)
	excerptSlanted = regexp.MustCompile(`(^|[\s("“])[*_](\S(?:[^*_]*\S)?)[*_]`)
	excerptMark    = regexp.MustCompile(`^(#{1,6}\s+|>\s?)+`)
	excerptBullet  = regexp.MustCompile(`^[-*+]\s+(\[( |x|X)\]\s+)?`)
	excerptRule    = regexp.MustCompile(`^\|?(\s*:?-+:?\s*\|)+\s*(:?-+:?)?$|^([-*_]\s*){3,}$`)
	excerptMaths   = regexp.MustCompile(`(?m)^[ \t]*\$\$[^$]+\$\$[ \t]*$`)
	excerptFormula = regexp.MustCompile(`\$[^$]*\\[A-Za-z][^$]*\$`)
	excerptDots    = regexp.MustCompile(`…(\s*[….])+`)
	excerptCells   = regexp.MustCompile(`\s*\|\s*`)
)

func ExcerptOf(markdown string, runes int) Excerpt {
	var out Excerpt
	var lines []string
	left, fenced := runes, false
	for line := range strings.Lines(excerptMaths.ReplaceAllString(markdown, "")) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if !fenced {
			if found := excerptPicture.FindStringSubmatch(line); found != nil && out.Picture == "" {
				out.Picture = found[1]
			}
			line = plainLine(line)
		}
		if line == "" || left <= 0 {
			continue
		}
		if words := []rune(line); len(words) > left {
			line = strings.TrimRight(string(words[:left]), " .…") + "…"
		}
		left -= len([]rune(line))
		lines = append(lines, line)
	}
	out.Words = strings.Join(lines, "\n")
	return out
}

func plainLine(line string) string {
	line = excerptPicture.ReplaceAllString(line, "")
	if excerptRule.MatchString(line) {
		return ""
	}
	line = excerptMark.ReplaceAllString(line, "")
	if found := excerptBullet.FindStringSubmatch(line); found != nil {
		mark := "• "
		switch found[2] {
		case " ":
			mark = "☐ "
		case "x", "X":
			mark = "☑ "
		}
		line = mark + line[len(found[0]):]
	}
	if strings.HasPrefix(line, "|") {
		line = excerptCells.ReplaceAllString(strings.Trim(line, "| "), " · ")
	}
	line = excerptFormula.ReplaceAllString(line, "…")
	line = excerptDots.ReplaceAllString(line, "…")
	line = excerptLink.ReplaceAllString(line, "$1")
	line = excerptStrong.ReplaceAllString(line, "$2")
	line = excerptSlanted.ReplaceAllString(line, "$1$2")
	return strings.TrimSpace(strings.ReplaceAll(line, "`", ""))
}
