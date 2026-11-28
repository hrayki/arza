package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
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
