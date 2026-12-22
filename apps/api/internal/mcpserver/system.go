package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSystem(s *mcp.Server, svc *service.Service, version string) {
	add(s, svc, &mcp.Tool{
		Name:        "settings",
		Description: "Read Arza preferences (time zone, theme).",
		Annotations: ro,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		res, err := svc.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	type changeSettingIn struct {
		Key   string `json:"key" jsonschema:"Setting key (time_zone, theme)"`
		Value any    `json:"value" jsonschema:"New setting value"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "change_setting",
		Description: "Update a non-secret preference setting.",
		Annotations: writeSafe,
	}, func(ctx context.Context, in changeSettingIn) (any, error) {
		if err := svc.UpdateSetting(ctx, in.Key, in.Value); err != nil {
			return nil, err
		}
		return map[string]any{"updated": in.Key}, nil
	})

	add(s, svc, &mcp.Tool{
		Name:        "check_update",
		Description: "Check for a newer Arza release, whether this server can install it (or why not), whether apply_update is allowed, and how the last update went.",
		Annotations: roWorld,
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
		Description: "Install the newer release check_update found and restart the server, if the owner allows it (apply_allowed).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(true)},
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
