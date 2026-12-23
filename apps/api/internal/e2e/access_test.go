package e2e

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/testtools"
)

func sameAnswer(t *testing.T, what string, hidden, missing uuid.UUID, ask func(id uuid.UUID) error) {
	t.Helper()
	text := func(id uuid.UUID) string {
		if err := ask(id); err != nil {
			return strings.ReplaceAll(err.Error(), id.String(), "ID")
		}
		return "no error"
	}
	if h, m := text(hidden), text(missing); h != m {
		t.Errorf("%s: a locked item answers %q, one that doesn't exist %q", what, h, m)
	}
}

func TestLiveUpdatesReachOnlyTheOwner(t *testing.T) {
	o, cookies := newOwnerServer(t)
	for _, scope := range []string{"read", "write"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, o.ts.URL+"/api/v1/events", nil)
		req.Header.Set("Authorization", "Bearer "+o.token(cookies, scope))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("a %s token opened live updates: %d", scope, res.StatusCode)
		}
		cancel()
		res.Body.Close()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, o.ts.URL+"/api/v1/events", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	if !lines.Scan() || lines.Text() != ": connected" {
		t.Fatalf("the owner's stream opened with %d %q", res.StatusCode, lines.Text())
	}
	note := add(t, o.svc, service.CreateEntityInput{Type: "note", Title: "Trip"})
	for lines.Scan() {
		if strings.Contains(lines.Text(), note.String()) {
			return
		}
	}
	t.Fatalf("the owner's stream ended without the new note: %v", lines.Err())
}

func TestLiveUpdatesEndWithTheirSession(t *testing.T) {
	for how, end := range map[string]func(t *testing.T, o *ownerServer, id string, mine, other []*http.Cookie){
		"signing out": func(_ *testing.T, o *ownerServer, _ string, mine, _ []*http.Cookie) {
			o.status(http.MethodPost, "/api/v1/auth/logout", nil, mine, "")
		},
		"another session revoking it": func(_ *testing.T, o *ownerServer, id string, _, other []*http.Cookie) {
			o.status(http.MethodDelete, "/api/v1/account/sessions/"+id, nil, other, "")
		},
		"revoking every other session": func(_ *testing.T, o *ownerServer, _ string, _, other []*http.Cookie) {
			o.status(http.MethodDelete, "/api/v1/account/sessions", nil, other, "")
		},
		"a new password": func(_ *testing.T, o *ownerServer, _ string, _, other []*http.Cookie) {
			o.status(http.MethodPost, "/api/v1/account/password", map[string]string{"current_password": "arza-dev-password", "new_password": "another-password"}, other, "")
		},
		"running out": nil,
	} {
		t.Run(how, func(t *testing.T) {
			o, mine := newOwnerServer(t)
			signIn := o.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "dev", "password": "arza-dev-password"}, nil, "")
			signIn.Body.Close()
			other := signIn.Cookies()
			id := scan[string](t, o.svc, `SELECT id FROM sessions ORDER BY created_at LIMIT 1`)
			if end == nil {
				if _, err := storeOf(o.svc).DB().Exec(`UPDATE sessions SET expires_at = ? WHERE id = ?`, time.Now().Add(1500*time.Millisecond).UTC().Format(time.RFC3339Nano), id); err != nil {
					t.Fatal(err)
				}
			}
			open := func(as []*http.Cookie) *bufio.Scanner {
				res := o.do(http.MethodGet, "/api/v1/events", nil, as, "")
				t.Cleanup(func() { res.Body.Close() })
				lines := bufio.NewScanner(res.Body)
				if !lines.Scan() || lines.Text() != ": connected" {
					t.Fatalf("the stream opened with %d %q", res.StatusCode, lines.Text())
				}
				return lines
			}
			stream, stays := open(mine), open(other)
			if end != nil {
				end(t, o, id, mine, other)
			}
			over := make(chan struct{})
			go func() {
				defer close(over)
				for stream.Scan() {
				}
			}()
			select {
			case <-over:
			case <-time.After(10 * time.Second):
				t.Fatal("the stream is still open")
			}
			note := add(t, o.svc, service.CreateEntityInput{Type: "note", Title: "Trip"})
			for stays.Scan() {
				if strings.Contains(stays.Text(), note.String()) {
					return
				}
			}
			t.Fatalf("the other session's stream ended too: %v", stays.Err())
		})
	}
}

func TestAICannotMoveLockedItemsWithTheirFolder(t *testing.T) {
	type library struct {
		svc                 *service.Service
		folder, open, inner uuid.UUID
		locked              []uuid.UUID
	}
	build := func(t *testing.T, creator context.Context) library {
		svc, _ := newTestService(t)
		e, err := svc.CreateEntity(creator, service.CreateEntityInput{Type: "file_folder", Title: "Trips"})
		if err != nil {
			t.Fatal(err)
		}
		inner := add(t, svc, service.CreateEntityInput{Type: "file_folder", Title: "Lisbon", ParentID: &e.ID})
		file := func(name string) uuid.UUID {
			f, _, err := svc.UploadFile(userCtx("owner"), name, "text/plain", strings.NewReader(name), int64(len(name)), &inner)
			if err != nil {
				t.Fatal(err)
			}
			return f.ID
		}
		open, passport, song := file("map.txt"), file("passport.txt"), file("song.txt")
		track := insert(t, svc, &domain.Entity{Type: "track", Title: "Song", Properties: map[string]any{"file": song.String()}})
		setLock(t, svc, passport, true)
		setLock(t, svc, track, true)
		return library{svc, e.ID, open, inner, []uuid.UUID{passport, track}}
	}
	trashed := func(t *testing.T, l library) []bool {
		var out []bool
		for _, id := range append([]uuid.UUID{l.folder, l.inner, l.open}, l.locked...) {
			out = append(out, scan[bool](t, l.svc, `SELECT deleted_at IS NOT NULL FROM entities WHERE id = ?`, id.String()))
		}
		return out
	}
	refused := func(t *testing.T, l library, what string, err error, want bool) {
		t.Helper()
		if !errors.Is(err, domain.ErrForbidden) || !strings.Contains(err.Error(), "folder holds something you have no access to") {
			t.Errorf("%s: %v", what, err)
		}
		if got := trashed(t, l); slices.Contains(got, !want) {
			t.Errorf("%s changed what is in the trash: %v", what, got)
		}
	}
	owner, ai := userCtx("owner"), aiCtx("Claude")

	t.Run("delete", func(t *testing.T) {
		l := build(t, owner)
		_, err := l.svc.DeleteEntity(ai, l.folder)
		refused(t, l, "deleting the folder", err, false)
		if _, err := l.svc.DeleteEntity(ai, l.open); err != nil {
			t.Fatalf("deleting the open file next to them: %v", err)
		}
	})
	t.Run("undo of a create", func(t *testing.T) {
		l := build(t, ai)
		acts, err := l.svc.ListActivity(ai, domain.ActivityFilter{EntityID: &l.folder, Action: domain.ActionCreated}, 1, 0)
		if err != nil || len(acts) != 1 {
			t.Fatalf("the create isn't in activity: %v %v", acts, err)
		}
		refused(t, l, "undoing the create", l.svc.UndoActivity(ai, acts[0].ID), false)
	})
	t.Run("restore and undo of a delete", func(t *testing.T) {
		l := build(t, owner)
		if _, err := l.svc.DeleteEntity(owner, l.folder); err != nil {
			t.Fatal(err)
		}
		_, err := l.svc.RestoreEntity(ai, l.folder)
		refused(t, l, "restoring the folder", err, true)
		acts, err := l.svc.ListActivity(ai, domain.ActivityFilter{EntityID: &l.folder, Action: domain.ActionDeleted}, 1, 0)
		if err != nil || len(acts) != 1 {
			t.Fatalf("the delete isn't in activity: %v %v", acts, err)
		}
		refused(t, l, "undoing the delete", l.svc.UndoActivity(ai, acts[0].ID), true)

		if err := l.svc.UndoActivity(owner, acts[0].ID); err != nil {
			t.Fatal(err)
		}
		if got := trashed(t, l); slices.Contains(got, true) {
			t.Fatalf("the owner's undo left things in the trash: %v", got)
		}
	})
}

func TestLinksToLockedItemsStayAsTheOwnerMadeThem(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	note := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Trip"})
	diary := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Diary"})
	for _, pair := range [][2]uuid.UUID{{note, diary}, {diary, note}} {
		if err := svc.LinkEntities(owner, pair[0], pair[1], "see"); err != nil {
			t.Fatal(err)
		}
	}
	setLock(t, svc, diary, true)
	missing := domain.NewID()
	sameAnswer(t, "unlink from an open item", diary, missing, func(id uuid.UUID) error { _, err := svc.UnlinkEntities(ai, note, id); return err })
	sameAnswer(t, "unlink from the locked item", diary, missing, func(id uuid.UUID) error { _, err := svc.UnlinkEntities(ai, id, note); return err })
	sameAnswer(t, "link to the locked item", diary, missing, func(id uuid.UUID) error { return svc.LinkEntities(ai, note, id, "x") })
	sameAnswer(t, "link from the locked item", diary, missing, func(id uuid.UUID) error { return svc.LinkEntities(ai, id, note, "x") })
	if rels, err := svc.ListRelations(owner, note); err != nil || len(rels) != 2 || rels[0].Label != "see" || rels[1].Label != "see" {
		t.Fatalf("the owner's links are now %+v (%v)", rels, err)
	}
}

func TestASeriesKeepsAMemberThatIsPlainlyUnlinked(t *testing.T) {
	svc, _ := newTestService(t)
	owner := userCtx("owner")
	series := add(t, svc, service.CreateEntityInput{Type: "series", Title: "Discworld", Properties: map[string]any{"kind": "book"}})
	book := add(t, svc, service.CreateEntityInput{Type: "book", Title: "Mort"})
	if _, err := svc.SetSeriesItems(owner, series, []service.SeriesEntry{{ID: book}}); err != nil {
		t.Fatal(err)
	}
	if removed, err := svc.UnlinkEntities(owner, series, book); err != nil || removed {
		t.Errorf("a plain unlink of a series member answers %v %v", removed, err)
	}
	if got := members(t, svc, series); !slices.Equal(got, []uuid.UUID{book}) {
		t.Errorf("the series holds %v", got)
	}
}

func newTrack(t *testing.T, svc *service.Service, title string) uuid.UUID {
	t.Helper()
	return insert(t, svc, &domain.Entity{Type: "track", Title: title})
}

func TestPlaylistEditsKeepTracksTheCallerCannotSee(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	playlist := add(t, svc, service.CreateEntityInput{Type: "playlist", Title: "Mix"})
	var tr []uuid.UUID
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		tr = append(tr, newTrack(t, svc, title))
	}
	outside := newTrack(t, svc, "Outside")
	if err := svc.SetPlaylistTracks(owner, playlist, tr); err != nil {
		t.Fatal(err)
	}
	setLock(t, svc, tr[1], true)
	setLock(t, svc, outside, true)
	missing := domain.NewID()
	sameAnswer(t, "put a locked track in", outside, missing, func(id uuid.UUID) error {
		return svc.SetPlaylistTracks(ai, playlist, []uuid.UUID{tr[0], id})
	})
	if err := svc.SetPlaylistTracks(ai, playlist, []uuid.UUID{tr[3], tr[2], tr[0]}); err != nil {
		t.Fatal(err)
	}
	if got, want := members(t, svc, playlist), []uuid.UUID{tr[3], tr[1], tr[2], tr[0]}; !slices.Equal(got, want) {
		t.Fatalf("after the AI's reorder the playlist is %v, want %v", got, want)
	}
	if _, err := svc.DeleteEntity(owner, tr[2]); err != nil {
		t.Fatal(err)
	}
	for asked, tracks := range map[string][]uuid.UUID{"without": {tr[0], tr[1], tr[3]}, "with": {tr[0], tr[1], tr[2], tr[3]}} {
		if err := svc.SetPlaylistTracks(owner, playlist, tracks); err != nil {
			t.Fatalf("a reorder %s the track in the trash: %v", asked, err)
		}
		if got, want := members(t, svc, playlist), []uuid.UUID{tr[0], tr[1], tr[2], tr[3]}; !slices.Equal(got, want) {
			t.Fatalf("after a reorder %s the track in the trash the playlist is %v, want %v", asked, got, want)
		}
	}
}

func TestAIUndoLeavesMembersItCannotSeeWhereTheyAre(t *testing.T) {
	owner, ai := userCtx("owner"), aiCtx("Claude")
	for _, kind := range []string{"series", "playlist"} {
		t.Run(kind, func(t *testing.T) {
			svc, _ := newTestService(t)
			var list uuid.UUID
			var m []uuid.UUID
			var set func(ctx context.Context, ids ...uuid.UUID) error
			if kind == "series" {
				list = add(t, svc, service.CreateEntityInput{Type: "series", Title: "Discworld", Properties: map[string]any{"kind": "book"}})
				for _, title := range []string{"Mort", "Sourcery", "Pyramids", "Eric"} {
					m = append(m, add(t, svc, service.CreateEntityInput{Type: "book", Title: title}))
				}
				set = func(ctx context.Context, ids ...uuid.UUID) error {
					var in []service.SeriesEntry
					for _, id := range ids {
						in = append(in, service.SeriesEntry{ID: id})
					}
					_, err := svc.SetSeriesItems(ctx, list, in)
					return err
				}
			} else {
				list = add(t, svc, service.CreateEntityInput{Type: "playlist", Title: "Mix"})
				for _, title := range []string{"One", "Two", "Three", "Four"} {
					m = append(m, newTrack(t, svc, title))
				}
				set = func(ctx context.Context, ids ...uuid.UUID) error { return svc.SetPlaylistTracks(ctx, list, ids) }
			}
			change := func(ids ...uuid.UUID) uuid.UUID {
				t.Helper()
				if err := set(owner, ids...); err != nil {
					t.Fatal(err)
				}
				return lastActivity(t, svc, owner, &list).ID
			}
			is := func(why string, want ...uuid.UUID) {
				t.Helper()
				if got := members(t, svc, list); !slices.Equal(got, want) {
					t.Errorf("%s: members are %v, want %v", why, got, want)
				}
			}
			change(m[0], m[1], m[2])
			drop := change(m[0], m[2])
			setLock(t, svc, m[1], true)
			if err := svc.UndoActivity(ai, drop); err != nil {
				t.Fatal(err)
			}
			is("the AI put a locked member back", m[0], m[2])

			setLock(t, svc, m[1], false)
			change(m[0], m[2])
			grow := change(m[0], m[3], m[2])
			setLock(t, svc, m[3], true)
			if err := svc.UndoActivity(ai, grow); err != nil {
				t.Fatal(err)
			}
			is("the AI dropped a locked member", m[0], m[3], m[2])

			setLock(t, svc, m[3], false)
			shrink := change(m[2])
			if _, err := svc.DeleteEntity(owner, m[3]); err != nil {
				t.Fatal(err)
			}
			if err := svc.UndoActivity(owner, shrink); err != nil {
				t.Fatal(err)
			}
			is("the owner's undo brings every member back, also one now in the trash", m[0], m[3], m[2])
		})
	}
}

func TestUndoDoesNotPutItemsBackInAHiddenOrTrashedFolder(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	vault := add(t, svc, service.CreateEntityInput{Type: "folder", Title: "Vault", Locked: true})
	note := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Plan", ParentID: &vault})
	if _, err := svc.UpdateEntity(owner, note, service.UpdateEntityInput{ClearParent: true}); err != nil {
		t.Fatal(err)
	}
	moved := lastActivity(t, svc, owner, &note).ID
	acts, err := svc.ListActivity(ai, domain.ActivityFilter{}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range acts {
		if a.ID == moved {
			t.Errorf("an AI reads the locked folder in %+v", a.Changes)
		}
	}
	sameAnswer(t, "undo of the move", moved, domain.NewID(), func(id uuid.UUID) error { return svc.UndoActivity(ai, id) })
	if e, err := svc.GetEntity(owner, note); err != nil || e.ParentID != nil {
		t.Errorf("the AI moved the note into the locked folder: %v %v", e, err)
	}

	old := add(t, svc, service.CreateEntityInput{Type: "folder", Title: "Old"})
	page := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Page", ParentID: &old})
	if _, err := svc.UpdateEntity(owner, page, service.UpdateEntityInput{ClearParent: true}); err != nil {
		t.Fatal(err)
	}
	out := lastActivity(t, svc, owner, &page).ID
	if _, err := svc.DeleteEntity(owner, old); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(owner, out); err != nil {
		t.Fatal(err)
	}
	if e, err := svc.GetEntity(owner, page); err != nil || e.ParentID != nil {
		t.Errorf("undo put the note in a folder that is in the trash: %+v %v", e, err)
	}

	kept := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Kept", ParentID: &vault})
	title := "Kept, renamed"
	if _, err := svc.UpdateEntity(owner, kept, service.UpdateEntityInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	renamed := lastActivity(t, svc, owner, &kept).ID
	cellar := add(t, svc, service.CreateEntityInput{Type: "folder", Title: "Cellar", Locked: true})
	if _, err := svc.UpdateEntity(owner, kept, service.UpdateEntityInput{MoveTo: &cellar}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteEntity(owner, vault); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(owner, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetEntity(ai, kept); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("undoing a rename opened a locked note to AI clients: %v", err)
	}
}

func TestActivityPagesForAnAILeaveNothingOutAndRepeatNothing(t *testing.T) {
	svc, _ := newTestService(t)
	ai := aiCtx("Claude")
	var want []uuid.UUID
	for i := range 12 {
		id := add(t, svc, service.CreateEntityInput{Type: "note", Title: "note", Locked: i%3 != 0})
		if i%3 == 0 {
			want = append([]uuid.UUID{id}, want...)
		}
	}
	var got []uuid.UUID
	for offset := 0; offset < 12; offset += 2 {
		page, err := svc.ListActivity(ai, domain.ActivityFilter{}, 2, offset)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range page {
			got = append(got, *a.EntityID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pages of two hold %v, want %v", got, want)
	}
}

func TestUploadsAreRefusedOnceTheirFolderIsLocked(t *testing.T) {
	svc, _ := newTestService(t)
	ai := aiCtx("Claude")
	folder := add(t, svc, service.CreateEntityInput{Type: "file_folder", Title: "Inbox"})
	up, err := svc.StartUpload(ai, "a.txt", "text/plain", 5, &folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PutUploadPart(ai, up.ID, 1, strings.NewReader("hello")); err != nil {
		t.Fatal(err)
	}
	setLock(t, svc, folder, true)
	missing := domain.NewID()
	sameAnswer(t, "send a part", up.ID, missing, func(id uuid.UUID) error {
		return svc.PutUploadPart(ai, id, 1, strings.NewReader("hallo"))
	})
	sameAnswer(t, "finish", up.ID, missing, func(id uuid.UUID) error {
		_, _, err := svc.FinishUpload(ai, id)
		return err
	})
	sameAnswer(t, "abort", up.ID, missing, func(id uuid.UUID) error { return svc.AbortUpload(ai, id) })
	sameAnswer(t, "start another", folder, missing, func(id uuid.UUID) error {
		_, err := svc.StartUpload(ai, "b.txt", "text/plain", 5, &id)
		return err
	})
	if n := scan[int](t, svc, `SELECT count(*) FROM entities WHERE parent_id = ?`, folder.String()); n != 0 {
		t.Fatalf("%d files landed in the locked folder", n)
	}
	e, _, err := svc.FinishUpload(userCtx("owner"), up.ID)
	if err != nil {
		t.Fatalf("the owner can't finish it: %v", err)
	}
	if got := fileBytes(t, svc, e.ID); got != "hello" {
		t.Fatalf("the finished file holds %q", got)
	}
}

func TestFileLinksLastAsLongAsTheAccessThatMadeThem(t *testing.T) {
	o, cookies := newOwnerServerWith(t, func(cfg *config.Config, url string) { cfg.PublicURL = url })
	owner := userCtx("dev")
	doc, _, err := o.svc.CreateFileFromContent(owner, service.CreateFileInput{Name: "a.txt", Content: "words"})
	if err != nil {
		t.Fatal(err)
	}
	status := func(method, url, body string) int {
		t.Helper()
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	up, err := o.svc.FileUploadLink(owner, nil, "mine.txt")
	if err != nil {
		t.Fatal(err)
	}
	if code := status(http.MethodPut, up.URL, "from my phone"); code != http.StatusOK {
		t.Errorf("the owner's own upload link: %d", code)
	}

	p, err := o.svc.AuthenticateBearer(context.Background(), o.token(cookies, "write"))
	if err != nil {
		t.Fatal(err)
	}
	ai := domain.WithPrincipal(context.Background(), p)
	run(t, o.svc, `UPDATE api_tokens SET expires_at = ? WHERE id = ?`, time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano), p.Actor.ID)
	down, err := o.svc.FileDownloadLink(ai, doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(down.ExpiresAt); left > time.Minute {
		t.Errorf("a link made by access that ends in a minute says it lasts %s", left)
	}
	up, err = o.svc.FileUploadLink(ai, nil, "late.txt")
	if err != nil {
		t.Fatal(err)
	}
	run(t, o.svc, `UPDATE api_tokens SET expires_at = '2026-01-01T00:00:00Z' WHERE id = ?`, p.Actor.ID)
	if code := status(http.MethodGet, down.URL, ""); code != http.StatusGone {
		t.Errorf("a download link outlived the access that made it: %d", code)
	}
	if code := status(http.MethodPut, up.URL, "late"); code != http.StatusGone {
		t.Errorf("an upload link outlived the access that made it: %d", code)
	}
}

func TestAddingALockedTitleLooksLikeAddingANewOne(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>On bees</title></head><body><article><p>` + strings.Repeat("Bees are busy. ", 60) + `</p></article></body></html>`))
	}))
	defer page.Close()
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	mine, _, err := svc.AddCatalogTitle(owner, "article", page.URL+"/bees", "")
	if err != nil {
		t.Fatal(err)
	}
	setLock(t, svc, mine.ID, true)
	for _, want := range []string{service.TitleAdded, service.TitleExisting} {
		theirs, outcome, err := svc.AddCatalogTitle(ai, "article", page.URL+"/bees", "")
		if err != nil || outcome != want || theirs.ID == mine.ID {
			t.Fatalf("got %+v, %q, %v; want %q", theirs, outcome, err, want)
		}
	}
	if e, outcome, err := svc.AddCatalogTitle(owner, "article", page.URL+"/bees", ""); err != nil || outcome != service.TitleExisting || e.ID != mine.ID {
		t.Fatalf("the owner's locked article is no longer known by its address: %q %v", outcome, err)
	}
	for who, ctx := range map[string]context.Context{"the owner": owner, "an AI": ai} {
		found, err := svc.Search(ctx, page.URL+"/bees?utm_source=mail#top", nil, "", 10)
		if err != nil || len(found) == 0 || (found[0].ID == mine.ID) != (who == "the owner") {
			t.Errorf("%s looks for the article by its address and finds %+v, %v", who, found, err)
		}
	}
}

func TestATrackIsHiddenWithItsFileAndNeverNamesALockedArtist(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	artist := add(t, svc, service.CreateEntityInput{Type: "artist", Title: "Band", Locked: true})
	song := insert(t, svc, &domain.Entity{Type: "track", Title: "Open song", Properties: map[string]any{"artist": artist.String(), "year": 1999.0}})
	e, err := svc.GetEntity(ai, song)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Properties["artist"]; ok || e.Properties["year"] != 1999.0 {
		t.Errorf("an AI reads the track as %v", e.Properties)
	}
	if _, err := svc.UpdateEntity(ai, song, service.UpdateEntityInput{Properties: map[string]any{"year": 2000}}); err != nil {
		t.Fatal(err)
	}
	edit := lastActivity(t, svc, owner, &song).ID
	if e, err := svc.GetEntity(owner, song); err != nil || e.Properties["artist"] != artist.String() || e.Properties["year"] != 2000.0 {
		t.Errorf("after the AI changed the year the owner's track is %v (%v)", e.Properties, err)
	}
	if err := svc.UndoActivity(owner, edit); err != nil {
		t.Fatal(err)
	}
	if e, err := svc.GetEntity(owner, song); err != nil || e.Properties["artist"] != artist.String() || e.Properties["year"] != 1999.0 {
		t.Errorf("after undoing it the owner's track is %v (%v)", e.Properties, err)
	}

	vault := add(t, svc, service.CreateEntityInput{Type: "file_folder", Title: "Vault", Locked: true})
	file, _, err := svc.UploadFile(owner, "demo.txt", "text/plain", strings.NewReader("demo"), 4, &vault)
	if err != nil {
		t.Fatal(err)
	}
	demo := insert(t, svc, &domain.Entity{Type: "track", Title: "Unreleased demo", Properties: map[string]any{"file": file.ID.String()}})
	if _, err := svc.GetEntity(ai, demo); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an AI reads the track of a locked file: %v", err)
	}
	if hits, err := svc.Search(ai, "unreleased", nil, "", 10); err != nil || len(hits) != 0 {
		t.Errorf("an AI finds the track of a locked file: %v %v", hits, err)
	}
}

func TestRestoringOutOfALockedFolderKeepsAnItemLocked(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	vault := add(t, svc, service.CreateEntityInput{Type: "folder", Title: "Vault", Locked: true})
	note := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Diary", ParentID: &vault})
	if _, err := svc.DeleteEntity(owner, vault); err != nil {
		t.Fatal(err)
	}
	e, err := svc.RestoreEntity(owner, note)
	if err != nil || e.ParentID != nil {
		t.Fatalf("restore: %+v %v", e, err)
	}
	if _, err := svc.GetEntity(ai, note); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("restoring it alone opened a locked note to AI clients: %v", err)
	}
}

func TestUndoByAnAIKeepsTheLockedArtistItNeverSaw(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	locked := add(t, svc, service.CreateEntityInput{Type: "artist", Title: "Band", Locked: true})
	open := add(t, svc, service.CreateEntityInput{Type: "artist", Title: "Other band"})
	song := insert(t, svc, &domain.Entity{Type: "track", Title: "Song", Properties: map[string]any{"artist": locked.String()}})
	if _, err := svc.UpdateEntity(ai, song, service.UpdateEntityInput{Properties: map[string]any{"artist": open.String()}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ai, lastActivity(t, svc, owner, &song).ID); err != nil {
		t.Fatal(err)
	}
	if e, err := svc.GetEntity(owner, song); err != nil || e.Properties["artist"] != locked.String() {
		t.Fatalf("after the AI undid its own change the owner's track is %v (%v)", e.Properties, err)
	}
	if e, err := svc.GetEntity(ai, song); err != nil || e.Properties["artist"] != nil {
		t.Fatalf("the AI reads the locked artist: %v (%v)", e.Properties, err)
	}
}

func TestMusicAnAIUploadsNeverMeetsALockedArtist(t *testing.T) {
	testtools.Need(t, "ffmpeg", "ffprobe")
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	if err := svc.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	music := uuid.MustParse(scan[string](t, svc, `SELECT id FROM entities WHERE json_extract(metadata, '$.builtin') = 'music'`))
	add(t, svc, service.CreateEntityInput{Type: "artist", Title: "Locked Band", Locked: true})
	insert(t, svc, &domain.Entity{Type: "album", Title: "Locked Album", Locked: true})
	upload := func(ctx context.Context, name, artist, album string) uuid.UUID {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=duration=0.2", "-metadata", "title="+name,
			"-metadata", "artist="+artist, "-metadata", "album="+album, path).CombinedOutput()
		if err != nil {
			t.Fatalf("make %s: %v %s", name, err, out)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, _, err := svc.UploadFile(ctx, name, "audio/mpeg", bytes.NewReader(data), int64(len(data)), &music)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ReadFileText(ctx, f.ID, 0, 1); err != nil {
			t.Fatal(err)
		}
		return uuid.MustParse(scan[string](t, svc, `SELECT id FROM entities WHERE type = 'track' AND json_extract(properties, '$.file') = ?`, f.ID.String()))
	}
	song, err := svc.GetEntity(ai, upload(ai, "one.mp3", "Locked Band", "Locked Album"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"artist", "album"} {
		named, _ := song.Properties[key].(string)
		id, _ := uuid.Parse(named)
		if made, err := svc.GetEntity(ai, id); err != nil || made.Type != domain.Type(key) {
			t.Errorf("a new %s would show on the track, and this one doesn't: %v %v", key, song.Properties, err)
		}
	}
	mine := upload(owner, "two.mp3", "Locked Band", "Locked Album")
	if e, err := svc.GetEntity(owner, mine); err != nil || e.Properties["artist"] == song.Properties["artist"] {
		t.Errorf("the owner's upload left their own locked artist: %v %v", e.Properties, err)
	}
}

func TestPhotosAreEmptyForAnAIWhenTheirFolderIsLocked(t *testing.T) {
	svc, _ := newTestService(t)
	ai := aiCtx("Claude")
	if err := svc.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	photos := uuid.MustParse(scan[string](t, svc, `SELECT id FROM entities WHERE json_extract(metadata, '$.builtin') = 'photos'`))
	png := makeTestPNG(20, 20, true)
	if _, _, err := svc.UploadFile(userCtx("owner"), "a.png", "image/png", bytes.NewReader(png), int64(len(png)), &photos); err != nil {
		t.Fatal(err)
	}
	setLock(t, svc, photos, true)
	page, err := svc.ListPhotos(ai, service.PhotosQuery{})
	if err != nil || page.Total != 0 || len(page.Photos)+len(page.Albums)+len(page.Years) != 0 || page.RootID == photos {
		t.Errorf("photos: %+v %v", page, err)
	}
	if today, err := svc.PhotosOnThisDay(ai, "UTC"); err != nil || len(today) != 0 {
		t.Errorf("on this day: %v %v", today, err)
	}
	if groups, err := svc.ListPhotoDuplicates(ai); err != nil || len(groups) != 0 {
		t.Errorf("duplicates: %v %v", groups, err)
	}
}

type changingToken struct{ token *string }

func (c changingToken) RoundTrip(r *http.Request) (*http.Response, error) {
	return bearer{*c.token}.RoundTrip(r)
}

func TestAnMCPSessionActsAsTheTokenOfEachRequest(t *testing.T) {
	o, cookies := newOwnerServer(t)
	token := o.token(cookies, "write")
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: o.ts.URL + "/mcp", HTTPClient: &http.Client{Transport: changingToken{&token}}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if answer, failed := callTool(t, session, "create_item", map[string]any{"type": "note", "title": "First"}); failed {
		t.Fatalf("a token that may write could not: %s", answer)
	}
	token = o.token(cookies, "read")
	if answer, failed := callTool(t, session, "create_item", map[string]any{"type": "note", "title": "Second"}); !failed {
		t.Fatalf("a read-only token wrote in a session that another token opened: %s", answer)
	}
	if answer, failed := callTool(t, session, "search", map[string]any{"query": "First"}); failed || !strings.Contains(answer, "First") {
		t.Fatalf("a read-only token could not read: %s", answer)
	}
}
