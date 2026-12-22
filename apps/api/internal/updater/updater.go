package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/hrayki/arza/apps/api/internal/datadir"
)

const (
	ExitCode    = 42
	ReleasesURL = "https://api.github.com/repos/hrayki/arza/releases/latest"
)

type State string

const (
	Updating State = "updating"
	Updated  State = "updated"
	Failed   State = "error"
)

func (State) Values() []string { return []string{string(Updating), string(Updated), string(Failed)} }

type Status struct {
	Status  State     `json:"status"`
	Version string    `json:"version,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

func statusFile(dataDir string) string { return filepath.Join(dataDir, "update-status.json") }

func ReadStatus(dataDir string) (*Status, error) {
	b, err := os.ReadFile(statusFile(dataDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st Status
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("%s: %w", statusFile(dataDir), err)
	}
	return &st, nil
}

func WriteStatus(dataDir string, st Status) error {
	st.At = time.Now().UTC()
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return datadir.Write(statusFile(dataDir), b)
}

type Release struct {
	Version    string  `json:"tag_name"`
	Page       string  `json:"html_url"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

func Latest(ctx context.Context, releasesURL, userAgent string) (*Release, error) {
	if releasesURL == "" {
		releasesURL = ReleasesURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, nil
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	var rel Release
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("%s didn't answer with a release", req.URL.Host)
	}
	if rel.Draft || rel.Prerelease {
		return nil, nil
	}
	return &rel, nil
}

func parse(v string) string {
	v = "v" + strings.TrimPrefix(strings.TrimSpace(v), "v")
	if !semver.IsValid(v) || strings.Count(strings.SplitN(v, "-", 2)[0], ".") != 2 {
		return ""
	}
	return v
}

func Newer(a, b string) bool {
	va, vb := parse(a), parse(b)
	return va != "" && vb != "" && semver.Compare(va, vb) > 0
}

func Same(a, b string) bool {
	va, vb := parse(a), parse(b)
	return va != "" && vb != "" && semver.Compare(va, vb) == 0
}
