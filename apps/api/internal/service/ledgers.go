package service

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/exercise"
	"github.com/hrayki/arza/apps/api/internal/food"
	"github.com/hrayki/arza/apps/api/internal/recipe"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type MoneySummary struct {
	Month         string            `json:"month"`
	Currency      string            `json:"currency"`
	Spent         float64           `json:"spent"`
	Income        float64           `json:"income"`
	Net           float64           `json:"net"`
	TotalBudget   float64           `json:"total_budget"`
	LeftToSpend   float64           `json:"left_to_spend"`
	MonthlyBills  float64           `json:"monthly_bills"`
	Accounts      []AccountBalance  `json:"accounts"`
	Categories    []CategorySummary `json:"categories"`
	Subscriptions []SubscriptionRow `json:"subscriptions"`
}

type AccountBalance struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind"`
	Currency string    `json:"currency"`
	Balance  float64   `json:"balance"`
	Closed   bool      `json:"closed,omitempty"`
}

type CategorySummary struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Budget   float64 `json:"budget"`
}

type SubscriptionRow struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Cost     float64   `json:"cost"`
	Currency string    `json:"currency"`
	Repeat   string    `json:"repeat"`
	Monthly  float64   `json:"monthly"`
}

func (s *Service) MoneySummary(ctx context.Context, month string) (*MoneySummary, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	if month == "" {
		month = time.Now().UTC().Format("2006-01")
	}
	baseCur := s.GetSettingString(ctx, "currency", "USD")
	items, err := s.store.Q().ListEntities(ctx, store.ListFilter{
		Types: []string{"money_account", "transaction", "budget", "event"},
		Limit: 500,
	})
	if err != nil {
		return nil, err
	}

	convert := func(amount float64, cur, day string) float64 {
		if cur == "" || cur == baseCur {
			return amount
		}
		if rate, ok := s.store.Q().FXRate(ctx, cur, baseCur, day); ok {
			return amount * rate
		}
		return amount
	}

	acctMap := map[uuid.UUID]*AccountBalance{}
	var txns []domain.EntitySummary
	catSpent := map[string]float64{}
	catBudget := map[string]float64{}
	var subs []SubscriptionRow
	var monthlyBills float64

	for _, it := range items {
		switch it.Type {
		case "money_account":
			cur, _ := it.Properties["currency"].(string)
			if cur == "" {
				cur = baseCur
			}
			openBal, _ := it.Properties["opening_balance"].(float64)
			kind, _ := it.Properties["kind"].(string)
			closed, _ := it.Properties["closed"].(bool)
			acctMap[it.ID] = &AccountBalance{
				ID: it.ID, Title: it.Title, Kind: kind, Currency: cur, Balance: openBal, Closed: closed,
			}
		case "transaction":
			txns = append(txns, it)
		case "budget":
			cat, _ := it.Properties["category"].(string)
			amt, _ := it.Properties["amount"].(float64)
			cur, _ := it.Properties["currency"].(string)
			catBudget[cat] += convert(amt, cur, month+"-01")
		case "event":
			if sub, _ := it.Properties["subscription"].(bool); sub {
				cost, _ := it.Properties["cost"].(float64)
				cur, _ := it.Properties["currency"].(string)
				if cur == "" {
					cur = baseCur
				}
				rep, _ := it.Properties["repeat"].(string)
				every, _ := it.Properties["repeat_every"].(float64)
				if every < 1 {
					every = 1
				}
				mCost := convert(cost, cur, time.Now().UTC().Format("2006-01-02"))
				switch rep {
				case "yearly":
					mCost /= 12 * every
				case "weekly":
					mCost = mCost * 52 / (12 * every)
				case "daily":
					mCost = mCost * 30 / every
				default:
					mCost /= every
				}
				monthlyBills += mCost
				subs = append(subs, SubscriptionRow{
					ID: it.ID, Title: it.Title, Cost: cost, Currency: cur, Repeat: rep, Monthly: round2(mCost),
				})
			}
		}
	}

	var spent, income float64
	for _, tx := range txns {
		amt, _ := tx.Properties["amount"].(float64)
		cur, _ := tx.Properties["currency"].(string)
		if cur == "" {
			cur = baseCur
		}
		kind, _ := tx.Properties["kind"].(string)
		if kind == "" {
			kind = "spending"
		}
		day, _ := tx.Properties["date"].(string)
		cat, _ := tx.Properties["category"].(string)
		if cat == "" {
			cat = "Uncategorised"
		}
		if aidStr, ok := tx.Properties["account"].(string); ok {
			if aid, err := uuid.Parse(aidStr); err == nil {
				if ab, ok := acctMap[aid]; ok {
					switch kind {
					case "income":
						ab.Balance += amt
					case "spending", "transfer":
						ab.Balance -= amt
					}
				}
			}
		}
		if kind == "transfer" {
			if tidStr, ok := tx.Properties["to_account"].(string); ok {
				if tid, err := uuid.Parse(tidStr); err == nil {
					if ab, ok := acctMap[tid]; ok {
						ab.Balance += amt
					}
				}
			}
		}
		if strings.HasPrefix(day, month) {
			conv := convert(amt, cur, day)
			switch kind {
			case "spending":
				spent += conv
				catSpent[cat] += conv
			case "income":
				income += conv
			}
		}
	}

	var accounts []AccountBalance
	for _, a := range acctMap {
		a.Balance = round2(a.Balance)
		accounts = append(accounts, *a)
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].Title < accounts[j].Title })

	allCats := map[string]bool{}
	for c := range catSpent {
		allCats[c] = true
	}
	for c := range catBudget {
		allCats[c] = true
	}
	var categories []CategorySummary
	var totalBudget float64
	for c := range allCats {
		b := round2(catBudget[c])
		totalBudget += b
		categories = append(categories, CategorySummary{Category: c, Spent: round2(catSpent[c]), Budget: b})
	}
	sort.Slice(categories, func(i, j int) bool { return categories[i].Spent > categories[j].Spent })

	return &MoneySummary{
		Month:         month,
		Currency:      baseCur,
		Spent:         round2(spent),
		Income:        round2(income),
		Net:           round2(income - spent),
		TotalBudget:   round2(totalBudget),
		LeftToSpend:   round2(totalBudget - spent),
		MonthlyBills:  round2(monthlyBills),
		Accounts:      accounts,
		Categories:    categories,
		Subscriptions: subs,
	}, nil
}

type FoodSearchResult struct {
	ID      string  `json:"id"`
	Source  string  `json:"source"`
	Name    string  `json:"name"`
	Brand   string  `json:"brand,omitempty"`
	Barcode string  `json:"barcode,omitempty"`
	Serving string  `json:"serving,omitempty"`
	Grams   float64 `json:"grams,omitempty"`
	Kcal    float64 `json:"kcal"`
	Protein float64 `json:"protein"`
	Carbs   float64 `json:"carbs"`
	Fat     float64 `json:"fat"`
	Fiber   float64 `json:"fiber,omitempty"`
	Sugar   float64 `json:"sugar,omitempty"`
	SatFat  float64 `json:"sat_fat,omitempty"`
	Sodium  float64 `json:"sodium,omitempty"`
}

func (s *Service) LookupFood(ctx context.Context, query, barcode string) ([]FoodSearchResult, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	out := []FoodSearchResult{}
	personal, _ := s.store.Q().ListEntities(ctx, store.ListFilter{Types: []string{"food", "recipe"}, Limit: 200})
	ql := strings.ToLower(strings.TrimSpace(query))
	bc := strings.TrimSpace(barcode)
	for _, it := range personal {
		itBC, _ := it.Properties["barcode"].(string)
		if bc != "" && itBC == bc {
			out = append(out, entityToFoodResult(it))
			continue
		}
		if ql != "" && strings.Contains(strings.ToLower(it.Title), ql) {
			out = append(out, entityToFoodResult(it))
		}
	}
	if bc != "" {
		if prod, err := food.Product(ctx, bc); err == nil && prod != nil {
			out = append(out, FoodSearchResult{
				ID: prod.ID, Source: "openfoodfacts", Name: prod.Name, Brand: prod.Brand, Barcode: bc,
				Grams: 100, Kcal: fval(prod.Per100g.Kcal), Protein: fval(prod.Per100g.Protein),
				Carbs: fval(prod.Per100g.Carbs), Fat: fval(prod.Per100g.Fat), Fiber: fval(prod.Per100g.Fiber),
				Sugar: fval(prod.Per100g.Sugar), SatFat: fval(prod.Per100g.SatFat), Sodium: fval(prod.Per100g.Sodium),
			})
		}
	}
	if ql != "" {
		for _, f := range s.foodIndex.Search(ql, 15) {
			out = append(out, FoodSearchResult{
				ID: f.ID, Source: "usda", Name: f.Name, Brand: f.Brand,
				Grams: 100, Kcal: fval(f.Per100g.Kcal), Protein: fval(f.Per100g.Protein),
				Carbs: fval(f.Per100g.Carbs), Fat: fval(f.Per100g.Fat), Fiber: fval(f.Per100g.Fiber),
				Sugar: fval(f.Per100g.Sugar), SatFat: fval(f.Per100g.SatFat), Sodium: fval(f.Per100g.Sodium),
			})
		}
	}
	return out, nil
}

func fval(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func entityToFoodResult(it domain.EntitySummary) FoodSearchResult {
	fnum := func(k string) float64 { v, _ := it.Properties[k].(float64); return v }
	fstr := func(k string) string { v, _ := it.Properties[k].(string); return v }
	return FoodSearchResult{
		ID: it.ID.String(), Source: it.Type, Name: it.Title,
		Brand: fstr("brand"), Barcode: fstr("barcode"), Serving: fstr("serving"),
		Grams: fnum("serving_grams"), Kcal: fnum("kcal"), Protein: fnum("protein"),
		Carbs: fnum("carbs"), Fat: fnum("fat"), Fiber: fnum("fiber"),
		Sugar: fnum("sugar"), SatFat: fnum("sat_fat"), Sodium: fnum("sodium"),
	}
}

type FoodDaySummary struct {
	Date          string                 `json:"date"`
	Kcal          float64                `json:"kcal"`
	Protein       float64                `json:"protein"`
	Carbs         float64                `json:"carbs"`
	Fat           float64                `json:"fat"`
	Fiber         float64                `json:"fiber"`
	CalorieTarget float64                `json:"calorie_target"`
	ProteinTarget float64                `json:"protein_target"`
	Meals         []domain.EntitySummary `json:"meals"`
}

func (s *Service) FoodDaySummary(ctx context.Context, date string) (*FoodDaySummary, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	allMeals, err := s.store.Q().ListEntities(ctx, store.ListFilter{Types: []string{"meal"}, Limit: 500})
	if err != nil {
		return nil, err
	}
	settings, _ := s.store.Q().GetSettings(ctx)
	calTarget, _ := settings["calorie_target"].(float64)
	if calTarget <= 0 {
		calTarget = 2000
	}
	proTarget, _ := settings["protein_target"].(float64)
	if proTarget <= 0 {
		proTarget = 140
	}
	out := &FoodDaySummary{
		Date: date, CalorieTarget: calTarget, ProteinTarget: proTarget, Meals: []domain.EntitySummary{},
	}
	for _, m := range allMeals {
		if d, _ := m.Properties["date"].(string); d != date {
			continue
		}
		out.Meals = append(out.Meals, m)
		if v, ok := m.Properties["kcal"].(float64); ok {
			out.Kcal += v
		}
		if v, ok := m.Properties["protein"].(float64); ok {
			out.Protein += v
		}
		if v, ok := m.Properties["carbs"].(float64); ok {
			out.Carbs += v
		}
		if v, ok := m.Properties["fat"].(float64); ok {
			out.Fat += v
		}
		if v, ok := m.Properties["fiber"].(float64); ok {
			out.Fiber += v
		}
	}
	out.Kcal = math.Round(out.Kcal)
	out.Protein = round1(out.Protein)
	out.Carbs = round1(out.Carbs)
	out.Fat = round1(out.Fat)
	out.Fiber = round1(out.Fiber)
	return out, nil
}

func (s *Service) ImportRecipe(ctx context.Context, rawURL string) (*domain.Entity, error) {
	if _, err := writer(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, domain.Invalid("url", "invalid url")
	}
	req.Header.Set("User-Agent", "Arza/2.0 (+https://github.com/hrayki/arza)")
	res, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch recipe: status %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	rec, err := recipe.Parse(string(raw))
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	if len(rec.Ingredients) > 0 {
		b.WriteString("## Ingredients\n\n")
		for _, ing := range rec.Ingredients {
			b.WriteString("- " + ing + "\n")
		}
		b.WriteString("\n")
	}
	if len(rec.Sections) > 0 {
		b.WriteString("## Steps\n\n")
		n := 1
		for _, sec := range rec.Sections {
			if sec.Name != "" {
				b.WriteString("### " + sec.Name + "\n\n")
			}
			for _, st := range sec.Steps {
				b.WriteString(fmt.Sprintf("%d. %s\n", n, strings.TrimSpace(st)))
				n++
			}
			b.WriteString("\n")
		}
	}
	body := strings.TrimSpace(b.String())
	props := map[string]any{
		"status":     "want_to_try",
		"source_url": rawURL,
	}
	if rec.Yield != "" {
		props["servings"] = rec.Yield
	}
	if rec.PrepMinutes > 0 {
		props["prep_minutes"] = rec.PrepMinutes
	}
	if rec.CookMinutes > 0 {
		props["cook_minutes"] = rec.CookMinutes
	}
	if rec.TotalMinutes > 0 {
		props["total_minutes"] = rec.TotalMinutes
	}
	if rec.Cuisine != "" {
		props["cuisine"] = rec.Cuisine
	}
	if rec.Course != "" {
		props["course"] = rec.Course
	}
	if rec.Image != "" {
		props["image"] = rec.Image
	}
	return s.CreateEntity(ctx, CreateEntityInput{
		Type: "recipe", Title: rec.Name, Body: &body, Properties: props,
	})
}

func (s *Service) SearchExercises(query string, limit int) []exercise.Exercise {
	return exercise.Search(query, limit)
}

type TrainingSummary struct {
	WorkoutsThisWeek int                    `json:"workouts_this_week"`
	VolumeThisWeek   float64                `json:"volume_this_week"`
	LatestWeight     *float64               `json:"latest_weight,omitempty"`
	RecentWorkouts   []domain.EntitySummary `json:"recent_workouts"`
	Routines         []domain.EntitySummary `json:"routines"`
	RecentHealth     []domain.EntitySummary `json:"recent_health"`
	Measurements     []domain.EntitySummary `json:"measurements"`
}

func (s *Service) TrainingSummary(ctx context.Context) (*TrainingSummary, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	items, err := s.store.Q().ListEntities(ctx, store.ListFilter{
		Types: []string{"workout", "routine", "health_day", "measurement"},
		Limit: 200,
	})
	if err != nil {
		return nil, err
	}
	weekAgo := time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02")
	out := &TrainingSummary{
		RecentWorkouts: []domain.EntitySummary{},
		Routines:       []domain.EntitySummary{},
		RecentHealth:   []domain.EntitySummary{},
		Measurements:   []domain.EntitySummary{},
	}
	for _, it := range items {
		switch it.Type {
		case "workout":
			out.RecentWorkouts = append(out.RecentWorkouts, it)
			if d, _ := it.Properties["date"].(string); d >= weekAgo {
				out.WorkoutsThisWeek++
				if v, ok := it.Properties["volume"].(float64); ok {
					out.VolumeThisWeek += v
				}
			}
		case "routine":
			out.Routines = append(out.Routines, it)
		case "health_day":
			out.RecentHealth = append(out.RecentHealth, it)
		case "measurement":
			out.Measurements = append(out.Measurements, it)
			if out.LatestWeight == nil {
				if w, ok := it.Properties["weight"].(float64); ok && w > 0 {
					v := w
					out.LatestWeight = &v
				}
			}
		}
	}
	out.VolumeThisWeek = math.Round(out.VolumeThisWeek)
	return out, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round1(v float64) float64 { return math.Round(v*10) / 10 }
