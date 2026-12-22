package service

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const idsAtOnce = 5000

var errUploadCut = domain.Refuse(domain.CutShort, "the upload didn't finish")

type ImportResult struct {
	Imported    int       `json:"imported"`
	AlreadyHere int       `json:"already_here"`
	LeftOut     []LeftOut `json:"left_out"`
}

type LeftOut struct {
	Count int    `json:"count"`
	What  string `json:"what"`
}

const (
	leftDamaged      = "damaged items"
	leftUnknownType  = "items of a kind this version doesn't have"
	leftOrphans      = "episodes whose show isn't in the export"
	leftInTrash      = "items that are in the trash here; restore them from there"
	leftNoFolder     = "items moved to the top and locked, because their folder isn't in the export"
	leftProperties   = "properties that made no sense"
	leftDetails      = "details that made no sense"
	leftContent      = "files without content, because the export doesn't have it"
	leftCovers       = "covers, because the export doesn't have them"
	leftRelations    = "links between items that aren't both here"
	leftTexts        = "texts that are too long"
	leftHistory      = "damaged history entries"
	leftSettings     = "settings that made no sense"
	leftSettingsKept = "settings that are already set here"
	exportTooNew     = "this export comes from a newer version of Arza; update this server first"
	exportTooOld     = "this export is from before Arza 0.4.0; import it into Arza 0.5.0 and export it again"
)

var allLeftOut = []string{
	leftDamaged, leftUnknownType, leftOrphans, leftInTrash, leftNoFolder, leftProperties, leftDetails, leftContent,
	leftCovers, leftRelations, leftTexts, leftHistory, leftSettings, leftSettingsKept,
}

func (s *Service) ImportZip(ctx context.Context, r io.Reader) (*ImportResult, error) {
	if _, err := access.Owner(ctx); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "arza-import-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUploadCut, err)
	}
	x, err := openExport(tmp, size)
	if err != nil {
		return nil, err
	}
	s.importing.Lock()
	defer s.importing.Unlock()
	p, err := s.planImport(ctx, x)
	if err != nil {
		return nil, err
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	for key, here := range p.covers {
		if here {
			if err := made.hold(ctx, key); err != nil {
				return nil, err
			}
		}
	}
	for _, key := range p.keys {
		if err := importBlob(ctx, made, key, x.blobs[key]); err != nil {
			return nil, err
		}
	}
	if err := s.library.Owner(ctx, func(tx *store.Admin) error { return p.restore(ctx, tx) }); err != nil {
		return nil, err
	}
	if len(p.imported) > 0 {
		s.nudgeFiles()
		s.announce(live.Import, uuid.Nil, nil, live.Created)
	}
	return p.result(), nil
}

func importBlob(ctx context.Context, made *batch, key string, f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return damagedExport(err)
	}
	defer rc.Close()
	read := &watched{r: rc}
	mime := "application/octet-stream"
	if media.KeyPattern.MatchString(key) {
		mime = "image/jpeg"
	}
	err = made.put(ctx, key, read, mime)
	if read.failed != nil {
		return damagedExport(read.failed)
	}
	if err != nil {
		return fmt.Errorf("import %s: %w", key, err)
	}
	return nil
}

type watched struct {
	r      io.Reader
	failed error
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		w.failed = err
	}
	return n, err
}

func (p *importPlan) restore(ctx context.Context, tx *store.Admin) error {
	if err := tx.InAnyOrder(ctx); err != nil {
		return err
	}
	if err := p.takeBuiltins(ctx, tx); err != nil {
		return err
	}
	settings, err := tx.GetSettings(ctx)
	if err != nil {
		return err
	}
	named := map[uuid.UUID]bool{}
	titles := map[uuid.UUID][2]string{}
	if err := p.read(map[string]func(json.RawMessage) error{
		"settings": func(raw json.RawMessage) error { return p.restoreSettings(ctx, tx, settings, raw) },
	}, map[string]func(json.RawMessage) error{
		"entities": func(raw json.RawMessage) error {
			w, ok := readWritten(raw)
			if !ok || p.items[w.e.ID] == nil || p.items[w.e.ID].restored {
				return nil
			}
			if local, elsewhere := p.stand[w.e.ID]; elsewhere {
				if w.e.Locked {
					return lock(ctx, tx, local)
				}
				return nil
			}
			if t := domain.Read[domain.TitleMetadata](w.e.Metadata); t.Provider != "" && t.ProviderID != "" && domain.IsTitle(w.e.Type) {
				titles[w.e.ID] = [2]string{t.Provider, t.ProviderID}
			}
			return p.restoreItem(ctx, tx, w)
		},
		"relations": func(raw json.RawMessage) error {
			var r domain.Relation
			if json.Unmarshal(raw, &r) != nil {
				p.leave(leftRelations, 1)
				return nil
			}
			if p.items[r.SourceID] == nil && p.items[r.TargetID] == nil {
				return nil
			}
			if !p.joins(r) {
				p.leave(leftRelations, 1)
				return nil
			}
			if r.SourceID, r.TargetID = p.nowAt(r.SourceID), p.nowAt(r.TargetID); r.ID == uuid.Nil {
				r.ID = domain.NewID()
			}
			named[r.TargetID] = true
			return tx.RestoreRelation(ctx, r)
		},
		"external_ids": func(raw json.RawMessage) error {
			var x store.ExternalID
			if json.Unmarshal(raw, &x) != nil || x.Provider == "" || x.ExternalID == "" || !p.brings(x.EntityID) {
				return nil
			}
			return tx.SetExternalID(ctx, x.EntityID, x.Provider, x.ExternalID)
		},
		"listens": func(raw json.RawMessage) error {
			var l store.Listen
			if json.Unmarshal(raw, &l) != nil || l.ID == uuid.Nil || l.PlayedAt.IsZero() {
				p.leave(leftHistory, 1)
				return nil
			}
			if item := p.items[l.TrackID]; item == nil || item.typ != domain.TypeTrack {
				return nil
			}
			return tx.RestoreListen(ctx, l)
		},
		"activity": func(raw json.RawMessage) error {
			var a domain.Activity
			if json.Unmarshal(raw, &a) != nil || a.ID == uuid.Nil || a.CreatedAt.IsZero() || a.Action == "" {
				p.leave(leftHistory, 1)
				return nil
			}
			if a.EntityID != nil && !p.brings(*a.EntityID) {
				return nil
			}
			return tx.RestoreActivity(ctx, a)
		},
		"notifications": func(raw json.RawMessage) error {
			var n store.Notification
			if json.Unmarshal(raw, &n) != nil || n.ID == uuid.Nil || n.CreatedAt.IsZero() {
				p.leave(leftHistory, 1)
				return nil
			}
			if n.EntityID != nil && !p.brings(*n.EntityID) {
				return nil
			}
			_, err := tx.InsertNotification(ctx, n)
			return err
		},
	}); err != nil {
		return err
	}
	for id, from := range titles {
		if err := tx.SetExternalID(ctx, id, from[0], from[1]); err != nil {
			return err
		}
	}
	if err := tx.FillOccasions(ctx); err != nil {
		return err
	}
	for _, id := range p.imported {
		delete(named, id)
	}
	return tx.SyncSearch(ctx, slices.Concat(p.imported, slices.Collect(maps.Keys(named))))
}

func (p *importPlan) brings(id uuid.UUID) bool {
	_, elsewhere := p.stand[id]
	return p.items[id] != nil && !elsewhere
}

func lock(ctx context.Context, tx *store.Admin, id uuid.UUID) error {
	e, err := tx.GetEntity(ctx, id, false)
	if err != nil || e.Locked {
		return err
	}
	e.Locked = true
	return tx.UpdateEntity(ctx, e, nil)
}

func (p *importPlan) takeBuiltins(ctx context.Context, tx *store.Admin) error {
	for id, item := range p.items {
		if item.builtin == "" {
			continue
		}
		local, err := tx.BuiltinFolder(ctx, item.builtin)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if dropped, err := tx.DropUnusedFolder(ctx, local.ID); err != nil {
			return err
		} else if !dropped {
			p.stand[id] = local.ID
			p.here++
		}
	}
	return nil
}

func (p *importPlan) joins(r domain.Relation) bool {
	source, target := p.typeOf(r.SourceID), p.typeOf(r.TargetID)
	if source == "" || target == "" || r.SourceID == r.TargetID {
		return false
	}
	switch r.Type {
	case domain.RelationInPlaylist:
		return source == domain.TypePlaylist && target == domain.TypeTrack
	case domain.RelationInSeries:
		return source == domain.TypeSeries && slices.Contains(domain.SeriesKind("").Values(), string(target))
	}
	return r.Type != ""
}

func (p *importPlan) restoreSettings(ctx context.Context, tx *store.Admin, set map[string]any, raw json.RawMessage) error {
	var settings map[string]any
	if json.Unmarshal(raw, &settings) != nil {
		p.leave(leftSettings, 1)
		return nil
	}
	for key, value := range settings {
		known, ok := knownSettings[key]
		if !ok || value == nil || value == set[key] {
			continue
		}
		valid, err := known.valid(value)
		switch {
		case err != nil:
			p.leave(leftSettings, 1)
		case set[key] != nil:
			p.leave(leftSettingsKept, 1)
		default:
			if err := tx.SetSetting(ctx, key, valid); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *importPlan) restoreItem(ctx context.Context, tx *store.Admin, w written) error {
	e, item := &w.e, p.items[w.e.ID]
	t, err := domain.LookupType(e.Type)
	if err != nil {
		return err
	}
	kept, dropped := t.Accept(e.Properties)
	e.Properties = kept
	p.leave(leftProperties, len(dropped))
	p.leave(leftDetails, w.wrong+t.CleanMetadata(e.Metadata))
	p.place(e, item, t)
	if err := p.checkMetadata(e, item); err != nil {
		return err
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	if e.UpdatedAt.IsZero() {
		e.UpdatedAt = e.CreatedAt
	}
	if err := tx.RestoreItem(ctx, e); err != nil {
		return fmt.Errorf("import %s %s: %w", e.Type, e.ID, err)
	}
	item.restored = true
	p.imported = append(p.imported, e.ID)
	if f := p.articles[e.ID]; f != nil && e.Type == domain.TypeArticle {
		if html, ok, err := p.textOf(f); err != nil {
			return err
		} else if ok {
			if err := tx.PutArticleCopy(ctx, e.ID, html); err != nil {
				return err
			}
		}
	}
	if f := p.texts[e.ID]; f != nil && (e.Type == domain.TypeFile || e.Type == domain.TypeArticle) {
		if text, ok, err := p.textOf(f); err != nil {
			return err
		} else if ok {
			return tx.RestoreFileText(ctx, store.Text{ID: e.ID, Text: text})
		}
	}
	return nil
}

func (p *importPlan) place(e *domain.Entity, item *plannedItem, t *domain.EntityType) {
	if e.ParentID = item.parent; e.ParentID == nil {
		return
	}
	at := p.nowAt(*e.ParentID)
	parentType := p.typeOf(*e.ParentID)
	switch {
	case parentType == "" || (!item.trashed && !p.hasLiveParent(item)):
		e.ParentID, e.Locked = nil, true
		p.leave(leftNoFolder, 1)
	case !t.AllowsParent(parentType):
		e.ParentID = nil
		p.leave(leftDetails, 1)
	default:
		e.ParentID = &at
	}
}
