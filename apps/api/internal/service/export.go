package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type ExportManifest struct {
	Version    int               `json:"version"`
	ExportedAt time.Time         `json:"exported_at"`
	Entities   []domain.Entity   `json:"entities"`
	Relations  []domain.Relation `json:"relations"`
	Settings   map[string]any    `json:"settings"`
}

func (s *Service) ExportZip(ctx context.Context, w io.Writer) error {
	if _, err := principal(ctx); err != nil {
		return err
	}
	entities, err := s.store.Q().AllEntitiesForExport(ctx)
	if err != nil {
		return err
	}
	var allRels []domain.Relation
	seenRel := map[uuid.UUID]bool{}
	for _, e := range entities {
		rels, _ := s.store.Q().ListRelations(ctx, e.ID)
		for _, r := range rels {
			if !seenRel[r.ID] {
				seenRel[r.ID] = true
				allRels = append(allRels, r)
			}
		}
	}
	settings, _ := s.GetSettings(ctx)
	manifest := ExportManifest{
		Version:    2,
		ExportedAt: time.Now().UTC(),
		Entities:   entities,
		Relations:  allRels,
		Settings:   settings,
	}

	zw := zip.NewWriter(w)
	defer zw.Close()

	mf, err := zw.Create("manifest.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(mf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(manifest); err != nil {
		return err
	}

	for _, e := range entities {
		if e.Type == "article" {
			if html, err := s.store.Q().GetArticleCopy(ctx, e.ID); err == nil && html != "" {
				if f, err := zw.Create(fmt.Sprintf("articles/%s.html", e.ID)); err == nil {
					_, _ = io.WriteString(f, html)
				}
			}
		}
		if e.Type == "file" {
			key, _ := e.Metadata["key"].(string)
			if key == "" {
				continue
			}
			rc, _, err := s.storage.Files().Get(ctx, key)
			if err != nil {
				continue
			}
			if f, err := zw.Create("blobs/" + key); err == nil {
				_, _ = io.Copy(f, rc)
			}
			rc.Close()
		}
	}
	return nil
}

var importedFileKey = regexp.MustCompile(`^files/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/(original|thumb|preview)(\.[^/\\\x00]{1,64})?$`)

func (s *Service) ImportZip(ctx context.Context, r io.ReaderAt, size int64) (int, error) {
	p, err := writer(ctx)
	if err != nil {
		return 0, err
	}
	if p.IsAI() {
		return 0, domain.ErrForbidden
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return 0, fmt.Errorf("open export zip: %w", err)
	}
	var manifest ExportManifest
	articles := map[string]string{}
	for _, f := range zr.File {
		switch {
		case f.Name == "manifest.json":
			rc, err := f.Open()
			if err != nil {
				return 0, err
			}
			err = json.NewDecoder(rc).Decode(&manifest)
			rc.Close()
			if err != nil {
				return 0, fmt.Errorf("decode manifest: %w", err)
			}
		case len(f.Name) > 9 && f.Name[:9] == "articles/":
			rc, err := f.Open()
			if err == nil {
				b, _ := io.ReadAll(rc)
				rc.Close()
				id := f.Name[9 : len(f.Name)-5]
				articles[id] = string(b)
			}
		case len(f.Name) > 6 && f.Name[:6] == "blobs/":
			key := f.Name[6:]
			if !importedFileKey.MatchString(key) {
				continue
			}
			rc, err := f.Open()
			if err == nil {
				data, _ := io.ReadAll(rc)
				rc.Close()
				_ = s.storage.Files().Put(ctx, key, data, "application/octet-stream")
			}
		}
	}

	imported := 0
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		for _, e := range manifest.Entities {
			if e.Type == "file_folder" && e.Metadata["builtin"] != nil {
				if existing, err := q.BuiltinFolder(ctx, fmt.Sprint(e.Metadata["builtin"])); err == nil {
					_ = existing
					continue
				}
			}
			if _, err := q.GetEntity(ctx, e.ID, true); err == nil {
				continue
			}
			if _, err := domain.LookupType(e.Type); err != nil {
				continue
			}
			ent := e
			if ent.Type == "file" {
				for _, field := range []string{"key", "thumb", "preview"} {
					if k, ok := ent.Metadata[field].(string); ok && !importedFileKey.MatchString(k) {
						delete(ent.Metadata, field)
					}
				}
			}
			if err := q.InsertEntity(ctx, &ent); err != nil {
				return err
			}
			if html, ok := articles[e.ID.String()]; ok {
				_ = q.PutArticleCopy(ctx, e.ID, html)
			}
			imported++
		}
		for _, rel := range manifest.Relations {
			_ = q.UpsertRelation(ctx, rel.SourceID, rel.TargetID, rel.Type, rel.Label, rel.Position)
		}
		return nil
	})
	return imported, err
}

func (s *Service) ExportZipBytes(ctx context.Context) ([]byte, error) {
	var buf bytes.Buffer
	if err := s.ExportZip(ctx, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
