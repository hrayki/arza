package mcpserver

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

const awkward = "\"quoted\" \\ and\ta tab, é 日本 🎧 <b>&\u2028\x01\n"

func TestEveryAnswerFitsAndTheRestCanBeRead(t *testing.T) {
	svc, _ := testService(t)
	long := func(bytes int) string { return strings.Repeat(awkward, bytes/len(awkward)+1) }
	upload := func(name string, data []byte) string {
		f, _, err := svc.UploadFile(owner, name, "", bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			t.Fatal(err)
		}
		return f.ID.String()
	}
	folder := create(t, svc, "folder", "Trips", nil)
	novel := long(90_000)
	diary, err := svc.CreateEntity(owner, service.CreateEntityInput{Type: "note", Title: "Diary", Body: &novel, Properties: map[string]any{"pinned": true}})
	if err != nil {
		t.Fatal(err)
	}
	saga := create(t, svc, "series", "Saga", map[string]any{"kind": "book"})
	list := create(t, svc, "playlist", "Evening", nil)
	var members []service.SeriesEntryInput
	const many = 260
	for i := range many {
		book := create(t, svc, "book", fmt.Sprintf("Volume %d %s", i, strings.Repeat("very ", 30)), nil)
		members = append(members, service.SeriesEntryInput{ID: book.ID, Label: fmt.Sprintf("Book %d", i)})
		text := long(400)
		if _, err := svc.CreateEntity(owner, service.CreateEntityInput{Type: "note", Title: fmt.Sprintf("Day %d %s", i, strings.Repeat("日", 100)), Body: &text, ParentID: &folder.ID, Properties: map[string]any{"pinned": i < 99}}); err != nil {
			t.Fatal(err)
		}
		create(t, svc, "event", "Walk", map[string]any{"start": fmt.Sprintf("2026-05-%02dT10:00:00Z", 1+i%28), "location": long(500)})
		if err := svc.LinkEntities(owner, diary.ID, book.ID, "", "read"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SetSeriesItems(owner, saga.ID, members); err != nil {
		t.Fatal(err)
	}
	var table strings.Builder
	for i := range 400 {
		fmt.Fprintf(&table, "%d,\"%s\"\n", i, strings.ReplaceAll(long(300), "\"", "\"\""))
	}
	var packed bytes.Buffer
	zw := zip.NewWriter(&packed)
	for i := range 3000 {
		w, err := zw.Create(fmt.Sprintf("photos/2026/day %d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
	}
	_ = zw.Close()
	csv, zipped, text := upload("scores.csv", []byte("n,words\n"+table.String())), upload("photos.zip", packed.Bytes()), upload("novel.txt", []byte(strings.ReplaceAll(novel, "\x01", "")))

	s := connect(t, svc, true, false)
	call := func(tool string, args map[string]any) map[string]json.RawMessage {
		t.Helper()
		res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		answer := res.Content[0].(*mcp.TextContent).Text
		if res.IsError {
			t.Fatalf("%s %v: %s", tool, args, answer)
		}
		if len(answer) > maxAnswer || strings.Contains(answer, "too long to list here") {
			t.Errorf("%s %v answers with %d bytes: %s", tool, args, len(answer), clip(answer, 200))
		}
		var out map[string]json.RawMessage
		if err := json.Unmarshal([]byte(answer), &out); err != nil {
			t.Fatalf("%s %v answers with broken JSON: %v\n%s", tool, args, err, answer)
		}
		return out
	}
	number := func(raw json.RawMessage) (n int) {
		if raw != nil {
			if err := json.Unmarshal(raw, &n); err != nil {
				t.Fatal(err)
			}
		}
		return n
	}
	readOn := func(tool, field, offsetArg, nextField string, args map[string]any) (parts []json.RawMessage) {
		t.Helper()
		for range 1000 {
			out := call(tool, args)
			parts = append(parts, out[field])
			next := number(out[nextField])
			if next == 0 {
				return parts
			}
			if !strings.Contains(string(out["note"]), fmt.Sprint(next)) {
				t.Fatalf("%s cut its answer at %d and says %s", tool, next, out["note"])
			}
			args[offsetArg] = next
		}
		t.Fatalf("%s never ends", tool)
		return nil
	}
	rows := func(parts []json.RawMessage) (n int) {
		for _, raw := range parts {
			var page []json.RawMessage
			if err := json.Unmarshal(raw, &page); err != nil {
				t.Fatal(err)
			}
			n += len(page)
		}
		return n
	}
	id := func(e *domain.Entity) string { return e.ID.String() }
	for _, c := range []struct {
		tool, field string
		args        map[string]any
		want        int
	}{
		{"list_items", "items", map[string]any{"types": []string{"note"}, "limit": 1000}, many + 1},
		{"list_items", "items", map[string]any{"types": []string{"event"}, "detail": true}, many},
		{"list_items", "items", map[string]any{"parent_id": id(folder), "detail": true}, many},
		{"recent_activity", "items", map[string]any{}, 4*many + 8},
		{"list_schedule", "items", map[string]any{"from": "2026-05-01", "to": "2026-05-31"}, many},
		{"view_series", "members", map[string]any{"id": id(saga)}, many},
		{"inspect_file", "archive_entries", map[string]any{"id": zipped}, 3000},
	} {
		if got := rows(readOn(c.tool, c.field, "offset", "next_offset", c.args)); got != c.want {
			t.Errorf("%s %v read to the end gives %d of %d", c.tool, c.args, got, c.want)
		}
	}
	if got := rows(readOn("get_item", "links", "links_offset", "next_links_offset", map[string]any{"id": id(diary)})); got != many {
		t.Errorf("the diary has %d links, and %d can be read", many, got)
	}
	whole := func(parts []json.RawMessage) string {
		var b strings.Builder
		for _, raw := range parts {
			var part string
			if err := json.Unmarshal(raw, &part); err != nil {
				t.Fatal(err)
			}
			b.WriteString(part)
		}
		return b.String()
	}
	if got := whole(readOn("get_item", "body", "body_offset", "next_body_offset", map[string]any{"id": id(diary)})); got != novel {
		t.Errorf("a body of %d bytes read in parts is %d bytes", len(novel), len(got))
	}
	if got := whole(readOn("read_file", "text", "offset", "next_offset", map[string]any{"id": text, "limit": 30_000})); got != strings.ReplaceAll(novel, "\x01", "") {
		t.Errorf("a file read in parts is %d bytes", len(got))
	}
	read := 0
	for next := 1; next > 0; {
		out := call("read_file", map[string]any{"id": csv, "rows": fmt.Sprintf("%d-%d", next, next+499)})
		read += rows([]json.RawMessage{out["rows"]})
		next = number(out["next_row"])
	}
	if read != 400 {
		t.Errorf("a table of 400 rows gives %d", read)
	}
	cells := slices.Repeat([]string{strings.Repeat("wide ", 15)}, 60)
	wide := upload("wide.csv", []byte(strings.Repeat(strings.Join(cells, ",")+"\n", 8)+"n,"+strings.Repeat("x", 60_000)+"\nlast,row\n"))
	var said string
	read = 0
	for next := 1; next > 0; {
		out := call("read_file", map[string]any{"id": wide, "rows": fmt.Sprintf("%d-", next)})
		var page [][]string
		if err := json.Unmarshal(out["rows"], &page); err != nil {
			t.Fatal(err)
		}
		for i, row := range page {
			if next+i <= 8 && !slices.Equal(row, cells) {
				t.Errorf("row %d of a wide table has %d of 60 cells", next+i, len(row))
			}
		}
		read += len(page)
		said += string(out["note"])
		next = number(out["next_row"])
	}
	if read != 10 || !strings.Contains(said, "Row 9 is cut") {
		t.Errorf("a wide table of 10 rows gives %d and says %s", read, said)
	}
	for i := range 120 {
		create(t, svc, "folder", fmt.Sprintf("Folder %d", i), nil)
	}
	if out := call("search", map[string]any{"query": "folder", "limit": 100}); !strings.Contains(string(out["note"]), "more matches") {
		t.Errorf("a search that finds 120 folders shows %d and says %s", rows([]json.RawMessage{out["items"]}), out["note"])
	}
	var pinned []pinnedNote
	if err := json.Unmarshal(call("get_context", nil)["items"], &pinned); err != nil || len(pinned) != 100 {
		t.Errorf("%d of 100 pinned notes are named: %v", len(pinned), err)
	}
	for _, n := range pinned {
		if len(n.Body) < 400 && !strings.Contains(n.Note, "Cut here") {
			t.Errorf("%q is cut to %d bytes and doesn't say so", n.Title, len(n.Body))
		}
	}
	call("search", map[string]any{"query": "very", "limit": 100, "detail": true})
	call("update_item", map[string]any{"id": id(saga), "title": long(2000)})
	call("set_series", map[string]any{"id": id(saga), "items": []map[string]any{{"id": members[0].ID.String()}}})

	var tracks, notes []any
	for range 101 {
		notes = append(notes, map[string]any{"id": id(diary), "title": "x"})
	}
	for range maxEntries + 1 {
		tracks = append(tracks, uuid.NewString())
	}
	for tool, args := range map[string]map[string]any{
		"update_item":  {"items": notes},
		"add_title":    {"items": []any{}, "kind": "poem", "provider_id": "1"},
		"set_playlist": {"id": id(list), "track_ids": tracks},
		"list_items":   {"offset": -1},
	} {
		res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || !res.IsError {
			t.Errorf("%s with too much or nonsense went through: %v", tool, err)
		}
	}
	if e, err := svc.GetEntity(owner, diary.ID); err != nil || e.Title != "Diary" {
		t.Errorf("a refused batch changed %q: %v", e.Title, err)
	}
}
