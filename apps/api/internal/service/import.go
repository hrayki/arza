package service

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	maxImportedText  = 64 << 20
	maxManifestValue = 64 << 20
	idsAtOnce        = 5000
)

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
	leftDamaged       = "damaged items"
	leftUnknownType   = "items of a kind this version doesn't have"
	leftOrphans       = "episodes whose show isn't in the export"
	leftInTrash       = "items that are in the trash here; restore them from there"
	leftNoFolder      = "items moved to the top and locked, because their folder isn't in the export"
	leftProperties    = "properties that made no sense"
	leftDetails       = "details that made no sense"
	leftContent       = "files without content, because the export doesn't have it"
	leftCovers        = "covers, because the export doesn't have them"
	leftRelations     = "links between items that aren't both here"
	leftTexts         = "texts that are too long"
	leftHistory       = "damaged history entries"
	leftSettings      = "settings that made no sense"
	leftSettingsKept  = "settings that are already set here"
	exportTooNew      = "this export comes from a newer version of Arza; update this server first"
	exportTooOld      = "this export is from before Arza 0.4.0; import it into Arza 0.5.0 and export it again"
	manifestTooLarge  = "one of its values is larger than %d MB"
	manifestNeedsList = "%s should be a list"
)

var allLeftOut = []string{
	leftDamaged, leftUnknownType, leftOrphans, leftInTrash, leftNoFolder, leftProperties, leftDetails, leftContent,
	leftCovers, leftRelations, leftTexts, leftHistory, leftSettings, leftSettingsKept,
}

type exportFile struct {
	manifest        *zip.File
	blobs           map[string]*zip.File
	articles, texts map[uuid.UUID]*zip.File
}

func openExport(r io.ReaderAt, size int64) (*exportFile, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, domain.Invalid("file", "not an Arza export: %v", err)
	}
	x := &exportFile{blobs: map[string]*zip.File{}, articles: map[uuid.UUID]*zip.File{}, texts: map[uuid.UUID]*zip.File{}}
	for _, f := range zr.File {
		key, isBlob := strings.CutPrefix(f.Name, "blobs/")
		switch {
		case f.Name == "manifest.json":
			x.manifest = f
		case isBlob && (fileBlobKey.MatchString(key) || media.KeyPattern.MatchString(key)):
			x.blobs[key] = f
		default:
			if id, ok := zipEntryID(f.Name, "articles", ".html"); ok {
				x.articles[id] = f
			} else if id, ok := zipEntryID(f.Name, "texts", ".txt"); ok {
				x.texts[id] = f
			}
		}
	}
	if x.manifest == nil {
		return nil, domain.Invalid("file", "not an Arza export: manifest.json is missing")
	}
	return x, nil
}

func zipEntryID(name, dir, ext string) (uuid.UUID, bool) {
	if path.Dir(name) != dir || path.Ext(name) != ext {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSuffix(path.Base(name), ext))
	return id, err == nil
}

func damagedExport(err error) error {
	return domain.Invalid("file", "the export is damaged: %v", err)
}

type allowance struct {
	r    io.Reader
	left int64
}

func (a *allowance) Read(p []byte) (int, error) {
	if a.left <= 0 {
		return 0, fmt.Errorf(manifestTooLarge, maxManifestValue>>20)
	}
	n, err := a.r.Read(p[:min(int64(len(p)), a.left)])
	a.left -= int64(n)
	return n, err
}

type manifestReader struct {
	*json.Decoder
	from *allowance
}

func (m *manifestReader) next() (json.RawMessage, error) {
	m.from.left = maxManifestValue
	var raw json.RawMessage
	err := m.Decode(&raw)
	return raw, err
}

func (m *manifestReader) skip() error {
	for depth := 0; ; {
		m.from.left = maxManifestValue
		t, err := m.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('['), json.Delim('{'):
			depth++
		case json.Delim(']'), json.Delim('}'):
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}

func (x *exportFile) read(values map[string]func(json.RawMessage) error, lists map[string]func(json.RawMessage) error) error {
	rc, err := x.manifest.Open()
	if err != nil {
		return damagedExport(err)
	}
	defer rc.Close()
	from := &allowance{r: rc, left: maxManifestValue}
	m := &manifestReader{json.NewDecoder(from), from}
	unreadable := func(err error) error {
		return domain.Invalid("file", "the export's manifest can't be read: %v", err)
	}
	if t, err := m.Token(); err != nil || t != json.Delim('{') {
		return unreadable(cmp.Or(err, errors.New("it isn't an object")))
	}
	for m.More() {
		name, err := m.Token()
		if err != nil {
			return unreadable(err)
		}
		key, _ := name.(string)
		if use := values[key]; use != nil {
			raw, err := m.next()
			if err != nil {
				return unreadable(err)
			}
			if err := use(raw); err != nil {
				return err
			}
			continue
		}
		use := lists[key]
		if use == nil {
			if err := m.skip(); err != nil {
				return unreadable(err)
			}
			continue
		}
		start, err := m.Token()
		if err == nil && start == nil {
			continue
		}
		if err != nil || start != json.Delim('[') {
			return unreadable(cmp.Or(err, fmt.Errorf(manifestNeedsList, key)))
		}
		for m.More() {
			raw, err := m.next()
			if err != nil {
				return unreadable(err)
			}
			if err := use(raw); err != nil {
				return err
			}
		}
		if _, err := m.Token(); err != nil {
			return unreadable(err)
		}
	}
	if _, err := m.Token(); err != nil {
		return unreadable(err)
	}
	return nil
}

type plannedItem struct {
	typ, builtin string
	parent       *uuid.UUID
	trashed      bool
	restored     bool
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
		s.publish("import", uuid.Nil, nil, domain.ActionCreated)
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

func (s *Service) planImport(ctx context.Context, x *exportFile) (*importPlan, error) {
	p := &importPlan{
		exportFile: x, items: map[uuid.UUID]*plannedItem{}, known: map[uuid.UUID]store.KnownItem{}, stand: map[uuid.UUID]uuid.UUID{},
		covers: map[string]bool{}, leftOut: map[string]int{},
	}
	version, exportedZone, builtins := 0, "", map[string]bool{}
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
			if name := metaString(w.e.Metadata, "builtin"); isBuiltin(name) && item.typ == "file_folder" && !item.trashed && !builtins[name] {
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
		if p.cameras = s.ownersZone(ctx); s.GetSettingString(ctx, "time_zone", "") == "" {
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

func isBuiltin(name string) bool {
	return slices.ContainsFunc(builtinFolders, func(b builtinFolder) bool { return b.key == name })
}

func (p *importPlan) untangle() {
	for id, item := range p.items {
		if item.typ == "episode" && !p.hasLiveParent(item) && !item.trashed {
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

func (p *importPlan) typeOf(id uuid.UUID) string {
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
			if provider, id := metaString(w.e.Metadata, "provider"), metaString(w.e.Metadata, "provider_id"); provider != "" && id != "" && slices.Contains(domain.MediaTypes, w.e.Type) {
				titles[w.e.ID] = [2]string{provider, id}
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
			if item := p.items[l.TrackID]; item == nil || item.typ != "track" {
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
			var n domain.Notification
			if json.Unmarshal(raw, &n) != nil || n.ID == uuid.Nil || n.CreatedAt.IsZero() {
				p.leave(leftHistory, 1)
				return nil
			}
			if n.EntityID != nil && !p.brings(*n.EntityID) {
				return nil
			}
			return tx.InsertNotification(ctx, n)
		},
	}); err != nil {
		return err
	}
	for id, from := range titles {
		if err := tx.SetExternalID(ctx, id, from[0], from[1]); err != nil {
			return err
		}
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
		return source == "playlist" && target == "track"
	case domain.RelationInSeries:
		return source == "series" && slices.Contains(domain.SeriesKinds, target)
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
		if !allowedSettings[key] || value == nil || value == set[key] {
			continue
		}
		valid, err := validSetting(key, value)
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
	p.leave(leftDetails, w.wrong+cleanMetadata(e.Metadata))
	if at, err := time.Parse(time.RFC3339, metaString(e.Metadata, "taken_at")); err == nil && p.cameras != nil {
		e.Metadata["taken_at"] = domain.Timestamp(domain.SameClock(at.In(time.Local), p.cameras))
	}
	if item.builtin == "" {
		delete(e.Metadata, "builtin")
	}
	p.place(e, item, t)
	if e.Type == "file" {
		p.checkBlobs(e)
	} else {
		if thumb := metaString(e.Metadata, "thumb"); thumb != "" && p.blobs[thumb] == nil {
			delete(e.Metadata, "thumb")
		}
	}
	for _, key := range coverKeys(e.Metadata) {
		if p.blobs[key] == nil && !p.covers[key] {
			delete(e.Metadata, "poster")
			p.leave(leftCovers, 1)
			break
		}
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
	if f := p.articles[e.ID]; f != nil && e.Type == "article" {
		if html, ok, err := p.textOf(f); err != nil {
			return err
		} else if ok {
			if err := tx.PutArticleCopy(ctx, e.ID, html); err != nil {
				return err
			}
		}
	}
	if f := p.texts[e.ID]; f != nil && (e.Type == "file" || e.Type == "article") {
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

func (p *importPlan) checkBlobs(e *domain.Entity) {
	complete := true
	for _, field := range []string{"key", "thumb", "preview"} {
		key := metaString(e.Metadata, field)
		if key != "" && (p.blobs[key] == nil || !ownBlob(e.ID, key)) {
			delete(e.Metadata, field)
			complete = false
		}
	}
	if versions, ok := e.Metadata["versions"].([]any); ok {
		e.Metadata["versions"] = slices.DeleteFunc(versions, func(v any) bool {
			key, _ := v.(string)
			return p.blobs[key] == nil || !ownBlob(e.ID, key)
		})
	}
	if metaString(e.Metadata, "key") == "" {
		e.Metadata["indexed"], e.Metadata["index_failed"] = true, true
		p.leave(leftContent, 1)
		return
	}
	if !complete || (metaString(e.Metadata, "thumb") != "" && e.Metadata["kind"] == "image" && e.Metadata["dhash"] == nil) {
		for _, field := range []string{"thumb", "preview", "indexed", "index_failed", "index_tries", "index_after"} {
			delete(e.Metadata, field)
		}
	}
}

func (p *importPlan) textOf(f *zip.File) (string, bool, error) {
	if f.UncompressedSize64 > maxImportedText {
		p.leave(leftTexts, 1)
		return "", false, nil
	}
	rc, err := f.Open()
	if err != nil {
		return "", false, damagedExport(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return "", false, damagedExport(err)
	}
	return string(b), true, nil
}
