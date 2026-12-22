package domain

import (
	"cmp"
	"slices"
	"strings"
)

type Song struct {
	ID          Ref
	Artist      string
	AlbumArtist string
	TagArtist   string
	TagAlbum    string
	Folder      string
	Disc        int
	Number      int
	Compilation bool
	Trashed     bool
}

type Album struct {
	ID     Ref
	Artist string
	Songs  []Song
}

func AlbumFor(song Song, sameTitle []Album) (Ref, bool) {
	i := -1
	if song.Artist != "" {
		i = slices.IndexFunc(sameTitle, func(a Album) bool { return strings.EqualFold(a.Artist, song.Artist) })
	}
	if i < 0 && song.AlbumArtist == "" {
		i = slices.IndexFunc(sameTitle, func(a Album) bool { return a.mayHold(song) })
	}
	if i < 0 {
		return "", false
	}
	return sameTitle[i].ID, true
}

func (a Album) mayHold(song Song) bool {
	beside, taken := false, false
	for _, other := range a.Songs {
		if song.Compilation && other.Compilation {
			return true
		}
		beside = beside || other.Folder == song.Folder
		taken = taken || song.sharesNumber(other)
	}
	return beside && !taken
}

func (s Song) sharesNumber(o Song) bool {
	return s.Number > 0 && s.Number == o.Number && max(s.Disc, 1) == max(o.Disc, 1)
}

func (s Song) asImported(album string) bool {
	return s.Artist != "" && strings.EqualFold(s.Artist, cmp.Or(s.AlbumArtist, s.TagArtist)) && strings.EqualFold(s.TagAlbum, album)
}

func (a Album) Misfiled(title string, fromCatalog bool) [][]Song {
	own := func(s Song) bool { return strings.EqualFold(s.Artist, a.Artist) }
	clashes := func(s Song) bool {
		return !s.Trashed && slices.ContainsFunc(a.Songs, func(o Song) bool {
			return own(o) && !o.Trashed && s.sharesNumber(o) && !(s.Compilation && o.Compilation)
		})
	}
	other := func(s Song) bool { return !own(s) && s.asImported(title) && (s.AlbumArtist != "" || !fromCatalog) }
	clashing := map[string]bool{}
	for _, s := range a.Songs {
		if s.AlbumArtist == "" && other(s) && clashes(s) {
			clashing[strings.ToLower(s.Artist)] = true
		}
	}
	var groups [][]Song
	at := map[string]int{}
	for _, s := range a.Songs {
		artist := strings.ToLower(s.Artist)
		if !other(s) || (s.AlbumArtist == "" && !clashing[artist]) {
			continue
		}
		i, seen := at[artist]
		if !seen {
			i, at[artist], groups = len(groups), len(groups), append(groups, nil)
		}
		groups[i] = append(groups[i], s)
	}
	if len(groups) > 0 && !slices.ContainsFunc(a.Songs, own) {
		slices.SortStableFunc(groups, func(x, y []Song) int { return cmp.Compare(len(y), len(x)) })
		groups = groups[1:]
	}
	return groups
}
