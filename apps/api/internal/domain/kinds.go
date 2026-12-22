package domain

import "slices"

type (
	Date      string
	Instant   string
	Moment    string
	TimeOfDay string
	Ref       string
)

type Enum interface{ Values() []string }

func texts[T ~string](values ...T) []string { return Texts(values) }

func Texts[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

type Type string

const (
	TypeFolder     Type = "folder"
	TypeNote       Type = "note"
	TypeEvent      Type = "event"
	TypeTask       Type = "task"
	TypeFile       Type = "file"
	TypeFileFolder Type = "file_folder"
	TypeMovie      Type = "movie"
	TypeShow       Type = "show"
	TypeBook       Type = "book"
	TypeGame       Type = "game"
	TypePodcast    Type = "podcast"
	TypeArticle    Type = "article"
	TypeEpisode    Type = "episode"
	TypeSeries     Type = "series"
	TypeAlbum      Type = "album"
	TypeTrack      Type = "track"
	TypeArtist     Type = "artist"
	TypePlaylist   Type = "playlist"
)

func (Type) Values() []string {
	out := make([]string, len(registry))
	for i, t := range registry {
		out[i] = string(t.Name)
	}
	return out
}

var TitleTypes = []Type{TypeMovie, TypeShow, TypeBook, TypeGame, TypePodcast, TypeArticle}

func IsTitle(t Type) bool { return slices.Contains(TitleTypes, t) }

type Status string

const (
	StatusWant       Status = "want"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusDropped    Status = "dropped"
)

func (Status) Values() []string {
	return texts(StatusWant, StatusInProgress, StatusDone, StatusDropped)
}

func (s Status) canonical() Status {
	switch s {
	case "want_to_watch", "want_to_read", "want_to_listen", "want_to_play":
		return StatusWant
	case "watching", "reading", "listening", "playing":
		return StatusInProgress
	case "finished":
		return StatusDone
	case "stopped", "paused":
		return StatusDropped
	}
	return s
}

func (s Status) Finished() bool { return s == StatusDone || s == StatusDropped }

type TaskWhen string

const (
	TaskOverdue TaskWhen = "overdue"
	TaskPlanned TaskWhen = "planned"
	TaskSomeday TaskWhen = "someday"
)

func (TaskWhen) Values() []string { return texts(TaskOverdue, TaskPlanned, TaskSomeday) }

type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
)

func (Priority) Values() []string { return texts(PriorityLow, PriorityMedium, PriorityHigh) }

type Repeat string

const (
	RepeatDaily   Repeat = "daily"
	RepeatWeekly  Repeat = "weekly"
	RepeatMonthly Repeat = "monthly"
	RepeatYearly  Repeat = "yearly"
)

func (Repeat) Values() []string { return texts(RepeatDaily, RepeatWeekly, RepeatMonthly, RepeatYearly) }

type SeriesKind string

const (
	SeriesOfBooks    SeriesKind = "book"
	SeriesOfMovies   SeriesKind = "movie"
	SeriesOfShows    SeriesKind = "show"
	SeriesOfGames    SeriesKind = "game"
	SeriesOfPodcasts SeriesKind = "podcast"
)

func (SeriesKind) Values() []string {
	return texts(SeriesOfBooks, SeriesOfMovies, SeriesOfShows, SeriesOfGames, SeriesOfPodcasts)
}

type FileKind string

const (
	FileImage    FileKind = "image"
	FilePDF      FileKind = "pdf"
	FileDocument FileKind = "document"
	FileText     FileKind = "text"
	FileVideo    FileKind = "video"
	FileAudio    FileKind = "audio"
	FileOther    FileKind = "other"
)

func (FileKind) Values() []string {
	return texts(FileImage, FilePDF, FileDocument, FileText, FileVideo, FileAudio, FileOther)
}

type FileSort string

const (
	SortNewest  FileSort = "newest"
	SortName    FileSort = "name"
	SortLargest FileSort = "largest"
)

func (FileSort) Values() []string { return texts(SortNewest, SortName, SortLargest) }

type SongSort string

const (
	SongsByArtist SongSort = "artist"
	SongsByTitle  SongSort = "title"
	SongsNewest   SongSort = "newest"
	SongsByPlays  SongSort = "plays"
)

func (SongSort) Values() []string {
	return texts(SongsByArtist, SongsByTitle, SongsNewest, SongsByPlays)
}

type BuiltinFolder string

const (
	BuiltinMusic  BuiltinFolder = "music"
	BuiltinPhotos BuiltinFolder = "photos"
)

func (BuiltinFolder) Values() []string { return texts(BuiltinMusic, BuiltinPhotos) }

type RelationType string

const (
	RelationAttachedTo RelationType = "attached_to"
	RelationInPlaylist RelationType = "in_playlist"
	RelationInSeries   RelationType = "in_series"
)

func (RelationType) Values() []string {
	return texts(RelationAttachedTo, RelationInPlaylist, RelationInSeries)
}
