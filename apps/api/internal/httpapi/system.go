package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSystem() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": Version})
	})

	huma.Register(s.api, huma.Operation{OperationID: "checkUpdate", Method: http.MethodGet, Path: "/api/v1/system/update"},
		func(ctx context.Context, in *struct {
			Refresh bool `query:"refresh"`
		}) (*out[*service.UpdateInfo], error) {
			res, err := s.svc.CheckUpdate(ctx, Version, in.Refresh)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "triggerUpdate", Method: http.MethodPost, Path: "/api/v1/system/update"},
		read(s, func(ctx context.Context) (struct {
			Starting bool `json:"starting"`
		}, error) {
			return struct {
				Starting bool `json:"starting"`
			}{true}, s.svc.TriggerUpdate(ctx)
		}))

	huma.Register(s.api, huma.Operation{OperationID: "getSettings", Method: http.MethodGet, Path: "/api/v1/settings"},
		read(s, func(ctx context.Context) (map[string]any, error) {
			res, err := s.svc.GetSettings(ctx)
			if err == nil {
				res["version"] = Version
			}
			return res, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "updateSetting", Method: http.MethodPatch, Path: "/api/v1/settings"},
		func(ctx context.Context, in *struct {
			Body struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.UpdateSetting(ctx, in.Body.Key, in.Body.Value))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listNotifications", Method: http.MethodGet, Path: "/api/v1/notifications"}, read(s, s.svc.ListNotifications))

	huma.Register(s.api, huma.Operation{OperationID: "readNotifications", Method: http.MethodPost, Path: "/api/v1/notifications/read"},
		func(ctx context.Context, in *struct {
			Body struct {
				IDs []string `json:"ids,omitempty"`
			}
		}) (*nothing, error) {
			ids, err := domain.ParseIDs("ids", in.Body.IDs)
			if err == nil {
				err = s.svc.MarkNotificationsRead(ctx, ids)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "registerPushDevice", Method: http.MethodPost, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
				Name  string `json:"name,omitempty" maxLength:"200"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.RegisterPushDevice(ctx, in.Body.Token, in.Body.Name))
		})

	huma.Register(s.api, huma.Operation{OperationID: "unregisterPushDevice", Method: http.MethodDelete, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.UnregisterPushDevice(ctx, in.Body.Token))
		})
}
