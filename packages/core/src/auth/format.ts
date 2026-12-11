// Plain formatting for the auth screens. All times are milliseconds.

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** "9 Dec" (local time). */
export function formatDay(ms: number): string {
  const d = new Date(ms);
  return `${d.getDate()} ${MONTHS[d.getMonth()]}`;
}

/** "14:52" or "0:07": minutes and seconds, for countdowns. */
export function formatClock(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** "14 minutes 52 seconds", for screen readers. */
export function spokenClock(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const m = Math.floor(s / 60);
  const r = s % 60;
  const parts: string[] = [];
  if (m) parts.push(`${m} minute${m === 1 ? '' : 's'}`);
  parts.push(`${r} second${r === 1 ? '' : 's'}`);
  return parts.join(' ');
}

/** Whole seconds from now until `untilMs`, never negative. */
export function secondsUntil(untilMs: number, nowMs: number): number {
  return Math.max(0, Math.ceil((untilMs - nowMs) / 1000));
}

/** "active now", "2m ago", "2h ago", "3d ago", or "9 Dec". */
export function formatAgo(ms: number, nowMs: number): string {
  const s = Math.max(0, Math.floor((nowMs - ms) / 1000));
  if (s < 120) return 'now';
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 7 * 86400) return `${Math.floor(s / 86400)}d ago`;
  return formatDay(ms);
}

/** Pairing and setup codes are shown as `K7Q-4M2`. */
export function splitCode(code: string): [string, string] {
  const c = code.replace(/[^0-9A-Za-z]/g, '').toUpperCase();
  return [c.slice(0, 3), c.slice(3, 6)];
}

/** "K 7 Q, 4 M 2" for screen readers. */
export function spokenCode(code: string): string {
  const [a, b] = splitCode(code);
  return `${a.split('').join(' ')}, ${b.split('').join(' ')}`;
}

/**
 * Formats what the person types into a setup code box: upper case, only
 * code characters, a dash after the third. At most `XXX-XXX`.
 */
export function formatCodeInput(raw: string): string {
  const c = raw.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 6);
  return c.length > 3 ? `${c.slice(0, 3)}-${c.slice(3)}` : c;
}

export function codeComplete(formatted: string): boolean {
  return formatted.replace(/-/g, '').length === 6;
}

/** "HN4Q TZ7K WB2M XR5P …" as lines of two groups of four. */
export function groupSecret(secret: string): string[] {
  const groups = secret.replace(/\s+/g, '').toUpperCase().match(/.{1,4}/g) ?? [];
  const lines: string[] = [];
  for (let i = 0; i < groups.length; i += 2) lines.push(groups.slice(i, i + 2).join(' '));
  return lines;
}

export type DeviceKind = 'phone' | 'laptop';

export interface DeviceName {
  /** "Android phone · Erid app", "Mac · Safari". */
  name: string;
  /** "Android phone", "Mac": for short lists. */
  short: string;
  kind: DeviceKind;
}

/** Turns a user agent into a name like the Devices board's. */
export function describeUserAgent(ua: string): DeviceName {
  let os = 'Device';
  let kind: DeviceKind = 'laptop';
  if (/Android/i.test(ua)) {
    os = /Mobile/i.test(ua) ? 'Android phone' : 'Android tablet';
    kind = 'phone';
  } else if (/iPhone/i.test(ua)) {
    os = 'iPhone';
    kind = 'phone';
  } else if (/iPad/i.test(ua)) {
    os = 'iPad';
    kind = 'phone';
  } else if (/CrOS/i.test(ua)) os = 'Chromebook';
  else if (/Macintosh|Mac OS X/i.test(ua)) os = 'Mac';
  else if (/Windows/i.test(ua)) os = 'Windows PC';
  else if (/Linux/i.test(ua)) os = 'Linux';

  let app = '';
  if (/\bErid\//i.test(ua)) app = 'Erid app';
  else if (/Edg\//.test(ua)) app = 'Edge';
  else if (/Firefox\/|FxiOS\//.test(ua)) app = 'Firefox';
  else if (/Chrome\/|CriOS\//.test(ua)) app = 'Chrome';
  else if (/Safari\//.test(ua)) app = 'Safari';

  return { name: app ? `${os} · ${app}` : os, short: os, kind };
}

/** "phone" or "computer", for "This phone · …". */
export function thisDeviceWord(ua: string): 'phone' | 'computer' {
  return describeUserAgent(ua).kind === 'phone' ? 'phone' : 'computer';
}
