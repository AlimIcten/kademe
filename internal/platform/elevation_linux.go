//go:build linux

package platform

import "os"

// IsElevated reports whether the current Linux process runs as root.
// Normal Linux launches stay unprivileged and call pkexec only for privileged helpers.
func IsElevated() bool {
	return os.Geteuid() == 0
}

// RelaunchElevated is a no-op on Linux because pkexec handles elevation per helper.
func RelaunchElevated() error {
	return nil
}
