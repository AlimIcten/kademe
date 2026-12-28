//go:build linux

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const desktopFileName = "engel-asici.desktop"

func desktopPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "autostart", desktopFileName), nil
}

// IsEnabled reports whether Linux XDG autostart is active.
func IsEnabled() bool {
	p, err := desktopPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// SetEnabled creates or removes ~/.config/autostart/engel-asici.desktop.
func SetEnabled(enabled bool) error {
	p, err := desktopPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	escaped := strings.ReplaceAll(exe, `"`, `\"`)
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Engel Aşıcı
Comment=3 aşamalı ağ erişim aracı
Exec="%s"
Terminal=false
X-GNOME-Autostart-enabled=true
`, escaped)

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o644)
}
