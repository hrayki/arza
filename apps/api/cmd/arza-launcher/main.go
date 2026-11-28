package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

const UpdateExitCode = 42

var ReleasePublicKeyBase64 = ""

type Release struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type UpdateStatus struct {
	Status  string    `json:"status"`
	Version string    `json:"version,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

func VerifyBinarySignature(pubKey ed25519.PublicKey, data, sig []byte) error {
	if len(pubKey) != ed25519.PublicKeySize {
		return errors.New("invalid release signing public key")
	}
	digest := sha256.Sum256(data)
	if !ed25519.Verify(pubKey, digest[:], sig) {
		return errors.New("binary signature verification failed")
	}
	return nil
}

func SignBinary(privKey ed25519.PrivateKey, data []byte) ([]byte, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid release signing private key")
	}
	digest := sha256.Sum256(data)
	return ed25519.Sign(privKey, digest[:]), nil
}

func ParseSigningKeyBase64(raw string) (ed25519.PrivateKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("decode signing key: %w", err)
	}
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b), nil
	default:
		return nil, fmt.Errorf("signing key must be %d-byte seed or %d-byte private key, got %d bytes", ed25519.SeedSize, ed25519.PrivateKeySize, len(b))
	}
}

func VerifySHA256(data []byte, wantHex string) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, strings.TrimSpace(wantHex)) {
		return fmt.Errorf("sha256 mismatch: got %s want %s", got, wantHex)
	}
	return nil
}

func waitHealthy(ctx context.Context, healthURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res, err := client.Get(healthURL)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("health check %s timed out after %s", healthURL, timeout)
}

func TrialAndRollback(ctx context.Context, currentBin, candidateBin, dbPath, healthURL string, timeout time.Duration) error {
	snapPath := dbPath + ".pre-update.snap"
	if _, err := os.Stat(dbPath); err == nil {
		if out, err := exec.CommandContext(ctx, currentBin, "snapshot", snapPath).CombinedOutput(); err != nil {
			return fmt.Errorf("pre-update snapshot: %w: %s", err, out)
		}
	}

	cmd := exec.CommandContext(ctx, candidateBin, "serve")
	stopGracefully(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := waitHealthy(ctx, healthURL, timeout); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if _, serr := os.Stat(snapPath); serr == nil {
			_ = exec.CommandContext(context.Background(), currentBin, "restore", snapPath).Run()
		}
		return fmt.Errorf("candidate failed health check (rolled back): %w", err)
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
	return nil
}

var imageBinary = "/usr/local/bin/arza"

func stopGracefully(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 50 * time.Second
}

func activeBinary(dataDir string) string {
	managed := filepath.Join(dataDir, "bin", "arza")
	if _, err := os.Stat(managed); err != nil {
		return imageBinary
	}
	if _, err := os.Stat(imageBinary); err == nil && !VersionNewer(binaryVersion(managed), binaryVersion(imageBinary)) {
		return imageBinary
	}
	return managed
}

func binaryVersion(bin string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func VersionNewer(a, b string) bool {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA {
		return false
	}
	if !okB {
		return true
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

func binaryName() string { return fmt.Sprintf("arza-%s-%s", runtime.GOOS, runtime.GOARCH) }

func remoteStorage(dataDir string) *storage.Manager {
	cfg := config.Load()
	if !cfg.S3.Enabled() {
		return nil
	}
	mgr, err := storage.New(dataDir, cfg.S3)
	if err != nil {
		fmt.Fprintf(os.Stderr, "launcher: storage bucket: %v\n", err)
		return nil
	}
	return mgr
}

func restoreFromBucket(ctx context.Context, mgr *storage.Manager, dataDir string, pub ed25519.PublicKey) {
	managed := filepath.Join(dataDir, "bin", "arza")
	if _, err := os.Stat(managed); err == nil {
		return
	}
	b, err := mgr.LoadBinary(ctx, binaryName())
	if err != nil {
		fmt.Fprintf(os.Stderr, "launcher: could not read the updated binary from the bucket: %v\n", err)
		return
	}
	if b == nil {
		return
	}
	imageVersion := binaryVersion(imageBinary)
	if !VersionNewer(b.Version, imageVersion) {
		return
	}
	if err := VerifyBinarySignature(pub, b.Data, b.Sig); err != nil {
		fmt.Fprintf(os.Stderr, "launcher: ignoring the binary in the bucket: %v\n", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		return
	}
	tmp := managed + ".restore"
	if err := os.WriteFile(tmp, b.Data, 0o755); err != nil {
		return
	}
	if err := os.Rename(tmp, managed); err != nil {
		_ = os.Remove(tmp)
		return
	}
	fmt.Fprintf(os.Stderr, "launcher: using arza %s from the storage bucket (image has %s)\n", b.Version, imageVersion)
}

func writeUpdateStatus(dataDir string, st UpdateStatus) {
	st.At = time.Now().UTC()
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.MkdirAll(dataDir, 0o755)
	_ = os.WriteFile(filepath.Join(dataDir, "update-status.json"), b, 0o600)
}

func fetchLatestRelease(ctx context.Context, apiURL string) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "arza-launcher")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("releases api: status %d", res.StatusCode)
	}
	var rel Release
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.Draft || rel.Prerelease {
		return nil, errors.New("latest release is not published")
	}
	return &rel, nil
}

func downloadAsset(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "arza-launcher")
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: status %d", rawURL, res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 256<<20))
}

func runSign(paths []string) error {
	raw := os.Getenv("RELEASE_SIGNING_KEY")
	if strings.TrimSpace(raw) == "" {
		return errors.New("RELEASE_SIGNING_KEY is required")
	}
	priv, err := ParseSigningKeyBase64(raw)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return errors.New("usage: arza-launcher sign FILE [FILE...]")
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sig, err := SignBinary(priv, data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p+".sig", sig, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	dataDir := os.Getenv("ARZA_DATA_DIR")
	if dataDir == "" {
		dataDir = "/data"
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "update":
			tag, err := runUpdate(context.Background(), dataDir)
			if err != nil {
				writeUpdateStatus(dataDir, UpdateStatus{Status: "error", Error: err.Error()})
				fmt.Fprintf(os.Stderr, "update failed: %v\n", err)
				os.Exit(1)
			}
			writeUpdateStatus(dataDir, UpdateStatus{Status: "updated", Version: tag})
			fmt.Fprintf(os.Stderr, "updated to %s\n", tag)
			return
		case "sign":
			if err := runSign(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "sign failed: %v\n", err)
				os.Exit(1)
			}
			return
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"serve"}
	}
	isServe := len(args) > 0 && args[0] == "serve"
	if isServe {
		if pub, err := base64.StdEncoding.DecodeString(ReleasePublicKeyBase64); err == nil && len(pub) == ed25519.PublicKeySize {
			if mgr := remoteStorage(dataDir); mgr != nil {
				restoreFromBucket(ctx, mgr, dataDir, ed25519.PublicKey(pub))
			}
		}
	}

	for {
		bin := activeBinary(dataDir)
		cmd := exec.CommandContext(ctx, bin, args...)
		stopGracefully(cmd)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(),
			"ARZA_MANAGED=1",
			"ARZA_LAUNCHER_PUBKEY="+ReleasePublicKeyBase64,
		)
		err := cmd.Run()
		if err == nil || (ctx.Err() != nil && cmd.ProcessState != nil && cmd.ProcessState.Success()) {
			return
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if isServe && ee.ExitCode() == UpdateExitCode && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "launcher: update requested, downloading latest release\n")
				tag, uerr := runUpdate(ctx, dataDir)
				if uerr != nil {
					writeUpdateStatus(dataDir, UpdateStatus{Status: "error", Error: uerr.Error()})
					fmt.Fprintf(os.Stderr, "launcher: update failed (restarting previous version): %v\n", uerr)
				} else {
					writeUpdateStatus(dataDir, UpdateStatus{Status: "updated", Version: tag})
					fmt.Fprintf(os.Stderr, "launcher: updated to %s, restarting\n", tag)
				}
				continue
			}
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "launcher: %v\n", err)
		os.Exit(1)
	}
}

func runUpdate(ctx context.Context, dataDir string) (string, error) {
	if ReleasePublicKeyBase64 == "" {
		return "", errors.New("no release signing public key configured in this image")
	}
	pub, err := base64.StdEncoding.DecodeString(ReleasePublicKeyBase64)
	if err != nil {
		return "", err
	}
	apiURL := os.Getenv("ARZA_RELEASES_URL")
	if apiURL == "" {
		apiURL = "https://api.github.com/repos/hrayki/arza/releases/latest"
	}
	rel, err := fetchLatestRelease(ctx, apiURL)
	if err != nil {
		return "", err
	}
	wantAsset := fmt.Sprintf("arza-%s-%s", runtime.GOOS, runtime.GOARCH)
	wantSig := wantAsset + ".sig"
	var binURL, sigURL string
	for _, a := range rel.Assets {
		if a.Name == wantAsset {
			binURL = a.BrowserDownloadURL
		}
		if a.Name == wantSig {
			sigURL = a.BrowserDownloadURL
		}
	}
	if binURL == "" || sigURL == "" {
		return "", fmt.Errorf("release %s missing signed asset %s", rel.TagName, wantAsset)
	}
	binData, err := downloadAsset(ctx, binURL)
	if err != nil {
		return "", err
	}
	sigData, err := downloadAsset(ctx, sigURL)
	if err != nil {
		return "", err
	}
	if err := VerifyBinarySignature(ed25519.PublicKey(pub), binData, sigData); err != nil {
		return "", err
	}
	binDir := filepath.Join(dataDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", err
	}
	cand := filepath.Join(binDir, "arza.candidate")
	if err := os.WriteFile(cand, binData, 0o755); err != nil {
		return "", err
	}
	addr := os.Getenv("ARZA_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	if strings.HasPrefix(addr, "0.0.0.0:") {
		addr = "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	}
	if err := TrialAndRollback(ctx, activeBinary(dataDir), cand, filepath.Join(dataDir, "arza.db"), "http://"+addr+"/healthz", 20*time.Second); err != nil {
		_ = os.Remove(cand)
		return "", err
	}
	if err := os.Rename(cand, filepath.Join(binDir, "arza")); err != nil {
		return "", err
	}
	if mgr := remoteStorage(dataDir); mgr != nil {
		if err := mgr.SaveBinary(ctx, binaryName(), storage.Binary{Version: rel.TagName, Data: binData, Sig: sigData}); err != nil {
			fmt.Fprintf(os.Stderr, "launcher: could not keep the update in the bucket; it lasts until the next restart: %v\n", err)
		}
	}
	return rel.TagName, nil
}
