//go:build windows

package platform

import (
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsElevated reports whether the current Windows process token has administrator privileges.
func IsElevated() bool {
	var token windows.Token
	err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token)
	if err != nil {
		return false
	}
	defer func() { _ = token.Close() }()

	var elevated uint32
	var retLen uint32
	err = windows.GetTokenInformation(
		token,
		windows.TokenElevation,
		(*byte)(unsafe.Pointer(&elevated)),
		uint32(unsafe.Sizeof(elevated)),
		&retLen,
	)
	return err == nil && elevated != 0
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
