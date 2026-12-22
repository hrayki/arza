package mcpserver

import (
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

const serverInstructions = `Arza is the user's own library: notes, events and tasks, files and photos, books, movies, shows, games, podcasts, articles and music.

- get_context (or the arza://context resource) has the notes the user pinned for you.
- Call describe_types before setting properties you are unsure of.
- Link to an item in Markdown as [Title](arza:<id>).
- Change part of a note with edit_body. update_item replaces the whole body.
- An answer that was cut says so and how to get the rest.
- Items the user locked are hidden from you everywhere.
- recent_activity lists changes, and undo_activity reverses one.`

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
	ID string `json:"id"`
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
