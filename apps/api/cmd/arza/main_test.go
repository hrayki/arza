package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/servertest"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

func TestMain(m *testing.M) {
	if os.Getenv("TEST_RUNS_ARZA") == "1" {
		main()
	}
	os.Exit(m.Run())
}

type host struct {
	t   *testing.T
	env []string
	dir string
}

func newHost(t *testing.T, settings ...string) *host {
	h := &host{t: t, dir: t.TempDir()}
	h.env = append([]string{"TEST_RUNS_ARZA=1", "PATH=" + os.Getenv("PATH"), "TMPDIR=" + t.TempDir(), "ARZA_DATA_DIR=" + h.dir, "ARZA_PUSH_RELAY=off"}, settings...)
	return h
}

func (h *host) start() *servertest.Server {
	h.t.Helper()
	port := servertest.FreePort(h.t)
	return servertest.Start(h.t, port, append(h.env, "ARZA_ADDR=127.0.0.1:"+port), os.Args[0], "serve")
}

func (h *host) command(args ...string) (string, error) {
	h.t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = h.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (h *host) must(args ...string) string {
	h.t.Helper()
	out, err := h.command(args...)
	if err != nil {
		h.t.Fatalf("arza %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return lastLine(out)
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

func tokenWorks(t *testing.T, s *servertest.Server, token string) bool {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.URL+"/api/v1/entities", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func TestADeployKeepsEveryConfirmedChange(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	old := newHost(t, s3...).start()
	old.CreateAccount()
	next := newHost(t, s3...).start()
	next.UntilWaiting()

	confirmed := make(chan []string)
	go func() {
		var titles []string
		for n := 0; ; n++ {
			title := fmt.Sprintf("note %04d", n)
			if !old.Write(title) {
				confirmed <- titles
				return
			}
			titles = append(titles, title)
			if n == 20 {
				old.Signal()
			}
		}
	}()
	titles := <-confirmed
	if len(titles) < 20 {
		t.Fatalf("only %d writes before the server was stopped", len(titles))
	}
	if code := old.Wait(); code != 0 {
		t.Fatalf("the old server ended with code %d", code)
	}
	next.SignIn()
	have := map[string]bool{}
	for _, title := range next.Notes() {
		have[title] = true
	}
	for _, title := range titles {
		if !have[title] {
			t.Errorf("%q was confirmed and is gone after the deploy", title)
		}
	}
	next.Stop()
}

func TestAKilledServersBucketIsTakenOver(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	first := newHost(t, s3...).start()
	first.CreateAccount()
	first.MustWrite("saved")
	first.Stop()
	killed := newHost(t, s3...).start()
	killed.MustHave("saved")
	killed.Kill()

	next := newHost(t, s3...).start()
	next.UntilLogged("another server is using this bucket")
	bucket.Advance(storage.LeaseTTL)
	next.MustHave("saved")
	next.Stop()
}

func TestAFirstStartChangesNothingUntilItIsFinal(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	h := newHost(t, s3...)
	server := h.start()
	server.CreateAccount()
	server.MustWrite("before the update")
	server.Stop()
	saved := bucket.Keys(t, "snapshots/")

	firstStart := func() (*servertest.Server, io.WriteCloser) {
		lock, err := datadir.Take(h.dir, datadir.Starting)
		if err != nil {
			t.Fatal(err)
		}
		var in io.WriteCloser
		port := servertest.FreePort(t)
		s := servertest.StartWith(t, port, append(h.env, "ARZA_ADDR=127.0.0.1:"+port, updater.FirstStart+"=1"), func(cmd *exec.Cmd) {
			lock.HandTo(cmd)
			if in, err = cmd.StdinPipe(); err != nil {
				t.Fatal(err)
			}
		}, os.Args[0], "serve")
		if err := lock.Release(); err != nil {
			t.Fatal(err)
		}
		s.UntilReady()
		if s.Write("too early") {
			t.Fatal("it takes changes before its update is final")
		}
		if out, err := h.command("token", "create", "too early"); err == nil || !strings.Contains(out, "starting or stopping") {
			t.Fatalf("a command beside it: %v %s", err, out)
		}
		return s, in
	}
	abandoned, in := firstStart()
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if code := abandoned.Wait(); code != 1 {
		t.Fatalf("it ended with code %d when its launcher was gone", code)
	}
	if now := bucket.Keys(t, "snapshots/"); !slices.Equal(now, saved) {
		t.Fatalf("it changed the bucket from %v to %v", saved, now)
	}

	final, in := firstStart()
	if err := updater.GoAhead(in); err != nil {
		t.Fatal(err)
	}
	final.MustHave("before the update")
	final.MustWrite("after it")
	final.Stop()
	fresh := newHost(t, s3...).start()
	fresh.MustHave("before the update", "after it")
	fresh.Stop()
}

func TestAnOpenPageDoesntDelayADeploy(t *testing.T) {
	t.Parallel()
	server := newHost(t).start()
	server.CreateAccount()
	stream := server.Open("/api/v1/events")
	defer stream.Close()
	if _, err := stream.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	server.Stop()
	if strings.Contains(server.Log(), "cut off") {
		t.Fatal("the server waited for the open page until its time was up")
	}
}

func TestAServerThatCantListenLeavesTheBucketAlone(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	h := newHost(t, bucket.Serve(t)...)
	port := servertest.FreePort(t)
	busy := servertest.Start(t, port, append(newHost(t).env, "ARZA_ADDR=127.0.0.1:"+port), os.Args[0], "serve")
	busy.UntilHealthy()
	if code := servertest.Start(t, port, append(h.env, "ARZA_ADDR=127.0.0.1:"+port), os.Args[0], "serve").Wait(); code != 1 {
		t.Fatalf("a server without its port ended with code %d", code)
	}
	if keys := bucket.Keys(t, "snapshots/lease"); len(keys) != 0 {
		t.Fatalf("it left %v in the bucket", keys)
	}
}

func TestAServerWithADatabaseItCantOpenHandsTheBucketBack(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	h := newHost(t, s3...)
	if err := os.WriteFile(filepath.Join(h.dir, "arza.db"), []byte("this is no database, whatever its name says"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := h.start().Wait(); code != 1 {
		t.Fatalf("it ended with code %d", code)
	}
	next := newHost(t, s3...).start()
	next.UntilHealthy()
	next.Stop()
}

func TestCommandsBesideARunningServerReachTheNextDeploy(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	h := newHost(t, s3...)
	server := h.start()
	server.CreateAccount()
	server.MustWrite("a note")
	server.Stop()
	server = h.start()
	server.UntilHealthy()
	token := h.must("token", "create", "from the command line")
	if !tokenWorks(t, server, token) {
		t.Fatal("the running server refuses the token")
	}
	reset := h.must("reset-password")
	if out, err := h.command("invite"); err == nil {
		t.Fatalf("made a setup link for a server with an account: %s", out)
	}
	if out, err := h.command("restore", "-bucket"); err == nil || !strings.Contains(out, "Stop it, then restore") {
		t.Fatalf("restoring under a running server: %v %s", err, out)
	}
	if out := h.must("status"); out != "}" {
		t.Fatalf("status said %s", out)
	}
	file := filepath.Join(t.TempDir(), "copy.db")
	h.must("snapshot", file)
	server.Stop()

	fresh := newHost(t, s3...).start()
	fresh.MustHave("a note")
	if !tokenWorks(t, fresh, token) {
		t.Fatal("the token is gone after a deploy")
	}
	if code := fresh.Call(http.MethodGet, "/api/v1/auth/reset/"+reset[strings.LastIndex(reset, "/")+1:], nil, nil); code != http.StatusOK {
		t.Fatalf("the password reset link is gone after a deploy: %d", code)
	}
	fresh.Stop()

	local := newHost(t)
	local.must("restore", file)
	copied := local.start()
	copied.MustHave("a note")
	copied.Stop()
}

func TestCommandsWithoutAServerAreSavedToTheBucket(t *testing.T) {
	t.Parallel()
	bucket := s3test.New(t)
	s3 := bucket.Serve(t)
	invite := newHost(t, s3...).must("invite")
	server := newHost(t, s3...).start()
	server.UntilHealthy()
	if code := server.Call(http.MethodGet, "/api/v1/auth/invite/"+invite[strings.LastIndex(invite, "/")+1:], nil, nil); code != http.StatusOK {
		t.Fatalf("the setup link made before the first start doesn't work: %d", code)
	}
	server.CreateAccount()
	server.MustWrite("old")
	server.Stop()
	old := newestSnapshot(t, bucket)

	tool := newHost(t, s3...)
	token := tool.must("token", "create", "from another machine")
	server = newHost(t, s3...).start()
	server.UntilHealthy()
	if !tokenWorks(t, server, token) {
		t.Fatal("a token made while no server ran is gone")
	}
	server.SignIn()
	server.MustWrite("new")
	for _, args := range [][]string{{"token", "create", "x"}, {"reset-password"}, {"invite"}, {"restore", old}} {
		if out, err := tool.command(args...); err == nil || !strings.Contains(out, "another server is using this bucket") {
			t.Fatalf("arza %s while another machine's server runs: %v %s", strings.Join(args, " "), err, out)
		}
	}
	if out, err := newHost(t, s3...).command("status"); err != nil || !strings.Contains(out, `"has_account": true`) {
		t.Fatalf("status from another machine: %v %s", err, out)
	}
	server.Stop()

	newHost(t, s3...).must("restore", old)
	server = newHost(t, s3...).start()
	server.MustHave("old")
	server.Stop()
}

func TestATokenIsOnlyMadeWithAKnownScope(t *testing.T) {
	h := newHost(t)
	if out, err := h.command("token", "create", "laptop", "raed"); err == nil || !strings.Contains(out, "read, write") {
		t.Errorf("a mistyped scope: %v\n%s", err, out)
	}
	h.must("token", "create", "laptop", "read")
}

func TestABucketFromV050Opens(t *testing.T) {
	t.Parallel()
	const snapshot = "20261222T015138Z-shutdown.db"
	bucket := s3test.New(t)
	lease, err := os.ReadFile("testdata/v0.5.0/lease.json")
	if err != nil {
		t.Fatal(err)
	}
	bucket.Put(t, "snapshots/lease.json", lease)
	packed, err := os.Open("testdata/v0.5.0/" + snapshot + ".gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	unpack, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(unpack)
	if err != nil {
		t.Fatal(err)
	}
	bucket.Put(t, "snapshots/"+snapshot, data)

	server := newHost(t, bucket.Serve(t)...).start()
	server.MustHave("written by v0.5.0")
	server.Stop()
}

func newestSnapshot(t *testing.T, bucket *s3test.Bucket) string {
	t.Helper()
	keys := bucket.Keys(t, "snapshots/2")
	return keys[len(keys)-1]
}

func TestNothingInTheDataFolderIsReadableByOthers(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	server := h.start()
	server.CreateAccount()
	h.must("snapshot")
	h.must("snapshot", filepath.Join(h.dir, "copy.db"))
	err := filepath.WalkDir(h.dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if path != h.dir && info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is %s", strings.TrimPrefix(path, h.dir), info.Mode())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Stop()
}
