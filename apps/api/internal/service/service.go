package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/netguard"
	"github.com/hrayki/arza/apps/api/internal/opendata"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Service struct {
	cfg             config.Config
	store           *store.Store
	storage         *storage.Manager
	hub             *live.Hub
	log             *slog.Logger
	catalogs        []catalog.Provider
	cacher          *media.Cacher
	push            push.Sender
	trays           *trayHub
	fileNudge       chan struct{}
	indexMu         sync.Mutex
	httpClient      *http.Client
	updateMu        sync.Mutex
	updateCache     *UpdateInfo
	updateCheckedAt time.Time
	updateTrigger   func()
	codeMu          sync.Mutex
	codeTries       map[string]int
	leaseLost       atomic.Bool
	leaseLostHook   func()
	snapMu          sync.Mutex
	snapshotChanges int64
}

func New(cfg config.Config, st *store.Store, mgr *storage.Manager, hub *live.Hub, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	ua := userAgent(cfg.Version)
	var httpClient *http.Client
	if cfg.AllowPrivateNetwork {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	} else {
		httpClient = netguard.Client(30 * time.Second)
	}
	s := &Service{
		cfg:     cfg,
		store:   st,
		storage: mgr,
		hub:     hub,
		log:     log,
		catalogs: []catalog.Provider{
			&catalog.OpenLibrary{AppName: ua, Client: httpClient},
			&catalog.Wikipedia{AppName: ua, Client: httpClient},
			&catalog.TVmaze{AppName: ua, Client: httpClient},
			&catalog.ApplePodcasts{AppName: ua, Client: httpClient},
			&catalog.Web{AppName: ua, Client: httpClient},
		},
		cacher:     &media.Cacher{Store: mgr.Files(), UserAgent: ua, Client: httpClient},
		trays:      newTrayHub(),
		fileNudge:  make(chan struct{}, 1),
		codeTries:  map[string]int{},
		httpClient: httpClient,
	}
	if cfg.PushRelay != "" && cfg.PushRelay != "off" {
		s.push = &push.Relay{URL: cfg.PushRelay}
	}
	return s
}

func userAgent(version string) string {
	if version == "" {
		version = "dev"
	}
	return "Arza/" + version + " (+https://github.com/hrayki/arza)"
}

func (s *Service) Store() *store.Store       { return s.store }
func (s *Service) Storage() *storage.Manager { return s.storage }
func (s *Service) Hub() *live.Hub            { return s.hub }
func (s *Service) Config() config.Config     { return s.cfg }

func (s *Service) StartBackground(ctx context.Context) {
	_ = s.EnsureBuiltins(ctx)
	go s.runFileIndexer(ctx)
	go s.runReminders(ctx)
	go s.runOpenData(ctx)
	go s.runSnapshots(ctx)
	go s.runLease(ctx)
	go s.runMaintenance(ctx)
	go s.runMediaRefresh(ctx)
}

func (s *Service) EnsureBuiltins(ctx context.Context) error {
	for _, b := range []struct {
		key, title string
	}{
		{"music", "Music"},
		{"photos", "Photos"},
	} {
		if _, err := s.store.Q().BuiltinFolder(ctx, b.key); err == nil {
			continue
		}
		e := &domain.Entity{
			ID:         domain.NewID(),
			Type:       "file_folder",
			Title:      b.title,
			Properties: map[string]any{},
			Metadata:   map[string]any{"builtin": b.key},
		}
		if err := s.store.Q().InsertEntity(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

func principal(ctx context.Context) (domain.Principal, error) {
	p, ok := domain.PrincipalFrom(ctx)
	if !ok {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	return p, nil
}

func writer(ctx context.Context) (domain.Principal, error) {
	p, err := principal(ctx)
	if err != nil {
		return domain.Principal{}, err
	}
	if !p.CanWrite {
		return domain.Principal{}, domain.ErrForbidden
	}
	return p, nil
}

func owner(ctx context.Context) (domain.Principal, error) {
	p, err := principal(ctx)
	if err != nil {
		return domain.Principal{}, err
	}
	if p.Actor.Kind != domain.ActorUser {
		return domain.Principal{}, domain.ErrForbidden
	}
	return p, nil
}

func (s *Service) publish(typ string, id uuid.UUID, parentID *uuid.UUID, action string) {
	if s.hub == nil {
		return
	}
	ev := live.Event{Type: typ, Action: action}
	if id != uuid.Nil {
		ev.ID = id.String()
	}
	if parentID != nil {
		ev.ParentID = parentID.String()
	}
	s.hub.Publish(ev)
}

var allowedSettings = map[string]bool{
	"currency":         true,
	"time_zone":        true,
	"weight_unit":      true,
	"allow_computers":  true,
	"allow_ai_updates": true,
	"theme":            true,
}

var ownerOnlySettings = map[string]bool{"allow_computers": true, "allow_ai_updates": true}

func (s *Service) GetSettings(ctx context.Context) (map[string]any, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	raw, err := s.store.Q().GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"currency":         "USD",
		"allow_computers":  false,
		"allow_ai_updates": false,
		"storage_mode":     "local",
	}
	if s.storage.Remote() {
		out["storage_mode"] = "s3"
	}
	for k, v := range raw {
		if allowedSettings[k] {
			out[k] = v
		}
	}
	return out, nil
}

func (s *Service) GetSettingBool(ctx context.Context, key string) bool {
	raw, err := s.store.Q().GetSettings(ctx)
	if err != nil {
		return false
	}
	b, _ := raw[key].(bool)
	return b
}

func (s *Service) GetSettingString(ctx context.Context, key, fallback string) string {
	raw, err := s.store.Q().GetSettings(ctx)
	if err != nil {
		return fallback
	}
	if v, ok := raw[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func (s *Service) UpdateSetting(ctx context.Context, key string, value any) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if !allowedSettings[key] {
		return domain.Invalid("key", "unknown setting %q", key)
	}
	if p.IsAI() && ownerOnlySettings[key] {
		return domain.ErrForbidden
	}
	value, err = validSetting(key, value)
	if err != nil {
		return err
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		current, err := q.GetSettings(ctx)
		if err != nil {
			return err
		}
		if err := q.SetSetting(ctx, key, value); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action:  domain.ActionUpdated,
			Changes: map[string]any{"type": "settings", "title": settingLabels[key], "setting": key, "before": current[key], "after": value},
		})
	})
	if err != nil {
		return err
	}
	s.publish("settings", uuid.Nil, nil, "updated")
	return nil
}

var settingLabels = map[string]string{
	"currency":         "Currency",
	"time_zone":        "Time zone",
	"weight_unit":      "Weight unit",
	"allow_computers":  "Can use my computers",
	"allow_ai_updates": "AI clients can install updates",
	"theme":            "Theme",
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func validSetting(key string, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if ownerOnlySettings[key] {
		if _, ok := value.(bool); !ok {
			return nil, domain.Invalid("value", "%s is true or false", key)
		}
		return value, nil
	}
	str, ok := value.(string)
	if !ok {
		return nil, domain.Invalid("value", "%s takes text", key)
	}
	str = strings.TrimSpace(str)
	switch key {
	case "currency":
		str = strings.ToUpper(str)
		if !currencyCode.MatchString(str) {
			return nil, domain.Invalid("value", "expected a three-letter ISO 4217 code like USD or EUR, got %q", str)
		}
	case "time_zone":
		if str == "" || str == "Local" {
			return nil, domain.Invalid("value", "expected an IANA time zone like Europe/Lisbon")
		}
		if _, err := time.LoadLocation(str); err != nil {
			return nil, domain.Invalid("value", "unknown time zone %q; expected an IANA name like Europe/Lisbon", str)
		}
	case "weight_unit":
		if str != "kg" && str != "lb" {
			return nil, domain.Invalid("value", "weight_unit is kg or lb")
		}
	case "theme":
		if str != "light" && str != "dark" && str != "system" {
			return nil, domain.Invalid("value", "theme is light, dark or system")
		}
	}
	return str, nil
}

func (s *Service) runOpenData(ctx context.Context) {
	s.refreshOpenData(ctx)
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.refreshOpenData(ctx)
		}
	}
}

func (s *Service) refreshOpenData(ctx context.Context) {
	ua := userAgent(s.cfg.Version)
	since, _ := s.store.Q().LatestFXDate(ctx)
	if since == nil || time.Since(*since) > 48*time.Hour {
		if rates, err := opendata.Rates(ctx, ua, since); err == nil && len(rates) > 0 {
			_ = s.store.Q().SaveFXRates(ctx, rates)
		}
	}
}

const (
	snapshotCheckEvery = 15 * time.Second
	snapshotQuietFor   = 30 * time.Second
	snapshotMaxDelay   = 2 * time.Minute
	leaseTouchEvery    = 30 * time.Second
)

func (s *Service) OnLeaseLost(f func()) { s.leaseLostHook = f }

func (s *Service) changeCount(ctx context.Context) (int64, error) {
	quiet := s.store.QuietChanges()
	var n int64
	err := s.store.DB().QueryRowContext(ctx, "SELECT total_changes()").Scan(&n)
	return n - quiet, err
}

func (s *Service) runLease(ctx context.Context) {
	if !s.storage.Remote() {
		return
	}
	tick := time.NewTicker(leaseTouchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			err := s.storage.TouchLease(ctx)
			if errors.Is(err, storage.ErrLeaseLost) {
				s.leaseLost.Store(true)
				s.log.Error("another server took over the storage bucket; stopping without further snapshots")
				if s.leaseLostHook != nil {
					s.leaseLostHook()
				}
				return
			}
			if err != nil {
				s.log.Warn("lease refresh failed", "err", err)
			}
		}
	}
}

func (s *Service) runSnapshots(ctx context.Context) {
	if !s.storage.Remote() {
		return
	}
	tick := time.NewTicker(snapshotCheckEvery)
	defer tick.Stop()
	var seen int64
	var lastChange, dirtySince time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if s.leaseLost.Load() {
			return
		}
		n, err := s.changeCount(ctx)
		if err != nil {
			continue
		}
		now := time.Now()
		if n != seen {
			seen = n
			lastChange = now
			if dirtySince.IsZero() {
				dirtySince = now
			}
		}
		if dirtySince.IsZero() || (now.Sub(lastChange) < snapshotQuietFor && now.Sub(dirtySince) < snapshotMaxDelay) {
			continue
		}
		if err := s.writeRemoteSnapshot(ctx, "auto"); err != nil {
			s.log.Warn("remote snapshot failed", "err", err)
			continue
		}
		dirtySince = time.Time{}
	}
}

func (s *Service) writeRemoteSnapshot(ctx context.Context, label string) error {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	n, err := s.changeCount(ctx)
	if err != nil {
		return err
	}
	if n == s.snapshotChanges {
		return nil
	}
	if _, err := s.storage.WriteSnapshot(ctx, s.store.DB(), label); err != nil {
		return err
	}
	s.snapshotChanges = n
	_ = s.storage.PruneSnapshots(ctx)
	return nil
}

func (s *Service) Shutdown(ctx context.Context) error {
	if !s.storage.Remote() || s.leaseLost.Load() {
		return nil
	}
	if err := s.writeRemoteSnapshot(ctx, "shutdown"); err != nil {
		return fmt.Errorf("final snapshot: %w", err)
	}
	return s.storage.ReleaseLease(ctx)
}
