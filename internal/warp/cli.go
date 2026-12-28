package warp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type cliManager struct {
	findCLI      func() string
	installFn    func(ctx context.Context) error
	installGuide string
}

func (m *cliManager) IsInstalled() bool {
	return m.findCLI() != ""
}

func (m *cliManager) InstallGuide() string {
	return m.installGuide
}

func (m *cliManager) Install(ctx context.Context) error {
	if m.installFn == nil {
		return errors.New(m.installGuide)
	}
	return m.installFn(ctx)
}

func (m *cliManager) IsConnected(ctx context.Context) bool {
	cli := m.findCLI()
	if cli == "" {
		return false
	}
	out, err := runCmd(ctx, cli, "--accept-tos", "status")
	if err != nil {
		return false
	}
	return parseConnected(out)
}

func (m *cliManager) Connect(ctx context.Context) error {
	cli := m.findCLI()
	if cli == "" {
		return ErrNotInstalled
	}

	statusOut, _ := runCmd(ctx, cli, "--accept-tos", "status")
	lower := strings.ToLower(statusOut)
	if strings.Contains(lower, "registration missing") || strings.Contains(lower, "no registration") {
		if _, err := runCmd(ctx, cli, "--accept-tos", "registration", "new"); err != nil {
			// Older warp-cli versions use `register`.
			if _, err2 := runCmd(ctx, cli, "--accept-tos", "register"); err2 != nil {
				return fmt.Errorf("WARP kaydı oluşturulamadı: %w", err)
			}
		}
	}

	_, _ = runCmd(ctx, cli, "--accept-tos", "mode", "warp")
	// Prefer MASQUE (HTTPS-based) to survive WireGuard UDP blocking on Turkish ISPs.
	_, _ = runCmd(ctx, cli, "--accept-tos", "tunnel", "protocol", "set", "MASQUE")

	if _, err := runCmd(ctx, cli, "--accept-tos", "connect"); err != nil {
		return fmt.Errorf("WARP bağlanamadı: %w", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()

	for {
		out, err := runCmd(ctx, cli, "--accept-tos", "status")
		if err == nil && parseConnected(out) {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("WARP bağlantı zaman aşımına uğradı")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (m *cliManager) Disconnect(ctx context.Context) error {
	cli := m.findCLI()
	if cli == "" {
		return nil
	}
	if !m.IsConnected(ctx) {
		return nil
	}
	if _, err := runCmd(ctx, cli, "--accept-tos", "disconnect"); err != nil {
		return fmt.Errorf("WARP bağlantısı kesilemedi: %w", err)
	}
	return nil
}

func parseConnected(statusOut string) bool {
	for _, line := range strings.Split(statusOut, "\n") {
		trimmed := strings.ToLower(strings.TrimSpace(line))
		if strings.Contains(trimmed, "status update: connected") || trimmed == "connected" {
			return true
		}
	}
	return false
}

func runCmd(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	configureHideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return "", err
		}
		return string(out), fmt.Errorf("%s", msg)
	}
	return string(out), nil
}
