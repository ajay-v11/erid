import { describe, expect, it } from 'vitest';
import { ApiError } from '../api/client';
import { formatClock, secondsUntil, spokenClock } from './format';
import { canSubmitPassword, viewAfterError, viewAt, wrongMessage } from './password';

const T = 1_700_000_000_000;
const wrong = (n: number) => new ApiError(401, { error: 'wrong', message: '', triesLeft: n });
const paused = (s: number) => new ApiError(429, { error: 'paused', message: '', retryAfterSeconds: s });

describe('password sign-in view', () => {
  it('shows tries left after a wrong answer', () => {
    expect(viewAfterError(wrong(2), T)).toEqual({ kind: 'wrong', triesLeft: 2 });
    expect(wrongMessage(2)).toBe("That didn't match. 2 more tries, then sign-in pauses for 15 minutes.");
    expect(wrongMessage(1)).toBe("That didn't match. 1 more try, then sign-in pauses for 15 minutes.");
  });

  it('says nothing about tries when the try was not counted', () => {
    expect(viewAfterError(new ApiError(401, { error: 'wrong', message: '' }), T)).toEqual({ kind: 'wrong', triesLeft: null });
    expect(wrongMessage(null)).toBe("That didn't match. Try again.");
  });

  it('pauses for retryAfterSeconds and counts down', () => {
    const v = viewAfterError(paused(892), T);
    expect(v).toEqual({ kind: 'paused', until: T + 892_000 });
    if (v.kind !== 'paused') throw new Error();
    expect(formatClock(secondsUntil(v.until, T))).toBe('14:52');
    expect(spokenClock(892)).toBe('14 minutes 52 seconds');
    expect(formatClock(secondsUntil(v.until, T + 885_500))).toBe('0:07');
  });

  it('opens again when the pause ends', () => {
    const v = { kind: 'paused', until: T + 1000 } as const;
    expect(viewAt(v, T + 999).kind).toBe('paused');
    expect(viewAt(v, T + 1000)).toEqual({ kind: 'open' });
  });

  it('takes a pause the device state reports, even with no try on this page', () => {
    expect(viewAt({ kind: 'open' }, T, T + 60_000)).toEqual({ kind: 'paused', until: T + 60_000 });
    expect(viewAt({ kind: 'wrong', triesLeft: 1 }, T, T - 1)).toEqual({ kind: 'wrong', triesLeft: 1 });
  });

  it('treats anything unknown as a generic failure', () => {
    expect(viewAfterError(new Error('offline'), T)).toEqual({ kind: 'failed' });
    expect(viewAfterError(new ApiError(429, { error: 'busy', message: '' }), T)).toEqual({ kind: 'busy' });
  });

  it('needs a password and six digits', () => {
    expect(canSubmitPassword('x', '12345')).toBe(false);
    expect(canSubmitPassword('', '123456')).toBe(false);
    expect(canSubmitPassword('x', '123456')).toBe(true);
  });
});
