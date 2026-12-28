//go:build windows

package warp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const windowsInstallerURL = "https://1111-releases.cloudflareclient.com/windows/Cloudflare_WARP_Release-x64.msi"

// NewManager returns the Windows Cloudflare WARP manager.
func NewManager() Manager {
	return &cliManager{
		findCLI:      findWindowsWarpCLI,
		installFn:    installWindowsWarp,
		installGuide: "WARP kurulu değil. 'WARP'ı Kur' düğmesiyle resmi Cloudflare yükleyicisini kurabilirsiniz.",
	}
}

func findWindowsWarpCLI() string {
	if p, err := exec.LookPath("warp-cli.exe"); err == nil {
		return p
	}
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "Cloudflare", "Cloudflare WARP", "warp-cli.exe"),
		`C:\Program Files\Cloudflare\Cloudflare WARP\warp-cli.exe`,
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func installWindowsWarp(ctx context.Context) error {
	if findWindowsWarpCLI() != "" {
		return nil
	}

	// Prefer winget when available.
	if wingetPath, err := exec.LookPath("winget.exe"); err == nil {
		if _, wErr := runCmd(ctx, wingetPath, "install", "-e", "--id", "Cloudflare.Warp",
			"--accept-package-agreements", "--accept-source-agreements"); wErr == nil {
			if findWindowsWarpCLI() != "" {
				return nil
			}
		}
	}

	// Fallback: download official MSI and run passive installer.
	client := &http.Client{Timeout: 90 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, windowsInstallerURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("WARP yükleyicisi indirilemedi: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("WARP indirme hatası (HTTP %d)", resp.StatusCode)
	}

	tmpMSI := filepath.Join(os.TempDir(), "Cloudflare_WARP_Release-x64.msi")
	f, err := os.OpenFile(tmpMSI, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpMSI) }()

	if _, err := io.Copy(f, io.LimitReader(resp.Body, 250<<20)); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	if _, err := runCmd(ctx, "msiexec", "/i", tmpMSI, "/passive", "/norestart"); err != nil {
		return fmt.Errorf("WARP kurulumu başarısız oldu: %w", err)
	}
	return nil
}

func configureHideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
