package e2e

import (
	"slices"
	"time"
)

var today = time.Now().UTC().Format(time.DateOnly)

type route struct {
	calls         []call
	ownerOnly     bool
	carriesAccess bool
}

func at(urls ...string) (out []call) {
	for _, url := range urls {
		out = append(out, call{at: url})
	}
	return out
}

func with(url string, bodies ...string) (out []call) {
	for _, body := range bodies {
		out = append(out, call{at: url, body: body})
	}
	return out
}

func refused(calls ...call) []call {
	for i := range calls {
		calls[i].refused = true
	}
	return calls
}

func args(bodies ...string) []call { return with("", bodies...) }

func tries(calls ...[]call) route { return route{calls: slices.Concat(calls...)} }

func ownerOnly(calls ...[]call) route {
	return route{calls: slices.Concat(calls...), ownerOnly: true}
}

func byLink(calls ...[]call) route {
	return route{calls: slices.Concat(calls...), carriesAccess: true}
}

var afterwards = at("/api/v1/entities?limit=500", "/api/v1/activity?limit=200", "/api/v1/trash", "/api/v1/series", "/api/v1/series/$saga", "/api/v1/entities/$saga",
	"/api/v1/entities/$mix", "/api/v1/media/up-next", "/api/v1/photos", "/api/v1/notifications", "/api/v1/schedule", "/api/v1/home", "/api/v1/days/"+today, "/api/v1/tasks?when=someday", "/api/v1/music/stats", "/api/v1/search?q=zanzi",
	"/api/v1/files", "/api/v1/notes", "/api/v1/tasks", "/api/v1/music", "/api/v1/music/songs", "/api/v1/music/songs?playlist_id=$crate_mix")

var walkedRoutes = map[string]route{
	"/":                      tries(at("/")),
	"/mcp":                   tries(with("/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)),
	"GET /healthz":           tries(at("/healthz")),
	"GET /media/{key}":       tries(at("/media/$hidden", "/media/files%2F$hidden%2Foriginal.txt")),
	"GET /api/v1/settings":   tries(at("/api/v1/settings")),
	"PATCH /api/v1/settings": tries(with("/api/v1/settings", `{"allow_ai_updates":true}`, `{"theme":"dark"}`)),

	"GET /.well-known/oauth-protected-resource":   tries(at("/.well-known/oauth-protected-resource")),
	"GET /.well-known/oauth-authorization-server": tries(at("/.well-known/oauth-authorization-server")),
	"POST /oauth/register":                        tries(with("/oauth/register", `{"client_name":"x","redirect_uris":["https://example.com/back"]}`)),
	"GET /oauth/authorize":                        tries(at("/oauth/authorize?client_id=x")),
	"POST /oauth/authorize":                       ownerOnly(with("/oauth/authorize", `{"client_id":"x","redirect_uri":"https://example.com/back","scope":"read","code_challenge":"x"}`)),
	"POST /oauth/token":                           tries(at("/oauth/token?grant_type=authorization_code&code=x", "/oauth/token?grant_type=refresh_token&refresh_token=x")),
	"GET /api/v1/oauth/clients/{id}":              ownerOnly(at("/api/v1/oauth/clients/x")),
	"GET /api/v1/auth/status":                     tries(at("/api/v1/auth/status")),
	"GET /api/v1/auth/invite/{token}":             tries(at("/api/v1/auth/invite/x")),
	"POST /api/v1/auth/invite/accept":             tries(with("/api/v1/auth/invite/accept", `{"token":"x","username":"dev","password":"another-password"}`)),
	"GET /api/v1/auth/reset/{token}":              tries(at("/api/v1/auth/reset/x")),
	"POST /api/v1/auth/reset":                     tries(with("/api/v1/auth/reset", `{"token":"x","password":"another-password"}`)),
	"POST /api/v1/auth/login":                     tries(with("/api/v1/auth/login", `{"username":"dev","password":"wrong"}`)),
	"POST /api/v1/auth/login/totp":                tries(with("/api/v1/auth/login/totp", `{"challenge_token":"x","code":"000000"}`)),
	"POST /api/v1/auth/logout":                    tries(at("/api/v1/auth/logout")),

	"POST /api/v1/account/password":            ownerOnly(with("/api/v1/account/password", `{"current_password":"arza-dev-password","new_password":"another-password"}`)),
	"POST /api/v1/account/totp/setup":          ownerOnly(at("/api/v1/account/totp/setup")),
	"POST /api/v1/account/totp/enable":         ownerOnly(with("/api/v1/account/totp/enable", `{"code":"000000"}`)),
	"POST /api/v1/account/totp/disable":        ownerOnly(with("/api/v1/account/totp/disable", `{"password":"arza-dev-password"}`)),
	"GET /api/v1/account/tokens":               ownerOnly(at("/api/v1/account/tokens")),
	"POST /api/v1/account/tokens":              ownerOnly(with("/api/v1/account/tokens", `{"name":"mine","scope":"write"}`)),
	"DELETE /api/v1/account/tokens/{id}":       ownerOnly(at("/api/v1/account/tokens/$api_token")),
	"GET /api/v1/account/sessions":             ownerOnly(at("/api/v1/account/sessions")),
	"DELETE /api/v1/account/sessions":          ownerOnly(at("/api/v1/account/sessions")),
	"DELETE /api/v1/account/sessions/{id}":     ownerOnly(at("/api/v1/account/sessions/$session")),
	"GET /api/v1/account/oauth-grants":         ownerOnly(at("/api/v1/account/oauth-grants")),
	"DELETE /api/v1/account/oauth-grants/{id}": ownerOnly(at("/api/v1/account/oauth-grants/$grant")),
	"GET /api/v1/system/update":                ownerOnly(at("/api/v1/system/update")),
	"POST /api/v1/system/update":               ownerOnly(at("/api/v1/system/update")),
	"POST /api/v1/push/devices":                ownerOnly(with("/api/v1/push/devices", `{"token":"mine"}`)),
	"DELETE /api/v1/push/devices":              ownerOnly(with("/api/v1/push/devices", `{"token":"phone"}`)),
	"GET /api/v1/events":                       ownerOnly(at("/api/v1/events")),
	"GET /api/v1/export":                       ownerOnly(at("/api/v1/export", "/api/v1/export?format=readable")),
	"POST /api/v1/import":                      ownerOnly(with("/api/v1/import", "not a zip")),

	"GET /api/v1/entities": tries(at(
		"/api/v1/entities?limit=500", "/api/v1/entities?limit=3&offset=3", "/api/v1/entities?root_only=true", "/api/v1/entities?type=note,folder,file,file_folder",
		"/api/v1/entities?type=task,event,movie,show,episode,podcast,series,book,article", "/api/v1/entities?type=track,artist,album,playlist",
		"/api/v1/entities?parent_id=$hidden", "/api/v1/entities?parent_id=$trips", "/api/v1/entities?parent_id=$papers", "/api/v1/entities?parent_id=$show")),
	"POST /api/v1/entities": tries(with("/api/v1/entities",
		`{"type":"note","title":"x","parent_id":"$hidden"}`, `{"type":"file_folder","title":"x","parent_id":"$hidden"}`, `{"type":"episode","title":"x","parent_id":"$hidden","properties":{"season":1,"number":9}}`,
		`{"type":"artist","title":"x","locked":true}`, `{"type":"note","title":"Mine","parent_id":"$trips"}`, `{"type":"movie","title":"Solaris"}`)),
	"GET /api/v1/entities/{id}": tries(at("/api/v1/entities/$hidden", "/api/v1/entities/$packing", "/api/v1/entities/$book", "/api/v1/entities/$saga", "/api/v1/entities/$alien",
		"/api/v1/entities/$mix", "/api/v1/entities/$fever", "/api/v1/entities/$lp", "/api/v1/entities/$map", "/api/v1/entities/$attic", "/api/v1/entities/$plans")),
	"PATCH /api/v1/entities/{id}": tries(
		with("/api/v1/entities/$hidden", `{"title":"x"}`, `{"locked":false}`, `{"clear_parent":true}`),
		with("/api/v1/entities/$packing", `{"move_to":"$hidden"}`, `{"locked":true}`, `{"title":"Packing"}`), with("/api/v1/entities/$map", `{"move_to":"$hidden"}`),
		with("/api/v1/entities/$empty", `{"move_to":"$hidden"}`), with("/api/v1/entities/$fever", `{"properties":{"artist":"$hidden"}}`, `{"properties":{"album":"$hidden"}}`, `{"properties":{"file":"$hidden"}}`, `{"properties":{"year":1968}}`),
		with("/api/v1/entities/$trips", `{"title":"Journeys","move_to":"$empty"}`)),
	"DELETE /api/v1/entities/{id}": tries(at("/api/v1/entities/$hidden"),
		refused(at("/api/v1/entities/$trips", "/api/v1/entities/$papers", "/api/v1/entities/$show", "/api/v1/entities/$beach", "/api/v1/entities/$mine")...),
		at("/api/v1/entities/$packing", "/api/v1/entities/$mix", "/api/v1/entities/$saga", "/api/v1/entities/$sound")),
	"GET /api/v1/entities/{id}/links":  tries(at("/api/v1/entities/$hidden/links", "/api/v1/entities/$packing/links", "/api/v1/entities/$budget/links", "/api/v1/entities/$book/links", "/api/v1/entities/$map/links")),
	"GET /api/v1/entities/{id}/series": tries(at("/api/v1/entities/$hidden/series", "/api/v1/entities/$alien/series", "/api/v1/entities/$alien3/series", "/api/v1/entities/$dune/series")),
	"GET /api/v1/search": tries(at("/api/v1/search?q=zanzi", "/api/v1/search?q=anziba", "/api/v1/search?q=zanzi&type=file,note,movie", "/api/v1/search?q=diary", "/api/v1/search?q=passport",
		"/api/v1/search?q=alien", "/api/v1/search?q=plans", "/api/v1/search?q=singer", "/api/v1/search?q=a&limit=3", "/api/v1/search?q=long+story", "/api/v1/search?q=list",
		"/api/v1/search?q=zanzi&kind=text", "/api/v1/search?q=anziba&kind=audio", "/api/v1/search?q=a&kind=text&limit=2")),
	"POST /api/v1/relations": tries(with("/api/v1/relations", `{"source_id":"$hidden","target_id":"$book"}`, `{"source_id":"$map","target_id":"$hidden"}`, `{"source_id":"$saga","target_id":"$dune"}`,
		`{"source_id":"$mix","target_id":"$weight"}`, `{"source_id":"$table","target_id":"$book"}`)),
	"DELETE /api/v1/relations": tries(at("/api/v1/relations?source_id=$hidden&target_id=$book", "/api/v1/relations?source_id=$map&target_id=$hidden", "/api/v1/relations?source_id=$packing&target_id=$diary",
		"/api/v1/relations?source_id=$saga&target_id=$hidden", "/api/v1/relations?source_id=$mix&target_id=$hidden", "/api/v1/relations?source_id=$map&target_id=$book")),
	"GET /api/v1/activity": tries(at("/api/v1/activity?limit=200", "/api/v1/activity?limit=4&offset=4", "/api/v1/activity?limit=4&offset=8", "/api/v1/activity?action=deleted", "/api/v1/activity?action=updated&limit=200",
		"/api/v1/activity?entity_id=$hidden", "/api/v1/activity?entity_id=$saga", "/api/v1/activity?entity_id=$mix", "/api/v1/activity?entity_id=$plans", "/api/v1/activity?entity_id=$moved")),
	"POST /api/v1/activity/{id}/undo": tries(at("/api/v1/activity/$hidden_activity/undo"), refused(at("/api/v1/activity/$mine_created/undo", "/api/v1/activity/$attic_deleted/undo")...),
		at("/api/v1/activity/$saga_change/undo", "/api/v1/activity/$mix_change/undo", "/api/v1/activity/$budget_change/undo", "/api/v1/activity/$shed_deleted/undo")),
	"GET /api/v1/trash": tries(at("/api/v1/trash", "/api/v1/trash?limit=1", "/api/v1/trash?limit=1&offset=1", "/api/v1/trash?type=note")),
	"POST /api/v1/trash/{id}/restore": tries(at("/api/v1/trash/$hidden/restore"), refused(at("/api/v1/trash/$attic/restore")...),
		at("/api/v1/trash/$attic_note/restore", "/api/v1/trash/$trashed/restore")),

	"POST /api/v1/files/upload": tries(with("/api/v1/files/upload", "form:$hidden|hello", "form:|the zanzibar passport number\n", "form:$papers|the zanzibar keys\n", "form:$papers|new words")),
	"POST /api/v1/uploads":      tries(with("/api/v1/uploads", `{"name":"a.txt","size":5,"folder_id":"$hidden"}`, `{"name":"a.txt","size":5,"folder_id":"$papers"}`)),
	"PUT /api/v1/uploads/{id}/parts/{part}": tries(with("/api/v1/uploads/$secret_upload/parts/1", "hello"), with("/api/v1/uploads/$secret_upload/parts/7", "hello"),
		with("/api/v1/uploads/$hidden/parts/1", "hello"), with("/api/v1/uploads/$upload/parts/1", "hello")),
	"POST /api/v1/uploads/{id}/finish": tries(at("/api/v1/uploads/$secret_upload/finish", "/api/v1/uploads/$hidden/finish", "/api/v1/uploads/$upload/finish")),
	"DELETE /api/v1/uploads/{id}":      tries(at("/api/v1/uploads/$secret_upload", "/api/v1/uploads/$hidden", "/api/v1/uploads/$upload")),
	"GET /api/v1/files": tries(at("/api/v1/files", "/api/v1/files?limit=3&offset=3", "/api/v1/files?top=true", "/api/v1/files?kind=text", "/api/v1/files?kind=audio&limit=2", "/api/v1/files?sort=name", "/api/v1/files?kind=text&sort=largest",
		"/api/v1/files?folder_id=$hidden", "/api/v1/files?folder_id=$papers", "/api/v1/files?folder_id=$crate")),
	"GET /api/v1/days/{date}": tries(at("/api/v1/days/"+today, "/api/v1/days/2026-01-01")),
	"GET /api/v1/home":        tries(at("/api/v1/home", "/api/v1/home?tz=Europe/Lisbon")),
	"GET /api/v1/notes":       tries(at("/api/v1/notes", "/api/v1/notes?folder_id=$hidden", "/api/v1/notes?limit=1&offset=1")),
	"GET /api/v1/tasks":       tries(at("/api/v1/tasks", "/api/v1/tasks?done=true", "/api/v1/tasks?limit=1&offset=1")),
	"GET /api/v1/music":       tries(at("/api/v1/music")),
	"GET /api/v1/music/songs": tries(at("/api/v1/music/songs", "/api/v1/music/songs?limit=2&offset=1", "/api/v1/music/songs?singles=true", "/api/v1/music/songs?sort=title", "/api/v1/music/songs?sort=newest", "/api/v1/music/songs?sort=plays", "/api/v1/music/songs?ids=$hidden",
		"/api/v1/music/songs?ids=$hidden_song,$encore,$stage", "/api/v1/music/songs?album_id=$hidden", "/api/v1/music/songs?artist_id=$hidden", "/api/v1/music/songs?playlist_id=$hidden",
		"/api/v1/music/songs?album_id=$lp", "/api/v1/music/songs?artist_id=$band", "/api/v1/music/songs?playlist_id=$crate_mix")),
	"GET /api/v1/files/folders":          tries(at("/api/v1/files/folders", "/api/v1/files/folders?parent_id=$hidden", "/api/v1/files/folders?parent_id=$beach")),
	"GET /api/v1/files/{id}/table":       tries(at("/api/v1/files/$hidden/table", "/api/v1/files/$map/table")),
	"GET /api/v1/files/{id}/text":        tries(at("/api/v1/files/$hidden/text", "/api/v1/files/$map/text")),
	"GET /api/v1/files/{id}/content":     tries(at("/api/v1/files/$hidden/content", "/api/v1/files/$map/content")),
	"GET /api/v1/files/{id}/thumb":       tries(at("/api/v1/files/$hidden/thumb", "/api/v1/files/$picture/thumb")),
	"GET /api/v1/files/{id}/preview":     tries(at("/api/v1/files/$hidden/preview", "/api/v1/files/$picture/preview")),
	"GET /api/v1/file-links/{token}":     byLink(at("/api/v1/file-links/$secret_download", "/api/v1/file-links/$secret_upload_here", "/api/v1/file-links/$download")),
	"PUT /api/v1/file-links/{token}":     byLink(with("/api/v1/file-links/$secret_upload_here", "hello"), with("/api/v1/file-links/$secret_download", "hello"), with("/api/v1/file-links/$upload_here", "hello")),
	"POST /api/v1/file-links/{token}":    byLink(with("/api/v1/file-links/$secret_upload_here", "form:|hello"), with("/api/v1/file-links/$upload_here", "form:|hello")),
	"GET /api/v1/photos":                 tries(at("/api/v1/photos", "/api/v1/photos?limit=1", "/api/v1/photos?loose=true", "/api/v1/photos?favourite=true", "/api/v1/photos?album_id=$hidden", "/api/v1/photos?album_id=$beach")),
	"GET /api/v1/photos/months":          tries(at("/api/v1/photos/months", "/api/v1/photos/months?loose=true", "/api/v1/photos/months?favourite=true", "/api/v1/photos/months?album_id=$hidden", "/api/v1/photos/months?album_id=$beach")),
	"GET /api/v1/photos/months/{month}":  tries(at("/api/v1/photos/months/"+today[:7], "/api/v1/photos/months/"+today[:7]+"?album_id=$hidden")),
	"GET /api/v1/photos/on-this-day":     tries(at("/api/v1/photos/on-this-day", "/api/v1/photos/on-this-day?tz=UTC")),
	"GET /api/v1/photos/duplicates":      tries(at("/api/v1/photos/duplicates")),
	"POST /api/v1/photos/{id}/rotate":    tries(with("/api/v1/photos/$hidden/rotate", `{"degrees":90}`), with("/api/v1/photos/$wave/rotate", `{"degrees":90}`)),
	"GET /api/v1/schedule":               tries(at("/api/v1/schedule", "/api/v1/schedule?from=2026-01-01&to=2027-12-31", "/api/v1/schedule?tz=Europe/Lisbon")),
	"POST /api/v1/tasks/{id}/complete":   tries(with("/api/v1/tasks/$hidden/complete", `{"done":true}`), with("/api/v1/tasks/$dentist/complete", `{"done":true}`)),
	"POST /api/v1/tasks/reschedule":      tries(with("/api/v1/tasks/reschedule", `{"tasks":[{"id":"$hidden","due_date":"2026-03-04"}]}`, `{"tasks":[{"id":"$hidden","due_date":"2026-03-04"},{"id":"$dentist","due_date":"2026-03-04"}]}`)),
	"GET /api/v1/notifications":          tries(at("/api/v1/notifications")),
	"POST /api/v1/notifications/read":    tries(with("/api/v1/notifications/read", `{"ids":["$hidden_notification"]}`, `{}`)),
	"GET /api/v1/catalog/search":         tries(at("/api/v1/catalog/search?kind=article&q=$web/hidden", "/api/v1/catalog/search?kind=article&q=$web/bees")),
	"POST /api/v1/catalog/add":           tries(with("/api/v1/catalog/add", `{"kind":"article","provider_id":"$web/hidden"}`, `{"kind":"article","provider_id":"$web/hidden"}`, `{"kind":"article","provider_id":"$web/bees"}`)),
	"POST /api/v1/podcasts/{id}/refresh": tries(at("/api/v1/podcasts/$hidden/refresh", "/api/v1/podcasts/$podcast/refresh")),
	"POST /api/v1/episodes/{id}/done":    tries(with("/api/v1/episodes/$hidden/done", `{"done":true}`), with("/api/v1/episodes/$perpetuity/done", `{"done":true}`)),
	"GET /api/v1/articles/highlights":    tries(at("/api/v1/articles/highlights")),
	"GET /api/v1/articles/{id}/copy":     tries(at("/api/v1/articles/$hidden/copy", "/api/v1/articles/$article/copy")),
	"PUT /api/v1/playlists/{id}/tracks": tries(with("/api/v1/playlists/$hidden/tracks", `{"track_ids":["$weight"]}`),
		with("/api/v1/playlists/$mix/tracks", `{"track_ids":["$weight","$hidden"]}`, `{"track_ids":["$chest","$weight"]}`)),
	"GET /api/v1/series":              tries(at("/api/v1/series", "/api/v1/series?kind=movie", "/api/v1/series?kind=game")),
	"GET /api/v1/series/{id}":         tries(at("/api/v1/series/$hidden", "/api/v1/series/$saga")),
	"PUT /api/v1/series/{id}/items":   tries(with("/api/v1/series/$hidden/items", `{"items":[{"id":"$dune"}]}`), with("/api/v1/series/$saga/items", `{"items":[{"id":"$alien"},{"id":"$hidden"}]}`, `{"items":[{"id":"$dune"},{"id":"$alien"}]}`)),
	"POST /api/v1/media/{id}/refresh": tries(at("/api/v1/media/$hidden/refresh", "/api/v1/media/$podcast/refresh")),
	"GET /api/v1/media/up-next":       tries(at("/api/v1/media/up-next")),
	"GET /api/v1/media/progress":      tries(at("/api/v1/media/progress")),
	"GET /api/v1/media/{id}/progress": tries(at("/api/v1/media/$hidden/progress", "/api/v1/media/$show/progress", "/api/v1/media/$podcast/progress")),
	"GET /api/v1/books/{id}/editions": tries(at("/api/v1/books/$hidden/editions", "/api/v1/books/$dune/editions")),
	"POST /api/v1/books/{id}/edition": tries(with("/api/v1/books/$hidden/edition", `{"edition_id":"OL1M"}`), with("/api/v1/books/$dune/edition", `{"edition_id":"OL1M"}`)),
	"POST /api/v1/music/listens":      tries(with("/api/v1/music/listens", `{"track_id":"$hidden"}`, `{"track_id":"$weight","duration_s":60}`)),
	"GET /api/v1/music/stats":         tries(at("/api/v1/music/stats", "/api/v1/music/stats?days=30")),
}

var walkedTools = map[string][]call{
	"get_context":    args(``),
	"describe_types": args(``, `{"types":["note"]}`),
	"search": args(`{"query":"zanzi"}`, `{"query":"anziba","detail":true}`, `{"query":"diary"}`, `{"query":"passport","types":["file"]}`, `{"query":"alien","detail":true}`, `{"query":"singer"}`,
		`{"query":"long story"}`, `{"query":"plans"}`, `{"query":"a","limit":4}`),
	"list_items": args(`{}`, `{"detail":true,"limit":500}`, `{"limit":3,"offset":3}`, `{"parent_id":"$hidden"}`, `{"parent_id":"$trips","detail":true}`, `{"parent_id":"$papers"}`, `{"parent_id":"$show"}`,
		`{"types":["movie","show","book","article"]}`, `{"types":["track","album","artist","playlist"],"detail":true}`, `{"types":["task","event"]}`),
	"get_item": args(`{"id":"$hidden"}`, `{"id":"$packing"}`, `{"id":"$book"}`, `{"id":"$map"}`, `{"id":"$saga"}`, `{"id":"$alien"}`, `{"id":"$mix"}`, `{"id":"$fever"}`, `{"id":"$lp"}`, `{"id":"$trips"}`),
	"create_item": args(`{"type":"note","title":"x","parent_id":"$hidden"}`, `{"type":"episode","title":"x","parent_id":"$hidden","properties":{"season":1,"number":9}}`,
		`{"type":"movie","title":"Solaris"}`, `{"type":"note","title":"Mine","parent_id":"$trips"}`),
	"update_item": args(`{"id":"$hidden","title":"x"}`, `{"id":"$hidden","clear_parent":true}`, `{"id":"$packing","move_to":"$hidden"}`, `{"id":"$map","move_to":"$hidden"}`, `{"items":[{"id":"$hidden","title":"x"},{"id":"$dune","title":"Dune, part one"}]}`,
		`{"id":"$fever","properties":{"artist":"$hidden"}}`, `{"id":"$fever","properties":{"file":"$hidden"}}`, `{"id":"$fever","properties":{"year":1968}}`, `{"id":"$trips","title":"Journeys"}`),
	"edit_body": args(`{"id":"$hidden","mode":"append","new_text":"x"}`, `{"id":"$hidden","mode":"replace","old_text":"zanzibar","new_text":"x"}`, `{"id":"$map","mode":"append","new_text":"x"}`, `{"id":"$packing","mode":"append","new_text":"x"}`),
	"delete_item": slices.Concat(args(`{"id":"$hidden"}`), refused(args(`{"id":"$trips"}`, `{"id":"$papers"}`, `{"id":"$show"}`, `{"id":"$beach"}`)...),
		args(`{"id":"$packing"}`, `{"id":"$saga"}`, `{"id":"$weight"}`)),
	"list_trash":     args(`{}`, `{"limit":1}`, `{"limit":1,"offset":1,"detail":true}`),
	"restore_entity": slices.Concat(args(`{"id":"$hidden"}`), refused(args(`{"id":"$attic"}`)...), args(`{"id":"$attic_note"}`, `{"id":"$trashed"}`)),
	"link_items":     args(`{"source_id":"$hidden","target_id":"$book"}`, `{"source_id":"$map","target_id":"$hidden"}`, `{"source_id":"$table","target_id":"$book","label":"numbers"}`),
	"unlink_items": args(`{"source_id":"$hidden","target_id":"$book"}`, `{"source_id":"$map","target_id":"$hidden"}`, `{"source_id":"$saga","target_id":"$hidden"}`,
		`{"source_id":"$mix","target_id":"$hidden"}`, `{"source_id":"$map","target_id":"$book"}`),
	"read_file": args(`{"id":"$hidden"}`, `{"id":"$hidden","rows":"1-5"}`, `{"id":"$map"}`, `{"id":"$pdf"}`, `{"id":"$table","rows":"1-5"}`),
	"create_file": args(`{"name":"x.txt","content":"x","folder_id":"$hidden"}`, `{"name":"x.txt","content":"x","link_to":"$hidden"}`, `{"copy_of":"$hidden"}`, `{"zip_of":["$hidden"],"name":"all.zip"}`, `{"zip_of":["$map","$hidden"],"name":"all.zip"}`,
		`{"name":"x.txt","content":"the zanzibar passport number\n"}`, `{"name":"y.txt","content":"the zanzibar keys\n","folder_id":"$papers"}`,
		`{"zip_of":["$papers"],"name":"papers.zip"}`, `{"copy_of":"$map"}`),
	"fetch_file":        args(`{"url":"$web/bees","folder_id":"$hidden"}`, `{"url":"$web/bees","link_to":"$hidden"}`, `{"url":"$web/bees","name":"b.html","folder_id":"$papers","link_to":"$book"}`),
	"download_link":     args(`{"id":"$hidden"}`, `{"id":"$map"}`),
	"upload_link":       args(`{"folder_id":"$hidden","name":"x.txt"}`, `{"folder_id":"$papers","name":"x.txt"}`),
	"inspect_file":      args(`{"id":"$hidden"}`, `{"id":"$picture"}`, `{"id":"$zip"}`, `{"id":"$pdf"}`, `{"id":"$sound"}`),
	"pdf_render_pages":  args(`{"id":"$hidden"}`, `{"id":"$pdf"}`),
	"pdf_extract_pages": args(`{"id":"$hidden","pages":"1"}`, `{"id":"$pdf","pages":"1","folder_id":"$hidden"}`, `{"id":"$pdf","pages":"1"}`),
	"pdf_merge":         args(`{"ids":["$hidden","$pdf"],"name":"m.pdf"}`, `{"ids":["$pdf","$hidden"],"name":"m.pdf"}`, `{"ids":["$pdf","$pdf"],"name":"m.pdf","folder_id":"$hidden"}`),
	"image_transform":   args(`{"id":"$hidden","rotate":90}`, `{"id":"$picture","rotate":90,"folder_id":"$hidden"}`, `{"id":"$picture","rotate":90}`),
	"archive_extract":   args(`{"id":"$hidden"}`, `{"id":"$zip","folder_id":"$hidden"}`, `{"id":"$zip"}`),
	"media_transform":   args(`{"id":"$hidden","format":"wav"}`, `{"id":"$sound","format":"wav","duration":0.1,"folder_id":"$inner"}`, `{"id":"$sound","format":"wav","duration":0.1}`),
	"list_schedule":     args(`{}`, `{"from":"2026-01-01","to":"2027-12-31"}`),
	"complete_task":     args(`{"id":"$hidden"}`, `{"id":"$dentist"}`),
	"search_catalog":    args(`{"kind":"article","query":"$web/hidden"}`),
	"add_title": args(`{"kind":"article","provider_id":"$web/hidden"}`, `{"kind":"article","provider_id":"$web/hidden"}`, `{"items":[{"kind":"article","provider_id":"$web/bees","series_id":"$hidden"}]}`,
		`{"items":[{"kind":"article","provider_id":"$web/bees"}]}`),
	"toggle_episode": args(`{"id":"$hidden","done":true}`, `{"id":"$perpetuity","done":true}`),
	"up_next":        args(`{}`),
	"show_progress":  args(`{"id":"$hidden"}`, `{"id":"$show"}`, `{"id":"$podcast"}`),
	"refresh_media":  args(`{"id":"$hidden"}`, `{"id":"$podcast"}`),
	"list_editions":  args(`{"id":"$hidden"}`, `{"id":"$dune"}`),
	"set_edition":    args(`{"id":"$hidden","edition_id":"OL1M"}`, `{"id":"$dune","edition_id":"OL1M"}`),
	"set_playlist":   args(`{"id":"$hidden","track_ids":["$weight"]}`, `{"id":"$mix","track_ids":["$weight","$hidden"]}`, `{"id":"$mix","track_ids":["$chest","$weight"]}`),
	"view_series":    args(`{"id":"$hidden"}`, `{"id":"$saga"}`),
	"set_series": args(`{"id":"$saga"}`, `{"id":"$hidden","add":[{"id":"$dune"}]}`, `{"id":"$saga","add":[{"id":"$hidden"}]}`, `{"id":"$saga","move":[{"id":"$hidden","position":1}]}`,
		`{"id":"$saga","remove":["$hidden"]}`, `{"id":"$saga","items":[{"id":"$alien"},{"id":"$hidden"}]}`, `{"id":"$saga","add":[{"id":"$dune"}]}`, `{"id":"$saga","remove":["$dune"]}`, `{"id":"$saga","add":[{"id":"$dune","position":2}]}`, `{"id":"$saga","items":[{"id":"$dune"},{"id":"$alien"}]}`),
	"series_members":  args(`{"id":"$hidden"}`, `{"id":"$saga"}`),
	"music_stats":     args(`{}`, `{"days":30}`),
	"recent_activity": args(`{"limit":200}`, `{"limit":5}`),
	"undo_activity": slices.Concat(args(`{"id":"$hidden_activity"}`), refused(args(`{"id":"$mine_created"}`, `{"id":"$attic_deleted"}`)...),
		args(`{"id":"$saga_change"}`, `{"id":"$mix_change"}`, `{"id":"$budget_change"}`, `{"id":"$shed_deleted"}`)),
	"settings":       args(`{}`),
	"change_setting": args(`{"allow_ai_updates":true}`, `{"theme":"dark"}`),
	"check_update":   args(`{}`),
	"apply_update":   args(`{}`),
}
