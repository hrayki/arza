package domain

type NoteProperties struct {
	Pinned bool `json:"pinned,omitempty" doc:"Pin this note to the top (e.g. a context note)."`
}

type EventProperties struct {
	Start       Instant `json:"start,omitempty" doc:"Start time, RFC 3339 with offset."`
	End         Instant `json:"end,omitempty" doc:"End time. Defaults to one hour after start."`
	AllDay      bool    `json:"all_day,omitempty" doc:"True for all-day events."`
	StartDate   Date    `json:"start_date,omitempty" doc:"First day of an all-day event, YYYY-MM-DD."`
	EndDate     Date    `json:"end_date,omitempty" doc:"Last day (inclusive) of an all-day event."`
	Location    string  `json:"location,omitempty" doc:"Where it happens."`
	Repeat      Repeat  `json:"repeat,omitempty" doc:"How often it repeats."`
	RepeatEvery int     `json:"repeat_every,omitempty" min:"1" max:"366" doc:"Interval for repeat. Defaults to 1."`
	RepeatUntil Date    `json:"repeat_until,omitempty" doc:"Last occurrence date (inclusive)."`

	RemindMinutesBefore *int `json:"remind_minutes_before,omitempty" min:"0" max:"40320" doc:"Minutes before the start to send a reminder: 0 at the start, 10, 60, 1440 for a day before. Leave it out for none. An all-day event counts as starting at 09:00."`
}

type TaskProperties struct {
	Done        bool      `json:"done,omitempty" doc:"True once completed."`
	CompletedAt Instant   `json:"completed_at,omitempty" doc:"When it was completed."`
	DueDate     Date      `json:"due_date,omitempty" doc:"Due date YYYY-MM-DD. Omit for someday."`
	DueTime     TimeOfDay `json:"due_time,omitempty" doc:"Local time HH:MM (24h) on due_date; triggers a reminder."`
	Priority    Priority  `json:"priority,omitempty" doc:"Priority level."`
	Repeat      Repeat    `json:"repeat,omitempty" doc:"How often it repeats."`
	RepeatEvery int       `json:"repeat_every,omitempty" min:"1" max:"366" doc:"Interval for repeat. Defaults to 1."`
	RepeatUntil Date      `json:"repeat_until,omitempty" doc:"Last date it may recur on."`
	TimeZone    string    `json:"time_zone,omitempty" doc:"IANA time zone for due_date and due_time."`
}

type TaskMetadata struct {
	RepeatDay int `json:"repeat_day,omitempty" internal:"true" doc:"The day of the month a monthly or yearly task belongs to, kept while a shorter month has it earlier."`
}

type FileProperties struct {
	Favourite bool `json:"favourite,omitempty" doc:"Starred photo or file."`
}

type FileMetadata struct {
	Kind         FileKind          `json:"kind,omitempty" doc:"What sort of file it is."`
	Mime         string            `json:"mime,omitempty" doc:"Its MIME type."`
	Size         int64             `json:"size,omitempty" doc:"Bytes."`
	OriginalName string            `json:"original_name,omitempty" doc:"The name it was uploaded with."`
	Width        int               `json:"width,omitempty" doc:"Pixels, of a picture or video."`
	Height       int               `json:"height,omitempty" doc:"Pixels, of a picture or video."`
	Pages        int               `json:"pages,omitempty" doc:"Pages of a PDF."`
	Duration     float64           `json:"duration,omitempty" doc:"Seconds, of audio or video."`
	TakenAt      Moment            `json:"taken_at,omitempty" doc:"When the photo was taken."`
	Tags         map[string]string `json:"tags,omitempty" doc:"The tags inside an audio file."`
	Thumb        string            `json:"thumb,omitempty" doc:"Set when it has a thumbnail."`
	Indexed      bool              `json:"indexed,omitempty" doc:"True once the server has read it."`
	Preview      string            `json:"preview,omitempty" internal:"true" doc:"Key of the preview."`
	Key          string            `json:"key,omitempty" doc:"Key of the content. It changes when the content does, and only then."`
	SHA256       string            `json:"sha256,omitempty" internal:"true" doc:"Hash of the content."`
	DHash        string            `json:"dhash,omitempty" internal:"true" doc:"Perceptual hash of a picture, to find duplicates."`
	Versions     []string          `json:"versions,omitempty" internal:"true" doc:"Keys of earlier contents, oldest first."`
	Turned       *Turned           `json:"turned,omitempty" internal:"true" doc:"How the uploaded picture was turned; it is the only one in versions."`
	IndexFailed  bool              `json:"index_failed,omitempty" internal:"true" doc:"True when it couldn't be read."`
	IndexTries   int               `json:"index_tries,omitempty" internal:"true" doc:"How often reading it failed for a passing reason."`
	IndexAfter   Moment            `json:"index_after,omitempty" internal:"true" doc:"When to try reading it again."`
}

type Turned struct {
	Degrees int    `json:"degrees"`
	Mime    string `json:"mime"`
}

type FileFolderMetadata struct {
	Builtin BuiltinFolder `json:"builtin,omitempty" doc:"Set on the folders Arza made: they can't be renamed, moved or deleted."`
}

type TitleProperties struct {
	Status     Status `json:"status,omitempty" doc:"Where you are with it."`
	FinishedOn Date   `json:"finished_on,omitempty" doc:"The day it was finished. Set to today when status becomes done, and gone when it no longer is."`
}

type BookProperties struct {
	TitleProperties
	CurrentPage int    `json:"current_page,omitempty" min:"0" doc:"Current reading page."`
	EditionID   string `json:"edition_id,omitempty" doc:"Open Library edition id."`
}

type ArticleProperties struct {
	TitleProperties
	ReadTo int `json:"read_to,omitempty" min:"0" max:"100" doc:"How far it was read, in percent."`
}

type GameProperties struct {
	TitleProperties
	Platform string `json:"platform,omitempty" doc:"Platform you play it on (e.g. PC, Switch)."`
}

type TitleMetadata struct {
	Provider       string   `json:"provider,omitempty" doc:"The catalog it came from."`
	ProviderID     string   `json:"provider_id,omitempty" doc:"Its id in that catalog."`
	Year           int      `json:"year,omitempty" doc:"Year it came out."`
	Released       string   `json:"released,omitempty" doc:"Date it came out, or as much of it as the catalog knows."`
	Overview       string   `json:"overview,omitempty" doc:"What it is about."`
	Genres         []string `json:"genres,omitempty" doc:"Genres or subjects."`
	Authors        []string `json:"authors,omitempty" doc:"Who made it: a book's or article's authors, a game's developers, a podcast's host."`
	Attribution    string   `json:"attribution,omitempty" doc:"Credit the catalog asks for."`
	Poster         *Cover   `json:"poster,omitempty" doc:"The cover, kept on this server."`
	PosterURL      string   `json:"poster_url,omitempty" doc:"The cover's address outside, when it couldn't be kept."`
	Series         string   `json:"series,omitempty" doc:"The series the catalog puts it in."`
	SeriesID       string   `json:"series_id,omitempty" doc:"That series' id in the catalog."`
	SeriesPosition string   `json:"series_position,omitempty" doc:"Its volume in that series, as the catalog writes it."`
}

type TitleDetails interface{ Common() *TitleMetadata }

func (t *TitleMetadata) Common() *TitleMetadata { return t }

type Cover struct {
	Small string `json:"s" doc:"Key of the small one, served from /media."`
	Large string `json:"l" doc:"Key of the large one, served from /media."`
}

type MovieMetadata struct {
	TitleMetadata
	Runtime   int    `json:"runtime,omitempty" doc:"Minutes."`
	Wikipedia string `json:"wikipedia,omitempty" doc:"Address of its article."`
}

type ShowMetadata struct {
	TitleMetadata
	RemovedEpisodes
	Runtime   int    `json:"runtime,omitempty" doc:"Minutes an episode takes."`
	AirStatus string `json:"air_status,omitempty" doc:"Whether it still airs, in the catalog's words."`
	Network   string `json:"network,omitempty" doc:"Where it airs."`
}

type RemovedEpisodes struct {
	Removed []string `json:"removed_episodes,omitempty" internal:"true" doc:"Catalog ids of episodes deleted for good, so a refresh doesn't bring them back."`
}

type BookMetadata struct {
	TitleMetadata
	Pages         int    `json:"pages,omitempty" doc:"Pages of the edition."`
	ISBN          string `json:"isbn,omitempty" doc:"ISBN of the edition."`
	Publisher     string `json:"publisher,omitempty" doc:"Publisher of the edition."`
	Published     string `json:"published,omitempty" doc:"When the edition came out, as the catalog writes it."`
	EditionFormat string `json:"edition_format,omitempty" doc:"Paperback, ebook and so on."`
	EditionTitle  string `json:"edition_title,omitempty" doc:"Title of the edition."`
}

type GameMetadata struct {
	TitleMetadata
	Developers []string `json:"developers,omitempty" doc:"Who made it."`
	Publishers []string `json:"publishers,omitempty" doc:"Who published it."`
	Platforms  []string `json:"platforms,omitempty" doc:"What it runs on."`
	SteamAppID string   `json:"steam_app_id,omitempty" doc:"Its id on Steam."`
	Wikipedia  string   `json:"wikipedia,omitempty" doc:"Address of its article."`
}

type PodcastMetadata struct {
	TitleMetadata
	RemovedEpisodes
	FeedURL       string `json:"feed_url,omitempty" doc:"Address of its feed."`
	AppleURL      string `json:"apple_url,omitempty" doc:"Address on Apple Podcasts."`
	Website       string `json:"website,omitempty" doc:"Address of its site."`
	Language      string `json:"language,omitempty" doc:"Language code from the feed."`
	EpisodeCount  int    `json:"episode_count,omitempty" doc:"Episodes there are."`
	LatestEpisode Date   `json:"latest_episode,omitempty" doc:"Day the latest one came out."`
}

type ArticleMetadata struct {
	TitleMetadata
	URL            string `json:"url,omitempty" doc:"Its address."`
	Site           string `json:"site,omitempty" doc:"The site's name."`
	Words          int    `json:"words,omitempty" doc:"Words in it."`
	ReadingMinutes int    `json:"reading_minutes,omitempty" doc:"Minutes it takes to read."`
}

type EpisodeProperties struct {
	Season int  `json:"season" min:"0" doc:"Season number; 0 for specials."`
	Number int  `json:"number" min:"0" doc:"Episode number."`
	Done   bool `json:"done" doc:"True once watched or listened."`
}

type EpisodeMetadata struct {
	ProviderID string `json:"provider_id,omitempty" doc:"Its id in the catalog."`
	Aired      Date   `json:"aired,omitempty" doc:"Day it came out."`
	Runtime    int    `json:"runtime,omitempty" doc:"Minutes."`
	Image      string `json:"image,omitempty" doc:"Address of a picture."`
}

type SeriesProperties struct {
	Kind     SeriesKind `json:"kind,omitempty" doc:"Media kind held by this series."`
	Collapse bool       `json:"collapse,omitempty" doc:"When true, member titles collapse into one stacked series card on the shelf."`
}

type AlbumProperties struct {
	Artist Ref `json:"artist,omitempty" to:"artist" doc:"Id of the album's artist."`
}

type AlbumMetadata struct {
	TitleMetadata
	AlbumType string       `json:"album_type,omitempty" doc:"Album, EP or single."`
	Label     string       `json:"label,omitempty" doc:"Record label."`
	Tracks    []AlbumTrack `json:"tracks,omitempty" doc:"The track list of an album that Arza 0.1 added from a catalog."`
}

type AlbumTrack struct {
	Number string `json:"n,omitempty"`
	Title  string `json:"title,omitempty"`
	Millis int    `json:"ms,omitempty"`
}

type TrackProperties struct {
	Artist      Ref     `json:"artist,omitempty" to:"artist" doc:"Track artist id."`
	Album       Ref     `json:"album,omitempty" to:"album" doc:"Track album id."`
	TrackNumber int     `json:"track_number,omitempty" min:"0" doc:"Track number."`
	DiscNumber  int     `json:"disc_number,omitempty" min:"0" doc:"Disc number."`
	Duration    float64 `json:"duration" min:"0" doc:"Length in seconds."`
	Year        int     `json:"year,omitempty" doc:"Release year."`
	Genre       string  `json:"genre,omitempty" doc:"Genre."`
	File        Ref     `json:"file,omitempty" to:"file" doc:"Audio file entity id."`
}

type TrackMetadata struct {
	Thumb string `json:"thumb,omitempty" doc:"Set when its file has a cover inside."`
}

type none struct{}

var registry = []*EntityType{
	describe[none, none](EntityType{
		Name:        TypeFolder,
		Description: "A folder for notes and other folders.",
		ParentTypes: []Type{TypeFolder},
	}),
	describe[NoteProperties, none](EntityType{
		Name:        TypeNote,
		Description: "Free-form markdown note. Link to any item with [Title](arza:<id>). Supports KaTeX math.",
		HasBody:     true,
		ParentTypes: []Type{TypeFolder},
	}),
	describe[EventProperties, none](EntityType{
		Name:        TypeEvent,
		Description: "Something on the calendar. Timed events use start/end; all-day events set all_day=true and start_date/end_date. Set remind_minutes_before to send a reminder; without it there is none.",
		HasBody:     true,
	}),
	describe[TaskProperties, TaskMetadata](EntityType{
		Name:        TypeTask,
		Description: "A to-do or reminder, with optional due_date, due_time (triggers reminder notification), priority, and repeat.",
		HasBody:     true,
	}),
	describe[FileProperties, FileMetadata](EntityType{
		Name:        TypeFile,
		Description: "An uploaded file: document, photo, audio, video, or archive. Created by uploading.",
		ParentTypes: []Type{TypeFileFolder},
		Managed:     true,
	}),
	describe[none, FileFolderMetadata](EntityType{
		Name:        TypeFileFolder,
		Description: "A folder in Files. Music and Photos are built-in folders.",
		ParentTypes: []Type{TypeFileFolder},
	}),
	describe[TitleProperties, MovieMetadata](EntityType{
		Name:        TypeMovie,
		Description: "A film in your library.",
	}),
	describe[TitleProperties, ShowMetadata](EntityType{
		Name:        TypeShow,
		Description: "A TV series with child episodes tracking progress.",
	}),
	describe[BookProperties, BookMetadata](EntityType{
		Name:        TypeBook,
		Description: "A book in your library.",
	}),
	describe[GameProperties, GameMetadata](EntityType{
		Name:        TypeGame,
		Description: "A video game in your library. Link mod archives or notes to it.",
	}),
	describe[TitleProperties, PodcastMetadata](EntityType{
		Name:        TypePodcast,
		Description: "A podcast show with child episodes tracking progress.",
	}),
	describe[ArticleProperties, ArticleMetadata](EntityType{
		Name:        TypeArticle,
		Description: "A saved web article or essay.",
		HasBody:     true,
	}),
	describe[EpisodeProperties, EpisodeMetadata](EntityType{
		Name:        TypeEpisode,
		Description: "An episode of a TV show or podcast.",
		HasBody:     true,
		ParentTypes: []Type{TypeShow, TypePodcast},
	}),
	describe[SeriesProperties, none](EntityType{
		Name:        TypeSeries,
		Description: "An ordered series or multi-volume set of titles of the same media kind (e.g. a book series or film franchise).",
	}),
	describe[AlbumProperties, AlbumMetadata](EntityType{
		Name:        TypeAlbum,
		Description: "An album in your music library.",
		HasBody:     true,
		Managed:     true,
	}),
	describe[TrackProperties, TrackMetadata](EntityType{
		Name:        TypeTrack,
		Description: "An audio track in your Music folder.",
		HasBody:     true,
		Managed:     true,
	}),
	describe[none, none](EntityType{
		Name:        TypeArtist,
		Description: "A musician or band in your music library.",
		HasBody:     true,
	}),
	describe[none, none](EntityType{
		Name:        TypePlaylist,
		Description: "An ordered playlist of tracks.",
		HasBody:     true,
	}),
}
