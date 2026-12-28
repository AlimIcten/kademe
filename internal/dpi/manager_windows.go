//go:build windows

package dpi

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

type windowsManager struct {
	mu           sync.Mutex
	dataDir      string
	customDir    string
	cmd          *exec.Cmd
	exited       chan error
	running      bool
	activePreset string
}

// NewManager returns the Windows Zapret (winws.exe + WinDivert) DPI manager.
func NewManager(dataDir, customDir string) Manager {
	return &windowsManager{
		dataDir:   dataDir,
		customDir: customDir,
	}
}

func (m *windowsManager) SetCustomDir(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customDir = dir
}

func (m *windowsManager) HasBinaries() bool {
	m.mu.Lock()
	custom := m.customDir
	data := m.dataDir
	m.mu.Unlock()
	exe, _ := FindWindowsBinary(custom, data)
	return exe != ""
}

func (m *windowsManager) EnsureBinaries(ctx context.Context) error {
	if m.HasBinaries() {
		return nil
	}
	dest := filepath.Join(m.dataDir, "zapret")
	return DownloadWindowsBundle(ctx, dest)
}

func (m *windowsManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *windowsManager) ActivePreset() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activePreset
}

func (m *windowsManager) Start(ctx context.Context, presetID string) error {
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

	exePath, baseDir := FindWindowsBinary(custom, data)
	if exePath == "" {
		return errors.New("Zapret Windows dosyaları bulunamadı. Önce 'Zapret İndir' ile bileşenleri kurun.")
	}

	args := BuildWindowsArgs(preset, baseDir)
	cmd := exec.Command(exePath, args...)
	cmd.Dir = baseDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("winws.exe başlatılamadı (yönetici izni veya Defender kontrolü gerekebilir): %w", err)
	}

	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
	}()

	// Wait briefly to detect immediate startup crashes (e.g. missing admin / blocked WinDivert driver).
	select {
	case waitErr := <-exited:
		if waitErr != nil {
			return fmt.Errorf("winws.exe hemen kapandı (yönetici izni veya antivirüs engelini kontrol edin): %w", waitErr)
		}
		return errors.New("winws.exe beklenmedik şekilde sonlandı")
	case <-time.After(450 * time.Millisecond):
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return ctx.Err()
	}

	m.mu.Lock()
	m.cmd = cmd
	m.exited = exited
	m.running = true
	m.activePreset = preset.ID
	m.mu.Unlock()
	return nil
}

func (m *windowsManager) Stop(_ context.Context) error {
	m.mu.Lock()
	cmd := m.cmd
	exited := m.exited
	m.cmd = nil
	m.exited = nil
	m.running = false
	m.activePreset = ""
	m.mu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, syscall.Errno(0)) {
		// Process may have already exited.
	}
	if exited != nil {
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}
