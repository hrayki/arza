package service

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type plannedItem struct {
	typ      domain.Type
	builtin  domain.BuiltinFolder
	parent   *uuid.UUID
	trashed  bool
	restored bool
}

type importPlan struct {
	*exportFile
	items    map[uuid.UUID]*plannedItem
	known    map[uuid.UUID]store.KnownItem
	stand    map[uuid.UUID]uuid.UUID
	covers   map[string]bool
	cameras  *time.Location
	leftOut  map[string]int
	keys     []string
	here     int
	imported []uuid.UUID
}

func (p *importPlan) leave(what string, n int) { p.leftOut[what] += n }

func (p *importPlan) result() *ImportResult {
	res := &ImportResult{Imported: len(p.imported), AlreadyHere: p.here, LeftOut: []LeftOut{}}
	for _, what := range allLeftOut {
		if n := p.leftOut[what]; n > 0 {
			res.LeftOut = append(res.LeftOut, LeftOut{Count: n, What: what})
		}
	}
	return res
}

func (s *Service) planImport(ctx context.Context, x *exportFile) (*importPlan, error) {
	p := &importPlan{
		exportFile: x, items: map[uuid.UUID]*plannedItem{}, known: map[uuid.UUID]store.KnownItem{}, stand: map[uuid.UUID]uuid.UUID{},
		covers: map[string]bool{}, leftOut: map[string]int{},
	}
	version, exportedZone, builtins := 0, "", map[domain.BuiltinFolder]bool{}
	wanted := map[uuid.UUID][]string{}
	others := map[uuid.UUID]bool{}
	mention := func(ids ...uuid.UUID) {
		for _, id := range ids {
			others[id] = true
		}
	}
	if err := x.read(map[string]func(json.RawMessage) error{
		"version": func(raw json.RawMessage) error {
			if err := json.Unmarshal(raw, &version); err != nil {
				return damagedExport(err)
			}
			if version > exportVersion {
				return domain.Invalid("file", exportTooNew)
			}
			return nil
		},
		"settings": func(raw json.RawMessage) error {
			var settings map[string]any
			if json.Unmarshal(raw, &settings) == nil {
				exportedZone, _ = settings["time_zone"].(string)
			}
			return nil
		},
	}, map[string]func(json.RawMessage) error{
		"entities": func(raw json.RawMessage) error {
			w, ok := readWritten(raw)
			if !ok || p.items[w.e.ID] != nil {
				p.leave(leftDamaged, 1)
				return nil
			}
			if _, err := domain.LookupType(w.e.Type); err != nil {
				p.leave(leftUnknownType, 1)
				return nil
			}
			item := &plannedItem{typ: w.e.Type, parent: w.e.ParentID, trashed: w.e.DeletedAt != nil}
			if name := domain.Read[domain.FileFolderMetadata](w.e.Metadata).Builtin; isBuiltin(name) && item.typ == domain.TypeFileFolder && !item.trashed && !builtins[name] {
				item.builtin, builtins[name] = name, true
			}
			p.items[w.e.ID] = item
			if w.e.ParentID != nil {
				mention(*w.e.ParentID)
			}
			wanted[w.e.ID] = append(blobKeys(w.e), coverKeys(w.e.Metadata)...)
			return nil
		},
		"relations": func(raw json.RawMessage) error {
			var r domain.Relation
			if json.Unmarshal(raw, &r) == nil {
				mention(r.SourceID, r.TargetID)
			}
			return nil
		},
		"activity": func(raw json.RawMessage) error {
			var a domain.Activity
			if json.Unmarshal(raw, &a) == nil && a.EntityID != nil {
				wanted[*a.EntityID] = append(wanted[*a.EntityID], coverKeys(a.Changes)...)
			}
			return nil
		},
	}); err != nil {
		return nil, err
	}
	if version < oldestExportVersion {
		return nil, domain.Invalid("file", exportTooOld)
	}
	if version == oldestExportVersion {
		if p.cameras = s.ownersZone(ctx); s.settings(ctx).TimeZone == "" {
			if zone, err := time.LoadLocation(exportedZone); err == nil {
				p.cameras = zone
			}
		}
	}
	for id := range p.items {
		others[id] = true
	}
	if err := s.library.Server(ctx, func(tx *store.Admin) error {
		for some := range slices.Chunk(slices.Collect(maps.Keys(others)), idsAtOnce) {
			known, err := tx.KnownItems(ctx, some)
			if err != nil {
				return err
			}
			maps.Copy(p.known, known)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for id := range p.known {
		if _, ok := p.items[id]; !ok {
			continue
		}
		p.here++
		if p.known[id].Trashed && !p.items[id].trashed {
			p.leave(leftInTrash, 1)
		}
		delete(p.items, id)
	}
	p.untangle()
	for id := range p.items {
		for _, key := range wanted[id] {
			if media.KeyPattern.MatchString(key) {
				if _, seen := p.covers[key]; seen {
					continue
				}
				var err error
				if p.covers[key], err = s.storage.Files().Has(ctx, key); err != nil {
					return nil, err
				}
			}
			if p.blobs[key] != nil && !p.covers[key] {
				p.keys = append(p.keys, key)
			}
		}
	}
	return p, nil
}

func isBuiltin(name domain.BuiltinFolder) bool {
	return slices.ContainsFunc(builtinFolders, func(b builtinFolder) bool { return b.key == name })
}

func (p *importPlan) untangle() {
	for id, item := range p.items {
		if item.typ == domain.TypeEpisode && !p.hasLiveParent(item) && !item.trashed {
			p.leave(leftOrphans, 1)
			delete(p.items, id)
		}
	}
	for id, item := range p.items {
		seen := map[uuid.UUID]bool{}
		for at := item; at != nil && at.parent != nil && !seen[*at.parent]; at = p.items[*at.parent] {
			if seen[*at.parent] = true; *at.parent == id {
				item.parent = nil
				break
			}
		}
	}
}

func (p *importPlan) hasLiveParent(item *plannedItem) bool {
	if item.parent == nil {
		return false
	}
	if parent, ok := p.items[*item.parent]; ok {
		return !parent.trashed
	}
	parent, ok := p.known[*item.parent]
	return ok && !parent.Trashed
}

func (p *importPlan) typeOf(id uuid.UUID) domain.Type {
	if item, ok := p.items[id]; ok {
		return item.typ
	}
	return p.known[id].Type
}

func (p *importPlan) nowAt(id uuid.UUID) uuid.UUID {
	if local, ok := p.stand[id]; ok {
		return local
	}
	return id
}

func (p *importPlan) checkMetadata(e *domain.Entity, item *plannedItem) error {
	switch e.Type {
	case domain.TypeFile:
		return domain.Edit(func(f *domain.FileMetadata) error { p.checkFile(e.ID, f); return nil })(e.Metadata)
	case domain.TypeFileFolder:
		domain.Write(e.Metadata, domain.FileFolderMetadata{Builtin: item.builtin})
	case domain.TypeTrack:
		return domain.Edit(func(t *domain.TrackMetadata) error {
			if p.blobs[t.Thumb] == nil {
				t.Thumb = ""
			}
			return nil
		})(e.Metadata)
	}
	for _, key := range coverKeys(e.Metadata) {
		if p.blobs[key] == nil && !p.covers[key] {
			delete(e.Metadata, "poster")
			p.leave(leftCovers, 1)
			break
		}
	}
	return nil
}

func (p *importPlan) checkFile(id uuid.UUID, f *domain.FileMetadata) {
	if at, err := f.TakenAt.Time(); err == nil && p.cameras != nil {
		f.TakenAt = domain.Moment(domain.Timestamp(domain.SameClock(at.In(time.Local), p.cameras)))
	}
	complete := true
	for _, key := range []*string{&f.Key, &f.Thumb, &f.Preview} {
		if *key != "" && (p.blobs[*key] == nil || !ownBlob(id, *key)) {
			*key, complete = "", false
		}
	}
	f.Versions = slices.DeleteFunc(f.Versions, func(key string) bool { return p.blobs[key] == nil || !ownBlob(id, key) })
	if f.Key == "" {
		f.Indexed, f.IndexFailed = true, true
		p.leave(leftContent, 1)
		return
	}
	if !complete || (f.Thumb != "" && f.Kind == domain.FileImage && f.DHash == "") {
		f.Thumb, f.Preview = "", ""
		f.Indexed, f.IndexFailed, f.IndexTries, f.IndexAfter = false, false, 0, ""
	}
}

type written struct {
	e     domain.Entity
	wrong int
}

func readWritten(raw json.RawMessage) (w written, ok bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return w, false
	}
	read := func(name string, into any) bool {
		given, there := fields[name]
		if !there || string(given) == "null" {
			return false
		}
		if json.Unmarshal(given, into) != nil {
			w.wrong++
			return false
		}
		return true
	}
	if !read("id", &w.e.ID) || w.e.ID == uuid.Nil || !read("type", &w.e.Type) {
		return w, false
	}
	read("title", &w.e.Title)
	read("body", &w.e.Body)
	read("version", &w.e.Version)
	read("locked", &w.e.Locked)
	read("metadata_source", &w.e.MetadataSource)
	for name, into := range map[string]*map[string]any{"properties": &w.e.Properties, "metadata": &w.e.Metadata} {
		if !read(name, into) || *into == nil {
			*into = map[string]any{}
		}
	}
	for name, into := range map[string]*time.Time{"created_at": &w.e.CreatedAt, "updated_at": &w.e.UpdatedAt} {
		if !read(name, into) {
			*into = time.Time{}
		}
	}
	for name, into := range map[string]**time.Time{"metadata_fetched_at": &w.e.MetadataFetchedAt, "deleted_at": &w.e.DeletedAt} {
		if !read(name, into) {
			*into = nil
		}
	}
	if !read("parent_id", &w.e.ParentID) {
		w.e.ParentID = nil
	}
	return w, true
}

func coverKeys(v any) []string {
	switch v := v.(type) {
	case string:
		if media.KeyPattern.MatchString(v) {
			return []string{v}
		}
	case map[string]any:
		var keys []string
		for _, value := range v {
			keys = append(keys, coverKeys(value)...)
		}
		return keys
	}
	return nil
}
