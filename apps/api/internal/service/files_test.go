package service

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/service/access"
)

func TestFileNamesOfAnyLengthAreKept(t *testing.T) {
	for name, want := range map[string]string{
		"notes.txt":                          "notes.txt",
		"a." + strings.Repeat("x", 300):      "a." + strings.Repeat("x", 198),
		strings.Repeat("я", 150) + ".tar.gz": strings.Repeat("я", 98) + ".gz",
		"b." + strings.Repeat("x", 100):      "b." + strings.Repeat("x", 100),
		"bad\xff.txt":                        "bad\uFFFD.txt",
	} {
		if got := cleanFileName(name); got != want {
			t.Errorf("%q became %q, want %q", name, got, want)
		}
	}
	l := newLibrary(t)
	for _, ext := range []string{".txt", ".", "." + strings.Repeat("x", 100), "." + strings.Repeat("x", 300)} {
		e := l.upload("a"+ext, []byte(ext))
		if keys := blobKeys(*e); len(keys) != 1 {
			t.Errorf("the content of a file ending in %d letters is stored as %v, which exports and deletions skip", len(ext), e.Metadata["key"])
		}
	}
}

func TestOnlyWholePartsCount(t *testing.T) {
	l := newLibrary(t)
	const last = 10
	up, err := l.StartUpload(owner, "film.bin", "", DefaultChunkSize+last, nil)
	l.ok(err)
	endless := &countingReader{r: neverEnding('x')}
	for name, c := range map[string]struct {
		part int
		body io.Reader
	}{
		"part 0":          {0, strings.NewReader("")},
		"part -1":         {-1, strings.NewReader("")},
		"part 3 of 2":     {3, strings.NewReader("")},
		"a part cut off":  {2, strings.NewReader("short")},
		"a part too long": {2, strings.NewReader("eleven char")},
		"an endless part": {1, endless},
	} {
		if err := l.PutUploadPart(owner, up.ID, c.part, c.body); domain.ReasonOf(err) != domain.BadInput {
			t.Errorf("%s: %v", name, err)
		}
	}
	if endless.n > DefaultChunkSize+1<<20 {
		t.Errorf("read %d bytes of an endless part", endless.n)
	}
	if parts := l.one(`SELECT parts_json FROM uploads`); parts != "{}" {
		t.Errorf("these parts count: %s", parts)
	}
}

type neverEnding byte

func (b neverEnding) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(b)
	}
	return len(p), nil
}

func (l *testLibrary) sent(name, text string) uuid.UUID {
	l.t.Helper()
	up, err := l.StartUpload(owner, name, "", int64(len(text)), nil)
	l.ok(err)
	l.ok(l.PutUploadPart(owner, up.ID, 1, strings.NewReader(text)))
	return up.ID
}

func TestAnUploadSurvivesAFailureWhileItFinishes(t *testing.T) {
	l := newLibrary(t)
	id := l.sent("report.txt", "ten pages")
	allow := l.refuse("activity")
	if _, _, err := l.FinishUpload(owner, id); err == nil {
		t.Fatal("the file was recorded without its activity")
	}
	allow()
	l.ok(l.RunMaintenance(context.Background(), time.Now()))
	e, _, err := l.FinishUpload(owner, id)
	if err != nil {
		t.Fatalf("the upload can't be finished again: %v", err)
	}
	again, dup, err := l.FinishUpload(owner, id)
	if err != nil || again.ID != e.ID || dup {
		t.Fatalf("asking again, because the first answer got lost: %v %v %v", again, dup, err)
	}
	if err := l.PutUploadPart(owner, id, 1, strings.NewReader("ten pages")); domain.ReasonOf(err) != domain.BadInput {
		t.Fatalf("a part arrived after the end: %v", err)
	}
	l.ok(l.AbortUpload(owner, id))
	page, err := l.ReadFileText(owner, e.ID, 0, 0)
	if err != nil || page.Text != "ten pages" {
		t.Fatalf("the file holds %+v %v", page, err)
	}

	same := l.sent("copy.txt", "ten pages")
	for range 2 {
		if found, dup, err := l.FinishUpload(owner, same); err != nil || !dup || found.ID != e.ID {
			t.Fatalf("the same content sent again: %v %v %v", found, dup, err)
		}
	}
	if keys := l.blobKeys(); keys != e.Metadata["key"] {
		t.Fatalf("stored: %s, want only the file's own content", keys)
	}
	l.ok(l.RunMaintenance(context.Background(), after(2*uploadLives)))
	if left := l.one(`SELECT count(*) FROM uploads`); left != "0" {
		t.Fatalf("%s uploads are still listed after they expired", left)
	}
	if unfinished, err := l.blobs.Unfinished(owner); err != nil || len(unfinished) != 0 {
		t.Fatalf("parts left behind: %v %v", unfinished, err)
	}
}

func TestFinishingTwiceAtOnceMakesOneFile(t *testing.T) {
	l := newLibrary(t)
	id := l.sent("report.txt", "ten pages")
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if e, dup, err := l.FinishUpload(owner, id); err != nil || dup || e.ID != id {
				t.Errorf("finish: %v %v %v", e, dup, err)
			}
		})
	}
	all.Wait()
	if n := l.one(`SELECT count(*) FROM entities WHERE type = 'file'`); n != "1" {
		t.Fatalf("%s files", n)
	}
	if page, err := l.ReadFileText(owner, id, 0, 0); err != nil || page.Text != "ten pages" {
		t.Fatalf("the file holds %+v %v", page, err)
	}
}

func TestARefusedFileLeavesNothingBehind(t *testing.T) {
	l := newLibrary(t)
	allow := l.refuse("activity")
	if _, _, err := l.UploadFile(owner, "a.txt", "", strings.NewReader("a"), 1, nil); err == nil {
		t.Fatal("the file was recorded without its activity")
	}
	allow()
	kept := l.upload("b.txt", []byte("b"))
	if _, dup, err := l.UploadFile(owner, "c.txt", "", strings.NewReader("b"), 1, nil); err != nil || !dup {
		t.Fatalf("the same content sent again: %v %v", dup, err)
	}
	allow = l.refuse("activity")
	if _, err := l.EditText(owner, kept.ID, FileEditInput{Mode: "append", NewText: "more"}); err == nil {
		t.Fatal("the edit was recorded without its activity")
	}
	allow()
	if keys := l.blobKeys(); keys != kept.Metadata["key"] {
		t.Fatalf("stored: %s, want only %v", keys, kept.Metadata["key"])
	}
}

func TestCleanupDeletesOnlyWhatNothingNeeds(t *testing.T) {
	l := newLibrary(t)
	put := func(key string) string {
		l.ok(l.blobs.Put(owner, key, []byte(key), ""))
		return key
	}
	note := l.upload("a.txt", []byte("first"))
	_, err := l.EditText(owner, note.ID, FileEditInput{Mode: "append", NewText: "second"})
	l.ok(err)
	trashed := l.upload("b.txt", []byte("trashed"))
	l.ok(l.DeleteEntity(owner, trashed.ID))
	sending := l.sent("c.txt", "sending")
	l.ok(l.blobs.Put(owner, l.one(`SELECT key FROM uploads WHERE id = ?`, sending.String()), []byte("sending"), ""))
	poster, oldPoster := strings.Repeat("ab", 20)+"-s.jpg", strings.Repeat("cd", 20)+"-l.jpg"
	book := l.item("book", "Mort", nil)
	l.sql(`UPDATE entities SET metadata = json_object('poster', json_object('s', ?)) WHERE id = ?`, put(poster), book.ID.String())
	l.sql(`UPDATE activity SET changes_json = json_set(changes_json, '$.metadata_before', json_object('poster', json_object('l', ?))) WHERE entity_id = ?`, put(oldPoster), book.ID.String())
	put("not ours.txt")
	wanted := l.blobKeys()

	put("files/" + uuid.NewString() + "/original.tmp")
	put(strings.Repeat("ef", 20) + "-s.jpg")
	put("files/" + note.ID.String() + "/thumb-01020304.jpg")
	everything := l.blobKeys()

	l.ok(l.blobs.sweep(context.Background(), time.Now()))
	l.ok(l.blobs.sweep(context.Background(), after(strayRetention-time.Hour)))
	if got := l.blobKeys(); got != everything {
		t.Fatalf("deleted before a month was over: %s of %s", got, everything)
	}
	l.ok(l.blobs.sweep(context.Background(), after(strayRetention+time.Hour)))
	if got := l.blobKeys(); got != wanted {
		t.Fatalf("after a month there is\n%s\nwant\n%s", got, wanted)
	}
	if e, _, err := l.FinishUpload(owner, sending); err != nil || e.Title != "c.txt" {
		t.Fatalf("the upload in progress: %v %v", e, err)
	}
}

func TestPurgingAFileDeletesItsContentAndVersions(t *testing.T) {
	l := newLibrary(t)
	e := l.upload("a.txt", []byte("first"))
	_, err := l.EditText(owner, e.ID, FileEditInput{Mode: "append", NewText: "second"})
	l.ok(err)
	l.ok(l.DeleteEntity(owner, e.ID))
	l.ok(l.RunMaintenance(context.Background(), after(TrashRetention+time.Hour)))
	if keys := l.blobKeys(); keys != "" {
		t.Fatalf("left behind: %s", keys)
	}
}

func TestReadingAFileIsTriedAgainAfterAPassingProblem(t *testing.T) {
	l := newLibrary(t)
	store := &troubledStore{Store: l.blobs.Store, trouble: "thumb"}
	l.blobs.Store = store
	photo := l.upload("beach.png", picture(t, 40, 30))
	pass := func() map[string]any {
		t.Helper()
		_, err := l.readNewFiles(context.Background())
		l.ok(err)
		return l.get(photo.ID).Metadata
	}
	waitOver := func() {
		l.sql(`UPDATE entities SET metadata = json_set(metadata, '$.index_after', ?) WHERE id = ?`, domain.Timestamp(time.Now()), photo.ID.String())
	}
	if md := pass(); md["indexed"] != nil || intMeta(md["index_tries"]) != 1 {
		t.Fatalf("after one failure: %v", md)
	}
	if md := pass(); intMeta(md["index_tries"]) != 1 {
		t.Fatalf("tried again at once: %v", md)
	}
	waitOver()
	store.trouble = ""
	if md := pass(); md["indexed"] != true || md["thumb"] == nil || md["index_tries"] != nil || md["width"] != 40.0 {
		t.Fatalf("once the storage is back: %v", md)
	}

	store.trouble = "thumb"
	photo = l.upload("hill.png", picture(t, 41, 30))
	var md map[string]any
	for range len(readAgainAfter) + 1 {
		md = pass()
		waitOver()
	}
	if md["indexed"] != true || md["index_failed"] != true {
		t.Fatalf("after %d failures: %v", len(readAgainAfter)+1, md)
	}

	photo = l.upload("broken.png", []byte("not a picture"))
	if md := pass(); md["indexed"] != true || md["index_failed"] != true || md["index_tries"] != nil {
		t.Fatalf("a file that can't be read: %v", md)
	}
}

func TestReadingAFileNeverBringsBackContentThatWasReplaced(t *testing.T) {
	l := newLibrary(t)
	photo := l.upload("beach.png", picture(t, 40, 30))
	before := l.get(photo.ID)
	found, err := l.analyze(owner, before)
	l.ok(err)
	if _, err := l.RotatePhoto(owner, photo.ID, 90); err != nil {
		t.Fatal(err)
	}
	rotated := l.get(photo.ID)
	if err := l.saveReading(owner, before, found, nil); err == nil {
		t.Fatal("what was read from the old content was saved over the new")
	}
	if now := l.get(photo.ID); now.Metadata["key"] != rotated.Metadata["key"] || now.Metadata["width"] != 30.0 {
		t.Fatalf("the photo is now %v", now.Metadata)
	}
	for _, field := range []string{"content", "thumb"} {
		blob, err := l.FileVariant(owner, photo.ID, field)
		if err != nil {
			t.Fatalf("its %s: %v", field, err)
		}
		blob.Body.Close()
	}
	if keys := l.blobKeys(); strings.Count(keys, " ") != 2 {
		t.Fatalf("stored: %s, want the uploaded picture, the turned one and its thumbnail", keys)
	}
}

func TestARotationThatFailsChangesNothing(t *testing.T) {
	for _, trouble := range []string{"original-", "thumb-", "activity"} {
		l := newLibrary(t)
		photo := l.read(l.upload("beach.png", picture(t, 40, 30)).ID)
		before, stored := picturesOf(photo), l.blobKeys()
		allow := func() {}
		if trouble == "activity" {
			allow = l.refuse(trouble)
		} else {
			l.blobs.Store = &troubledStore{Store: l.blobs.Store, trouble: trouble}
		}
		if _, err := l.RotatePhoto(owner, photo.ID, 90); err == nil {
			t.Fatalf("%s: the rotation worked", trouble)
		}
		allow()
		if after, now := picturesOf(l.get(photo.ID)), l.blobKeys(); after != before || now != stored {
			t.Fatalf("%s: the photo was %s with %s, and is %s with %s", trouble, before, stored, after, now)
		}
	}
}

func picturesOf(e *domain.Entity) string {
	return metaString(e.Metadata, "key") + " " + metaString(e.Metadata, "thumb")
}

func TestARotationChangesTheVersionAndCanBeUndone(t *testing.T) {
	l := newLibrary(t)
	photo := l.upload("beach.png", picture(t, 40, 30))
	l.sql(`UPDATE entities SET metadata = json_set(metadata, '$.taken_at', '2020-05-01T10:00:00.000000000Z') WHERE id = ?`, photo.ID.String())
	item, err := l.RotatePhoto(owner, photo.ID, 90)
	l.ok(err)
	turned := l.get(photo.ID)
	if turned.Version != photo.Version+1 || item.Width != 30 || !item.Thumb || item.TakenAt != "2020-05-01T10:00:00.000000000Z" {
		t.Fatalf("rotated: %+v at version %d", item, turned.Version)
	}
	again, err := l.RotatePhoto(owner, photo.ID, 90)
	l.ok(err)
	if again.Version == item.Version {
		t.Fatal("the picture changed and its version didn't")
	}
	l.ok(l.UndoActivity(owner, l.last(photo.ID).ID))
	back := l.get(photo.ID)
	if back.Metadata["width"] != 30.0 || back.Metadata["height"] != 40.0 {
		t.Fatalf("undone: %v", back.Metadata)
	}
}

func TestAlikePhotosAreFoundWithoutReadingThem(t *testing.T) {
	l := newLibrary(t)
	for i, looks := range []string{"00ff00ff00ff00ff", "00ff00ff00ff00e0", "00ff00ff00ff0e00", "aaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaa", "123456789abcdef0", ""} {
		e := l.upload("p.png", picture(t, 50+i, 30))
		l.sql(`UPDATE entities SET metadata = json_set(metadata, '$.dhash', ?) WHERE id = ?`, looks, e.ID.String())
	}
	l.blobs.Store = nil
	groups, err := l.ListPhotoDuplicates(owner)
	l.ok(err)
	var sizes []string
	for _, g := range groups {
		for _, p := range g.Photos {
			sizes = append(sizes, l.one(`SELECT json_extract(metadata, '$.dhash') FROM entities WHERE id = ?`, p.ID.String()))
		}
		sizes = append(sizes, g.Reason)
	}
	want := "aaaaaaaaaaaaaaaa aaaaaaaaaaaaaaaa similar 00ff00ff00ff00ff 00ff00ff00ff00e0 similar"
	if got := strings.Join(sizes, " "); got != want {
		t.Fatalf("groups: %s\nwant    %s", got, want)
	}
}

func TestDeletingDuringAnExportTakesNothingFromIt(t *testing.T) {
	l := newLibrary(t)
	kept := l.upload("a.txt", []byte("the first words"))
	var export bytes.Buffer
	disturbed := false
	l.ok(l.ExportZip(owner, writerFunc(func(p []byte) (int, error) {
		if !disturbed {
			disturbed = true
			l.ok(l.DeleteEntity(owner, kept.ID))
			l.ok(l.purgeTrash(context.Background(), after(time.Hour)))
			l.item("note", "Written during the export", nil)
		}
		return export.Write(p)
	})))
	other := newLibrary(t)
	res, err := other.ImportZip(owner, bytes.NewReader(export.Bytes()))
	l.ok(err)
	if res.Imported != 3 || len(res.LeftOut) != 0 {
		t.Fatalf("imported %+v, want the file and the two built-in folders", res)
	}
	if page, err := other.ReadFileText(owner, kept.ID, 0, 0); err != nil || page.Text != "the first words" {
		t.Fatalf("the exported file holds %+v %v", page, err)
	}
	if keys := l.blobKeys(); keys != "" {
		t.Fatalf("still stored after the export: %s", keys)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestAFolderShowsItsOwnPicturesThenTheOnesBelow(t *testing.T) {
	l := newLibrary(t)
	trips := l.item("file_folder", "Trips", nil)
	porto, err := l.CreateEntity(owner, CreateEntityInput{Type: "file_folder", Title: "Porto", ParentID: &trips.ID})
	l.ok(err)
	put := func(name string, data []byte, folder uuid.UUID) *domain.Entity {
		e, _, err := l.UploadFile(owner, name, "", bytes.NewReader(data), int64(len(data)), &folder)
		l.ok(err)
		return l.read(e.ID)
	}
	below := put("bridge.png", picture(t, 40, 30), porto.ID)
	own := put("map.png", picture(t, 60, 30), trips.ID)
	put("tickets.txt", []byte("two seats"), trips.ID)
	found, err := l.FoldersIn(owner, nil)
	l.ok(err)
	at := slices.IndexFunc(found, func(f domain.FolderContents) bool { return f.ID == trips.ID })
	if at < 0 {
		t.Fatalf("Trips isn't among %+v", found)
	}
	if f := found[at]; f.Files != 2 || len(f.Pictures) != 2 || f.Pictures[0].ID != own.ID || f.Pictures[1].ID != below.ID {
		t.Fatalf("Trips shows %+v; want 2 files, then the pictures %s and %s", f, own.ID, below.ID)
	}
}

func TestTurningAPhotoBackGivesTheUploadedOne(t *testing.T) {
	l := newLibrary(t)
	uploaded := picture(t, 40, 30)
	photo := l.read(l.upload("beach.png", uploaded).ID)
	turn := func(degrees int) *domain.Entity {
		t.Helper()
		_, err := l.RotatePhoto(owner, photo.ID, degrees)
		l.ok(err)
		return l.get(photo.ID)
	}
	turn(90)
	turned := turn(180)
	if turned.Metadata["width"] != 30.0 || len(blobKeys(*turned)) != 3 {
		t.Fatalf("turned by 270: %v", turned.Metadata)
	}
	back := turn(90)
	content, _, err := l.blobs.Get(owner, metaString(back.Metadata, "key"))
	l.ok(err)
	defer content.Close()
	data, err := io.ReadAll(content)
	l.ok(err)
	if !bytes.Equal(data, uploaded) || back.Metadata["width"] != 40.0 || back.Metadata["mime"] != photo.Metadata["mime"] || back.Metadata["sha256"] != photo.Metadata["sha256"] {
		t.Fatalf("after a full turn the photo isn't the uploaded one: %v", back.Metadata)
	}
	if keys := l.blobKeys(); len(strings.Fields(keys)) != 2 {
		t.Fatalf("stored: %s, want the uploaded photo and its thumbnail", keys)
	}
}

func TestADeletedFileIsNotRead(t *testing.T) {
	l := newLibrary(t)
	song := l.upload("song.mp3", []byte("a song"))
	l.ok(l.DeleteEntity(owner, song.ID))
	err := l.saveReading(access.AsServer(owner), song, files.Result{Kind: "audio", Thumb: picture(t, 4, 4)}, nil)
	if domain.ReasonOf(err) != domain.Missing || l.blobKeys() != song.Metadata["key"] {
		t.Fatalf("reading a file that was deleted meanwhile: %v, stored %s", err, l.blobKeys())
	}
}
