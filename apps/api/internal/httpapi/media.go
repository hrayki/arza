package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerMedia() {
	huma.Register(s.api, op("searchCatalog", "GET /api/v1/catalog/search", "Search the public catalogs for a title"),
		func(ctx context.Context, in *struct {
			Kind catalog.Kind `query:"kind" required:"true"`
			Q    string       `query:"q" required:"true"`
		}) (*out[[]catalog.Result], error) {
			res, err := s.svc.SearchCatalog(ctx, in.Kind, in.Q)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("addTitle", "POST /api/v1/catalog/add", "Add a title from a catalog"),
		func(ctx context.Context, in *struct {
			Body struct {
				Kind       catalog.Kind  `json:"kind"`
				ProviderID string        `json:"provider_id" doc:"The id searchCatalog gave."`
				Status     domain.Status `json:"status,omitempty" doc:"Missing means want."`
			}
		}) (*out[struct {
			Entity  *domain.Entity `json:"entity" of:"title"`
			Existed bool           `json:"existed"`
		}], error) {
			e, existed, err := s.svc.AddTitle(ctx, in.Body.Kind, in.Body.ProviderID, in.Body.Status)
			return answer(ctx, s, struct {
				Entity  *domain.Entity `json:"entity" of:"title"`
				Existed bool           `json:"existed"`
			}{e, existed}, err)
		})

	huma.Register(s.api, op("refreshPodcast", "POST /api/v1/podcasts/{id}/refresh", "Look for new episodes of a podcast", "Does nothing when that was just done, unlike refreshTitle."),
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			Added int `json:"added"`
		}, err error) {
			found.Added, err = s.svc.RefreshPodcast(ctx, id)
			return found, err
		}))

	huma.Register(s.api, op("refreshTitle", "POST /api/v1/media/{id}/refresh", "Fetch a title's details and new episodes again"),
		readOne(s, func(ctx context.Context, id uuid.UUID) (*service.RefreshResult, error) {
			return s.svc.RefreshTitle(ctx, id, true)
		}))

	huma.Register(s.api, op("setEpisodeDone", "POST /api/v1/episodes/{id}/done", "Mark an episode watched or listened, or not"),
		func(ctx context.Context, in *doneByID) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.SetEpisodeDone(ctx, id, in.Body.Done)
			})
		})

	huma.Register(s.api, op("listUpNext", "GET /api/v1/media/up-next", "List what is up next",
		"The next episode of each show and podcast in progress, the next title of each started series, and the other books, games and movies in progress."), read(s, s.svc.UpNext))
	huma.Register(s.api, op("listShowCounts", "GET /api/v1/media/progress", "Count the episodes out and watched of each show and podcast"), read(s, s.svc.CountShows))
	huma.Register(s.api, op("getShowProgress", "GET /api/v1/media/{id}/progress", "Read how far a show or podcast is, season by season"), readOne(s, s.svc.ShowProgress))

	huma.Register(s.api, op("getArticleCopy", "GET /api/v1/articles/{id}/copy", "Read the kept copy of an article"),
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			HTML string `json:"html"`
		}, err error) {
			found.HTML, err = s.svc.GetArticleCopy(ctx, id)
			return found, err
		}))

	huma.Register(s.api, op("listHighlights", "GET /api/v1/articles/highlights", "List what was highlighted in articles",
		"The passages quoted in each article's words, by article, the last saved first."), read(s, s.svc.ListHighlights))

	huma.Register(s.api, op("listBookEditions", "GET /api/v1/books/{id}/editions", "List a book's editions"), readOne(s, s.svc.ListBookEditions))

	huma.Register(s.api, op("setBookEdition", "POST /api/v1/books/{id}/edition", "Choose a book's edition"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				EditionID string `json:"edition_id"`
			}
		}) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.SetBookEdition(ctx, id, in.Body.EditionID)
			})
		})
}
