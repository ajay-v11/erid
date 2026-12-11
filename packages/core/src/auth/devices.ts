// View data for Settings › Devices and sign-in, and the SetupDone list.

import type { Device, Methods } from '../api/client';
import { describeUserAgent, formatAgo, formatDay, thisDeviceWord, type DeviceKind } from './format';

export interface DeviceRow {
  id: number;
  name: string;
  meta: string;
  kind: DeviceKind;
  current: boolean;
  /** Show the accent dot (this device). */
  here: boolean;
  canSignOut: boolean;
}

export function deviceRows(devices: Device[], nowMs: number): DeviceRow[] {
  return devices.map((d) => {
    const n = describeUserAgent(d.userAgent);
    const last = Date.parse(d.sessionLastUsedAt ?? d.lastSeenAt);
    let meta: string;
    if (d.current) meta = `This ${thisDeviceWord(d.userAgent)} · active now`;
    else if (d.signedIn) {
      const ago = formatAgo(last, nowMs);
      meta = ago === 'now' ? 'Active now' : `Last active ${ago}`;
    } else meta = 'Signed out';
    return {
      id: d.id,
      name: n.name,
      meta,
      kind: n.kind,
      current: d.current,
      here: d.current,
      canSignOut: !d.current && d.signedIn,
    };
  });
}

export interface MethodRow {
  key: 'passkeys' | 'password' | 'authenticator' | 'lost';
  name: string;
  meta: string;
}

function joinAnd(items: string[]): string {
  if (items.length <= 1) return items.join('');
  return items.slice(0, -1).join(', ') + ' and ' + items[items.length - 1];
}

/** "2 · this phone and Mac". */
export function passkeysMeta(methods: Methods, devices: Device[]): string {
  const n = methods.passkeys.length;
  if (n === 0) return 'None yet · add one';
  const where: string[] = [];
  for (const p of methods.passkeys) {
    const d = devices.find((x) => x.id === p.deviceId);
    const label = !d ? 'another device' : d.current ? `this ${thisDeviceWord(d.userAgent)}` : describeUserAgent(d.userAgent).short;
    if (!where.includes(label)) where.push(label);
  }
  return `${n} · ${joinAnd(where)}`;
}

export function methodRows(methods: Methods, devices: Device[]): MethodRow[] {
  return [
    { key: 'passkeys', name: 'Passkeys', meta: passkeysMeta(methods, devices) },
    {
      key: 'password',
      name: 'Password',
      meta: methods.passwordSetAt ? `Set ${formatDay(Date.parse(methods.passwordSetAt))}` : 'Not set',
    },
    {
      key: 'authenticator',
      name: 'Authenticator app',
      meta: methods.totpSetAt ? `On · set up ${formatDay(Date.parse(methods.totpSetAt))}` : 'Off',
    },
    { key: 'lost', name: 'Lost phone', meta: 'Reset from the server · erid auth reset-signin' },
  ];
}

/** The "Ways in" list on the setup-done screen. */
export function setupDoneWays(passkey: 'created' | 'skipped' | 'none', userAgent: string) {
  const here = thisDeviceWord(userAgent);
  return [
    {
      key: 'passkey' as const,
      name: 'Passkey',
      meta: passkey === 'created' ? `This ${here}` : 'Not set · add one later in Settings',
      done: passkey === 'created',
    },
    { key: 'password' as const, name: 'Password + code', meta: 'Authenticator app', done: true },
  ];
}

/** "This phone · added 9 Dec" under the sign-in buttons. */
export function thisDeviceLine(userAgent: string, pairedAtMs: number | null): string {
  const base = `This ${thisDeviceWord(userAgent)}`;
  return pairedAtMs ? `${base} · added ${formatDay(pairedAtMs)}` : base;
}
