package e2e

import (
	"context"
	"errors"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestSettingsRefuseValuesThatBreakPages(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	var ve *domain.ValidationError
	for key, value := range map[string]any{
		"time_zone":       "Mars/Base",
		"currency":        "Euros",
		"weight_unit":     "stone",
		"theme":           "neon",
		"allow_computers": "yes",
	} {
		if err := svc.UpdateSetting(ctx, key, value); !errors.As(err, &ve) {
			t.Errorf("%s = %v was accepted: %v", key, value, err)
		}
	}
	if err := svc.UpdateSetting(ctx, "currency", "eur"); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetSettingString(ctx, "currency", ""); got != "EUR" {
		t.Fatalf("currency stored as %q", got)
	}
	if err := svc.UpdateSetting(ctx, "time_zone", "Europe/Lisbon"); err != nil {
		t.Fatal(err)
	}

	if err := svc.Store().Q().SetSetting(context.Background(), "time_zone", "Mars/Base"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListSchedule(ctx, "", "", ""); err != nil {
		t.Fatalf("a time zone saved before validation breaks the schedule: %v", err)
	}
}
