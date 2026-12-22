package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSystem(s *mcp.Server, svc *service.Service, version string) {
	add(s, svc, &mcp.Tool{
		Name:        "settings",
		Description: "Read the user's settings, such as the time zone.",
		Annotations: reads,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		res, err := svc.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	type changeSettingIn struct {
		TimeZone *string        `json:"time_zone,omitempty" jsonschema:"IANA time zone"`
		Theme    *service.Theme `json:"theme,omitempty"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "change_setting",
		Description: "Change a setting.",
		Annotations: replaces,
	}, func(ctx context.Context, in changeSettingIn) (any, error) {
		if err := svc.UpdateSettings(ctx, service.SettingsChange{TimeZone: in.TimeZone, Theme: in.Theme}); err != nil {
			return nil, err
		}
		return svc.GetSettings(ctx)
	})

	add(s, svc, &mcp.Tool{
		Name:        "check_update",
		Description: "Check for a newer Arza release, whether this server can install it, whether apply_update is allowed, and how the last update went.",
		Annotations: readsOutside,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		res, err := svc.CheckUpdateForAI(ctx, version)
		if err != nil {
			return nil, err
		}
		out := map[string]any{
			"current_version": res.CurrentVersion, "update_available": res.UpdateAvailable,
			"can_update": res.CanUpdate, "apply_allowed": res.ApplyAllowed,
		}
		for k, v := range map[string]string{"latest_version": res.LatestVersion, "release_url": res.ReleaseURL, "why_not": res.WhyNot, "check_error": res.CheckError} {
			if v != "" {
				out[k] = v
			}
		}
		if res.LastStatus != nil {
			out["last_update"] = res.LastStatus
		}
		return out, nil
	})

	add(s, svc, &mcp.Tool{
		Name:        "apply_update",
		Description: "Install the release check_update found and restart the server, when apply_allowed is true.",
		Annotations: installs,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		info, err := svc.ApplyUpdate(ctx, version)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"started": true, "from": version, "to": info.LatestVersion,
			"note": "The server is restarting into the new version, so this connection will drop. Call check_update in a minute or two to see how it went.",
		}, nil
	})
}
