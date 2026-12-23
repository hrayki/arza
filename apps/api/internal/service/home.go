package service

import (
	"context"
	"slices"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type Home struct {
	Date      domain.Date            `json:"date" doc:"The day it is in time_zone."`
	TimeZone  string                 `json:"time_zone" doc:"The IANA time zone its days and times are in."`
	Schedule  []ScheduleItem         `json:"schedule" doc:"The events and tasks of today and the week after it."`
	Overdue   []domain.EntitySummary `json:"overdue" of:"task" doc:"Open tasks that were due before today, the last due first."`
	UpNext    []UpNextItem           `json:"up_next" doc:"The first of listUpNext, without episodes that aren't out."`
	ToRead    []domain.EntitySummary `json:"to_read" of:"article" doc:"Unread articles: the ones begun, then the newest."`
	Notes     []domain.EntitySummary `json:"notes" of:"note" doc:"The last changed."`
	Files     []domain.EntitySummary `json:"files" of:"file" doc:"The last added, without photos and videos."`
	OnThisDay []PhotoItem            `json:"on_this_day" doc:"Photos taken on this day in earlier years."`
	Empty     bool                   `json:"empty" doc:"True while the library holds nothing at all."`
}

const (
	homeDaysAhead = 7
	homeAhead     = 60
	homeOverdue   = 200
	homeUpNext    = 4
	homeToRead    = 4
	homeNotes     = 5
	homeFiles     = 5
	homePhotos    = 24
)

func (s *Service) Home(ctx context.Context, timeZone string) (*Home, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, timeZone)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(zone)
	today := dateOf(now)
	home := &Home{Date: domain.Date(today.Format(time.DateOnly)), TimeZone: zone.String()}

	planned, err := schedule(ctx, view, today, today.AddDate(0, 0, homeDaysAhead), zones{owners: s.ownersZone(ctx), shown: zone})
	if err != nil {
		return nil, err
	}
	home.Schedule, home.Overdue = home.sorted(planned)

	upNext, err := s.UpNext(ctx)
	if err != nil {
		return nil, err
	}
	home.UpNext = firstOf(slices.DeleteFunc(upNext, func(u UpNextItem) bool { return u.Aired > home.Date }), homeUpNext)
	if home.ToRead, err = view.ArticlesToRead(ctx, homeToRead); err != nil {
		return nil, err
	}
	if home.Notes, err = view.ListEntities(ctx, domain.ListFilter{Types: []domain.Type{domain.TypeNote}, Limit: homeNotes}); err != nil {
		return nil, err
	}
	if home.Files, err = view.NewestFiles(ctx, homeFiles); err != nil {
		return nil, err
	}
	photos, err := s.PhotosOnThisDay(ctx, timeZone)
	if err != nil {
		return nil, err
	}
	home.OnThisDay = firstOf(photos, homePhotos)
	if home.bare() {
		held, err := view.HoldsAnything(ctx)
		home.Empty = !held
		return home, err
	}
	return home, nil
}

func (h *Home) sorted(planned []ScheduleItem) (week []ScheduleItem, overdue []domain.EntitySummary) {
	week, overdue = []ScheduleItem{}, []domain.EntitySummary{}
	ahead := 0
	for _, it := range planned {
		switch {
		case it.Item.Type == domain.TypeTask && it.Date < h.Date:
			if it.Date != "" {
				overdue = append(overdue, it.Item)
			}
			continue
		case it.Date > h.Date:
			ahead++
		}
		if ahead <= homeAhead {
			week = append(week, it)
		}
	}
	slices.Reverse(overdue)
	return week, firstOf(overdue, homeOverdue)
}

func (h *Home) bare() bool {
	return len(h.Schedule)+len(h.Overdue)+len(h.UpNext)+len(h.ToRead)+len(h.Notes)+len(h.Files)+len(h.OnThisDay) == 0
}

func firstOf[T any](all []T, most int) []T { return all[:min(most, len(all))] }
