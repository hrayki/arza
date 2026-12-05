package e2e

import (
	"bytes"
	"crypto/rand"
	"io"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type heldReader struct {
	r       io.Reader
	started func()
	release <-chan struct{}
	once    sync.Once
}

func (h *heldReader) Read(p []byte) (int, error) {
	h.once.Do(func() {
		h.started()
		<-h.release
	})
	return h.r.Read(p)
}

func TestPartsSentAtOnceAllArrive(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	data := make([]byte, 2*service.DefaultChunkSize+1234)
	_, _ = rand.Read(data)

	up, err := svc.StartUpload(ctx, "film.bin", "application/octet-stream", int64(len(data)), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	var reading, sent sync.WaitGroup
	release := make(chan struct{})
	errs := make([]error, 3)
	for n := 1; n <= 3; n++ {
		chunk := data[(n-1)*service.DefaultChunkSize : min(n*service.DefaultChunkSize, len(data))]
		reading.Add(1)
		sent.Add(1)
		go func() {
			defer sent.Done()
			body := &heldReader{r: bytes.NewReader(chunk), started: reading.Done, release: release}
			errs[n-1] = svc.PutUploadPart(ctx, up.ID, n, body, int64(len(chunk)))
		}()
	}
	reading.Wait()
	close(release)
	sent.Wait()
	for n, err := range errs {
		if err != nil {
			t.Fatalf("part %d: %v", n+1, err)
		}
	}
	e, _, err := svc.FinishUpload(ctx, up.ID)
	if err != nil {
		t.Fatalf("finish: %v", err)
	}
	blob, err := svc.FileVariant(ctx, e.ID, "content")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer blob.Body.Close()
	stored, _ := io.ReadAll(blob.Body)
	if !bytes.Equal(stored, data) {
		t.Fatalf("stored %d bytes of the %d sent", len(stored), len(data))
	}
}

func TestUploadMissingItsLastPartIsRefused(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	data := make([]byte, service.DefaultChunkSize+1234)
	_, _ = rand.Read(data)
	up, err := svc.StartUpload(ctx, "film.bin", "application/octet-stream", int64(len(data)), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := svc.PutUploadPart(ctx, up.ID, 1, bytes.NewReader(data[:service.DefaultChunkSize]), service.DefaultChunkSize); err != nil {
		t.Fatalf("part 1: %v", err)
	}
	if e, _, err := svc.FinishUpload(ctx, up.ID); err == nil {
		t.Fatalf("a file missing its last part was stored as %v bytes", e.Metadata["size"])
	}
	if err := svc.PutUploadPart(ctx, up.ID, 2, bytes.NewReader(data[service.DefaultChunkSize:]), 1234); err != nil {
		t.Fatalf("the missing part can still be sent after a refused finish: %v", err)
	}
	if _, _, err := svc.FinishUpload(ctx, up.ID); err != nil {
		t.Fatalf("finish with every part: %v", err)
	}
}

func TestCreatedFileLandsInTheFolderAsked(t *testing.T) {
	svc, _ := newTestService(t)
	actx := aiCtx("Claude")
	var folders []*domain.Entity
	for _, name := range []string{"A", "B"} {
		f, err := svc.CreateEntity(userCtx("owner"), service.CreateEntityInput{Type: "file_folder", Title: name})
		if err != nil {
			t.Fatal(err)
		}
		folders = append(folders, f)
	}
	create := func(folder uuid.UUID) (*domain.Entity, bool) {
		t.Helper()
		e, dup, err := svc.CreateFileFromContent(actx, service.CreateFileInput{Name: "notes.md", Content: "same words", FolderID: &folder})
		if err != nil {
			t.Fatal(err)
		}
		return e, dup
	}
	a, _ := create(folders[0].ID)
	b, dup := create(folders[1].ID)
	if dup || b.ID == a.ID || b.ParentID == nil || *b.ParentID != folders[1].ID {
		t.Fatalf("the file for B is %+v (duplicate=%v)", b.ParentID, dup)
	}
	if again, dup := create(folders[1].ID); !dup || again.ID != b.ID {
		t.Fatal("the same content in the same folder should be the same file")
	}
}
