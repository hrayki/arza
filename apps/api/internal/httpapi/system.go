package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSystem() {
	type health struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	s.raw("GET /healthz", rawOperation{id: "getHealth", summary: "Read whether this server answers and its version", answer: "application/json", schema: schemaOf[health](s)},
		func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, health{OK: true, Version: Version})
		})

	huma.Register(s.api, op("checkUpdate", "GET /api/v1/system/update", "Check for a newer release"),
		func(ctx context.Context, in *struct {
			Refresh bool `query:"refresh" doc:"Ask now, not from what was found lately."`
		}) (*out[*service.UpdateInfo], error) {
			res, err := s.svc.CheckUpdate(ctx, Version, in.Refresh)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("startUpdate", "POST /api/v1/system/update", "Install the newest release and restart"),
		read(s, func(ctx context.Context) (struct {
			Starting bool `json:"starting"`
		}, error) {
			return struct {
				Starting bool `json:"starting"`
			}{true}, s.svc.TriggerUpdate(ctx)
		}))

	huma.Register(s.api, op("getSettings", "GET /api/v1/settings", "Read the settings"),
		read(s, func(ctx context.Context) (*service.Settings, error) {
			set, err := s.svc.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			set.Version = Version
			return set, nil
		}))

	huma.Register(s.api, op("updateSettings", "PATCH /api/v1/settings", "Change settings", "Only the ones given change."),
		func(ctx context.Context, in *struct{ Body service.SettingsChange }) (*nothing, error) {
			return done(ctx, s, s.svc.UpdateSettings(ctx, in.Body))
		})

	huma.Register(s.api, op("listNotifications", "GET /api/v1/notifications", "List notifications"), read(s, s.svc.ListNotifications))

	huma.Register(s.api, op("readNotifications", "POST /api/v1/notifications/read", "Mark notifications read", "All of them when no ids are given."),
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

	huma.Register(s.api, op("registerPushDevice", "POST /api/v1/push/devices", "Send push notifications to a phone"),
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
				Name  string `json:"name,omitempty" maxLength:"200"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.RegisterPushDevice(ctx, in.Body.Token, in.Body.Name))
		})

	huma.Register(s.api, op("unregisterPushDevice", "DELETE /api/v1/push/devices", "Stop push notifications to a phone"),
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
			}
		}) (*nothing, error) {
			return done(ctx, s, s.svc.UnregisterPushDevice(ctx, in.Body.Token))
		})
}
