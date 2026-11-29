package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/food"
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
	foodIndex       *food.Index
	push            push.Sender
	trays           *trayHub
	fileNudge       chan struct{}
	mu              sync.RWMutex
	httpClient      *http.Client
	updateMu        sync.Mutex
	updateCache     *UpdateInfo
	updateCheckedAt time.Time
	updateTrigger   func()
	leaseLost       atomic.Bool
	leaseLostHook   func()
	snapMu          sync.Mutex
	snapshotChanges int64
}

func New(cfg config.Config, st *store.Store, mgr *storage.Manager, hub *live.Hub, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	ua := "Arza/2.0 (+https://github.com/hrayki/arza)"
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
			&catalog.MusicBrainz{AppName: ua, Client: httpClient},
			&catalog.Web{AppName: ua, Client: httpClient},
		},
		cacher:     &media.Cacher{Store: mgr.Files(), UserAgent: ua, Client: httpClient},
		foodIndex:  &food.Index{},
		trays:      newTrayHub(),
		fileNudge:  make(chan struct{}, 1),
		httpClient: httpClient,
	}
	if cfg.PushRelay != "" && cfg.PushRelay != "off" {
		s.push = &push.Relay{URL: cfg.PushRelay}
	}
	return s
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
	"calorie_target":   true,
	"protein_target":   true,
	"weight_unit":      true,
	"hidden_ledgers":   true,
	"allow_computers":  true,
	"last_note_id":     true,
	"theme":            true,
	"s3_endpoint":      true,
	"s3_region":        true,
	"s3_bucket":        true,
	"s3_access_key_id": true,
	"s3_secret_key":    true,
}

var secretSettings = map[string]bool{
	"s3_secret_key": true,
}

func (s *Service) GetSettings(ctx context.Context) (map[string]any, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	raw, err := s.store.Q().GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"currency":        "USD",
		"time_zone":       "UTC",
		"hidden_ledgers":  []string{},
		"allow_computers": false,
		"storage_mode":    "local",
	}
	if s.storage.Remote() {
		out["storage_mode"] = "s3"
	}
	for k, v := range raw {
		if secretSettings[k] {
			out[k+"_set"] = v != nil && v != ""
			continue
		}
		out[k] = v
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
	if p.IsAI() && (secretSettings[key] || key == "allow_computers" || key == "s3_endpoint" || key == "s3_bucket" || key == "s3_access_key_id") {
		return domain.ErrForbidden
	}
	if err := s.store.Q().SetSetting(ctx, key, value); err != nil {
		return err
	}
	s.publish("settings", uuid.Nil, nil, "updated")
	return nil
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
	ua := "Arza/2.0 (+https://github.com/hrayki/arza)"
	since, _ := s.store.Q().LatestFXDate(ctx)
	if since == nil || time.Since(*since) > 48*time.Hour {
		if rates, err := opendata.Rates(ctx, ua, since); err == nil && len(rates) > 0 {
			_ = s.store.Q().SaveFXRates(ctx, rates)
		}
	}
	if foods, err := food.USDAFoods(ctx, s.storage.DataDir()+"/opendata", ua); err == nil && len(foods) > 0 {
		s.foodIndex.Set(foods)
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
	var n int64
	err := s.store.DB().QueryRowContext(ctx, "SELECT total_changes()").Scan(&n)
	return n, err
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
