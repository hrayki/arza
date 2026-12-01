package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

func domain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func Install(s Spec) (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	if s.LogFile == "" {
		home, _ := os.UserHomeDir()
		s.LogFile = filepath.Join(home, "Library", "Logs", "arza-tray.log")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(LaunchAgentPlist(s)), 0o644); err != nil {
		return "", err
	}
	_ = run("launchctl", "bootout", domain()+"/"+label)
	if err := run("launchctl", "bootstrap", domain(), path); err != nil {
		return "", fmt.Errorf("wrote %s, but %w", path, err)
	}
	return fmt.Sprintf("Installed %s: arza-tray runs now and at every login.\nLogs: %s", path, s.LogFile), nil
}

func Uninstall() (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	_ = run("launchctl", "bootout", domain()+"/"+label)
	if err := os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return "arza-tray was not installed to start at login.", nil
	} else if err != nil {
		return "", err
	}
	return fmt.Sprintf("Stopped arza-tray and removed %s.", path), nil
}
