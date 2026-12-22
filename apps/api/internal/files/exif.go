package files

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"
)

const (
	tagOrientation = 0x0112
	tagDateTime    = 0x0132
	tagExifFields  = 0x8769
	tagTaken       = 0x9003

	typeASCII = 2
	typeShort = 3
	typeLong  = 4
)

type tiff struct {
	data  []byte
	order binary.ByteOrder
}

type tiffField struct {
	kind  uint16
	count uint32
	value []byte
}

func exifIn(picture []byte) (tiff, bool) {
	if t, ok := tiffIn(picture); ok || !bytes.HasPrefix(picture, []byte{0xff, 0xd8}) {
		return t, ok
	}
	for at := 2; at+4 <= len(picture) && picture[at] == 0xff; {
		marker, size := picture[at+1], int(binary.BigEndian.Uint16(picture[at+2:]))
		if marker == 0xff {
			at++
			continue
		}
		if marker == 0xda || marker == 0xd9 || size < 2 || at+2+size > len(picture) {
			break
		}
		if body, ok := bytes.CutPrefix(picture[at+4:at+2+size], []byte("Exif\x00\x00")); ok && marker == 0xe1 {
			return tiffIn(body)
		}
		at += 2 + size
	}
	return tiff{}, false
}

func tiffIn(data []byte) (tiff, bool) {
	switch {
	case bytes.HasPrefix(data, []byte("II*\x00")):
		return tiff{data, binary.LittleEndian}, true
	case bytes.HasPrefix(data, []byte("MM\x00*")):
		return tiff{data, binary.BigEndian}, true
	}
	return tiff{}, false
}

func (t tiff) from(at uint32, size int) []byte {
	if uint64(at)+uint64(size) > uint64(len(t.data)) {
		return nil
	}
	return t.data[at : int(at)+size]
}

func (t tiff) fields(at uint32) map[uint16]tiffField {
	head := t.from(at, 2)
	if head == nil {
		return nil
	}
	fields := map[uint16]tiffField{}
	for i := range uint32(t.order.Uint16(head)) {
		entry := t.from(at+2+i*12, 12)
		if entry == nil {
			break
		}
		fields[t.order.Uint16(entry)] = tiffField{t.order.Uint16(entry[2:]), t.order.Uint32(entry[4:]), entry[8:]}
	}
	return fields
}

func (t tiff) first() map[uint16]tiffField {
	at := t.from(4, 4)
	if at == nil {
		return nil
	}
	return t.fields(t.order.Uint32(at))
}

func (t tiff) number(f tiffField) uint32 {
	switch {
	case f.kind == typeShort && f.count > 0:
		return uint32(t.order.Uint16(f.value))
	case f.kind == typeLong && f.count > 0:
		return t.order.Uint32(f.value)
	}
	return 0
}

func (t tiff) text(f tiffField) string {
	if f.kind != typeASCII || uint64(f.count) > uint64(len(t.data)) {
		return ""
	}
	text := f.value
	if f.count > 4 {
		text = t.from(t.order.Uint32(f.value), int(f.count))
	}
	return strings.TrimRight(string(text), "\x00 ")
}

func takenAt(picture []byte, ownersZone *time.Location) *time.Time {
	t, ok := exifIn(picture)
	if !ok {
		return nil
	}
	first := t.first()
	for _, f := range []tiffField{t.fields(t.number(first[tagExifFields]))[tagTaken], first[tagDateTime]} {
		if at, err := time.ParseInLocation("2006:01:02 15:04:05", t.text(f), ownersZone); err == nil && at.Year() > 1900 {
			return &at
		}
	}
	return nil
}

func exifOrientation(picture []byte) int {
	t, ok := exifIn(picture)
	if !ok {
		return 1
	}
	return int(t.number(t.first()[tagOrientation]))
}
