package autostart

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func unitPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "systemd", "user", unitName), nil
}

func Install(s Spec) (string, error) {
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(SystemdUnit(s)), 0o644); err != nil {
		return "", err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return "", fmt.Errorf("wrote %s, but this system has no systemctl to start it; start arza-tray from your desktop's autostart settings instead", path)
	}
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", unitName}, {"--user", "restart", unitName}} {
		if err := run("systemctl", args...); err != nil {
			return "", fmt.Errorf("wrote %s, but %w", path, err)
		}
	}
	return fmt.Sprintf("Installed %s: arza-tray runs now and at every login.\nLogs: journalctl --user -u arza-tray", path), nil
}

func Uninstall() (string, error) {
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	_, lookErr := exec.LookPath("systemctl")
	stopped := lookErr == nil && run("systemctl", "--user", "disable", "--now", unitName) == nil
	if err := os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return "arza-tray was not installed to start at login.", nil
	} else if err != nil {
		return "", err
	}
	if lookErr == nil {
		_ = run("systemctl", "--user", "daemon-reload")
	}
	if !stopped {
		return fmt.Sprintf("Removed %s; stop a running arza-tray yourself.", path), nil
	}
	return fmt.Sprintf("Stopped arza-tray and removed %s.", path), nil
}
