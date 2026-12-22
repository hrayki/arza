package media_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

func TestContentThatIsCutShortIsNotStored(t *testing.T) {
	bucket := s3test.New(t)
	for name, s3 := range map[string]storage.S3Config{"a folder": {}, "a bucket": bucket.Link().Config()} {
		m, err := storage.New(t.TempDir(), s3)
		if err != nil {
			t.Fatal(err)
		}
		cut := io.MultiReader(strings.NewReader("half of it"), iotest.ErrReader(io.ErrUnexpectedEOF))
		if err := m.Files().PutStream(context.Background(), "files/a/original.bin", cut, "text/plain"); err == nil {
			t.Errorf("%s: an upload that stopped halfway was stored without an error", name)
		}
		if there, err := m.Files().Has(context.Background(), "files/a/original.bin"); err != nil || there {
			t.Errorf("%s: half a file is stored: %v %v", name, there, err)
		}
	}
}
