package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

type UpdateInfo struct {
	CurrentVersion  string          `json:"current_version"`
	LatestVersion   string          `json:"latest_version,omitempty"`
	ReleaseURL      string          `json:"release_url,omitempty"`
	UpdateAvailable bool            `json:"update_available"`
	Managed         bool            `json:"managed"`
	LastStatus      *updater.Status `json:"last_status,omitempty"`
	CheckError      string          `json:"check_error,omitempty"`
}

const interruptedAfter = 10 * time.Minute

func (s *Service) SetUpdateTrigger(fn func()) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	s.updateTrigger = fn
}

func (s *Service) lastUpdate() *updater.Status {
	st, err := updater.ReadStatus(s.cfg.DataDir)
	if err != nil {
		s.log.Warn("read how the last update went", "err", err)
	}
	if st != nil && st.Status == updater.Updating && time.Since(st.At) > interruptedAfter {
		st.Status, st.Error = updater.Failed, "it was interrupted"
	}
	return st
}

func (s *Service) CheckUpdate(ctx context.Context, currentVersion string, refresh bool) (*UpdateInfo, error) {
	if _, err := access.Owner(ctx); err != nil {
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
	if _, err := access.Asker(ctx); err != nil {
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
	s.updateMu.Lock()
	var info UpdateInfo
	fresh := !refresh && s.updateCache != nil && time.Since(s.updateCheckedAt) < 10*time.Minute
	if fresh {
		info = *s.updateCache
	}
	s.updateMu.Unlock()
	if !fresh {
		info = s.askForRelease(ctx, currentVersion)
		s.updateMu.Lock()
		kept := info
		s.updateCache, s.updateCheckedAt = &kept, time.Now()
		s.updateMu.Unlock()
	}
	info.CurrentVersion, info.Managed, info.LastStatus = currentVersion, s.cfg.CanUpdate, s.lastUpdate()
	return &info, nil
}

func (s *Service) askForRelease(ctx context.Context, currentVersion string) UpdateInfo {
	rel, err := updater.Latest(ctx, s.cfg.ReleasesURL, "Arza/"+currentVersion)
	switch {
	case err != nil:
		return UpdateInfo{CheckError: outside(err).Error()}
	case rel == nil:
		return UpdateInfo{}
	}
	return UpdateInfo{LatestVersion: rel.Version, ReleaseURL: rel.Page, UpdateAvailable: updater.Newer(rel.Version, currentVersion)}
}

func (s *Service) TriggerUpdate(ctx context.Context) error {
	if _, err := access.Owner(ctx); err != nil {
		return err
	}
	to := ""
	s.updateMu.Lock()
	if s.updateCache != nil {
		to = s.updateCache.LatestVersion
	}
	s.updateMu.Unlock()
	return s.startUpdate(ctx, "", to)
}

var ErrAIUpdatesOff = domain.Refuse(domain.NotAllowed, `installing updates from an AI client is off; the owner can turn on "AI clients can install updates" in Settings → Updates`)

func (s *Service) ApplyUpdate(ctx context.Context, currentVersion string) (*UpdateInfo, error) {
	who, err := access.Writer(ctx)
	if err != nil {
		return nil, err
	}
	if !who.IsOwner() && !s.GetSettingBool(ctx, "allow_ai_updates") {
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
	if err := s.startUpdate(ctx, currentVersion, info.LatestVersion); err != nil {
		return nil, err
	}
	return info, nil
}

func (s *Service) updateBlocker() error {
	if !s.cfg.CanUpdate {
		return domain.Invalid("update", "in-app updates require running inside the signed Arza launcher image")
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.updateTrigger == nil {
		return domain.Invalid("update", "update trigger is not available")
	}
	return nil
}

func (s *Service) startUpdate(ctx context.Context, from, to string) error {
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
	if err := s.library.Change(ctx, func(tx *store.Tx) error { return tx.Record(ctx, nil, "started", changes) }); err != nil {
		return err
	}
	s.publish("activity", uuid.Nil, nil, "started")
	if err := updater.WriteStatus(s.cfg.DataDir, updater.Status{Status: updater.Updating, Version: to}); err != nil {
		s.log.Warn("note that an update started", "err", err)
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		trigger()
	}()
	return nil
}
