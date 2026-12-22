package files

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParsePageSpec(t *testing.T) {
	got, err := ParsePageSpec("1, 3-5, 2", 10, 10)
	if err != nil {
		t.Fatalf("parse valid spec: %v", err)
	}
	if !slices.Equal(got, []int{1, 3, 4, 5, 2}) {
		t.Fatalf("unexpected pages: %v", got)
	}
	if _, err := ParsePageSpec("1-6", 10, 5); err == nil {
		t.Fatal("expected maxPages limit error")
	}
	if _, err := ParsePageSpec("11", 10, 5); err == nil {
		t.Fatal("expected out-of-range page error")
	}
	if _, err := ParsePageSpec("5-2", 10, 5); err == nil {
		t.Fatal("expected reversed range error")
	}
}

func TestSafeArchivePathAndZipExtraction(t *testing.T) {
	for _, bad := range []string{"../secret.txt", "/etc/passwd", "a/../../b", "__MACOSX/._foo", ""} {
		if _, ok := SafeArchivePath(bad); ok {
			t.Fatalf("expected unsafe path %q to be rejected", bad)
		}
	}
	if got, ok := SafeArchivePath("./docs/readme.md"); !ok || got != "docs/readme.md" {
		t.Fatalf("unexpected cleaned path: %q (%v)", got, ok)
	}

	dir := t.TempDir()
	zp := filepath.Join(dir, "sample.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"../escape.txt":      "nope",
		"/abs.txt":           "nope",
		"__MACOSX/._junk":    "nope",
		"notes/chapter1.txt": "hello world",
		"index.md":           "# Index",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zp, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	extracted, err := ReadZipBounded(zp, nil)
	if err != nil {
		t.Fatalf("ReadZipBounded: %v", err)
	}
	if len(extracted.Files) != 2 || string(extracted.Files["notes/chapter1.txt"]) != "hello world" {
		t.Fatalf("extracted %v", extracted.Files)
	}
	slices.Sort(extracted.Skipped)
	if want := []string{"../escape.txt", "/abs.txt"}; !slices.Equal(extracted.Skipped, want) {
		t.Fatalf("says it skipped %v, and it skipped %v", extracted.Skipped, want)
	}
	if one, err := ReadZipBounded(zp, []string{"notes"}); err != nil || len(one.Files) != 1 {
		t.Fatalf("a folder by its name: %+v %v", one, err)
	}
	for _, asked := range []string{"notes/chapter9.txt", "../escape.txt", ""} {
		if got, err := ReadZipBounded(zp, []string{"index.md", asked}); err == nil {
			t.Errorf("asked for %q, which can't be had, and got %v without a word", asked, got.Files)
		}
	}
}

func TestTransformImageCropRotateResize(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 180, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, src); err != nil {
		t.Fatal(err)
	}

	out, mime, ext, err := TransformImage(context.Background(), raw.Bytes(), "sample.png", ImageTransformSpec{
		Format:   "jpeg",
		Crop:     &CropRect{X: 10, Y: 10, Width: 80, Height: 40},
		Rotate:   90,
		MaxWidth: 20,
		Quality:  85,
	})
	if err != nil {
		t.Fatalf("TransformImage: %v", err)
	}
	if mime != "image/jpeg" || ext != ".jpg" {
		t.Fatalf("unexpected format: %s %s", mime, ext)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode transformed: %v", err)
	}
	if cfg.Width != 20 || cfg.Height != 40 {
		t.Fatalf("expected 20x40 after crop 80x40 -> rot90 (40x80) -> maxWidth 20, got %dx%d", cfg.Width, cfg.Height)
	}

	if _, _, _, err := TransformImage(context.Background(), raw.Bytes(), "sample.png", ImageTransformSpec{
		Crop: &CropRect{X: 100, Y: 0, Width: 50, Height: 20},
	}); err == nil {
		t.Fatal("expected out-of-bounds crop error")
	}
}
