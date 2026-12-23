package service

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type UpNextItem struct {
	Item             domain.EntitySummary  `json:"item" of:"title"`
	NextEpisode      *domain.EntitySummary `json:"next_episode,omitempty" of:"episode"`
	FollowingEpisode *domain.EntitySummary `json:"following_episode,omitempty" of:"episode" doc:"The episode that is next once next_episode is done. Missing when no other is out."`
	Watched          int                   `json:"watched"`
	Total            int                   `json:"total"`
	Remaining        int                   `json:"remaining"`
	Aired            domain.Date           `json:"aired,omitempty"`
	Series           *UpNextSeries         `json:"series,omitempty"`
}

type UpNextSeries struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Position float64   `json:"position"`
	Label    string    `json:"label,omitempty"`
	Done     int       `json:"done"`
	Total    int       `json:"total"`
}

func (s *Service) UpNext(ctx context.Context) ([]UpNextItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	items, err := view.AllOfTypes(ctx, domain.TypeShow, domain.TypePodcast)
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
	next := map[uuid.UUID][]uuid.UUID{}
	for _, it := range items {
		p := progress[it.ID]
		switch {
		case statusOf(it.Properties) != domain.StatusInProgress && p.Watched == 0:
		case len(p.Out) > 0:
			next[it.ID] = p.Out
		case p.Next != nil:
			next[it.ID] = []uuid.UUID{*p.Next}
		}
	}
	picked, err := view.SummariesOf(ctx, slices.Concat(slices.Collect(maps.Values(next))...))
	if err != nil {
		return nil, err
	}
	underway := []UpNextItem{}
	for _, it := range items {
		p, up := progress[it.ID], UpNextItem{Item: it}
		for i, id := range next[it.ID] {
			if ep, ok := picked[id]; ok && i == 0 {
				up.NextEpisode, up.Aired = &ep, domain.Read[domain.EpisodeMetadata](ep.Metadata).Aired
			} else if ok {
				up.FollowingEpisode = &ep
			}
		}
		if up.NextEpisode != nil {
			up.Watched, up.Total, up.Remaining = p.Watched, p.Total, p.Total-p.Watched
			underway = append(underway, up)
		}
	}
	titles, err := view.TitlesInProgress(ctx)
	if err != nil {
		return nil, err
	}
	for _, it := range titles {
		underway = append(underway, UpNextItem{Item: it})
	}
	return inSeriesOrder(ctx, view, underway, progress)
}

type upNextEntry struct {
	UpNextItem
	at time.Time
}

func finished(it domain.EntitySummary) bool { return statusOf(it.Properties).Finished() }

func inSeriesOrder(ctx context.Context, view *store.Queries, underway []UpNextItem, progress map[uuid.UUID]store.Progress) ([]UpNextItem, error) {
	allSeries, err := view.AllOfTypes(ctx, domain.TypeSeries)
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
	for i, u := range underway {
		entryOf[u.Item.ID] = i
	}
	active := func(it domain.EntitySummary) bool {
		if _, ok := entryOf[it.ID]; ok {
			return true
		}
		return statusOf(it.Properties) == domain.StatusInProgress || (!finished(it) && progress[it.ID].Watched > 0)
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
			if statusOf(m.item.Properties) == domain.StatusDone {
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
			if underway[i].Series == nil {
				underway[i].Series = info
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
	for _, u := range underway {
		if behind[u.Item.ID] && !current[u.Item.ID] {
			continue
		}
		out = append(out, upNextEntry{UpNextItem: u, at: u.Item.UpdatedAt})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	res := make([]UpNextItem, 0, len(out))
	listed := map[uuid.UUID]bool{}
	for _, e := range out {
		if !listed[e.Item.ID] {
			res = append(res, e.UpNextItem)
		}
		listed[e.Item.ID] = true
	}
	return res, nil
}
