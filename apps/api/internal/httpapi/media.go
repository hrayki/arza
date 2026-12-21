package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerMedia() {
	huma.Register(s.api, huma.Operation{OperationID: "searchCatalog", Method: http.MethodGet, Path: "/api/v1/catalog/search"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
			Q    string `query:"q"`
		}) (*struct{ Body []catalog.Result }, error) {
			res, err := s.svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Q)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []catalog.Result }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "addTitle", Method: http.MethodPost, Path: "/api/v1/catalog/add"},
		func(ctx context.Context, in *struct {
			Body struct {
				Kind       string `json:"kind"`
				ProviderID string `json:"provider_id"`
				Status     string `json:"status,omitempty"`
			}
		}) (*struct {
			Body struct {
				Entity  *domain.Entity `json:"entity"`
				Existed bool           `json:"existed"`
			}
		}, error) {
			e, existed, err := s.svc.AddTitle(ctx, catalog.Kind(in.Body.Kind), in.Body.ProviderID, in.Body.Status)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Entity  *domain.Entity `json:"entity"`
					Existed bool           `json:"existed"`
				}
			}{}
			out.Body.Entity = e
			out.Body.Existed = existed
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "refreshPodcast", Method: http.MethodPost, Path: "/api/v1/podcasts/{id}/refresh"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Added int `json:"added"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			added, err := s.svc.RefreshPodcast(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Added int `json:"added"`
				}
			}{}
			out.Body.Added = added
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "refreshMedia", Method: http.MethodPost, Path: "/api/v1/media/{id}/refresh"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.RefreshResult }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.RefreshTitle(ctx, id, true)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.RefreshResult }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "toggleEpisode", Method: http.MethodPost, Path: "/api/v1/episodes/{id}/done"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Done bool `json:"done"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.SetEpisodeDone(ctx, id, in.Body.Done)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "mediaUpNext", Method: http.MethodGet, Path: "/api/v1/media/up-next"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.UpNextItem }, error) {
			res, err := s.svc.UpNext(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.UpNextItem }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "showProgress", Method: http.MethodGet, Path: "/api/v1/media/{id}/progress"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.ShowProgressSummary }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ShowProgress(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.ShowProgressSummary }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "getArticleCopy", Method: http.MethodGet, Path: "/api/v1/articles/{id}/copy"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				HTML string `json:"html"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			html, err := s.svc.GetArticleCopy(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					HTML string `json:"html"`
				}
			}{}
			out.Body.HTML = html
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "listBookEditions", Method: http.MethodGet, Path: "/api/v1/books/{id}/editions"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body []catalog.Edition }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListBookEditions(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []catalog.Edition }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "setBookEdition", Method: http.MethodPost, Path: "/api/v1/books/{id}/edition"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				EditionID string `json:"edition_id"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.SetBookEdition(ctx, id, in.Body.EditionID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: res}, nil
		})
}
