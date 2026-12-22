package service

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
)

const (
	maxImportedText   = 64 << 20
	maxManifestValue  = 64 << 20
	manifestTooLarge  = "one of its values is larger than %d MB"
	manifestNeedsList = "%s should be a list"
)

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
