package food

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Packaged foods by barcode, from Open Food Facts (openfoodfacts.org): an open database under the ODbL, so its data
// is shown with OFFAttribution and kept apart from USDA's public-domain data. It's asked only for a barcode.

const OFFAttribution = "Open Food Facts (openfoodfacts.org), under the Open Database License."

const barcodePrefix = "off:"

var barcodeRE = regexp.MustCompile(`^\d{8,14}$`)

// Barcode gives the digits of q when it reads as a product barcode (EAN-8, UPC-A, EAN-13, GTIN-14).
func Barcode(q string) (string, bool) {
	code := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(q))
	return code, barcodeRE.MatchString(code)
}

func IsBarcodeID(id string) bool { return strings.HasPrefix(id, barcodePrefix) }

// ErrNoProduct: Open Food Facts has no product with that barcode.
var ErrNoProduct = errors.New("no product with this barcode")

type cached struct {
	food *Food
	err  error
	at   time.Time
}

var (
	offCache  sync.Map
	offClient = &http.Client{Timeout: 8 * time.Second}
	OFFBase   = "https://world.openfoodfacts.org"
)

// Product looks a barcode up in Open Food Facts; answers are kept for a day.
func Product(ctx context.Context, code string) (*Food, error) {
	code, ok := Barcode(strings.TrimPrefix(code, barcodePrefix))
	if !ok {
		return nil, fmt.Errorf("%q isn't a barcode", code)
	}
	if c, ok := offCache.Load(code); ok && time.Since(c.(cached).at) < 24*time.Hour {
		return c.(cached).food, c.(cached).err
	}
	f, err := fetchProduct(ctx, code)
	if err == nil || errors.Is(err, ErrNoProduct) {
		offCache.Store(code, cached{f, err, time.Now()})
	}
	return f, err
}

type offProduct struct {
	Status  int `json:"status"`
	Product struct {
		Name            string         `json:"product_name"`
		NameEN          string         `json:"product_name_en"`
		Brands          string         `json:"brands"`
		ServingSize     string         `json:"serving_size"`
		ServingQuantity json.Number    `json:"serving_quantity"`
		ProductQuantity json.Number    `json:"product_quantity"`
		Quantity        string         `json:"quantity"`
		Nutriments      map[string]any `json:"nutriments"`
	} `json:"product"`
}

func fetchProduct(ctx context.Context, code string) (*Food, error) {
	url := OFFBase + "/api/v2/product/" + code + ".json?fields=product_name,product_name_en,brands,serving_size,serving_quantity,product_quantity,quantity,nutriments"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// Open Food Facts asks apps to name themselves.
	req.Header.Set("User-Agent", "Arza (https://github.com/hrayki/arza)")
	res, err := offClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Open Food Facts didn't answer: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNoProduct
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Open Food Facts answered %s", res.Status)
	}
	var p offProduct
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		return nil, err
	}
	if p.Status != 1 {
		return nil, ErrNoProduct
	}
	name := strings.TrimSpace(p.Product.NameEN)
	if name == "" {
		name = strings.TrimSpace(p.Product.Name)
	}
	// The brand goes first when it's short (a brand, not a company's full name) and the name doesn't already have it.
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, strings.ToLower(s))
	}
	if brand, _, _ := strings.Cut(p.Product.Brands, ","); len(strings.TrimSpace(brand)) > 0 && len(brand) <= 20 && !strings.Contains(letters(name), letters(brand)) {
		name = strings.TrimSpace(brand) + " " + name
	}
	if strings.TrimSpace(name) == "" {
		name = "Product " + code
	}
	n := p.Product.Nutriments
	num := func(k string) *float64 {
		switch v := n[k].(type) {
		case float64:
			return &v
		case string:
			var f float64
			if _, err := fmt.Sscanf(v, "%g", &f); err == nil {
				return &f
			}
		}
		return nil
	}
	per := Nutrients{Kcal: num("energy-kcal_100g"), Protein: num("proteins_100g"), Carbs: num("carbohydrates_100g"), Fat: num("fat_100g"),
		Fiber: num("fiber_100g"), Sugar: num("sugars_100g"), SatFat: num("saturated-fat_100g")}
	if per.Kcal == nil {
		if kj := num("energy-kj_100g"); kj != nil {
			v := *kj / 4.184
			per.Kcal = &v
		}
	}
	if s := num("sodium_100g"); s != nil {
		mg := *s * 1000 // grams to milligrams
		per.Sodium = &mg
	} else if s := num("salt_100g"); s != nil {
		mg := *s / 2.5 * 1000
		per.Sodium = &mg
	}
	for _, f := range per.fields() {
		if *f != nil {
			v := Round(**f)
			*f = &v
		}
	}
	f := &Food{ID: barcodePrefix + code, Name: name, Source: "open_food_facts", Portions: []Portion{}}
	f.Per100g = per
	if g, err := p.Product.ServingQuantity.Float64(); err == nil && g > 0 {
		label := "1 serving"
		// The grams are shown beside the label anyway, so only a size in other units (ml, pieces) is kept.
		if s := strings.TrimSpace(p.Product.ServingSize); s != "" && !gramsOnly(s) {
			label = "1 serving (" + s + ")"
		}
		f.Portions = append(f.Portions, Portion{label, g})
	}
	if g, err := p.Product.ProductQuantity.Float64(); err == nil && g > 0 {
		label := "1 package"
		if q := strings.TrimSpace(p.Product.Quantity); q != "" && !gramsOnly(q) {
			label = "1 package (" + q + ")"
		}
		f.Portions = append(f.Portions, Portion{label, g})
	}

	return f, nil
}

var gramsRE = regexp.MustCompile(`^[\d.,]+\s*g$`)

func gramsOnly(s string) bool { return gramsRE.MatchString(strings.ToLower(strings.TrimSpace(s))) }
