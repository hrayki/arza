package storage

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/media"
)

type S3Config struct {
	Endpoint           string
	Region             string
	Bucket             string
	AccessKeyID        string
	SecretAccessKey    string
	SnapshotPassphrase string
	Transport          http.RoundTripper
}

func (c S3Config) Enabled() bool {
	return c.Bucket != "" && c.AccessKeyID != "" && c.SecretAccessKey != ""
}

type Manager struct {
	dataDir    string
	files      media.Store
	bucket     *media.S3
	passphrase string
	id         string
	hold       hold
}

func New(dataDir string, s3 S3Config) (*Manager, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{dataDir: dataDir, passphrase: s3.SnapshotPassphrase, id: uuid.NewString(), hold: newHold()}
	if !s3.Enabled() {
		filesDir := filepath.Join(dataDir, "files")
		if err := os.MkdirAll(filesDir, 0o700); err != nil {
			return nil, err
		}
		m.files = media.Dir(filesDir)
		return m, nil
	}
	region := s3.Region
	if region == "" {
		region = "auto"
	}
	bucket, err := media.NewS3(s3.Endpoint, region, s3.Bucket, s3.AccessKeyID, s3.SecretAccessKey, s3.Transport)
	if err != nil {
		return nil, fmt.Errorf("s3 storage: %w", err)
	}
	m.bucket, m.files = bucket, bucket
	return m, nil
}

func (m *Manager) Files() media.Store { return m.files }
func (m *Manager) Remote() bool       { return m.bucket != nil }
