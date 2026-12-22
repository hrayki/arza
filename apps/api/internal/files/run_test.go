package files

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeTools(t *testing.T, script string, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestProgramsDoNotSeeTheServersKeys(t *testing.T) {
	t.Setenv("ARZA_S3_SECRET_ACCESS_KEY", "bucket-key-123")
	seen := filepath.Join(t.TempDir(), "seen")
	fakeTools(t, "{ echo \"program $0\"; env; } >> '"+seen+"'\necho 'Pages: 3'\n",
		"pdfinfo", "pdftotext", "pdftoppm", "pdfseparate", "pdfunite", "ffmpeg", "ffprobe", "heif-dec", "heif-convert")

	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for what, use := range map[string]func(){
		"pdfinfo":     func() { _, _ = PDFPageCount(ctx, in) },
		"pdftoppm":    func() { _, _ = RenderPDFPages(ctx, in, []int{1}, 72) },
		"pdfseparate": func() { _, _ = ExtractPDFPages(ctx, in, []int{1, 2}) },
		"pdfunite":    func() { _, _ = MergePDFs(ctx, []string{in, in}) },
		"ffmpeg":      func() { _, _, _, _, _ = TransformMedia(ctx, in, MediaTransformSpec{Format: "mp3"}) },
		"heif-dec":    func() { _, _, _, _ = TransformImage(ctx, []byte("x"), "a.heic", ImageTransformSpec{}) },
		"pdftotext":   func() { Analyze(ctx, in, "application/pdf", "in.pdf", time.UTC) },
		"ffprobe":     func() { Analyze(ctx, in, "video/mp4", "in.mp4", time.UTC) },
		"ffmpeg webp": func() { _, _, _, _ = TransformImage(ctx, picture.Bytes(), "a.png", ImageTransformSpec{Format: "webp"}) },
	} {
		if err := os.RemoveAll(seen); err != nil {
			t.Fatal(err)
		}
		use()
		got, err := os.ReadFile(seen)
		if err != nil || !strings.Contains(string(got), strings.Fields(what)[0]) {
			t.Errorf("%s didn't run: %v", what, err)
		}
		if strings.Contains(string(got), "bucket-key-123") {
			t.Errorf("%s was started with the server's keys", what)
		}
	}
}

func TestAProgramThatHangsIsStopped(t *testing.T) {
	fakeTools(t, "sleep 30 & wait\n", "pdfinfo")
	started := time.Now()
	if _, err := run(context.Background(), 200*time.Millisecond, "pdfinfo", "x.pdf"); err == nil {
		t.Fatal("a program that never ends was reported as a success")
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("a hung program was stopped after %s", took)
	}
}
