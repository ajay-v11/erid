import { describe, expect, it } from 'vitest';

// Sample passwords for the match checks, deliberately not credential-like.
const LONG = 'sample words for testing only';
const SHORT = 'sample words';
const NEAR = 'sample words for testing onlx';
import { ApiError } from '../api/client';
import {
  checkPassword,
  initialSetup,
  restoreSetup,
  serializeSetup,
  setupErrorFrom,
  setupProgress,
  setupReducer,
  type SetupEvent,
  type SetupState,
} from './setup';

const run = (events: SetupEvent[], from: SetupState = initialSetup) => events.reduce(setupReducer, from);
const T = 1_000_000;

describe('setup state machine', () => {
  it('walks code → passkey → password → authenticator → done', () => {
    const s = run([
      { type: 'redeemed', expiresAt: T + 900_000 },
      { type: 'passkeyCreated' },
      { type: 'passwordSet' },
      { type: 'totpIssued', uri: 'otpauth://totp/Erid', secret: 'ABCD' },
      { type: 'confirmed' },
    ]);
    expect(s.step).toBe('done');
    expect(s.passkey).toBe('created');
    expect(s.totp).toBeUndefined();
  });

  it('lets the passkey be skipped', () => {
    const s = run([{ type: 'redeemed', expiresAt: T + 1 }, { type: 'passkeySkipped' }]);
    expect(s).toMatchObject({ step: 'password', passkey: 'skipped' });
  });

  it('ignores events that do not belong to the current step', () => {
    const s = run([{ type: 'passwordSet' }, { type: 'confirmed' }, { type: 'passkeyCreated' }]);
    expect(s.step).toBe('code');
  });

  it('goes back from authenticator to password to passkey, dropping the secret', () => {
    let s = run([
      { type: 'redeemed', expiresAt: T + 1 },
      { type: 'passkeySkipped' },
      { type: 'passwordSet' },
      { type: 'totpIssued', uri: 'u', secret: 's' },
    ]);
    s = setupReducer(s, { type: 'back' });
    expect(s.step).toBe('password');
    expect(s.totp).toBeUndefined();
    s = setupReducer(s, { type: 'back' });
    expect(s.step).toBe('passkey');
    expect(setupReducer(s, { type: 'back' }).step).toBe('passkey');
  });

  it('keeps a created passkey when going back and skipping', () => {
    const s = run([
      { type: 'redeemed', expiresAt: T + 1 },
      { type: 'passkeyCreated' },
      { type: 'back' },
      { type: 'passkeySkipped' },
    ]);
    expect(s.passkey).toBe('created');
  });

  it('returns to the code step when the setup window closes', () => {
    const s = run([{ type: 'redeemed', expiresAt: T }, { type: 'tick', now: T + 1 }]);
    expect(s).toMatchObject({ step: 'code', error: 'window_closed' });
    const t = run([{ type: 'redeemed', expiresAt: T }, { type: 'failed', error: 'window_closed' }]);
    expect(t.step).toBe('code');
  });

  it('keeps the step on a wrong code and clears the error on the next success', () => {
    let s = run([
      { type: 'redeemed', expiresAt: T + 1 },
      { type: 'passkeySkipped' },
      { type: 'passwordSet' },
      { type: 'failed', error: 'wrong_code' },
    ]);
    expect(s).toMatchObject({ step: 'authenticator', error: 'wrong_code' });
    s = setupReducer(s, { type: 'confirmed' });
    expect(s.error).toBeUndefined();
  });

  it('maps API errors to screen errors', () => {
    expect(setupErrorFrom(new ApiError(400, { error: 'invalid_code', message: '' }), 'code')).toBe('invalid_code');
    expect(setupErrorFrom(new ApiError(403, { error: 'no_setup', message: '' }), 'password')).toBe('window_closed');
    expect(setupErrorFrom(new ApiError(401, { error: 'wrong', message: '' }), 'authenticator')).toBe('wrong_code');
    expect(setupErrorFrom(new Error('network'), 'code')).toBe('failed');
  });

  it('reports progress for the three numbered steps', () => {
    expect(setupProgress('code')).toBeNull();
    expect(setupProgress('passkey')).toEqual({ index: 1, of: 3 });
    expect(setupProgress('authenticator')).toEqual({ index: 3, of: 3 });
  });

  it('persists without the secret and restores only a live window', () => {
    const s = run([
      { type: 'redeemed', expiresAt: T + 60_000 },
      { type: 'passkeySkipped' },
      { type: 'passwordSet' },
      { type: 'totpIssued', uri: 'otpauth://x', secret: 'SECRET' },
    ]);
    const raw = serializeSetup(s);
    expect(raw).not.toContain('SECRET');
    expect(restoreSetup(raw, T)).toEqual({ step: 'authenticator', passkey: 'skipped', expiresAt: T + 60_000 });
    expect(restoreSetup(raw, T + 60_000).step).toBe('code');
    expect(restoreSetup('{nope', T)).toEqual(initialSetup);
    expect(restoreSetup(null, T)).toEqual(initialSetup);
  });
});

describe('password rules', () => {
  it('needs 12 characters and a match', () => {
    expect(checkPassword('short', 'short', true).canContinue).toBe(false);
    expect(checkPassword(LONG, LONG, true)).toMatchObject({
      length: LONG.length,
      canContinue: true,
      showMismatch: false,
    });
  });

  it('shows a mismatch only once the repeat goes wrong or is left', () => {
    expect(checkPassword(LONG, SHORT, false).showMismatch).toBe(false);
    expect(checkPassword(LONG, SHORT, true).showMismatch).toBe(true);
    expect(checkPassword(LONG, NEAR, false).showMismatch).toBe(true);
  });

  it('counts characters like the server (code points)', () => {
    expect(checkPassword('🌬️🌬️🌬️🌬️🌬️🌬️', '', false).length).toBe(12);
  });
});
