package service

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type readableExport struct {
	s       *Service
	zw      *zip.Writer
	lib     *store.Whole
	folders map[uuid.UUID]domain.Entity
	used    map[string]bool
}

func (s *Service) ExportReadableZip(ctx context.Context, w io.Writer) error {
	zone := s.ownersZone(ctx)
	return s.frozen(ctx, func(lib *store.Whole) error {
		x := &readableExport{s: s, zw: zip.NewWriter(w), lib: lib, folders: map[uuid.UUID]domain.Entity{}, used: map[string]bool{}}
		for _, write := range []func(context.Context) error{x.readme, x.readFolders, x.notes, x.files, x.articles} {
			if err := write(ctx); err != nil {
				return err
			}
		}
		if err := x.calendar(ctx, zone); err != nil {
			return err
		}
		if err := x.library(ctx); err != nil {
			return err
		}
		return x.zw.Close()
	})
}

func (x *readableExport) readme(context.Context) error {
	return writeZipText(x.zw, x.unique("README.txt"), fmt.Sprintf(`Arza readable export — %s

This archive contains your library in plain formats other apps can open:

- notes/        Your notes as Markdown (.md), keeping their folders.
- files/        Your uploaded files, photos and music under their real names and folders.
- calendar.ics  Your calendar events and tasks (iCalendar format).
- articles/     Saved offline copies of web articles (.html).
- library/      JSON summaries of your books, movies, shows, games, podcasts and music.

To restore into another Arza server with full history, relations and IDs, use "Export backup" instead.
`, time.Now().UTC().Format(time.DateOnly)), time.Now())
}

func (x *readableExport) readFolders(ctx context.Context) error {
	for _, typ := range []domain.Type{domain.TypeFolder, domain.TypeFileFolder} {
		if err := x.lib.EachLiveItemOf(ctx, typ, func(e domain.Entity) error {
			x.folders[e.ID] = e
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (x *readableExport) unique(p string) string {
	p = strings.TrimLeft(path.Clean("/"+p), "/")
	ext := path.Ext(p)
	out := p
	for i := 2; x.used[strings.ToLower(out)]; i++ {
		out = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, ext), i, ext)
	}
	x.used[strings.ToLower(out)] = true
	return out
}

func (x *readableExport) folderOf(e domain.Entity, root string) string {
	var parts []string
	seen := map[uuid.UUID]bool{}
	for at := e.ParentID; at != nil && !seen[*at]; {
		seen[*at] = true
		folder, ok := x.folders[*at]
		if !ok {
			break
		}
		parts = append(parts, safeExportName(folder.Title, "folder"))
		at = folder.ParentID
	}
	slices.Reverse(parts)
	return path.Join(append([]string{root}, parts...)...)
}

func (x *readableExport) notes(ctx context.Context) error {
	return x.lib.EachLiveItemOf(ctx, domain.TypeNote, func(e domain.Entity) error {
		var md strings.Builder
		fmt.Fprintf(&md, "---\ntitle: %q\ncreated: %s\nupdated: %s\n", e.Title, e.CreatedAt.UTC().Format(time.RFC3339), e.UpdatedAt.UTC().Format(time.RFC3339))
		if domain.Read[domain.NoteProperties](e.Properties).Pinned {
			md.WriteString("pinned: true\n")
		}
		md.WriteString("---\n\n")
		if e.Body != nil {
			md.WriteString(strings.TrimSuffix(*e.Body, "\n") + "\n")
		}
		name := safeExportName(e.Title, "Untitled") + ".md"
		return writeZipText(x.zw, x.unique(path.Join(x.folderOf(e, "notes"), name)), md.String(), e.UpdatedAt)
	})
}

func (x *readableExport) files(ctx context.Context) error {
	var missing []string
	if err := x.lib.EachLiveItemOf(ctx, domain.TypeFile, func(e domain.Entity) error {
		name := x.unique(path.Join(x.folderOf(e, "files"), safeExportName(e.Title, e.ID.String())))
		found, err := x.s.exportBlob(ctx, x.zw, domain.Read[domain.FileMetadata](e.Metadata).Key, name, methodFor(name), e.UpdatedAt)
		if !found {
			missing = append(missing, e.Title)
		}
		return err
	}); err != nil {
		return err
	}
	return x.s.writeMissing(x.zw, missing)
}

func (x *readableExport) articles(ctx context.Context) error {
	titles := map[uuid.UUID]domain.Entity{}
	if err := x.lib.EachLiveItemOf(ctx, domain.TypeArticle, func(e domain.Entity) error {
		titles[e.ID] = domain.Entity{ID: e.ID, Title: e.Title, UpdatedAt: e.UpdatedAt}
		return nil
	}); err != nil {
		return err
	}
	return x.lib.EachArticleCopy(ctx, func(t store.Text) error {
		e, live := titles[t.ID]
		if !live {
			return nil
		}
		return writeZipText(x.zw, x.unique(path.Join("articles", safeExportName(e.Title, e.ID.String())+".html")), t.Text, e.UpdatedAt)
	})
}

func (x *readableExport) calendar(ctx context.Context, zone *time.Location) error {
	zones, first, count := map[string]*time.Location{zone.String(): zone}, time.Now(), 0
	if err := errors.Join(x.lib.EachLiveItemOf(ctx, domain.TypeEvent, func(e domain.Entity) error {
		count++
		if at, err := domain.Read[domain.EventProperties](e.Properties).Start.Time(); err == nil && at.Before(first) {
			first = at
		}
		return nil
	}), x.lib.EachLiveItemOf(ctx, domain.TypeTask, func(e domain.Entity) error {
		count++
		task := domain.Read[domain.TaskProperties](e.Properties)
		if own := taskZone(task, zone); own != zone {
			zones[own.String()] = own
		}
		if at, ok := dueAt(task, zone); ok && at.Before(first) {
			first = at
		}
		return nil
	})); err != nil || count == 0 {
		return err
	}
	f, err := newZipEntry(x.zw, x.unique("calendar.ics"), zip.Deflate, time.Now())
	if err != nil {
		return err
	}
	cal := &icsWriter{w: f}
	cal.begin("VCALENDAR", "VERSION:2.0", "PRODID:-//Arza//Export//EN", "CALSCALE:GREGORIAN")
	for _, name := range slices.Sorted(maps.Keys(zones)) {
		cal.zone(zones[name], first, time.Now().AddDate(zoneYearsAhead, 0, 0))
	}
	if err := x.lib.EachLiveItemOf(ctx, domain.TypeEvent, func(e domain.Entity) error { return cal.event(e, zone) }); err != nil {
		return err
	}
	if err := x.lib.EachLiveItemOf(ctx, domain.TypeTask, func(e domain.Entity) error { return cal.task(e, zone) }); err != nil {
		return err
	}
	cal.end("VCALENDAR")
	return cal.err
}

func (x *readableExport) library(ctx context.Context) error {
	types, err := x.lib.LiveTypes(ctx)
	if err != nil {
		return err
	}
	plural := map[domain.Type]string{domain.TypeArticle: "articles", domain.TypeEvent: "events", domain.TypeTask: "tasks"}
	for _, typ := range types {
		if slices.Contains([]domain.Type{domain.TypeNote, domain.TypeFile, domain.TypeFolder, domain.TypeFileFolder}, typ) {
			continue
		}
		f, err := newZipEntry(x.zw, x.unique(path.Join("library", cmp.Or(plural[typ], string(typ))+".json")), zip.Deflate, time.Now())
		if err != nil {
			return err
		}
		if err := writeJSONList(ctx, f, func(ctx context.Context, use func(domain.Entity) error) error {
			return x.lib.EachLiveItemOf(ctx, typ, use)
		}); err != nil {
			return err
		}
	}
	return nil
}

const maxExportName = 120

func safeExportName(name, fallback string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	name = strings.Trim(name, " .")
	if name == "" {
		return fallback
	}
	if len(name) <= maxExportName {
		return name
	}
	ext := path.Ext(name)
	if len(ext) >= 16 {
		ext = ""
	}
	return strings.ToValidUTF8(name[:maxExportName-len(ext)], "") + ext
}

func methodFor(name string) uint16 {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic", ".gif", ".mp4", ".mov", ".mkv", ".mp3", ".flac", ".ogg", ".opus", ".m4a", ".zip", ".gz", ".pdf", ".epub", ".docx":
		return zip.Store
	}
	return zip.Deflate
}
