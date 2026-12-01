package e2e

import (
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestMoneySummaryCountsEveryTransaction(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	acct, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "money_account", Title: "Checking",
		Properties: map[string]any{"opening_balance": 1000, "currency": "USD"}})
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "money_account", Title: "Private", Locked: true,
		Properties: map[string]any{"opening_balance": 50, "currency": "USD"}})
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	for range 510 {
		if _, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "transaction", Title: "Coffee", Properties: map[string]any{
			"amount": 1, "currency": "USD", "kind": "spending", "date": today, "account": acct.ID.String(),
		}}); err != nil {
			t.Fatal(err)
		}
	}

	sum, err := svc.MoneySummary(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Spent != 510 {
		t.Fatalf("spent %v of 510", sum.Spent)
	}
	balances := map[string]float64{}
	for _, a := range sum.Accounts {
		balances[a.Title] = a.Balance
	}
	if b, ok := balances["Checking"]; !ok || b != 490 {
		t.Fatalf("accounts %v, want Checking at 490", balances)
	}
	if _, ok := balances["Private"]; !ok {
		t.Fatalf("the owner doesn't see their locked account")
	}

	aiSum, err := svc.MoneySummary(aiCtx("client"), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range aiSum.Accounts {
		if a.ID == hidden.ID {
			t.Fatalf("an AI client sees a locked account")
		}
	}
}

func TestScheduleHidesLockedItemsFromAI(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	today := time.Now().UTC().Format("2006-01-02")
	for _, locked := range []bool{false, true} {
		if _, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "task", Title: "Call", Locked: locked,
			Properties: map[string]any{"due_date": today}}); err != nil {
			t.Fatal(err)
		}
	}
	mine, err := svc.ListSchedule(ctx, today, today, "UTC")
	if err != nil || len(mine) != 2 {
		t.Fatalf("owner sees %d of 2 tasks: %v", len(mine), err)
	}
	theirs, err := svc.ListSchedule(aiCtx("client"), today, today, "UTC")
	if err != nil || len(theirs) != 1 {
		t.Fatalf("an AI client sees %d tasks, want 1: %v", len(theirs), err)
	}
}
