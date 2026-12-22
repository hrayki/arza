package files

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/testtools"
)

func pngChunk(buf *bytes.Buffer, typ string, data []byte) {
	_ = binary.Write(buf, binary.BigEndian, uint32(len(data)))
	start := buf.Len()
	buf.WriteString(typ)
	buf.Write(data)
	_ = binary.Write(buf, binary.BigEndian, crc32.ChecksumIEEE(buf.Bytes()[start:]))
}

func TestImageWithTooManyPixelsIsNotDecoded(t *testing.T) {
	const side = 12_000
	var img bytes.Buffer
	img.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], side)
	binary.BigEndian.PutUint32(ihdr[4:], side)
	ihdr[8] = 8
	pngChunk(&img, "IHDR", ihdr)
	var idat bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	row := make([]byte, side+1)
	for range side {
		_, _ = zw.Write(row)
	}
	_ = zw.Close()
	pngChunk(&img, "IDAT", idat.Bytes())
	pngChunk(&img, "IEND", nil)

	path := filepath.Join(t.TempDir(), "bomb.png")
	if err := os.WriteFile(path, img.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	r, _ := Analyze(context.Background(), path, "image/png", "bomb.png", time.UTC)
	runtime.ReadMemStats(&after)
	if r.Thumb != nil {
		t.Fatalf("a %dx%d image was decoded", side, side)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 64<<20 {
		t.Fatalf("reading a %d KB image took %d MB", img.Len()>>10, grew>>20)
	}
}

func colourAt(img image.Image, x, y int) string {
	r, g, b, _ := img.At(x, y).RGBA()
	switch r, g, b = r>>8, g>>8, b>>8; {
	case r > 200 && g > 200 && b > 200:
		return "white"
	case r > 150 && g < 90 && b < 90:
		return "red"
	case g > 120 && r < 90 && b < 90:
		return "green"
	case b > 150 && r < 90 && g < 90:
		return "blue"
	}
	return "other"
}

func TestHEICPhotoIsConvertedUprightWithItsDate(t *testing.T) {
	testtools.Need(t, "heif-convert")
	path := filepath.Join("testdata", "phone.heic")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	r, err := Analyze(context.Background(), path, "image/heic", "phone.heic", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if r.Thumb == nil || r.Preview == nil {
		t.Fatal("the photo wasn't decoded; on Ubuntu heif-convert reads HEIC only with the package libheif-plugin-libde265 installed")
	}
	if r.Width != 64 || r.Height != 96 {
		t.Fatalf("read as %dx%d, want 64x96", r.Width, r.Height)
	}
	if r.TakenAt == nil || r.TakenAt.Format(time.DateTime) != "2026-07-04 09:30:00" {
		t.Fatalf("taken at %v, want 2026-07-04 09:30:00", r.TakenAt)
	}

	converted, mime, _, err := TransformImage(context.Background(), data, "phone.heic", ImageTransformSpec{Format: "png"})
	if err != nil || mime != "image/png" {
		t.Fatalf("converting to PNG: %s %v", mime, err)
	}
	for name, raw := range map[string][]byte{"thumbnail": r.Thumb, "preview": r.Preview, "converted PNG": converted} {
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if size := img.Bounds().Size(); size != image.Pt(64, 96) {
			t.Fatalf("%s is %v, want 64x96", name, size)
		}
		corners := [4]string{colourAt(img, 8, 8), colourAt(img, 56, 8), colourAt(img, 8, 88), colourAt(img, 56, 88)}
		if want := [4]string{"blue", "red", "white", "green"}; corners != want {
			t.Fatalf("%s has corners %v, want %v", name, corners, want)
		}
	}
}
