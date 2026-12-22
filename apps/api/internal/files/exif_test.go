package files

import (
	"encoding/binary"
	"slices"
	"testing"
	"time"
)

func exifOf(order binary.AppendByteOrder, start string, fields ...uint32) []byte {
	b := order.AppendUint32([]byte(start), 8)
	b = order.AppendUint16(b, uint16(len(fields)/4))
	for f := range slices.Chunk(fields, 4) {
		b = order.AppendUint16(order.AppendUint16(b, uint16(f[0])), uint16(f[1]))
		b = order.AppendUint32(b, f[2])
		if f[1] == typeShort {
			b = order.AppendUint16(order.AppendUint16(b, uint16(f[3])), 0)
		} else {
			b = order.AppendUint32(b, f[3])
		}
	}
	return order.AppendUint32(b, 0)
}

func inJPEG(exif []byte) []byte {
	head := []byte{0xff, 0xd8, 0xff, 0xe0, 0, 4, 1, 1, 0xff, 0xe1}
	head = binary.BigEndian.AppendUint16(head, uint16(len(exif)+8))
	return append(append(head, "Exif\x00\x00"...), exif...)
}

func TestAPhotosDateAndOrientationAreRead(t *testing.T) {
	tokyo := time.FixedZone("Tokyo", 9*3600)
	const taken = "2021:06:10 12:00:00\x00"
	big := exifOf(binary.BigEndian, "MM\x00*", tagOrientation, typeShort, 1, 6, tagExifFields, typeLong, 1, 38)
	big = append(big, exifOf(binary.BigEndian, "", tagTaken, typeASCII, 20, 56)[4:]...)
	big = append(big, taken...)
	little := append(exifOf(binary.LittleEndian, "II*\x00", tagOrientation, typeShort, 1, 3, tagDateTime, typeASCII, 20, 38), taken...)
	for name, c := range map[string]struct {
		picture     []byte
		orientation int
	}{"a JPEG": {inJPEG(big), 6}, "a TIFF": {little, 3}} {
		if at := takenAt(c.picture, tokyo); at == nil || at.UTC().Format(time.RFC3339) != "2021-06-10T03:00:00Z" {
			t.Errorf("%s: taken %v", name, at)
		}
		if got := exifOrientation(c.picture); got != c.orientation {
			t.Errorf("%s: orientation %d, want %d", name, got, c.orientation)
		}
		for cut := range c.picture {
			takenAt(c.picture[:cut], tokyo)
			exifOrientation(c.picture[:cut])
		}
	}
	for name, exif := range map[string][]byte{
		"a field of 4 GB":          exifOf(binary.LittleEndian, "II*\x00", tagDateTime, typeASCII, 0xffffffff, 8),
		"fields that end nowhere":  exifOf(binary.LittleEndian, "II*\x00", tagExifFields, typeLong, 1, 0xfffffff0),
		"fields inside themselves": exifOf(binary.LittleEndian, "II*\x00", tagExifFields, typeLong, 1, 8),
	} {
		if at := takenAt(exif, tokyo); at != nil {
			t.Errorf("%s: taken %v", name, at)
		}
	}
}
