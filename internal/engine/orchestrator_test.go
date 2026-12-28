package engine

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/AlimIcten/kademe/internal/config"
	"github.com/AlimIcten/kademe/internal/model"
	"github.com/AlimIcten/kademe/internal/warp"
)

type mockDNS struct {
	mu      sync.Mutex
	applied bool
	applyN  int
	restN   int
	restErr error
}

func (m *mockDNS) Apply(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.applied = true
	m.applyN++
	return nil
}
func (m *mockDNS) Restore(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.applied = false
	m.restN++
	return m.restErr
}
func (m *mockDNS) IsApplied(_ context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applied
}
func (m *mockDNS) Mode() string    { return "mock-dns" }
func (m *mockDNS) HasBackup() bool { return false }

type mockDPI struct {
	mu          sync.Mutex
	hasBins     bool
	running     bool
	active      string
	startOrder  []string
	stopN       int
	stopErr     error
	failPresets map[string]bool
}

func (m *mockDPI) Start(_ context.Context, presetID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.startOrder = append(m.startOrder, presetID)
	if m.failPresets[presetID] {
		return errors.New("start failed")
	}
	m.running = true
	m.active = presetID
	return nil
}
func (m *mockDPI) Stop(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running = false
	m.active = ""
	m.stopN++
	return m.stopErr
}
func (m *mockDPI) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}
func (m *mockDPI) ActivePreset() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}
func (m *mockDPI) HasBinaries() bool               { return m.hasBins }
func (m *mockDPI) EnsureBinaries(context.Context) error { return nil }
func (m *mockDPI) SetCustomDir(string)             {}

type mockWARP struct {
	mu        sync.Mutex
	installed bool
	connected bool
	connN     int
	discN     int
	discErr   error
	dpiRef    *mockDPI
	sawDPIRun bool
}

func (m *mockWARP) IsInstalled() bool { return m.installed }
func (m *mockWARP) IsConnected(_ context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.connected
}
func (m *mockWARP) Connect(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.installed {
		return warp.ErrNotInstalled
	}
	if m.dpiRef != nil && m.dpiRef.IsRunning() {
		m.sawDPIRun = true
	}
	m.connected = true
	m.connN++
	return nil
}
func (m *mockWARP) Disconnect(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = false
	m.discN++
	return m.discErr
}
func (m *mockWARP) Install(context.Context) error { return nil }
func (m *mockWARP) InstallGuide() string          { return "guide" }

type mockProber struct {
	fn func(ctx context.Context) bool
}

func (p mockProber) CheckAll(ctx context.Context, targets []string) model.ProbeSummary {
	ok := p.fn(ctx)
	res := make([]model.TargetResult, len(targets))
	for i, t := range targets {
		res[i] = model.TargetResult{Host: t, Reachable: ok}
	}
	return model.ProbeSummary{OK: ok, Targets: res, CheckedAt: time.Now()}
}

func TestConnectAutoStopsAtStage1(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true, dpiRef: p}
	orch := NewOrchestrator(Dependencies{
		DNS:      d,
		DPI:      p,
		WARP:     w,
		Prober:   mockProber{fn: func(context.Context) bool { return true }},
		Settings: config.DefaultSettings(),
	})

	if err := orch.ConnectAuto(context.Background()); err != nil {
		t.Fatalf("ConnectAuto hata: %v", err)
	}
	snap := orch.Snapshot()
	if snap.State != model.StateConnected || snap.ActiveStage != model.StageDNS {
		t.Fatalf("Aşama 1'de durulmalıydı: %+v", snap)
	}
	if len(p.startOrder) != 0 || w.connN != 0 {
		t.Fatal("Aşama 2 ve 3 çalıştırılmamalıydı")
	}
}

func TestConnectAutoTriesPresetsAndStopsAtWorkingOne(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true, dpiRef: p}
	cfg := config.DefaultSettings()
	cfg.PreferredPresetID = "tr-tt"

	orch := NewOrchestrator(Dependencies{
		DNS:  d,
		DPI:  p,
		WARP: w,
		Prober: mockProber{fn: func(context.Context) bool {
			return p.ActivePreset() == "tr-superonline"
		}},
		Settings: cfg,
	})

	if err := orch.ConnectAuto(context.Background()); err != nil {
		t.Fatalf("ConnectAuto hata: %v", err)
	}
	snap := orch.Snapshot()
	if snap.State != model.StateConnected || snap.ActiveStage != model.StageDPI || snap.ActivePresetID != "tr-superonline" {
		t.Fatalf("tr-superonline ile bağlanmalıydı: %+v", snap)
	}
	if p.startOrder[0] != "tr-tt" {
		t.Fatalf("tercih edilen preset önce denenmeliydi, sıra: %+v", p.startOrder)
	}
	if w.connN != 0 {
		t.Fatal("WARP çalıştırılmamalıydı")
	}
}

func TestConnectAutoStopsDPIBeforeWARP(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true, dpiRef: p}

	orch := NewOrchestrator(Dependencies{
		DNS:  d,
		DPI:  p,
		WARP: w,
		Prober: mockProber{fn: func(context.Context) bool {
			return w.IsConnected(context.Background())
		}},
		Settings: config.DefaultSettings(),
	})

	if err := orch.ConnectAuto(context.Background()); err != nil {
		t.Fatalf("ConnectAuto hata: %v", err)
	}
	if w.sawDPIRun {
		t.Fatal("WARP açılırken DPI hala çalışıyordu!")
	}
	if p.IsRunning() {
		t.Fatal("WARP aktifken DPI kapalı olmalı")
	}
	snap := orch.Snapshot()
	if snap.State != model.StateConnected || snap.ActiveStage != model.StageWARP {
		t.Fatalf("Aşama 3 aktif olmalıydı: %+v", snap)
	}
}

func TestManualStageWARPStopsRunningDPI(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true, dpiRef: p}
	orch := NewOrchestrator(Dependencies{
		DNS:      d,
		DPI:      p,
		WARP:     w,
		Prober:   mockProber{fn: func(context.Context) bool { return true }},
		Settings: config.DefaultSettings(),
	})

	if err := orch.ConnectStage(context.Background(), model.StageDPI, "tr-genel"); err != nil {
		t.Fatal(err)
	}
	if !p.IsRunning() {
		t.Fatal("DPI çalışıyor olmalıydı")
	}
	if err := orch.ConnectStage(context.Background(), model.StageWARP, ""); err != nil {
		t.Fatal(err)
	}
	if w.sawDPIRun || p.IsRunning() {
		t.Fatal("elle WARP geçişinde DPI kesinlikle durdurulmalı")
	}
}

func TestConcurrentDoubleClickIsSafe(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true}
	block := make(chan struct{})
	started := make(chan struct{}, 1)

	orch := NewOrchestrator(Dependencies{
		DNS:  d,
		DPI:  p,
		WARP: w,
		Prober: mockProber{fn: func(ctx context.Context) bool {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-block:
				return true
			case <-ctx.Done():
				return false
			}
		}},
		Settings: config.DefaultSettings(),
	})

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = orch.ConnectAuto(context.Background())
	}()

	<-started
	if err := orch.ConnectAuto(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("eşzamanlı ikinci çağrı ErrBusy dönmeliydi, gelen: %v", err)
	}
	close(block)
	wg.Wait()
}

func TestResetAllDoesNotShortCircuitOnPartialErrors(t *testing.T) {
	d := &mockDNS{restErr: errors.New("dns err")}
	p := &mockDPI{hasBins: true, stopErr: errors.New("dpi err")}
	w := &mockWARP{installed: true, discErr: errors.New("warp err")}
	orch := NewOrchestrator(Dependencies{
		DNS:      d,
		DPI:      p,
		WARP:     w,
		Prober:   mockProber{fn: func(context.Context) bool { return false }},
		Settings: config.DefaultSettings(),
	})

	err := orch.ResetAll(context.Background())
	if err == nil {
		t.Fatal("kısmi hatalar raporlanmalıydı")
	}
	if p.stopN == 0 || w.discN == 0 || d.restN == 0 {
		t.Fatalf("tüm katmanlar temizlenmeyi denemeliydi: dpi=%d warp=%d dns=%d", p.stopN, w.discN, d.restN)
	}
}

func TestConnectAutoMidConnectCancel(t *testing.T) {
	d := &mockDNS{}
	p := &mockDPI{hasBins: true}
	w := &mockWARP{installed: true}
	entered := make(chan struct{}, 1)

	orch := NewOrchestrator(Dependencies{
		DNS:  d,
		DPI:  p,
		WARP: w,
		Prober: mockProber{fn: func(ctx context.Context) bool {
			entered <- struct{}{}
			<-ctx.Done()
			return false
		}},
		Settings: config.DefaultSettings(),
	})

	done := make(chan error, 1)
	go func() {
		done <- orch.ConnectAuto(context.Background())
	}()

	<-entered
	orch.CancelActive()

	err := <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("context.Canceled bekleniyordu, gelen: %v", err)
	}
	if orch.Snapshot().State != model.StateIdle {
		t.Fatalf("iptal sonrası durum idle olmalıydı: %+v", orch.Snapshot())
	}
}
