package media

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Sealed encrypts what belongs to a workspace (files/, exports/, imports/, shots/ followed by
// the workspace's id) with a key of that workspace's, in chunks so ranges can be read.
type Sealed struct {
	Store
	Keys     func(ctx context.Context, ws uuid.UUID, salt []byte) ([]byte, error)
	PartSize int64
}

// A sealed file is its salt and the encrypted chunks. Written in one go, the magic and salt come first (ARZAENC1).
// Uploaded in parts, the salt and magic come last (ARZAENC2), on the last part: a bucket like R2 only joins parts
// whose lengths are all the same but the last one's, and a header on the first part made it longer than the rest.
const (
	sealMagic  = "ARZAENC1"
	tailMagic  = "ARZAENC2"
	saltSize   = 32
	headerSize = len(sealMagic) + saltSize
	chunkSize  = 64 << 10
	tagSize    = 16

	// tailParts marks an upload whose parts end with the salt and magic; one begun before that keeps its header.
	tailParts = "t:"
)

var ErrCorrupt = errors.New("media: encrypted file is damaged")

var sealedPrefixes = map[string]bool{"files": true, "exports": true, "imports": true, "shots": true}

func IsBucket(st Store) bool {
	if s, ok := st.(*Sealed); ok {
		st = s.Store
	}
	_, ok := st.(*S3)
	return ok
}

func keyOwner(key string) (uuid.UUID, bool) {
	parts := strings.SplitN(key, "/", 3)
	if len(parts) < 3 || !sealedPrefixes[parts[0]] {
		return uuid.Nil, false
	}
	ws, err := uuid.Parse(parts[1])
	return ws, err == nil
}

func (s *Sealed) aead(ctx context.Context, key string, salt []byte) (cipher.AEAD, bool, error) {
	ws, ok := keyOwner(key)
	if !ok {
		return nil, false, nil
	}
	k, err := s.Keys(ctx, ws, salt)
	if err != nil {
		return nil, true, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, true, err
	}
	a, err := cipher.NewGCM(block)
	return a, true, err
}

func nonce(n int64) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[4:], uint64(n))
	return b
}

func sealedSize(plain int64) int64 {
	full, rem := plain/chunkSize, plain%chunkSize
	n := full * (chunkSize + tagSize)
	if rem > 0 {
		n += rem + tagSize
	}
	return n
}

func plainSize(sealed int64) (int64, error) {
	full, rem := sealed/(chunkSize+tagSize), sealed%(chunkSize+tagSize)
	if rem > 0 && rem <= tagSize {
		return 0, ErrCorrupt
	}
	n := full * chunkSize
	if rem > 0 {
		n += rem - tagSize
	}
	return n, nil
}

type sealReader struct {
	src   io.Reader
	aead  cipher.AEAD
	next  int64
	out   []byte
	plain []byte
	done  bool
}

func (r *sealReader) Read(p []byte) (int, error) {
	for len(r.out) == 0 {
		if r.done {
			return 0, io.EOF
		}
		n, err := io.ReadFull(r.src, r.plain)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			r.done = true
		} else if err != nil {
			return 0, err
		}
		if n > 0 {
			r.out = r.aead.Seal(r.out[:0], nonce(r.next), r.plain[:n], nil)
			r.next++
		}
	}
	n := copy(p, r.out)
	r.out = r.out[n:]
	return n, nil
}

func (s *Sealed) sealing(ctx context.Context, key string, src io.Reader, salt []byte, first int64, header bool) (io.Reader, bool, error) {
	if salt == nil {
		salt = make([]byte, saltSize)
		if _, err := rand.Read(salt); err != nil {
			return nil, false, err
		}
	}
	a, ok, err := s.aead(ctx, key, salt)
	if !ok || err != nil {
		return src, false, err
	}
	r := io.Reader(&sealReader{src: src, aead: a, next: first, plain: make([]byte, chunkSize), out: make([]byte, 0, chunkSize+tagSize)})
	if header {
		r = io.MultiReader(bytes.NewReader(append([]byte(sealMagic), salt...)), r)
	}
	return r, true, nil
}

func (s *Sealed) Put(ctx context.Context, key string, data []byte, contentType string) error {
	r, ok, err := s.sealing(ctx, key, bytes.NewReader(data), nil, 0, true)
	if err != nil {
		return err
	}
	if !ok {
		return s.Store.Put(ctx, key, data, contentType)
	}
	sealed, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return s.Store.Put(ctx, key, sealed, contentType)
}

func (s *Sealed) PutStream(ctx context.Context, key string, src io.Reader, contentType string) error {
	r, _, err := s.sealing(ctx, key, src, nil, 0, true)
	if err != nil {
		return err
	}
	return s.Store.PutStream(ctx, key, r, contentType)
}

func partSalt(key, upload string) []byte {
	sum := sha256.Sum256([]byte("part/" + key + "/" + upload))
	return sum[:]
}

func (s *Sealed) StartParts(ctx context.Context, key, contentType string) (string, error) {
	upload, err := s.Store.StartParts(ctx, key, contentType)
	if _, ok := keyOwner(key); !ok || err != nil {
		return upload, err
	}
	return tailParts + upload, nil
}

func (s *Sealed) PutPart(ctx context.Context, key, upload string, n int, src io.Reader, size int64, last bool) (string, error) {
	if _, ok := keyOwner(key); !ok {
		return s.Store.PutPart(ctx, key, upload, n, src, size, last)
	}
	if s.PartSize%chunkSize != 0 || size > s.PartSize {
		return "", fmt.Errorf("media: part %d is %d bytes, more than %d", n, size, s.PartSize)
	}
	upload, tail := strings.CutPrefix(upload, tailParts)
	salt := partSalt(key, upload)
	r, _, err := s.sealing(ctx, key, src, salt, int64(n-1)*(s.PartSize/chunkSize), !tail && n == 1)
	if err != nil {
		return "", err
	}
	out := sealedSize(size)
	switch {
	case tail && last:
		r = io.MultiReader(r, bytes.NewReader(append(salt, tailMagic...)))
		out += int64(headerSize)
	case !tail && n == 1:
		out += int64(headerSize)
	}
	return s.Store.PutPart(ctx, key, upload, n, r, out, last)
}

func (s *Sealed) FinishParts(ctx context.Context, key, upload string, parts []string) error {
	return s.Store.FinishParts(ctx, key, strings.TrimPrefix(upload, tailParts), parts)
}

func (s *Sealed) AbortParts(ctx context.Context, key, upload string) error {
	return s.Store.AbortParts(ctx, key, strings.TrimPrefix(upload, tailParts))
}

func (s *Sealed) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if _, ok := keyOwner(key); !ok {
		return s.Store.Get(ctx, key)
	}
	f, err := s.Open(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	return f, f.Size(), nil
}

func (s *Sealed) Open(ctx context.Context, key string) (Reader, error) {
	f, err := s.Store.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	if _, ok := keyOwner(key); !ok {
		return f, nil
	}
	head := make([]byte, headerSize)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		f.Close()
		return nil, err
	}
	var salt []byte
	var base int64
	at := int64(-1)
	if n == headerSize && string(head[:len(sealMagic)]) == sealMagic {
		salt, base, at = head[len(sealMagic):], int64(headerSize), int64(headerSize)
	} else if n == headerSize {
		tail := make([]byte, headerSize)
		_, err := f.Seek(f.Size()-int64(headerSize), io.SeekStart)
		if err == nil {
			_, err = io.ReadFull(f, tail)
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		if string(tail[saltSize:]) == tailMagic {
			salt = tail[:saltSize]
		}
	}
	if salt == nil {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			f.Close()
			return nil, err
		}
		return f, nil
	}
	a, _, err := s.aead(ctx, key, salt)
	if err != nil {
		f.Close()
		return nil, err
	}
	size, err := plainSize(f.Size() - int64(headerSize))
	if err != nil {
		f.Close()
		return nil, err
	}
	return &openReader{src: f, aead: a, size: size, chunk: -1, base: base, end: base + f.Size() - int64(headerSize), at: at}, nil
}

type openReader struct {
	src   Reader
	aead  cipher.AEAD
	size  int64
	pos   int64
	chunk int64
	plain []byte
	buf   []byte
	base  int64
	end   int64
	at    int64
}

func (r *openReader) load(chunk int64) error {
	off := r.base + chunk*(chunkSize+tagSize)
	if r.at != off {
		if _, err := r.src.Seek(off, io.SeekStart); err != nil {
			return err
		}
		r.at = off
	}
	if r.buf == nil {
		r.buf = make([]byte, chunkSize+tagSize)
	}
	buf := r.buf
	if left := r.end - off; left < int64(len(buf)) {
		buf = buf[:max(left, 0)]
	}
	n, err := io.ReadFull(r.src, buf)
	r.at += int64(n)
	if err != nil && err != io.ErrUnexpectedEOF {
		return err
	}
	plain, err := r.aead.Open(r.plain[:0], nonce(chunk), buf[:n], nil)
	if err != nil {
		return ErrCorrupt
	}
	r.plain, r.chunk = plain, chunk
	return nil
}

func (r *openReader) Read(p []byte) (int, error) {
	if r.pos >= r.size {
		return 0, io.EOF
	}
	chunk := r.pos / chunkSize
	if chunk != r.chunk {
		if err := r.load(chunk); err != nil {
			return 0, err
		}
	}
	off := int(r.pos % chunkSize)
	if off >= len(r.plain) {
		return 0, ErrCorrupt
	}
	n := copy(p, r.plain[off:])
	r.pos += int64(n)
	return n, nil
}

func (r *openReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		offset += r.size
	}
	if offset < 0 {
		return 0, errors.New("media: seek before the start")
	}
	r.pos = offset
	return offset, nil
}

func (r *openReader) Size() int64 { return r.size }

func (r *openReader) ModTime() time.Time { return r.src.ModTime() }

func (r *openReader) Close() error { return r.src.Close() }
