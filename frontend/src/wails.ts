import type { DPIPreset, ProbeSummary, Settings, Stage, StatusSnapshot } from './types';

interface WailsAppBridge {
  GetStatus(): Promise<StatusSnapshot>;
  GetSettings(): Promise<Settings>;
  GetPresets(): Promise<DPIPreset[]>;
  ConnectAuto(): Promise<void>;
  ConnectStage(stage: Stage, presetId: string): Promise<void>;
  Disconnect(): Promise<void>;
  Cancel(): Promise<void>;
  ResetAll(): Promise<void>;
  RunProbe(): Promise<ProbeSummary>;
  SaveSettings(settings: Settings): Promise<void>;
  EnsureZapret(): Promise<void>;
  InstallWARP(): Promise<void>;
  Elevate(): Promise<void>;
}

interface WailsRuntimeBridge {
  EventsOn(eventName: string, callback: (data: StatusSnapshot) => void): () => void;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBridge;
      };
    };
    runtime?: WailsRuntimeBridge;
  }
}

export function getBackend(): WailsAppBridge | null {
  return window.go?.main?.App ?? null;
}

export function onStatusChanged(cb: (snap: StatusSnapshot) => void): () => void {
  if (!window.runtime?.EventsOn) {
    return () => {};
  }
  return window.runtime.EventsOn('status:changed', cb);
}
