//go:build linux

package dns

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/AlimIcten/kademe/internal/config"
	"github.com/AlimIcten/kademe/internal/doh"
)

const (
	systemdDropInDir  = "/etc/systemd/resolved.conf.d"
	systemdDropInPath = "/etc/systemd/resolved.conf.d/99-kademe.conf"
	resolvConfPath    = "/etc/resolv.conf"
)

type linuxManager struct {
	mu    sync.Mutex
	store *config.Store
	proxy *doh.Server
	mode  string
}

// NewManager returns the Linux Stage 1 DNS manager.
func NewManager(store *config.Store) Manager {
	return &linuxManager{
		store: store,
		proxy: doh.NewServer("127.0.0.1:53"),
		mode:  detectLinuxDNSMode(),
	}
}

// RenderDropInConfig generates the isolated systemd-resolved drop-in file.
// Existing /etc/systemd/resolved.conf is never modified.
func RenderDropInConfig() string {
	return strings.TrimSpace(`
# Kademe tarafından oluşturuldu - Cloudflare DNS-over-TLS
[Resolve]
DNS=1.1.1.1#cloudflare-dns.com 1.0.0.1#cloudflare-dns.com 2606:4700:4700::1111#cloudflare-dns.com 2606:4700:4700::1001#cloudflare-dns.com
DNSOverTLS=yes
`) + "\n"
}

// IsDropInPresent reports whether the drop-in config exists at path.
func IsDropInPresent(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func detectLinuxDNSMode() string {
	if isSystemdResolvedActive() {
		return "systemd-resolved (DoT)"
	}
	return "yerel DoH (127.0.0.1:53)"
}

func isSystemdResolvedActive() bool {
	cmd := exec.Command("systemctl", "is-active", "--quiet", "systemd-resolved")
	return cmd.Run() == nil
}

func (m *linuxManager) Mode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode == "" {
		m.mode = detectLinuxDNSMode()
	}
	return m.mode
}

func (m *linuxManager) HasBackup() bool {
	return m.store != nil && m.store.HasDNSBackup()
}

func (m *linuxManager) IsApplied(_ context.Context) bool {
	if IsDropInPresent(systemdDropInPath) {
		return true
	}
	m.mu.Lock()
	running := m.proxy != nil && m.proxy.IsRunning()
	m.mu.Unlock()
	return running
}

func (m *linuxManager) Apply(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if isSystemdResolvedActive() {
		m.mode = "systemd-resolved (DoT)"
		return m.applySystemdDropIn(ctx)
	}

	m.mode = "yerel DoH (127.0.0.1:53)"
	return m.applyFallbackDoH(ctx)
}

func (m *linuxManager) applySystemdDropIn(ctx context.Context) error {
	if m.store != nil && !m.store.HasDNSBackup() {
		_ = m.store.SaveDNSBackup(LinuxBackup{Mode: "systemd-dropin"})
	}

	// Write drop-in safely using a constant script (no user-controlled interpolation).
	content := RenderDropInConfig()
	script := fmt.Sprintf(
		"set -e; mkdir -p '%s'; printf '%%s' \"$1\" > '%s'; chmod 644 '%s'; systemctl restart systemd-resolved",
		systemdDropInDir, systemdDropInPath, systemdDropInPath,
	)
	if err := runPrivileged(ctx, "sh", "-c", script, "sh", content); err != nil {
		return fmt.Errorf("şifreli DNS uygulanamadı: %w", err)
	}
	return nil
}

func (m *linuxManager) applyFallbackDoH(ctx context.Context) error {
	if m.store != nil && !m.store.HasDNSBackup() {
		bkp := LinuxBackup{Mode: "resolv-conf"}
		if fi, err := os.Lstat(resolvConfPath); err == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				if target, err := os.Readlink(resolvConfPath); err == nil {
					bkp.WasSymlink = true
					bkp.SymlinkTarget = target
				}
			} else if raw, err := os.ReadFile(resolvConfPath); err == nil {
				bkp.OriginalResolv = string(raw)
			}
		}
		if err := m.store.SaveDNSBackup(bkp); err != nil {
			return err
		}
	}

	if err := m.proxy.Start(ctx); err != nil {
		return fmt.Errorf("yerel DoH başlatılamadı (yönetici yetkisi gerekebilir): %w", err)
	}

	script := fmt.Sprintf(
		"set -e; rm -f '%s'; printf 'nameserver 127.0.0.1\\noptions edns0\\n' > '%s'; chmod 644 '%s'",
		resolvConfPath, resolvConfPath, resolvConfPath,
	)
	if err := runPrivileged(ctx, "sh", "-c", script); err != nil {
		m.proxy.Stop()
		return fmt.Errorf("/etc/resolv.conf güncellenemedi: %w", err)
	}
	return nil
}

func (m *linuxManager) Restore(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.proxy != nil && m.proxy.IsRunning() {
		m.proxy.Stop()
	}

	var bkp LinuxBackup
	hasBkp := m.store != nil && m.store.LoadDNSBackup(&bkp) == nil

	if IsDropInPresent(systemdDropInPath) {
		script := fmt.Sprintf(
			"set -e; rm -f '%s'; if systemctl is-active --quiet systemd-resolved; then systemctl restart systemd-resolved; fi",
			systemdDropInPath,
		)
		if err := runPrivileged(ctx, "sh", "-c", script); err != nil {
			return fmt.Errorf("DNS ayarı geri alınamadı: %w", err)
		}
	} else if hasBkp && bkp.Mode == "resolv-conf" {
		var err error
		if bkp.WasSymlink && bkp.SymlinkTarget != "" {
			script := fmt.Sprintf("set -e; rm -f '%s'; ln -s \"$1\" '%s'", resolvConfPath, resolvConfPath)
			err = runPrivileged(ctx, "sh", "-c", script, "sh", bkp.SymlinkTarget)
		} else if bkp.OriginalResolv != "" {
			script := fmt.Sprintf("set -e; printf '%%s' \"$1\" > '%s'; chmod 644 '%s'", resolvConfPath, resolvConfPath)
			err = runPrivileged(ctx, "sh", "-c", script, "sh", bkp.OriginalResolv)
		}
		if err != nil {
			return fmt.Errorf("/etc/resolv.conf geri yüklenemedi: %w", err)
		}
	}

	if m.store != nil {
		_ = m.store.ClearDNSBackup()
	}
	return nil
}

func runPrivileged(ctx context.Context, name string, args ...string) error {
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.CommandContext(ctx, name, args...)
	} else {
		pkexecPath, err := exec.LookPath("pkexec")
		if err != nil {
			return errors.New("yönetici yetkisi için pkexec bulunamadı")
		}
		all := append([]string{name}, args...)
		cmd = exec.CommandContext(ctx, pkexecPath, all...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}
