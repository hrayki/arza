//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

func TestRestoreRefusesWhileAServerHoldsTheDataDir(t *testing.T) {
	if os.Getenv("ARZA_LOCK_HELPER") == "1" {
		dir := os.Getenv("ARZA_DATA_DIR")
		if _, err := lockDataDir(dir); err != nil {
			os.Exit(3)
		}
		os.Stdout.WriteString("locked\n")
		_, _ = os.Stdin.Read(make([]byte, 1))
		os.Exit(0)
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestRestoreRefusesWhileAServerHoldsTheDataDir$")
	cmd.Env = append(os.Environ(), "ARZA_LOCK_HELPER=1", "ARZA_DATA_DIR="+dir)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 7)
	if _, err := stdout.Read(buf); err != nil || string(buf) != "locked\n" {
		t.Fatalf("helper didn't take the lock: %q %v", buf, err)
	}
	if _, err := lockDataDir(dir); !errors.Is(err, errDataDirInUse) {
		t.Fatalf("a second process could take the data directory: %v", err)
	}
	stdin.Close()
	_ = cmd.Wait()
	unlock, err := lockDataDir(dir)
	if err != nil {
		t.Fatalf("the lock outlived the process that held it: %v", err)
	}
	unlock()
}
