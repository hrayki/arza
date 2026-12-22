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
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	FileLinkTTL      = 10 * time.Minute
	MaxLinkUpload    = 250 << 20
	FileLinkPath     = "/api/v1/file-links/"
	fileLinkDownload = "download"
	fileLinkUpload   = "upload"
)

var ErrFileLinkGone = domain.Refuse(domain.Gone, "this link has expired or was already used")

type FileLinkInfo struct {
	URL       string    `json:"url"`
	Method    string    `json:"method"`
	ExpiresAt time.Time `json:"expires_at"`
	MaxBytes  int64     `json:"max_bytes,omitempty"`
}

func (s *Service) mintFileLink(ctx context.Context, l store.FileLink, title string) (*FileLinkInfo, error) {
	who, err := access.Asker(ctx)
	if err != nil {
		return nil, err
	}
	if s.cfg.PublicURL == "" {
		return nil, domain.Invalid("link", "file links need ARZA_PUBLIC_URL set to this server's public address")
	}
	raw, hash, err := auth.RandomToken("arz_fl_")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	l.Actor, l.CreatedAt, l.ExpiresAt = who.Actor, now, now.Add(FileLinkTTL)
	action := "shared"
	if l.Kind == fileLinkUpload {
		action = "requested"
	}
	err = s.library.Server(ctx, func(tx *store.Admin) error {
		if !who.IsOwner() {
			tok, err := tx.GetAPIToken(ctx, who.Actor.ID)
			if err != nil {
				return unauthorized(err)
			}
			if tok.ExpiresAt != nil && tok.ExpiresAt.Before(l.ExpiresAt) {
				l.ExpiresAt = *tok.ExpiresAt
			}
		}
		if err := tx.InsertFileLink(ctx, hash, l); err != nil {
			return err
		}
		mine := tx.As(who)
		changes := map[string]any{"type": "file", "title": title, "link": l.Kind, "expires_at": l.ExpiresAt.Format(time.RFC3339)}
		if l.EntityID != nil {
			if _, err := mine.GetEntity(ctx, *l.EntityID, false); err != nil {
				return err
			}
			changes["target"] = l.EntityID.String()
		}
		return mine.Record(ctx, nil, action, changes)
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
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "file" {
		return nil, domain.Invalid("id", "item is not a file")
	}
	return s.mintFileLink(ctx, store.FileLink{Kind: fileLinkDownload, EntityID: &id}, e.Title)
}

func (s *Service) FileUploadLink(ctx context.Context, folderID *uuid.UUID, name string) (*FileLinkInfo, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.Invalid("name", "filename is required")
	}
	name = cleanFileName(name)
	if err := s.canUploadTo(ctx, FilePlace{FolderID: folderID}); err != nil {
		return nil, err
	}
	return s.mintFileLink(ctx, store.FileLink{Kind: fileLinkUpload, EntityID: folderID, Name: name, MaxBytes: MaxLinkUpload}, name)
}

type openLink struct {
	store.FileLink
	hash []byte
	as   context.Context
}

func (s *Service) openFileLink(ctx context.Context, raw, kind string) (*openLink, error) {
	hash := auth.HashToken(raw)
	link := &openLink{hash: hash}
	err := s.library.Server(ctx, func(tx *store.Admin) error {
		l, err := tx.GetFileLink(ctx, hash)
		if err != nil {
			return err
		}
		if l.Kind != kind || l.UsedAt != nil || !time.Now().Before(l.ExpiresAt) {
			return domain.ErrNotFound
		}
		acc, err := tx.GetAccount(ctx)
		if err != nil {
			return err
		}
		who := ownerPrincipal(acc)
		if l.Actor.Kind != domain.ActorUser {
			tok, err := tx.GetAPIToken(ctx, l.Actor.ID)
			if err != nil {
				return err
			}
			who = clientPrincipal(acc, tok)
		}
		if kind == fileLinkUpload && !who.CanWrite {
			return domain.ErrNotFound
		}
		link.FileLink, link.as = *l, domain.WithPrincipal(ctx, who)
		return nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil, ErrFileLinkGone
	}
	return link, err
}

func (s *Service) claimFileLink(ctx context.Context, link *openLink, also func(tx *store.Tx) error) error {
	who, err := access.Asker(link.as)
	if err != nil {
		return err
	}
	return s.library.Server(ctx, func(tx *store.Admin) error {
		if ok, err := tx.ClaimFileLink(ctx, link.hash, time.Now().UTC()); err != nil {
			return err
		} else if !ok {
			return ErrFileLinkGone
		}
		return also(tx.As(who))
	})
}

func (s *Service) OpenFileLink(ctx context.Context, raw string, use bool) (*FileBlob, error) {
	link, err := s.openFileLink(ctx, raw, fileLinkDownload)
	if err != nil {
		return nil, err
	}
	if link.EntityID == nil {
		return nil, ErrFileLinkGone
	}
	blob, err := s.FileVariant(link.as, *link.EntityID, "content")
	if err != nil || !use {
		return blob, err
	}
	if err := s.claimFileLink(ctx, link, func(tx *store.Tx) error {
		return tx.Record(ctx, nil, "downloaded",
			map[string]any{"type": "file", "title": blob.Name, "target": link.EntityID.String(), "link": fileLinkDownload})
	}); err != nil {
		blob.Body.Close()
		return nil, err
	}
	s.publish("activity", uuid.Nil, nil, "downloaded")
	return blob, nil
}

func (s *Service) UseUploadLink(ctx context.Context, raw string, r io.Reader, size int64) (*domain.Entity, error) {
	link, err := s.openFileLink(ctx, raw, fileLinkUpload)
	if err != nil {
		return nil, err
	}
	if size > link.MaxBytes {
		return nil, domain.Invalid("file", "the file is larger than %d MB", link.MaxBytes>>20)
	}
	if err := s.claimFileLink(ctx, link, func(*store.Tx) error { return nil }); err != nil {
		return nil, err
	}
	e, _, err := s.uploadFile(link.as, link.Name, "", r, size, FilePlace{FolderID: link.EntityID}, dedupeInFolder)
	if err != nil {
		later := context.WithoutCancel(ctx)
		if err := s.library.Server(later, func(tx *store.Admin) error { return tx.ReleaseFileLink(later, link.hash) }); err != nil {
			s.log.Warn("release an upload link", "err", err)
		}
		return nil, err
	}
	return e, nil
}
