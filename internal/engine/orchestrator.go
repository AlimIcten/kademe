package engine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/AlimIcten/kademe/internal/dns"
	"github.com/AlimIcten/kademe/internal/dpi"
	"github.com/AlimIcten/kademe/internal/model"
	"github.com/AlimIcten/kademe/internal/probe"
	"github.com/AlimIcten/kademe/internal/warp"
)

const maxLogs = 200

// ErrBusy is returned when an operation is already running and a duplicate request arrives.
var ErrBusy = errors.New("işlem zaten devam ediyor")

// Orchestrator coordinates the 3-stage state machine with strict mutual exclusion.
type Orchestrator struct {
	mu       sync.Mutex
	busy     bool
	cancelOp context.CancelFunc

	dns     dns.Manager
	dpi     dpi.Manager
	warp    warp.Manager
	prober  probe.Prober
	isAdmin func() bool

	settings model.Settings
	snapshot model.StatusSnapshot
	onChange func(model.StatusSnapshot)
}

// Dependencies bundles platform adapters for constructing an Orchestrator.
type Dependencies struct {
	DNS      dns.Manager
	DPI      dpi.Manager
	WARP     warp.Manager
	Prober   probe.Prober
	IsAdmin  func() bool
	Settings model.Settings
	OnChange func(model.StatusSnapshot)
}

// NewOrchestrator creates an initialized Orchestrator ready to run.
func NewOrchestrator(deps Dependencies) *Orchestrator {
	o := &Orchestrator{
		dns:      deps.DNS,
		dpi:      deps.DPI,
		warp:     deps.WARP,
		prober:   deps.Prober,
		isAdmin:  deps.IsAdmin,
		settings: deps.Settings,
		onChange: deps.OnChange,
		snapshot: model.StatusSnapshot{
			State:       model.StateIdle,
			ActiveStage: model.StageNone,
			Message:     "Hazır",
			OS:          runtime.GOOS,
			Logs:        make([]model.LogEntry, 0, 32),
		},
	}
	o.refreshCapsLocked()
	return o
}

// Snapshot returns a copy of the latest status snapshot.
func (o *Orchestrator) Snapshot() model.StatusSnapshot {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.refreshCapsLocked()
	return cloneSnapshot(o.snapshot)
}

// UpdateSettings updates runtime settings (preset, targets, custom Zapret dir).
func (o *Orchestrator) UpdateSettings(cfg model.Settings) {
	o.mu.Lock()
	o.settings = cfg
	if o.dpi != nil {
		o.dpi.SetCustomDir(cfg.CustomZapretDir)
	}
	o.refreshCapsLocked()
	snap := cloneSnapshot(o.snapshot)
	cb := o.onChange
	o.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

// CancelActive cancels the currently running connect/disconnect operation, if any.
func (o *Orchestrator) CancelActive() {
	o.mu.Lock()
	cancel := o.cancelOp
	o.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ConnectAuto runs Stage 1 -> Stage 2 (all presets) -> Stage 3 in order and stops
// at the first stage where all connectivity checks pass.
func (o *Orchestrator) ConnectAuto(parent context.Context) error {
	opCtx, release, err := o.beginOp(parent, model.StateConnecting, "Bağlantı başlatılıyor...")
	if err != nil {
		return err
	}
	defer release()

	targets := o.getTargets()
	o.log("info", "Otomatik bağlantı başlatıldı (1 → 2 → 3).")

	// Clean slate: stop DPI and WARP before starting Stage 1.
	_ = o.dpi.Stop(opCtx)
	_ = o.warp.Disconnect(opCtx)

	// --- Stage 1: Encrypted DNS ---
	o.setStatus(model.StateConnecting, model.StageDNS, "", "Aşama 1: Şifreli DNS uygulanıyor...", "")
	if err := o.dns.Apply(opCtx); err != nil {
		if errors.Is(opCtx.Err(), context.Canceled) {
			o.finishCanceled()
			return context.Canceled
		}
		o.log("warn", fmt.Sprintf("Aşama 1 uygulanamadı: %v", err))
		o.setError(fmt.Sprintf("Şifreli DNS hatası: %v", err))
		return err
	}
	p1 := o.prober.CheckAll(opCtx, targets)
	o.setProbe(p1)
	if opCtx.Err() != nil {
		o.finishCanceled()
		return opCtx.Err()
	}
	if p1.OK {
		o.log("info", "Aşama 1 başarılı: Şifreli DNS ile erişim sağlandı.")
		o.setStatus(model.StateConnected, model.StageDNS, "", "Bağlı · Şifreli DNS", "")
		return nil
	}
	o.log("warn", "Aşama 1 tek başına yetmedi, Aşama 2 deneniyor.")

	// --- Stage 2: DPI (Zapret) with Stage 1 still active ---
	if o.dpi.HasBinaries() {
		order := o.presetOrder()
		for _, preset := range order {
			if opCtx.Err() != nil {
				_ = o.dpi.Stop(context.Background())
				o.finishCanceled()
				return opCtx.Err()
			}
			o.setStatus(model.StateConnecting, model.StageDPI, preset.ID,
				fmt.Sprintf("Aşama 2: Zapret deneniyor (%s)...", preset.Name), "")
			o.log("info", fmt.Sprintf("DPI profili deneniyor: %s", preset.Name))

			if err := o.dpi.Start(opCtx, preset.ID); err != nil {
				o.log("warn", fmt.Sprintf("%s başlatılamadı: %v", preset.Name, err))
				_ = o.dpi.Stop(context.Background())
				continue
			}

			p2 := o.prober.CheckAll(opCtx, targets)
			o.setProbe(p2)
			if opCtx.Err() != nil {
				_ = o.dpi.Stop(context.Background())
				o.finishCanceled()
				return opCtx.Err()
			}
			if p2.OK {
				o.log("info", fmt.Sprintf("Aşama 2 başarılı: %s", preset.Name))
				o.setStatus(model.StateConnected, model.StageDPI, preset.ID,
					fmt.Sprintf("Bağlı · Zapret (%s)", preset.Name), "")
				return nil
			}
			// Cleanly stop before trying the next preset.
			_ = o.dpi.Stop(context.Background())
		}
		o.log("warn", "Hiçbir Zapret profili erişim sağlamadı, Aşama 3 deneniyor.")
	} else {
		o.log("warn", "Zapret bileşenleri eksik, Aşama 2 atlandı.")
	}

	// Ensure Stage 2 is completely stopped before starting Stage 3.
	_ = o.dpi.Stop(context.Background())

	// --- Stage 3: Cloudflare WARP ---
	if !o.warp.IsInstalled() {
		msg := "Şifreli DNS ve DPI yetmedi; Aşama 3 için Cloudflare WARP kurulu değil."
		o.log("warn", msg)
		o.setError(msg)
		return warp.ErrNotInstalled
	}

	o.setStatus(model.StateConnecting, model.StageWARP, "", "Aşama 3: Cloudflare WARP bağlanıyor...", "")
	o.log("info", "Cloudflare WARP bağlantısı açılıyor.")
	if err := o.warp.Connect(opCtx); err != nil {
		if errors.Is(opCtx.Err(), context.Canceled) {
			_ = o.warp.Disconnect(context.Background())
			o.finishCanceled()
			return context.Canceled
		}
		o.log("error", fmt.Sprintf("WARP bağlanamadı: %v", err))
		o.setError(fmt.Sprintf("WARP hatası: %v", err))
		return err
	}

	p3 := o.prober.CheckAll(opCtx, targets)
	o.setProbe(p3)
	if opCtx.Err() != nil {
		_ = o.warp.Disconnect(context.Background())
		o.finishCanceled()
		return opCtx.Err()
	}
	if p3.OK {
		o.log("info", "Aşama 3 başarılı: Cloudflare WARP ile erişim sağlandı.")
		o.setStatus(model.StateConnected, model.StageWARP, "", "Bağlı · Cloudflare WARP", "")
		return nil
	}

	msg := "Üç aşama da denendi ancak hedef adreslere erişilemedi."
	o.log("error", msg)
	o.setError(msg)
	return errors.New(msg)
}

// ConnectStage activates a single user-selected stage while maintaining mutual exclusion.
func (o *Orchestrator) ConnectStage(parent context.Context, stage model.Stage, presetID string) error {
	if stage == model.StageNone {
		return o.Disconnect(parent)
	}

	opCtx, release, err := o.beginOp(parent, model.StateConnecting, "Seçilen aşama hazırlanıyor...")
	if err != nil {
		return err
	}
	defer release()

	targets := o.getTargets()

	switch stage {
	case model.StageDNS:
		_ = o.dpi.Stop(opCtx)
		_ = o.warp.Disconnect(opCtx)
		o.setStatus(model.StateConnecting, model.StageDNS, "", "Şifreli DNS uygulanıyor...", "")
		if err := o.dns.Apply(opCtx); err != nil {
			o.setError(fmt.Sprintf("Şifreli DNS hatası: %v", err))
			return err
		}
		p := o.prober.CheckAll(opCtx, targets)
		o.setProbe(p)
		o.log("info", "Aşama 1 (Şifreli DNS) elle etkinleştirildi.")
		msg := "Bağlı · Şifreli DNS"
		if !p.OK {
			msg = "Aktif · Şifreli DNS (bazı hedeflere erişilemedi)"
		}
		o.setStatus(model.StateConnected, model.StageDNS, "", msg, "")
		return nil

	case model.StageDPI:
		if presetID == "" {
			presetID = o.getPreferredPreset()
		}
		preset, pErr := dpi.GetPreset(presetID)
		if pErr != nil {
			o.setError(pErr.Error())
			return pErr
		}
		// Never run WARP and Zapret together.
		_ = o.warp.Disconnect(opCtx)
		if !o.dns.IsApplied(opCtx) {
			if err := o.dns.Apply(opCtx); err != nil {
				o.setError(fmt.Sprintf("Şifreli DNS hatası: %v", err))
				return err
			}
		}
		o.setStatus(model.StateConnecting, model.StageDPI, preset.ID,
			fmt.Sprintf("Zapret başlatılıyor (%s)...", preset.Name), "")
		if err := o.dpi.Start(opCtx, preset.ID); err != nil {
			o.log("error", fmt.Sprintf("DPI başlatılamadı: %v", err))
			o.setError(fmt.Sprintf("Zapret hatası: %v", err))
			return err
		}
		p := o.prober.CheckAll(opCtx, targets)
		o.setProbe(p)
		o.log("info", fmt.Sprintf("Aşama 2 (%s) elle etkinleştirildi.", preset.Name))
		msg := fmt.Sprintf("Bağlı · Zapret (%s)", preset.Name)
		if !p.OK {
			msg = fmt.Sprintf("Aktif · Zapret (%s, bazı hedeflere erişilemedi)", preset.Name)
		}
		o.setStatus(model.StateConnected, model.StageDPI, preset.ID, msg, "")
		return nil

	case model.StageWARP:
		// Strictly stop DPI before opening WARP tunnel.
		_ = o.dpi.Stop(opCtx)
		if !o.warp.IsInstalled() {
			o.setError(warp.ErrNotInstalled.Error())
			return warp.ErrNotInstalled
		}
		o.setStatus(model.StateConnecting, model.StageWARP, "", "Cloudflare WARP bağlanıyor...", "")
		if err := o.warp.Connect(opCtx); err != nil {
			o.log("error", fmt.Sprintf("WARP bağlanamadı: %v", err))
			o.setError(fmt.Sprintf("WARP hatası: %v", err))
			return err
		}
		p := o.prober.CheckAll(opCtx, targets)
		o.setProbe(p)
		o.log("info", "Aşama 3 (Cloudflare WARP) elle etkinleştirildi.")
		msg := "Bağlı · Cloudflare WARP"
		if !p.OK {
			msg = "Aktif · Cloudflare WARP (bazı hedeflere erişilemedi)"
		}
		o.setStatus(model.StateConnected, model.StageWARP, "", msg, "")
		return nil

	default:
		err := fmt.Errorf("geçersiz aşama: %s", stage)
		o.setError(err.Error())
		return err
	}
}

// Disconnect stops any active stage cleanly and restores original DNS.
func (o *Orchestrator) Disconnect(parent context.Context) error {
	opCtx, release, err := o.beginOp(parent, model.StateDisconnecting, "Bağlantı kapatılıyor...")
	if err != nil {
		return err
	}
	defer release()

	errs := o.teardownAll(opCtx)
	if len(errs) > 0 {
		msg := strings.Join(errs, "; ")
		o.log("warn", fmt.Sprintf("Kapatma sırasında uyarı: %s", msg))
		o.setError(msg)
		return errors.New(msg)
	}
	o.log("info", "Tüm aşamalar kapatıldı, DNS geri yüklendi.")
	o.setStatus(model.StateIdle, model.StageNone, "", "Hazır", "")
	return nil
}

// ResetAll forces best-effort cleanup of all 3 stages without short-circuiting on errors.
// It also cancels any in-flight connect operation first.
func (o *Orchestrator) ResetAll(parent context.Context) error {
	// Cancel any running connect operation and wait briefly for lock release.
	o.CancelActive()

	var (
		opCtx   context.Context
		release func()
		err     error
	)
	for i := 0; i < 40; i++ {
		opCtx, release, err = o.beginOp(parent, model.StateDisconnecting, "Ayarlar sıfırlanıyor...")
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer release()

	errs := o.teardownAll(opCtx)
	if len(errs) > 0 {
		msg := strings.Join(errs, "; ")
		o.log("warn", fmt.Sprintf("Sıfırlama uyarıları: %s", msg))
		o.setError(msg)
		return errors.New(msg)
	}
	o.log("info", "Tüm ağ ayarları varsayılana sıfırlandı.")
	o.setStatus(model.StateIdle, model.StageNone, "", "Ayarlar sıfırlandı", "")
	return nil
}

// RunProbe performs a manual reachability check without changing active stages.
func (o *Orchestrator) RunProbe(ctx context.Context) model.ProbeSummary {
	p := o.prober.CheckAll(ctx, o.getTargets())
	o.setProbe(p)
	return p
}

// AddLog appends a structured log entry and notifies listeners.
func (o *Orchestrator) AddLog(level, message string) {
	o.log(level, message)
}

func (o *Orchestrator) teardownAll(ctx context.Context) []string {
	var errs []string
	if o.dpi != nil {
		if err := o.dpi.Stop(ctx); err != nil {
			errs = append(errs, "DPI: "+err.Error())
		}
	}
	if o.warp != nil {
		if err := o.warp.Disconnect(ctx); err != nil {
			errs = append(errs, "WARP: "+err.Error())
		}
	}
	if o.dns != nil {
		if err := o.dns.Restore(ctx); err != nil {
			errs = append(errs, "DNS: "+err.Error())
		}
	}
	return errs
}

func (o *Orchestrator) beginOp(parent context.Context, state model.AppState, msg string) (context.Context, func(), error) {
	o.mu.Lock()
	if o.busy {
		o.mu.Unlock()
		return nil, nil, ErrBusy
	}
	opCtx, cancel := context.WithCancel(parent)
	o.busy = true
	o.cancelOp = cancel
	o.snapshot.State = state
	o.snapshot.Message = msg
	o.snapshot.LastError = ""
	o.refreshCapsLocked()
	snap := cloneSnapshot(o.snapshot)
	cb := o.onChange
	o.mu.Unlock()

	if cb != nil {
		cb(snap)
	}

	release := func() {
		cancel()
		o.mu.Lock()
		o.busy = false
		o.cancelOp = nil
		o.refreshCapsLocked()
		snap := cloneSnapshot(o.snapshot)
		cb := o.onChange
		o.mu.Unlock()
		if cb != nil {
			cb(snap)
		}
	}
	return opCtx, release, nil
}

func (o *Orchestrator) presetOrder() []model.DPIPreset {
	all := dpi.AllPresets()
	pref := o.getPreferredPreset()
	ordered := make([]model.DPIPreset, 0, len(all))
	for _, p := range all {
		if p.ID == pref {
			ordered = append(ordered, p)
			break
		}
	}
	for _, p := range all {
		if p.ID != pref {
			ordered = append(ordered, p)
		}
	}
	return ordered
}

func (o *Orchestrator) getTargets() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]string, len(o.settings.ProbeTargets))
	copy(out, o.settings.ProbeTargets)
	return out
}

func (o *Orchestrator) getPreferredPreset() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.settings.PreferredPresetID == "" {
		return "tr-genel"
	}
	return o.settings.PreferredPresetID
}

func (o *Orchestrator) finishCanceled() {
	o.log("info", "İşlem iptal edildi.")
	o.setStatus(model.StateIdle, model.StageNone, "", "İptal edildi", "")
}

func (o *Orchestrator) setError(errMsg string) {
	o.setStatus(model.StateError, model.StageNone, "", errMsg, errMsg)
}

func (o *Orchestrator) setStatus(state model.AppState, stage model.Stage, presetID, msg, lastErr string) {
	o.mu.Lock()
	o.snapshot.State = state
	o.snapshot.ActiveStage = stage
	o.snapshot.ActivePresetID = presetID
	o.snapshot.Message = msg
	o.snapshot.LastError = lastErr
	o.refreshCapsLocked()
	snap := cloneSnapshot(o.snapshot)
	cb := o.onChange
	o.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (o *Orchestrator) setProbe(p model.ProbeSummary) {
	o.mu.Lock()
	o.snapshot.Probe = p
	snap := cloneSnapshot(o.snapshot)
	cb := o.onChange
	o.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (o *Orchestrator) log(level, message string) {
	entry := model.LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Level:     level,
		Message:   message,
	}
	o.mu.Lock()
	o.snapshot.Logs = append(o.snapshot.Logs, entry)
	if len(o.snapshot.Logs) > maxLogs {
		excess := len(o.snapshot.Logs) - maxLogs
		o.snapshot.Logs = append([]model.LogEntry(nil), o.snapshot.Logs[excess:]...)
	}
	snap := cloneSnapshot(o.snapshot)
	cb := o.onChange
	o.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (o *Orchestrator) refreshCapsLocked() {
	if o.isAdmin != nil {
		o.snapshot.IsAdmin = o.isAdmin()
	}
	if o.dns != nil {
		o.snapshot.DNSReady = true
		o.snapshot.DNSMode = o.dns.Mode()
	}
	if o.dpi != nil {
		o.snapshot.DPIBinariesReady = o.dpi.HasBinaries()
	}
	if o.warp != nil {
		o.snapshot.WARPInstalled = o.warp.IsInstalled()
		o.snapshot.WARPGuide = o.warp.InstallGuide()
	}
}

func cloneSnapshot(in model.StatusSnapshot) model.StatusSnapshot {
	out := in
	if in.Logs != nil {
		out.Logs = make([]model.LogEntry, len(in.Logs))
		copy(out.Logs, in.Logs)
	}
	if in.Probe.Targets != nil {
		out.Probe.Targets = make([]model.TargetResult, len(in.Probe.Targets))
		copy(out.Probe.Targets, in.Probe.Targets)
	}
	return out
}
