package config

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

type Config struct {
	Addr                string
	PublicURL           string
	DataDir             string
	ClientIPHeader      string
	LogFormat           string
	PushRelay           string
	AllowPrivateNetwork bool
	ReleasesURL         string
	CanUpdate           bool
	FirstStart          bool
	DevAccount          bool
	Version             string
	S3                  storage.S3Config
	Unused              []string
}

type settings struct {
	known []string
	wrong []error
}

func (s *settings) secret(name string) string {
	s.known = append(s.known, name)
	return os.Getenv(name)
}

func (s *settings) get(name string) string { return strings.TrimSpace(s.secret(name)) }

func (s *settings) refuse(name, value, want string) {
	s.wrong = append(s.wrong, fmt.Errorf("%s is %q, but it has to be %s", name, value, want))
}

func (s *settings) url(name string) string {
	v := strings.TrimRight(s.get(name), "/")
	if v == "" {
		return ""
	}
	if u, err := url.Parse(v); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		s.refuse(name, v, "an address like https://example.com")
	}
	return v
}

func (s *settings) onOff(name string) bool {
	switch v := strings.ToLower(s.get(name)); v {
	case "true", "1":
		return true
	case "", "false", "0":
		return false
	default:
		s.refuse(name, v, "true or false")
		return false
	}
}

func Load() (Config, error) {
	s := &settings{known: []string{"ARZA_VERSION"}}
	envFile := s.get("ARZA_ENV_FILE")
	unread, err := loadDotEnv(envFile)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Addr:                s.addr(),
		PublicURL:           s.url("ARZA_PUBLIC_URL"),
		ClientIPHeader:      s.header("ARZA_CLIENT_IP_HEADER"),
		LogFormat:           s.get("ARZA_LOG_FORMAT"),
		PushRelay:           s.pushRelay(),
		AllowPrivateNetwork: s.onOff("ARZA_ALLOW_PRIVATE_NETWORK"),
		ReleasesURL:         s.url("ARZA_RELEASES_URL"),
		CanUpdate:           s.onOff("ARZA_MANAGED") && s.get("ARZA_LAUNCHER_PUBKEY") != "",
		FirstStart:          s.onOff(updater.FirstStart),
		DevAccount:          s.onOff("ARZA_DEV_AUTO_ACCOUNT"),
		S3:                  s.s3(),
	}
	dataDir := s.get("ARZA_DATA_DIR")
	if dataDir == "" {
		dataDir = "./arza-data"
	}
	if cfg.DataDir, err = filepath.Abs(dataDir); err != nil {
		return Config{}, err
	}
	if cfg.ReleasesURL == "" {
		cfg.ReleasesURL = updater.ReleasesURL
	}
	if len(s.wrong) > 0 {
		return Config{}, s.wrong[0]
	}
	cfg.Unused = append(unread, s.unknown()...)
	return cfg, nil
}

func (s *settings) addr() string {
	addr, port := s.get("ARZA_ADDR"), s.get("PORT")
	name, value := "ARZA_ADDR", addr
	switch {
	case addr == "" && port == "":
		return "127.0.0.1:7700"
	case addr == "":
		name, value, addr = "PORT", port, "0.0.0.0:"+port
	}
	_, p, err := net.SplitHostPort(addr)
	if n, bad := strconv.Atoi(p); err != nil || bad != nil || n < 0 || n > 65535 {
		want := "an address and port like 0.0.0.0:8080"
		if name == "PORT" {
			want = "a port number"
		}
		s.refuse(name, value, want)
	}
	return addr
}

var headerName = regexp.MustCompile(`^[A-Za-z0-9-]*$`)

func (s *settings) header(name string) string {
	v := s.get(name)
	if !headerName.MatchString(v) {
		s.refuse(name, v, "the name of a header like X-Forwarded-For")
	}
	return v
}

func (s *settings) pushRelay() string {
	if strings.EqualFold(s.get("ARZA_PUSH_RELAY"), "off") {
		return "off"
	}
	if v := s.url("ARZA_PUSH_RELAY"); v != "" {
		return v
	}
	return "https://push.arza.app"
}

func (s *settings) s3() storage.S3Config {
	c := storage.S3Config{
		Endpoint:           strings.TrimRight(s.get("ARZA_S3_ENDPOINT"), "/"),
		Region:             s.get("ARZA_S3_REGION"),
		Bucket:             s.get("ARZA_S3_BUCKET"),
		AccessKeyID:        s.get("ARZA_S3_ACCESS_KEY_ID"),
		SecretAccessKey:    s.secret("ARZA_S3_SECRET_ACCESS_KEY"),
		SnapshotPassphrase: s.secret("ARZA_SNAPSHOT_PASSPHRASE"),
	}
	needed := map[string]string{"ARZA_S3_BUCKET": c.Bucket, "ARZA_S3_ACCESS_KEY_ID": c.AccessKeyID, "ARZA_S3_SECRET_ACCESS_KEY": c.SecretAccessKey}
	var missing []string
	for name, v := range needed {
		if v == "" {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 && (len(missing) < len(needed) || c.Endpoint != "") {
		s.wrong = append(s.wrong, fmt.Errorf("the storage bucket is only partly set up: %s missing. Set it, or remove every ARZA_S3_ setting to keep everything in the data folder", strings.Join(missing, " and ")))
	}
	if endpoint := c.Endpoint; endpoint != "" {
		if !strings.Contains(endpoint, "://") {
			endpoint = "https://" + endpoint
		}
		if u, err := url.Parse(endpoint); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.Path != "" {
			s.refuse("ARZA_S3_ENDPOINT", c.Endpoint, "an address like https://s3.example.com, without the bucket's name")
		}
	}
	return c
}

func (s *settings) unknown() []string {
	var out []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "ARZA_") && !slices.Contains(s.known, name) {
			out = append(out, name+" isn't a setting Arza has")
		}
	}
	slices.Sort(out)
	return out
}

func loadDotEnv(path string) (unread []string, err error) {
	named := path != ""
	if !named {
		path = ".env"
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) && !named {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the settings file: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" || strings.ContainsAny(k, " \t") {
			unread = append(unread, fmt.Sprintf("line %d of %s isn't NAME=value", n, path))
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			if err := os.Setenv(k, v); err != nil {
				return nil, fmt.Errorf("line %d of %s: %w", n, path, err)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read the settings file %s: %w", path, err)
	}
	return unread, nil
}
