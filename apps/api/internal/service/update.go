package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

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
	LauncherOld     bool              `json:"launcher_old,omitempty"`
	LastStatus      *UpdateStatusFile `json:"last_status,omitempty"`
	CheckError      string            `json:"check_error,omitempty"`
}

const interruptedAfter = 10 * time.Minute

func launcher() (managed, old bool) {
	if os.Getenv("ARZA_MANAGED") != "1" || strings.TrimSpace(os.Getenv("ARZA_LAUNCHER_PUBKEY")) == "" {
		return false, false
	}
	if !strings.Contains(os.Getenv("ARZA_LAUNCHER_SIGNATURES"), "ml-dsa-87") {
		return false, true
	}
	return true, false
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
	if st.Status == "updating" && time.Since(st.At) > interruptedAfter {
		st.Status = "error"
		st.Error = "it was interrupted"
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

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	core, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(v), "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func newerVersion(latest, current string) bool {
	l, ok1 := parseSemver(latest)
	c, ok2 := parseSemver(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func (s *Service) CheckUpdate(ctx context.Context, currentVersion string, refresh bool) (*UpdateInfo, error) {
	if _, err := owner(ctx); err != nil {
		return nil, err
	}
	return s.checkUpdate(ctx, currentVersion, refresh)
}

type UpdateCheck struct {
	*UpdateInfo
	CanUpdate    bool   `json:"can_update"`
	WhyNot       string `json:"why_not,omitempty"`
	ApplyAllowed bool   `json:"apply_allowed"`
}

func (s *Service) CheckUpdateForAI(ctx context.Context, currentVersion string) (*UpdateCheck, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	info, err := s.checkUpdate(ctx, currentVersion, false)
	if err != nil {
		return nil, err
	}
	out := &UpdateCheck{UpdateInfo: info, CanUpdate: true, ApplyAllowed: s.GetSettingBool(ctx, "allow_ai_updates")}
	if err := s.updateBlocker(); err != nil {
		out.CanUpdate, out.WhyNot = false, err.Error()
		var ve *domain.ValidationError
		if errors.As(err, &ve) {
			out.WhyNot = ve.Message
		}
	}
	return out, nil
}

func (s *Service) checkUpdate(ctx context.Context, currentVersion string, refresh bool) (*UpdateInfo, error) {
	managed, old := launcher()

	s.updateMu.Lock()
	if !refresh && s.updateCache != nil && time.Since(s.updateCheckedAt) < 10*time.Minute {
		cached := *s.updateCache
		s.updateMu.Unlock()
		cached.CurrentVersion = currentVersion
		cached.Managed = managed
		cached.LauncherOld = old
		cached.LastStatus = s.readUpdateStatus()
		return &cached, nil
	}
	s.updateMu.Unlock()

	info := &UpdateInfo{
		CurrentVersion: currentVersion,
		Managed:        managed,
		LauncherOld:    old,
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
					info.UpdateAvailable = newerVersion(rel.TagName, currentVersion)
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
	p, err := owner(ctx)
	if err != nil {
		return err
	}
	to := ""
	s.updateMu.Lock()
	if s.updateCache != nil {
		to = s.updateCache.LatestVersion
	}
	s.updateMu.Unlock()
	return s.startUpdate(ctx, p, "", to)
}

var ErrAIUpdatesOff = errors.New(`installing updates from an AI client is off; the owner can turn on "AI clients can install updates" in Settings → Updates`)

func (s *Service) ApplyUpdate(ctx context.Context, currentVersion string) (*UpdateInfo, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if p.IsAI() && !s.GetSettingBool(ctx, "allow_ai_updates") {
		return nil, ErrAIUpdatesOff
	}
	if err := s.updateBlocker(); err != nil {
		return nil, err
	}
	info, err := s.checkUpdate(ctx, currentVersion, true)
	if err != nil {
		return nil, err
	}
	if !info.UpdateAvailable {
		if info.CheckError != "" {
			return nil, domain.Invalid("update", "couldn't check for a newer release: %s", info.CheckError)
		}
		return nil, domain.Invalid("update", "no newer release than %s is available", currentVersion)
	}
	if err := s.startUpdate(ctx, p, currentVersion, info.LatestVersion); err != nil {
		return nil, err
	}
	return info, nil
}

func (s *Service) updateBlocker() error {
	managed, old := launcher()
	if old {
		return domain.Invalid("update", "this container image's launcher is too old to check a release's signatures; pull the current image to update")
	}
	if !managed {
		return domain.Invalid("update", "in-app updates require running inside the signed Arza launcher image")
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.updateTrigger == nil {
		return domain.Invalid("update", "update trigger is not available")
	}
	return nil
}

func (s *Service) startUpdate(ctx context.Context, p domain.Principal, from, to string) error {
	if err := s.updateBlocker(); err != nil {
		return err
	}
	s.updateMu.Lock()
	trigger := s.updateTrigger
	s.updateMu.Unlock()
	title := "Update"
	if to != "" {
		title = "Update to " + to
	}
	changes := map[string]any{"type": "update", "title": title}
	if from != "" {
		changes["from"] = from
	}
	if to != "" {
		changes["to"] = to
	}
	if err := s.store.Q().RecordActivity(ctx, domain.Activity{
		ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
		Action: "started", Changes: changes,
	}); err != nil {
		return err
	}
	s.publish("activity", uuid.Nil, nil, "started")
	s.writeUpdateStatus(UpdateStatusFile{Status: "updating"})
	go func() {
		time.Sleep(250 * time.Millisecond)
		trigger()
	}()
	return nil
}
