// The first-time setup flow as a plain state machine:
//   code → passkey (or skip) → password → authenticator → done.
// The hook in hooks.ts drives it with API calls; screens only render it.

import { ApiError } from '../api/client';

export type SetupStep = 'code' | 'passkey' | 'password' | 'authenticator' | 'done';

export interface SetupState {
  step: SetupStep;
  passkey: 'none' | 'created' | 'skipped';
  /** When the server's setup window closes (ms), once a code is redeemed. */
  expiresAt?: number;
  /** The authenticator secret; kept in memory only, never persisted. */
  totp?: { uri: string; secret: string };
  error?: SetupError;
}

export type SetupError =
  | 'invalid_code' // setup code wrong, used or expired
  | 'window_closed' // the 15-minute window ran out: start again with a new code
  | 'passkey_failed'
  | 'weak_password'
  | 'wrong_code' // authenticator code didn't match
  | 'busy'
  | 'failed';

export type SetupEvent =
  | { type: 'redeemed'; expiresAt: number }
  | { type: 'passkeyCreated' }
  | { type: 'passkeySkipped' }
  | { type: 'passwordSet' }
  | { type: 'totpIssued'; uri: string; secret: string }
  | { type: 'confirmed' }
  | { type: 'back' }
  | { type: 'failed'; error: SetupError }
  | { type: 'clearError' }
  | { type: 'tick'; now: number };

export const initialSetup: SetupState = { step: 'code', passkey: 'none' };

export function setupReducer(s: SetupState, e: SetupEvent): SetupState {
  switch (e.type) {
    case 'redeemed':
      return { step: 'passkey', passkey: 'none', expiresAt: e.expiresAt };
    case 'passkeyCreated':
      return s.step === 'passkey' ? { ...s, step: 'password', passkey: 'created', error: undefined } : s;
    case 'passkeySkipped':
      return s.step === 'passkey'
        ? { ...s, step: 'password', passkey: s.passkey === 'created' ? 'created' : 'skipped', error: undefined }
        : s;
    case 'passwordSet':
      return s.step === 'password' ? { ...s, step: 'authenticator', error: undefined } : s;
    case 'totpIssued':
      return s.step === 'authenticator' ? { ...s, totp: { uri: e.uri, secret: e.secret } } : s;
    case 'confirmed':
      return s.step === 'authenticator' ? { ...s, step: 'done', totp: undefined, error: undefined } : s;
    case 'back':
      if (s.step === 'password') return { ...s, step: 'passkey', error: undefined };
      if (s.step === 'authenticator') return { ...s, step: 'password', totp: undefined, error: undefined };
      return s;
    case 'failed':
      if (e.error === 'window_closed') return { ...initialSetup, error: 'window_closed' };
      return { ...s, error: e.error };
    case 'clearError':
      return s.error ? { ...s, error: undefined } : s;
    case 'tick':
      if (s.step !== 'code' && s.step !== 'done' && s.expiresAt !== undefined && s.expiresAt <= e.now) {
        return { ...initialSetup, error: 'window_closed' };
      }
      return s;
  }
}

/** Maps an API error from a setup call to the error the screen shows. */
export function setupErrorFrom(err: unknown, step: SetupStep): SetupError {
  if (err instanceof ApiError) {
    switch (err.code) {
      case 'invalid_code':
        return 'invalid_code';
      case 'no_setup':
      case 'step_missing':
        return 'window_closed';
      case 'passkey_failed':
        return 'passkey_failed';
      case 'weak_password':
        return 'weak_password';
      case 'wrong':
        return step === 'authenticator' ? 'wrong_code' : 'failed';
      case 'busy':
        return 'busy';
    }
  }
  return 'failed';
}

/** The step header: "1 of 3" for passkey, password and authenticator. */
export function setupProgress(step: SetupStep): { index: number; of: number } | null {
  const i = ['passkey', 'password', 'authenticator'].indexOf(step);
  return i < 0 ? null : { index: i + 1, of: 3 };
}

/** Steps with a back arrow (the passkey step is first, so it has none). */
export function canGoBack(step: SetupStep): boolean {
  return step === 'password' || step === 'authenticator';
}

// ---- persistence (sessionStorage on the web): survive a reload mid-setup ----

export function serializeSetup(s: SetupState): string {
  const { totp: _secret, error: _error, ...rest } = s;
  return JSON.stringify(rest);
}

export function restoreSetup(raw: string | null, nowMs: number): SetupState {
  if (!raw) return initialSetup;
  try {
    const v = JSON.parse(raw) as Partial<SetupState>;
    const steps: SetupStep[] = ['code', 'passkey', 'password', 'authenticator', 'done'];
    if (!v.step || !steps.includes(v.step)) return initialSetup;
    if (v.step === 'done') return initialSetup;
    if (v.step !== 'code' && (v.expiresAt === undefined || v.expiresAt <= nowMs)) return initialSetup;
    const passkey = v.passkey === 'created' || v.passkey === 'skipped' ? v.passkey : 'none';
    return { step: v.step, passkey, expiresAt: v.expiresAt };
  } catch {
    return initialSetup;
  }
}

// ---- password rules on the "Set a password" screen ----

/** The screen's copy says "At least 12 characters"; the server accepts 10–256. */
export const MIN_PASSWORD = 12;
export const MAX_PASSWORD = 256;

export interface PasswordCheck {
  length: number;
  longEnough: boolean;
  matches: boolean;
  /** Show "These two don't match yet." */
  showMismatch: boolean;
  canContinue: boolean;
}

/** Characters as the server counts them (code points). */
export function passwordLength(pw: string): number {
  return [...pw].length;
}

export function checkPassword(pw: string, repeat: string, repeatTouched: boolean): PasswordCheck {
  const length = passwordLength(pw);
  const longEnough = length >= MIN_PASSWORD && length <= MAX_PASSWORD;
  const matches = pw === repeat;
  const showMismatch = repeat.length > 0 && !matches && (repeatTouched || !pw.startsWith(repeat));
  return { length, longEnough, matches, showMismatch, canContinue: longEnough && matches };
}

export const setupMessages: Record<SetupError, string> = {
  invalid_code: 'That code didn\'t work. Codes last 10 minutes; run the command again for a new one.',
  window_closed: 'Setup timed out. Run erid auth setup again for a new code.',
  passkey_failed: 'That passkey couldn\'t be created. Try again, or skip for now.',
  weak_password: 'Use at least 12 characters.',
  wrong_code: 'That code didn\'t match. Try the next one; if it keeps failing, check the phone\'s clock.',
  busy: 'The server is busy. Try again in a moment.',
  failed: 'Something went wrong. Try again.',
};
