package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"testing"
)

func TestVerifyBinarySignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	payload := []byte("arza binary bytes")
	digest := sha256.Sum256(payload)
	sig := ed25519.Sign(priv, digest[:])

	if err := VerifyBinarySignature(pub, payload, sig); err != nil {
		t.Fatalf("expected valid signature, got %v", err)
	}
	tampered := []byte("arza tampered bytes")
	if err := VerifyBinarySignature(pub, tampered, sig); err == nil {
		t.Fatalf("expected tampered binary to fail verification")
	}
}
