// Password + code sign-in: what the screen shows after each answer.

import { ApiError } from '../api/client';

export type PasswordView =
  | { kind: 'open' }
  | { kind: 'wrong'; triesLeft: number | null }
  | { kind: 'paused'; until: number }
  | { kind: 'busy' }
  | { kind: 'failed' };

export const PAUSE_MINUTES = 15;

/** The view after a failed sign-in. */
export function viewAfterError(err: unknown, nowMs: number): PasswordView {
  if (err instanceof ApiError) {
    // A `wrong` without triesLeft wasn't counted (sign-in changed mid-request).
    if (err.code === 'wrong') return { kind: 'wrong', triesLeft: err.triesLeft ?? null };
    if (err.code === 'paused') return { kind: 'paused', until: nowMs + (err.retryAfterSeconds ?? PAUSE_MINUTES * 60) * 1000 };
    if (err.code === 'busy') return { kind: 'busy' };
  }
  return { kind: 'failed' };
}

/** A pause the device state reported wins over a stale view; an ended pause opens again. */
export function viewAt(view: PasswordView, nowMs: number, serverPauseUntil?: number): PasswordView {
  if (serverPauseUntil !== undefined && serverPauseUntil > nowMs) {
    if (view.kind !== 'paused' || view.until < serverPauseUntil) return { kind: 'paused', until: serverPauseUntil };
  }
  if (view.kind === 'paused' && view.until <= nowMs) return { kind: 'open' };
  return view;
}

/** The line under the code boxes after a wrong try. */
export function wrongMessage(triesLeft: number | null): string {
  if (triesLeft === null) return "That didn't match. Try again.";
  if (triesLeft <= 0) return `That didn't match. Sign-in pauses for ${PAUSE_MINUTES} minutes.`;
  const tries = triesLeft === 1 ? '1 more try' : `${triesLeft} more tries`;
  return `That didn't match. ${tries}, then sign-in pauses for ${PAUSE_MINUTES} minutes.`;
}

export const pausedMessage =
  'Five wrong tries in a row, so password sign-in rests for 15 minutes. Your passkey still works.';

export function canSubmitPassword(password: string, code: string): boolean {
  return password.length > 0 && /^\d{6}$/.test(code);
}
