package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// A store that joins parts the way R2 does: every part but the last must have the same length.
type r2like struct {
	Dir
	mu    sync.Mutex
	sizes map[string]map[int]int64
	rule  bool
}

func (s *r2like) PutPart(ctx context.Context, key, upload string, n int, r io.Reader, size int64, last bool) (string, error) {
	s.mu.Lock()
	if s.sizes[upload] == nil {
		s.sizes[upload] = map[int]int64{}
	}
	s.sizes[upload][n] = size
	s.mu.Unlock()
	return s.Dir.PutPart(ctx, key, upload, n, r, size, last)
}

func (s *r2like) FinishParts(ctx context.Context, key, upload string, parts []string) error {
	if s.rule {
		for i := 2; i < len(parts); i++ {
			if s.sizes[upload][i] != s.sizes[upload][1] {
				return fmt.Errorf("All non-trailing parts must have the same length.")
			}
		}
	}
	return s.Dir.FinishParts(ctx, key, upload, parts)
}

func sealedOver(t *testing.T, rule bool) (*Sealed, *r2like) {
	st := &r2like{Dir: Dir(t.TempDir()), sizes: map[string]map[int]int64{}, rule: rule}
	keys := func(_ context.Context, ws uuid.UUID, salt []byte) ([]byte, error) {
		sum := sha256.Sum256(append(ws[:], salt...))
		return sum[:], nil
	}
	return &Sealed{Store: st, Keys: keys, PartSize: 8 << 20}, st
}

func upload(t *testing.T, s *Sealed, key, handle string, data []byte) error {
	ctx := context.Background()
	part := int(s.PartSize)
	chunks := max((len(data)+part-1)/part, 1)
	etags := make([]string, chunks)
	for _, i := range rand.Perm(chunks) {
		b := data[i*part : min((i+1)*part, len(data))]
		etag, err := s.PutPart(ctx, key, handle, i+1, bytes.NewReader(b), int64(len(b)), i+1 == chunks)
		if err != nil {
			t.Fatalf("part %d: %v", i+1, err)
		}
		etags[i] = etag
	}
	return s.FinishParts(ctx, key, handle, etags)
}

func check(t *testing.T, s *Sealed, key string, data []byte) {
	ctx := context.Background()
	f, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer f.Close()
	if f.Size() != int64(len(data)) {
		t.Fatalf("size %d, want %d", f.Size(), len(data))
	}
	got, err := io.ReadAll(f)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read back differs (err %v, %d bytes of %d)", err, len(got), len(data))
	}
	for i := 0; i < 40 && len(data) > 0; i++ {
		off := rand.Intn(len(data))
		n := min(rand.Intn(200_000)+1, len(data)-off)
		if i == 0 {
			off, n = max(len(data)-70_000, 0), min(70_000, len(data))
		}
		if _, err := f.Seek(int64(off), io.SeekStart); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(f, b); err != nil || !bytes.Equal(b, data[off:off+n]) {
			t.Fatalf("range %d+%d differs (err %v)", off, n, err)
		}
	}
	r, size, err := s.Get(ctx, key)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("get: %v size %d", err, size)
	}
	r.Close()
}

func bytesOf(n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(int64(n))).Read(b)
	return b
}

func TestPartsLayout(t *testing.T) {
	ctx := context.Background()
	ws := uuid.New()
	const M = 1 << 20
	sizes := []int{0, 1, 65536, 65537, 5 * M, 8*M - 1, 8 * M, 8*M + 1, 12 * M, 16 * M, 16*M + 1, 20 * M, 24 * M, 100*M + 12345}

	t.Run("new uploads join on a store with R2's rule and read back", func(t *testing.T) {
		s, _ := sealedOver(t, true)
		for _, n := range sizes {
			key := fmt.Sprintf("files/%s/%d.bin", ws, n)
			h, err := s.StartParts(ctx, key, "application/octet-stream")
			if err != nil {
				t.Fatal(err)
			}
			if h[:2] != tailParts {
				t.Fatalf("handle %q isn't marked", h)
			}
			data := bytesOf(n)
			if err := upload(t, s, key, h, data); err != nil {
				t.Fatalf("%d bytes: %v", n, err)
			}
			check(t, s, key, data)
			raw, _ := s.Store.Open(ctx, key)
			head := make([]byte, 8)
			io.ReadFull(raw, head)
			if string(head) == sealMagic || (n > 100 && bytes.Contains(head, data[:8])) {
				t.Fatalf("%d bytes: stored file starts with a header or with plain text", n)
			}
			raw.Close()
		}
	})

	t.Run("an upload begun before the change keeps its header and reads back", func(t *testing.T) {
		s, st := sealedOver(t, false)
		for _, n := range []int{1, 12 * M, 20 * M} {
			key := fmt.Sprintf("files/%s/old-%d.bin", ws, n)
			h, _ := st.StartParts(ctx, key, "")
			data := bytesOf(n)
			if err := upload(t, s, key, h, data); err != nil {
				t.Fatal(err)
			}
			check(t, s, key, data)
			raw, _ := s.Store.Open(ctx, key)
			head := make([]byte, 8)
			io.ReadFull(raw, head)
			raw.Close()
			if string(head) != sealMagic {
				t.Fatal("old-style upload lost its header")
			}
		}
	})

	t.Run("the old layout is what R2 refused: three parts fail, two pass", func(t *testing.T) {
		s, st := sealedOver(t, true)
		h, _ := st.StartParts(ctx, "x", "")
		if err := upload(t, s, fmt.Sprintf("files/%s/old3.bin", ws), h, bytesOf(20*M)); err == nil {
			t.Fatal("expected the old layout to fail with three parts")
		} else {
			t.Log("old layout, 20 MB:", err)
		}
		h, _ = st.StartParts(ctx, "y", "")
		if err := upload(t, s, fmt.Sprintf("files/%s/old2.bin", ws), h, bytesOf(12*M)); err != nil {
			t.Fatalf("old layout with two parts should pass: %v", err)
		}
	})

	t.Run("files written in one go and plain files are read as before", func(t *testing.T) {
		s, st := sealedOver(t, true)
		for _, n := range []int{0, 1, 39, 40, 41, 70000, 3 * M} {
			data := bytesOf(n)
			key := fmt.Sprintf("files/%s/stream-%d.bin", ws, n)
			if err := s.PutStream(ctx, key, bytes.NewReader(data), ""); err != nil {
				t.Fatal(err)
			}
			check(t, s, key, data)
			key = fmt.Sprintf("files/%s/put-%d.bin", ws, n)
			if err := s.Put(ctx, key, data, ""); err != nil {
				t.Fatal(err)
			}
			check(t, s, key, data)
			key = fmt.Sprintf("files/%s/plain-%d.bin", ws, n)
			if err := st.Put(ctx, key, data, ""); err != nil {
				t.Fatal(err)
			}
			check(t, s, key, data)
		}
	})

	t.Run("a damaged trailer or chunk is refused, not read as something else", func(t *testing.T) {
		s, st := sealedOver(t, true)
		key := fmt.Sprintf("files/%s/damaged.bin", ws)
		h, _ := s.StartParts(ctx, key, "")
		data := bytesOf(9 * M)
		if err := upload(t, s, key, h, data); err != nil {
			t.Fatal(err)
		}
		raw, _, _ := st.Get(ctx, key)
		b, _ := io.ReadAll(raw)
		raw.Close()
		b[len(b)/2] ^= 1
		st.Put(ctx, key, b, "")
		f, err := s.Open(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(f); err != ErrCorrupt {
			t.Fatalf("a flipped bit read back with err %v", err)
		}
		f.Close()
	})
}
