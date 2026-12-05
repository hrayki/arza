package service

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const exportVersion = 3

type ExportManifest struct {
	Version    int               `json:"version"`
	ExportedAt time.Time         `json:"exported_at"`
	Entities   []domain.Entity   `json:"entities"`
	Relations  []domain.Relation `json:"relations"`
	Settings   map[string]any    `json:"settings"`
}

var fileBlobFields = []string{"key", "thumb", "preview"}

func (s *Service) ExportZip(ctx context.Context, w io.Writer) error {
	if _, err := owner(ctx); err != nil {
		return err
	}
	q := s.store.Q()
	entities, err := q.AllEntitiesForExport(ctx)
	if err != nil {
		return err
	}
	exported := make(map[uuid.UUID]bool, len(entities))
	for _, e := range entities {
		exported[e.ID] = true
	}
	allRels := []domain.Relation{}
	seenRel := map[uuid.UUID]bool{}
	for _, e := range entities {
		rels, err := q.ListRelations(ctx, e.ID)
		if err != nil {
			return err
		}
		for _, r := range rels {
			if !seenRel[r.ID] && exported[r.SourceID] && exported[r.TargetID] {
				seenRel[r.ID] = true
				allRels = append(allRels, r)
			}
		}
	}
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return err
	}
	manifest := ExportManifest{
		Version:    exportVersion,
		ExportedAt: time.Now().UTC(),
		Entities:   entities,
		Relations:  allRels,
		Settings:   settings,
	}

	zw := zip.NewWriter(w)
	mf, err := zw.CreateHeader(&zip.FileHeader{Name: "manifest.json", Method: zip.Deflate, Modified: manifest.ExportedAt})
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
			html, err := q.GetArticleCopy(ctx, e.ID)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if html != "" {
				if err := writeZipEntry(zw, fmt.Sprintf("articles/%s.html", e.ID), strings.NewReader(html)); err != nil {
					return err
				}
			}
		}
		if e.Type != "file" && e.Type != "article" {
			continue
		}
		text, err := q.GetFileText(ctx, e.ID)
		if err != nil {
			return err
		}
		if text != "" {
			if err := writeZipEntry(zw, fmt.Sprintf("texts/%s.txt", e.ID), strings.NewReader(text)); err != nil {
				return err
			}
		}
		for _, field := range fileBlobFields {
			key, _ := e.Metadata[field].(string)
			if !importedFileKey.MatchString(key) {
				continue
			}
			rc, _, err := s.storage.Files().Get(ctx, key)
			if errors.Is(err, media.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("read %s: %w", key, err)
			}
			err = writeZipEntry(zw, "blobs/"+key, rc)
			rc.Close()
			if err != nil {
				return fmt.Errorf("export %s: %w", key, err)
			}
		}
	}
	return zw.Close()
}

func writeZipEntry(zw *zip.Writer, name string, r io.Reader) error {
	method := zip.Deflate
	if strings.HasPrefix(name, "blobs/") {
		method = zip.Store
	}
	f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: time.Now().UTC()})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return err
}

var importedFileKey = regexp.MustCompile(`^files/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/(original|thumb|preview)(-[0-9a-f]{8})?(\.[^/\\\x00]{1,64})?$`)

const maxImportedText = 16 << 20

func zipEntryID(name, dir, ext string) (uuid.UUID, bool) {
	if path.Dir(name) != dir || path.Ext(name) != ext {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSuffix(path.Base(name), ext))
	return id, err == nil
}

func readZipEntry(f *zip.File, limit int64) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit))
	return string(b), err
}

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
		return 0, domain.Invalid("file", "not an Arza export: %v", err)
	}
	var manifestFile *zip.File
	blobs := map[string]*zip.File{}
	articles := map[uuid.UUID]*zip.File{}
	texts := map[uuid.UUID]*zip.File{}
	for _, f := range zr.File {
		switch {
		case f.Name == "manifest.json":
			manifestFile = f
		case strings.HasPrefix(f.Name, "blobs/"):
			blobs[strings.TrimPrefix(f.Name, "blobs/")] = f
		default:
			if id, ok := zipEntryID(f.Name, "articles", ".html"); ok {
				articles[id] = f
			} else if id, ok := zipEntryID(f.Name, "texts", ".txt"); ok {
				texts[id] = f
			}
		}
	}
	if manifestFile == nil {
		return 0, domain.Invalid("file", "not an Arza export: manifest.json is missing")
	}
	var manifest ExportManifest
	rc, err := manifestFile.Open()
	if err != nil {
		return 0, domain.Invalid("file", "not an Arza export: %v", err)
	}
	err = json.NewDecoder(rc).Decode(&manifest)
	rc.Close()
	if err != nil {
		return 0, domain.Invalid("file", "the export's manifest can't be read: %v", err)
	}
	if manifest.Version > exportVersion {
		return 0, domain.Invalid("file", "this export comes from a newer version of Arza; update this server first")
	}

	q := s.store.Q()
	local := map[uuid.UUID]uuid.UUID{}
	var plan []domain.Entity
	planned := map[uuid.UUID]bool{}
	for _, e := range manifest.Entities {
		if e.ID == uuid.Nil || planned[e.ID] {
			continue
		}
		if _, err := domain.LookupType(e.Type); err != nil {
			continue
		}
		if b, ok := e.Metadata["builtin"].(string); ok && e.Type == "file_folder" {
			if existing, err := q.BuiltinFolder(ctx, b); err == nil {
				local[e.ID] = existing.ID
				continue
			}
		}
		if _, err := q.GetEntity(ctx, e.ID, true); err == nil {
			continue
		} else if !errors.Is(err, domain.ErrNotFound) {
			return 0, err
		}
		if e.Properties == nil {
			e.Properties = map[string]any{}
		}
		if e.Metadata == nil {
			e.Metadata = map[string]any{}
		}
		plan = append(plan, e)
		planned[e.ID] = true
	}
	resolve := func(id uuid.UUID) uuid.UUID {
		if l, ok := local[id]; ok {
			return l
		}
		return id
	}

	var written []string
	dropWritten := func() {
		for _, k := range written {
			_ = s.storage.Files().Delete(context.WithoutCancel(ctx), k)
		}
	}
	fileTexts := map[uuid.UUID]string{}
	for i := range plan {
		e := &plan[i]
		if e.Type != "file" && e.Type != "article" {
			continue
		}
		if f, ok := texts[e.ID]; ok {
			text, err := readZipEntry(f, maxImportedText)
			if err != nil {
				dropWritten()
				return 0, domain.Invalid("file", "the export is damaged: %v", err)
			}
			fileTexts[e.ID] = text
		}
		if e.Type != "file" {
			continue
		}
		missing := false
		for _, field := range fileBlobFields {
			key, ok := e.Metadata[field].(string)
			if !ok {
				continue
			}
			f := blobs[key]
			if !importedFileKey.MatchString(key) || !strings.HasPrefix(key, "files/"+e.ID.String()+"/") || f == nil {
				delete(e.Metadata, field)
				missing = true
				continue
			}
			rc, err := f.Open()
			if err == nil {
				err = s.storage.Files().PutStream(ctx, key, rc, "application/octet-stream")
				rc.Close()
			}
			if err != nil {
				dropWritten()
				return 0, fmt.Errorf("import %s: %w", key, err)
			}
			written = append(written, key)
		}
		if missing || manifest.Version < 3 {
			delete(e.Metadata, "thumb")
			delete(e.Metadata, "preview")
			delete(e.Metadata, "indexed")
		}
	}

	err = s.store.InTx(ctx, func(q *store.Queries) error {
		for i := range plan {
			ent := plan[i]
			ent.ParentID = nil
			if err := q.InsertEntity(ctx, &ent); err != nil {
				return fmt.Errorf("import %s %s: %w", ent.Type, ent.ID, err)
			}
			if f, ok := articles[ent.ID]; ok && ent.Type == "article" {
				html, err := readZipEntry(f, maxImportedText)
				if err != nil {
					return domain.Invalid("file", "the export is damaged: %v", err)
				}
				if err := q.PutArticleCopy(ctx, ent.ID, html); err != nil {
					return err
				}
			}
			if text := fileTexts[ent.ID]; text != "" {
				if err := q.SetFileText(ctx, ent.ID, text); err != nil {
					return err
				}
			}
		}
		for _, e := range plan {
			if e.ParentID == nil {
				continue
			}
			parent, err := q.GetEntity(ctx, resolve(*e.ParentID), false)
			if errors.Is(err, domain.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			t, _ := domain.LookupType(e.Type)
			if !t.AllowsParent(parent.Type) {
				continue
			}
			if cycle, err := q.IsAncestor(ctx, e.ID, parent.ID); err != nil {
				return err
			} else if cycle || parent.ID == e.ID {
				continue
			}
			if err := q.SetParent(ctx, e.ID, &parent.ID); err != nil {
				return err
			}
		}
		for _, rel := range manifest.Relations {
			src, dst := resolve(rel.SourceID), resolve(rel.TargetID)
			if !planned[rel.SourceID] && !planned[rel.TargetID] {
				continue
			}
			if _, err := q.GetEntity(ctx, src, false); err != nil {
				continue
			}
			if _, err := q.GetEntity(ctx, dst, false); err != nil {
				continue
			}
			if err := q.UpsertRelation(ctx, src, dst, rel.Type, rel.Label, rel.Position); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		dropWritten()
		return 0, err
	}
	if len(plan) > 0 {
		s.nudgeFiles()
		s.publish("import", uuid.Nil, nil, domain.ActionCreated)
	}
	return len(plan), nil
}
