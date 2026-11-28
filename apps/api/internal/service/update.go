package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type UpdateStatusFile struct {
	Status  string    `json:"status"`
	Version string    `json:"version,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

type UpdateInfo struct {
	CurrentVersion  string            `json:"current_version"`
	LatestVersion   string            `json:"latest_version,omitempty"`
	ReleaseURL      string            `json:"release_url,omitempty"`
	UpdateAvailable bool              `json:"update_available"`
	Managed         bool              `json:"managed"`
	LastStatus      *UpdateStatusFile `json:"last_status,omitempty"`
	CheckError      string            `json:"check_error,omitempty"`
}

func (s *Service) SetUpdateTrigger(fn func()) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	s.updateTrigger = fn
}

func (s *Service) readUpdateStatus() *UpdateStatusFile {
	b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "update-status.json"))
	if err != nil {
		return nil
	}
	var st UpdateStatusFile
	if err := json.Unmarshal(b, &st); err != nil {
		return nil
	}
	return &st
}

func (s *Service) writeUpdateStatus(st UpdateStatusFile) {
	st.At = time.Now().UTC()
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(s.cfg.DataDir, "update-status.json"), b, 0o600)
}

func normVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func (s *Service) CheckUpdate(ctx context.Context, currentVersion string, refresh bool) (*UpdateInfo, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	managed := os.Getenv("ARZA_MANAGED") == "1" && strings.TrimSpace(os.Getenv("ARZA_LAUNCHER_PUBKEY")) != ""

	s.updateMu.Lock()
	if !refresh && s.updateCache != nil && time.Since(s.updateCheckedAt) < 10*time.Minute {
		cached := *s.updateCache
		s.updateMu.Unlock()
		cached.CurrentVersion = currentVersion
		cached.Managed = managed
		cached.LastStatus = s.readUpdateStatus()
		return &cached, nil
	}
	s.updateMu.Unlock()

	info := &UpdateInfo{
		CurrentVersion: currentVersion,
		Managed:        managed,
		LastStatus:     s.readUpdateStatus(),
	}

	apiURL := os.Getenv("ARZA_RELEASES_URL")
	if apiURL == "" {
		apiURL = "https://api.github.com/repos/hrayki/arza/releases/latest"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "Arza/"+currentVersion)
		client := &http.Client{Timeout: 10 * time.Second}
		res, rerr := client.Do(req)
		if rerr != nil {
			info.CheckError = rerr.Error()
		} else {
			defer res.Body.Close()
			if res.StatusCode == http.StatusOK {
				var rel struct {
					TagName    string `json:"tag_name"`
					HTMLURL    string `json:"html_url"`
					Draft      bool   `json:"draft"`
					Prerelease bool   `json:"prerelease"`
				}
				if derr := json.NewDecoder(res.Body).Decode(&rel); derr == nil && !rel.Draft && !rel.Prerelease && rel.TagName != "" {
					info.LatestVersion = rel.TagName
					info.ReleaseURL = rel.HTMLURL
					cur := normVersion(currentVersion)
					lat := normVersion(rel.TagName)
					info.UpdateAvailable = cur != "" && cur != "dev" && lat != "" && lat != cur
				}
			} else if res.StatusCode != http.StatusNotFound {
				info.CheckError = fmt.Sprintf("release check returned HTTP %d", res.StatusCode)
			}
		}
	}

	s.updateMu.Lock()
	copyInfo := *info
	s.updateCache = &copyInfo
	s.updateCheckedAt = time.Now()
	s.updateMu.Unlock()
	return info, nil
}

func (s *Service) TriggerUpdate(ctx context.Context) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	if os.Getenv("ARZA_MANAGED") != "1" || strings.TrimSpace(os.Getenv("ARZA_LAUNCHER_PUBKEY")) == "" {
		return domain.Invalid("update", "in-app updates require running inside the signed Arza launcher image")
	}
	s.updateMu.Lock()
	trigger := s.updateTrigger
	s.updateMu.Unlock()
	if trigger == nil {
		return domain.Invalid("update", "update trigger is not available")
	}
	s.writeUpdateStatus(UpdateStatusFile{Status: "updating"})
	go func() {
		time.Sleep(250 * time.Millisecond)
		trigger()
	}()
	return nil
}
