package service

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	exportVersion       = 4
	oldestExportVersion = 3
	missingFilesName    = "MISSING.txt"
)

func (s *Service) frozen(ctx context.Context, read func(lib *store.Whole) error) error {
	if _, err := access.Owner(ctx); err != nil {
		return err
	}
	defer s.blobs.freeze()(ctx)
	return s.library.Frozen(ctx, read)
}

func (s *Service) ExportZip(ctx context.Context, w io.Writer) error {
	return s.frozen(ctx, func(lib *store.Whole) error {
		zw := zip.NewWriter(w)
		mf, err := newZipEntry(zw, "manifest.json", zip.Deflate, time.Now())
		if err != nil {
			return err
		}
		if err := writeManifest(ctx, mf, lib); err != nil {
			return err
		}
		if err := lib.EachArticleCopy(ctx, func(t store.Text) error {
			return writeZipText(zw, fmt.Sprintf("articles/%s.html", t.ID), t.Text, time.Now())
		}); err != nil {
			return err
		}
		if err := lib.EachFileText(ctx, func(t store.Text) error {
			return writeZipText(zw, fmt.Sprintf("texts/%s.txt", t.ID), t.Text, time.Now())
		}); err != nil {
			return err
		}
		if err := s.exportBlobs(ctx, zw, lib); err != nil {
			return err
		}
		return zw.Close()
	})
}

func (s *Service) exportBlobs(ctx context.Context, zw *zip.Writer, lib *store.Whole) error {
	var missing []string
	if err := lib.EachItem(ctx, func(e domain.Entity) error {
		for _, key := range blobKeys(e) {
			found, err := s.exportBlob(ctx, zw, key, "blobs/"+key, zip.Store, time.Now())
			if err != nil {
				return err
			}
			if !found && key == fileOf(e.Metadata).Key {
				missing = append(missing, e.Title)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	covers, err := lib.Covers(ctx)
	if err != nil {
		return err
	}
	for key := range covers {
		if _, err := s.exportBlob(ctx, zw, key, "blobs/"+key, zip.Store, time.Now()); err != nil {
			return err
		}
	}
	return s.writeMissing(zw, missing)
}

func (s *Service) exportBlob(ctx context.Context, zw *zip.Writer, key, name string, method uint16, changed time.Time) (found bool, err error) {
	rc, _, err := s.storage.Files().Get(ctx, key)
	if errors.Is(err, media.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", key, err)
	}
	defer rc.Close()
	f, err := newZipEntry(zw, name, method, changed)
	if err != nil {
		return false, err
	}
	if _, err := io.Copy(f, rc); err != nil {
		return false, fmt.Errorf("export %s: %w", key, err)
	}
	return true, nil
}

func (s *Service) writeMissing(zw *zip.Writer, titles []string) error {
	if len(titles) == 0 {
		return nil
	}
	s.log.Warn("files left out of an export: their content isn't in the storage", "count", len(titles), "first", titles[0])
	return writeZipText(zw, missingFilesName,
		"The content of these files wasn't in the server's storage, so this export doesn't have it:\n\n"+strings.Join(titles, "\n")+"\n", time.Now())
}

func newZipEntry(zw *zip.Writer, name string, method uint16, changed time.Time) (io.Writer, error) {
	return zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: changed.UTC()})
}

func writeZipText(zw *zip.Writer, name, text string, changed time.Time) error {
	if text == "" {
		return nil
	}
	f, err := newZipEntry(zw, name, zip.Deflate, changed)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, text)
	return err
}

func writeManifest(ctx context.Context, w io.Writer, lib *store.Whole) error {
	settings, err := lib.Settings(ctx)
	if err != nil {
		return err
	}
	for key := range settings {
		if _, known := knownSettings[key]; !known {
			delete(settings, key)
		}
	}
	head, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "{\n\"version\": %d,\n\"exported_at\": %q,\n\"settings\": %s", exportVersion, domain.Timestamp(time.Now()), head); err != nil {
		return err
	}
	if err := errors.Join(
		writeList(ctx, w, "entities", lib.EachItem),
		writeList(ctx, w, "relations", lib.EachRelation),
		writeList(ctx, w, "external_ids", lib.EachExternalID),
		writeList(ctx, w, "listens", lib.EachListen),
		writeList(ctx, w, "activity", lib.EachActivity),
		writeList(ctx, w, "notifications", lib.EachNotification),
	); err != nil {
		return err
	}
	_, err = io.WriteString(w, "\n}\n")
	return err
}

func writeList[T any](ctx context.Context, w io.Writer, name string, each func(context.Context, func(T) error) error) error {
	if _, err := fmt.Fprintf(w, ",\n%q: ", name); err != nil {
		return err
	}
	return writeJSONList(ctx, w, each)
}

func writeJSONList[T any](ctx context.Context, w io.Writer, each func(context.Context, func(T) error) error) error {
	before := "[\n"
	if err := each(ctx, func(v T) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = w.Write(slices.Concat([]byte(before), b))
		before = ",\n"
		return err
	}); err != nil {
		return err
	}
	if before == "[\n" {
		_, err := io.WriteString(w, "[]")
		return err
	}
	_, err := io.WriteString(w, "\n]")
	return err
}
