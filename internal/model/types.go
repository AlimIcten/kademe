package model

import "time"

// Stage represents one of the three access layers.
type Stage string

const (
	StageNone Stage = "none"
	StageDNS  Stage = "dns"
	StageDPI  Stage = "dpi"
	StageWARP Stage = "warp"
)

// AppState represents the current orchestrator lifecycle state.
type AppState string

const (
	StateIdle          AppState = "idle"
	StateConnecting    AppState = "connecting"
	StateConnected     AppState = "connected"
	StateDisconnecting AppState = "disconnecting"
	StateError         AppState = "error"
)

// TargetResult holds the connectivity check outcome for a single host:port target.
type TargetResult struct {
	Host       string `json:"host"`
	Reachable  bool   `json:"reachable"`
	LatencyMs  int64  `json:"latencyMs"`
	ResolvedIP string `json:"resolvedIp,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ProbeSummary aggregates all target checks for one probe round.
type ProbeSummary struct {
	OK        bool           `json:"ok"`
	Targets   []TargetResult `json:"targets"`
	CheckedAt time.Time      `json:"checkedAt"`
}

// DPIPreset defines a Zapret DPI circumvention strategy profile.
type DPIPreset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	LinuxArgs   []string `json:"-"`
	WindowsArgs []string `json:"-"`
}

// Settings holds persisted user preferences.
type Settings struct {
	PreferredPresetID string   `json:"preferredPresetId"`
	AutoStart         bool     `json:"autoStart"`
	MinimizeToTray    bool     `json:"minimizeToTray"`
	Theme             string   `json:"theme"`
	ProbeTargets      []string `json:"probeTargets"`
	CustomZapretDir   string   `json:"customZapretDir"`
}

// LogEntry represents a single timestamped status line for the UI log drawer.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Message   string `json:"message"`
}

// StatusSnapshot is emitted to the frontend whenever app state changes.
type StatusSnapshot struct {
	State            AppState     `json:"state"`
	ActiveStage      Stage        `json:"activeStage"`
	ActivePresetID   string       `json:"activePresetId"`
	DNSMode          string       `json:"dnsMode"`
	Message          string       `json:"message"`
	LastError        string       `json:"lastError,omitempty"`
	Probe            ProbeSummary `json:"probe"`
	OS               string       `json:"os"`
	IsAdmin          bool         `json:"isAdmin"`
	DNSReady         bool         `json:"dnsReady"`
	DPIBinariesReady bool         `json:"dpiBinariesReady"`
	WARPInstalled    bool         `json:"warpInstalled"`
	WARPGuide        string       `json:"warpGuide,omitempty"`
	Logs             []LogEntry   `json:"logs"`
}
