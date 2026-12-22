package servertest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/updater"
)

const (
	patience = 40 * time.Second
	password = "arza-dev-password"
)

type Server struct {
	URL    string
	t      *testing.T
	cmd    *exec.Cmd
	out    *log
	done   chan struct{}
	client *http.Client
	said   updater.Health
}

type log struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *log) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(b)
}

func (l *log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func FreePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func Start(t *testing.T, port string, env []string, program string, args ...string) *Server {
	t.Helper()
	return StartWith(t, port, env, func(*exec.Cmd) {}, program, args...)
}

func StartWith(t *testing.T, port string, env []string, setUp func(*exec.Cmd), program string, args ...string) *Server {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{URL: "http://127.0.0.1:" + port, t: t, out: &log{}, done: make(chan struct{}), client: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	s.cmd = exec.Command(program, args...)
	s.cmd.Env = env
	s.cmd.Stdout, s.cmd.Stderr = s.out, s.out
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	setUp(s.cmd)
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(s.done)
		if err := s.cmd.Wait(); err != nil {
			fmt.Fprintf(s.out, "(%v)\n", err)
		}
	}()
	t.Cleanup(func() {
		s.Kill()
		if t.Failed() {
			t.Logf("%s said:\n%s", s.URL, s.out)
		}
	})
	return s
}

func (s *Server) Log() string { return s.out.String() }

func (s *Server) Kill() {
	select {
	case <-s.done:
	default:
		if err := syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL); err != nil {
			s.t.Errorf("kill %s: %v", s.URL, err)
		}
		<-s.done
	}
}

func (s *Server) Signal() {
	s.t.Helper()
	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		s.t.Fatal(err)
	}
}

func (s *Server) Wait() int {
	s.t.Helper()
	select {
	case <-s.done:
	case <-time.After(patience):
		s.t.Fatalf("%s is still running", s.URL)
	}
	return s.cmd.ProcessState.ExitCode()
}

func (s *Server) Stop() {
	s.t.Helper()
	s.Signal()
	if code := s.Wait(); code != 0 {
		s.t.Fatalf("%s ended with code %d when it was stopped", s.URL, code)
	}
}

func (s *Server) until(what string, ok func() bool) {
	s.t.Helper()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	giveUp := time.After(patience)
	for !ok() {
		select {
		case <-tick.C:
		case <-s.done:
			if !ok() {
				s.t.Fatalf("%s ended before %s", s.URL, what)
			}
			return
		case <-giveUp:
			s.t.Fatalf("%s: waited %s for %s", s.URL, patience, what)
		}
	}
}

func (s *Server) UntilLogged(text string) {
	s.t.Helper()
	s.until("it said "+text, func() bool { return strings.Contains(s.out.String(), text) })
}

func (s *Server) Health() (code int, version string) {
	res, err := s.client.Get(s.URL + "/healthz")
	if err != nil {
		return 0, ""
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&s.said); err != nil {
		return res.StatusCode, ""
	}
	return res.StatusCode, s.said.Version
}

func (s *Server) UntilReady() {
	s.t.Helper()
	s.until("it was ready", func() bool { s.said = updater.Health{}; s.Health(); return s.said.Ready })
}

func (s *Server) UntilWaiting() {
	s.t.Helper()
	s.until("it answered 503", func() bool { code, _ := s.Health(); return code == http.StatusServiceUnavailable })
}

func (s *Server) UntilHealthy() {
	s.t.Helper()
	s.until("it was healthy", func() bool { code, _ := s.Health(); return code == http.StatusOK })
}

func (s *Server) UntilVersion(want string) {
	s.t.Helper()
	s.until("it ran "+want, func() bool { code, version := s.Health(); return code == http.StatusOK && version == want })
}

func (s *Server) Call(method, path string, body, into any) int {
	s.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequest(method, s.URL+path, bytes.NewReader(raw))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		return 0
	}
	if into != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(answer, into); err != nil {
			s.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func (s *Server) Open(path string) io.ReadCloser {
	s.t.Helper()
	res, err := (&http.Client{Jar: s.client.Jar}).Get(s.URL + path)
	if err != nil {
		s.t.Fatal(err)
	}
	return res.Body
}

var setupLink = regexp.MustCompile(`/join/(\S+)`)

func (s *Server) CreateAccount() {
	s.t.Helper()
	s.UntilHealthy()
	links := setupLink.FindAllStringSubmatch(s.out.String(), -1)
	if len(links) == 0 {
		s.t.Fatal("no setup link in the log")
	}
	token := links[len(links)-1][1]
	if code := s.Call(http.MethodPost, "/api/v1/auth/invite/accept", map[string]string{"token": token, "username": "owner", "password": password}, nil); code != http.StatusOK {
		s.t.Fatalf("create the account: %d", code)
	}
}

func (s *Server) SignIn() {
	s.t.Helper()
	s.UntilHealthy()
	if code := s.Call(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "owner", "password": password}, nil); code != http.StatusOK {
		s.t.Fatalf("sign in: %d", code)
	}
}

func (s *Server) Write(title string) bool {
	s.t.Helper()
	return s.Call(http.MethodPost, "/api/v1/entities", map[string]string{"type": "note", "title": title}, nil) == http.StatusOK
}

func (s *Server) MustWrite(titles ...string) {
	s.t.Helper()
	for _, title := range titles {
		if !s.Write(title) {
			s.t.Fatalf("couldn't write %q", title)
		}
	}
}

func (s *Server) Notes() []string {
	s.t.Helper()
	var notes []struct {
		Title string `json:"title"`
	}
	if code := s.Call(http.MethodGet, "/api/v1/entities?type=note&limit=500", nil, &notes); code != http.StatusOK {
		s.t.Fatalf("list the notes: %d", code)
	}
	var out []string
	for _, n := range notes {
		out = append(out, n.Title)
	}
	slices.Sort(out)
	return out
}

func (s *Server) MustHave(titles ...string) {
	s.t.Helper()
	s.SignIn()
	slices.Sort(titles)
	if got := s.Notes(); !slices.Equal(got, titles) {
		s.t.Fatalf("%s has the notes %q, want %q", s.URL, got, titles)
	}
}
