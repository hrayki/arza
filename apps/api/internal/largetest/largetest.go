package largetest

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Size struct {
	Photos, Files, Notes, Scheduled, Titles, Episodes, Tracks, Listens, Activity int
}

var Full = Size{Photos: 20000, Files: 5000, Notes: 3000, Scheduled: 3000, Titles: 500, Episodes: 10000, Tracks: 5000, Listens: 20000, Activity: 50000}

const day = 24 * time.Hour

var words = strings.Fields(`amber atlas autumn bakery balcony beach bicycle bridge candle canyon castle cedar citrus cloud coast copper coral
	cottage dawn delta desert dinner dune echo ember engine falcon ferry field fjord forest fossil garden glacier granite harbor hazel
	hollow island ivory jasmine jungle kettle lagoon lantern lemon library lighthouse lisbon maple marble market meadow melody meteor
	midnight mirror monsoon mountain museum nectar oasis ocean olive orchard paper pepper piano planet pocket porto prairie quartz
	railway raven river saffron sailor salt shadow signal silver sketch solstice sparrow spice station stone storm studio summer
	sunset temple thunder timber train tunnel valley velvet violet voyage walnut waterfall willow window winter yellow zephyr`)

type filler struct {
	ctx    context.Context
	tx     *store.Admin
	pick   *rand.Rand
	now    time.Time
	all    []uuid.UUID
	notes  []uuid.UUID
	titles map[domain.Type][]uuid.UUID
}

func Fill(ctx context.Context, tx *store.Admin, size Size) error {
	f := &filler{ctx: ctx, tx: tx, pick: rand.New(rand.NewPCG(1, 2)), now: time.Now().UTC().Truncate(time.Second), titles: map[domain.Type][]uuid.UUID{}}
	for _, part := range []func(Size) error{f.photos, f.files, f.writing, f.schedule, f.media, f.music, f.activity} {
		if err := part(size); err != nil {
			return err
		}
	}
	return nil
}

func (f *filler) text(n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(" \n"[f.pick.IntN(12)/11])
		}
		b.WriteString(words[f.pick.IntN(len(words))])
	}
	return b.String()
}

func (f *filler) title() string {
	t := f.text(2 + f.pick.IntN(3))
	return strings.ToUpper(t[:1]) + strings.ReplaceAll(t[1:], "\n", " ")
}

func (f *filler) one(ids []uuid.UUID) uuid.UUID { return ids[f.pick.IntN(len(ids))] }

func (f *filler) ago(most time.Duration) time.Time {
	return f.now.Add(-time.Duration(f.pick.Int64N(int64(most))))
}

func (f *filler) add(e domain.Entity) (uuid.UUID, error) {
	e.ID = domain.NewID()
	if e.CreatedAt.IsZero() {
		e.CreatedAt = f.ago(1500 * day)
	}
	e.UpdatedAt = e.CreatedAt.Add(time.Duration(f.pick.Int64N(int64(f.now.Sub(e.CreatedAt)) + 1)))
	e.Locked = e.Locked || f.pick.IntN(100) == 0
	f.all = append(f.all, e.ID)
	return e.ID, f.tx.InsertEntity(f.ctx, &e)
}

func (f *filler) folders(n int, typ domain.Type, root *uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for range n {
		parent := root
		if len(ids) > 3 && f.pick.IntN(3) > 0 {
			id := f.one(ids)
			parent = &id
		}
		id, err := f.add(domain.Entity{Type: typ, Title: f.title(), ParentID: parent})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (f *filler) builtin(name domain.BuiltinFolder) (*uuid.UUID, error) {
	folder, err := f.tx.BuiltinFolder(f.ctx, name)
	if err != nil {
		return nil, err
	}
	return &folder.ID, nil
}

func (f *filler) file(parent uuid.UUID, title, mime string, about domain.FileMetadata) (uuid.UUID, error) {
	empty, source := "", "upload"
	id := domain.NewID()
	ext := title[strings.LastIndexByte(title, '.'):]
	about.Mime, about.OriginalName, about.Indexed, about.Key = mime, title, true, fmt.Sprintf("files/%s/original%s", id, ext)
	about.Size = 1000 + f.pick.Int64N(4_000_000)
	about.SHA256 = fmt.Sprintf("%016x%016x%016x%016x", f.pick.Uint64(), f.pick.Uint64(), f.pick.Uint64(), f.pick.Uint64())
	if about.Width > 0 {
		about.Thumb = fmt.Sprintf("files/%s/thumb.jpg", id)
	}
	at := f.ago(1500 * day)
	f.all = append(f.all, id)
	return id, f.tx.InsertEntity(f.ctx, &domain.Entity{
		ID: id, Type: domain.TypeFile, Title: title, Body: &empty, ParentID: &parent, Metadata: domain.Fields(about), MetadataSource: &source,
		CreatedAt: at, UpdatedAt: at, Locked: f.pick.IntN(100) == 0,
	})
}

func (f *filler) photos(size Size) error {
	if size.Photos == 0 {
		return nil
	}
	root, err := f.builtin(domain.BuiltinPhotos)
	if err != nil {
		return err
	}
	albums, err := f.folders(max(4, size.Photos/70), domain.TypeFileFolder, root)
	if err != nil {
		return err
	}
	var last uint64
	for i := range size.Photos {
		album := *root
		if i%4 > 0 {
			album = f.one(albums)
		}
		hash := f.pick.Uint64()
		if i%200 == 199 {
			hash = last ^ 0b1001
		}
		last = hash
		_, err := f.file(album, fmt.Sprintf("IMG_%05d.jpg", i), "image/jpeg", domain.FileMetadata{
			Kind: domain.FileImage, Width: 4000, Height: 3000, DHash: fmt.Sprintf("%016x", hash), TakenAt: domain.Moment(domain.Timestamp(f.ago(3650 * day))),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *filler) files(size Size) error {
	if size.Files == 0 {
		return nil
	}
	folders, err := f.folders(max(4, size.Files/15), domain.TypeFileFolder, nil)
	if err != nil {
		return err
	}
	for i := range size.Files {
		kind, ext, mime := domain.FilePDF, ".pdf", "application/pdf"
		if i%3 == 0 {
			kind, ext, mime = domain.FileText, ".txt", "text/plain"
		}
		id, err := f.file(f.one(folders), f.title()+ext, mime, domain.FileMetadata{Kind: kind})
		if err != nil {
			return err
		}
		if i%2 == 0 {
			if err := f.tx.SetFileText(f.ctx, id, f.text(400)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *filler) writing(size Size) error {
	if size.Notes == 0 {
		return nil
	}
	folders, err := f.folders(max(4, size.Notes/25), domain.TypeFolder, nil)
	if err != nil {
		return err
	}
	for i := range size.Notes {
		body := f.text(150)
		if len(f.notes) > 0 {
			body += " [see](arza:" + f.one(f.notes).String() + ")"
		}
		folder := f.one(folders)
		id, err := f.add(domain.Entity{
			Type: domain.TypeNote, Title: f.title(), Body: &body, ParentID: &folder, Properties: domain.Fields(domain.NoteProperties{Pinned: i%300 == 0}),
		})
		if err != nil {
			return err
		}
		f.notes = append(f.notes, id)
	}
	return nil
}

func (f *filler) schedule(size Size) error {
	repeats := []domain.Repeat{domain.RepeatDaily, domain.RepeatWeekly, domain.RepeatMonthly, domain.RepeatYearly}
	for i := range size.Scheduled {
		at := f.ago(1500 * day).Add(60 * day)
		body, instant := "", domain.Instant(at.Format(time.RFC3339))
		e := domain.Entity{Title: f.title(), Body: &body}
		if i%2 == 0 {
			task := domain.TaskProperties{DueDate: domain.Date(at.Format(time.DateOnly)), DueTime: domain.TimeOfDay(at.Format("15:04"))}
			if at.Before(f.now.Add(-2*day)) && i%50 > 0 {
				task.Done, task.CompletedAt = true, instant
			}
			e.Type, e.Properties = domain.TypeTask, domain.Fields(task)
		} else {
			event := domain.EventProperties{Start: instant, End: domain.Instant(at.Add(time.Hour).Format(time.RFC3339)), Location: f.title()}
			if i%10 == 1 {
				event.Repeat, event.RepeatEvery = repeats[f.pick.IntN(len(repeats))], 1
			}
			e.Type, e.Properties = domain.TypeEvent, domain.Fields(event)
		}
		if _, err := f.add(e); err != nil {
			return err
		}
	}
	return nil
}

func (f *filler) media(size Size) error {
	kinds := []domain.Type{
		domain.TypeShow, domain.TypeMovie, domain.TypeBook, domain.TypeGame, domain.TypePodcast,
		domain.TypeShow, domain.TypeMovie, domain.TypeBook, domain.TypeBook, domain.TypeArticle,
	}
	statuses := []domain.Status{
		domain.StatusWant, domain.StatusInProgress, domain.StatusDone, domain.StatusDropped, domain.StatusDone, domain.StatusWant,
	}
	var parents []uuid.UUID
	for i := range size.Titles {
		kind, empty, source := kinds[i%len(kinds)], "", "seed"
		key := fmt.Sprintf("%s-%d", kind, i)
		id, err := f.add(domain.Entity{Type: kind, Title: f.title(), Body: &empty, MetadataSource: &source,
			Properties: domain.Fields(domain.TitleProperties{Status: statuses[f.pick.IntN(len(statuses))]}),
			Metadata: domain.Fields(domain.TitleMetadata{
				Provider: source, ProviderID: key, Year: 1950 + f.pick.IntN(75), Overview: f.text(60),
				Authors: []string{f.title(), f.title()}, Genres: []string{"Drama"},
			})})
		if err != nil {
			return err
		}
		if err := f.tx.SetExternalID(f.ctx, id, source, key); err != nil {
			return err
		}
		f.titles[kind] = append(f.titles[kind], id)
		if kind == domain.TypeShow || kind == domain.TypePodcast {
			parents = append(parents, id)
		}
	}
	for i := range size.Episodes {
		body, parent := f.text(30), parents[i%len(parents)]
		n := i / len(parents)
		if _, err := f.add(domain.Entity{Type: domain.TypeEpisode, Title: f.title(), Body: &body, ParentID: &parent,
			Properties: domain.Fields(domain.EpisodeProperties{Season: 1 + n/12, Number: 1 + n%12, Done: f.pick.IntN(3) > 0}),
			Metadata: domain.Fields(domain.EpisodeMetadata{
				ProviderID: fmt.Sprint(i), Aired: domain.Date(f.ago(3000 * day).Format(time.DateOnly)), Runtime: 45,
			})}); err != nil {
			return err
		}
	}
	for i := range size.Titles / 8 {
		kind := []domain.SeriesKind{domain.SeriesOfBooks, domain.SeriesOfMovies, domain.SeriesOfShows}[i%3]
		series, err := f.add(domain.Entity{
			Type: domain.TypeSeries, Title: f.title(), Properties: domain.Fields(domain.SeriesProperties{Kind: kind}),
		})
		if err != nil {
			return err
		}
		for at := range 5 {
			pos := float64(at + 1)
			if err := f.tx.UpsertRelation(f.ctx, series, f.one(f.titles[domain.Type(kind)]), domain.RelationInSeries, fmt.Sprint(at+1), &pos); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *filler) music(size Size) error {
	if size.Tracks == 0 {
		return nil
	}
	root, err := f.builtin(domain.BuiltinMusic)
	if err != nil {
		return err
	}
	artists, albums := []uuid.UUID{}, []uuid.UUID{}
	for i := range max(1, size.Tracks/10) {
		if i%2 == 0 {
			artist, err := f.add(domain.Entity{Type: domain.TypeArtist, Title: f.title()})
			if err != nil {
				return err
			}
			artists = append(artists, artist)
		}
		album, err := f.add(domain.Entity{
			Type: domain.TypeAlbum, Title: f.title(), Properties: domain.Fields(domain.AlbumProperties{Artist: domain.Ref(f.one(artists).String())}),
		})
		if err != nil {
			return err
		}
		albums = append(albums, album)
	}
	var tracks []uuid.UUID
	for i := range size.Tracks {
		title := f.title()
		file, err := f.file(*root, title+".mp3", "audio/mpeg", domain.FileMetadata{Kind: domain.FileAudio, Duration: 200})
		if err != nil {
			return err
		}
		track, err := f.add(domain.Entity{Type: domain.TypeTrack, Title: title, Properties: domain.Fields(domain.TrackProperties{
			File: domain.Ref(file.String()), Duration: 200, Artist: domain.Ref(f.one(artists).String()),
			Album: domain.Ref(albums[i/10%len(albums)].String()), TrackNumber: 1 + i%10,
		})})
		if err != nil {
			return err
		}
		tracks = append(tracks, track)
	}
	for range size.Tracks / 150 {
		list, err := f.add(domain.Entity{Type: domain.TypePlaylist, Title: f.title()})
		if err != nil {
			return err
		}
		for at := range min(100, len(tracks)) {
			pos := float64(at + 1)
			if err := f.tx.UpsertRelation(f.ctx, list, f.one(tracks), domain.RelationInPlaylist, "", &pos); err != nil {
				return err
			}
		}
	}
	for range size.Listens {
		song := tracks[int(float64(len(tracks))*f.pick.Float64()*f.pick.Float64())]
		if _, err := f.tx.InsertListen(f.ctx, store.Listen{ID: domain.NewID(), TrackID: song, PlayedAt: time.Now(), Seconds: 200}); err != nil {
			return err
		}
	}
	return nil
}

func (f *filler) activity(size Size) error {
	if len(f.all) == 0 {
		return nil
	}
	for i := range size.Activity {
		id := f.one(f.all)
		changes := domain.Changes{Type: domain.Subject(domain.TypeNote), Title: f.title()}
		action := domain.ActionCreated
		if i%2 == 0 {
			action = domain.ActionUpdated
			changes.Before = map[string]any{"title": f.title(), "body": f.text(100), "properties": map[string]any{}, "locked": false}
		}
		if err := f.tx.Record(f.ctx, &id, action, changes); err != nil {
			return err
		}
	}
	for range size.Activity / 250 {
		id := f.one(f.all)
		if _, err := f.tx.InsertNotification(f.ctx, store.Notification{Notification: domain.Notification{ID: domain.NewID(), CreatedAt: f.ago(90 * day), Kind: domain.NotifyReminder, Title: f.title(), Body: "Due today", EntityID: &id}}); err != nil {
			return err
		}
	}
	for range len(f.notes) / 10 {
		if _, err := f.tx.Trash(f.ctx, f.one(f.notes)); err != nil && domain.ReasonOf(err) != domain.Missing {
			return err
		}
	}
	return nil
}
