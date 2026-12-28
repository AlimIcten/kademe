import './style.css';
import type { DPIPreset, Settings, Stage, StatusSnapshot } from './types';
import { getBackend, onStatusChanged } from './wails';

const root = document.getElementById('app')!;

let status: StatusSnapshot = {
  state: 'idle',
  activeStage: 'none',
  activePresetId: '',
  dnsMode: '',
  message: 'Hazır',
  probe: { ok: false, targets: [], checkedAt: '' },
  os: 'linux',
  isAdmin: false,
  dnsReady: true,
  dpiBinariesReady: false,
  warpInstalled: false,
  logs: [],
};

let settings: Settings = {
  preferredPresetId: 'tr-genel',
  autoStart: false,
  minimizeToTray: true,
  theme: 'dark',
  probeTargets: ['discord.com:443', 'www.roblox.com:443'],
  customZapretDir: '',
};

let presets: DPIPreset[] = [
  { id: 'tr-genel', name: 'Türkiye Genel', description: 'Dengeli multisplit ve badseq' },
  { id: 'tr-tt', name: 'Türk Telekom', description: 'TTL ve badseq profili' },
  { id: 'tr-superonline', name: 'Superonline', description: 'Disorder2 ve sahte TTL' },
  { id: 'tr-alt', name: 'Alternatif / Kablonet', description: 'Yalın multisplit' },
];

let logsOpen = false;
let resetConfirmTimer: number | null = null;
let resetConfirmArmed = false;
let probing = false;
let installingZapret = false;
let installingWarp = false;
let inlineError = '';

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function applyTheme(theme: 'dark' | 'light'): void {
  document.documentElement.setAttribute('data-theme', theme);
}

function formatOS(os: string): string {
  if (os === 'windows') return 'Windows';
  if (os === 'linux') return 'Linux';
  return os;
}

function stateLabel(): string {
  switch (status.state) {
    case 'connected':
      return 'Bağlı';
    case 'connecting':
      return 'Bağlanıyor';
    case 'disconnecting':
      return 'Kapatılıyor';
    case 'error':
      return 'Hata';
    default:
      return 'Kapalı';
  }
}

function mainButtonText(): string {
  if (status.state === 'connected') return 'Bağlantıyı Kes';
  if (status.state === 'connecting') return 'İptal Et';
  if (status.state === 'disconnecting') return 'Kapatılıyor...';
  return 'Bağlan';
}

function mainButtonClass(): string {
  if (status.state === 'connected') return 'primary-btn connected';
  if (status.state === 'connecting' || status.state === 'disconnecting') return 'primary-btn busy';
  return 'primary-btn';
}

function isBusy(): boolean {
  return status.state === 'connecting' || status.state === 'disconnecting';
}

function stageCardClass(stage: Stage): string {
  if (status.state === 'connected' && status.activeStage === stage) return 'stage-card active';
  if (status.state === 'connecting' && status.activeStage === stage) return 'stage-card working';
  return 'stage-card';
}

function render(): void {
  applyTheme(settings.theme);

  const probeTargets =
    status.probe?.targets && status.probe.targets.length > 0
      ? status.probe.targets
      : settings.probeTargets.map((t) => ({
          host: t.split(':')[0],
          reachable: false,
          latencyMs: 0,
          error: '',
        }));

  const hasProbeRun = Boolean(status.probe?.checkedAt && status.probe.targets?.length > 0);
  const messageText = inlineError || status.message || 'Hazır';
  const isErrorMsg = Boolean(inlineError || status.state === 'error');
  const showWinElevation = status.os === 'windows' && !status.isAdmin;

  root.innerHTML = `
    <div class="shell">
      <header class="topbar">
        <div class="brand">
          <div class="brand-mark" aria-hidden="true">
            <span></span><span></span><span></span>
          </div>
          <h1>Engel Aşıcı</h1>
        </div>
        <div class="topbar-right">
          <span class="os-badge">${escapeHtml(formatOS(status.os))}</span>
          <button class="icon-btn" id="theme-btn" title="${settings.theme === 'dark' ? 'Açık tema' : 'Koyu tema'}" aria-label="Tema değiştir">
            ${
              settings.theme === 'dark'
                ? `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`
                : `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>`
            }
          </button>
        </div>
      </header>

      <section class="hero">
        <div class="hero-main">
          <div class="status-block">
            <div class="status-line">
              <span class="dot ${status.state}"></span>
              <span>${stateLabel()}</span>
            </div>
            <div class="status-msg ${isErrorMsg ? 'error' : ''}" title="${escapeHtml(messageText)}">${escapeHtml(messageText)}</div>
          </div>
          <button class="${mainButtonClass()}" id="main-btn" ${status.state === 'disconnecting' ? 'disabled' : ''}>
            ${mainButtonText()}
          </button>
        </div>
        <div class="probe-row">
          <div class="chips">
            ${probeTargets
              .map((t) => {
                const cls = !hasProbeRun ? 'chip' : t.reachable ? 'chip ok' : 'chip fail';
                const extra = hasProbeRun && t.reachable ? ` · ${t.latencyMs}ms` : '';
                return `<span class="${cls}" title="${escapeHtml(t.error ?? '')}"><span class="chip-dot"></span>${escapeHtml(t.host)}${extra}</span>`;
              })
              .join('')}
          </div>
          <button class="text-btn" id="probe-btn" ${probing || isBusy() ? 'disabled' : ''}>
            ${probing ? 'Test...' : 'Test Et'}
          </button>
        </div>
      </section>

      ${
        showWinElevation
          ? `
        <div class="notice-bar">
          <span>DNS ve DPI için yönetici izni gerekiyor.</span>
          <button class="small-btn" id="elevate-btn">Yetki Ver</button>
        </div>`
          : ''
      }

      <div class="section-label">Aşamalar</div>
      <section class="stages">
        <!-- Stage 1 -->
        <div class="${stageCardClass('dns')}">
          <div class="stage-head">
            <div class="stage-info">
              <div class="stage-title"><span class="stage-num">1</span>Şifreli DNS</div>
              <div class="stage-sub">${escapeHtml(status.dnsMode || 'Cloudflare DoH / DoT')}</div>
            </div>
            <div class="stage-actions">
              <button class="small-btn" data-stage="dns" ${isBusy() ? 'disabled' : ''}>
                ${status.state === 'connected' && status.activeStage === 'dns' ? 'Aktif' : 'Seç'}
              </button>
            </div>
          </div>
        </div>

        <!-- Stage 2 -->
        <div class="${stageCardClass('dpi')}">
          <div class="stage-head">
            <div class="stage-info">
              <div class="stage-title"><span class="stage-num">2</span>DPI Aşma (Zapret)</div>
              <div class="stage-sub">
                ${status.dpiBinariesReady ? 'Hazır · Şifreli DNS ile çalışır' : 'Zapret bileşeni eksik'}
              </div>
            </div>
            <div class="stage-actions">
              ${
                !status.dpiBinariesReady && status.os === 'windows'
                  ? `<button class="small-btn" id="zapret-dl-btn" ${installingZapret || isBusy() ? 'disabled' : ''}>${installingZapret ? 'İniyor...' : 'Zapret İndir'}</button>`
                  : `<button class="small-btn" data-stage="dpi" ${isBusy() || !status.dpiBinariesReady ? 'disabled' : ''}>${status.state === 'connected' && status.activeStage === 'dpi' ? 'Aktif' : 'Seç'}</button>`
              }
            </div>
          </div>
          <div class="stage-extra">
            <select class="preset-select" id="preset-select" ${isBusy() ? 'disabled' : ''}>
              ${presets
                .map(
                  (p) =>
                    `<option value="${escapeHtml(p.id)}" ${p.id === settings.preferredPresetId ? 'selected' : ''}>${escapeHtml(p.name)}</option>`,
                )
                .join('')}
            </select>
          </div>
        </div>

        <!-- Stage 3 -->
        <div class="${stageCardClass('warp')}">
          <div class="stage-head">
            <div class="stage-info">
              <div class="stage-title"><span class="stage-num">3</span>Cloudflare WARP</div>
              <div class="stage-sub">
                ${status.warpInstalled ? 'Kurulu · MASQUE öncelikli tünel' : 'Kurulu değil'}
              </div>
            </div>
            <div class="stage-actions">
              ${
                status.warpInstalled
                  ? `<button class="small-btn" data-stage="warp" ${isBusy() ? 'disabled' : ''}>${status.state === 'connected' && status.activeStage === 'warp' ? 'Aktif' : 'Seç'}</button>`
                  : status.os === 'windows'
                    ? `<button class="small-btn" id="warp-install-btn" ${installingWarp || isBusy() ? 'disabled' : ''}>${installingWarp ? 'Kuruluyor...' : "WARP'ı Kur"}</button>`
                    : `<span class="hint-line">Paket yöneticisi</span>`
              }
            </div>
          </div>
          ${
            !status.warpInstalled && status.os !== 'windows' && status.warpGuide
              ? `<div class="stage-extra"><span class="hint-line">${escapeHtml(status.warpGuide)}</span></div>`
              : ''
          }
        </div>
      </section>

      <section class="footer-card">
        <div class="toggles">
          <label class="toggle">
            <input type="checkbox" id="autostart-chk" ${settings.autoStart ? 'checked' : ''} />
            <span>Başlangıçta aç</span>
          </label>
          <label class="toggle">
            <input type="checkbox" id="tray-chk" ${settings.minimizeToTray ? 'checked' : ''} />
            <span>Tepsiye küçült</span>
          </label>
        </div>
        <button class="reset-btn ${resetConfirmArmed ? 'confirm' : ''}" id="reset-btn" ${status.state === 'disconnecting' ? 'disabled' : ''}>
          ${resetConfirmArmed ? 'Emin misin?' : 'Ayarları Sıfırla'}
        </button>
      </section>

      <section class="logs-section">
        <button class="logs-toggle" id="logs-toggle">
          <span>Günlük (${status.logs.length})</span>
          <span>${logsOpen ? 'Gizle' : 'Göster'}</span>
        </button>
        ${
          logsOpen
            ? `<div class="logs-box" id="logs-box">
                ${
                  status.logs.length === 0
                    ? `<div class="log-row"><span class="log-msg">Henüz kayıt yok.</span></div>`
                    : [...status.logs]
                        .reverse()
                        .map(
                          (l) =>
                            `<div class="log-row ${escapeHtml(l.level)}"><span class="log-ts">${escapeHtml(l.timestamp)}</span><span class="log-msg">${escapeHtml(l.message)}</span></div>`,
                        )
                        .join('')
                }
              </div>`
            : ''
        }
      </section>
    </div>
  `;

  bindEvents();
}

function bindEvents(): void {
  const api = getBackend();

  document.getElementById('theme-btn')?.addEventListener('click', async () => {
    settings = { ...settings, theme: settings.theme === 'dark' ? 'light' : 'dark' };
    render();
    if (api) {
      try {
        await api.SaveSettings(settings);
      } catch {
        // Ignore transient save error
      }
    }
  });

  document.getElementById('main-btn')?.addEventListener('click', async () => {
    if (!api) return;
    inlineError = '';
    try {
      if (status.state === 'connected') {
        await api.Disconnect();
      } else if (status.state === 'connecting') {
        await api.Cancel();
      } else {
        await api.ConnectAuto();
      }
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
      render();
    }
  });

  document.getElementById('probe-btn')?.addEventListener('click', async () => {
    if (!api) return;
    probing = true;
    inlineError = '';
    render();
    try {
      const p = await api.RunProbe();
      status = { ...status, probe: p };
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
    } finally {
      probing = false;
      render();
    }
  });

  document.getElementById('elevate-btn')?.addEventListener('click', async () => {
    if (!api) return;
    try {
      await api.Elevate();
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
      render();
    }
  });

  document.querySelectorAll<HTMLButtonElement>('[data-stage]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      if (!api) return;
      const stage = btn.dataset.stage as Stage;
      inlineError = '';
      try {
        await api.ConnectStage(stage, settings.preferredPresetId);
      } catch (err) {
        inlineError = err instanceof Error ? err.message : String(err);
        render();
      }
    });
  });

  document.getElementById('preset-select')?.addEventListener('change', async (ev) => {
    const val = (ev.target as HTMLSelectElement).value;
    settings = { ...settings, preferredPresetId: val };
    if (api) {
      try {
        await api.SaveSettings(settings);
      } catch {
        // Non-fatal
      }
    }
  });

  document.getElementById('zapret-dl-btn')?.addEventListener('click', async () => {
    if (!api) return;
    installingZapret = true;
    inlineError = '';
    render();
    try {
      await api.EnsureZapret();
      status = await api.GetStatus();
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
    } finally {
      installingZapret = false;
      render();
    }
  });

  document.getElementById('warp-install-btn')?.addEventListener('click', async () => {
    if (!api) return;
    installingWarp = true;
    inlineError = '';
    render();
    try {
      await api.InstallWARP();
      status = await api.GetStatus();
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
    } finally {
      installingWarp = false;
      render();
    }
  });

  document.getElementById('autostart-chk')?.addEventListener('change', async (ev) => {
    const checked = (ev.target as HTMLInputElement).checked;
    const prev = settings.autoStart;
    settings = { ...settings, autoStart: checked };
    if (api) {
      try {
        await api.SaveSettings(settings);
      } catch (err) {
        settings = { ...settings, autoStart: prev };
        inlineError = err instanceof Error ? err.message : String(err);
        render();
      }
    }
  });

  document.getElementById('tray-chk')?.addEventListener('change', async (ev) => {
    const checked = (ev.target as HTMLInputElement).checked;
    settings = { ...settings, minimizeToTray: checked };
    if (api) {
      try {
        await api.SaveSettings(settings);
      } catch {
        // Ignore
      }
    }
  });

  document.getElementById('reset-btn')?.addEventListener('click', async () => {
    if (!resetConfirmArmed) {
      resetConfirmArmed = true;
      render();
      if (resetConfirmTimer) window.clearTimeout(resetConfirmTimer);
      resetConfirmTimer = window.setTimeout(() => {
        resetConfirmArmed = false;
        render();
      }, 3500);
      return;
    }

    if (resetConfirmTimer) {
      window.clearTimeout(resetConfirmTimer);
      resetConfirmTimer = null;
    }
    resetConfirmArmed = false;
    inlineError = '';
    render();

    if (!api) return;
    try {
      await api.ResetAll();
    } catch (err) {
      inlineError = err instanceof Error ? err.message : String(err);
      render();
    }
  });

  document.getElementById('logs-toggle')?.addEventListener('click', () => {
    logsOpen = !logsOpen;
    render();
  });
}

async function init(): Promise<void> {
  render();
  const api = getBackend();
  if (!api) {
    return;
  }

  onStatusChanged((snap) => {
    status = snap;
    if (snap.state === 'connected') {
      inlineError = '';
    }
    render();
  });

  try {
    const [initialSettings, initialPresets, initialStatus] = await Promise.all([
      api.GetSettings(),
      api.GetPresets(),
      api.GetStatus(),
    ]);
    settings = initialSettings;
    if (initialPresets?.length) {
      presets = initialPresets;
    }
    status = initialStatus;
  } catch (err) {
    inlineError = err instanceof Error ? err.message : String(err);
  }
  render();
}

void init();
