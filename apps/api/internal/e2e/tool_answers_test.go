package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestAToolThatDidNothingSaysSo(t *testing.T) {
	o, cookies := newOwnerServer(t)
	owner := userCtx("dev")
	ai := o.mcp(o.token(cookies, "write"))
	ids := map[string]string{
		"gone":  domain.NewID().String(),
		"note":  add(t, o.svc, service.CreateEntityInput{Type: "note", Title: "Lisbon"}).String(),
		"task":  add(t, o.svc, service.CreateEntityInput{Type: "task", Title: "Water the plants"}).String(),
		"book":  add(t, o.svc, service.CreateEntityInput{Type: "book", Title: "Dune"}).String(),
		"saga":  add(t, o.svc, service.CreateEntityInput{Type: "series", Title: "Dune", Properties: map[string]any{"kind": "book"}}).String(),
		"trips": add(t, o.svc, service.CreateEntityInput{Type: "folder", Title: "Trips"}).String(),
		"list":  add(t, o.svc, service.CreateEntityInput{Type: "playlist", Title: "Evening"}).String(),
	}
	beep := "RIFF\x64\x1f\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x40\x1f\x00\x00\x40\x1f\x00\x00\x01\x00\x08\x00data\x40\x1f\x00\x00" + strings.Repeat("\x80", 8000)
	for name, content := range map[string]string{"scores.csv": "name,score\nada,3\n", "blank.pdf": "%PDF-1.4\nnothing", "broken.zip": "PK\x03\x04 broken", "beep.wav": beep} {
		f, _, err := o.svc.UploadFile(owner, name, "", strings.NewReader(content), int64(len(content)), nil)
		if err != nil {
			t.Fatal(err)
		}
		ids[name[strings.Index(name, ".")+1:]] = f.ID.String()
	}
	before, err := o.svc.ListActivity(owner, domain.ActivityFilter{}, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ tool, args, says string }{
		{"update_item", `{"items":[{"id":"$gone","title":"x"},{"id":"nope","title":"y"}]}`, "not found"},
		{"update_item", `{"title":"x","items":[{"id":"$note","title":"y"}]}`, "beside items"},
		{"update_item", `{"id":"$note"}`, "nothing to change"},
		{"update_item", `{"items":[{"id":"$note"}]}`, "nothing to change"},
		{"update_item", `{"id":"$note","move_to":"$gone","clear_parent":true}`, "not both"},
		{"update_item", `{"id":"$book","body":"A review"}`, "no body"},
		{"create_item", `{"type":"book","title":"x","body":"A review"}`, "no body"},
		{"add_title", `{"items":[{"kind":"article","provider_id":"nope"},{"kind":"article","provider_id":"no"}]}`, "not an http"},
		{"add_title", `{"kind":"book","items":[{"kind":"article","provider_id":"nope"}]}`, "beside items"},
		{"add_title", `{"items":[{"kind":"movie","provider_id":"Q1","series_id":"$saga"}]}`, "series of books"},
		{"add_title", `{"items":[{"kind":"movie","provider_id":"Q1","series_id":"$gone"}]}`, "no series"},
		{"add_title", `{"items":[{"kind":"movie","provider_id":"Q1","label":"Part 1"}]}`, "series_id"},
		{"add_title", `{"kind":"movie","provider_id":"Q1","status":"someday"}`, "status"},
		{"set_series", `{"id":"$saga"}`, "what to change"},
		{"set_series", `{"id":"$saga","remove":["$book"]}`, "not in this series"},
		{"set_series", `{"id":"$saga","move":[{"id":"$book"}]}`, "position or a label"},
		{"unlink_items", `{"source_id":"$note","target_id":"$book"}`, "there is no link"},
		{"toggle_episode", `{"id":"$task","done":true}`, "not an episode"},
		{"refresh_media", `{"id":"$book"}`, "only TV shows"},
		{"list_editions", `{"id":"$book"}`, "catalog"},
		{"edit_body", `{"id":"$note","mode":"append","old_text":"a","new_text":"b"}`, "mode replace"},
		{"edit_body", `{"id":"$note","mode":"append","new_text":""}`, "no text"},
		{"list_items", `{"types":["movies"]}`, "movies does not equal any of"},
		{"list_items", `{"parent_id":"$gone"}`, "no item"},
		{"list_trash", `{"types":["movies"]}`, "movies does not equal any of"},
		{"search", `{"query":"dune","types":["movies"]}`, "movies does not equal any of"},
		{"search", `{"query":" "}`, "search for"},
		{"describe_types", `{"types":["note","movies"]}`, "unknown type"},
		{"list_schedule", `{"from":"2026-05-01","to":"2026-04-01"}`, "before from"},
		{"list_schedule", `{"from":"2020-01-01","to":"2026-04-01"}`, "at most 2 years"},
		{"music_stats", `{"days":-3}`, "negative"},
		{"read_file", `{"id":"$csv","rows":"1-5","offset":10}`, "not both"},
		{"get_item", `{"id":"$note","body_offset":99}`, "body_offset"},
		{"search_catalog", `{"kind":"tv","query":"dune"}`, "tv does not equal any of"},
		{"add_title", `{"kind":"tv","provider_id":"1"}`, "tv does not equal any of"},
		{"media_transform", `{"id":"$wav","format":"mp3","start":5}`, "1.0 seconds long"},
		{"create_file", `{"copy_of":"$csv","mime":"text/plain"}`, "leave them out"},
		{"create_file", `{"name":"a.txt","content":"x","label":"notes"}`, "link_to"},
		{"create_file", `{"name":"a.txt","content":"x","folder_id":"$trips"}`, "a file_folder"},
		{"upload_link", `{"name":"a.txt","folder_id":"$gone"}`, "no folder"},
		{"archive_extract", `{"id":"$zip"}`, "zip"},
		{"view_series", `{"id":"$note"}`, "not a series"},
		{"set_series", `{"id":"$note","remove":["$book"]}`, "not a series"},
		{"set_playlist", `{"id":"$note","track_ids":[]}`, "not a playlist"},
		{"restore_entity", `{"id":"$note"}`, "it is not in the trash"},
		{"restore_entity", `{"id":"$gone"}`, "not found"},
	} {
		body := c.args
		for name, id := range ids {
			body = strings.ReplaceAll(body, "$"+name, id)
		}
		var args map[string]any
		if err := json.Unmarshal([]byte(body), &args); err != nil {
			t.Fatal(err)
		}
		if answer, failed := callTool(t, ai, c.tool, args); !failed || !strings.Contains(answer, c.says) {
			t.Errorf("%s %s\nfailed %v, and should fail saying %q: %s", c.tool, c.args, failed, c.says, answer)
		}
	}
	after, err := o.svc.ListActivity(owner, domain.ActivityFilter{}, 200, 0)
	if err != nil || len(after) != len(before) {
		t.Errorf("tools that failed left %d changes: %v", len(after)-len(before), err)
	}

	if answer, failed := callTool(t, ai, "update_item", map[string]any{"items": []map[string]any{{"id": ids["gone"], "title": "x"}, {"id": ids["note"], "title": "Porto"}}}); failed || !strings.Contains(answer, "not found") || !strings.Contains(answer, "Porto") {
		t.Errorf("one of two changes worked: failed %v, %s", failed, answer)
	}
	for tool, says := range map[string]string{"read_file": "pdf_render_pages", "inspect_file": "couldn't count the pages"} {
		if answer, failed := callTool(t, ai, tool, map[string]any{"id": ids["pdf"]}); failed || !strings.Contains(answer, says) {
			t.Errorf("%s of a PDF that can't be read: failed %v, %s", tool, failed, answer)
		}
	}
}

func TestAnArchiveIsExtractedWholeOrNotAtAll(t *testing.T) {
	o, cookies := newOwnerServer(t)
	owner := userCtx("dev")
	ai := o.mcp(o.token(cookies, "write"))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"trip/one.txt", "trip/two.txt", "trip/empty.txt", "map.txt"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if name != "trip/empty.txt" {
			_, _ = w.Write([]byte("the same words"))
		}
	}
	_ = zw.Close()
	z, _, err := o.svc.UploadFile(owner, "trip.zip", "application/zip", bytes.NewReader(buf.Bytes()), int64(buf.Len()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if answer, failed := callTool(t, ai, "archive_extract", map[string]any{"id": z.ID.String(), "paths": []string{"trip/one.txt", "trip/three.txt"}}); !failed || !strings.Contains(answer, "trip/three.txt") {
		t.Errorf("a path that isn't in the archive: failed %v, %s", failed, answer)
	}
	if folders, err := o.svc.ListEntities(owner, domain.ListFilter{Types: []domain.Type{"file_folder"}}); err != nil || slices.ContainsFunc(folders, func(f domain.EntitySummary) bool { return f.Title == "trip" }) {
		t.Errorf("a refused extraction left a folder: %v", err)
	}
	answer, failed := callTool(t, ai, "archive_extract", map[string]any{"id": z.ID.String()})
	var out struct {
		Files   []struct{ ID, Title string }
		Skipped []string
	}
	if err := json.Unmarshal([]byte(answer), &out); err != nil || failed {
		t.Fatalf("extract: %v %s", err, answer)
	}
	names := map[string]string{}
	for _, f := range out.Files {
		names[f.ID] = f.Title
	}
	if len(names) != 3 || len(out.Skipped) != 1 || out.Skipped[0] != "trip/empty.txt" {
		t.Errorf("two files with the same content and an empty one were extracted as %s", answer)
	}
}
