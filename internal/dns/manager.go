package dns

import "context"

// Manager controls Stage 1 encrypted DNS setup and clean restoration.
type Manager interface {
	Apply(ctx context.Context) error
	Restore(ctx context.Context) error
	IsApplied(ctx context.Context) bool
	Mode() string
	HasBackup() bool
}

// AdapterBackup captures a single network adapter's original DNS state (used on Windows).
type AdapterBackup struct {
	Alias       string   `json:"alias"`
	IsDHCP      bool     `json:"isDhcp"`
	ServersIPv4 []string `json:"serversIpv4,omitempty"`
}

// WindowsBackup stores all modified adapters prior to applying encrypted DNS.
type WindowsBackup struct {
	Mode     string          `json:"mode"` // "native-doh" or "local-doh"
	Adapters []AdapterBackup `json:"adapters"`
}

// LinuxBackup stores fallback /etc/resolv.conf state when systemd-resolved is inactive.
type LinuxBackup struct {
	Mode           string `json:"mode"` // "systemd-dropin" or "resolv-conf"
	OriginalResolv string `json:"originalResolv,omitempty"`
	WasSymlink     bool   `json:"wasSymlink,omitempty"`
	SymlinkTarget  string `json:"symlinkTarget,omitempty"`
}
