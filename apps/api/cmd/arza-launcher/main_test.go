package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/media"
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
	script := []byte("#!/bin/sh\ncase \"$1\" in\nserve) exec sleep 30 ;;\n*) echo " + version + " ;;\nesac\n")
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

func runs(t *testing.T, dataDir string, keys *ReleaseKeys) string {
	t.Helper()
	bin, _ := activeBinary(dataDir, keys)
	return binaryVersion(bin)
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
	if err := verifyFile(keys, bin); err != nil {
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

	bucket := media.Dir(t.TempDir())
	newer := fakeBinary(t, filepath.Join(t.TempDir(), "arza"), "0.1.1")
	sigs := sign(t, k, newer)

	cases := []struct {
		name    string
		bin     storage.Binary
		restore bool
	}{
		{"signed newer release", storage.Binary{Version: "v0.1.1", Data: newer, Sig: sigs.Ed25519, SigMLDSA: sigs.MLDSA}, true},
		{"bad signature", storage.Binary{Version: "v0.1.1", Data: newer, Sig: make([]byte, ed25519.SignatureSize), SigMLDSA: sigs.MLDSA}, false},
		{"kept by a launcher that knew only Ed25519", storage.Binary{Version: "v0.1.1", Data: newer, Sig: sigs.Ed25519}, false},
		{"older than the image", storage.Binary{Version: "v0.0.9", Data: newer, Sig: sigs.Ed25519, SigMLDSA: sigs.MLDSA}, false},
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
			restoreFromBucket(ctx, mgr, dataDir, k.Public())
			want := "0.1.0"
			if c.restore {
				want = "0.1.1"
			}
			if got := runs(t, dataDir, k.Public()); got != want {
				t.Fatalf("launcher runs %q, want %q", got, want)
			}
		})
	}
}

func TestOnlyASignedNewerBinaryReplacesTheImage(t *testing.T) {
	k := testKeys(t)
	keys := k.Public()
	useImage(t, "0.3.0")
	dataDir := t.TempDir()
	place := func(version string, signed bool) {
		installed := installedBinary(dataDir)
		data := fakeBinary(t, installed, version)
		_ = os.Remove(installed + ed25519SigSuffix)
		_ = os.Remove(installed + mldsaSigSuffix)
		if signed {
			sigs := sign(t, k, data)
			if err := os.WriteFile(installed+ed25519SigSuffix, sigs.Ed25519, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(installed+mldsaSigSuffix, sigs.MLDSA, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	place("0.2.5", true)
	if got := runs(t, dataDir, keys); got != "0.3.0" {
		t.Fatalf("launcher runs %q after pulling a newer image, want 0.3.0", got)
	}
	place("0.3.1", true)
	if got := runs(t, dataDir, keys); got != "0.3.1" {
		t.Fatalf("launcher runs %q, want the newer in-app update 0.3.1", got)
	}
	place("0.3.1", false)
	if got := runs(t, dataDir, keys); got != "0.3.0" {
		t.Fatalf("launcher runs %q from a binary an older launcher installed without an ML-DSA signature", got)
	}
	place("0.3.1", true)
	if got := runs(t, dataDir, nil); got != "0.3.0" {
		t.Fatalf("an image without release keys runs %q from the data directory", got)
	}
}

func TestUpdateInstallsOnlyANewerDoublySignedRelease(t *testing.T) {
	k := testKeys(t)
	keys := k.Public()
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer health.Close()
	t.Setenv("ARZA_ADDR", strings.TrimPrefix(health.URL, "http://"))

	release := func(t *testing.T, tag, binaryVersion string, withMLDSA bool) {
		data := fakeBinary(t, filepath.Join(t.TempDir(), "arza"), binaryVersion)
		sigs := sign(t, k, data)
		files := map[string][]byte{binaryName(): data, binaryName() + ed25519SigSuffix: sigs.Ed25519}
		if withMLDSA {
			files[binaryName()+mldsaSigSuffix] = sigs.MLDSA
		}
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if body, ok := files[strings.TrimPrefix(r.URL.Path, "/")]; ok {
				_, _ = w.Write(body)
				return
			}
			rel := Release{TagName: tag}
			for name := range files {
				rel.Assets = append(rel.Assets, struct {
					Name               string `json:"name"`
					BrowserDownloadURL string `json:"browser_download_url"`
				}{name, srv.URL + "/" + name})
			}
			_ = json.NewEncoder(w).Encode(rel)
		}))
		t.Cleanup(srv.Close)
		t.Setenv("ARZA_RELEASES_URL", srv.URL+"/latest")
	}

	cases := []struct {
		name          string
		tag, says     string
		withMLDSA     bool
		wantInstalled string
	}{
		{"newer and doubly signed", "v0.5.1", "0.5.1", true, "0.5.1"},
		{"no ML-DSA signature", "v0.5.1", "0.5.1", false, "0.5.0"},
		{"an older release offered as the latest", "v0.4.0", "0.4.0", true, "0.5.0"},
		{"an older binary under a newer tag", "v0.5.1", "0.4.0", true, "0.5.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useImage(t, "0.5.0")
			dataDir := t.TempDir()
			release(t, c.tag, c.says, c.withMLDSA)
			_, err := runUpdate(context.Background(), dataDir, keys)
			if (err == nil) != (c.wantInstalled == "0.5.1") {
				t.Fatalf("update returned %v", err)
			}
			if got := runs(t, dataDir, keys); got != c.wantInstalled {
				t.Fatalf("launcher runs %q after the update, want %q", got, c.wantInstalled)
			}
		})
	}
}
