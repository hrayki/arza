package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/push"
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

func (s *Service) SearchCatalog(ctx context.Context, kind catalog.Kind, query string) ([]catalog.Result, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	p := s.providerFor(kind)
	if p == nil {
		return nil, domain.Invalid("kind", "unsupported catalog kind %q", kind)
	}
	return p.Search(ctx, strings.TrimSpace(query), kind)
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

func (s *Service) AddCatalogTitle(ctx context.Context, kind catalog.Kind, providerID, status string) (*domain.Entity, string, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, "", err
	}
	prov := s.providerFor(kind)
	if prov == nil {
		return nil, "", domain.Invalid("kind", "unsupported catalog kind %q", kind)
	}
	existingID, found, trashed, err := s.store.Q().FindByExternalID(ctx, prov.Name(), providerID)
	if err != nil {
		return nil, "", err
	}
	if found {
		if err := s.checkLockedForAI(ctx, p, &existingID); err != nil {
			return nil, "", err
		}
		if !trashed {
			e, err := s.store.Q().GetEntity(ctx, existingID, false)
			return e, TitleExisting, err
		}
		e, err := s.RestoreEntity(ctx, existingID)
		if err != nil {
			return nil, "", err
		}
		if cur, _ := e.Properties["status"].(string); status != "" && status != cur {
			if e, err = s.UpdateEntity(ctx, existingID, UpdateEntityInput{Properties: map[string]any{"status": status}}); err != nil {
				return nil, "", err
			}
		}
		return e, TitleRestored, nil
	}
	t, err := prov.Fetch(ctx, kind, providerID)
	if err != nil {
		return nil, "", err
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
	if t.Poster != "" {
		if keys, err := s.cacher.Cache(ctx, t.Poster); err == nil {
			md["poster"] = keys
		} else {
			md["poster_url"] = t.Poster
		}
	}
	if status == "" {
		status = "want"
	}
	entityType, err := domain.LookupType(string(kind))
	if err != nil {
		return nil, "", err
	}
	props, err := entityType.ApplyProperties(map[string]any{}, map[string]any{"status": status})
	if err != nil {
		return nil, "", err
	}
	empty := ""
	src := prov.Name()
	now := time.Now().UTC()
	e := &domain.Entity{
		ID: domain.NewID(), Type: string(kind), Title: t.Title, Body: &empty,
		Properties: props, Metadata: md, MetadataSource: &src, MetadataFetchedAt: &now,
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.InsertEntity(ctx, e); err != nil {
			return err
		}
		if err := q.SetExternalID(ctx, e.ID, prov.Name(), t.ID); err != nil {
			return err
		}
		if t.Copy != nil && t.Copy.HTML != "" {
			if err := q.PutArticleCopy(ctx, e.ID, t.Copy.HTML); err != nil {
				return err
			}
			if t.Copy.Text != "" {
				_ = q.SetFileText(ctx, e.ID, t.Copy.Text)
			}
		}
		for i, ep := range t.Episodes {
			number := ep.Number
			if number <= 0 {
				number = i + 1
			}
			if err := q.InsertEntity(ctx, episodeEntity(e.ID, ep, number)); err != nil {
				return err
			}
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &e.ID,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionCreated,
			Changes:    map[string]any{"type": e.Type, "title": e.Title},
		})
	})
	if err != nil {
		return nil, "", err
	}
	s.publish(e.Type, e.ID, nil, domain.ActionCreated)
	out, err := s.store.Q().GetEntity(ctx, e.ID, false)
	return out, TitleAdded, err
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

const podcastRefreshEvery = 30 * time.Minute

func (s *Service) RefreshPodcast(ctx context.Context, id uuid.UUID) (int, error) {
	return s.refreshPodcast(ctx, id, false)
}

func (s *Service) refreshPodcast(ctx context.Context, id uuid.UUID, force bool) (int, error) {
	p, err := writer(ctx)
	if err != nil {
		return 0, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return 0, err
	}
	e, err := s.store.Q().GetEntity(ctx, id, false)
	if err != nil || e.Type != "podcast" {
		return 0, domain.ErrNotFound
	}
	feed, _ := e.Metadata["feed_url"].(string)
	reader, ok := s.providerFor(catalog.KindPodcast).(catalog.FeedReader)
	if feed == "" || !ok {
		return 0, nil
	}
	if !force && e.MetadataFetchedAt != nil && time.Since(*e.MetadataFetchedAt) < podcastRefreshEvery {
		if keys, _, err := s.store.Q().ChildEpisodeKeys(ctx, id); err == nil && len(keys) > 0 {
			return 0, nil
		}
	}
	episodes, err := reader.FeedEpisodes(ctx, feed)
	if err != nil {
		return 0, fmt.Errorf("read the podcast's feed: %w", err)
	}
	added := 0
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		have, highest, err := q.ChildEpisodeKeys(ctx, id)
		if err != nil {
			return err
		}
		for _, ep := range episodes {
			if have[ep.ID] {
				continue
			}
			highest++
			if err := q.InsertEntity(ctx, episodeEntity(id, ep, highest)); err != nil {
				return err
			}
			added++
		}
		source := ""
		if e.MetadataSource != nil {
			source = *e.MetadataSource
		}
		return q.SetMetadata(ctx, id, e.Metadata, source)
	})
	if err != nil {
		return 0, err
	}
	if added > 0 {
		s.publish("episode", uuid.Nil, &id, domain.ActionCreated)
	}
	return added, nil
}

type RefreshResult struct {
	Added     int    `json:"added"`
	AirStatus string `json:"air_status,omitempty"`
}

func (s *Service) RefreshTitle(ctx context.Context, id uuid.UUID, force bool) (*RefreshResult, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	e, err := s.store.Q().GetEntity(ctx, id, false)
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
		if provID == "" {
			return &RefreshResult{}, nil
		}
		prov := s.providerFor(catalog.KindShow)
		if prov == nil {
			return &RefreshResult{}, nil
		}
		t, err := prov.Fetch(ctx, catalog.KindShow, provID)
		if err != nil {
			return nil, err
		}
		md := make(map[string]any, len(e.Metadata)+4)
		for k, v := range e.Metadata {
			md[k] = v
		}
		if t.AirStatus != "" {
			md["air_status"] = t.AirStatus
		}
		if t.Overview != "" {
			md["overview"] = t.Overview
		}
		if t.Runtime > 0 {
			md["runtime"] = t.Runtime
		}
		if t.Network != "" {
			md["network"] = t.Network
		}
		if len(t.Genres) > 0 {
			md["genres"] = t.Genres
		}
		added := 0
		err = s.store.InTx(ctx, func(q *store.Queries) error {
			existing, err := q.ChildEpisodes(ctx, id)
			if err != nil {
				return err
			}
			haveID := map[string]bool{}
			haveSE := map[string]bool{}
			for _, ep := range existing {
				if pid, _ := ep.Metadata["provider_id"].(string); pid != "" {
					haveID[pid] = true
				}
				se := fmt.Sprintf("%d:%d", intMeta(ep.Properties["season"]), intMeta(ep.Properties["number"]))
				haveSE[se] = true
			}
			for i, ep := range t.Episodes {
				num := ep.Number
				if num <= 0 {
					num = i + 1
				}
				se := fmt.Sprintf("%d:%d", ep.Season, num)
				if (ep.ID != "" && haveID[ep.ID]) || haveSE[se] {
					continue
				}
				if err := q.InsertEntity(ctx, episodeEntity(id, ep, num)); err != nil {
					return err
				}
				haveID[ep.ID] = true
				haveSE[se] = true
				added++
			}
			return q.SetMetadata(ctx, id, md, prov.Name())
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
	items, err := s.store.Q().AllOfTypes(bgCtx, false, "show", "podcast")
	if err != nil {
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
		full, err := s.store.Q().GetEntity(bgCtx, it.ID, false)
		if err != nil {
			continue
		}
		if full.MetadataFetchedAt != nil && time.Since(*full.MetadataFetchedAt) < 12*time.Hour {
			continue
		}
		rctx, cancel := context.WithTimeout(bgCtx, 30*time.Second)
		_, _ = s.RefreshTitle(rctx, it.ID, false)
		cancel()
	}
}

type UpNextItem struct {
	Item        domain.EntitySummary  `json:"item"`
	NextEpisode *domain.EntitySummary `json:"next_episode,omitempty" required:"true" doc:"Absent on title entries, which come only with titles=true."`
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

func (s *Service) UpNext(ctx context.Context, titles bool) ([]UpNextItem, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.store.Q().AllOfTypes(ctx, p.IsAI(), "show", "podcast")
	if err != nil {
		return nil, err
	}
	today := time.Now().UTC().Format("2006-01-02")
	episodes := []UpNextItem{}
	watched := map[uuid.UUID]int{}
	for _, it := range items {
		st, _ := it.Properties["status"].(string)
		if st == "dropped" || st == "done" {
			continue
		}
		eps, err := s.store.Q().ChildEpisodes(ctx, it.ID)
		if p.IsAI() {
			eps = visibleEpisodes(eps)
		}
		if err != nil || len(eps) == 0 {
			continue
		}
		seen := 0
		var nextAired, nextAny *domain.EntitySummary
		for i := range eps {
			if done, _ := eps[i].Properties["done"].(bool); done {
				seen++
				continue
			}
			if nextAny == nil {
				nextAny = &eps[i]
			}
			aired, _ := eps[i].Metadata["aired"].(string)
			if nextAired == nil && (aired == "" || aired <= today) {
				nextAired = &eps[i]
			}
		}
		watched[it.ID] = seen
		if st != "in_progress" && seen == 0 {
			continue
		}
		pick := nextAired
		if pick == nil {
			pick = nextAny
		}
		if pick == nil {
			continue
		}
		aired, _ := pick.Metadata["aired"].(string)
		episodes = append(episodes, UpNextItem{
			Item:        it,
			NextEpisode: pick,
			Watched:     seen,
			Total:       len(eps),
			Remaining:   len(eps) - seen,
			Aired:       aired,
		})
	}
	out, err := s.inSeriesOrder(ctx, p, episodes, watched)
	if err != nil {
		return nil, err
	}
	if !titles {
		out = slices.DeleteFunc(out, func(u UpNextItem) bool { return u.NextEpisode == nil })
	}
	return out, nil
}

type upNextEntry struct {
	UpNextItem
	at time.Time
}

func (s *Service) inSeriesOrder(ctx context.Context, p domain.Principal, episodes []UpNextItem, watched map[uuid.UUID]int) ([]UpNextItem, error) {
	allSeries, err := s.store.Q().AllOfTypes(ctx, p.IsAI(), "series")
	if err != nil {
		return nil, err
	}
	rels, err := s.store.Q().ListRelationsByType(ctx, domain.RelationInSeries)
	if err != nil {
		return nil, err
	}
	bySeries := map[uuid.UUID][]domain.Relation{}
	var memberIDs []uuid.UUID
	for _, r := range rels {
		bySeries[r.SourceID] = append(bySeries[r.SourceID], r)
		memberIDs = append(memberIDs, r.TargetID)
	}
	visible, err := s.store.Q().SummariesOf(ctx, memberIDs, p.IsAI())
	if err != nil {
		return nil, err
	}
	entryOf := map[uuid.UUID]int{}
	for i, u := range episodes {
		entryOf[u.Item.ID] = i
	}
	finished := func(it domain.EntitySummary) bool {
		st, _ := it.Properties["status"].(string)
		return st == "done" || st == "dropped"
	}
	watchedOf := func(it domain.EntitySummary) int {
		if n, ok := watched[it.ID]; ok || (it.Type != "show" && it.Type != "podcast") {
			return n
		}
		eps, err := s.store.Q().ChildEpisodes(ctx, it.ID)
		if err != nil {
			return 0
		}
		if p.IsAI() {
			eps = visibleEpisodes(eps)
		}
		n := 0
		for _, ep := range eps {
			if done, _ := ep.Properties["done"].(bool); done {
				n++
			}
		}
		watched[it.ID] = n
		return n
	}
	active := func(it domain.EntitySummary) bool {
		if _, ok := entryOf[it.ID]; ok {
			return true
		}
		st, _ := it.Properties["status"].(string)
		return st == "in_progress" || (!finished(it) && watchedOf(it) > 0)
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

func (s *Service) ShowProgress(ctx context.Context, id uuid.UUID) (*ShowProgressSummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	e, err := s.store.Q().GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "show" && e.Type != "podcast" {
		return nil, domain.Invalid("id", "not a show or podcast")
	}
	eps, err := s.store.Q().ChildEpisodes(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.IsAI() {
		eps = visibleEpisodes(eps)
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
		Item: domain.EntitySummary{
			ID: e.ID, Type: e.Type, Title: e.Title, ParentID: e.ParentID,
			Properties: e.Properties, Metadata: e.Metadata, Locked: e.Locked, UpdatedAt: e.UpdatedAt,
		},
		Watched:     watched,
		Total:       len(eps),
		Remaining:   len(eps) - watched,
		NextEpisode: next,
		Seasons:     seasons,
	}, nil
}

func visibleEpisodes(eps []domain.EntitySummary) []domain.EntitySummary {
	out := eps[:0:0]
	for _, ep := range eps {
		if !ep.Locked {
			out = append(out, ep)
		}
	}
	return out
}

func (s *Service) ListBookEditions(ctx context.Context, bookID uuid.UUID) ([]catalog.Edition, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &bookID); err != nil {
		return nil, err
	}
	e, err := s.store.Q().GetEntity(ctx, bookID, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "book" {
		return nil, domain.Invalid("id", "not a book")
	}
	workID, _ := e.Metadata["provider_id"].(string)
	if workID == "" {
		return []catalog.Edition{}, nil
	}
	ol, ok := s.providerFor(catalog.KindBook).(*catalog.OpenLibrary)
	if !ok {
		return []catalog.Edition{}, nil
	}
	return ol.Editions(ctx, workID)
}

func (s *Service) SetBookEdition(ctx context.Context, bookID uuid.UUID, editionID string) (*domain.Entity, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &bookID); err != nil {
		return nil, err
	}
	e, err := s.store.Q().GetEntity(ctx, bookID, false)
	if err != nil {
		return nil, err
	}
	if e.Type != "book" {
		return nil, domain.Invalid("id", "not a book")
	}
	ol, ok := s.providerFor(catalog.KindBook).(*catalog.OpenLibrary)
	if !ok {
		return nil, domain.Invalid("edition_id", "book catalog unavailable")
	}
	ed, err := ol.Edition(ctx, strings.TrimSpace(editionID))
	if err != nil {
		return nil, domain.Invalid("edition_id", "%s", err.Error())
	}
	md := make(map[string]any, len(e.Metadata)+6)
	for k, v := range e.Metadata {
		md[k] = v
	}
	if ed.Pages > 0 {
		md["pages"] = ed.Pages
	}
	if ed.ISBN != "" {
		md["isbn"] = ed.ISBN
	}
	if ed.Publisher != "" {
		md["publisher"] = ed.Publisher
	}
	if ed.Published != "" {
		md["published"] = ed.Published
		if y := editionYear.FindString(ed.Published); y != "" {
			md["year"], _ = strconv.Atoi(y)
		}
	}
	if ed.Format != "" {
		md["edition_format"] = ed.Format
	}
	if ed.Title != "" {
		md["edition_title"] = ed.Title
	}
	if ed.Cover != "" {
		if keys, err := s.cacher.Cache(ctx, ed.Cover); err == nil {
			md["poster"] = keys
			delete(md, "poster_url")
		} else {
			md["poster_url"] = ed.Cover
		}
	}
	if err := s.store.Q().SetMetadata(ctx, bookID, md, ol.Name()); err != nil {
		return nil, err
	}
	in := UpdateEntityInput{Properties: map[string]any{"edition_id": ed.ID}}
	if title := strings.TrimSpace(ed.Title); title != "" {
		in.Title = &title
	}
	return s.UpdateEntity(ctx, bookID, in)
}

var editionYear = regexp.MustCompile(`\b[12]\d{3}\b`)

func (s *Service) GetArticleCopy(ctx context.Context, id uuid.UUID) (string, error) {
	p, err := principal(ctx)
	if err != nil {
		return "", err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return "", err
	}
	return s.store.Q().GetArticleCopy(ctx, id)
}

func (s *Service) SetEpisodeDone(ctx context.Context, episodeID uuid.UUID, done bool) (*domain.Entity, error) {
	return s.UpdateEntity(ctx, episodeID, UpdateEntityInput{
		Properties: map[string]any{"done": done},
	})
}

func (s *Service) SetPlaylistTracks(ctx context.Context, playlistID uuid.UUID, trackIDs []uuid.UUID) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &playlistID); err != nil {
		return err
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		e, err := q.GetEntity(ctx, playlistID, false)
		if err != nil || e.Type != "playlist" {
			return domain.ErrNotFound
		}
		for _, id := range trackIDs {
			t, err := q.GetEntity(ctx, id, false)
			if errors.Is(err, domain.ErrNotFound) || (err == nil && t.Type != "track") {
				return domain.Invalid("track_ids", "%s is not a track", id)
			} else if err != nil {
				return err
			}
		}
		before, err := q.RelationTargets(ctx, playlistID, domain.RelationInPlaylist)
		if err != nil {
			return err
		}
		if before == nil {
			before = []uuid.UUID{}
		}
		if err := q.ReplaceRelations(ctx, playlistID, domain.RelationInPlaylist, trackIDs); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID: &playlistID, ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action:  domain.ActionUpdated,
			Changes: map[string]any{"type": e.Type, "title": e.Title, "tracks_before": before},
		})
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
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	var loc *time.Location
	if timeZone == "" {
		if loc, err = time.LoadLocation(s.GetSettingString(ctx, "time_zone", "UTC")); err != nil {
			loc = time.UTC
		}
	} else if loc, err = time.LoadLocation(timeZone); err != nil {
		return nil, domain.Invalid("tz", "unknown time zone %q", timeZone)
	}
	if fromDate == "" {
		fromDate = time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02")
	}
	if toDate == "" {
		toDate = time.Now().UTC().AddDate(0, 1, 7).Format("2006-01-02")
	}
	fromT, err1 := time.Parse("2006-01-02", fromDate)
	toT, err2 := time.Parse("2006-01-02", toDate)
	if err1 != nil || err2 != nil {
		return nil, domain.Invalid("date", "from and to must be YYYY-MM-DD")
	}

	items, err := s.store.Q().ScheduleCandidates(ctx, fromDate, toDate, p.IsAI())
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
			if due == "" || (due >= fromDate && due <= toDate) || (!done && due < fromDate) {
				out = append(out, ScheduleItem{
					ID: it.ID, Kind: "task", Title: it.Title, Date: due, DueTime: dueTime,
					Done: done, Priority: prio, Repeat: rep, Properties: it.Properties,
				})
			}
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
		cur := occurrenceDate(baseDate, rep, every, i)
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

func addMonths(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	lastDay := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(d.Day(), lastDay)-1)
}

func occurrenceDate(base time.Time, rep string, every, i int) time.Time {
	switch rep {
	case "daily":
		return base.AddDate(0, 0, every*i)
	case "weekly":
		return base.AddDate(0, 0, 7*every*i)
	case "monthly":
		return addMonths(base, every*i)
	case "yearly":
		return addMonths(base, 12*every*i)
	default:
		return base.AddDate(100*i, 0, 0)
	}
}

func advanceDate(d time.Time, rep string, every int) time.Time {
	return occurrenceDate(d, rep, every, 1)
}

func (s *Service) CompleteTask(ctx context.Context, id uuid.UUID, done bool) (*domain.Entity, error) {
	cur, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Type != "task" {
		return nil, domain.Invalid("id", "not a task")
	}
	if !done {
		return s.UpdateEntity(ctx, id, UpdateEntityInput{
			Properties: map[string]any{"done": false, "completed_at": nil},
		})
	}
	if rep, ok := cur.Properties["repeat"].(string); ok && rep != "" {
		dueStr, _ := cur.Properties["due_date"].(string)
		if d, err := time.Parse("2006-01-02", dueStr); err == nil {
			everyF, _ := cur.Properties["repeat_every"].(float64)
			next := advanceDate(d, rep, max(1, int(everyF)))
			untilStr, _ := cur.Properties["repeat_until"].(string)
			if untilStr == "" || next.Format("2006-01-02") <= untilStr {
				return s.UpdateEntity(ctx, id, UpdateEntityInput{
					Properties: map[string]any{"due_date": next.Format("2006-01-02"), "done": false},
				})
			}
		}
	}
	return s.UpdateEntity(ctx, id, UpdateEntityInput{
		Properties: map[string]any{
			"done":         true,
			"completed_at": time.Now().UTC().Format(time.RFC3339),
		},
	})
}

func (s *Service) runReminders(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	fired := map[string]bool{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.checkDueReminders(ctx, fired)
		}
	}
}

func (s *Service) checkDueReminders(ctx context.Context, fired map[string]bool) {
	tasks, err := s.store.Q().OpenTasksDueSince(ctx, time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02"))
	if err != nil {
		return
	}
	defaultTZ := s.GetSettingString(ctx, "time_zone", "UTC")
	now := time.Now().UTC()
	for _, t := range tasks {
		if done, _ := t.Properties["done"].(bool); done {
			continue
		}
		dueDate, _ := t.Properties["due_date"].(string)
		dueTime, _ := t.Properties["due_time"].(string)
		if dueDate == "" || dueTime == "" {
			continue
		}
		tzName, _ := t.Properties["time_zone"].(string)
		if tzName == "" {
			tzName = defaultTZ
		}
		loc, err := time.LoadLocation(tzName)
		if err != nil {
			loc = time.UTC
		}
		dueAt, err := time.ParseInLocation("2006-01-02 15:04", dueDate+" "+dueTime, loc)
		if err != nil {
			continue
		}
		key := fmt.Sprintf("%s@%s %s", t.ID, dueDate, dueTime)
		if fired[key] {
			continue
		}
		if now.After(dueAt) && now.Sub(dueAt) < 10*time.Minute {
			fired[key] = true
			id := t.ID
			_ = s.store.Q().InsertNotification(ctx, store.Notification{
				Kind: "reminder", Title: t.Title, Body: fmt.Sprintf("Due %s %s", dueDate, dueTime), EntityID: &id,
			})
			s.publish("notification", id, nil, "created")
			s.wakePhones(push.New)
		}
	}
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

func (s *Service) AddTitles(ctx context.Context, reqs []TitleRequest) []TitleResult {
	out := make([]TitleResult, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, s.addTitleRequest(ctx, r))
	}
	return out
}

func (s *Service) addTitleRequest(ctx context.Context, r TitleRequest) TitleResult {
	res := TitleResult{ProviderID: r.ProviderID}
	e, outcome, err := s.AddCatalogTitle(ctx, r.Kind, strings.TrimSpace(r.ProviderID), r.Status)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.ID, res.Title, res.Result = &e.ID, e.Title, outcome
	var notes []string
	if title := strings.TrimSpace(r.Title); title != "" && title != e.Title {
		if outcome == TitleExisting {
			notes = append(notes, "title not changed")
		} else if e, err = s.UpdateEntity(ctx, e.ID, UpdateEntityInput{Title: &title}); err != nil {
			res.Error = err.Error()
			return res
		} else {
			res.Title = e.Title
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
		res.Series = "not added to the series: " + err.Error()
		return res
	}
	if ch == nil {
		return res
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
	return res
}
