package domain

import "testing"

func TestExcerptReadsWhatANoteSays(t *testing.T) {
	const picture = "arza:01a29e45-2177-7790-bdc4-70c58d810f38"
	for name, c := range map[string]struct {
		note, words, picture string
	}{
		"a list with boxes": {"# Packing\n\n- [x] Rain *jacket*\n- [ ] **Two** jumpers\n* Scarf\n", "Packing\n☑ Rain jacket\n☐ Two jumpers\n• Scarf", ""},
		"a picture and a link": {"![The bed](" + picture + ")\n\nSee [the plan](arza:01a29e45-2177-7790-bdc4-70c58d810f39) first.",
			"See the plan first.", picture},
		"a table":                              {"| Bed | Next |\n| --- | :-: |\n| Wall | Beans |\n", "Bed · Next\nWall · Beans", ""},
		"code keeps its signs":                 {"Run:\n```sh\n# not a heading\necho *\n```\n", "Run:\n# not a heading\necho *", ""},
		"prices and lone signs stay":           {"It costs $5 and 2 * 3 * 4, snake_case_name too.\n\n---\n> Quoted", "It costs $5 and 2 * 3 * 4, snake_case_name too.\nQuoted", ""},
		"maths on its own lines is left out":   {"It costs $5.\n\n$$\n\\frac{a}{b}\n$$\n\n$$E = mc^2$$\n\nThen $x$ falls.", "It costs $5.\nThen $x$ falls.", ""},
		"a formula with commands is left out":  {"It costs $5, and $\\frac{a}{b}$ or $x$ falls.", "It costs $5, and … or $x$ falls.", ""},
		"a formula at the end is one ellipsis": {"The load is $\\frac{mg}{2}$. Its denominator: $\\sqrt{x}$ $\\pi$...", "The load is … Its denominator: …", ""},
		"a long one ends in an ellipsis":       {"Überall ist Wald und noch mehr davon", "Überall ist Wald…", ""},
	} {
		got := ExcerptOf(c.note, map[bool]int{true: 17, false: 200}[name == "a long one ends in an ellipsis"])
		if got.Words != c.words || got.Picture != c.picture {
			t.Errorf("%s: got %q and picture %q, want %q and %q", name, got.Words, got.Picture, c.words, c.picture)
		}
	}
}
