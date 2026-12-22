package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

func testKeys(t *testing.T) *SigningKeys {
	t.Helper()
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		t.Fatal(err)
	}
	return &SigningKeys{Ed25519: ed, MLDSA: pq}
}

func (k *SigningKeys) Public() *ReleaseKeys {
	return &ReleaseKeys{Ed25519: k.Ed25519.Public().(ed25519.PublicKey), MLDSA: k.MLDSA.PublicKey()}
}

func sign(t *testing.T, k *SigningKeys, data []byte) Signatures {
	t.Helper()
	sigs, err := k.Sign(data)
	if err != nil {
		t.Fatal(err)
	}
	return sigs
}

func fakeBinary(t *testing.T, path, version string) []byte {
	t.Helper()
	return fakeServer(t, path, version, "exec sleep 30")
}

func fakeServer(t *testing.T, path, version, serve string) []byte {
	t.Helper()
	script := []byte("#!/bin/sh\ncase \"$1\" in\nserve) " + serve + " ;;\n*) echo " + version + " ;;\nesac\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func useImage(t *testing.T, version string) {
	t.Helper()
	old := imageBinary
	t.Cleanup(func() { imageBinary = old })
	imageBinary = filepath.Join(t.TempDir(), "arza")
	fakeBinary(t, imageBinary, version)
}

func (l *launcher) runs(t *testing.T) string {
	t.Helper()
	return binaryVersion(t.Context(), l.active(t.Context()))
}

func TestABinaryNeedsBothSignatures(t *testing.T) {
	ours, theirs := testKeys(t), testKeys(t)
	keys := ours.Public()
	payload := []byte("arza binary bytes")
	good := sign(t, ours, payload)
	forged := sign(t, theirs, payload)

	if err := keys.Verify(payload, good); err != nil {
		t.Fatalf("a binary with both signatures is refused: %v", err)
	}
	refused := map[string]Signatures{
		"no ML-DSA signature":              {Ed25519: good.Ed25519},
		"ML-DSA signature by another key":  {Ed25519: good.Ed25519, MLDSA: forged.MLDSA},
		"Ed25519 signature by another key": {Ed25519: forged.Ed25519, MLDSA: good.MLDSA},
		"no Ed25519 signature":             {MLDSA: good.MLDSA},
	}
	for name, sigs := range refused {
		if err := keys.Verify(payload, sigs); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := keys.Verify([]byte("arza tampered bytes"), good); err == nil {
		t.Error("a changed binary is accepted with the original's signatures")
	}
}

func TestGeneratedKeysSignWhatTheirPublicHalvesAccept(t *testing.T) {
	dir := t.TempDir()
	public := map[string]string{}
	for _, kind := range []string{"ed25519", "ml-dsa-87"} {
		file := filepath.Join(dir, kind)
		var out bytes.Buffer
		if err := runKeygen([]string{kind, file}, &out); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		private, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: the private key file is readable by others (%v)", kind, info.Mode().Perm())
		}
		if strings.Contains(out.String(), strings.TrimSpace(string(private))) {
			t.Fatalf("%s: keygen printed the private key", kind)
		}
		if err := runKeygen([]string{kind, file}, &out); err == nil {
			t.Fatalf("%s: keygen wrote over an existing key", kind)
		}
		public[kind] = strings.TrimSpace(strings.SplitN(out.String(), "\n", 2)[0])
		t.Setenv(map[string]string{"ed25519": "RELEASE_SIGNING_KEY", "ml-dsa-87": "RELEASE_MLDSA_SIGNING_KEY"}[kind], string(private))
	}

	bin := filepath.Join(dir, "arza-linux-amd64")
	if err := os.WriteFile(bin, []byte("arza binary bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runSign([]string{bin}); err != nil {
		t.Fatalf("sign: %v", err)
	}
	keys, err := ParseReleaseKeys(public["ed25519"], public["ml-dsa-87"])
	if err != nil {
		t.Fatalf("the public keys as an image carries them: %v", err)
	}
	sigs, err := readSignatures(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyFile(keys, bin, sigs); err != nil {
		t.Fatalf("the signed file is refused: %v", err)
	}
	t.Setenv("RELEASE_MLDSA_SIGNING_KEY", "")
	if err := runSign([]string{bin}); err == nil {
		t.Fatal("signing went ahead without the ML-DSA key")
	}
}

func TestUpdateKeptInBucketSurvivesFreshDisk(t *testing.T) {
	ctx := context.Background()
	k := testKeys(t)
	useImage(t, "0.1.0")
	path := filepath.Join(t.TempDir(), "arza")
	newer := fakeBinary(t, path, "0.1.1")
	sigs := sign(t, k, newer)
	for _, c := range []struct {
		name string
		kept storage.Binary
		want string
	}{
		{"signed newer release", storage.Binary{Version: "v0.1.1", Ed25519: sigs.Ed25519, MLDSA: sigs.MLDSA}, "0.1.1"},
		{"bad signature", storage.Binary{Version: "v0.1.1", Ed25519: make([]byte, ed25519.SignatureSize), MLDSA: sigs.MLDSA}, "0.1.0"},
		{"kept without an ML-DSA signature", storage.Binary{Version: "v0.1.1", Ed25519: sigs.Ed25519}, "0.1.0"},
		{"older than the image", storage.Binary{Version: "v0.0.9", Ed25519: sigs.Ed25519, MLDSA: sigs.MLDSA}, "0.1.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			bucket := s3test.New(t)
			l := launcherOn(t, k.Public(), bucket)
			kept, err := l.bucket.UploadBinary(ctx, binaryName(), c.kept, path)
			if err != nil {
				t.Fatal(err)
			}
			l.matchBucket(ctx)
			if got := l.runs(t); got != "0.1.0" {
				t.Fatalf("launcher runs %q, which was uploaded and never proven", got)
			}
			if err := l.bucket.KeepBinary(ctx, binaryName(), &kept); err != nil {
				t.Fatal(err)
			}
			l.matchBucket(ctx)
			if got := l.runs(t); got != c.want {
				t.Fatalf("launcher runs %q, want %q", got, c.want)
			}
		})
	}
}

func TestAnUpdateV050InstalledStillRuns(t *testing.T) {
	ctx := context.Background()
	k := testKeys(t)
	useImage(t, "0.6.0")
	path := filepath.Join(t.TempDir(), "arza")
	data := fakeBinary(t, path, "0.6.1")
	sigs := sign(t, k, data)

	bucket := s3test.New(t)
	for suffix, part := range map[string][]byte{"": data, ".sig": sigs.Ed25519, ".mldsa.sig": sigs.MLDSA, ".version": []byte("v0.6.1")} {
		bucket.Put(t, "server-binary/"+binaryName()+suffix, part)
	}
	l := launcherOn(t, k.Public(), bucket)
	l.matchBucket(ctx)
	if got := l.runs(t); got != "0.6.1" {
		t.Fatalf("a fresh disk runs %q, want the update in the bucket", got)
	}

	before, err := l.bucket.KeptBinary(ctx, binaryName())
	if err != nil {
		t.Fatal(err)
	}
	next := storage.Binary{Version: "v0.6.2", Ed25519: sigs.Ed25519, MLDSA: sigs.MLDSA}
	next, err = l.bucket.UploadBinary(ctx, binaryName(), next, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(l.bucket.KeepBinary(ctx, binaryName(), &next), l.bucket.DropBinary(ctx, *before)); err != nil {
		t.Fatal(err)
	}
	if got, want := bucket.Keys(t, "server-binary/"), []string{"server-binary/" + binaryName() + ".json", "server-binary/v0.6.2/" + binaryName()}; !slices.Equal(got, want) {
		t.Fatalf("the bucket keeps %v, want %v", got, want)
	}

	disk := launcherOn(t, k.Public(), nil)
	place(t, disk, "arza", data)
	place(t, disk, "arza.sig", sigs.Ed25519)
	place(t, disk, "arza.mldsa.sig", sigs.MLDSA)
	if got := disk.runs(t); got != "0.6.1" {
		t.Fatalf("a disk with the update runs %q", got)
	}
}

func place(t *testing.T, l *launcher, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(l.at(""), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.at(name), data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyASignedNewerBinaryReplacesTheImage(t *testing.T) {
	k := testKeys(t)
	useImage(t, "0.3.0")
	for _, c := range []struct {
		name, version string
		keys          *ReleaseKeys
		signed        bool
		want          string
	}{
		{"the image is newer", "0.2.5", k.Public(), true, "0.3.0"},
		{"the installed one is newer", "0.3.1", k.Public(), true, "0.3.1"},
		{"without an ML-DSA signature", "0.3.1", k.Public(), false, "0.3.0"},
		{"an image without release keys", "0.3.1", nil, true, "0.3.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := launcherOn(t, c.keys, nil)
			data := fakeBinary(t, l.at("arza-"+c.version), c.version)
			sigs := sign(t, k, data)
			b := storage.Binary{Version: c.version, File: "arza-" + c.version, Ed25519: sigs.Ed25519}
			if c.signed {
				b.MLDSA = sigs.MLDSA
			}
			if err := l.install(b); err != nil {
				t.Fatal(err)
			}
			if got := l.runs(t); got != c.want {
				t.Fatalf("launcher runs %q, want %q", got, c.want)
			}
		})
	}
}
