package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func load(t *testing.T, env map[string]string, file string) (Config, error) {
	t.Helper()
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "ARZA_") || name == "PORT" {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.env")
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARZA_ENV_FILE", path)
	for line := range strings.Lines(file) {
		if name, _, ok := strings.Cut(line, "="); ok {
			t.Setenv(strings.TrimSpace(name), "")
		}
	}
	for name, v := range env {
		t.Setenv(name, v)
	}
	return Load()
}

func TestABadSettingStopsTheStartAndSaysWhich(t *testing.T) {
	bucket := map[string]string{"ARZA_S3_BUCKET": "library", "ARZA_S3_ACCESS_KEY_ID": "id", "ARZA_S3_SECRET_ACCESS_KEY": "secret"}
	with := func(name, value string) map[string]string {
		out := map[string]string{name: value}
		if strings.HasPrefix(name, "ARZA_S3_") {
			for k, v := range bucket {
				if k != name {
					out[k] = v
				}
			}
		}
		return out
	}
	for _, c := range []struct{ name, value, says string }{
		{"ARZA_PUSH_RELAY", "https://push arza app", `ARZA_PUSH_RELAY is "https://push arza app"`},
		{"ARZA_PUSH_RELAY", "push.arza.app", `ARZA_PUSH_RELAY is "push.arza.app"`},
		{"ARZA_PUBLIC_URL", "arza.example.com", "ARZA_PUBLIC_URL is"},
		{"ARZA_RELEASES_URL", "ftp://example.com", "ARZA_RELEASES_URL is"},
		{"ARZA_ADDR", "8080", "ARZA_ADDR is"},
		{"PORT", "http", "PORT is"},
		{"ARZA_ALLOW_PRIVATE_NETWORK", "yes please", "ARZA_ALLOW_PRIVATE_NETWORK is"},
		{"ARZA_CLIENT_IP_HEADER", "X-Forwarded-For:", "ARZA_CLIENT_IP_HEADER is"},
		{"ARZA_S3_BUCKET", "", "ARZA_S3_BUCKET missing"},
		{"ARZA_S3_SECRET_ACCESS_KEY", "", "ARZA_S3_SECRET_ACCESS_KEY missing"},
		{"ARZA_S3_ENDPOINT", "https://s3.example.com/library", "without the bucket's name"},
	} {
		_, err := load(t, with(c.name, c.value), "")
		if err == nil || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s=%q: %v", c.name, c.value, err)
		}
	}
}

func TestSettingsComeFromTheEnvironmentAndTheFile(t *testing.T) {
	cfg, err := load(t, map[string]string{
		"PORT": "9000", "ARZA_PUSH_RELAY": "off", "ARZA_PUBLIC_URL": "https://arza.example.com/", "ARZA_ALLOW_PRIVATE_NETWORK": "TRUE", "ARZA_S3_BUKCET": "typo",
	}, "# a comment\nPORT=1\nARZA_S3_BUCKET=\"library\"\nARZA_S3_ACCESS_KEY_ID='id'\nARZA_S3_SECRET_ACCESS_KEY=secret\nARZA_S3_ENDPOINT=s3.example.com\nexport ARZA_ADDR=1.2.3.4:5\nnonsense\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "0.0.0.0:9000" || cfg.PushRelay != "off" || cfg.PublicURL != "https://arza.example.com" || !cfg.AllowPrivateNetwork {
		t.Errorf("read %+v", cfg)
	}
	if cfg.S3.Bucket != "library" || cfg.S3.AccessKeyID != "id" || cfg.S3.Endpoint != "s3.example.com" {
		t.Errorf("read the bucket as %+v", cfg.S3)
	}
	file := os.Getenv("ARZA_ENV_FILE")
	want := []string{"line 7 of " + file + " isn't NAME=value", "line 8 of " + file + " isn't NAME=value", "ARZA_S3_BUKCET isn't a setting Arza has"}
	if !slices.Equal(cfg.Unused, want) {
		t.Errorf("it names %q as unused, want %q", cfg.Unused, want)
	}
}

func TestASettingsFileThatIsNamedHasToBeThere(t *testing.T) {
	t.Setenv("ARZA_ENV_FILE", filepath.Join(t.TempDir(), "nope.env"))
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "nope.env") {
		t.Fatalf("a missing settings file answers %v", err)
	}
}
