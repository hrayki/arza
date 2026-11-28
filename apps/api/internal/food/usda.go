package food

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// USDA FoodData Central (public domain): its three datasets of plain foods, downloaded once into the data folder and
// kept there as one small file; the downloads are deleted once read.

var datasets = []struct{ file, sha256, key, source string }{
	{"FoodData_Central_foundation_food_json_2026-10-29.zip", "dd414cc9f1a132626bad354ef6655972c78b44aff14f16114dc899708663c579", "FoundationFoods", "foundation"},
	{"FoodData_Central_survey_food_json_2024-10-31.zip", "dfb06ae7ddc397ccd570b91c14b75438ab2ba39f64f22d321f61d4a52a77f3eb", "SurveyFoods", "survey"},
	{"FoodData_Central_sr_legacy_food_json_2018-04.zip", "0fe8ae486a2c8eb42cb96413f058deb51863a46c8fb8eeb4b1fb45006dd338ef", "SRLegacyFoods", "sr_legacy"},
}

// The file the foods are kept in; a new name when the datasets change, so servers fetch them again.
const usdaFile = "usda-2026-10-29.json.gz"

var usdaNutrients = []struct {
	key     string
	numbers []string
}{
	{"kcal", []string{"208", "958", "957"}},
	{"protein", []string{"203"}},
	{"carbs", []string{"205", "205.2"}},
	{"fat", []string{"204"}},
	{"fiber", []string{"291"}},
	{"sugar", []string{"269", "269.3"}},
	{"sat_fat", []string{"606"}},
	{"sodium", []string{"307"}},
}

type usdaFood struct {
	FdcID         int                           `json:"fdcId"`
	Description   string                        `json:"description"`
	FoodCategory  *struct{ Description string } `json:"foodCategory"`
	WweiaCategory *struct {
		Description string `json:"wweiaFoodCategoryDescription"`
	} `json:"wweiaFoodCategory"`
	FoodNutrients []struct {
		Nutrient struct{ Number string } `json:"nutrient"`
		Amount   *float64                `json:"amount"`
	} `json:"foodNutrients"`
	FoodPortions []struct {
		Amount             float64               `json:"amount"`
		Modifier           string                `json:"modifier"`
		PortionDescription string                `json:"portionDescription"`
		GramWeight         float64               `json:"gramWeight"`
		MeasureUnit        struct{ Name string } `json:"measureUnit"`
	} `json:"foodPortions"`
}

// USDAFoods gives the foods kept in dir, downloading and converting USDA's datasets first when they aren't there.
func USDAFoods(ctx context.Context, dir, agent string) ([]*Food, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, usdaFile)
	if foods, err := readKept(path); err == nil {
		return foods, nil
	}
	var foods []*Food
	for _, d := range datasets {
		zipPath := filepath.Join(dir, d.file)
		if sum(zipPath) != d.sha256 {
			if err := download(ctx, "https://fdc.nal.usda.gov/fdc-datasets/"+d.file, zipPath, agent); err != nil {
				return nil, err
			}
			if got := sum(zipPath); got != d.sha256 {
				_ = os.Remove(zipPath)
				return nil, fmt.Errorf("%s: SHA-256 %s, expected %s", d.file, got, d.sha256)
			}
		}
		raw, err := readDataset(zipPath, d.key)
		if err != nil {
			return nil, err
		}
		for _, f := range raw {
			if c, ok := convert(f, d.source); ok {
				foods = append(foods, c)
			}
		}
	}
	sort.SliceStable(foods, func(i, j int) bool { return foods[i].ID < foods[j].ID })
	if err := writeKept(path, foods); err != nil {
		return nil, err
	}
	for _, d := range datasets {
		_ = os.Remove(filepath.Join(dir, d.file))
	}
	return foods, nil
}

func readKept(path string) ([]*Food, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var foods []*Food
	if err := json.NewDecoder(gz).Decode(&foods); err != nil {
		return nil, err
	}
	if len(foods) == 0 {
		return nil, fmt.Errorf("%s holds no foods", path)
	}
	return foods, nil
}

func writeKept(path string, foods []*Food) error {
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	if err := json.NewEncoder(gz).Encode(foods); err != nil {
		f.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func sum(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

var downloads = &http.Client{Timeout: 30 * time.Minute}

func download(ctx context.Context, url, path, agent string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", agent)
	res, err := downloads.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(res.Body, 1<<30)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func readDataset(path, key string) ([]usdaFood, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, zf := range z.File {
		if !strings.HasSuffix(zf.Name, ".json") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		var doc map[string][]usdaFood
		err = json.NewDecoder(rc).Decode(&doc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return doc[key], nil
	}
	return nil, fmt.Errorf("%s: no JSON inside", path)
}

func convert(f usdaFood, source string) (*Food, bool) {
	byNumber := map[string]float64{}
	for _, n := range f.FoodNutrients {
		if n.Amount != nil {
			if _, seen := byNumber[n.Nutrient.Number]; !seen {
				byNumber[n.Nutrient.Number] = *n.Amount
			}
		}
	}
	out := &Food{ID: idPrefix + strconv.Itoa(f.FdcID), Name: strings.TrimSpace(f.Description), Source: source, Portions: []Portion{}}
	switch {
	case f.WweiaCategory != nil:
		out.Category = f.WweiaCategory.Description
	case f.FoodCategory != nil:
		out.Category = f.FoodCategory.Description
	}
	values := map[string]float64{}
	for _, n := range usdaNutrients {
		for _, num := range n.numbers {
			if a, ok := byNumber[num]; ok {
				values[n.key] = math.Round(a*100) / 100
				break
			}
		}
	}
	if _, ok := values["kcal"]; !ok {
		return nil, false
	}
	out.Per100g = FromMap(values)
	seen := map[string]bool{}
	for _, p := range f.FoodPortions {
		if p.GramWeight <= 0 {
			continue
		}
		label := portionLabel(source, p.Amount, p.Modifier, p.PortionDescription, p.MeasureUnit.Name)
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		out.Portions = append(out.Portions, Portion{Label: label, Grams: math.Round(p.GramWeight*10) / 10})
	}
	return out, true
}

func portionLabel(source string, amount float64, modifier, description, unit string) string {
	if source == "survey" {
		d := strings.TrimSpace(description)
		switch {
		case strings.HasPrefix(d, "Guideline amount"):
			return ""
		case strings.EqualFold(d, "Quantity not specified"):
			return "typical portion"
		}
		return d
	}
	if unit == "RACC" {
		return "1 serving"
	}
	parts := []string{}
	if amount > 0 {
		parts = append(parts, strconv.FormatFloat(amount, 'f', -1, 64))
	}
	if unit != "" && unit != "undetermined" {
		parts = append(parts, unit)
	}
	if m := strings.TrimSpace(modifier); m != "" {
		if _, err := strconv.Atoi(m); err != nil {
			parts = append(parts, m)
		}
	}
	if len(parts) < 2 {
		return ""
	}
	return strings.Join(parts, " ")
}
