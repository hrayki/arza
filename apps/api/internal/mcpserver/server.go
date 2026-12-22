package mcpserver

import (
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

const serverInstructions = `Arza is the user's self-hosted personal library covering notes, schedule (events and tasks), files and photos, media (books, movies, shows, games, podcasts, articles), and music.

- Read the arza://context resource (or call get_context) when you want the user's pinned context notes.
- Call describe_types before creating or updating an item type whose property keys you are unsure of.
- Link to any library item inside a Markdown body using [Title](arza:<uuid>).
- Prefer edit_body over update_item when changing part of a note so you do not overwrite the whole body.
- Locked items and locked folders are hidden from AI clients everywhere.
- Most library changes are logged in recent_activity and can be reversed with undo_activity.`

var (
	reads               = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: is(false)}
	readsOutside        = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: is(true)}
	adds                = &mcp.ToolAnnotations{DestructiveHint: is(false), OpenWorldHint: is(false)}
	addsOnce            = &mcp.ToolAnnotations{DestructiveHint: is(false), IdempotentHint: true, OpenWorldHint: is(false)}
	fetches             = &mcp.ToolAnnotations{DestructiveHint: is(false), OpenWorldHint: is(true)}
	fetchesOnce         = &mcp.ToolAnnotations{DestructiveHint: is(false), IdempotentHint: true, OpenWorldHint: is(true)}
	replaces            = &mcp.ToolAnnotations{DestructiveHint: is(true), IdempotentHint: true, OpenWorldHint: is(false)}
	replacesFromOutside = &mcp.ToolAnnotations{DestructiveHint: is(true), IdempotentHint: true, OpenWorldHint: is(true)}
	rewrites            = &mcp.ToolAnnotations{DestructiveHint: is(true), OpenWorldHint: is(false)}
	installs            = &mcp.ToolAnnotations{DestructiveHint: is(true), OpenWorldHint: is(true)}
)

func is(b bool) *bool { return &b }

type idIn struct {
	ID string `json:"id" jsonschema:"Item UUID"`
}

const (
	MaxRequest  = 16 << 20
	idleSession = 24 * time.Hour
)

func NewHandler(svc *service.Service, version string) http.Handler {
	server := NewServer(svc, version)
	return withCaller(mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: true, MaxRequestBodyBytes: MaxRequest, SessionTimeout: idleSession}))
}

func NewServer(svc *service.Service, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "arza",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: serverInstructions,
		Capabilities: serverCapabilities(),
	})

	registerContext(s, svc)
	registerItems(s, svc)
	registerHistory(s, svc)
	registerFiles(s, svc)
	registerTransform(s, svc)
	registerSchedule(s, svc)
	registerMedia(s, svc)
	registerSeries(s, svc)
	registerMusic(s, svc)
	registerSystem(s, svc, version)
	registerApps(s, svc)
	s.AddReceivingMiddleware(hideAppsFromOtherHosts, actAsCaller)
	return s
}
