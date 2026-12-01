package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const (
	runKey          = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	detachedProcess = 0x00000008
)

func Install(s Spec) (string, error) {
	if err := run("reg", "add", runKey, "/v", runValue, "/t", "REG_SZ", "/d", WindowsCommandLine(s), "/f"); err != nil {
		return "", err
	}
	stopOthers(s.Exe)
	cmd := exec.Command(s.Exe, s.Args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("arza-tray will start when you sign in, but couldn't start it now: %w", err)
	}
	_ = cmd.Process.Release()
	return "arza-tray runs now and every time you sign in to Windows.", nil
}

func Uninstall() (string, error) {
	if err := run("reg", "delete", runKey, "/v", runValue, "/f"); err != nil {
		return "arza-tray was not installed to start at sign-in.", nil
	}
	exe, _ := os.Executable()
	stopOthers(exe)
	return "Stopped arza-tray and removed it from the programs that start at sign-in.", nil
}

func stopOthers(exe string) {
	if exe == "" {
		return
	}
	_ = run("taskkill", "/F", "/IM", filepath.Base(exe), "/FI", "PID ne "+strconv.Itoa(os.Getpid()))
}
