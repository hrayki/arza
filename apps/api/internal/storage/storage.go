package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/media"
)

const (
	snapshotPrefix = "snapshots/"
	leaseKey       = "snapshots/lease.json"
)

type S3Config struct {
	Endpoint           string
	Region             string
	Bucket             string
	AccessKeyID        string
	SecretAccessKey    string
	SnapshotPassphrase string
}

func (c S3Config) Enabled() bool {
	return c.Bucket != "" && c.AccessKeyID != "" && c.SecretAccessKey != ""
}

type Manager struct {
	dataDir    string
	files      media.Store
	remote     bool
	passphrase string
}

func New(dataDir string, s3 S3Config) (*Manager, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	if s3.Enabled() {
		region := s3.Region
		if region == "" {
			region = "auto"
		}
		st, err := media.NewS3(s3.Endpoint, region, s3.Bucket, s3.AccessKeyID, s3.SecretAccessKey)
		if err != nil {
			return nil, fmt.Errorf("s3 storage: %w", err)
		}
		return &Manager{
			dataDir:    dataDir,
			files:      st,
			remote:     true,
			passphrase: s3.SnapshotPassphrase,
		}, nil
	}
	filesDir := filepath.Join(dataDir, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return nil, err
	}
	return &Manager{
		dataDir:    dataDir,
		files:      media.Dir(filesDir),
		remote:     false,
		passphrase: s3.SnapshotPassphrase,
	}, nil
}

func (m *Manager) Files() media.Store { return m.files }
func (m *Manager) Remote() bool       { return m.remote }
func (m *Manager) DataDir() string    { return m.dataDir }

type Lease struct {
	InstanceID string    `json:"instance_id"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (m *Manager) TouchLease(ctx context.Context, instanceID string) error {
	if !m.remote {
		return nil
	}
	raw, _ := json.Marshal(Lease{InstanceID: instanceID, UpdatedAt: time.Now().UTC()})
	return m.files.Put(ctx, leaseKey, raw, "application/json")
}

func (m *Manager) CheckLease(ctx context.Context, instanceID string) (*Lease, error) {
	if !m.remote {
		return nil, nil
	}
	rc, _, err := m.files.Get(ctx, leaseKey)
	if errors.Is(err, media.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var l Lease
	if err := json.NewDecoder(rc).Decode(&l); err != nil {
		return nil, nil
	}
	if l.InstanceID != "" && l.InstanceID != instanceID && time.Since(l.UpdatedAt) < 5*time.Minute {
		return &l, nil
	}
	return nil, nil
}

func (m *Manager) WriteSnapshot(ctx context.Context, sqlDB *sql.DB, label string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "arza-snap-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)
	rawPath := filepath.Join(tmpDir, "arza.db")
	if err := db.Snapshot(ctx, sqlDB, rawPath); err != nil {
		return "", err
	}
	data, err := os.ReadFile(rawPath)
	if err != nil {
		return "", err
	}
	ext := ".db"
	if m.passphrase != "" {
		enc, err := encryptAge(data, m.passphrase)
		if err != nil {
			return "", err
		}
		data = enc
		ext = ".db.age"
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	name := stamp
	if label != "" {
		name += "-" + label
	}
	key := snapshotPrefix + name + ext
	if m.remote {
		if err := m.files.Put(ctx, key, data, "application/octet-stream"); err != nil {
			return "", err
		}
		return key, nil
	}
	localPath := filepath.Join(m.dataDir, "snapshots", name+ext)
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(localPath, data, 0o600); err != nil {
		return "", err
	}
	return localPath, nil
}

func (m *Manager) ListSnapshots(ctx context.Context) ([]string, error) {
	if m.remote {
		keys, err := m.files.List(ctx, snapshotPrefix)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, k := range keys {
			if strings.HasSuffix(k, ".db") || strings.HasSuffix(k, ".db.age") {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out, nil
	}
	dir := filepath.Join(m.dataDir, "snapshots")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && (strings.HasSuffix(e.Name(), ".db") || strings.HasSuffix(e.Name(), ".db.age")) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func (m *Manager) RestoreLatestRemote(ctx context.Context, dstPath string) (bool, error) {
	if !m.remote {
		return false, nil
	}
	snaps, err := m.ListSnapshots(ctx)
	if err != nil || len(snaps) == 0 {
		return false, err
	}
	latest := snaps[len(snaps)-1]
	if err := m.RestoreFromKey(ctx, latest, dstPath); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Manager) RestoreFromKey(ctx context.Context, keyOrPath, dstPath string) error {
	var data []byte
	var err error
	if m.remote && strings.HasPrefix(keyOrPath, snapshotPrefix) {
		rc, _, getErr := m.files.Get(ctx, keyOrPath)
		if getErr != nil {
			return getErr
		}
		data, err = io.ReadAll(rc)
		rc.Close()
	} else {
		data, err = os.ReadFile(keyOrPath)
	}
	if err != nil {
		return err
	}
	if strings.HasSuffix(keyOrPath, ".age") {
		if m.passphrase == "" {
			return errors.New("snapshot is encrypted: set ARZA_SNAPSHOT_PASSPHRASE")
		}
		data, err = decryptAge(data, m.passphrase)
		if err != nil {
			return fmt.Errorf("decrypt snapshot: %w", err)
		}
	}
	tmpDir, err := os.MkdirTemp("", "arza-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	tmpFile := filepath.Join(tmpDir, "arza.db")
	if err := os.WriteFile(tmpFile, data, 0o600); err != nil {
		return err
	}
	checkDB, err := db.Open(tmpFile)
	if err != nil {
		return fmt.Errorf("invalid snapshot: %w", err)
	}
	checkErr := db.CheckIntegrity(ctx, checkDB)
	checkDB.Close()
	if checkErr != nil {
		return checkErr
	}
	return db.RestoreFile(tmpFile, dstPath)
}

func (m *Manager) PruneSnapshots(ctx context.Context, keep int) error {
	if keep <= 0 {
		return nil
	}
	snaps, err := m.ListSnapshots(ctx)
	if err != nil || len(snaps) <= keep {
		return err
	}
	for _, s := range snaps[:len(snaps)-keep] {
		if m.remote {
			_ = m.files.Delete(ctx, s)
		} else {
			_ = os.Remove(s)
		}
	}
	return nil
}

func encryptAge(plain []byte, passphrase string) ([]byte, error) {
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, r)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decryptAge(cipher []byte, passphrase string) ([]byte, error) {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	r, err := age.Decrypt(bytes.NewReader(cipher), id)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}
