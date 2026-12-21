package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/netguard"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Service struct {
	cfg             config.Config
	library         *access.Library
	storage         *storage.Manager
	hub             *live.Hub
	log             *slog.Logger
	catalogs        []catalog.Provider
	cacher          *media.Cacher
	push            push.Sender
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
		library: access.New(st),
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

func (s *Service) Storage() *storage.Manager { return s.storage }
func (s *Service) Config() config.Config     { return s.cfg }

func (s *Service) Events(ctx context.Context) (<-chan live.Event, func(), error) {
	if _, err := access.Owner(ctx); err != nil {
		return nil, nil, err
	}
	events, stop := s.hub.Subscribe()
	return events, stop, nil
}

func (s *Service) StartBackground(ctx context.Context) {
	if err := s.EnsureBuiltins(ctx); err != nil {
		s.log.Error("create the built-in folders", "err", err)
	}
	go s.runFileIndexer(ctx)
	go s.runReminders(ctx)
	go s.runSnapshots(ctx)
	go s.runLease(ctx)
	go s.runMaintenance(ctx)
	go s.runMediaRefresh(ctx)
}

func (s *Service) EnsureBuiltins(ctx context.Context) error {
	return s.library.Server(ctx, func(tx *store.Admin) error {
		for _, b := range []struct{ key, title string }{{"music", "Music"}, {"photos", "Photos"}} {
			if _, err := tx.BuiltinFolder(ctx, b.key); err == nil {
				continue
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if err := tx.InsertEntity(ctx, &domain.Entity{
				ID: domain.NewID(), Type: "file_folder", Title: b.title,
				Properties: map[string]any{}, Metadata: map[string]any{"builtin": b.key},
			}); err != nil {
				return err
			}
		}
		return nil
	})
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
	"time_zone":        true,
	"allow_ai_updates": true,
	"theme":            true,
}

var ownerOnlySettings = map[string]bool{"allow_ai_updates": true}

func (s *Service) GetSettings(ctx context.Context) (map[string]any, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := view.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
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

func (s *Service) setting(ctx context.Context, key string) any {
	settings, err := s.GetSettings(access.AsServer(ctx))
	if err != nil {
		s.log.Warn("read a setting", "key", key, "err", err)
	}
	return settings[key]
}

func (s *Service) GetSettingBool(ctx context.Context, key string) bool {
	on, _ := s.setting(ctx, key).(bool)
	return on
}

func (s *Service) GetSettingString(ctx context.Context, key, fallback string) string {
	if v, ok := s.setting(ctx, key).(string); ok && v != "" {
		return v
	}
	return fallback
}

func (s *Service) UpdateSetting(ctx context.Context, key string, value any) error {
	who, err := access.Writer(ctx)
	if err != nil {
		return err
	}
	if !allowedSettings[key] {
		return domain.Invalid("key", "unknown setting %q", key)
	}
	if ownerOnlySettings[key] && !who.IsOwner() {
		return domain.ErrForbidden
	}
	value, err = validSetting(key, value)
	if err != nil {
		return err
	}
	err = s.library.Change(ctx, func(tx *store.Tx) error {
		current, err := tx.GetSettings(ctx)
		if err != nil {
			return err
		}
		if err := tx.SetSetting(ctx, key, value); err != nil {
			return err
		}
		return tx.Record(ctx, nil, domain.ActionUpdated,
			map[string]any{"type": "settings", "title": settingLabels[key], "setting": key, "before": current[key], "after": value})
	})
	if err != nil {
		return err
	}
	s.publish("settings", uuid.Nil, nil, "updated")
	return nil
}

var settingLabels = map[string]string{
	"time_zone":        "Time zone",
	"allow_ai_updates": "AI clients can install updates",
	"theme":            "Theme",
}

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
	case "time_zone":
		if str == "" || str == "Local" {
			return nil, domain.Invalid("value", "expected an IANA time zone like Europe/Lisbon")
		}
		if _, err := time.LoadLocation(str); err != nil {
			return nil, domain.Invalid("value", "unknown time zone %q; expected an IANA name like Europe/Lisbon", str)
		}
	case "theme":
		if str != "light" && str != "dark" && str != "system" {
			return nil, domain.Invalid("value", "theme is light, dark or system")
		}
	}
	return str, nil
}

const (
	snapshotCheckEvery = 15 * time.Second
	snapshotQuietFor   = 30 * time.Second
	snapshotMaxDelay   = 2 * time.Minute
	leaseTouchEvery    = 30 * time.Second
)

func (s *Service) OnLeaseLost(f func()) { s.leaseLostHook = f }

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
		n, err := s.library.Changes(ctx)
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
	n, err := s.library.Changes(ctx)
	if err != nil {
		return err
	}
	if n == s.snapshotChanges {
		return nil
	}
	if _, err := s.storage.WriteSnapshot(ctx, s.library.ForSnapshot(), label); err != nil {
		return err
	}
	s.snapshotChanges = n
	_ = s.storage.PruneSnapshots(ctx)
	return nil
}

func (s *Service) Snapshot(ctx context.Context, path string) (string, error) {
	if err := access.Console(ctx); err != nil {
		return "", err
	}
	if path == "" {
		return s.storage.WriteSnapshot(ctx, s.library.ForSnapshot(), "manual")
	}
	return path, db.Snapshot(ctx, s.library.ForSnapshot(), path)
}

func (s *Service) CountItems(ctx context.Context) (counts map[string]int, err error) {
	err = s.library.Console(ctx, func(tx *store.Admin) error {
		counts, err = tx.EntityCounts(ctx)
		return err
	})
	return counts, err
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
