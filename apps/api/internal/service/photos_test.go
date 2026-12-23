package service

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestMonthsOfPhotosFollowTheTimeZoneAndTheAlbum(t *testing.T) {
	l := newLibrary(t)
	root, err := l.builtinRoot(owner, domain.BuiltinPhotos)
	l.ok(err)
	folder := func(title string, parent uuid.UUID) uuid.UUID {
		return l.put(domain.Entity{Type: domain.TypeFileFolder, Title: title, ParentID: &parent})
	}
	trips := folder("Trips", root)
	lisbon := folder("Lisbon", trips)
	add := func(title, taken string, parent uuid.UUID, favourite bool) {
		l.put(domain.Entity{Type: domain.TypeFile, Title: title, ParentID: &parent,
			Properties: domain.Fields(domain.FileProperties{Favourite: favourite}),
			Metadata:   domain.Fields(domain.FileMetadata{Kind: domain.FileImage, TakenAt: domain.Moment(taken)})})
	}
	add("noon", "2026-04-10T10:00:00.000000000Z", root, false)
	add("eve", "2026-04-30T20:00:00.000000000Z", trips, true)
	add("after midnight in Berlin", "2026-04-30T22:30:00.000000000Z", lisbon, false)
	add("a year before", "2025-04-30T10:00:00.000000000Z", lisbon, true)

	for _, c := range []struct {
		of   PhotosQuery
		tz   string
		want string
	}{
		{PhotosQuery{}, "Europe/Berlin", "[{2026-05 1} {2026-04 2} {2025-04 1}]"},
		{PhotosQuery{}, "UTC", "[{2026-04 3} {2025-04 1}]"},
		{PhotosQuery{AlbumID: &trips}, "Europe/Berlin", "[{2026-05 1} {2026-04 1} {2025-04 1}]"},
		{PhotosQuery{Loose: true}, "Europe/Berlin", "[{2026-04 1}]"},
		{PhotosQuery{Favourite: true}, "Europe/Berlin", "[{2026-04 1} {2025-04 1}]"},
	} {
		l.zone(c.tz)
		months, err := l.PhotoMonths(owner, c.of)
		l.ok(err)
		if got := fmt.Sprint(months); got != c.want {
			t.Errorf("%+v in %s: %s, want %s", c.of, c.tz, got, c.want)
		}
		for _, m := range months {
			photos, err := l.PhotosOfMonth(owner, m.Month, c.of)
			l.ok(err)
			if len(photos) != m.Count {
				t.Errorf("%s in %s was said to have %d and has %d", m.Month, c.tz, m.Count, len(photos))
			}
		}
	}
}
