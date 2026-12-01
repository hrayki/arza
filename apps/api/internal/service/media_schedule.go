package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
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

func (s *Service) AddTitle(ctx context.Context, kind catalog.Kind, providerID, status string) (*domain.Entity, bool, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, false, err
	}
	prov := s.providerFor(kind)
	if prov == nil {
		return nil, false, domain.Invalid("kind", "unsupported catalog kind %q", kind)
	}
	if existingID, ok, err := s.store.Q().FindByExternalID(ctx, prov.Name(), providerID); err == nil && ok {
		if err := s.checkLockedForAI(ctx, p, &existingID); err != nil {
			return nil, false, err
		}
		e, err := s.store.Q().GetEntity(ctx, existingID, false)
		return e, true, err
	}
	t, err := prov.Fetch(ctx, kind, providerID)
	if err != nil {
		return nil, false, err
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
		return nil, false, err
	}
	props, err := entityType.ApplyProperties(map[string]any{}, map[string]any{"status": status})
	if err != nil {
		return nil, false, err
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
		return nil, false, err
	}
	s.publish(e.Type, e.ID, nil, domain.ActionCreated)
	out, err := s.store.Q().GetEntity(ctx, e.ID, false)
	return out, false, err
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
	if e.MetadataFetchedAt != nil && time.Since(*e.MetadataFetchedAt) < podcastRefreshEvery {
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
