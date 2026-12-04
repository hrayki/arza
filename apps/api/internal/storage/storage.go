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
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/media"
)

const (
	snapshotPrefix = "snapshots/"
	leaseKey       = "snapshots/lease.json"
	binaryPrefix   = "server-binary/"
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
	id         string
	ttl        time.Duration
	poll       time.Duration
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
		return NewRemote(dataDir, st, s3.SnapshotPassphrase)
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
		id:         uuid.NewString(),
	}, nil
}

func NewRemote(dataDir string, files media.Store, passphrase string) (*Manager, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	return &Manager{dataDir: dataDir, files: files, remote: true, passphrase: passphrase, id: uuid.NewString()}, nil
}

func (m *Manager) Files() media.Store { return m.files }
func (m *Manager) Remote() bool       { return m.remote }
func (m *Manager) DataDir() string    { return m.dataDir }
func (m *Manager) InstanceID() string { return m.id }

var (
	ErrLeaseHeld = errors.New("another server holds this bucket")
	ErrLeaseLost = errors.New("another server took over this bucket")
)

const LeaseTTL = 90 * time.Second

type Lease struct {
	InstanceID string    `json:"instance_id"`
	UpdatedAt  time.Time `json:"updated_at"`
	Released   bool      `json:"released,omitempty"`
}

func (l *Lease) heldBy(other string, ttl time.Duration) bool {
	return l != nil && !l.Released && l.InstanceID != "" && l.InstanceID != other && time.Since(l.UpdatedAt) < ttl
}

func (m *Manager) readLease(ctx context.Context) (*Lease, error) {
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
	return &l, nil
}

func (m *Manager) writeLease(ctx context.Context, l Lease) error {
	l.UpdatedAt = time.Now().UTC()
	raw, _ := json.Marshal(l)
	return m.files.Put(ctx, leaseKey, raw, "application/json")
}

func (m *Manager) leaseTTL() time.Duration {
	if m.ttl > 0 {
		return m.ttl
	}
	return LeaseTTL
}

func (m *Manager) AcquireLease(ctx context.Context, wait time.Duration, waiting func(Lease)) error {
	if !m.remote {
		return nil
	}
	poll, settle := 2*time.Second, time.Second
	if m.poll > 0 {
		poll, settle = m.poll, m.poll
	}
	deadline := time.Now().Add(wait)
	told := false
	for {
		l, err := m.readLease(ctx)
		if err != nil {
			return fmt.Errorf("read lease: %w", err)
		}
		if !l.heldBy(m.id, m.leaseTTL()) {
			if err := m.writeLease(ctx, Lease{InstanceID: m.id}); err != nil {
				return fmt.Errorf("write lease: %w", err)
			}
			if err := sleepCtx(ctx, settle); err != nil {
				return err
			}
			l, err = m.readLease(ctx)
			if err != nil {
				return fmt.Errorf("read lease: %w", err)
			}
			if l != nil && l.InstanceID == m.id {
				return nil
			}
			continue
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s, last seen %s ago)", ErrLeaseHeld, l.InstanceID, time.Since(l.UpdatedAt).Round(time.Second))
		}
		if !told && waiting != nil {
			waiting(*l)
			told = true
		}
		if err := sleepCtx(ctx, poll); err != nil {
			return err
		}
	}
}

func (m *Manager) TouchLease(ctx context.Context) error {
	if !m.remote {
		return nil
	}
	l, err := m.readLease(ctx)
	if err != nil {
		return err
	}
	if l != nil && l.InstanceID != m.id {
		return ErrLeaseLost
	}
	return m.writeLease(ctx, Lease{InstanceID: m.id})
}

func (m *Manager) ReleaseLease(ctx context.Context) error {
	if !m.remote {
		return nil
	}
	l, err := m.readLease(ctx)
	if err != nil {
		return err
	}
	if l == nil || l.InstanceID != m.id {
		return nil
	}
	return m.writeLease(ctx, Lease{InstanceID: m.id, Released: true})
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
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
	at := time.Now().UTC().Truncate(time.Second)
	if m.remote {
		if snaps, err := m.ListSnapshots(ctx); err == nil && len(snaps) > 0 {
			if last, ok := snapshotTime(snaps[len(snaps)-1]); ok && !at.After(last) {
				at = last.Add(time.Second)
			}
		}
	}
	name := at.Format("20060102T150405Z")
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

func (m *Manager) PruneSnapshots(ctx context.Context) error {
	snaps, err := m.ListSnapshots(ctx)
	if err != nil {
		return err
	}
	for _, s := range snapshotsToPrune(snaps, time.Now().UTC()) {
		if m.remote {
			_ = m.files.Delete(ctx, s)
		} else {
			_ = os.Remove(s)
		}
	}
	return nil
}

func snapshotTime(name string) (time.Time, bool) {
	base := filepath.Base(name)
	if len(base) < 16 {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102T150405Z", base[:16])
	return t, err == nil
}

func snapshotsToPrune(sorted []string, now time.Time) []string {
	const keepNewest = 24
	hours := map[string]bool{}
	days := map[string]bool{}
	var prune []string
	for i := len(sorted) - 1; i >= 0; i-- {
		name := sorted[i]
		t, ok := snapshotTime(name)
		if !ok {
			continue
		}
		hour, day, age := t.Format("2006010215"), t.Format("20060102"), now.Sub(t)
		keep := len(sorted)-i <= keepNewest ||
			(age < 48*time.Hour && !hours[hour]) ||
			(age < 30*24*time.Hour && !days[day])
		if !keep {
			prune = append(prune, name)
			continue
		}
		hours[hour] = true
		days[day] = true
	}
	return prune
}

type Binary struct {
	Version  string
	Data     []byte
	Sig      []byte
	SigMLDSA []byte
}

func (m *Manager) SaveBinary(ctx context.Context, name string, b Binary) error {
	if !m.remote {
		return nil
	}
	if err := m.files.Put(ctx, binaryPrefix+name, b.Data, "application/octet-stream"); err != nil {
		return err
	}
	if err := m.files.Put(ctx, binaryPrefix+name+".sig", b.Sig, "application/octet-stream"); err != nil {
		return err
	}
	if err := m.files.Put(ctx, binaryPrefix+name+".mldsa.sig", b.SigMLDSA, "application/octet-stream"); err != nil {
		return err
	}
	return m.files.Put(ctx, binaryPrefix+name+".version", []byte(b.Version), "text/plain")
}

func (m *Manager) LoadBinary(ctx context.Context, name string) (*Binary, error) {
	if !m.remote {
		return nil, nil
	}
	get := func(key string) ([]byte, error) {
		rc, _, err := m.files.Get(ctx, binaryPrefix+key)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 256<<20))
	}
	ver, err := get(name + ".version")
	if errors.Is(err, media.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := get(name)
	if err != nil {
		return nil, err
	}
	sig, err := get(name + ".sig")
	if err != nil {
		return nil, err
	}
	pq, err := get(name + ".mldsa.sig")
	if err != nil && !errors.Is(err, media.ErrNotFound) {
		return nil, err
	}
	return &Binary{Version: strings.TrimSpace(string(ver)), Data: data, Sig: sig, SigMLDSA: pq}, nil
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
