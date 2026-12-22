package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/media"
)

const binaryPrefix = "server-binary/"

type Binary struct {
	Version string `json:"version"`
	File    string `json:"file"`
	Ed25519 []byte `json:"ed25519"`
	MLDSA   []byte `json:"mldsa"`
}

func (m *Manager) UploadBinary(ctx context.Context, name string, b Binary, path string) (Binary, error) {
	b.File = binaryPrefix + b.Version + "/" + name
	return b, m.bucket.PutFile(ctx, b.File, path)
}

func (m *Manager) KeepBinary(ctx context.Context, name string, b *Binary) error {
	key := binaryPrefix + name + ".json"
	if b == nil {
		return m.files.Delete(ctx, key)
	}
	record, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return m.bucket.Put(ctx, key, record, "application/json")
}

func (m *Manager) KeptBinary(ctx context.Context, name string) (*Binary, error) {
	record, err := m.bucket.GetStamped(ctx, binaryPrefix+name+".json")
	if errors.Is(err, media.ErrNotFound) {
		return m.keptByV050(ctx, name)
	}
	if err != nil {
		return nil, err
	}
	var b Binary
	if err := json.Unmarshal(record.Data, &b); err != nil {
		return nil, fmt.Errorf("read which binary the bucket keeps: %w", err)
	}
	return &b, nil
}

var v050Suffixes = []string{".version", ".sig", ".mldsa.sig"}

func (m *Manager) keptByV050(ctx context.Context, name string) (*Binary, error) {
	var parts [3][]byte
	for i, suffix := range v050Suffixes {
		got, err := m.bucket.GetStamped(ctx, binaryPrefix+name+suffix)
		if i == 0 && errors.Is(err, media.ErrNotFound) {
			return nil, nil
		}
		if err != nil && !errors.Is(err, media.ErrNotFound) {
			return nil, err
		}
		parts[i] = got.Data
	}
	return &Binary{Version: strings.TrimSpace(string(parts[0])), File: binaryPrefix + name, Ed25519: parts[1], MLDSA: parts[2]}, nil
}

func (m *Manager) DropBinary(ctx context.Context, b Binary) error {
	err := m.files.Delete(ctx, b.File)
	if strings.Count(b.File, "/") == 1 {
		for _, suffix := range v050Suffixes {
			err = errors.Join(err, m.files.Delete(ctx, b.File+suffix))
		}
	}
	return err
}

func (m *Manager) FetchBinary(ctx context.Context, b Binary, path string) error {
	return m.bucket.GetFile(ctx, b.File, path)
}
