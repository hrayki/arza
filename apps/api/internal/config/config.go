package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/storage"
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
	S3                  storage.S3Config
}

func Load() Config {
	envFile := os.Getenv("ARZA_ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	loadDotEnv(envFile)

	addr := os.Getenv("ARZA_ADDR")
	if addr == "" {
		if port := os.Getenv("PORT"); port != "" {
			addr = "0.0.0.0:" + port
		} else {
			addr = "127.0.0.1:7700"
		}
	}
	dataDir := os.Getenv("ARZA_DATA_DIR")
	if dataDir == "" {
		dataDir = "./arza-data"
	}
	dataDir, _ = filepath.Abs(dataDir)

	pushRelay := os.Getenv("ARZA_PUSH_RELAY")
	if pushRelay == "" {
		pushRelay = "https://push.arza.app"
	}

	releasesURL := os.Getenv("ARZA_RELEASES_URL")
	if releasesURL == "" {
		releasesURL = "https://api.github.com/repos/hrayki/arza/releases/latest"
	}

	return Config{
		Addr:                addr,
		PublicURL:           strings.TrimRight(os.Getenv("ARZA_PUBLIC_URL"), "/"),
		DataDir:             dataDir,
		ClientIPHeader:      os.Getenv("ARZA_CLIENT_IP_HEADER"),
		LogFormat:           os.Getenv("ARZA_LOG_FORMAT"),
		PushRelay:           pushRelay,
		AllowPrivateNetwork: strings.EqualFold(os.Getenv("ARZA_ALLOW_PRIVATE_NETWORK"), "true") || os.Getenv("ARZA_ALLOW_PRIVATE_NETWORK") == "1",
		ReleasesURL:         releasesURL,
		S3: storage.S3Config{
			Endpoint:           os.Getenv("ARZA_S3_ENDPOINT"),
			Region:             os.Getenv("ARZA_S3_REGION"),
			Bucket:             os.Getenv("ARZA_S3_BUCKET"),
			AccessKeyID:        os.Getenv("ARZA_S3_ACCESS_KEY_ID"),
			SecretAccessKey:    os.Getenv("ARZA_S3_SECRET_ACCESS_KEY"),
			SnapshotPassphrase: os.Getenv("ARZA_SNAPSHOT_PASSPHRASE"),
		},
	}
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
