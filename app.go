package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/AlimIcten/kademe/internal/autostart"
	"github.com/AlimIcten/kademe/internal/config"
	"github.com/AlimIcten/kademe/internal/dns"
	"github.com/AlimIcten/kademe/internal/dpi"
	"github.com/AlimIcten/kademe/internal/engine"
	"github.com/AlimIcten/kademe/internal/model"
	"github.com/AlimIcten/kademe/internal/platform"
	"github.com/AlimIcten/kademe/internal/probe"
	"github.com/AlimIcten/kademe/internal/tray"
	"github.com/AlimIcten/kademe/internal/warp"
)

const statusEventName = "status:changed"

// App bridges the Wails UI and the cross-platform 3-stage engine.
type App struct {
	mu       sync.Mutex
	ctx      context.Context
	quitting bool

	store *config.Store
	dpi   dpi.Manager
	warp  warp.Manager
	eng   *engine.Orchestrator
	tray  *tray.Controller

	settings model.Settings
}

// NewApp initializes storage, platform managers, and the orchestrator.
func NewApp() *App {
	cfgDir, err := config.DefaultDir()
	if err != nil {
		cfgDir = filepath.Join(os.TempDir(), "kademe")
	}
	store := config.NewStore(cfgDir)
	settings, warn := store.LoadSettings()

	// Sync autostart toggle state with actual OS configuration.
	settings.AutoStart = autostart.IsEnabled()

	dnsMgr := dns.NewManager(store)
	dpiMgr := dpi.NewManager(cfgDir, settings.CustomZapretDir)
	warpMgr := warp.NewManager()
	prober := probe.NewTLSProber(4 * time.Second)

	a := &App{
		store:    store,
		dpi:      dpiMgr,
		warp:     warpMgr,
		settings: settings,
	}

	a.eng = engine.NewOrchestrator(engine.Dependencies{
		DNS:      dnsMgr,
		DPI:      dpiMgr,
		WARP:     warpMgr,
		Prober:   prober,
		IsAdmin:  platform.IsElevated,
		Settings: settings,
		OnChange: a.handleStatusChange,
	})

	if warn != "" {
		a.eng.AddLog("warn", warn)
	}

	a.tray = tray.New(tray.Callbacks{
		OnShow: func() {
			a.showWindow()
		},
		OnConnect: func() {
			a.showWindow()
			go func() { _ = a.ConnectAuto() }()
		},
		OnDisconnect: func() {
			go func() { _ = a.Disconnect() }()
		},
		OnReset: func() {
			go func() { _ = a.ResetAll() }()
		},
		OnQuit: func() {
			a.QuitGracefully()
		},
	})

	return a
}

func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()

	a.tray.Start()
	a.handleStatusChange(a.eng.Snapshot())
}

func (a *App) shutdown(_ context.Context) {
	if a.tray != nil {
		a.tray.Stop()
	}
}

// ShouldHideOnClose reports whether window close should minimize to tray instead of quitting.
func (a *App) ShouldHideOnClose() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.quitting {
		return false
	}
	return a.settings.MinimizeToTray
}

// QuitGracefully tears down active network layers before closing the app.
func (a *App) QuitGracefully() {
	a.mu.Lock()
	if a.quitting {
		a.mu.Unlock()
		return
	}
	a.quitting = true
	ctx := a.ctx
	a.mu.Unlock()

	cleanCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	_ = a.eng.Disconnect(cleanCtx)

	if a.tray != nil {
		a.tray.Stop()
	}
	if ctx != nil {
		runtime.Quit(ctx)
	}
}

func (a *App) showWindow() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		runtime.WindowShow(ctx)
		runtime.WindowUnminimise(ctx)
	}
}

func (a *App) handleStatusChange(snap model.StatusSnapshot) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if a.tray != nil {
		isConn := snap.State == model.StateConnected
		tooltip := "Kademe · " + snap.Message
		a.tray.UpdateState(isConn, tooltip)
	}
	if ctx != nil {
		runtime.EventsEmit(ctx, statusEventName, snap)
	}
}

// --- Methods exposed to Wails frontend ---

// GetStatus returns the latest orchestrator status snapshot.
func (a *App) GetStatus() model.StatusSnapshot {
	return a.eng.Snapshot()
}

// GetSettings returns the current persisted settings.
func (a *App) GetSettings() model.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

// GetPresets returns the curated Turkish Zapret DPI presets.
func (a *App) GetPresets() []model.DPIPreset {
	return dpi.AllPresets()
}

// ConnectAuto starts automatic 1 -> 2 -> 3 fallback connection.
func (a *App) ConnectAuto() error {
	return a.eng.ConnectAuto(context.Background())
}

// ConnectStage activates a specific stage manually.
func (a *App) ConnectStage(stage string, presetID string) error {
	return a.eng.ConnectStage(context.Background(), model.Stage(stage), presetID)
}

// Disconnect stops any active stage and restores original DNS.
func (a *App) Disconnect() error {
	return a.eng.Disconnect(context.Background())
}

// Cancel stops an in-progress connection attempt.
func (a *App) Cancel() {
	a.eng.CancelActive()
}

// ResetAll forces best-effort cleanup of DNS, DPI, and WARP.
func (a *App) ResetAll() error {
	return a.eng.ResetAll(context.Background())
}

// RunProbe checks target reachability right now.
func (a *App) RunProbe() model.ProbeSummary {
	return a.eng.RunProbe(context.Background())
}

// SaveSettings persists updated preferences and updates OS autostart if changed.
func (a *App) SaveSettings(next model.Settings) error {
	a.mu.Lock()
	prevAuto := a.settings.AutoStart
	a.mu.Unlock()

	if next.AutoStart != prevAuto {
		if err := autostart.SetEnabled(next.AutoStart); err != nil {
			return fmt.Errorf("başlangıç ayarı güncellenemedi: %w", err)
		}
	}

	if err := a.store.SaveSettings(next); err != nil {
		return err
	}

	a.mu.Lock()
	a.settings = next
	a.mu.Unlock()
	a.eng.UpdateSettings(next)
	return nil
}

// EnsureZapret downloads/verifies Zapret binaries (Windows) or reports status (Linux).
func (a *App) EnsureZapret() error {
	a.eng.AddLog("info", "Zapret bileşenleri hazırlanıyor...")
	if err := a.dpi.EnsureBinaries(context.Background()); err != nil {
		a.eng.AddLog("error", err.Error())
		return err
	}
	a.eng.AddLog("info", "Zapret bileşenleri hazır.")
	a.handleStatusChange(a.eng.Snapshot())
	return nil
}

// InstallWARP installs Cloudflare WARP (Windows) or returns distro guidance (Linux).
func (a *App) InstallWARP() error {
	a.eng.AddLog("info", "Cloudflare WARP kurulumu başlatıldı...")
	if err := a.warp.Install(context.Background()); err != nil {
		a.eng.AddLog("warn", err.Error())
		return err
	}
	a.eng.AddLog("info", "Cloudflare WARP kuruldu.")
	a.handleStatusChange(a.eng.Snapshot())
	return nil
}

// Elevate restarts the Windows app with Administrator privileges (UAC).
func (a *App) Elevate() error {
	if err := platform.RelaunchElevated(); err != nil {
		return fmt.Errorf("yönetici izni alınamadı: %w", err)
	}
	a.QuitGracefully()
	return nil
}
