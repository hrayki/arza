package service

import (
	"cmp"
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func numberOf(ep catalog.Episode, index int) int {
	if ep.Number > 0 {
		return ep.Number
	}
	return index + 1
}

func episodeEntity(parentID uuid.UUID, ep catalog.Episode, number int) *domain.Entity {
	body := ep.Overview
	return &domain.Entity{
		ID: domain.NewID(), Type: domain.TypeEpisode, Title: ep.Title, Body: &body, ParentID: &parentID,
		Properties: domain.Fields(domain.EpisodeProperties{Season: ep.Season, Number: number}),
		Metadata:   domain.Fields(domain.EpisodeMetadata{ProviderID: ep.ID, Aired: domain.Date(ep.Aired), Runtime: ep.Runtime, Image: ep.Image}),
	}
}

var errNoCatalog = domain.Invalid("id", "this wasn't added from a catalog, so there is nothing to look up")

const podcastRefreshEvery = 30 * time.Minute

func (s *Service) RefreshPodcast(ctx context.Context, id uuid.UUID) (int, error) {
	return s.refreshPodcast(ctx, id, false)
}

func (s *Service) refreshPodcast(ctx context.Context, id uuid.UUID, force bool) (int, error) {
	if _, err := access.Writer(ctx); err != nil {
		return 0, err
	}
	view, err := s.library.View(ctx)
	if err != nil {
		return 0, err
	}
	e, err := view.GetEntity(ctx, id, false)
	if err != nil {
		return 0, err
	}
	if e.Type != domain.TypePodcast {
		return 0, domain.ErrNotFound
	}
	feed := domain.Read[domain.PodcastMetadata](e.Metadata).FeedURL
	reader, ok := s.providerFor(catalog.KindPodcast).(catalog.FeedReader)
	if feed == "" || !ok {
		if force {
			return 0, errNoCatalog
		}
		return 0, nil
	}
	if !force && e.MetadataFetchedAt != nil && time.Since(*e.MetadataFetchedAt) < podcastRefreshEvery {
		if keys, err := view.EpisodeKeys(ctx, id); err != nil {
			return 0, err
		} else if len(keys.Provider) > 0 {
			return 0, nil
		}
	}
	episodes, err := reader.FeedEpisodes(ctx, feed)
	if err != nil {
		return 0, outside(err)
	}
	added := 0
	err = s.library.Change(ctx, func(tx *store.Tx) error {
		if live, err := tx.IsLive(ctx, id); err != nil || !live {
			return cmp.Or(err, domain.ErrNotFound)
		}
		have, err := tx.EpisodeKeys(ctx, id)
		if err != nil {
			return err
		}
		for _, ep := range episodes {
			if have.Provider[ep.ID] {
				continue
			}
			have.Highest++
			if err := tx.InsertEntity(ctx, episodeEntity(id, ep, have.Highest)); err != nil {
				return err
			}
			added++
		}
		return fetchedEpisodes(ctx, tx, id, s.providerFor(catalog.KindPodcast).Name(), added)
	})
	if err != nil {
		return 0, err
	}
	if added > 0 {
		s.publish(domain.TypeEpisode, uuid.Nil, &id, live.Created)
	}
	return added, nil
}

func fetchedEpisodes(ctx context.Context, tx *store.Tx, id uuid.UUID, source string, added int) error {
	if err := tx.FetchedFrom(ctx, id, source); err != nil || added == 0 {
		return err
	}
	return tx.Touch(ctx, id)
}

type RefreshResult struct {
	Added     int    `json:"added"`
	AirStatus string `json:"air_status,omitempty"`
}

func (s *Service) RefreshTitle(ctx context.Context, id uuid.UUID, force bool) (*RefreshResult, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	switch e.Type {
	case domain.TypePodcast:
		added, err := s.refreshPodcast(ctx, id, force)
		if err != nil {
			return nil, err
		}
		return &RefreshResult{Added: added}, nil
	case domain.TypeShow:
		provID := domain.Read[domain.ShowMetadata](e.Metadata).ProviderID
		prov := s.providerFor(catalog.KindShow)
		if provID == "" || prov == nil {
			if force {
				return nil, errNoCatalog
			}
			return &RefreshResult{}, nil
		}
		t, err := prov.Fetch(ctx, catalog.KindShow, provID)
		if err != nil {
			return nil, outside(err)
		}
		found, ok := t.Details.(*domain.ShowMetadata)
		if !ok {
			return nil, fmt.Errorf("%s gave a %T for a show", prov.Name(), t.Details)
		}
		added := 0
		err = s.library.Change(ctx, func(tx *store.Tx) error {
			if live, err := tx.IsLive(ctx, id); err != nil || !live {
				return cmp.Or(err, domain.ErrNotFound)
			}
			have, err := tx.EpisodeKeys(ctx, id)
			if err != nil {
				return err
			}
			for i, ep := range t.Episodes {
				at := [2]int{ep.Season, numberOf(ep, i)}
				if have.Provider[ep.ID] || have.Numbered[at] {
					continue
				}
				if err := tx.InsertEntity(ctx, episodeEntity(id, ep, at[1])); err != nil {
					return err
				}
				have.Provider[ep.ID], have.Numbered[at] = ep.ID != "", true
				added++
			}
			if err := tx.ChangeMetadata(ctx, id, domain.Edit(func(show *domain.ShowMetadata) error {
				show.AirStatus, show.Network = cmp.Or(found.AirStatus, show.AirStatus), cmp.Or(found.Network, show.Network)
				show.Overview, show.Runtime = cmp.Or(found.Overview, show.Overview), cmp.Or(found.Runtime, show.Runtime)
				if len(found.Genres) > 0 {
					show.Genres = found.Genres
				}
				return nil
			})); err != nil {
				return err
			}
			return fetchedEpisodes(ctx, tx, id, prov.Name(), added)
		})
		if err != nil {
			return nil, err
		}
		if added > 0 {
			s.publish(domain.TypeEpisode, uuid.Nil, &id, live.Created)
		}
		s.publish(domain.TypeShow, id, nil, live.Updated)
		return &RefreshResult{Added: added, AirStatus: found.AirStatus}, nil
	default:
		return nil, domain.Invalid("id", "only TV shows and podcasts can be refreshed")
	}
}

func (s *Service) runMediaRefresh(ctx context.Context) {
	first := time.NewTimer(2 * time.Minute)
	defer first.Stop()
	select {
	case <-ctx.Done():
		return
	case <-first.C:
		s.refreshAiringMedia(ctx)
	}
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.refreshAiringMedia(ctx)
		}
	}
}

func (s *Service) refreshAiringMedia(ctx context.Context) {
	bgCtx := domain.WithPrincipal(ctx, domain.Principal{
		Actor:    domain.Actor{Kind: domain.ActorSystem, ID: "media-refresh", Label: "Media refresh"},
		CanWrite: true,
	})
	view, err := s.library.View(bgCtx)
	if err != nil {
		return
	}
	items, err := view.AllOfTypes(bgCtx, domain.TypeShow, domain.TypePodcast)
	if err != nil {
		s.log.Warn("list shows to refresh", "err", err)
		return
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return
		}
		status := statusOf(it.Properties)
		if status == domain.StatusDropped {
			continue
		}
		if it.Type == domain.TypeShow {
			air := domain.Read[domain.ShowMetadata](it.Metadata).AirStatus
			if strings.EqualFold(air, "ended") || strings.EqualFold(air, "canceled") {
				continue
			}
		} else if status != domain.StatusInProgress && status != domain.StatusWant {
			continue
		}
		full, err := view.GetEntity(bgCtx, it.ID, false)
		if err != nil {
			continue
		}
		if full.MetadataFetchedAt != nil && time.Since(*full.MetadataFetchedAt) < 12*time.Hour {
			continue
		}
		rctx, cancel := context.WithTimeout(bgCtx, 30*time.Second)
		if _, err := s.RefreshTitle(rctx, it.ID, false); err != nil {
			s.log.Warn("refresh a title", "id", it.ID, "err", err)
		}
		cancel()
	}
}

type SeasonProgress struct {
	Season  int `json:"season"`
	Total   int `json:"total"`
	Watched int `json:"watched"`
}

type ShowProgressSummary struct {
	Item        domain.EntitySummary  `json:"item" of:"show,podcast"`
	Watched     int                   `json:"watched"`
	Total       int                   `json:"total"`
	Remaining   int                   `json:"remaining"`
	NextEpisode *domain.EntitySummary `json:"next_episode,omitempty" of:"episode"`
	Seasons     []SeasonProgress      `json:"seasons"`
}

func (s *Service) CountShows(ctx context.Context) ([]domain.ShowCount, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.CountShows(ctx, time.Now().In(s.ownersZone(ctx)).Format(time.DateOnly))
}

func (s *Service) ShowProgress(ctx context.Context, id uuid.UUID) (*ShowProgressSummary, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	e, err := view.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != domain.TypeShow && e.Type != domain.TypePodcast {
		return nil, domain.Invalid("id", "not a show or podcast")
	}
	eps, err := view.ChildEpisodes(ctx, id)
	if err != nil {
		return nil, err
	}
	bySeason := map[int]*SeasonProgress{}
	watched := 0
	var next *domain.EntitySummary
	for i := range eps {
		ep := domain.Read[domain.EpisodeProperties](eps[i].Properties)
		sp := bySeason[ep.Season]
		if sp == nil {
			sp = &SeasonProgress{Season: ep.Season}
			bySeason[ep.Season] = sp
		}
		sp.Total++
		if ep.Done {
			watched++
			sp.Watched++
		} else if next == nil {
			cp := eps[i]
			next = &cp
		}
	}
	seasons := make([]SeasonProgress, 0, len(bySeason))
	for _, sp := range bySeason {
		seasons = append(seasons, *sp)
	}
	sort.Slice(seasons, func(i, j int) bool { return seasons[i].Season < seasons[j].Season })
	return &ShowProgressSummary{
		Item:        summaryFromEntity(e),
		Watched:     watched,
		Total:       len(eps),
		Remaining:   len(eps) - watched,
		NextEpisode: next,
		Seasons:     seasons,
	}, nil
}

func (s *Service) SetEpisodeDone(ctx context.Context, episodeID uuid.UUID, done bool) (*domain.Entity, error) {
	today := time.Now().In(s.ownersZone(ctx)).Format(time.DateOnly)
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		e, err := tx.GetEntity(ctx, episodeID, false)
		if err != nil {
			return nil, err
		}
		if e.Type != domain.TypeEpisode {
			return nil, domain.Invalid("id", "not an episode")
		}
		e, err = updateEntity(ctx, tx, episodeID, UpdateEntityInput{Properties: domain.Patch(e.Properties, func(ep *domain.EpisodeProperties) { ep.Done = done })})
		if err != nil || e.ParentID == nil {
			return e, err
		}
		return e, settleShow(ctx, tx, *e.ParentID, today, done)
	})
}

func settleShow(ctx context.Context, tx *store.Tx, id uuid.UUID, today string, watching bool) error {
	show, err := tx.GetEntity(ctx, id, false)
	if err != nil {
		return err
	}
	episodes, err := tx.ChildEpisodes(ctx, id)
	if err != nil {
		return err
	}
	out, seen, started := 0, 0, false
	for _, e := range episodes {
		ep := domain.Read[domain.EpisodeProperties](e.Properties)
		started = started || ep.Done
		aired := string(domain.Read[domain.EpisodeMetadata](e.Metadata).Aired)
		if (ep.Season == 0 && show.Type == domain.TypeShow) || aired == "" || aired > today {
			continue
		}
		out++
		if ep.Done {
			seen++
		}
	}
	status := statusOf(show.Properties)
	want := status
	switch {
	case !started && (status == domain.StatusInProgress || status == domain.StatusDone):
		want = domain.StatusWant
	case started && out > 0 && seen == out:
		want = domain.StatusDone
	case started && (watching || status == domain.StatusDone):
		want = domain.StatusInProgress
	}
	if want == status {
		return nil
	}
	_, err = updateEntity(ctx, tx, id, UpdateEntityInput{Properties: domain.Patch(show.Properties, func(t *domain.TitleProperties) { t.Status = want })})
	return err
}
