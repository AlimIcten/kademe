package warp

import (
	"context"
	"errors"
)

// ErrNotInstalled is returned when Cloudflare warp-cli cannot be found on the system.
var ErrNotInstalled = errors.New("Cloudflare WARP kurulu değil")

// Manager controls Stage 3 Cloudflare WARP via the official warp-cli binary.
type Manager interface {
	IsInstalled() bool
	IsConnected(ctx context.Context) bool
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	Install(ctx context.Context) error
	InstallGuide() string
}
