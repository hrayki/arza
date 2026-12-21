package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
)

func (s *Service) ExportReadableZip(ctx context.Context, w io.Writer) error {
	if _, err := access.Owner(ctx); err != nil {
		return err
	}
	q, err := s.library.View(ctx)
	if err != nil {
		return err
	}
	entities, err := q.AllEntitiesForExport(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	zw := zip.NewWriter(w)
	used := map[string]bool{}
	uniquePath := func(p string) string {
		p = strings.TrimLeft(path.Clean("/"+p), "/")
		if !used[p] {
			used[p] = true
			return p
		}
		ext := path.Ext(p)
		stem := strings.TrimSuffix(p, ext)
		for i := 2; ; i++ {
			cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
			if !used[cand] {
				used[cand] = true
				return cand
			}
		}
	}

	byID := make(map[uuid.UUID]domain.Entity, len(entities))
	for _, e := range entities {
		byID[e.ID] = e
	}
	folderPath := func(parentID *uuid.UUID, rootPrefix string) string {
		var parts []string
		seen := map[uuid.UUID]bool{}
		cur := parentID
		for cur != nil && !seen[*cur] {
			seen[*cur] = true
			p, ok := byID[*cur]
			if !ok {
				break
			}
			parts = append(parts, safeExportName(p.Title, "folder"))
			cur = p.ParentID
		}
		for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
			parts[i], parts[j] = parts[j], parts[i]
		}
		if len(parts) == 0 {
			return rootPrefix
		}
		return path.Join(append([]string{rootPrefix}, parts...)...)
	}

	readme := fmt.Sprintf(`Arza readable export — %s

This archive contains your library in plain formats other apps can open:

- notes/        Your notes as Markdown (.md), keeping their folders.
- files/        Your uploaded files, photos and music under their real names and folders.
- calendar.ics  Your calendar events and tasks (iCalendar format).
- articles/     Saved offline copies of web articles (.html).
- library/      JSON summaries of your books, movies, shows, games, podcasts and music.

To restore into another Arza server with full history, relations and IDs, use "Export backup" instead.
`, now.Format("2006-01-02"))
	if err := writeReadableBytes(zw, uniquePath("README.txt"), []byte(readme), now, zip.Deflate); err != nil {
		return err
	}

	byType := map[string][]domain.Entity{}
	var calEvents, calTasks []domain.Entity
	for _, e := range entities {
		switch e.Type {
		case "note":
			dir := folderPath(e.ParentID, "notes")
			name := safeExportName(e.Title, "Untitled") + ".md"
			var md bytes.Buffer
			md.WriteString("---\n")
			fmt.Fprintf(&md, "title: %q\n", e.Title)
			fmt.Fprintf(&md, "created: %s\n", e.CreatedAt.UTC().Format(time.RFC3339))
			fmt.Fprintf(&md, "updated: %s\n", e.UpdatedAt.UTC().Format(time.RFC3339))
			if pinned, _ := e.Properties["pinned"].(bool); pinned {
				md.WriteString("pinned: true\n")
			}
			md.WriteString("---\n\n")
			if e.Body != nil {
				md.WriteString(*e.Body)
				if !strings.HasSuffix(*e.Body, "\n") {
					md.WriteByte('\n')
				}
			}
			if err := writeReadableBytes(zw, uniquePath(path.Join(dir, name)), md.Bytes(), e.UpdatedAt, zip.Deflate); err != nil {
				return err
			}
		case "file":
			key, _ := e.Metadata["key"].(string)
			if key == "" {
				continue
			}
			dir := folderPath(e.ParentID, "files")
			name := safeExportName(e.Title, e.ID.String())
			rc, _, err := s.storage.Files().Get(ctx, key)
			if err != nil {
				continue
			}
			werr := writeReadableStream(zw, uniquePath(path.Join(dir, name)), rc, e.UpdatedAt)
			rc.Close()
			if werr != nil {
				return werr
			}
		case "article":
			byType["articles"] = append(byType["articles"], e)
			html, err := q.GetArticleCopy(ctx, e.ID)
			if err == nil && html != "" {
				name := safeExportName(e.Title, e.ID.String()) + ".html"
				if err := writeReadableBytes(zw, uniquePath(path.Join("articles", name)), []byte(html), e.UpdatedAt, zip.Deflate); err != nil {
					return err
				}
			} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		case "event":
			calEvents = append(calEvents, e)
			byType["events"] = append(byType["events"], e)
		case "task":
			calTasks = append(calTasks, e)
			byType["tasks"] = append(byType["tasks"], e)
		case "folder", "file_folder":
		default:
			byType[e.Type] = append(byType[e.Type], e)
		}
	}

	if len(calEvents) > 0 || len(calTasks) > 0 {
		ics := buildCalendarICS(calEvents, calTasks)
		if err := writeReadableBytes(zw, uniquePath("calendar.ics"), []byte(ics), now, zip.Deflate); err != nil {
			return err
		}
	}

	keys := make([]string, 0, len(byType))
	for k := range byType {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b, err := json.MarshalIndent(byType[k], "", "  ")
		if err != nil {
			return err
		}
		if err := writeReadableBytes(zw, uniquePath(path.Join("library", k+".json")), append(b, '\n'), now, zip.Deflate); err != nil {
			return err
		}
	}
	return zw.Close()
}

func safeExportName(name, fallback string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return fallback
	}
	if len(name) > 120 {
		ext := path.Ext(name)
		if len(ext) < 16 {
			name = name[:120-len(ext)] + ext
		} else {
			name = name[:120]
		}
	}
	return name
}

func writeReadableBytes(zw *zip.Writer, name string, data []byte, mod time.Time, method uint16) error {
	f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: mod})
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

func writeReadableStream(zw *zip.Writer, name string, r io.Reader, mod time.Time) error {
	method := zip.Deflate
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic", ".gif", ".mp4", ".mov", ".mkv", ".mp3", ".flac", ".ogg", ".opus", ".m4a", ".zip", ".gz", ".pdf", ".epub", ".docx":
		method = zip.Store
	}
	f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: mod})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return err
}

func buildCalendarICS(events, tasks []domain.Entity) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Arza//Export//EN\r\nCALSCALE:GREGORIAN\r\n")
	for _, e := range events {
		b.WriteString("BEGIN:VEVENT\r\n")
		fmt.Fprintf(&b, "UID:%s@arza\r\n", e.ID)
		fmt.Fprintf(&b, "DTSTAMP:%s\r\n", e.UpdatedAt.UTC().Format("20060102T150405Z"))
		fmt.Fprintf(&b, "SUMMARY:%s\r\n", escapeICS(e.Title))
		if allDay, _ := e.Properties["all_day"].(bool); allDay {
			if sd, _ := e.Properties["start_date"].(string); sd != "" {
				fmt.Fprintf(&b, "DTSTART;VALUE=DATE:%s\r\n", strings.ReplaceAll(sd, "-", ""))
				ed, _ := e.Properties["end_date"].(string)
				if ed == "" {
					ed = sd
				}
				if t, err := time.Parse("2006-01-02", ed); err == nil {
					fmt.Fprintf(&b, "DTEND;VALUE=DATE:%s\r\n", t.AddDate(0, 0, 1).Format("20060102"))
				}
			}
		} else {
			if st, _ := e.Properties["start"].(string); st != "" {
				if t, err := time.Parse(time.RFC3339, st); err == nil {
					fmt.Fprintf(&b, "DTSTART:%s\r\n", t.UTC().Format("20060102T150405Z"))
				}
			}
			if et, _ := e.Properties["end"].(string); et != "" {
				if t, err := time.Parse(time.RFC3339, et); err == nil {
					fmt.Fprintf(&b, "DTEND:%s\r\n", t.UTC().Format("20060102T150405Z"))
				}
			}
		}
		if loc, _ := e.Properties["location"].(string); loc != "" {
			fmt.Fprintf(&b, "LOCATION:%s\r\n", escapeICS(loc))
		}
		if e.Body != nil && strings.TrimSpace(*e.Body) != "" {
			fmt.Fprintf(&b, "DESCRIPTION:%s\r\n", escapeICS(*e.Body))
		}
		if rr := buildICSRRule(e.Properties); rr != "" {
			fmt.Fprintf(&b, "RRULE:%s\r\n", rr)
		}
		b.WriteString("END:VEVENT\r\n")
	}
	for _, t := range tasks {
		b.WriteString("BEGIN:VTODO\r\n")
		fmt.Fprintf(&b, "UID:%s@arza\r\n", t.ID)
		fmt.Fprintf(&b, "DTSTAMP:%s\r\n", t.UpdatedAt.UTC().Format("20060102T150405Z"))
		fmt.Fprintf(&b, "SUMMARY:%s\r\n", escapeICS(t.Title))
		if done, _ := t.Properties["done"].(bool); done {
			b.WriteString("STATUS:COMPLETED\r\n")
		} else {
			b.WriteString("STATUS:NEEDS-ACTION\r\n")
		}
		if due, _ := t.Properties["due_date"].(string); due != "" {
			fmt.Fprintf(&b, "DUE;VALUE=DATE:%s\r\n", strings.ReplaceAll(due, "-", ""))
		}
		if prio, _ := t.Properties["priority"].(string); prio != "" {
			switch prio {
			case "high":
				b.WriteString("PRIORITY:1\r\n")
			case "medium":
				b.WriteString("PRIORITY:5\r\n")
			case "low":
				b.WriteString("PRIORITY:9\r\n")
			}
		}
		if t.Body != nil && strings.TrimSpace(*t.Body) != "" {
			fmt.Fprintf(&b, "DESCRIPTION:%s\r\n", escapeICS(*t.Body))
		}
		if rr := buildICSRRule(t.Properties); rr != "" {
			fmt.Fprintf(&b, "RRULE:%s\r\n", rr)
		}
		b.WriteString("END:VTODO\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

func buildICSRRule(props map[string]any) string {
	rep, _ := props["repeat"].(string)
	freq := ""
	switch rep {
	case "daily":
		freq = "DAILY"
	case "weekly":
		freq = "WEEKLY"
	case "monthly":
		freq = "MONTHLY"
	case "yearly":
		freq = "YEARLY"
	default:
		return ""
	}
	parts := []string{"FREQ=" + freq}
	if everyF, ok := props["repeat_every"].(float64); ok && int(everyF) > 1 {
		parts = append(parts, fmt.Sprintf("INTERVAL=%d", int(everyF)))
	}
	if until, _ := props["repeat_until"].(string); until != "" {
		parts = append(parts, "UNTIL="+strings.ReplaceAll(until, "-", "")+"T235959Z")
	}
	return strings.Join(parts, ";")
}

func escapeICS(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}
