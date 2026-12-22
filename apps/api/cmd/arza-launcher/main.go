package main

import (
	"context"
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

func installedBinary(dataDir string) string { return filepath.Join(dataDir, "bin", "arza") }

func activeBinary(dataDir string, keys *ReleaseKeys) (string, error) {
	installed := installedBinary(dataDir)
	if _, err := os.Stat(installed); err != nil {
		return imageBinary, nil
	}
	if err := verifyFile(keys, installed); err != nil {
		return imageBinary, fmt.Errorf("not running %s: %w", installed, err)
	}
	if _, err := os.Stat(imageBinary); err == nil && !VersionNewer(binaryVersion(installed), binaryVersion(imageBinary)) {
		return imageBinary, nil
	}
	return installed, nil
}

func installBinary(dataDir, from string, sigs Signatures) error {
	installed := installedBinary(dataDir)
	for suffix, sig := range map[string][]byte{ed25519SigSuffix: sigs.Ed25519, mldsaSigSuffix: sigs.MLDSA} {
		tmp := installed + suffix + ".new"
		if err := os.WriteFile(tmp, sig, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, installed+suffix); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return os.Rename(from, installed)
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

func sameVersion(a, b string) bool {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	return okA && okB && va == vb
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
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "launcher: %v\n", err)
		return nil
	}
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

func restoreFromBucket(ctx context.Context, mgr *storage.Manager, dataDir string, keys *ReleaseKeys) {
	installed := installedBinary(dataDir)
	if verifyFile(keys, installed) == nil {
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
	sigs := Signatures{Ed25519: b.Sig, MLDSA: b.SigMLDSA}
	if err := keys.Verify(b.Data, sigs); err != nil {
		fmt.Fprintf(os.Stderr, "launcher: ignoring the binary in the bucket: %v\n", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(installed), 0o755); err != nil {
		return
	}
	tmp := installed + ".restore"
	if err := os.WriteFile(tmp, b.Data, 0o755); err != nil {
		return
	}
	if err := installBinary(dataDir, tmp, sigs); err != nil {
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

func main() {
	dataDir := os.Getenv("ARZA_DATA_DIR")
	if dataDir == "" {
		dataDir = "/data"
	}
	keys, _ := ParseReleaseKeys(ReleasePublicKeyBase64, ReleaseMLDSAPublicKeyBase64)
	if len(os.Args) > 1 {
		var run func() error
		switch os.Args[1] {
		case "update":
			run = func() error {
				tag, err := runUpdate(context.Background(), dataDir, keys)
				if err != nil {
					writeUpdateStatus(dataDir, UpdateStatus{Status: "error", Error: err.Error()})
					return err
				}
				writeUpdateStatus(dataDir, UpdateStatus{Status: "updated", Version: tag})
				fmt.Fprintf(os.Stderr, "updated to %s\n", tag)
				return nil
			}
		case "sign":
			run = func() error { return runSign(os.Args[2:]) }
		case "verify":
			run = func() error { return runVerify(os.Args[2:]) }
		case "keygen":
			run = func() error { return runKeygen(os.Args[2:], os.Stdout) }
		}
		if run != nil {
			if err := run(); err != nil {
				fmt.Fprintf(os.Stderr, "%s failed: %v\n", os.Args[1], err)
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
	if isServe && keys != nil {
		if mgr := remoteStorage(dataDir); mgr != nil {
			restoreFromBucket(ctx, mgr, dataDir, keys)
		}
	}
	env := []string{"ARZA_MANAGED=1", "ARZA_LAUNCHER_PUBKEY="}
	if keys != nil {
		env = []string{"ARZA_MANAGED=1", "ARZA_LAUNCHER_PUBKEY=" + ReleasePublicKeyBase64}
	}

	said := ""
	for {
		bin, skipped := activeBinary(dataDir, keys)
		if skipped != nil && isServe && skipped.Error() != said {
			said = skipped.Error()
			fmt.Fprintf(os.Stderr, "launcher: %v\n", skipped)
		}
		cmd := exec.CommandContext(ctx, bin, args...)
		stopGracefully(cmd)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), env...)
		err := cmd.Run()
		if err == nil || (ctx.Err() != nil && cmd.ProcessState != nil && cmd.ProcessState.Success()) {
			return
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if isServe && ee.ExitCode() == UpdateExitCode && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "launcher: update requested, downloading latest release\n")
				tag, uerr := runUpdate(ctx, dataDir, keys)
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

func releasesURL() string {
	if u := os.Getenv("ARZA_RELEASES_URL"); u != "" {
		return u
	}
	return "https://api.github.com/repos/hrayki/arza/releases/latest"
}

func runUpdate(ctx context.Context, dataDir string, keys *ReleaseKeys) (string, error) {
	if keys == nil {
		return "", errors.New("this image has no release keys, so it can't update in place")
	}
	rel, err := fetchLatestRelease(ctx, releasesURL())
	if err != nil {
		return "", err
	}
	current, _ := activeBinary(dataDir, keys)
	running := binaryVersion(current)
	if !VersionNewer(rel.TagName, running) {
		return "", fmt.Errorf("the latest release, %s, is not newer than the running %s", rel.TagName, running)
	}
	asset := binaryName()
	urls := map[string]string{asset: "", asset + ed25519SigSuffix: "", asset + mldsaSigSuffix: ""}
	for _, a := range rel.Assets {
		if _, ok := urls[a.Name]; ok {
			urls[a.Name] = a.BrowserDownloadURL
		}
	}
	parts := map[string][]byte{}
	for _, name := range []string{asset, asset + ed25519SigSuffix, asset + mldsaSigSuffix} {
		if urls[name] == "" {
			return "", fmt.Errorf("release %s has no %s", rel.TagName, name)
		}
		if parts[name], err = downloadAsset(ctx, urls[name]); err != nil {
			return "", err
		}
	}
	binData := parts[asset]
	sigs := Signatures{Ed25519: parts[asset+ed25519SigSuffix], MLDSA: parts[asset+mldsaSigSuffix]}
	if err := keys.Verify(binData, sigs); err != nil {
		return "", fmt.Errorf("not installing %s from release %s: %w", asset, rel.TagName, err)
	}
	binDir := filepath.Join(dataDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", err
	}
	cand := filepath.Join(binDir, "arza.candidate")
	if err := os.WriteFile(cand, binData, 0o755); err != nil {
		return "", err
	}
	if got := binaryVersion(cand); !sameVersion(got, rel.TagName) {
		_ = os.Remove(cand)
		return "", fmt.Errorf("release %s holds a binary that says it is %q", rel.TagName, got)
	}
	addr := os.Getenv("ARZA_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	if strings.HasPrefix(addr, "0.0.0.0:") {
		addr = "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	}
	if err := TrialAndRollback(ctx, current, cand, filepath.Join(dataDir, "arza.db"), "http://"+addr+"/healthz", 20*time.Second); err != nil {
		_ = os.Remove(cand)
		return "", err
	}
	if err := installBinary(dataDir, cand, sigs); err != nil {
		return "", err
	}
	if mgr := remoteStorage(dataDir); mgr != nil {
		if err := mgr.SaveBinary(ctx, binaryName(), storage.Binary{Version: rel.TagName, Data: binData, Sig: sigs.Ed25519, SigMLDSA: sigs.MLDSA}); err != nil {
			fmt.Fprintf(os.Stderr, "launcher: could not keep the update in the bucket; it lasts until the next restart: %v\n", err)
		}
	}
	return rel.TagName, nil
}
