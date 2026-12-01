package autostart

import (
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemdUnitQuotesPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Apps 100%")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "arza-tray")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, `config "$HOME" \\.json`)
	unit := SystemdUnit(Spec{Exe: exe, Args: []string{"run", "--config", config}, Path: "/usr/bin:/home/me/My Tools"})

	path := filepath.Join(t.TempDir(), unitName)
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		t.Fatal(err)
	}
	analyze, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("systemd-analyze is not installed")
	}
	out, err := exec.Command(analyze, "verify", "--man=no", path).CombinedOutput()
	if err != nil {
		t.Fatalf("systemd-analyze verify: %v\n%s\n%s", err, out, unit)
	}
}

func TestLaunchAgentPlistIsValidXML(t *testing.T) {
	plist := LaunchAgentPlist(Spec{Exe: "/Users/me/bin/arza-tray", Args: []string{"run", "--config", "/Users/me/<&>/c.json"}, Path: "/usr/bin", LogFile: "/Users/me/Library/Logs/arza-tray.log"})
	dec := xml.NewDecoder(strings.NewReader(plist))
	dec.Strict = true
	var strs []string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "string" {
			var s string
			if err := dec.DecodeElement(&s, &se); err != nil {
				t.Fatalf("decode: %v", err)
			}
			strs = append(strs, s)
		}
	}
	want := []string{label, "/Users/me/bin/arza-tray", "run", "--config", "/Users/me/<&>/c.json", "/usr/bin"}
	for i, w := range want {
		if i >= len(strs) || strs[i] != w {
			t.Fatalf("plist strings = %q, want prefix %q", strs, want)
		}
	}
}
