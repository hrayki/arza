package food

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode"
)

const Attribution = "U.S. Department of Agriculture, Agricultural Research Service. FoodData Central."

type Nutrients struct {
	Kcal    *float64 `json:"kcal,omitempty"`
	Protein *float64 `json:"protein,omitempty" doc:"Grams."`
	Carbs   *float64 `json:"carbs,omitempty" doc:"Grams."`
	Fat     *float64 `json:"fat,omitempty" doc:"Grams."`
	Fiber   *float64 `json:"fiber,omitempty" doc:"Grams."`
	Sugar   *float64 `json:"sugar,omitempty" doc:"Grams."`
	SatFat  *float64 `json:"sat_fat,omitempty" doc:"Saturated fat, grams."`
	Sodium  *float64 `json:"sodium,omitempty" doc:"Milligrams."`
}

var NutrientKeys = []string{"kcal", "protein", "carbs", "fat", "fiber", "sugar", "sat_fat", "sodium"}

func (n *Nutrients) fields() []**float64 {
	return []**float64{&n.Kcal, &n.Protein, &n.Carbs, &n.Fat, &n.Fiber, &n.Sugar, &n.SatFat, &n.Sodium}
}

func (n Nutrients) Map() map[string]float64 {
	out := map[string]float64{}
	for i, f := range n.fields() {
		if *f != nil {
			out[NutrientKeys[i]] = **f
		}
	}
	return out
}

func FromMap(m map[string]float64) Nutrients {
	var n Nutrients
	for i, f := range n.fields() {
		if v, ok := m[NutrientKeys[i]]; ok {
			*f = &v
		}
	}
	return n
}

func (n Nutrients) Scaled(factor float64) Nutrients {
	var out Nutrients
	src, dst := n.fields(), out.fields()
	for i := range src {
		if *src[i] != nil {
			v := Round(**src[i] * factor)
			*dst[i] = &v
		}
	}
	return out
}

func Round(v float64) float64 {
	if math.Abs(v) >= 10 {
		return math.Round(v)
	}
	return math.Round(v*10) / 10
}

type Portion struct {
	Label string  `json:"label"`
	Grams float64 `json:"grams"`
}

type Food struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Source     string     `json:"source" enum:"foundation,survey,sr_legacy,open_food_facts" doc:"USDA dataset: foundation and sr_legacy for ingredients, survey (FNDDS) for foods and dishes as eaten; open_food_facts for a packaged product found by its barcode."`
	Category   string     `json:"category,omitempty"`
	Brand      string     `json:"brand,omitempty"`
	Barcode    string     `json:"barcode,omitempty"`
	Per100g    Nutrients  `json:"per_100g"`
	Portions   []Portion  `json:"portions"`
	Serving    string     `json:"serving,omitempty" doc:"A product without a known weight: what one serving is."`
	PerServing *Nutrients `json:"per_serving,omitempty" doc:"A product without a known weight: nutrients in one serving (per_100g is then empty)."`
}

const idPrefix = "usda:"

// IsID tells a USDA food's id.
func IsID(id string) bool { return strings.HasPrefix(id, idPrefix) }

var stop = map[string]bool{"a": true, "an": true, "the": true, "of": true, "and": true, "with": true, "in": true, "some": true, "my": true}

func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if stop[w] {
			continue
		}
		out = append(out, singular(w))
	}
	return out
}

func singular(w string) string {
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		return w[:len(w)-3] + "y"
	case len(w) > 4 && (strings.HasSuffix(w, "oes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "xes")):
		return w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us"):
		return w[:len(w)-1]
	}
	return w
}

func (f *Food) Grams(amount string) (float64, bool) {
	amount = strings.ToLower(strings.TrimSpace(amount))
	if amount == "" {
		return 0, false
	}
	if g, ok := gramsWritten(amount); ok {
		return g, true
	}
	count, rest := leadingCount(amount)
	rest = strings.TrimSpace(rest)
	for _, p := range f.Portions {
		pc, plabel := leadingCount(strings.ToLower(p.Label))
		if pc == 0 {
			pc = 1
		}
		if strings.TrimSpace(plabel) == rest || singularPhrase(plabel) == singularPhrase(rest) {
			return Round(p.Grams / pc * count), true
		}
	}
	var close []Portion
	for _, p := range f.Portions {
		_, plabel := leadingCount(strings.ToLower(p.Label))
		head, _, _ := strings.Cut(strings.TrimSpace(plabel), ",")
		sp, sr := singularPhrase(plabel), singularPhrase(rest)
		if rest != "" && (singularPhrase(head) == sr || strings.HasPrefix(sp, sr+" ") || strings.HasSuffix(sp, " "+sr)) {
			close = append(close, p)
		}
	}
	if len(close) > 0 {
		pick := close[0]
		for _, p := range close {
			if l := strings.ToLower(p.Label); strings.Contains(l, "medium") || strings.Contains(l, "regular") {
				pick = p
				break
			}
		}
		pc, _ := leadingCount(strings.ToLower(pick.Label))
		if pc == 0 {
			pc = 1
		}
		return Round(pick.Grams / pc * count), true
	}
	if unit, ok := volumeUnit(rest); ok && count > 0 {
		for _, p := range f.Portions {
			pc, plabel := leadingCount(strings.ToLower(p.Label))
			head, _, _ := strings.Cut(strings.TrimSpace(plabel), ",")
			if pu, ok := volumeUnit(head); ok && pc > 0 {
				return Round(p.Grams / (pc * teaspoons[pu]) * count * teaspoons[unit]), true
			}
		}
	}
	head := ""
	if w := words(strings.SplitN(f.Name, ",", 2)[0]); len(w) > 0 {
		head = w[0]
	}
	if r := singularPhrase(rest); count > 0 && (r == "" || r == head || r == "piece" || r == "serving" || r == "portion") {
		for _, label := range []string{"1 " + head, "typical portion", "1 serving", "1 medium", "1 large", "1 piece"} {
			for _, p := range f.Portions {
				if singularPhrase(p.Label) == singularPhrase(label) {
					return Round(p.Grams * count), true
				}
			}
		}
	}
	return 0, false
}

var teaspoons = map[string]float64{"tsp": 1, "tbsp": 3, "fl oz": 6, "cup": 48}

func volumeUnit(s string) (string, bool) {
	switch strings.TrimSuffix(strings.TrimSpace(s), ".") {
	case "tsp", "teaspoon", "teaspoons", "t":
		return "tsp", true
	case "tbsp", "tbs", "tablespoon", "tablespoons", "tbl":
		return "tbsp", true
	case "fl oz", "fluid ounce", "fluid ounces":
		return "fl oz", true
	case "cup", "cups", "c":
		return "cup", true
	}
	return "", false
}

func singularPhrase(s string) string { return strings.Join(words(s), " ") }

func gramsWritten(s string) (float64, bool) {
	n, rest := leadingCount(s)
	if n == 0 {
		return 0, false
	}
	switch strings.TrimSpace(rest) {
	case "g", "gram", "grams", "gr":
		return n, true
	case "kg":
		return n * 1000, true
	case "oz", "ounce", "ounces":
		return Round(n * 28.35), true
	case "lb", "lbs", "pound", "pounds":
		return Round(n * 453.6), true
	case "ml":
		return n, true
	}
	return 0, false
}

var countWords = map[string]float64{"a": 1, "an": 1, "one": 1, "half": 0.5, "half a": 0.5, "a half": 0.5, "quarter": 0.25, "a quarter": 0.25,
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "a couple of": 2, "couple of": 2}

func leadingCount(s string) (float64, string) {
	s = strings.TrimSpace(s)
	for _, w := range []string{"a couple of", "couple of", "half a", "a half", "a quarter", "half", "quarter", "one", "two", "three", "four", "five", "six", "an", "a"} {
		if strings.HasPrefix(s, w+" ") {
			return countWords[w], s[len(w)+1:]
		}
	}
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == '/' || s[i] == ' ' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9') {
		i++
	}
	if i == 0 {
		return 0, s
	}
	return parseNumber(strings.TrimSpace(s[:i])), s[i:]
}

func parseNumber(s string) float64 {
	total := 0.0
	for _, part := range strings.Fields(s) {
		if a, b, ok := strings.Cut(part, "/"); ok {
			x, y := atof(a), atof(b)
			if y != 0 {
				total += x / y
			}
			continue
		}
		total += atof(part)
	}
	return total
}

func atof(s string) float64 {
	var v float64
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

var fractions = strings.NewReplacer("½", " 1/2", "¼", " 1/4", "¾", " 3/4", "⅓", " 1/3", "⅔", " 2/3", "⅛", " 1/8", "⅜", " 3/8", "⅝", " 5/8", "⅞", " 7/8", "⁄", "/")

var ingredientUnits = []string{
	"tablespoons", "tablespoon", "tbsp", "tbs", "teaspoons", "teaspoon", "tsp", "cups", "cup", "grams", "gram", "g", "kg",
	"millilitres", "milliliters", "ml", "litres", "liters", "litre", "liter", "l", "ounces", "ounce", "oz", "pounds", "pound",
	"lbs", "lb", "cloves", "clove", "cans", "can", "tins", "tin", "pinches", "pinch", "handfuls", "handful", "slices", "slice",
	"sprigs", "sprig", "bunches", "bunch", "pieces", "piece", "sticks", "stick", "large", "medium", "small",
}

// SplitIngredient splits a recipe's ingredient line ("2 ½ cups flour, sifted") into its amount ("2.5 cups") and what
// it is ("flour"); an amount it can't read is left in the name.
func SplitIngredient(line string) (amount, name string) {
	s := strings.Join(strings.Fields(fractions.Replace(line)), " ")
	s = strings.TrimLeft(s, "-*•· ")
	n, rest := leadingCount(strings.ToLower(s))
	if n == 0 {
		return "", tidyIngredient(s)
	}
	rest = strings.TrimSpace(s[len(s)-len(rest):])
	amount = strconv.FormatFloat(Round(n), 'f', -1, 64)
	lower := strings.ToLower(rest)
	for _, u := range ingredientUnits {
		if strings.HasPrefix(lower, u+" ") || strings.HasPrefix(lower, u+".") {
			amount += " " + u
			rest = strings.TrimLeft(rest[len(u):], ". ")
			break
		}
	}
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "of "), "Of ")
	return amount, tidyIngredient(rest)
}

func tidyIngredient(s string) string {
	for {
		i := strings.Index(s, "(")
		j := strings.Index(s, ")")
		if i < 0 || j < i {
			break
		}
		s = s[:i] + s[j+1:]
	}
	if head, _, ok := strings.Cut(s, ","); ok && strings.TrimSpace(head) != "" {
		s = head
	}
	return strings.Join(strings.Fields(s), " ")
}
