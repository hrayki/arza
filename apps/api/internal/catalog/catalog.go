package catalog

import (
	"context"
	"errors"

	"github.com/hrayki/arza/apps/api/internal/readable"
)

type Kind string

const (
	KindMovie   Kind = "movie"
	KindShow    Kind = "show"
	KindBook    Kind = "book"
	KindGame    Kind = "game"
	KindAlbum   Kind = "album"
	KindPodcast Kind = "podcast"
	KindArticle Kind = "article"
)

var Kinds = []Kind{KindMovie, KindShow, KindBook, KindGame, KindAlbum, KindPodcast, KindArticle}

var ErrNotConfigured = errors.New("the title catalog is not configured")

type Result struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	Kind     Kind   `json:"kind"`
	Title    string `json:"title"`
	Year     string `json:"year,omitempty"`
	Overview string `json:"overview,omitempty"`
	Image    string `json:"image,omitempty"`
	Byline   string `json:"byline,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Editions int    `json:"editions,omitempty"`
}

type Title struct {
	Provider    string
	ID          string
	Kind        Kind
	Title       string
	Year        int
	Overview    string
	Poster      string
	Genres      []string
	Runtime     int
	Released    string
	AirStatus   string
	Network     string
	IMDbID      string
	Authors     []string
	Pages       int
	ISBN        string
	Episodes    []Episode
	Attribution string
	Extra       map[string]any
	Copy        *readable.Copy
}

type Episode struct {
	ID       string
	Season   int
	Number   int
	Title    string
	Overview string
	Aired    string
	Runtime  int
	Image    string
}

type FeedReader interface {
	FeedEpisodes(ctx context.Context, feed string) ([]Episode, error)
}

type Provider interface {
	Name() string
	Supports(kind Kind) bool
	Search(ctx context.Context, query string, kind Kind) ([]Result, error)
	Fetch(ctx context.Context, kind Kind, id string) (*Title, error)
}

type Edition struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Pages     int    `json:"pages,omitempty"`
	Cover     string `json:"cover,omitempty"`
	Language  string `json:"language,omitempty"`
	ISBN      string `json:"isbn,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Published string `json:"published,omitempty"`
	Format    string `json:"format,omitempty"`
	Subtitle  string `json:"subtitle,omitempty"`
	Series    string `json:"series,omitempty"`
}

type EditionProvider interface {
	Editions(ctx context.Context, workID string) ([]Edition, error)
	Edition(ctx context.Context, editionID string) (*Edition, error)
}
