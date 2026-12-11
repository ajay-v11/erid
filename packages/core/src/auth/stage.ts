import type { DeviceState } from '../api/client';

/**
 * Where this client is in the sign-in journey, from GET /api/auth/device.
 * `null` state means the server doesn't know this device (401 no_device).
 */
export type Stage =
  | { kind: 'loading' }
  | { kind: 'unpaired'; state: DeviceState | null }
  | { kind: 'setup' }
  | { kind: 'signedOut'; pausedUntil?: number }
  | { kind: 'signedIn' };

export type StageKind = Stage['kind'];

export function stageFrom(state: DeviceState | null | undefined): Stage {
  if (state === undefined) return { kind: 'loading' };
  if (state === null || state.status !== 'paired') return { kind: 'unpaired', state };
  if (state.setupNeeded) return { kind: 'setup' };
  if (state.signedIn) return { kind: 'signedIn' };
  return {
    kind: 'signedOut',
    pausedUntil: state.passwordPause ? Date.parse(state.passwordPause.until) : undefined,
  };
}

/** Where each stage lives in the app. Screens map these to routes. */
export type Place = 'pair' | 'setup' | 'signin' | 'home';

export function placeFor(stage: Stage): Place | null {
  switch (stage.kind) {
    case 'loading':
      return null;
    case 'unpaired':
      return 'pair';
    case 'setup':
      return 'setup';
    case 'signedOut':
      return 'signin';
    case 'signedIn':
      return 'home';
  }
}

/** The pairing screen should POST only when there is no device or its code expired. */
export function shouldRequestCode(state: DeviceState | null | undefined): boolean {
  return state === null || state?.status === 'expired';
}
