package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const secret = "zanzibar"

var uuidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

type library struct {
	withSecrets, without string
	releases             string
	names                map[string]string
	groups               map[string][]string
	tokens               map[string]string
	hidden               []string
	cover                string
	session              *http.Cookie
	known                map[string]bool
	builtAt              time.Time
}

type builder struct {
	t      *testing.T
	svc    *service.Service
	owner  context.Context
	ai     context.Context
	lib    *library
	locked []uuid.UUID
}

func (b *builder) ok(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *builder) delete(id uuid.UUID) {
	b.t.Helper()
	_, err := b.svc.DeleteEntity(b.owner, id)
	b.ok(err)
}

func (b *builder) name(name string, id uuid.UUID) uuid.UUID {
	if _, taken := b.lib.names[name]; taken {
		b.t.Fatalf("two things are called %s", name)
	}
	b.lib.names[name] = id.String()
	return id
}

func (b *builder) hide(name string, id uuid.UUID) uuid.UUID {
	b.lib.hidden = append(b.lib.hidden, id.String())
	return b.name(name, id)
}

func (b *builder) lock(id uuid.UUID) uuid.UUID {
	b.locked = append(b.locked, id)
	return id
}

func (b *builder) item(typ domain.Type, title string, parent *uuid.UUID, props map[string]any) uuid.UUID {
	b.t.Helper()
	body := title + " in full"
	in := service.CreateEntityInput{Type: typ, Title: title, ParentID: parent, Properties: props}
	if known, err := domain.LookupType(typ); err == nil && known.HasBody {
		in.Body = &body
	}
	return add(b.t, b.svc, in)
}

func (b *builder) file(name string, data []byte, parent *uuid.UUID) uuid.UUID {
	b.t.Helper()
	e, dup, err := b.svc.UploadFile(b.owner, name, "", bytes.NewReader(data), int64(len(data)), parent)
	b.ok(err)
	if dup {
		b.t.Fatalf("%s holds the same bytes as another file", name)
	}
	return e.ID
}

func (b *builder) change(id uuid.UUID, in service.UpdateEntityInput) {
	b.t.Helper()
	_, err := b.svc.UpdateEntity(b.owner, id, in)
	b.ok(err)
}

func zipOf(t *testing.T, name, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(text))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func webOf(t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/feed" {
			_, _ = w.Write([]byte(feedWith("one", "two")))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		title := "On bees"
		if strings.Contains(r.URL.Path, "hidden") {
			title = "On wasps"
		}
		fmt.Fprintf(w, `<html><head><title>%s</title></head><body><article><p>%s</p></article></body></html>`, title, strings.Repeat(title+" is a long story. ", 60))
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func buildLibrary(t *testing.T) *library {
	t.Helper()
	releases := startReleases(t)
	o, cookies := newOwnerServerWith(t, func(cfg *config.Config, url string) { cfg.PublicURL, cfg.ReleasesURL = url, releases })
	b := &builder{t: t, svc: o.svc, owner: userCtx("dev"), lib: &library{
		releases: releases,
		names:    map[string]string{}, groups: map[string][]string{}, tokens: map[string]string{}, known: map[string]bool{}, cover: strings.Repeat("ab", 20) + "-s.jpg",
	}}
	lib := b.lib
	for _, scope := range []string{"read", "write"} {
		lib.tokens[scope] = o.token(cookies, scope)
	}
	p, err := b.svc.AuthenticateBearer(context.Background(), lib.tokens["write"])
	b.ok(err)
	b.ai = domain.WithPrincipal(context.Background(), p)
	lib.names["web"] = webOf(t)

	b.account(cookies)
	b.notes()
	b.files()
	b.photos()
	b.media()
	b.music()
	b.schedule()
	b.trash()
	b.index()
	for _, id := range b.locked {
		setLock(t, b.svc, id, true)
	}
	b.afterLocking()
	b.finish()
	return lib
}

func (b *builder) account(cookies []*http.Cookie) {
	p, err := b.svc.AuthenticateSession(context.Background(), cookies[0].Value)
	b.ok(err)
	b.lib.session = cookies[0]
	b.lib.names["session"] = p.SessionID.String()
	b.lib.names["api_token"] = scan[string](b.t, b.svc, `SELECT id FROM api_tokens LIMIT 1`)
	b.ok(b.svc.RegisterPushDevice(domain.WithPrincipal(context.Background(), p), "phone", "Phone"))
	client, err := b.svc.RegisterOAuthClient(context.Background(), "Other app", []string{"https://example.com/back"})
	b.ok(err)
	_, err = b.svc.AuthorizeOAuth(b.owner, client.ID, client.RedirectURIs[0], "write", "challenge")
	b.ok(err)
	b.lib.names["grant"] = scan[string](b.t, b.svc, `SELECT id FROM oauth_grants`)
}

func (b *builder) notes() {
	locked := true
	diary := b.hide("diary", add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: "Zanzibar diary", Locked: locked, Properties: map[string]any{"pinned": true}}))
	journal := b.hide("journal", b.lock(b.item("folder", "Zanzibar journal", nil, nil)))
	drafts := b.hide("drafts", b.item("folder", "Zanzibar drafts", &journal, nil))
	b.hide("entry", b.item("note", "Zanzibar entry", &drafts, map[string]any{"pinned": true}))

	trips := b.name("trips", b.item("folder", "Trips", nil, nil))
	b.hide("visa", b.lock(b.item("note", "Zanzibar visa", &trips, nil)))
	packing := b.name("packing", b.item("note", "Packing list", &trips, map[string]any{"pinned": true}))
	b.name("empty", b.item("folder", "Someday", nil, nil))
	b.name("budget", b.item("note", "Budget", nil, nil))

	body := "See [the list](arza:" + packing.String() + ") for zanzibar"
	b.change(diary, service.UpdateEntityInput{Body: &body})
	body = "Bring what [the budget](arza:" + b.lib.names["budget"] + ") allows"
	b.change(packing, service.UpdateEntityInput{Body: &body})

	moved := b.name("moved", b.item("note", "Moved out", &journal, nil))
	b.change(moved, service.UpdateEntityInput{ClearParent: true})
}

func (b *builder) files() {
	papers := b.name("papers", b.item("file_folder", "Papers", nil, nil))
	vault := b.hide("vault", b.lock(b.item("file_folder", "Zanzibar vault", nil, nil)))
	inner := b.hide("inner", b.item("file_folder", "Zanzibar inner", &vault, nil))
	b.name("inbox", b.item("file_folder", "Inbox", nil, nil))

	pdf := func(text string) []byte { return buildMinimalPDF([]string{text, text + " again"}) }
	b.name("map", b.file("map.txt", []byte("a map of the town\nwith streets\n"), &papers))
	b.name("table", b.file("table.csv", []byte("name,age\nAda,36\n"), &papers))
	b.name("pdf", b.file("report.pdf", pdf("quarterly report"), &papers))
	b.name("zip", b.file("bundle.zip", zipOf(b.t, "readme.txt", "read me"), &papers))
	b.name("sound", b.file("sound.wav", buildTestWAV(0.3), &papers))
	b.name("picture", b.file("picture.png", makeTestPNG(48, 24, true), &papers))

	b.hide("passport", b.lock(b.file("Zanzibar passport.txt", []byte("the zanzibar passport number\n"), &papers)))
	b.hide("keys", b.file("Zanzibar keys.txt", []byte("the zanzibar keys\n"), &inner))
	b.hide("ledger", b.file("Zanzibar ledger.csv", []byte("name,sum\nzanzibar,9\n"), &vault))
	b.hide("deed", b.file("Zanzibar deed.pdf", pdf("zanzibar deed"), &vault))
	b.hide("archive", b.file("Zanzibar archive.zip", zipOf(b.t, "zanzibar.txt", "zanzibar"), &vault))
	b.hide("tape", b.file("Zanzibar tape.wav", buildTestWAV(0.4), &vault))
	b.hide("scan", b.file("Zanzibar scan.png", makeTestPNG(50, 25, true), &vault))
	b.hide("svg", b.file("Zanzibar plan.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>zanzibar</text></svg>`), &vault))
}

func (b *builder) photos() {
	root := uuid.MustParse(scan[string](b.t, b.svc, `SELECT id FROM entities WHERE json_extract(metadata, '$.builtin') = 'photos'`))
	b.name("photos_root", root)
	beach := b.name("beach", b.item("file_folder", "Beach", &root, nil))
	album := b.hide("album", b.lock(b.item("file_folder", "Zanzibar album", &root, nil)))
	png := makeTestPNG(64, 32, true)
	b.name("wave", b.file("wave.png", png, &beach))
	b.name("wave_again", b.file("wave again.png", append(slices.Clone(png), 0), &root))
	b.hide("sunset", b.lock(b.file("Zanzibar sunset.png", append(slices.Clone(png), 0, 0), &beach)))
	b.hide("harbour", b.file("Zanzibar harbour.png", append(slices.Clone(png), 0, 0, 0), &album))
	b.change(uuid.MustParse(b.lib.names["sunset"]), service.UpdateEntityInput{Properties: map[string]any{"favourite": true}})
	b.change(uuid.MustParse(b.lib.names["wave"]), service.UpdateEntityInput{Properties: map[string]any{"favourite": true}})
}

func (b *builder) media() {
	want := map[string]any{"status": "want"}
	watching := map[string]any{"status": "in_progress"}
	movie := func(title string, props map[string]any) uuid.UUID { return b.item("movie", title, nil, props) }
	first := b.name("alien", movie("Alien", map[string]any{"status": "done"}))
	second := b.hide("aliens", b.lock(movie("Zanzibar II", want)))
	third := b.name("alien3", movie("Alien 3", want))
	fourth := b.hide("alien4", b.lock(movie("Zanzibar IV", want)))
	fifth := b.name("covenant", movie("Covenant", want))
	b.name("dune", movie("Dune", want))
	b.hide("film", b.lock(movie("Zanzibar film", watching)))
	b.hide("solaris", b.lock(movie("Solaris", want)))

	saga := b.name("saga", b.item("series", "Alien saga", nil, map[string]any{"kind": "movie"}))
	entries := func(ids ...uuid.UUID) (out []service.SeriesEntry) {
		for i, id := range ids {
			out = append(out, service.SeriesEntry{ID: id, Label: fmt.Sprintf("Part %d", i+1)})
		}
		out[1].Label = "Zanzibar part"
		return out
	}
	_, err := b.svc.SetSeriesItems(b.owner, saga, entries(first, second, third, fifth))
	b.ok(err)
	_, err = b.svc.SetSeriesItems(b.owner, saga, entries(first, second, third, fifth, fourth))
	b.ok(err)
	b.lib.names["saga_change"] = lastActivity(b.t, b.svc, b.owner, &saga).ID.String()
	quiet := b.hide("quiet_saga", b.lock(b.item("series", "Zanzibar saga", nil, map[string]any{"kind": "movie"})))
	_, err = b.svc.SetSeriesItems(b.owner, quiet, []service.SeriesEntry{{ID: first, Label: "Zanzibar 1"}, {ID: third}})
	b.ok(err)
	b.hide("lonely_saga", b.lock(b.item("series", "Zanzibar shelf", nil, map[string]any{"kind": "game"})))

	show := b.name("show", b.item("show", "Severance", nil, watching))
	episode := func(title string, show uuid.UUID, number int, done bool) uuid.UUID {
		return b.item("episode", title, &show, map[string]any{"season": 1, "number": number, "done": done})
	}
	b.name("hell", episode("Good News About Hell", show, 1, true))
	b.hide("loop", b.lock(episode("Zanzibar loop", show, 2, false)))
	b.name("perpetuity", episode("In Perpetuity", show, 3, false))
	drama := b.hide("drama", b.lock(b.item("show", "Zanzibar drama", nil, watching)))
	b.hide("pilot", episode("Zanzibar pilot", drama, 1, false))

	podcast := b.name("podcast", insert(b.t, b.svc, &domain.Entity{Type: "podcast", Title: "Bees weekly", Properties: watching, Metadata: map[string]any{"feed_url": b.lib.names["web"] + "/feed"}}))
	b.name("cast_one", episode("Waggle", podcast, 1, false))
	quietcast := b.hide("quietcast", b.lock(insert(b.t, b.svc, &domain.Entity{Type: "podcast", Title: "Zanzibar weekly", Properties: watching, Metadata: map[string]any{"feed_url": b.lib.names["web"] + "/feed"}})))
	b.hide("quietcast_one", episode("Zanzibar waggle", quietcast, 1, false))

	book := b.name("book", b.item("book", "Mort", nil, want))
	quietBook := b.hide("quiet_book", b.lock(b.item("book", "Zanzibar novel", nil, watching)))
	id := func(name string) uuid.UUID { return uuid.MustParse(b.lib.names[name]) }
	for _, l := range []struct {
		from, to uuid.UUID
		label    string
	}{
		{id("map"), book, "reading map"},
		{id("map"), quietBook, "zanzibar label"},
		{id("passport"), book, "zanzibar proof"},
		{id("keys"), quietBook, "zanzibar key"},
		{id("diary"), id("packing"), "zanzibar note"},
		{id("packing"), id("diary"), "zanzibar list"},
	} {
		b.ok(b.svc.LinkEntities(b.owner, l.from, l.to, l.label))
	}

	article := func(path string) uuid.UUID {
		e, outcome, err := b.svc.AddCatalogTitle(b.owner, "article", b.lib.names["web"]+path, "")
		b.ok(err)
		if outcome != service.TitleAdded {
			b.t.Fatalf("%s was %s", path, outcome)
		}
		return e.ID
	}
	b.name("article", article("/bees"))
	wasps, title, quote := b.hide("quiet_article", b.lock(article("/hidden"))), "Zanzibar wasps", "> zanzibar wasps are quiet"
	b.change(wasps, service.UpdateEntityInput{Title: &title, Body: &quote})
	cover := b.lib.cover
	run(b.t, b.svc, `UPDATE entities SET metadata = json_set(metadata, '$.poster', json(?)) WHERE id IN (?, ?)`, `{"s":"`+cover+`","l":"`+cover+`"}`, b.lib.names["film"], b.lib.names["aliens"])
}

func (b *builder) music() {
	singer := b.hide("singer", b.lock(b.item("artist", "Zanzibar singer", nil, nil)))
	band := b.name("band", b.item("artist", "The Band", nil, nil))
	record := b.hide("record", b.lock(insert(b.t, b.svc, &domain.Entity{Type: "album", Title: "Zanzibar nights", Properties: map[string]any{"artist": band.String()}})))
	lp := b.name("lp", insert(b.t, b.svc, &domain.Entity{Type: "album", Title: "Big Pink", Properties: map[string]any{"artist": singer.String()}}))
	track := func(title string, artist, album uuid.UUID, file string) uuid.UUID {
		props := map[string]any{"artist": artist.String(), "album": album.String(), "duration": 100.0}
		if file != "" {
			props["file"] = b.lib.names[file]
		}
		return insert(b.t, b.svc, &domain.Entity{Type: "track", Title: title, Properties: props})
	}
	weight := b.name("weight", track("The Weight", band, lp, "sound"))
	fever := b.name("fever", track("Fever", singer, record, ""))
	third := b.name("chest", track("Chest Fever", band, lp, ""))
	song := b.hide("song", b.lock(track("Zanzibar song", singer, record, "")))
	taped := b.hide("taped", track("Zanzibar tape", band, lp, "tape"))

	root := uuid.MustParse(scan[string](b.t, b.svc, `SELECT id FROM entities WHERE json_extract(metadata, '$.builtin') = 'music'`))
	crate := b.name("crate", b.item("file_folder", "Crate", &root, nil))
	sealed := b.hide("sealed", b.lock(b.item("file_folder", "Zanzibar sealed", &root, nil)))
	b.name("take", b.file("take.wav", buildTestWAV(0.5), &root))
	b.name("crated", b.file("crated.wav", buildTestWAV(0.6), &crate))
	b.name("another", b.file("another.wav", buildTestWAV(0.7), &crate))
	b.hide("sealed_take", b.file("Zanzibar sealed take.wav", buildTestWAV(0.8), &sealed))
	b.hide("locked_take", b.lock(b.file("Zanzibar locked take.wav", buildTestWAV(0.9), &root)))
	stage := b.name("stage", track("Stage Fright", band, lp, "take"))
	rag := b.name("rag", track("Rag Mama", singer, record, "crated"))
	flip := b.hide("hidden_song", b.lock(track("Zanzibar flip side", band, lp, "another")))
	encore := b.name("encore", track("Encore", band, record, "another"))
	sealedSong := b.hide("sealed_song", track("Zanzibar encore", band, lp, "sealed_take"))
	lockedSong := b.hide("locked_song", track("Zanzibar demo", band, lp, "locked_take"))
	crateMix := b.name("crate_mix", b.item("playlist", "Crate mix", nil, nil))
	b.ok(b.svc.SetPlaylistTracks(b.owner, crateMix, []uuid.UUID{sealedSong, encore, flip, rag, lockedSong, stage}))
	for _, id := range []uuid.UUID{stage, rag, rag, flip, sealedSong} {
		b.ok(b.svc.RecordListen(b.owner, service.Listen{TrackID: id, Seconds: 100}))
	}

	mix := b.name("mix", b.item("playlist", "Mix", nil, nil))
	b.ok(b.svc.SetPlaylistTracks(b.owner, mix, []uuid.UUID{weight, song, fever}))
	b.ok(b.svc.SetPlaylistTracks(b.owner, mix, []uuid.UUID{weight, song, fever, taped, third}))
	b.lib.names["mix_change"] = lastActivity(b.t, b.svc, b.owner, &mix).ID.String()
	quiet := b.hide("quiet_mix", b.lock(b.item("playlist", "Zanzibar mix", nil, nil)))
	b.ok(b.svc.SetPlaylistTracks(b.owner, quiet, []uuid.UUID{weight, song}))
	for _, id := range append([]uuid.UUID{weight, fever, taped}, slices.Repeat([]uuid.UUID{song}, 25)...) {
		b.ok(b.svc.RecordListen(b.owner, service.Listen{TrackID: id, Seconds: 100}))
	}
	run(b.t, b.svc, `UPDATE entities SET metadata = json_set(metadata, '$.poster', json(?)) WHERE id = ?`, `{"s":"`+b.lib.cover+`","l":"`+b.lib.cover+`"}`, record.String())
}

func (b *builder) schedule() {
	today := time.Now().UTC().Format("2006-01-02")
	due := map[string]any{"due_date": today, "due_time": "09:00", "repeat": "daily"}
	allDay := map[string]any{"all_day": true, "start_date": today, "end_date": today, "repeat": "weekly"}
	task := b.name("dentist", b.item("task", "Dentist", nil, due))
	event := b.name("party", b.item("event", "Party", nil, allDay))
	quietTask := b.hide("quiet_task", b.lock(b.item("task", "Zanzibar appointment", nil, due)))
	quietEvent := b.hide("quiet_event", b.lock(b.item("event", "Zanzibar party", nil, allDay)))
	asServer(b.t, b.svc, func(tx *store.Admin) error {
		for _, n := range []struct {
			id    uuid.UUID
			title string
		}{{task, "Dentist"}, {quietTask, "Zanzibar appointment"}, {event, "Party"}, {quietEvent, "Zanzibar party"}} {
			if _, err := tx.InsertNotification(context.Background(), store.Notification{Notification: domain.Notification{ID: domain.NewID(), CreatedAt: time.Now(), Kind: "reminder", Title: n.title, Body: "Due", EntityID: &n.id}}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *builder) trash() {
	old := b.name("trashed", b.item("note", "Old list", nil, nil))
	b.delete(old)
	quiet := b.hide("trashed_diary", add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: "Zanzibar old diary", Locked: true}))
	b.delete(quiet)

	attic := b.name("attic", b.item("folder", "Attic", nil, nil))
	b.name("attic_note", b.item("note", "Dusty note", &attic, nil))
	b.hide("attic_diary", add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: "Zanzibar attic diary", ParentID: &attic, Locked: true}))
	b.delete(attic)
	b.lib.names["attic_deleted"] = lastActivity(b.t, b.svc, b.owner, &attic).ID.String()

	cellar := b.hide("cellar", add(b.t, b.svc, service.CreateEntityInput{Type: "folder", Title: "Zanzibar cellar", Locked: true}))
	b.hide("cellar_note", b.item("note", "Zanzibar cellar note", &cellar, nil))
	b.delete(cellar)

	mine, err := b.svc.CreateEntity(b.ai, service.CreateEntityInput{Type: "folder", Title: "Made by the AI"})
	b.ok(err)
	b.name("mine", mine.ID)
	b.hide("mine_diary", add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: "Zanzibar guest diary", ParentID: &mine.ID, Locked: true}))
	b.lib.names["mine_created"] = lastActivity(b.t, b.svc, b.owner, &mine.ID).ID.String()

	tail := b.name("shed", b.item("folder", "Shed", nil, nil))
	b.name("shed_note", b.item("note", "Rake", &tail, nil))
	b.delete(tail)
	b.lib.names["shed_deleted"] = lastActivity(b.t, b.svc, b.owner, &tail).ID.String()

	gone := b.lib.names
	gone["purged"] = add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: "Zanzibar purged diary", Locked: true}).String()
	b.lib.hidden = append(b.lib.hidden, gone["purged"])
	b.delete(uuid.MustParse(gone["purged"]))
	asServer(b.t, b.svc, func(tx *store.Admin) error {
		return tx.Purge(context.Background(), []uuid.UUID{uuid.MustParse(gone["purged"])})
	})
}

func (b *builder) index() {
	for _, id := range b.column(`SELECT id FROM entities WHERE type = 'file'`) {
		_, err := b.svc.ReadFileText(b.owner, uuid.MustParse(id), 0, 10)
		b.ok(err)
	}
	if left := scan[int](b.t, b.svc, `SELECT count(*) FROM entities WHERE type = 'file' AND json_extract(metadata, '$.indexed') IS NULL`); left > 0 {
		b.t.Fatalf("%d files weren't indexed", left)
	}
	for name, yearsAgo := range map[string]int{"wave": 1, "sunset": 1, "harbour": 3} {
		run(b.t, b.svc, `UPDATE entities SET metadata = json_set(metadata, '$.taken_at', ?) WHERE id = ?`, domain.Timestamp(time.Now().AddDate(-yearsAgo, 0, 0)), b.lib.names[name])
	}
	_, err := b.svc.ListPhotoDuplicates(b.owner)
	b.ok(err)
}

func (b *builder) afterLocking() {
	title, plain := "Zanzibar plans", "Plans"
	plans := b.name("plans", add(b.t, b.svc, service.CreateEntityInput{Type: "note", Title: title, Locked: true}))
	b.change(plans, service.UpdateEntityInput{Title: &plain})
	setLock(b.t, b.svc, plans, false)

	budget := uuid.MustParse(b.lib.names["budget"])
	better := "Budget for the year"
	_, err := b.svc.UpdateEntity(b.ai, budget, service.UpdateEntityInput{Title: &better})
	b.ok(err)
	b.lib.names["budget_change"] = lastActivity(b.t, b.svc, b.owner, &budget).ID.String()

	inbox := uuid.MustParse(b.lib.names["inbox"])
	drop := b.hide("drop", b.item("file_folder", "Zanzibar drop", nil, nil))
	for name, folder := range map[string]*uuid.UUID{"upload": &inbox, "secret_upload": &drop} {
		up, err := b.svc.StartUpload(b.ai, name+".txt", "text/plain", 5, folder)
		b.ok(err)
		b.ok(b.svc.PutUploadPart(b.ai, up.ID, 1, strings.NewReader(name[:5])))
		b.lib.names[name] = up.ID.String()
	}
	link := func(info *service.FileLinkInfo, err error) string {
		b.ok(err)
		return info.URL[strings.LastIndex(info.URL, "/")+1:]
	}
	memo := b.hide("memo", b.file("Zanzibar memo.txt", []byte("a zanzibar memo\n"), nil))
	b.lib.names["download"] = link(b.svc.FileDownloadLink(b.ai, uuid.MustParse(b.lib.names["map"])))
	b.lib.names["secret_download"] = link(b.svc.FileDownloadLink(b.ai, memo))
	b.lib.names["upload_here"] = link(b.svc.FileUploadLink(b.ai, &inbox, "sent.txt"))
	b.lib.names["secret_upload_here"] = link(b.svc.FileUploadLink(b.ai, &drop, "sent.txt"))
	setLock(b.t, b.svc, drop, true)
	setLock(b.t, b.svc, memo, true)
}

func (b *builder) column(query string, args ...any) []string {
	b.t.Helper()
	return column(b.t, storeOf(b.svc).DB(), query, args...)
}

func column(t *testing.T, d *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := d.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (b *builder) finish() {
	lib, ctx := b.lib, context.Background()
	in := inList(lib.hidden)
	about := `entity_id IN ` + in + ` OR changes_json LIKE '%` + secret + `%' OR json_extract(changes_json, '$.before.parent_id') IN ` + in + ` OR json_extract(changes_json, '$.target') IN ` + in
	lib.groups["hidden"] = lib.hidden
	lib.groups["hidden_activity"] = b.column(`SELECT id FROM activity WHERE ` + about)
	lib.groups["hidden_notification"] = b.column(`SELECT id FROM notifications WHERE entity_id IN ` + in)
	for _, name := range []string{"hidden", "hidden_activity", "hidden_notification"} {
		if len(lib.groups[name]) == 0 {
			b.t.Fatalf("the library has no %s", name)
		}
	}
	lib.groups["hidden_activity"] = slices.DeleteFunc(lib.groups["hidden_activity"], func(id string) bool {
		return id == lib.names["saga_change"] || id == lib.names["mix_change"]
	})

	lib.withSecrets, lib.without = b.t.TempDir(), b.t.TempDir()
	for _, dst := range []string{lib.withSecrets, lib.without} {
		b.ok(os.CopyFS(filepath.Join(dst, "files"), os.DirFS(filepath.Join(b.svc.Config().DataDir, "files"))))
		b.ok(db.Snapshot(ctx, storeOf(b.svc).DB(), filepath.Join(dst, "arza.db")))
	}
	d, err := db.Open(filepath.Join(lib.without, "arza.db"))
	b.ok(err)
	for _, stmt := range []string{
		`DELETE FROM activity WHERE entity_id IN ` + in,
		`DELETE FROM notifications WHERE entity_id IN ` + in,
		`DELETE FROM uploads WHERE folder_id IN ` + in,
		`DELETE FROM entities_fts WHERE entity_id IN ` + in,
		`DELETE FROM entities_trgm WHERE entity_id IN ` + in,
		`DELETE FROM entities WHERE id IN ` + in,
	} {
		_, err := d.Exec(stmt)
		b.ok(err)
	}
	b.ok(d.Close())

	for _, line := range dump(b.t, storeOf(b.svc).DB(), nil) {
		for _, id := range uuidPattern.FindAllString(line, -1) {
			lib.known[id] = true
		}
		for _, hash := range hashPattern.FindAllString(line, -1) {
			lib.known[hash] = true
		}
	}
	for _, key := range b.column(`SELECT COALESCE(NULLIF(json_extract(metadata, '$.thumb'), ''), json_extract(metadata, '$.key')) FROM entities WHERE type = 'file'`) {
		sum := sha256.Sum256([]byte(key))
		lib.known[hex.EncodeToString(sum[:4])] = true
	}
	lib.builtAt = time.Now().UTC()
}

func inList(ids []string) string { return `('` + strings.Join(ids, `','`) + `')` }

func (l *library) serve(t *testing.T, dir string) *ownerServer {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	svc := openTestService(t, dir, func(cfg *config.Config) {
		cfg.PublicURL, cfg.ReleasesURL = "http://"+ts.Listener.Addr().String(), l.releases
	})
	ts.Config.Handler = httpapi.New(svc)
	ts.Start()
	t.Cleanup(ts.Close)
	return &ownerServer{t: t, svc: svc, ts: ts}
}

func (l *library) copyOf(t *testing.T, dir string) *ownerServer {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	return l.serve(t, to)
}
