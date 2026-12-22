package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/servertest"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

func TestMain(m *testing.M) {
	if image := os.Getenv("TEST_RUNS_LAUNCHER"); image != "" {
		imageBinary = image
		ReleasePublicKeyBase64, ReleaseMLDSAPublicKeyBase64 = os.Getenv("TEST_ED25519"), os.Getenv("TEST_MLDSA")
		main()
	}
	code := m.Run()
	if err := os.RemoveAll(builtIn); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

const versionFlag = "-X github.com/hrayki/arza/apps/api/internal/httpapi.Version="

var (
	builds  sync.Map
	builtIn = filepath.Join(os.TempDir(), fmt.Sprintf("arza-build-%d", os.Getpid()))
)

func build(t *testing.T, version, fault string) string {
	t.Helper()
	made, _ := builds.LoadOrStore(version+fault, sync.OnceValues(func() (string, error) {
		flags, program := versionFlag+version, "../arza"
		if fault != "" {
			flags, program = "-X main.version="+version+" -X 'main.fault="+fault+"'", "./testdata/next"
		}
		bin := filepath.Join(builtIn, strings.ReplaceAll("arza-"+version+"-"+fault, " ", "-"))
		out, err := exec.Command("go", "build", "-ldflags", "-s -w "+flags, "-o", bin, program).CombinedOutput()
		if err != nil {
			t.Log(string(out))
		}
		return bin, err
	}))
	bin, err := made.(func() (string, error))()
	if err != nil {
		t.Fatalf("build %s: %v", version, err)
	}
	return bin
}

type releases struct {
	latest  string
	files   map[string][]byte
	cut     string
	waitFor chan struct{}
}

func (r *releases) serve(t *testing.T) string {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		name := strings.TrimPrefix(req.URL.Path, "/")
		if body, ok := r.files[name]; ok {
			if r.waitFor != nil {
				<-r.waitFor
			}
			if name == r.cut {
				_, _ = w.Write(body[:len(body)/2])
				_ = http.NewResponseController(w).Flush()
				return
			}
			_, _ = w.Write(body)
			return
		}
		rel := updater.Release{Version: r.latest}
		for name, body := range r.files {
			rel.Assets = append(rel.Assets, updater.Asset{Name: name, URL: srv.URL + "/" + name, Size: int64(len(body))})
		}
		_ = json.NewEncoder(w).Encode(rel)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/latest"
}

func release(t *testing.T, keys *SigningKeys, version, bin string) *releases {
	t.Helper()
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	sigs := sign(t, keys, data)
	name := binaryName()
	return &releases{latest: version, files: map[string][]byte{name: data, name + ed25519SigSuffix: sigs.Ed25519, name + mldsaSigSuffix: sigs.MLDSA}}
}

type container struct {
	t     *testing.T
	image string
	keys  *SigningKeys
	from  string
	extra []string
	dir   string
}

func (c *container) env(port string) []string {
	pub := c.keys.Public()
	settings := filepath.Join(c.t.TempDir(), "settings.env")
	lines := strings.Join(append(c.extra, "PORT="+port, "ARZA_DATA_DIR="+c.dir, "ARZA_PUSH_RELAY=off", "ARZA_RELEASES_URL="+c.from), "\n")
	if err := os.WriteFile(settings, []byte(lines), 0o600); err != nil {
		c.t.Fatal(err)
	}
	return []string{
		"PATH=" + os.Getenv("PATH"), "TMPDIR=" + c.t.TempDir(), "ARZA_ENV_FILE=" + settings, "TEST_RUNS_LAUNCHER=" + c.image,
		"TEST_ED25519=" + base64.StdEncoding.EncodeToString(pub.Ed25519), "TEST_MLDSA=" + base64.StdEncoding.EncodeToString(pub.MLDSA.Bytes()),
	}
}

func (c *container) start() *servertest.Server {
	c.t.Helper()
	port := servertest.FreePort(c.t)
	return servertest.Start(c.t, port, c.env(port), os.Args[0], "serve")
}

func (c *container) command(args ...string) (int, string) {
	c.t.Helper()
	port := servertest.FreePort(c.t)
	run := servertest.Start(c.t, port, c.env(port), os.Args[0], args...)
	return run.Wait(), run.Log()
}

func (c container) fresh() *container {
	c.dir = c.t.TempDir()
	return &c
}

func askForUpdate(t *testing.T, s *servertest.Server) {
	t.Helper()
	if code := s.Call(http.MethodPost, "/api/v1/system/update", nil, nil); code != http.StatusOK {
		t.Fatalf("ask for the update: %d", code)
	}
}

func lastUpdate(t *testing.T, s *servertest.Server) updater.Status {
	t.Helper()
	var info struct {
		LastStatus updater.Status `json:"last_status"`
	}
	if code := s.Call(http.MethodGet, "/api/v1/system/update", nil, &info); code != http.StatusOK {
		t.Fatalf("read how the update went: %d", code)
	}
	return info.LastStatus
}

func binFolder(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "bin"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAnUpdateReachesEveryFreshContainer(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	keys := testKeys(t)
	c := &container{t: t, image: build(t, "0.6.0", ""), keys: keys, extra: bucket.Serve(t)}
	c.from = release(t, keys, "v0.6.1", build(t, "0.6.1", "")).serve(t)
	first := c.fresh()
	s := first.start()
	s.CreateAccount()
	s.MustWrite("before the update")
	askForUpdate(t, s)
	s.UntilVersion("0.6.1")
	s.UntilLogged("updated to v0.6.1")
	if st := lastUpdate(t, s); st.Status != updater.Updated || st.Version != "v0.6.1" {
		t.Fatalf("the update went %+v", st)
	}
	s.MustWrite("after the update")
	s.Stop()
	if got := binFolder(t, first.dir); !slices.Equal(got, []string{"arza-v0.6.1", "installed.json"}) {
		t.Fatalf("the update left %v", got)
	}

	next := c.fresh().start()
	next.UntilVersion("0.6.1")
	next.MustHave("before the update", "after the update")
	next.Stop()
}

func TestAnUpdateThatFailsLeavesTheVersionAndTheDatabase(t *testing.T) {
	const undone = ", so the version and database from before it are back"
	for _, c := range []struct {
		name, fault string
		bucket      bool
		spoil       func(*container, *s3test.Bucket)
		says        string
	}{
		{"it never starts", "always", true, nil, "v0.6.2 failed its test on a copy of the database (the new schema can't be applied), so nothing was changed"},
		{"it changes the database and dies", "real start", false, nil, "v0.6.2 didn't start (the real folder is too strange)" + undone},
		{"it changes the database and dies, with a bucket", "real start", true, nil, "v0.6.2 didn't start (the real folder is too strange)" + undone},
		{"the bucket doesn't take the note about it", "", true, func(_ *container, b *s3test.Bucket) { b.RefusePuts(binaryName() + ".json") },
			"v0.6.2 couldn't be installed (the bucket didn't take the note about it: Access Denied.)" + undone},
		{"the disk doesn't take the note about it after the bucket did", "", true, func(c *container, _ *s3test.Bucket) {
			if err := os.MkdirAll(filepath.Join(c.dir, "bin", "installed.json", "in the way"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, "v0.6.2 couldn't be installed (rename "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			keys := testKeys(t)
			host := &container{t: t, image: build(t, "0.6.0", ""), keys: keys, dir: t.TempDir()}
			host.from = release(t, keys, "v0.6.2", build(t, "0.6.2", c.fault)).serve(t)
			var bucket *s3test.Bucket
			if c.bucket {
				bucket = s3test.New(t)
				host.extra = bucket.Serve(t)
			}
			if c.spoil != nil {
				c.spoil(host, bucket)
			}
			s := host.start()
			s.CreateAccount()
			s.MustWrite("still here")
			askForUpdate(t, s)
			s.UntilLogged("the update failed")
			s.UntilVersion("0.6.0")
			s.MustHave("still here")
			if st := lastUpdate(t, s); st.Status != updater.Failed || !strings.HasPrefix(st.Error, c.says) {
				t.Fatalf("the owner reads %+v", st)
			}
			s.MustWrite("and it goes on")
			s.Stop()
			if _, err := os.Stat(filepath.Join(host.dir, "set-aside")); err == nil {
				t.Fatal("the old version didn't recognize its own database and set it aside")
			}
			if left := binFolder(t, host.dir); slices.Contains(left, pendingRecord) || !slices.Contains(left, installedRecord) && len(left) != 0 {
				t.Fatalf("the failed update left %v", left)
			}
			if c.bucket {
				if kept := bucket.Keys(t, "server-binary/"); len(kept) != 0 {
					t.Fatalf("the bucket keeps %v", kept)
				}
				host = host.fresh()
			}
			again := host.start()
			again.UntilVersion("0.6.0")
			again.MustHave("still here", "and it goes on")
			again.Stop()
		})
	}
}

func TestAFailedUpdateLeavesWhatAnotherServerSaved(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	keys := testKeys(t)
	host := &container{t: t, image: build(t, "0.6.0", ""), keys: keys, dir: t.TempDir(), extra: bucket.Serve(t)}
	next := release(t, keys, "v0.6.2", build(t, "0.6.2", "real start"))
	next.waitFor = make(chan struct{})
	host.from = next.serve(t)
	updating := host.start()
	updating.CreateAccount()
	updating.MustWrite("from the first server")
	deployed := host.fresh().start()
	deployed.UntilWaiting()

	askForUpdate(t, updating)
	deployed.SignIn()
	deployed.MustWrite("from the second server")
	close(next.waitFor)
	updating.UntilLogged("the update failed: v0.6.2 didn't start (another server is using this bucket")
	deployed.Stop()
	updating.MustHave("from the first server", "from the second server")
	updating.Stop()
}

func TestAnUpdateInterruptedInItsFirstStartIsUndone(t *testing.T) {
	t.Parallel()
	keys := testKeys(t)
	host := &container{t: t, image: build(t, "0.6.0", ""), keys: keys, dir: t.TempDir()}
	host.from = release(t, keys, "v0.6.2", build(t, "0.6.2", "real hang")).serve(t)
	s := host.start()
	s.CreateAccount()
	s.MustWrite("still here")
	askForUpdate(t, s)
	s.UntilLogged("first start of v0.6.2")
	s.UntilWaiting()
	if code, out := host.command("token", "create", "during the update"); code != 1 || !strings.Contains(out, "starting or stopping") {
		t.Fatalf("a token made during the update ends with %d: %s", code, out)
	}
	s.Kill()

	again := host.start()
	again.UntilVersion("0.6.0")
	again.MustHave("still here")
	if st := lastUpdate(t, again); st.Status != updater.Failed || !strings.Contains(st.Error, "interrupted") {
		t.Fatalf("the owner reads %+v", st)
	}
	again.Stop()
	if left := binFolder(t, host.dir); len(left) != 0 {
		t.Fatalf("the interrupted update left %v", left)
	}
}

func signedBinary(t *testing.T, keys *SigningKeys, version string) (storage.Binary, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "arza")
	sigs := sign(t, keys, fakeBinary(t, path, version))
	return storage.Binary{Version: "v" + version, File: "arza-v" + version, Ed25519: sigs.Ed25519, MLDSA: sigs.MLDSA}, path
}

func keepInBucket(t *testing.T, l *launcher, b storage.Binary, path string) {
	t.Helper()
	kept, err := l.bucket.UploadBinary(t.Context(), binaryName(), b, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.bucket.KeepBinary(t.Context(), binaryName(), &kept); err != nil {
		t.Fatal(err)
	}
}

func TestStartingAfterAnUpdateThatWasCutOff(t *testing.T) {
	keys := testKeys(t)
	useImage(t, "0.6.0")
	update, path := signedBinary(t, keys, "0.6.2")
	record, err := json.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	const updating = `{"status":"updating","version":"v0.6.2"}`
	for _, c := range []struct {
		name, pending, status string
		inBucket              bool
		wantDB                string
		want                  updater.State
		runs                  string
		left                  []string
	}{
		{"while it was downloading", "", updating, false, "now", updater.Failed, "0.6.0", nil},
		{"in its first start", string(record), updating, false, "before", updater.Failed, "0.6.0", nil},
		{"with half a note about it", `{"version":"v0.`, `{"stat`, false, "before", updater.Failed, "0.6.0", nil},
		{"with half a status", "", `{"stat`, false, "now", "", "0.6.0", nil},
		{"after the bucket took the note about it", string(record), updating, true, "before", updater.Updated, "0.6.2", []string{"arza-v0.6.2", "installed.json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := launcherOn(t, keys.Public(), s3test.New(t))
			if c.inBucket {
				keepInBucket(t, l, update, path)
			}
			place(t, l, "../arza.db", []byte("before"))
			if err := datadir.Keep(l.cfg.DataDir, l.at(beforeUpdate)); err != nil {
				t.Fatal(err)
			}
			place(t, l, "../arza.db", []byte("now"))
			place(t, l, "../arza.db-wal", []byte("now"))
			place(t, l, "../update-status.json", []byte(c.status))
			place(t, l, "arza-v0.6.2", nil)
			if c.pending != "" {
				place(t, l, pendingRecord, []byte(c.pending))
			}
			if err := l.settle(t.Context(), 0); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(datadir.DB(l.cfg.DataDir)); err != nil || string(got) != c.wantDB {
				t.Fatalf("the database is the one from %q (%v), want %q", got, err, c.wantDB)
			}
			if _, err := os.Stat(datadir.DB(l.cfg.DataDir) + "-wal"); (err == nil) != (c.wantDB == "now") {
				t.Fatalf("the write-ahead log doesn't belong to that database: %v", err)
			}
			if st, err := updater.ReadStatus(l.cfg.DataDir); c.want != "" && (err != nil || st.Status != c.want) {
				t.Fatalf("the owner reads %+v (%v), want %s", st, err, c.want)
			}
			if got := l.runs(t); got != c.runs {
				t.Fatalf("it runs %s, want %s", got, c.runs)
			}
			if left := binFolder(t, l.cfg.DataDir); !slices.Equal(left, c.left) {
				t.Fatalf("it left %v, want %v", left, c.left)
			}
		})
	}
}

func TestTheDiskAndTheBucketEndUpWithTheNewestUpdate(t *testing.T) {
	keys := testKeys(t)
	useImage(t, "0.6.0")
	for _, c := range []struct{ name, onDisk, inBucket, want string }{
		{"another server updated the bucket's database", "0.6.1", "0.6.2", "0.6.2"},
		{"the bucket was set up after the update", "0.6.1", "", "0.6.1"},
		{"the bucket has an older one", "0.6.2", "0.6.1", "0.6.2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			bucket := s3test.New(t)
			l := launcherOn(t, keys.Public(), bucket)
			b, path := signedBinary(t, keys, c.onDisk)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			place(t, l, b.File, data)
			if err := l.install(b); err != nil {
				t.Fatal(err)
			}
			if c.inBucket != "" {
				b, path := signedBinary(t, keys, c.inBucket)
				keepInBucket(t, l, b, path)
			}
			if err := l.settle(t.Context(), 0); err != nil {
				t.Fatal(err)
			}
			if got := l.runs(t); got != c.want {
				t.Fatalf("it runs %s, want %s", got, c.want)
			}
			fresh := launcherOn(t, keys.Public(), bucket)
			if err := fresh.settle(t.Context(), 0); err != nil {
				t.Fatal(err)
			}
			if got := fresh.runs(t); got != c.want {
				t.Fatalf("a fresh disk runs %s, want %s", got, c.want)
			}
			if kept := bucket.Keys(t, "server-binary/v"); len(kept) != 1 {
				t.Fatalf("the bucket keeps %v", kept)
			}
		})
	}
}

func TestAnUpdateGivenUpHereStaysForTheServerThatInstalledIt(t *testing.T) {
	keys := testKeys(t)
	useImage(t, "0.6.0")
	bucket := s3test.New(t)
	other := launcherOn(t, keys.Public(), bucket)
	b, path := signedBinary(t, keys, "0.6.2")
	keepInBucket(t, other, b, path)

	here := launcherOn(t, keys.Public(), bucket)
	same, err := here.bucket.UploadBinary(t.Context(), binaryName(), b, path)
	if err != nil {
		t.Fatal(err)
	}
	here.dropUnused(t.Context(), &same)
	fresh := launcherOn(t, keys.Public(), bucket)
	if err := fresh.settle(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if got := fresh.runs(t); got != "0.6.2" {
		t.Fatalf("a fresh disk runs %s, want the update the other server installed", got)
	}
}

func TestAServerOvertakenByAnUpdateElsewhereRunsIt(t *testing.T) {
	keys := testKeys(t)
	useImage(t, "0.6.0")
	updated := filepath.Join(t.TempDir(), "updated")
	fakeServer(t, imageBinary, "0.6.0", "until [ -e "+updated+" ]; do sleep 0.05; done; exit 1")
	l := launcherOn(t, keys.Public(), s3test.New(t))
	ended := make(chan int, 1)
	go func() { ended <- l.serve(t.Context(), []string{"serve"}) }()
	path := filepath.Join(t.TempDir(), "arza")
	sigs := sign(t, keys, fakeServer(t, path, "0.6.1", "exit 0"))
	keepInBucket(t, l, storage.Binary{Version: "v0.6.1", Ed25519: sigs.Ed25519, MLDSA: sigs.MLDSA}, path)
	if err := os.WriteFile(updated, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := <-ended; code != 0 {
		t.Fatalf("it ended with code %d instead of running the update in the bucket", code)
	}
}

func TestACommandLeavesTheFilesOfARunningUpdate(t *testing.T) {
	keys := testKeys(t)
	useImage(t, "0.6.0")
	l := launcherOn(t, keys.Public(), s3test.New(t))
	b, path := signedBinary(t, keys, "0.6.2")
	keepInBucket(t, l, b, path)
	lock, err := datadir.Take(l.cfg.DataDir, datadir.Starting)
	if err != nil {
		t.Fatal(err)
	}
	place(t, l, pendingRecord, nil)
	if code := l.pass(t.Context(), []string{"status"}); code != 0 {
		t.Fatalf("the command ended with %d", code)
	}
	if got := binFolder(t, l.cfg.DataDir); !slices.Equal(got, []string{pendingRecord}) {
		t.Fatalf("a command changed the update's files to %v", got)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdatingFromTheCommandLine(t *testing.T) {
	t.Parallel()
	keys := testKeys(t)
	host := &container{t: t, image: build(t, "0.6.0", ""), keys: keys, dir: t.TempDir()}
	host.from = release(t, keys, "v0.6.1", build(t, "0.6.1", "")).serve(t)
	s := host.start()
	s.CreateAccount()
	s.MustWrite("still here")

	if code, out := host.command("update"); code != 1 || !strings.Contains(out, "stop it first") {
		t.Fatalf("updating beside the running server ended with %d: %s", code, out)
	}
	if left := binFolder(t, host.dir); len(left) != 0 {
		t.Fatalf("updating beside the running server left %v", left)
	}
	s.Stop()
	if code, out := host.command("update"); code != 0 {
		t.Fatalf("updating while no server runs ended with %d: %s", code, out)
	}
	s = host.start()
	s.UntilVersion("0.6.1")
	s.MustHave("still here")
	s.Stop()
}

func TestOnlyAWholeSignedNewerReleaseIsInstalled(t *testing.T) {
	ours, theirs := testKeys(t), testKeys(t)
	name := binaryName()
	for _, c := range []struct {
		name, tag, says string
		change          func(r *releases)
		why             string
	}{
		{"the binary is cut short", "v0.5.1", "0.5.1", func(r *releases) { r.cut = name }, "the download of " + name + " stopped after"},
		{"a signature is cut short", "v0.5.1", "0.5.1", func(r *releases) { r.cut = name + mldsaSigSuffix }, "stopped after"},
		{"signed with another key", "v0.5.1", "0.5.1", func(r *releases) {
			r.files[name+mldsaSigSuffix] = sign(t, theirs, r.files[name]).MLDSA
		}, "its ML-DSA signature doesn't match"},
		{"without an ML-DSA signature", "v0.5.1", "0.5.1", func(r *releases) { delete(r.files, name+mldsaSigSuffix) }, "has no " + name + mldsaSigSuffix},
		{"an older release offered as the latest", "v0.4.0", "0.4.0", func(*releases) {}, "is not newer than the running 0.5.0"},
		{"an older binary under a newer tag", "v0.5.1", "0.4.0", func(*releases) {}, `says it is "0.4.0"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			useImage(t, "0.5.0")
			bin := filepath.Join(t.TempDir(), "arza")
			fakeBinary(t, bin, c.says)
			r := release(t, ours, c.tag, bin)
			c.change(r)
			l := launcherOn(t, ours.Public(), nil)
			l.cfg.ReleasesURL = r.serve(t)
			_, err := l.update(context.Background())
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("the update answers %v", err)
			}
			if st, err := updater.ReadStatus(l.cfg.DataDir); err != nil || st.Status != updater.Failed || !strings.Contains(st.Error, c.why) {
				t.Fatalf("the owner reads %+v (%v)", st, err)
			}
			if left := binFolder(t, l.cfg.DataDir); len(left) != 0 {
				t.Fatalf("it left %v", left)
			}
		})
	}
}

func launcherOn(t *testing.T, keys *ReleaseKeys, bucket *s3test.Bucket) *launcher {
	t.Helper()
	l := &launcher{cfg: config.Config{DataDir: t.TempDir()}, keys: keys}
	if bucket != nil {
		mgr, err := storage.New(l.cfg.DataDir, bucket.Link().Config())
		if err != nil {
			t.Fatal(err)
		}
		l.bucket = mgr
	}
	return l
}
