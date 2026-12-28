package dpi

import "context"

// Manager controls Stage 2 Zapret DPI circumvention process lifecycle.
type Manager interface {
	Start(ctx context.Context, presetID string) error
	Stop(ctx context.Context) error
	IsRunning() bool
	ActivePreset() string
	HasBinaries() bool
	EnsureBinaries(ctx context.Context) error
	SetCustomDir(dir string)
}
