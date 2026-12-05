package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	FileLinkTTL      = 10 * time.Minute
	MaxLinkUpload    = 250 << 20
	FileLinkPath     = "/api/v1/file-links/"
	fileLinkDownload = "download"
	fileLinkUpload   = "upload"
)

var ErrFileLinkGone = errors.New("this link has expired or was already used")

type FileLinkInfo struct {
	URL       string    `json:"url"`
	Method    string    `json:"method"`
	ExpiresAt time.Time `json:"expires_at"`
	MaxBytes  int64     `json:"max_bytes,omitempty"`
}

func (s *Service) mintFileLink(ctx context.Context, p domain.Principal, l store.FileLink, title string, target *uuid.UUID) (*FileLinkInfo, error) {
	if s.cfg.PublicURL == "" {
		return nil, domain.Invalid("link", "file links need ARZA_PUBLIC_URL set to this server's public address")
	}
	raw, hash, err := auth.RandomToken("arz_fl_")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	l.Actor, l.CreatedAt, l.ExpiresAt = p.Actor, now, now.Add(FileLinkTTL)
	changes := map[string]any{"type": "file", "title": title, "link": l.Kind, "expires_at": l.ExpiresAt.Format(time.RFC3339)}
	if target != nil {
		changes["target"] = target.String()
	}
	action := "shared"
	if l.Kind == fileLinkUpload {
		action = "requested"
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if err := q.InsertFileLink(ctx, hash, l); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action: action, Changes: changes,
		})
	})
	if err != nil {
		return nil, err
	}
	s.publish("activity", uuid.Nil, nil, action)
	info := &FileLinkInfo{URL: s.cfg.PublicURL + FileLinkPath + raw, Method: "GET", ExpiresAt: l.ExpiresAt}
	if l.Kind == fileLinkUpload {
		info.Method, info.MaxBytes = "PUT", l.MaxBytes
	}
	return info, nil
}

func (s *Service) FileDownloadLink(ctx context.Context, id uuid.UUID) (*FileLinkInfo, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "item is not a file")
	}
	return s.mintFileLink(ctx, p, store.FileLink{Kind: fileLinkDownload, EntityID: &id}, e.Title, &id)
}

func (s *Service) FileUploadLink(ctx context.Context, folderID *uuid.UUID, name string) (*FileLinkInfo, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.Invalid("name", "filename is required")
	}
	name = cleanFileName(name)
	if folderID != nil {
		f, err := s.GetEntity(ctx, *folderID)
		if err != nil {
			return nil, err
		}
		if f.Type != "file_folder" {
			return nil, domain.Invalid("folder_id", "folder not found")
		}
	}
	return s.mintFileLink(ctx, p, store.FileLink{Kind: fileLinkUpload, EntityID: folderID, Name: name, MaxBytes: MaxLinkUpload}, name, folderID)
}

func (s *Service) linkFor(ctx context.Context, raw, kind string) (*store.FileLink, []byte, context.Context, error) {
	hash := auth.HashToken(raw)
	l, err := s.store.Q().GetFileLink(ctx, hash)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, nil, ErrFileLinkGone
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if l.Kind != kind || l.UsedAt != nil || time.Now().After(l.ExpiresAt) {
		return nil, nil, nil, ErrFileLinkGone
	}
	canWrite := false
	if l.Actor.Kind == domain.ActorClient {
		scope, err := s.store.Q().APITokenScope(ctx, l.Actor.ID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, nil, ErrFileLinkGone
		}
		if err != nil {
			return nil, nil, nil, err
		}
		canWrite = scope == "write"
	}
	if kind == fileLinkUpload && !canWrite {
		return nil, nil, nil, ErrFileLinkGone
	}
	acc, err := s.store.Q().GetAccount(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	actx := domain.WithPrincipal(ctx, domain.Principal{Username: acc.Username, Actor: l.Actor, CanWrite: canWrite})
	return l, hash, actx, nil
}

func (s *Service) OpenFileLink(ctx context.Context, raw string, use bool) (*FileBlob, error) {
	l, hash, actx, err := s.linkFor(ctx, raw, fileLinkDownload)
	if err != nil {
		return nil, err
	}
	if l.EntityID == nil {
		return nil, ErrFileLinkGone
	}
	blob, err := s.FileVariant(actx, *l.EntityID, "content")
	if err != nil {
		return nil, err
	}
	if !use {
		return blob, nil
	}
	ok, err := s.store.Q().ClaimFileLink(ctx, hash, time.Now().UTC())
	if err == nil && !ok {
		err = ErrFileLinkGone
	}
	if err == nil {
		err = s.store.Q().RecordActivity(ctx, domain.Activity{
			ActorKind: l.Actor.Kind, ActorID: l.Actor.ID, ActorLabel: l.Actor.Label, Action: "downloaded",
			Changes: map[string]any{"type": "file", "title": blob.Name, "target": l.EntityID.String(), "link": fileLinkDownload},
		})
	}
	if err != nil {
		blob.Body.Close()
		return nil, err
	}
	s.publish("activity", uuid.Nil, nil, "downloaded")
	return blob, nil
}

func (s *Service) UseUploadLink(ctx context.Context, raw string, r io.Reader, size int64) (*domain.Entity, error) {
	l, hash, actx, err := s.linkFor(ctx, raw, fileLinkUpload)
	if err != nil {
		return nil, err
	}
	if size > l.MaxBytes {
		return nil, domain.Invalid("file", "the file is larger than %d MB", l.MaxBytes>>20)
	}
	if ok, err := s.store.Q().ClaimFileLink(ctx, hash, time.Now().UTC()); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrFileLinkGone
	}
	e, _, err := s.uploadFile(actx, l.Name, "", r, size, l.EntityID, dedupeInFolder)
	if err != nil {
		_ = s.store.Q().ReleaseFileLink(context.WithoutCancel(ctx), hash)
		return nil, err
	}
	return e, nil
}
