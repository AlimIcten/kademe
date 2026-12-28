//go:build linux

package warp

import (
	"context"
	"errors"
	"os/exec"
)

// NewManager returns the Linux Cloudflare WARP manager.
func NewManager() Manager {
	return &cliManager{
		findCLI: func() string {
			p, err := exec.LookPath("warp-cli")
			if err != nil {
				return ""
			}
			return p
		},
		installFn: func(_ context.Context) error {
			return errors.New("Linux'ta Cloudflare WARP'ı paket yöneticinizle kurun (Arch: yay -S cloudflare-warp-bin, ardından sudo systemctl enable --now warp-svc).")
		},
		installGuide: "Arch/CachyOS: yay -S cloudflare-warp-bin · Debian/Ubuntu: pkg.cloudflareclient.com",
	}
}

func configureHideWindow(_ *exec.Cmd) {}
