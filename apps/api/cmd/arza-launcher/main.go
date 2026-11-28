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
	"strings"
	"syscall"
	"time"
)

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

func activeBinary(dataDir string) string {
	managed := filepath.Join(dataDir, "bin", "arza")
	if _, err := os.Stat(managed); err == nil {
		return managed
	}
	return "/usr/local/bin/arza"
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

func main() {
	dataDir := os.Getenv("ARZA_DATA_DIR")
	if dataDir == "" {
		dataDir = "/data"
	}
	if len(os.Args) > 1 && os.Args[1] == "update" {
		if err := runUpdate(context.Background(), dataDir); err != nil {
			fmt.Fprintf(os.Stderr, "update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bin := activeBinary(dataDir)
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"serve"}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "launcher: %v\n", err)
		os.Exit(1)
	}
}

func runUpdate(ctx context.Context, dataDir string) error {
	if ReleasePublicKeyBase64 == "" {
		return errors.New("no release signing public key configured in this image")
	}
	pub, err := base64.StdEncoding.DecodeString(ReleasePublicKeyBase64)
	if err != nil {
		return err
	}
	apiURL := os.Getenv("ARZA_RELEASES_URL")
	if apiURL == "" {
		apiURL = "https://api.github.com/repos/hrayki/arza/releases/latest"
	}
	rel, err := fetchLatestRelease(ctx, apiURL)
	if err != nil {
		return err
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
		return fmt.Errorf("release %s missing signed asset %s", rel.TagName, wantAsset)
	}
	binData, err := downloadAsset(ctx, binURL)
	if err != nil {
		return err
	}
	sigData, err := downloadAsset(ctx, sigURL)
	if err != nil {
		return err
	}
	if err := VerifyBinarySignature(ed25519.PublicKey(pub), binData, sigData); err != nil {
		return err
	}
	binDir := filepath.Join(dataDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	cand := filepath.Join(binDir, "arza.candidate")
	if err := os.WriteFile(cand, binData, 0o755); err != nil {
		return err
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
		return err
	}
	return os.Rename(cand, filepath.Join(binDir, "arza"))
}
