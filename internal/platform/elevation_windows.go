//go:build windows

package platform

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// IsElevated reports whether the current Windows process token has administrator privileges.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchElevated restarts the current executable with the UAC "runas" verb.
func RelaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	dir, _ := syscall.UTF16PtrFromString(cwd)

	return windows.ShellExecute(0, verb, file, nil, dir, windows.SW_NORMAL)
}
