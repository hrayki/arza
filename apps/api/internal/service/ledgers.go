package service

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/exercise"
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
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if month == "" {
		month = time.Now().UTC().Format("2006-01")
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, domain.Invalid("month", "expected YYYY-MM")
	}
	baseCur := s.GetSettingString(ctx, "currency", "USD")
	q := s.store.Q()
	hide := p.IsAI()
	items, err := q.AllOfTypes(ctx, hide, "money_account", "budget")
	if err != nil {
		return nil, err
	}
	subscriptions, err := q.Subscriptions(ctx, hide)
	if err != nil {
		return nil, err
	}
	txns, err := q.TransactionsInMonth(ctx, month, hide)
	if err != nil {
		return nil, err
	}
	totals, err := q.TransactionTotals(ctx, hide)
	if err != nil {
		return nil, err
	}
	items = append(items, subscriptions...)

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

	account := func(id string) *AccountBalance {
		aid, err := uuid.Parse(id)
		if err != nil {
			return nil
		}
		return acctMap[aid]
	}
	for _, t := range totals {
		if ab := account(t.Account); ab != nil {
			switch t.Kind {
			case "income":
				ab.Balance += t.Amount
			case "spending", "transfer":
				ab.Balance -= t.Amount
			}
		}
		if t.Kind == "transfer" {
			if ab := account(t.ToAccount); ab != nil {
				ab.Balance += t.Amount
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
		conv := convert(amt, cur, day)
		switch kind {
		case "spending":
			spent += conv
			catSpent[cat] += conv
		case "income":
			income += conv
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

const (
	recentWorkouts     = 50
	recentHealthDays   = 30
	recentMeasurements = 60
)

func (s *Service) TrainingSummary(ctx context.Context) (*TrainingSummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	q := s.store.Q()
	hide := p.IsAI()
	out := &TrainingSummary{}
	if out.RecentWorkouts, err = q.LatestByDate(ctx, "workout", hide, recentWorkouts); err != nil {
		return nil, err
	}
	if out.Routines, err = q.AllOfTypes(ctx, hide, "routine"); err != nil {
		return nil, err
	}
	if out.RecentHealth, err = q.LatestByDate(ctx, "health_day", hide, recentHealthDays); err != nil {
		return nil, err
	}
	if out.Measurements, err = q.LatestByDate(ctx, "measurement", hide, recentMeasurements); err != nil {
		return nil, err
	}
	if out.LatestWeight, err = q.LatestWeight(ctx, hide); err != nil {
		return nil, err
	}
	week, err := q.DatedSince(ctx, "workout", time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02"), hide)
	if err != nil {
		return nil, err
	}
	for _, w := range week {
		out.WorkoutsThisWeek++
		if v, ok := w.Properties["volume"].(float64); ok {
			out.VolumeThisWeek += v
		}
	}
	out.VolumeThisWeek = math.Round(out.VolumeThisWeek)
	return out, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
