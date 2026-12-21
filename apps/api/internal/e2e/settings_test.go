package e2e

import (
	"context"
	"errors"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestSettingsRefuseValuesThatBreakPages(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	var ve *domain.ValidationError
	for key, value := range map[string]any{
		"time_zone":        "Mars/Base",
		"theme":            "neon",
		"allow_ai_updates": "yes",
	} {
		if err := svc.UpdateSetting(ctx, key, value); !errors.As(err, &ve) {
			t.Errorf("%s = %v was accepted: %v", key, value, err)
		}
	}
	if err := svc.UpdateSetting(ctx, "time_zone", " Europe/Lisbon "); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetSettingString(ctx, "time_zone", ""); got != "Europe/Lisbon" {
		t.Fatalf("time zone stored as %q", got)
	}

	asServer(t, svc, func(tx *store.Admin) error { return tx.SetSetting(context.Background(), "time_zone", "Mars/Base") })
	if _, err := svc.ListSchedule(ctx, "", "", ""); err != nil {
		t.Fatalf("a time zone saved before validation breaks the schedule: %v", err)
	}
}

func TestUndoRefusesASettingThatNoLongerExists(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	q := everything(svc)
	asServer(t, svc, func(tx *store.Admin) error {
		return tx.Record(ctx, nil, domain.ActionUpdated,
			map[string]any{"type": "settings", "title": "Retired", "setting": "retired_setting", "before": true, "after": false})
	})
	acts, err := svc.ListActivity(ctx, nil, "", 1, 0)
	if err != nil || len(acts) != 1 {
		t.Fatalf("list activity: %+v %v", acts, err)
	}

	var ve *domain.ValidationError
	if err := svc.UndoActivity(ctx, acts[0].ID); !errors.As(err, &ve) {
		t.Errorf("undoing a retired setting: %v, want a validation error", err)
	}

	stored, err := q.GetSettings(ctx)
	if err != nil || len(stored) != 0 {
		t.Fatalf("the refused undo wrote settings: %v %v", stored, err)
	}
	if act, err := q.GetActivity(ctx, acts[0].ID); err != nil || act.UndoneAt != nil {
		t.Fatalf("the refused undo was marked as done: %+v %v", act, err)
	}
}
