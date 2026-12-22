package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Theme string

const (
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
	ThemeSystem Theme = "system"
)

func (Theme) Values() []string { return domain.Texts([]Theme{ThemeLight, ThemeDark, ThemeSystem}) }

type StorageMode string

const (
	StorageLocal StorageMode = "local"
	StorageS3    StorageMode = "s3"
)

func (StorageMode) Values() []string { return domain.Texts([]StorageMode{StorageLocal, StorageS3}) }

type Settings struct {
	TimeZone       string      `json:"time_zone,omitempty" doc:"The owner's IANA time zone. Missing until the first browser signs in."`
	Theme          Theme       `json:"theme,omitempty"`
	AllowAIUpdates bool        `json:"allow_ai_updates" doc:"Whether AI clients may install updates."`
	StorageMode    StorageMode `json:"storage_mode" doc:"Where files and snapshots go."`
	Version        string      `json:"version,omitempty" doc:"The version this server runs."`
}

type SettingsChange struct {
	TimeZone       *string `json:"time_zone,omitempty"`
	Theme          *Theme  `json:"theme,omitempty"`
	AllowAIUpdates *bool   `json:"allow_ai_updates,omitempty"`
}

type setting struct {
	label     string
	ownerOnly bool
	valid     func(value any) (any, error)
}

var knownSettings = map[string]setting{
	"time_zone":        {label: "Time zone", valid: validZone},
	"theme":            {label: "Theme", valid: validTheme},
	"allow_ai_updates": {label: "AI clients can install updates", ownerOnly: true, valid: validSwitch},
}

func (s *Service) GetSettings(ctx context.Context) (*Settings, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := view.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	set := domain.Read[Settings](raw)
	set.StorageMode, set.Version = StorageLocal, ""
	if s.storage.Remote() {
		set.StorageMode = StorageS3
	}
	return &set, nil
}

func (s *Service) settings(ctx context.Context) Settings {
	set, err := s.GetSettings(access.AsServer(ctx))
	if err != nil {
		s.log.Warn("read the settings", "err", err)
		return Settings{}
	}
	return *set
}

func (s *Service) ownersZone(ctx context.Context) *time.Location {
	return zoneIn(s.settings(ctx))
}

func zoneIn(set Settings) *time.Location {
	zone, err := time.LoadLocation(set.TimeZone)
	if err != nil {
		return time.UTC
	}
	return zone
}

func (s *Service) zoneFor(ctx context.Context, asked string) (*time.Location, error) {
	if s.settings(ctx).TimeZone != "" || asked == "" {
		return s.ownersZone(ctx), nil
	}
	zone, err := time.LoadLocation(asked)
	if err != nil {
		return nil, domain.Invalid("tz", "unknown time zone %q", asked)
	}
	return zone, nil
}

func (s *Service) UpdateSettings(ctx context.Context, change SettingsChange) error {
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		for key, value := range domain.Fields(change) {
			if err := changeSetting(ctx, tx, key, value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.announce(live.Settings, uuid.Nil, nil, live.Updated)
	return nil
}

func changeSetting(ctx context.Context, tx *store.Tx, key string, value any) error {
	set, known := knownSettings[key]
	if !known {
		return domain.Invalid("key", "unknown setting %q", key)
	}
	if set.ownerOnly && !tx.Who().IsOwner() {
		return domain.ErrForbidden
	}
	if value != nil {
		var err error
		if value, err = set.valid(value); err != nil {
			return err
		}
	}
	current, err := tx.GetSettings(ctx)
	if err != nil {
		return err
	}
	if err := tx.SetSetting(ctx, key, value); err != nil {
		return err
	}
	return tx.Record(ctx, nil, domain.ActionUpdated,
		domain.Changes{Type: domain.SubjectSettings, Title: set.label, Setting: key, Before: current[key], After: value})
}

func validSwitch(value any) (any, error) {
	if _, ok := value.(bool); !ok {
		return nil, domain.Invalid("allow_ai_updates", "expected true or false")
	}
	return value, nil
}

func validZone(value any) (any, error) {
	name, _ := value.(string)
	name = strings.TrimSpace(name)
	if name == "" || name == "Local" {
		return nil, domain.Invalid("time_zone", "expected an IANA time zone like Europe/Lisbon")
	}
	if _, err := time.LoadLocation(name); err != nil {
		return nil, domain.Invalid("time_zone", "unknown time zone %q; expected an IANA name like Europe/Lisbon", name)
	}
	return name, nil
}

func validTheme(value any) (any, error) {
	name, _ := value.(string)
	if themes := Theme("").Values(); !slices.Contains(themes, name) {
		return nil, domain.Invalid("theme", "expected one of: %s", strings.Join(themes, ", "))
	}
	return name, nil
}
