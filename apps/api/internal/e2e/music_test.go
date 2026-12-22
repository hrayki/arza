package e2e

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/testtools"
)

func TestSongsShareAnAlbumOnlyWhenItIsTheSameOne(t *testing.T) {
	testtools.Need(t, "ffmpeg", "ffprobe")
	svc, _ := newTestService(t)
	owner := userCtx("owner")
	if err := svc.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	music := uuid.MustParse(scan[string](t, svc, `SELECT id FROM entities WHERE json_extract(metadata, '$.builtin') = 'music'`))

	for i, c := range []struct {
		name  string
		songs []string
		want  []string
	}{
		{"two artists who tag the album's artist, in one folder",
			[]string{". artist=Queen album_artist=Queen track=1", ". artist=ABBA album_artist=ABBA track=2", ". artist=queen album_artist=queen track=3"},
			[]string{"1 Queen", "2 ABBA", "1 Queen"}},
		{"two artists in their own folders",
			[]string{"a artist=Queen track=1", "b artist=ABBA track=2", "a artist=Queen track=2", "b artist=ABBA track=1"},
			[]string{"1 Queen", "2 ABBA", "1 Queen", "2 ABBA"}},
		{"two albums uploaded into one folder, a song of each in turn",
			[]string{". artist=Queen track=1", ". artist=ABBA track=1/12", ". artist=Queen track=2", ". artist=ABBA track=2"},
			[]string{"1 Queen", "2 ABBA", "1 Queen", "2 ABBA"}},
		{"a compilation in one folder",
			[]string{". artist=Queen track=1", ". artist=ABBA track=2", ". artist=Cher track=1 disc=2", ". artist=Toto"},
			[]string{"1 Queen", "1 Queen", "1 Queen", "1 Queen"}},
		{"a compilation that names its album artist, over two folders",
			[]string{"a artist=Queen album_artist=Various track=1", "b artist=ABBA album_artist=Various track=1"},
			[]string{"1 Various", "1 Various"}},
		{"a compilation that says it is one, a folder to each disc",
			[]string{"a artist=Queen track=1 compilation=1", "b artist=ABBA track=1 compilation=1"},
			[]string{"1 Queen", "1 Queen"}},
		{"a song that names no album artist joins its artist's album, not the older one beside it",
			[]string{". artist=Queen album_artist=Queen track=1", "a artist=ABBA album_artist=ABBA track=1", ". artist=ABBA track=2"},
			[]string{"1 Queen", "2 ABBA", "2 ABBA"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			folders := map[string]uuid.UUID{".": music}
			var albums, got []string
			for n, song := range c.songs {
				folder, tags, _ := strings.Cut(song, " ")
				if _, made := folders[folder]; !made {
					folders[folder] = add(t, svc, service.CreateEntityInput{Type: "file_folder", Title: fmt.Sprintf("%d %s", i, folder), ParentID: &music})
				}
				path := filepath.Join(t.TempDir(), "song.mp3")
				args := []string{"-v", "error", "-f", "lavfi", "-i", "sine=duration=0.2", "-metadata", "album=Greatest Hits " + strconv.Itoa(i),
					"-metadata", "title=" + strconv.Itoa(n)}
				for _, tag := range strings.Fields(tags) {
					args = append(args, "-metadata", tag)
				}
				if out, err := exec.Command("ffmpeg", append(args, path)...).CombinedOutput(); err != nil {
					t.Fatalf("ffmpeg: %v %s", err, out)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				parent := folders[folder]
				f, _, err := svc.UploadFile(owner, fmt.Sprintf("%d-%d.mp3", i, n), "audio/mpeg", bytes.NewReader(data), int64(len(data)), &parent)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := svc.ReadFileText(owner, f.ID, 0, 1); err != nil {
					t.Fatal(err)
				}
				album := scan[string](t, svc, `SELECT json_extract(properties, '$.album') FROM entities WHERE type = 'track' AND json_extract(properties, '$.file') = ?`, f.ID.String())
				if !slices.Contains(albums, album) {
					albums = append(albums, album)
				}
				artist := scan[string](t, svc, `SELECT a.title FROM entities e JOIN entities a ON a.id = json_extract(e.properties, '$.artist') WHERE e.id = ?`, album)
				got = append(got, fmt.Sprintf("%d %s", slices.Index(albums, album)+1, artist))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the songs %q are on the albums %q, want %q", c.songs, got, c.want)
			}
		})
	}
}
