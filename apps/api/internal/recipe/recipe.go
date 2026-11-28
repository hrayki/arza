package recipe

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

type Section struct {
	Name  string   `json:"name,omitempty"`
	Steps []string `json:"steps"`
}

type Recipe struct {
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	Author       string    `json:"author,omitempty"`
	Image        string    `json:"image,omitempty"`
	Yield        string    `json:"yield,omitempty"`
	PrepMinutes  int       `json:"prep_minutes,omitempty"`
	CookMinutes  int       `json:"cook_minutes,omitempty"`
	TotalMinutes int       `json:"total_minutes,omitempty"`
	Cuisine      string    `json:"cuisine,omitempty"`
	Course       string    `json:"course,omitempty"`
	Ingredients  []string  `json:"ingredients"`
	Sections     []Section `json:"sections"`
}

var ErrNotFound = errors.New("no recipe found on that page (it has no schema.org recipe data)")

var ldScript = regexp.MustCompile(`(?is)<script[^>]*type=["']?application/ld\+json["']?[^>]*>(.*?)</script>`)

func Parse(doc string) (*Recipe, error) {
	for _, m := range ldScript.FindAllStringSubmatch(doc, -1) {
		var v any
		if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &v); err != nil {
			continue
		}
		if node := findRecipe(v, 0); node != nil {
			r := fromNode(node)
			if r.Name == "" && len(r.Ingredients) == 0 {
				continue
			}
			return r, nil
		}
	}
	return nil, ErrNotFound
}

func findRecipe(v any, depth int) map[string]any {
	if depth > 6 {
		return nil
	}
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if r := findRecipe(x, depth+1); r != nil {
				return r
			}
		}
	case map[string]any:
		if isType(t["@type"], "Recipe") {
			return t
		}
		for _, k := range []string{"@graph", "mainEntity", "mainEntityOfPage", "itemListElement", "item"} {
			if x, ok := t[k]; ok {
				if r := findRecipe(x, depth+1); r != nil {
					return r
				}
			}
		}
	}
	return nil
}

func isType(v any, want string) bool {
	switch t := v.(type) {
	case string:
		return strings.EqualFold(t, want) || strings.HasSuffix(t, "/"+want)
	case []any:
		for _, x := range t {
			if isType(x, want) {
				return true
			}
		}
	}
	return false
}

func fromNode(n map[string]any) *Recipe {
	r := &Recipe{
		Name:         text(n["name"]),
		Description:  text(n["description"]),
		Author:       name(n["author"]),
		Image:        image(n["image"]),
		Yield:        yield(n["recipeYield"]),
		PrepMinutes:  minutes(text(n["prepTime"])),
		CookMinutes:  minutes(text(n["cookTime"])),
		TotalMinutes: minutes(text(n["totalTime"])),
		Cuisine:      strings.Join(texts(n["recipeCuisine"]), ", "),
		Course:       strings.Join(texts(n["recipeCategory"]), ", "),
		Ingredients:  texts(n["recipeIngredient"]),
	}
	if len(r.Ingredients) == 0 {
		r.Ingredients = texts(n["ingredients"])
	}
	r.Sections = sections(n["recipeInstructions"])
	if r.TotalMinutes == 0 && r.PrepMinutes+r.CookMinutes > 0 {
		r.TotalMinutes = r.PrepMinutes + r.CookMinutes
	}
	return r
}

var tags = regexp.MustCompile(`(?s)<[^>]+>`)
var space = regexp.MustCompile(`\s+`)

func clean(s string) string {
	s = html.UnescapeString(html.UnescapeString(s))
	s = tags.ReplaceAllString(s, " ")
	return strings.TrimSpace(space.ReplaceAllString(s, " "))
}

func text(v any) string {
	switch t := v.(type) {
	case string:
		return clean(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []any:
		if len(t) > 0 {
			return text(t[0])
		}
	case map[string]any:
		if s := text(t["text"]); s != "" {
			return s
		}
		return text(t["name"])
	}
	return ""
}

func texts(v any) []string {
	out := []string{}
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if s := text(x); s != "" {
				out = append(out, s)
			}
		}
	default:
		if s := text(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func name(v any) string {
	switch t := v.(type) {
	case []any:
		names := []string{}
		for _, x := range t {
			if s := name(x); s != "" {
				names = append(names, s)
			}
		}
		return strings.Join(names, ", ")
	case map[string]any:
		return text(t["name"])
	}
	return text(v)
}

func image(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case []any:
		for _, x := range t {
			if s := image(x); s != "" {
				return s
			}
		}
	case map[string]any:
		if s := image(t["url"]); s != "" {
			return s
		}
		return image(t["contentUrl"])
	}
	return ""
}

func yield(v any) string {
	ys := texts(v)
	if len(ys) == 0 {
		return ""
	}

	best := ys[0]
	for _, y := range ys[1:] {
		if len(y) > len(best) {
			best = y
		}
	}
	return best
}

func sections(v any) []Section {
	var out []Section
	plain := Section{}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:

			for _, line := range strings.Split(html.UnescapeString(t), "\n") {
				if s := clean(line); s != "" {
					plain.Steps = append(plain.Steps, s)
				}
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		case map[string]any:
			if isType(t["@type"], "HowToSection") {
				sec := Section{Name: text(t["name"])}
				for _, x := range asList(t["itemListElement"]) {
					if s := text(x); s != "" {
						sec.Steps = append(sec.Steps, s)
					}
				}
				out = append(out, sec)
				return
			}
			if s := text(t); s != "" {
				plain.Steps = append(plain.Steps, s)
			}
		}
	}
	walk(v)
	if len(plain.Steps) > 0 {
		out = append([]Section{plain}, out...)
	}
	return out
}

func asList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	if v == nil {
		return nil
	}
	return []any{v}
}

var isoDuration = regexp.MustCompile(`(?i)^P(?:(\d+)D)?T?(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)

func minutes(s string) int {
	m := isoDuration.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0
	}
	n := func(i int) int { x, _ := strconv.Atoi(m[i]); return x }
	return n(1)*24*60 + n(2)*60 + n(3)
}

func (r *Recipe) Markdown() string {
	var b strings.Builder
	if r.Description != "" {
		b.WriteString(r.Description + "\n\n")
	}
	if len(r.Ingredients) > 0 {
		b.WriteString("## Ingredients\n\n")
		for _, i := range r.Ingredients {
			b.WriteString("- " + i + "\n")
		}
		b.WriteString("\n")
	}
	if len(r.Sections) > 0 {
		b.WriteString("## Steps\n\n")
		for _, s := range r.Sections {
			if s.Name != "" {
				fmt.Fprintf(&b, "### %s\n\n", s.Name)
			}
			for i, step := range s.Steps {
				fmt.Fprintf(&b, "%d. %s\n", i+1, step)
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}
