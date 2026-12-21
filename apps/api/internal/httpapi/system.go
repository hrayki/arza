package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Server) registerSystem() {
	huma.Register(s.api, huma.Operation{OperationID: "checkUpdate", Method: http.MethodGet, Path: "/api/v1/system/update"},
		func(ctx context.Context, in *struct {
			Refresh bool `query:"refresh"`
		}) (*struct{ Body *service.UpdateInfo }, error) {
			res, err := s.svc.CheckUpdate(ctx, Version, in.Refresh)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.UpdateInfo }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "triggerUpdate", Method: http.MethodPost, Path: "/api/v1/system/update"},
		func(ctx context.Context, _ *struct{}) (*struct {
			Body struct {
				Starting bool `json:"starting"`
			}
		}, error) {
			if err := s.svc.TriggerUpdate(ctx); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Starting bool `json:"starting"`
				}
			}{}
			out.Body.Starting = true
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "getSettings", Method: http.MethodGet, Path: "/api/v1/settings"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]any }, error) {
			res, err := s.svc.GetSettings(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			res["version"] = Version
			return &struct{ Body map[string]any }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "updateSetting", Method: http.MethodPatch, Path: "/api/v1/settings"},
		func(ctx context.Context, in *struct {
			Body struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.UpdateSetting(ctx, in.Body.Key, in.Body.Value))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listNotifications", Method: http.MethodGet, Path: "/api/v1/notifications"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.Notification }, error) {
			res, err := s.svc.ListNotifications(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.Notification }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "readNotifications", Method: http.MethodPost, Path: "/api/v1/notifications/read"},
		func(ctx context.Context, in *struct {
			Body struct {
				IDs []string `json:"ids,omitempty"`
			}
		}) (*struct{}, error) {
			ids := make([]uuid.UUID, 0, len(in.Body.IDs))
			for _, raw := range in.Body.IDs {
				id, err := domain.ParseID("ids", raw)
				if err != nil {
					return nil, mapErr(err)
				}
				ids = append(ids, id)
			}
			return &struct{}{}, mapErr(s.svc.MarkNotificationsRead(ctx, ids))
		})

	huma.Register(s.api, huma.Operation{OperationID: "registerPushDevice", Method: http.MethodPost, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
				Name  string `json:"name,omitempty" maxLength:"200"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.RegisterPushDevice(ctx, in.Body.Token, in.Body.Name))
		})

	huma.Register(s.api, huma.Operation{OperationID: "unregisterPushDevice", Method: http.MethodDelete, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.UnregisterPushDevice(ctx, in.Body.Token))
		})
}
