package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

func TestSignAndVerifyBinarySignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	payload := []byte("arza binary bytes")
	sig, err := SignBinary(priv, payload)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if err := VerifyBinarySignature(pub, payload, sig); err != nil {
		t.Fatalf("expected valid signature, got %v", err)
	}
	tampered := []byte("arza tampered bytes")
	if err := VerifyBinarySignature(pub, tampered, sig); err == nil {
		t.Fatalf("expected tampered binary to fail verification")
	}

	parsedSeed, err := ParseSigningKeyBase64(base64.StdEncoding.EncodeToString(priv.Seed()))
	if err != nil {
		t.Fatalf("parse seed: %v", err)
	}
	if !parsedSeed.Public().(ed25519.PublicKey).Equal(pub) {
		t.Fatalf("parsed seed public key mismatch")
	}

	dir := t.TempDir()
	binPath := filepath.Join(dir, "arza-linux-amd64")
	if err := os.WriteFile(binPath, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELEASE_SIGNING_KEY", base64.StdEncoding.EncodeToString(priv.Seed()))
	if err := runSign([]string{binPath}); err != nil {
		t.Fatalf("runSign: %v", err)
	}
	sigBytes, err := os.ReadFile(binPath + ".sig")
	if err != nil {
		t.Fatalf("read sig: %v", err)
	}
	if err := VerifyBinarySignature(pub, payload, sigBytes); err != nil {
		t.Fatalf("verify sig file: %v", err)
	}
}

func fakeBinary(t *testing.T, path, version string) []byte {
	t.Helper()
	script := []byte("#!/bin/sh\necho " + version + "\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func TestUpdateKeptInBucketSurvivesFreshDisk(t *testing.T) {
	ctx := context.Background()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	imageDir := t.TempDir()
	imageBinary = filepath.Join(imageDir, "arza")
	fakeBinary(t, imageBinary, "0.1.0")

	bucket := media.Dir(t.TempDir())
	newer := fakeBinary(t, filepath.Join(t.TempDir(), "arza"), "0.1.1")
	sig, _ := SignBinary(priv, newer)

	cases := []struct {
		name    string
		bin     storage.Binary
		restore bool
	}{
		{"signed newer release", storage.Binary{Version: "v0.1.1", Data: newer, Sig: sig}, true},
		{"bad signature", storage.Binary{Version: "v0.1.1", Data: newer, Sig: make([]byte, ed25519.SignatureSize)}, false},
		{"older than the image", storage.Binary{Version: "v0.0.9", Data: newer, Sig: sig}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dataDir := t.TempDir()
			mgr, err := storage.NewRemote(dataDir, bucket, "")
			if err != nil {
				t.Fatal(err)
			}
			if err := mgr.SaveBinary(ctx, binaryName(), c.bin); err != nil {
				t.Fatal(err)
			}
			restoreFromBucket(ctx, mgr, dataDir, pub)
			got := binaryVersion(activeBinary(dataDir))
			want := "0.1.0"
			if c.restore {
				want = "0.1.1"
			}
			if got != want {
				t.Fatalf("launcher runs %q, want %q", got, want)
			}
		})
	}
}

func TestNewerImageWinsOverOlderManagedBinary(t *testing.T) {
	imageDir := t.TempDir()
	imageBinary = filepath.Join(imageDir, "arza")
	fakeBinary(t, imageBinary, "0.3.0")
	dataDir := t.TempDir()
	fakeBinary(t, filepath.Join(dataDir, "bin", "arza"), "0.2.5")
	if got := binaryVersion(activeBinary(dataDir)); got != "0.3.0" {
		t.Fatalf("launcher runs %q after pulling a newer image, want 0.3.0", got)
	}
	fakeBinary(t, filepath.Join(dataDir, "bin", "arza"), "0.3.1")
	if got := binaryVersion(activeBinary(dataDir)); got != "0.3.1" {
		t.Fatalf("launcher runs %q, want the newer in-app update 0.3.1", got)
	}
}
