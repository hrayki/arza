package service

import (
	"bytes"
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type FilePicture struct {
	FileID  uuid.UUID `json:"file_id"`
	Version int       `json:"version"`
}

type MusicCover struct {
	Poster    *domain.Cover `json:"poster,omitempty" doc:"An album's cover, kept on this server."`
	PosterURL string        `json:"poster_url,omitempty" doc:"An album's cover outside, when it couldn't be kept."`
	Picture   *FilePicture  `json:"picture,omitempty" doc:"A song's file to take the thumbnail of, when no album cover is there."`
}

type MusicAlbum struct {
	ID       uuid.UUID  `json:"id"`
	Title    string     `json:"title"`
	Artist   string     `json:"artist,omitempty" doc:"The album's artist, or else its first song's."`
	ArtistID *uuid.UUID `json:"artist_id,omitempty"`
	Year     int        `json:"year,omitempty"`
	Songs    int        `json:"songs"`
	MusicCover
}

type MusicArtist struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Songs  int       `json:"songs"`
	Albums int       `json:"albums" doc:"Albums its songs are on."`
	MusicCover
}

type MusicPlaylist struct {
	ID     uuid.UUID    `json:"id"`
	Title  string       `json:"title"`
	Songs  int          `json:"songs"`
	Covers []MusicCover `json:"covers" doc:"Those of its first songs, at most four, each once."`
}

type MusicLibrary struct {
	FolderID  uuid.UUID       `json:"folder_id" doc:"The Music folder: what is uploaded there becomes songs."`
	Songs     int             `json:"songs" doc:"How many songs there are."`
	Singles   int             `json:"singles" doc:"How many songs have no album."`
	Albums    []MusicAlbum    `json:"albums" doc:"By artist, year and title."`
	Artists   []MusicArtist   `json:"artists" doc:"By name."`
	Playlists []MusicPlaylist `json:"playlists" doc:"The last changed first."`
}

type Song struct {
	ID          uuid.UUID     `json:"id"`
	Title       string        `json:"title"`
	FileID      uuid.UUID     `json:"file_id"`
	Version     int           `json:"version" doc:"The file's version, which changes when the file does."`
	Artist      string        `json:"artist,omitempty"`
	ArtistID    *uuid.UUID    `json:"artist_id,omitempty"`
	Album       string        `json:"album,omitempty"`
	AlbumID     *uuid.UUID    `json:"album_id,omitempty"`
	TrackNumber int           `json:"track_number,omitempty"`
	DiscNumber  int           `json:"disc_number,omitempty"`
	Duration    float64       `json:"duration" doc:"Seconds."`
	Plays       int           `json:"plays" doc:"How often it was listened to."`
	Poster      *domain.Cover `json:"poster,omitempty" doc:"Its album's cover, kept on this server."`
	PosterURL   string        `json:"poster_url,omitempty" doc:"Its album's cover outside, when it couldn't be kept."`
	Thumb       bool          `json:"thumb" doc:"True when its file has a thumbnail."`
}

type SongsQuery struct {
	AlbumID    *uuid.UUID
	ArtistID   *uuid.UUID
	PlaylistID *uuid.UUID
	Singles    bool
	IDs        []uuid.UUID
	Sort       domain.SongSort
	Limit      int
	Offset     int
}

type SongsPage struct {
	Songs   []Song  `json:"songs"`
	Total   int     `json:"total" doc:"How many songs match, not only the ones listed here."`
	Seconds float64 `json:"seconds" doc:"How long all that match play."`
}

type shelvedAlbum struct {
	title     string
	artist    *uuid.UUID
	year      int
	poster    *domain.Cover
	posterURL string
}

type musicShelf struct {
	folder  uuid.UUID
	songs   []store.Song
	albums  map[uuid.UUID]shelvedAlbum
	artists map[uuid.UUID]string
}

func (s *Service) musicShelf(ctx context.Context) (*store.Queries, *musicShelf, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, nil, err
	}
	music := &musicShelf{albums: map[uuid.UUID]shelvedAlbum{}, artists: map[uuid.UUID]string{}}
	if music.folder, err = s.builtinRoot(ctx, domain.BuiltinMusic); err != nil {
		return nil, nil, err
	}
	if music.songs, err = view.Songs(ctx, music.folder); err != nil {
		return nil, nil, err
	}
	named, err := view.AllOfTypes(ctx, domain.TypeAlbum, domain.TypeArtist)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range named {
		if item.Type == domain.TypeArtist {
			music.artists[item.ID] = item.Title
		}
	}
	for _, item := range named {
		if item.Type != domain.TypeAlbum {
			continue
		}
		about := domain.Read[domain.TitleMetadata](item.Metadata)
		album := shelvedAlbum{title: item.Title, year: about.Year, poster: about.Poster, posterURL: about.PosterURL}
		if id, err := uuid.Parse(string(domain.Read[domain.AlbumProperties](item.Properties).Artist)); err == nil {
			album.artist = among(music.artists, &id)
		}
		music.albums[item.ID] = album
	}
	for i := range music.songs {
		song := &music.songs[i]
		song.Album, song.Artist = among(music.albums, song.Album), among(music.artists, song.Artist)
	}
	return view, music, nil
}

func among[T any](known map[uuid.UUID]T, id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	if _, ok := known[*id]; !ok {
		return nil
	}
	return id
}

func (s *musicShelf) artistName(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return s.artists[*id]
}

func (s *musicShelf) albumOf(id *uuid.UUID) shelvedAlbum {
	if id == nil {
		return shelvedAlbum{}
	}
	return s.albums[*id]
}

type collation struct {
	collator *collate.Collator
	buffer   collate.Buffer
	keys     map[string]string
}

func newCollation() *collation {
	return &collation{collator: collate.New(language.Und, collate.IgnoreCase), keys: map[string]string{}}
}

func (c *collation) key(name string) string {
	key, ok := c.keys[name]
	if !ok {
		key = string(c.collator.KeyFromString(&c.buffer, name))
		c.buffer.Reset()
		c.keys[name] = key
	}
	return key
}

func (c *collation) compare(a, b string) int {
	if a == b {
		return 0
	}
	return cmp.Compare(c.key(a), c.key(b))
}

type placed struct {
	store.Song
	artist, album string
}

func (c *collation) byTrack(a, b placed) int {
	if n := cmp.Or(cmp.Compare(a.Disc, b.Disc), cmp.Compare(a.Track, b.Track)); n != 0 {
		return n
	}
	if n := c.compare(a.Title, b.Title); n != 0 {
		return n
	}
	return bytes.Compare(a.ID[:], b.ID[:])
}

func (c *collation) byArtist(a, b placed) int {
	if n := cmp.Compare(a.artist, b.artist); n != 0 {
		return n
	}
	if n := cmp.Compare(a.album, b.album); n != 0 {
		return n
	}
	return c.byTrack(a, b)
}

func (c *collation) byTitle(a, b placed) int {
	return cmp.Or(c.compare(a.Title, b.Title), c.byArtist(a, b))
}

func (s *musicShelf) inOrder(c *collation, songs []store.Song, order func(a, b placed) int) []store.Song {
	list := make([]placed, len(songs))
	for i, song := range songs {
		list[i] = placed{song, c.key(s.artistName(song.Artist)), c.key(s.albumOf(song.Album).title)}
	}
	slices.SortFunc(list, order)
	out := make([]store.Song, len(list))
	for i, p := range list {
		out[i] = p.Song
	}
	return out
}

func picked(songs []store.Song, ids []uuid.UUID) []store.Song {
	byID := make(map[uuid.UUID]store.Song, len(songs))
	for _, song := range songs {
		byID[song.ID] = song
	}
	var out []store.Song
	for _, id := range ids {
		if song, ok := byID[id]; ok {
			out = append(out, song)
		}
	}
	return out
}

func playlistTracks(ctx context.Context, view *store.Queries) (map[uuid.UUID][]uuid.UUID, error) {
	entries, err := view.PlaylistEntries(ctx)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]uuid.UUID{}
	for _, e := range entries {
		out[e.Playlist] = append(out[e.Playlist], e.Track)
	}
	return out, nil
}

func idsOf(songs []store.Song) []uuid.UUID {
	ids := make([]uuid.UUID, len(songs))
	for i, song := range songs {
		ids[i] = song.ID
	}
	return ids
}

func (s *Service) ListSongs(ctx context.Context, in SongsQuery) (*SongsPage, error) {
	view, music, err := s.musicShelf(ctx)
	if err != nil {
		return nil, err
	}
	found := music.songs
	if in.PlaylistID != nil {
		entries, err := playlistTracks(ctx, view)
		if err != nil {
			return nil, err
		}
		found = picked(found, entries[*in.PlaylistID])
	}
	if in.IDs != nil {
		found = picked(found, in.IDs)
	}
	is := func(ref, wanted *uuid.UUID) bool { return wanted == nil || (ref != nil && *ref == *wanted) }
	found = slices.DeleteFunc(found, func(song store.Song) bool {
		return !is(song.Album, in.AlbumID) || !is(song.Artist, in.ArtistID) || (in.Singles && song.Album != nil)
	})
	if in.PlaylistID == nil && in.IDs == nil {
		names := newCollation()
		order := names.byArtist
		switch {
		case in.AlbumID != nil:
			order = names.byTrack
		case in.Sort == domain.SongsByTitle:
			order = names.byTitle
		case in.Sort == domain.SongsNewest:
			order = func(a, b placed) int { return bytes.Compare(b.ID[:], a.ID[:]) }
		case in.Sort == domain.SongsByPlays:
			plays, err := view.PlaysOf(ctx, idsOf(found))
			if err != nil {
				return nil, err
			}
			order = func(a, b placed) int { return cmp.Or(cmp.Compare(plays[b.ID], plays[a.ID]), names.byArtist(a, b)) }
		}
		found = music.inOrder(names, found, order)
	}

	page := &SongsPage{Songs: []Song{}, Total: len(found)}
	for _, song := range found {
		page.Seconds += song.Duration
	}
	found = pageIn(found, in.Limit, in.Offset)
	plays, err := view.PlaysOf(ctx, idsOf(found))
	if err != nil {
		return nil, err
	}
	for _, song := range found {
		album := music.albumOf(song.Album)
		page.Songs = append(page.Songs, Song{
			ID: song.ID, Title: song.Title, FileID: song.File, Version: song.Version,
			Artist: music.artistName(song.Artist), ArtistID: song.Artist, Album: album.title, AlbumID: song.Album,
			TrackNumber: song.Track, DiscNumber: song.Disc, Duration: song.Duration, Plays: plays[song.ID],
			Poster: album.poster, PosterURL: album.posterURL, Thumb: song.Thumb,
		})
	}
	return page, nil
}

func (c *MusicCover) covered() bool { return c.Poster != nil || c.PosterURL != "" }

func (c *MusicCover) takePicture(song store.Song) {
	if c.Picture == nil && song.Thumb {
		c.Picture = &FilePicture{FileID: song.File, Version: song.Version}
	}
}

func (s *musicShelf) listAlbums(c *collation) []MusicAlbum {
	albums := map[uuid.UUID]*MusicAlbum{}
	for _, song := range s.inOrder(c, s.songs, c.byTrack) {
		if song.Album == nil {
			continue
		}
		album := albums[*song.Album]
		if album == nil {
			known := s.albums[*song.Album]
			album = &MusicAlbum{ID: *song.Album, Title: known.title, ArtistID: cmp.Or(known.artist, song.Artist), Year: known.year}
			album.Artist, album.Poster, album.PosterURL = s.artistName(album.ArtistID), known.poster, known.posterURL
			albums[album.ID] = album
		}
		album.Songs++
		album.Year = cmp.Or(album.Year, song.Year)
		if !album.covered() {
			album.takePicture(song)
		}
	}
	out := []MusicAlbum{}
	for _, album := range albums {
		out = append(out, *album)
	}
	slices.SortFunc(out, func(a, b MusicAlbum) int {
		return cmp.Or(cmp.Compare(c.key(a.Artist), c.key(b.Artist)), cmp.Compare(a.Year, b.Year),
			cmp.Compare(c.key(a.Title), c.key(b.Title)), bytes.Compare(a.ID[:], b.ID[:]))
	})
	return out
}

func (s *musicShelf) listArtists(c *collation) []MusicArtist {
	var order []*MusicArtist
	artists := map[uuid.UUID]*MusicArtist{}
	counted := map[[2]uuid.UUID]bool{}
	for _, song := range s.inOrder(c, s.songs, c.byArtist) {
		if song.Artist == nil {
			continue
		}
		artist := artists[*song.Artist]
		if artist == nil {
			artist = &MusicArtist{ID: *song.Artist, Name: s.artists[*song.Artist]}
			artists[artist.ID], order = artist, append(order, artist)
		}
		artist.Songs++
		artist.takePicture(song)
		if song.Album == nil {
			continue
		}
		if on := [2]uuid.UUID{artist.ID, *song.Album}; !counted[on] {
			counted[on] = true
			artist.Albums++
		}
		if !artist.covered() {
			album := s.albums[*song.Album]
			artist.Poster, artist.PosterURL = album.poster, album.posterURL
		}
	}
	out := []MusicArtist{}
	for _, artist := range order {
		if artist.covered() {
			artist.Picture = nil
		}
		out = append(out, *artist)
	}
	return out
}

const mostCovers = 4

func (s *musicShelf) coversOf(songs []store.Song) []MusicCover {
	covers, shown := []MusicCover{}, map[uuid.UUID]bool{}
	for _, song := range songs {
		album := s.albumOf(song.Album)
		cover := MusicCover{Poster: album.poster, PosterURL: album.posterURL}
		if !cover.covered() {
			cover.takePicture(song)
		}
		of := song.File
		if song.Album != nil {
			of = *song.Album
		}
		if shown[of] || (!cover.covered() && cover.Picture == nil) {
			continue
		}
		shown[of] = true
		if covers = append(covers, cover); len(covers) == mostCovers {
			break
		}
	}
	return covers
}

func (s *Service) GetMusic(ctx context.Context) (*MusicLibrary, error) {
	view, music, err := s.musicShelf(ctx)
	if err != nil {
		return nil, err
	}
	names := newCollation()
	out := &MusicLibrary{
		FolderID: music.folder, Songs: len(music.songs), Albums: music.listAlbums(names), Artists: music.listArtists(names),
		Playlists: []MusicPlaylist{},
	}
	inLibrary := map[uuid.UUID]store.Song{}
	for _, song := range music.songs {
		inLibrary[song.ID] = song
		if song.Album == nil {
			out.Singles++
		}
	}
	playlists, err := view.AllOfTypes(ctx, domain.TypePlaylist)
	if err != nil {
		return nil, err
	}
	entries, err := playlistTracks(ctx, view)
	if err != nil {
		return nil, err
	}
	for _, playlist := range playlists {
		var songs []store.Song
		for _, id := range entries[playlist.ID] {
			if song, ok := inLibrary[id]; ok {
				songs = append(songs, song)
			}
		}
		out.Playlists = append(out.Playlists, MusicPlaylist{ID: playlist.ID, Title: playlist.Title, Songs: len(songs), Covers: music.coversOf(songs)})
	}
	return out, nil
}
