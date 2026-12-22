package storage

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/hrayki/arza/apps/api/internal/media"
)

const binaryPrefix = "server-binary/"

type Binary struct {
	Version  string
	Data     []byte
	Sig      []byte
	SigMLDSA []byte
}

func (m *Manager) SaveBinary(ctx context.Context, name string, b Binary) error {
	if !m.Remote() {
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
	if !m.Remote() {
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
