package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/config"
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
	blobs           *blobs
	oneFile         oneAtATime
	importing       sync.Mutex
	httpClient      *http.Client
	updateMu        sync.Mutex
	updateCache     *UpdateInfo
	updateCheckedAt time.Time
	updateTrigger   func()
	codeMu          sync.Mutex
	codeTries       map[string]int
	sessionsChanged bell
	streams         context.Context
	endStreams      context.CancelFunc
	background      sync.WaitGroup
	saveMu          sync.Mutex
	saved           *store.Mark
}

func New(cfg config.Config, st *store.Store, mgr *storage.Manager, hub *live.Hub, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	ua := userAgent(cfg.Version)
	httpClient := outsideClient(cfg, 30*time.Second)
	s := &Service{
		cfg:        cfg,
		library:    access.New(st),
		storage:    mgr,
		hub:        hub,
		log:        log,
		catalogs:   catalog.Providers(ua, httpClient),
		cacher:     &media.Cacher{Store: mgr.Files(), UserAgent: ua, Client: httpClient},
		fileNudge:  make(chan struct{}, 1),
		codeTries:  map[string]int{},
		httpClient: httpClient,
	}
	s.blobs = newBlobs(mgr.Files(), s.library, log)
	s.streams, s.endStreams = context.WithCancel(context.Background())
	if cfg.PushRelay != "" && cfg.PushRelay != "off" {
		s.push = &push.Relay{URL: cfg.PushRelay}
	}
	return s
}

func outsideClient(cfg config.Config, timeout time.Duration) *http.Client {
	if cfg.AllowPrivateNetwork {
		return &http.Client{Timeout: timeout}
	}
	return netguard.Client(timeout)
}

func userAgent(version string) string {
	if version == "" {
		version = "dev"
	}
	return "Arza/" + version + " (+https://github.com/hrayki/arza)"
}

func (s *Service) Storage() *storage.Manager { return s.storage }
func (s *Service) Config() config.Config     { return s.cfg }

func (s *Service) StartBackground(ctx context.Context) {
	if err := s.EnsureBuiltins(ctx); err != nil {
		s.log.Error("create the built-in folders", "err", err)
	}
	for _, run := range []func(context.Context){s.runFileIndexer, s.runReminders, s.runSnapshots, s.runMaintenance, s.runMediaRefresh} {
		s.background.Go(func() { run(ctx) })
	}
}

type builtinFolder struct {
	key   domain.BuiltinFolder
	title string
}

var builtinFolders = []builtinFolder{{domain.BuiltinMusic, "Music"}, {domain.BuiltinPhotos, "Photos"}}

func (s *Service) EnsureBuiltins(ctx context.Context) error {
	return s.library.Server(ctx, func(tx *store.Admin) error {
		for _, b := range builtinFolders {
			if _, err := tx.BuiltinFolder(ctx, b.key); err == nil {
				continue
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if err := tx.InsertEntity(ctx, &domain.Entity{
				ID: domain.NewID(), Type: domain.TypeFileFolder, Title: b.title,
				Metadata: domain.Fields(domain.FileFolderMetadata{Builtin: b.key}),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) publish(item domain.Type, id uuid.UUID, parentID *uuid.UUID, action live.Action) {
	s.announce(live.Topic(item), id, parentID, action)
}

func (s *Service) announce(topic live.Topic, id uuid.UUID, parentID *uuid.UUID, action live.Action) {
	s.tell(live.Event{Type: topic, Action: action}, id, parentID)
}

func (s *Service) tell(ev live.Event, id uuid.UUID, parentID *uuid.UUID) {
	if s.hub == nil {
		return
	}
	if id != uuid.Nil {
		ev.ID = id.String()
	}
	if parentID != nil {
		ev.ParentID = parentID.String()
	}
	s.hub.Publish(ev)
}

func (s *Service) CountItems(ctx context.Context) (counts map[domain.Type]int, err error) {
	err = s.library.Console(ctx, func(tx *store.Admin) error {
		counts, err = tx.EntityCounts(ctx)
		return err
	})
	return counts, err
}
