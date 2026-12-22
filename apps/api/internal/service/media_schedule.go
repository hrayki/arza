package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) providerFor(kind catalog.Kind) catalog.Provider {
	for _, p := range s.catalogs {
		if p.Supports(kind) {
			return p
		}
	}
	return nil
}

func unknownKind(kind catalog.Kind) error {
	return domain.Invalid("kind", "there is no kind %q; use movie, show, book, game, podcast or article", kind)
}

func (s *Service) SearchCatalog(ctx context.Context, kind catalog.Kind, query string) ([]catalog.Result, error) {
	who, err := access.Asker(ctx)
	if err != nil {
		return nil, err
	}
	if kind == catalog.KindArticle && !who.IsOwner() {
		return nil, domain.Invalid("kind", "articles have no catalog to search; add one by its address")
	}
	p := s.providerFor(kind)
	if p == nil {
		return nil, unknownKind(kind)
	}
	found, err := p.Search(ctx, strings.TrimSpace(query), kind)
	return found, outside(err)
}

const (
	TitleAdded    = "added"
	TitleExisting = "already in library"
	TitleRestored = "restored from trash"
)

func (s *Service) AddTitle(ctx context.Context, kind catalog.Kind, providerID, status string) (*domain.Entity, bool, error) {
	e, outcome, err := s.AddCatalogTitle(ctx, kind, providerID, status)
	if err == nil && outcome == TitleAdded {
		if _, err := s.fileUnderCatalogSeries(ctx, e); err != nil {
			s.log.Warn("file a title under its series", "id", e.ID, "err", err)
		}
	}
	return e, outcome == TitleExisting, err
}

func knownTitle(ctx context.Context, tx *store.Tx, provider, providerID, status string) (*domain.Entity, string, error) {
	known, err := tx.FindByExternalID(ctx, provider, providerID)
	if err != nil || known == nil {
		return nil, "", err
	}
	if !known.Trashed {
		e, err := tx.GetEntity(ctx, known.ID, false)
		return e, TitleExisting, err
	}
	e, err := restoreLast(ctx, tx, known.ID)
	if err != nil {
		return nil, "", err
	}
	if status != "" && status != e.Properties["status"] {
		e, err = updateEntity(ctx, tx, known.ID, UpdateEntityInput{Properties: map[string]any{"status": status}})
	}
	return e, TitleRestored, err
}

func (s *Service) keepPicture(ctx context.Context, made *batch, md map[string]any, picture string) error {
	if picture == "" {
		return nil
	}
	for _, key := range media.Keys(picture) {
		if err := made.hold(ctx, key); err != nil {
			return err
		}
	}
	if keys, err := s.cacher.Cache(ctx, picture); err == nil {
		md["poster"], md["poster_url"] = keys, nil
	} else {
		md["poster_url"] = picture
	}
	return nil
}

func (s *Service) AddCatalogTitle(ctx context.Context, kind catalog.Kind, providerID, status string) (*domain.Entity, string, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, "", err
	}
	prov := s.providerFor(kind)
	if prov == nil {
		return nil, "", unknownKind(kind)
	}
	entityType, err := domain.LookupType(string(kind))
	if err != nil {
		return nil, "", err
	}
	props, err := entityType.ApplyProperties(map[string]any{}, map[string]any{"status": cmp.Or(status, "want")})
	if err != nil {
		return nil, "", err
	}
	if kind == catalog.KindArticle {
		if providerID, err = catalog.CanonicalURL(providerID); err != nil {
			return nil, "", err
		}
	}
	var e *domain.Entity
	outcome := TitleAdded
	if err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		e, outcome, err = knownTitle(ctx, tx, prov.Name(), providerID, status)
		return err
	}); err != nil {
		return nil, "", err
	}
	if e != nil {
		s.publishTitle(e, outcome)
		return e, outcome, nil
	}
	if kind == catalog.KindArticle {
		if err := s.noteFetch(ctx, providerID); err != nil {
			return nil, "", err
		}
	}
	t, err := prov.Fetch(ctx, kind, providerID)
	if err != nil {
		return nil, "", outside(err)
	}
	md := map[string]any{
		"provider":    t.Provider,
		"provider_id": t.ID,
		"year":        t.Year,
		"overview":    t.Overview,
		"genres":      t.Genres,
		"runtime":     t.Runtime,
		"released":    t.Released,
		"air_status":  t.AirStatus,
		"network":     t.Network,
		"authors":     t.Authors,
		"pages":       t.Pages,
		"isbn":        t.ISBN,
		"attribution": t.Attribution,
	}
	for k, v := range t.Extra {
		md[k] = v
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	if err := s.keepPicture(ctx, made, md, t.Poster); err != nil {
		return nil, "", err
	}
	maps.DeleteFunc(md, func(_ string, v any) bool { return v == nil })
	empty := ""
	src := prov.Name()
	now := time.Now().UTC()
	added := &domain.Entity{
		ID: domain.NewID(), Type: string(kind), Title: t.Title, Body: &empty,
		Properties: props, Metadata: md, MetadataSource: &src, MetadataFetchedAt: &now,
	}
	err = s.library.Change(ctx, func(tx *store.Tx) (err error) {
		if e, outcome, err = knownTitle(ctx, tx, prov.Name(), t.ID, status); err != nil || e != nil {
			return err
		}
		outcome = TitleAdded
		if err := tx.InsertEntity(ctx, added); err != nil {
			return err
		}
		if err := tx.SetExternalID(ctx, added.ID, prov.Name(), t.ID); err != nil {
			return err
		}
		if t.Copy != nil && t.Copy.HTML != "" {
			if err := tx.PutArticleCopy(ctx, added.ID, t.Copy.HTML); err != nil {
				return err
			}
			if err := tx.SetFileText(ctx, added.ID, t.Copy.Text); err != nil {
				return err
			}
		}
		for i, ep := range t.Episodes {
			if err := tx.InsertEntity(ctx, episodeEntity(added.ID, ep, numberOf(ep, i))); err != nil {
				return err
			}
		}
		if err := tx.Record(ctx, &added.ID, domain.ActionCreated, map[string]any{"type": added.Type, "title": added.Title}); err != nil {
			return err
		}
		e, err = tx.GetEntity(ctx, added.ID, false)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	s.publishTitle(e, outcome)
	return e, outcome, nil
}

func (s *Service) publishTitle(e *domain.Entity, outcome string) {
	switch outcome {
	case TitleAdded:
		s.publish(e.Type, e.ID, nil, domain.ActionCreated)
	case TitleRestored:
		s.publish(e.Type, e.ID, nil, domain.ActionUpdated)
	}
}

func numberOf(ep catalog.Episode, index int) int {
	if ep.Number > 0 {
		return ep.Number
	}
	return index + 1
}

type LibraryTitle struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
}

func (s *Service) TitlesInLibrary(ctx context.Context, results []catalog.Result) (map[string]LibraryTitle, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]LibraryTitle{}
	for _, r := range results {
		known, err := view.FindByExternalID(ctx, r.Provider, r.ID)
		if err != nil {
			return nil, err
		}
		if known == nil || known.Trashed {
			continue
		}
		e, err := view.GetEntity(ctx, known.ID, false)
		if err != nil {
			return nil, err
		}
		status, _ := e.Properties["status"].(string)
		out[r.ID] = LibraryTitle{ID: e.ID, Status: status}
	}
	return out, nil
}

func episodeEntity(parentID uuid.UUID, ep catalog.Episode, number int) *domain.Entity {
	body := ep.Overview
	return &domain.Entity{
		ID: domain.NewID(), Type: "episode", Title: ep.Title, Body: &body,
		ParentID: &parentID,
		Properties: map[string]any{
			"season": float64(ep.Season),
			"number": float64(number),
			"done":   false,
		},
		Metadata: map[string]any{
			"provider_id": ep.ID,
			"aired":       ep.Aired,
			"runtime":     ep.Runtime,
			"image":       ep.Image,
		},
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
	if e.Type != "podcast" {
		return 0, domain.ErrNotFound
	}
	feed, _ := e.Metadata["feed_url"].(string)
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
		s.publish("episode", uuid.Nil, &id, domain.ActionCreated)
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
	case "podcast":
		added, err := s.refreshPodcast(ctx, id, force)
		if err != nil {
			return nil, err
		}
		return &RefreshResult{Added: added}, nil
	case "show":
		provID, _ := e.Metadata["provider_id"].(string)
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
			if err := tx.ChangeMetadata(ctx, id, func(md map[string]any) error {
				for field, value := range map[string]string{"air_status": t.AirStatus, "overview": t.Overview, "network": t.Network} {
					if value != "" {
						md[field] = value
					}
				}
				if t.Runtime > 0 {
					md["runtime"] = t.Runtime
				}
				if len(t.Genres) > 0 {
					md["genres"] = t.Genres
				}
				return nil
			}); err != nil {
				return err
			}
			return fetchedEpisodes(ctx, tx, id, prov.Name(), added)
		})
		if err != nil {
			return nil, err
		}
		if added > 0 {
			s.publish("episode", uuid.Nil, &id, domain.ActionCreated)
		}
		s.publish("show", id, nil, domain.ActionUpdated)
		return &RefreshResult{Added: added, AirStatus: t.AirStatus}, nil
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
	items, err := view.AllOfTypes(bgCtx, "show", "podcast")
	if err != nil {
		s.log.Warn("list shows to refresh", "err", err)
		return
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return
		}
		st, _ := it.Properties["status"].(string)
		if st == "dropped" {
			continue
		}
		if it.Type == "show" {
			air, _ := it.Metadata["air_status"].(string)
			if strings.EqualFold(air, "ended") || strings.EqualFold(air, "canceled") {
				continue
			}
		} else if st != "in_progress" && st != "want" {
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

type UpNextItem struct {
	Item        domain.EntitySummary  `json:"item"`
	NextEpisode *domain.EntitySummary `json:"next_episode,omitempty"`
	Watched     int                   `json:"watched"`
	Total       int                   `json:"total"`
	Remaining   int                   `json:"remaining"`
	Aired       string                `json:"aired,omitempty"`
	Series      *UpNextSeries         `json:"series,omitempty"`
}

type UpNextSeries struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Position float64   `json:"position"`
	Label    string    `json:"label,omitempty"`
	Done     int       `json:"done"`
	Total    int       `json:"total"`
}

type SeasonProgress struct {
	Season  int `json:"season"`
	Total   int `json:"total"`
	Watched int `json:"watched"`
}

type ShowProgressSummary struct {
	Item        domain.EntitySummary  `json:"item"`
	Watched     int                   `json:"watched"`
	Total       int                   `json:"total"`
	Remaining   int                   `json:"remaining"`
	NextEpisode *domain.EntitySummary `json:"next_episode,omitempty"`
	Seasons     []SeasonProgress      `json:"seasons"`
}

func (s *Service) UpNext(ctx context.Context) ([]UpNextItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	items, err := view.AllOfTypes(ctx, "show", "podcast")
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, finished)
	ids := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	progress, err := view.ProgressOf(ctx, ids, time.Now().In(s.ownersZone(ctx)).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	next := map[uuid.UUID]uuid.UUID{}
	for _, it := range items {
		p := progress[it.ID]
		if it.Properties["status"] != "in_progress" && p.Watched == 0 {
			continue
		}
		if pick := cmp.Or(p.NextOut, p.Next); pick != nil {
			next[it.ID] = *pick
		}
	}
	picked, err := view.SummariesOf(ctx, slices.Collect(maps.Values(next)))
	if err != nil {
		return nil, err
	}
	episodes := []UpNextItem{}
	for _, it := range items {
		ep, ok := picked[next[it.ID]]
		if !ok {
			continue
		}
		p := progress[it.ID]
		episodes = append(episodes, UpNextItem{
			Item: it, NextEpisode: &ep, Watched: p.Watched, Total: p.Total, Remaining: p.Total - p.Watched,
			Aired: metaString(ep.Metadata, "aired"),
		})
	}
	return inSeriesOrder(ctx, view, episodes, progress)
}

type upNextEntry struct {
	UpNextItem
	at time.Time
}

func finished(it domain.EntitySummary) bool {
	return it.Properties["status"] == "done" || it.Properties["status"] == "dropped"
}

func inSeriesOrder(ctx context.Context, view *store.Queries, episodes []UpNextItem, progress map[uuid.UUID]store.Progress) ([]UpNextItem, error) {
	allSeries, err := view.AllOfTypes(ctx, "series")
	if err != nil {
		return nil, err
	}
	rels, err := view.ListRelationsByType(ctx, domain.RelationInSeries)
	if err != nil {
		return nil, err
	}
	bySeries := map[uuid.UUID][]domain.Relation{}
	var memberIDs []uuid.UUID
	for _, r := range rels {
		bySeries[r.SourceID] = append(bySeries[r.SourceID], r)
		memberIDs = append(memberIDs, r.TargetID)
	}
	visible, err := view.SummariesOf(ctx, memberIDs)
	if err != nil {
		return nil, err
	}
	entryOf := map[uuid.UUID]int{}
	for i, u := range episodes {
		entryOf[u.Item.ID] = i
	}
	active := func(it domain.EntitySummary) bool {
		if _, ok := entryOf[it.ID]; ok {
			return true
		}
		return it.Properties["status"] == "in_progress" || (!finished(it) && progress[it.ID].Watched > 0)
	}
	type member struct {
		item     domain.EntitySummary
		position float64
		label    string
	}
	current, behind := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	var out []upNextEntry
	for _, ser := range allSeries {
		var members []member
		for i, r := range bySeries[ser.ID] {
			it, ok := visible[r.TargetID]
			if !ok {
				continue
			}
			pos := float64(i + 1)
			if r.Position != nil {
				pos = *r.Position
			}
			members = append(members, member{item: it, position: pos, label: strings.TrimSpace(r.Label)})
		}
		started, done := false, 0
		for _, m := range members {
			if st, _ := m.item.Properties["status"].(string); st == "done" {
				done++
				started = true
			} else if active(m.item) {
				started = true
			}
		}
		if len(members) < 2 || !started {
			continue
		}
		cur := slices.IndexFunc(members, func(m member) bool { return active(m.item) })
		if cur < 0 {
			cur = slices.IndexFunc(members, func(m member) bool { return !finished(m.item) })
		}
		for i, m := range members {
			if i == cur {
				current[m.item.ID] = true
			} else {
				behind[m.item.ID] = true
			}
		}
		if cur < 0 {
			continue
		}
		m := members[cur]
		info := &UpNextSeries{ID: ser.ID, Title: ser.Title, Position: m.position, Done: done, Total: len(members)}
		if m.label != formatPosition(m.position) {
			info.Label = m.label
		}
		if i, ok := entryOf[m.item.ID]; ok {
			if episodes[i].Series == nil {
				episodes[i].Series = info
			}
			continue
		}
		at := m.item.UpdatedAt
		for _, o := range members {
			if o.item.UpdatedAt.After(at) {
				at = o.item.UpdatedAt
			}
		}
		out = append(out, upNextEntry{UpNextItem: UpNextItem{Item: m.item, Series: info}, at: at})
	}
	for _, u := range episodes {
		if behind[u.Item.ID] && !current[u.Item.ID] {
			continue
		}
		out = append(out, upNextEntry{UpNextItem: u, at: u.Item.UpdatedAt})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	res := make([]UpNextItem, 0, len(out))
	for _, e := range out {
		res = append(res, e.UpNextItem)
	}
	return res, nil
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
	if e.Type != "show" && e.Type != "podcast" {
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
		sec := intMeta(eps[i].Properties["season"])
		sp := bySeason[sec]
		if sp == nil {
			sp = &SeasonProgress{Season: sec}
			bySeason[sec] = sp
		}
		sp.Total++
		if done, _ := eps[i].Properties["done"].(bool); done {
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

func (s *Service) ListBookEditions(ctx context.Context, bookID uuid.UUID) ([]catalog.Edition, error) {
	e, err := s.GetEntity(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if e.Type != "book" {
		return nil, domain.Invalid("id", "not a book")
	}
	workID, _ := e.Metadata["provider_id"].(string)
	ol, ok := s.providerFor(catalog.KindBook).(catalog.EditionProvider)
	if workID == "" || !ok {
		return nil, errNoCatalog
	}
	editions, err := ol.Editions(ctx, workID)
	return editions, outside(err)
}

func (s *Service) SetBookEdition(ctx context.Context, bookID uuid.UUID, editionID string) (*domain.Entity, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if e.Type != "book" {
		return nil, domain.Invalid("id", "not a book")
	}
	books := s.providerFor(catalog.KindBook)
	ol, ok := books.(catalog.EditionProvider)
	if !ok {
		return nil, domain.Invalid("edition_id", "book catalog unavailable")
	}
	ed, err := ol.Edition(ctx, strings.TrimSpace(editionID))
	if err != nil {
		return nil, outside(err)
	}
	fields := map[string]any{}
	if ed.Pages > 0 {
		fields["pages"] = ed.Pages
	}
	for field, value := range map[string]string{
		"isbn": ed.ISBN, "publisher": ed.Publisher, "published": ed.Published, "edition_format": ed.Format, "edition_title": ed.Title,
	} {
		if value != "" {
			fields[field] = value
		}
	}
	if y := editionYear.FindString(ed.Published); y != "" {
		fields["year"], _ = strconv.Atoi(y)
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	if err := s.keepPicture(ctx, made, fields, ed.Cover); err != nil {
		return nil, err
	}
	in := UpdateEntityInput{Properties: map[string]any{"edition_id": ed.ID}}
	if title := strings.TrimSpace(ed.Title); title != "" {
		in.Title = &title
	}
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		was, err := patchMetadata(ctx, tx, bookID, fields)
		if err != nil {
			return nil, err
		}
		if err := tx.FetchedFrom(ctx, bookID, books.Name()); err != nil {
			return nil, err
		}
		return updateRecording(ctx, tx, bookID, in, map[string]any{metadataBefore: was})
	})
}

var editionYear = regexp.MustCompile(`\b[12]\d{3}\b`)

func (s *Service) GetArticleCopy(ctx context.Context, id uuid.UUID) (string, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return "", err
	}
	return view.GetArticleCopy(ctx, id)
}

func (s *Service) SetEpisodeDone(ctx context.Context, episodeID uuid.UUID, done bool) (*domain.Entity, error) {
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		if e, err := tx.GetEntity(ctx, episodeID, false); err != nil {
			return nil, err
		} else if e.Type != "episode" {
			return nil, domain.Invalid("id", "not an episode")
		}
		return updateEntity(ctx, tx, episodeID, UpdateEntityInput{Properties: map[string]any{"done": done}})
	})
}

func (s *Service) SetPlaylistTracks(ctx context.Context, playlistID uuid.UUID, trackIDs []uuid.UUID) error {
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		e, err := tx.GetEntity(ctx, playlistID, false)
		if err != nil {
			return err
		}
		if e.Type != "playlist" {
			return domain.Invalid("id", "not a playlist")
		}
		var chosen []slot
		for i, id := range trackIDs {
			t, err := tx.GetEntity(ctx, id, false)
			if errors.Is(err, domain.ErrNotFound) || (err == nil && t.Type != "track") {
				return domain.Invalid("track_ids", "%s is not a track", id)
			} else if err != nil {
				return err
			}
			chosen = slices.DeleteFunc(chosen, func(sl slot) bool { return sl.id == id })
			chosen = append(chosen, slot{id: id, title: t.Title, pos: float64(i + 1)})
		}
		return changeMembers(ctx, tx, e, tracksOf, func(old []slot) ([]slot, error) { return arrange(old, chosen, false), nil })
	})
	if err != nil {
		return err
	}
	s.publish("playlist", playlistID, nil, domain.ActionUpdated)
	return nil
}

type ScheduleItem struct {
	ID         uuid.UUID      `json:"id"`
	Kind       string         `json:"kind"`
	Title      string         `json:"title"`
	Date       string         `json:"date,omitempty"`
	Start      string         `json:"start,omitempty"`
	End        string         `json:"end,omitempty"`
	AllDay     bool           `json:"all_day,omitempty"`
	DueTime    string         `json:"due_time,omitempty"`
	Done       bool           `json:"done,omitempty"`
	Priority   string         `json:"priority,omitempty"`
	Location   string         `json:"location,omitempty"`
	Repeat     string         `json:"repeat,omitempty"`
	Properties map[string]any `json:"properties"`
	Occurrence bool           `json:"occurrence,omitempty"`
}

func (s *Service) ListSchedule(ctx context.Context, fromDate, toDate, timeZone string) ([]ScheduleItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	loc, err := s.zoneFor(ctx, timeZone)
	if err != nil {
		return nil, err
	}
	fromT, toT, err := scheduleRange(fromDate, toDate, time.Now().In(loc))
	if err != nil {
		return nil, err
	}
	fromDate, toDate = fromT.Format(time.DateOnly), toT.Format(time.DateOnly)

	items, err := view.ScheduleCandidates(ctx, fromDate, toDate, store.Span{From: fromT.AddDate(0, 0, -2), To: toT.AddDate(0, 0, 2)})
	if err != nil {
		return nil, err
	}
	out := []ScheduleItem{}
	for _, it := range items {
		if it.Type == "task" {
			due, _ := it.Properties["due_date"].(string)
			done, _ := it.Properties["done"].(bool)
			dueTime, _ := it.Properties["due_time"].(string)
			prio, _ := it.Properties["priority"].(string)
			rep, _ := it.Properties["repeat"].(string)
			out = append(out, ScheduleItem{
				ID: it.ID, Kind: "task", Title: it.Title, Date: due, DueTime: dueTime,
				Done: done, Priority: prio, Repeat: rep, Properties: it.Properties,
			})
			continue
		}
		out = append(out, expandEvent(it, fromT, toT, loc)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			if out[i].Date == "" {
				return false
			}
			if out[j].Date == "" {
				return true
			}
			return out[i].Date < out[j].Date
		}
		ti := out[i].Start
		if ti == "" {
			ti = out[i].DueTime
		}
		tj := out[j].Start
		if tj == "" {
			tj = out[j].DueTime
		}
		return ti < tj
	})
	return out, nil
}

const maxScheduleYears = 2

func scheduleRange(from, to string, now time.Time) (time.Time, time.Time, error) {
	first, last := now.AddDate(0, 0, -7), now.AddDate(0, 1, 7)
	var err error
	if from != "" {
		if first, err = time.Parse(time.DateOnly, from); err != nil {
			return first, last, domain.Invalid("from", "must be a date like 2026-12-31")
		}
		if to == "" && first.After(now) {
			last = first.AddDate(0, 1, 7)
		}
	}
	if to != "" {
		if last, err = time.Parse(time.DateOnly, to); err != nil {
			return first, last, domain.Invalid("to", "must be a date like 2026-12-31")
		}
		if from == "" && last.Before(now) {
			first = last.AddDate(0, -1, -7)
		}
	}
	switch {
	case last.Before(first):
		return first, last, domain.Invalid("to", "is before from")
	case last.After(first.AddDate(maxScheduleYears, 0, 0)):
		return first, last, domain.Invalid("to", "a schedule covers at most %d years at a time", maxScheduleYears)
	}
	return dateOf(first), dateOf(last), nil
}

func expandEvent(it domain.EntitySummary, fromT, toT time.Time, loc *time.Location) []ScheduleItem {
	allDay, _ := it.Properties["all_day"].(bool)
	where, _ := it.Properties["location"].(string)
	rep, _ := it.Properties["repeat"].(string)
	everyF, _ := it.Properties["repeat_every"].(float64)
	every := max(1, int(everyF))
	untilStr, _ := it.Properties["repeat_until"].(string)

	var baseDate, clock time.Time
	var dur time.Duration
	spanDays := 0
	if allDay {
		sd, _ := it.Properties["start_date"].(string)
		var err error
		if baseDate, err = time.Parse("2006-01-02", sd); err != nil {
			return nil
		}
		ed, _ := it.Properties["end_date"].(string)
		if last, err := time.Parse("2006-01-02", ed); err == nil && last.After(baseDate) {
			spanDays = int(last.Sub(baseDate).Hours() / 24)
		}
	} else {
		st, _ := it.Properties["start"].(string)
		et, _ := it.Properties["end"].(string)
		startT, err := time.Parse(time.RFC3339, st)
		if err != nil {
			return nil
		}
		dur = time.Hour
		if endT, _ := time.Parse(time.RFC3339, et); endT.After(startT) {
			dur = endT.Sub(startT)
		}
		clock = startT.In(loc)
		baseDate = dateOf(clock)
		spanDays = int(dateOf(clock.Add(dur)).Sub(baseDate).Hours() / 24)
	}

	makeItem := func(d time.Time, occ bool) ScheduleItem {
		si := ScheduleItem{
			ID: it.ID, Kind: "event", Title: it.Title, Date: d.Format("2006-01-02"),
			AllDay: allDay, Location: where, Repeat: rep, Properties: it.Properties, Occurrence: occ,
		}
		if !allDay {
			occStart := time.Date(d.Year(), d.Month(), d.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, loc)
			si.Start = occStart.UTC().Format(time.RFC3339)
			si.End = occStart.Add(dur).UTC().Format(time.RFC3339)
		}
		return si
	}
	inWindow := func(d time.Time) bool {
		return !d.After(toT) && !d.AddDate(0, 0, spanDays).Before(fromT)
	}

	if !slices.Contains(domain.RepeatOptions, rep) {
		if inWindow(baseDate) {
			return []ScheduleItem{makeItem(baseDate, false)}
		}
		return nil
	}
	var untilT time.Time
	if untilStr != "" {
		untilT, _ = time.Parse("2006-01-02", untilStr)
	}
	first := 0
	if earliest := fromT.AddDate(0, 0, -spanDays); baseDate.Before(earliest) {
		days := int(earliest.Sub(baseDate).Hours() / 24)
		months := (earliest.Year()-baseDate.Year())*12 + int(earliest.Month()-baseDate.Month()) - 1
		switch rep {
		case "daily":
			first = days / every
		case "weekly":
			first = days / (7 * every)
		case "monthly":
			first = months / every
		case "yearly":
			first = months / (12 * every)
		}
		first = max(first, 0)
	}
	var out []ScheduleItem
	for i := first; i < first+800; i++ {
		cur := occurrenceDate(baseDate, baseDate.Day(), rep, every, i)
		if cur.After(toT) || (!untilT.IsZero() && cur.After(untilT)) {
			break
		}
		if inWindow(cur) {
			out = append(out, makeItem(cur, i > 0))
		}
	}
	return out
}

func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func addMonths(d time.Time, months, day int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	lastDay := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day, lastDay)-1)
}

func occurrenceDate(base time.Time, day int, rep string, every, i int) time.Time {
	switch rep {
	case "daily":
		return base.AddDate(0, 0, every*i)
	case "weekly":
		return base.AddDate(0, 0, 7*every*i)
	case "monthly":
		return addMonths(base, every*i, day)
	case "yearly":
		return addMonths(base, 12*every*i, day)
	default:
		return base.AddDate(100*i, 0, 0)
	}
}

func (s *Service) CompleteTask(ctx context.Context, id uuid.UUID, done bool, due string) (*domain.Entity, error) {
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		cur, err := tx.GetEntity(ctx, id, false)
		if err != nil {
			return nil, err
		}
		if cur.Type != "task" {
			return nil, domain.Invalid("id", "not a task")
		}
		if done && due != "" && due != metaString(cur.Properties, "due_date") {
			return cur, nil
		}
		if !done {
			return updateEntity(ctx, tx, id, UpdateEntityInput{Properties: map[string]any{"done": false, "completed_at": nil}})
		}
		next, day, repeats := nextDue(cur)
		if !repeats {
			return updateEntity(ctx, tx, id, UpdateEntityInput{Properties: map[string]any{"done": true, "completed_at": time.Now().UTC().Format(time.RFC3339)}})
		}
		moved, err := updateEntity(ctx, tx, id, UpdateEntityInput{Properties: map[string]any{"due_date": next.Format(time.DateOnly), "done": false}})
		if err != nil || next.Day() >= day {
			return moved, err
		}
		if err := tx.ChangeMetadata(ctx, id, func(md map[string]any) error { md[repeatDay] = day; return nil }); err != nil {
			return nil, err
		}
		return tx.GetEntity(ctx, id, false)
	})
}

const repeatDay = "repeat_day"

func nextDue(task *domain.Entity) (next time.Time, day int, repeats bool) {
	due, err := time.Parse(time.DateOnly, metaString(task.Properties, "due_date"))
	repeat, until := metaString(task.Properties, "repeat"), metaString(task.Properties, "repeat_until")
	if err != nil || repeat == "" {
		return next, 0, false
	}
	if day = due.Day(); repeat == "monthly" || repeat == "yearly" {
		day = max(day, intMeta(task.Metadata[repeatDay]))
	}
	next = occurrenceDate(due, day, repeat, max(1, intMeta(task.Properties["repeat_every"])), 1)
	if repeat != "monthly" && repeat != "yearly" {
		day = next.Day()
	}
	return next, day, until == "" || next.Format(time.DateOnly) <= until
}

const (
	remindedLateFor = 24 * time.Hour
	remindedWithin  = 10 * time.Minute
)

func (s *Service) runReminders(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		if err := s.remind(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Warn("check the reminders; trying again in a minute", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) remind(ctx context.Context, now time.Time) error {
	view, err := s.library.View(access.AsServer(ctx))
	if err != nil {
		return err
	}
	tasks, err := view.OpenTasksDueSince(ctx, now.UTC().AddDate(0, 0, -2).Format(time.DateOnly))
	if err != nil {
		return err
	}
	zone := s.ownersZone(ctx)
	for _, t := range tasks {
		due, ok := dueAt(t.Properties, zone)
		late := now.Sub(due)
		if !ok || late < 0 || late >= remindedLateFor || (late >= remindedWithin && t.UpdatedAt.After(due)) {
			continue
		}
		stored := false
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			stored, err = tx.NotifyOnce(ctx, domain.Notification{
				Kind: "reminder", Title: t.Title, EntityID: &t.ID,
				Body: fmt.Sprintf("Due %s %s", t.Properties["due_date"], t.Properties["due_time"]),
			})
			return err
		}); err != nil {
			return err
		}
		if stored {
			s.publish("notification", t.ID, nil, "created")
			s.wakePhones(push.New)
		}
	}
	return nil
}

func taskZone(task map[string]any, owners *time.Location) *time.Location {
	name := metaString(task, "time_zone")
	if own, err := time.LoadLocation(name); err == nil && name != "" {
		return own
	}
	return owners
}

func dueAt(task map[string]any, owners *time.Location) (time.Time, bool) {
	at, err := time.ParseInLocation("2006-01-02 15:04", metaString(task, "due_date")+" "+metaString(task, "due_time"), taskZone(task, owners))
	return at, err == nil
}

type TitleRequest struct {
	Kind       catalog.Kind
	ProviderID string
	Status     string
	Title      string
	SeriesID   *uuid.UUID
	Position   *float64
	Label      string
}

type TitleResult struct {
	ProviderID string     `json:"provider_id"`
	ID         *uuid.UUID `json:"id,omitempty"`
	Title      string     `json:"title,omitempty"`
	Result     string     `json:"result,omitempty"`
	Status     string     `json:"status,omitempty"`
	Note       string     `json:"note,omitempty"`
	Series     string     `json:"series,omitempty"`
	Error      string     `json:"error,omitempty"`
}

func (s *Service) canFileUnder(ctx context.Context, r TitleRequest) error {
	if r.SeriesID == nil {
		if r.Position != nil || r.Label != "" {
			return domain.Invalid("series_id", "position and label say where a title goes in a series, so give series_id as well")
		}
		return nil
	}
	ser, err := s.GetEntity(ctx, *r.SeriesID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && ser.Type != "series") {
		return domain.Invalid("series_id", "no series with id %s", *r.SeriesID)
	} else if err != nil {
		return err
	}
	if kind, _ := ser.Properties["kind"].(string); kind != string(r.Kind) {
		return domain.Invalid("series_id", "%q is a series of %ss, not of %ss", ser.Title, kind, r.Kind)
	}
	return nil
}

func (s *Service) AddTitleWith(ctx context.Context, r TitleRequest) (*TitleResult, error) {
	if err := s.canFileUnder(ctx, r); err != nil {
		return nil, err
	}
	e, outcome, err := s.AddCatalogTitle(ctx, r.Kind, strings.TrimSpace(r.ProviderID), r.Status)
	if err != nil {
		return nil, err
	}
	res := &TitleResult{ProviderID: r.ProviderID, ID: &e.ID, Title: e.Title, Result: outcome}
	var notes []string
	if title := strings.TrimSpace(r.Title); title != "" && title != e.Title {
		if outcome == TitleExisting {
			notes = append(notes, "title not changed")
		} else if renamed, err := s.UpdateEntity(ctx, e.ID, UpdateEntityInput{Title: &title}); err != nil {
			_, why := s.Explain(ctx, "rename a new title", err)
			notes = append(notes, "title not changed: "+why)
		} else {
			e, res.Title = renamed, renamed.Title
		}
	}
	if outcome == TitleExisting {
		res.Status, _ = e.Properties["status"].(string)
		if r.Status != "" && r.Status != res.Status {
			notes = append(notes, "status not changed")
		}
	}
	res.Note = strings.Join(notes, "; ")
	var ch *SeriesChangeResult
	switch {
	case r.SeriesID != nil:
		ch, err = s.ChangeSeries(ctx, *r.SeriesID, SeriesChange{Add: []SeriesEntryInput{{ID: e.ID, Position: r.Position, Label: r.Label}}})
	case outcome == TitleAdded:
		ch, err = s.fileUnderCatalogSeries(ctx, e)
	}
	if err != nil {
		_, why := s.Explain(ctx, "file a new title under its series", err)
		res.Series = "not added to the series: " + why
		return res, nil
	}
	if ch == nil {
		return res, nil
	}
	switch {
	case len(ch.Notes) > 0:
		res.Series = ch.Notes[0]
	case len(ch.Changes) > 0:
		c := ch.Changes[0]
		for _, other := range ch.Changes {
			if other.ID == e.ID {
				c = other
			}
		}
		res.Series = fmt.Sprintf("added to %q at position %s", ch.Title, formatPosition(*c.Position))
		if c.Note != "" {
			res.Series += "; " + c.Note
		}
	}
	return res, nil
}
