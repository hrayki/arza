package files

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
	"testing"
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
	r := Analyze(context.Background(), path, "image/png", "bomb.png")
	runtime.ReadMemStats(&after)
	if r.Thumb != nil {
		t.Fatalf("a %dx%d image was decoded", side, side)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 64<<20 {
		t.Fatalf("reading a %d KB image took %d MB", img.Len()>>10, grew>>20)
	}
}
