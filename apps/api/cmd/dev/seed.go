package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/datadir"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/largetest"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func seed(ctx context.Context, dir string) (err error) {
	lock, err := datadir.Take(dir, datadir.Command)
	if err != nil {
		return fmt.Errorf("stop the server that uses %s first: %w", dir, err)
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	d, err := db.Open(datadir.DB(dir))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	files, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		return err
	}
	st := store.New(d)
	svc := service.New(config.Config{DataDir: dir}, st, files, live.NewHub(), nil)
	if err := errors.Join(svc.EnsureDevAccount(ctx, "dev", "arza-dev-password"), svc.EnsureBuiltins(ctx)); err != nil {
		return err
	}
	if err := st.Admin(ctx, domain.Server, func(tx *store.Admin) error { return largetest.Fill(ctx, tx, largetest.Full) }); err != nil {
		return err
	}
	return writeContents(ctx, st, filepath.Join(dir, "files"))
}

func writeContents(ctx context.Context, st *store.Store, dir string) error {
	var pictures [32]string
	for i := range pictures {
		picture, err := sample(dir, fmt.Sprintf("picture-%d.jpg", i), gradient(i))
		if err != nil {
			return err
		}
		pictures[i] = picture
	}
	text, err := sample(dir, "text.txt", []byte("Some words to read.\n"))
	if err != nil {
		return err
	}
	at := 0
	return st.Frozen(ctx, func(lib *store.Whole) error {
		return lib.EachItem(ctx, func(e domain.Entity) error {
			if e.Type != domain.TypeFile {
				return nil
			}
			at++
			from := text
			file := domain.Read[domain.FileMetadata](e.Metadata)
			if file.Kind == domain.FileImage {
				from = pictures[at%len(pictures)]
			}
			for _, key := range []string{file.Key, file.Thumb} {
				if key == "" {
					continue
				}
				to := filepath.Join(dir, filepath.FromSlash(key))
				if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
					return err
				}
				if err := os.Link(from, to); err != nil && !errors.Is(err, os.ErrExist) {
					return err
				}
			}
			return nil
		})
	})
}

func sample(dir, name string, data []byte) (string, error) {
	path := filepath.Join(dir, "seed", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o600)
}

func gradient(n int) []byte {
	const width, height = 320, 240
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{uint8(n*47 + x/3), uint8(n*89 + y/2), uint8(n*31 + (x+y)/4), 255})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, nil); err != nil {
		panic(err)
	}
	return out.Bytes()
}
