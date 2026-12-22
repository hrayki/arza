package service

import (
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestAShowsStatusFollowsWhatWasWatched(t *testing.T) {
	l := newLibrary(t)
	show := l.item(domain.TypeShow, "Severance", map[string]any{"status": "want"})
	episode := func(title string, season, number int, aired string) *domain.Entity {
		e, err := l.CreateEntity(owner, CreateEntityInput{Type: domain.TypeEpisode, Title: title, ParentID: &show.ID,
			Properties: map[string]any{"season": season, "number": number, "done": false}})
		l.ok(err)
		l.sql(`UPDATE entities SET metadata = json_object('aired', ?) WHERE id = ?`, aired, e.ID.String())
		return e
	}
	first, second := episode("Good News About Hell", 1, 1, "2022-02-18"), episode("Half Loop", 1, 2, "2022-02-18")
	episode("Not out yet", 2, 1, "2999-01-01")
	extra := episode("Behind the scenes", 0, 1, "2022-02-18")

	for _, step := range []struct {
		does    string
		episode *domain.Entity
		done    bool
		status  domain.Status
	}{
		{"watching the first episode", first, true, domain.StatusInProgress},
		{"watching everything that is out", second, true, domain.StatusDone},
		{"taking one back", second, false, domain.StatusInProgress},
		{"taking back the last one", first, false, domain.StatusWant},
		{"watching only an extra", extra, true, domain.StatusInProgress},
		{"taking the extra back", extra, false, domain.StatusWant},
	} {
		_, err := l.SetEpisodeDone(owner, step.episode.ID, step.done)
		l.ok(err)
		if got := statusOf(l.read(show.ID).Properties); got != step.status {
			t.Fatalf("after %s the show is %q, want %q", step.does, got, step.status)
		}
	}

	l.sql(`UPDATE entities SET properties = json_set(properties, '$.status', 'dropped') WHERE id = ?`, show.ID.String())
	_, err := l.SetEpisodeDone(owner, first.ID, false)
	l.ok(err)
	if got := statusOf(l.read(show.ID).Properties); got != domain.StatusDropped {
		t.Fatalf("a stopped show with nothing watched became %q", got)
	}
	_, err = l.SetEpisodeDone(owner, first.ID, true)
	l.ok(err)
	if got := statusOf(l.read(show.ID).Properties); got != domain.StatusInProgress {
		t.Fatalf("a stopped show that is watched again is %q", got)
	}
}
