//go:build linux

package dpi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

const (
	nftTableName = "engel_asici_dpi"
	pidFilePath  = "/run/engel-asici-nfqws.pid"
)

type linuxManager struct {
	mu           sync.Mutex
	customDir    string
	dataDir      string
	running      bool
	activePreset string
}

// NewManager returns the Linux Zapret (nfqws + nftables) DPI manager.
func NewManager(dataDir, customDir string) Manager {
	return &linuxManager{
		dataDir:   dataDir,
		customDir: customDir,
	}
}

func (m *linuxManager) SetCustomDir(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customDir = dir
}

func (m *linuxManager) HasBinaries() bool {
	m.mu.Lock()
	custom := m.customDir
	data := m.dataDir
	m.mu.Unlock()
	bin, _ := FindLinuxBinary(custom, data)
	return bin != ""
}

func (m *linuxManager) EnsureBinaries(_ context.Context) error {
	if m.HasBinaries() {
		return nil
	}
	return errors.New("nfqws bulunamadı. Zapret'i kurup 'nfqws' dosyasını PATH içine veya ~/zapret/binaries/my/nfqws konumuna yerleştirin.")
}

func (m *linuxManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *linuxManager) ActivePreset() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activePreset
}

// RenderNftRuleset generates the isolated nftables ruleset with `bypass` enabled
// so network traffic never blackholes if nfqws exits unexpectedly.
func RenderNftRuleset() string {
	return fmt.Sprintf(`table inet %s {
    chain postrouting {
        type filter hook postrouting priority mangle; policy accept;
        meta mark & %s != 0 accept
        tcp dport { 80, 443 } ct original packets 1-6 queue num %d bypass
        udp dport { 443, 50000-50099 } ct original packets 1-6 queue num %d bypass
    }
}
`, nftTableName, DefaultDesyncMark, DefaultQueueNum, DefaultQueueNum)
}

func (m *linuxManager) Start(ctx context.Context, presetID string) error {
	preset, err := GetPreset(presetID)
	if err != nil {
		return err
	}

	m.mu.Lock()
	custom := m.customDir
	data := m.dataDir
	wasRunning := m.running
	m.mu.Unlock()

	if wasRunning {
		_ = m.Stop(ctx)
	}

	binPath, baseDir := FindLinuxBinary(custom, data)
	if binPath == "" {
		return errors.New("nfqws bulunamadı; Aşama 2 için Zapret bileşeni gerekli")
	}

	args := BuildLinuxArgs(preset, baseDir)
	rules := RenderNftRuleset()

	// Write rules to a temp file so we never interpolate untrusted text into shell commands.
	tmpFile, err := os.CreateTemp("", "engel-asici-nft-*.conf")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(rules); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	// Fixed shell script: $1 = rules file, $2 = pid file, $3 = nfqws binary, $4.. = validated args.
	script := fmt.Sprintf(`set -e
nft delete table inet %s 2>/dev/null || true
if [ -f "$2" ]; then
  oldpid=$(cat "$2" 2>/dev/null || true)
  if [ -n "$oldpid" ]; then kill "$oldpid" 2>/dev/null || true; fi
  rm -f "$2"
fi
rules="$1"; pidf="$2"; bin="$3"; shift 3
"$bin" --daemon --pidfile="$pidf" "$@"
sleep 0.3
if [ ! -f "$pidf" ] || ! kill -0 "$(cat "$pidf")" 2>/dev/null; then
  exit 1
fi
nft -f "$rules"
`, nftTableName)

	cmdArgs := append([]string{"-c", script, "sh", tmpPath, pidFilePath, binPath}, args...)
	if err := runPrivileged(ctx, "sh", cmdArgs...); err != nil {
		return fmt.Errorf("Zapret (nfqws) başlatılamadı: %w", err)
	}

	m.mu.Lock()
	m.running = true
	m.activePreset = preset.ID
	m.mu.Unlock()
	return nil
}

func (m *linuxManager) Stop(ctx context.Context) error {
	script := fmt.Sprintf(`
nft delete table inet %s 2>/dev/null || true
if [ -f '%s' ]; then
  oldpid=$(cat '%s' 2>/dev/null || true)
  if [ -n "$oldpid" ]; then kill "$oldpid" 2>/dev/null || true; fi
  rm -f '%s'
fi
exit 0
`, nftTableName, pidFilePath, pidFilePath, pidFilePath)

	// Avoid prompting for pkexec if we never started DPI and no leftover table/pid exists.
	m.mu.Lock()
	wasRunning := m.running
	m.mu.Unlock()
	if !wasRunning {
		if _, err := os.Stat(pidFilePath); err != nil {
			return nil
		}
	}

	err := runPrivileged(ctx, "sh", "-c", script)
	m.mu.Lock()
	m.running = false
	m.activePreset = ""
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("Zapret durdurulamadı: %w", err)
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

// Unused import safeguard check helper for package linting.
var _ = filepath.Join
