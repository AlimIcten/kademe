export type Stage = 'none' | 'dns' | 'dpi' | 'warp';

export type AppState =
  | 'idle'
  | 'connecting'
  | 'connected'
  | 'disconnecting'
  | 'error';

export interface TargetResult {
  host: string;
  reachable: boolean;
  latencyMs: number;
  resolvedIp?: string;
  error?: string;
}

export interface ProbeSummary {
  ok: boolean;
  targets: TargetResult[];
  checkedAt: string;
}

export interface DPIPreset {
  id: string;
  name: string;
  description: string;
}

export interface Settings {
  preferredPresetId: string;
  autoStart: boolean;
  minimizeToTray: boolean;
  theme: 'dark' | 'light';
  probeTargets: string[];
  customZapretDir: string;
}

export interface LogEntry {
  timestamp: string;
  level: 'info' | 'warn' | 'error' | string;
  message: string;
}

export interface StatusSnapshot {
  state: AppState;
  activeStage: Stage;
  activePresetId: string;
  dnsMode: string;
  message: string;
  lastError?: string;
  probe: ProbeSummary;
  os: string;
  isAdmin: boolean;
  dnsReady: boolean;
  dpiBinariesReady: boolean;
  warpInstalled: boolean;
  warpGuide?: string;
  logs: LogEntry[];
}
