package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerMedia() {
	huma.Register(s.api, huma.Operation{OperationID: "searchCatalog", Method: http.MethodGet, Path: "/api/v1/catalog/search"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
			Q    string `query:"q"`
		}) (*out[[]catalog.Result], error) {
			res, err := s.svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Q)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "addTitle", Method: http.MethodPost, Path: "/api/v1/catalog/add"},
		func(ctx context.Context, in *struct {
			Body struct {
				Kind       string `json:"kind"`
				ProviderID string `json:"provider_id"`
				Status     string `json:"status,omitempty"`
			}
		}) (*out[struct {
			Entity  *domain.Entity `json:"entity"`
			Existed bool           `json:"existed"`
		}], error) {
			e, existed, err := s.svc.AddTitle(ctx, catalog.Kind(in.Body.Kind), in.Body.ProviderID, in.Body.Status)
			return answer(ctx, s, struct {
				Entity  *domain.Entity `json:"entity"`
				Existed bool           `json:"existed"`
			}{e, existed}, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "refreshPodcast", Method: http.MethodPost, Path: "/api/v1/podcasts/{id}/refresh"},
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			Added int `json:"added"`
		}, err error) {
			found.Added, err = s.svc.RefreshPodcast(ctx, id)
			return found, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "refreshMedia", Method: http.MethodPost, Path: "/api/v1/media/{id}/refresh"},
		readOne(s, func(ctx context.Context, id uuid.UUID) (*service.RefreshResult, error) {
			return s.svc.RefreshTitle(ctx, id, true)
		}))

	huma.Register(s.api, huma.Operation{OperationID: "toggleEpisode", Method: http.MethodPost, Path: "/api/v1/episodes/{id}/done"},
		func(ctx context.Context, in *doneByID) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.SetEpisodeDone(ctx, id, in.Body.Done)
			})
		})

	huma.Register(s.api, huma.Operation{OperationID: "mediaUpNext", Method: http.MethodGet, Path: "/api/v1/media/up-next"}, read(s, s.svc.UpNext))
	huma.Register(s.api, huma.Operation{OperationID: "countShows", Method: http.MethodGet, Path: "/api/v1/media/progress"}, read(s, s.svc.CountShows))
	huma.Register(s.api, huma.Operation{OperationID: "showProgress", Method: http.MethodGet, Path: "/api/v1/media/{id}/progress"}, readOne(s, s.svc.ShowProgress))

	huma.Register(s.api, huma.Operation{OperationID: "getArticleCopy", Method: http.MethodGet, Path: "/api/v1/articles/{id}/copy"},
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			HTML string `json:"html"`
		}, err error) {
			found.HTML, err = s.svc.GetArticleCopy(ctx, id)
			return found, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "listBookEditions", Method: http.MethodGet, Path: "/api/v1/books/{id}/editions"}, readOne(s, s.svc.ListBookEditions))

	huma.Register(s.api, huma.Operation{OperationID: "setBookEdition", Method: http.MethodPost, Path: "/api/v1/books/{id}/edition"},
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
