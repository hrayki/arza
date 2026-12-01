//go:build !linux && !darwin && !windows

package autostart

import (
	"errors"
	"runtime"
)

func Install(Spec) (string, error) {
	return "", errors.New("starting at login isn't supported on " + runtime.GOOS + "; start arza-tray from your system's startup settings")
}

func Uninstall() (string, error) {
	return Install(Spec{})
}
