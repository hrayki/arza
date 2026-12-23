package service

import (
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestAPlaySentLateCountsOnceAndWhenItWasPlayed(t *testing.T) {
	l := newLibrary(t)
	song := l.put(domain.Entity{Type: domain.TypeTrack, Title: "On the train"})
	played := time.Now().AddDate(0, 0, -3)
	late := Listen{ID: domain.NewID(), TrackID: song, Seconds: 200, PlayedAt: played}
	for range 2 {
		l.ok(l.RecordListen(owner, late))
	}
	for days, want := range map[int]int{2: 0, 7: 1} {
		stats, err := l.MusicStats(owner, days)
		l.ok(err)
		if stats.TotalPlays != want {
			t.Errorf("%d plays in the last %d days, want %d", stats.TotalPlays, days, want)
		}
		if want > 0 && !stats.Recent[0].PlayedAt.Equal(played) {
			t.Errorf("played at %s, want %s", stats.Recent[0].PlayedAt, played)
		}
	}

	l.ok(l.RecordListen(owner, Listen{TrackID: song, PlayedAt: time.Now().AddDate(1, 0, 0)}))
	stats, err := l.MusicStats(owner, 2)
	l.ok(err)
	if stats.TotalPlays != 1 || stats.Recent[0].PlayedAt.After(time.Now()) {
		t.Errorf("a play from a phone whose clock is ahead: %+v", stats.Recent)
	}
}
