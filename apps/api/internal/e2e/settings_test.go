package e2e

import (
	"context"
	"errors"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestSettingsRefuseValuesThatBreakPages(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	var ve *domain.ValidationError
	for _, wrong := range []service.SettingsChange{{TimeZone: new("Mars/Base")}, {Theme: new(service.Theme("neon"))}} {
		if err := svc.UpdateSettings(ctx, wrong); !errors.As(err, &ve) {
			t.Errorf("%+v was accepted: %v", domain.Fields(wrong), err)
		}
	}
	if err := svc.UpdateSettings(ctx, service.SettingsChange{TimeZone: new(" Europe/Lisbon ")}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetSettings(ctx); err != nil || got.TimeZone != "Europe/Lisbon" {
		t.Fatalf("settings: %+v %v", got, err)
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
			domain.Changes{Type: domain.SubjectSettings, Title: "Retired", Setting: "retired_setting", Before: true, After: false})
	})
	acts, err := svc.ListActivity(ctx, domain.ActivityFilter{}, 1, 0)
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
