// Shared helpers for the e2e and screenshot scripts: a throwaway Erid
// server with the web build embedded, the `erid auth` CLI, TOTP codes and
// Chrome's virtual authenticator.

import { spawn, spawnSync, execFileSync } from 'node:child_process';
import { createHmac } from 'node:crypto';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
export const repo = resolve(here, '../..');

/** Builds the web app into the Go binary (make web + go build) unless ERID_BIN is set. */
export function buildBinary() {
  if (process.env.ERID_BIN) return process.env.ERID_BIN;
  const out = join(mkdtempSync(join(tmpdir(), 'erid-bin-')), 'erid');
  if (!process.env.SKIP_WEB_BUILD) execFileSync('make', ['web'], { cwd: repo, stdio: 'inherit' });
  execFileSync('go', ['build', '-o', out, './cmd/erid'], { cwd: join(repo, 'server'), stdio: 'inherit' });
  return out;
}

/**
 * A throwaway server. With { models: true } it also gets a master key, so
 * the AI models module is on (`srv.models(...)` runs `erid models`).
 */
export async function startServer(bin, port, opts = {}) {
  const dataDir = mkdtempSync(join(tmpdir(), 'erid-e2e-'));
  const origin = `http://localhost:${port}`;
  const env = { ...process.env, ERID_ADDR: `127.0.0.1:${port}`, ERID_ORIGIN: origin, ERID_DATA_DIR: dataDir };
  if (opts.models) {
    env.ERID_MASTER_KEY_FILE = join(dataDir, 'master.key');
    execFileSync(bin, ['master-key', 'init'], { env, stdio: 'ignore' });
  }
  const proc = spawn(bin, ['serve'], { env, stdio: ['ignore', 'ignore', 'pipe'] });
  let log = '';
  proc.stderr.on('data', (b) => (log += b));
  for (let i = 0; i < 100; i++) {
    try {
      const r = await fetch(`http://127.0.0.1:${port}/healthz`);
      if (r.ok) break;
    } catch {}
    await sleep(100);
  }
  return {
    origin,
    log: () => log,
    cli(args, input = '') {
      const r = spawnSync(bin, ['auth', ...args], { env, input, encoding: 'utf8' });
      if (r.status !== 0) throw new Error(`erid auth ${args.join(' ')} failed: ${r.stderr}${r.stdout}`);
      return r.stdout;
    },
    models(args, input = '') {
      const r = spawnSync(bin, ['models', ...args], { env, input, encoding: 'utf8' });
      if (r.status !== 0) throw new Error(`erid models ${args.join(' ')} failed: ${r.stderr}${r.stdout}`);
      return r.stdout;
    },
    stop() {
      proc.kill('SIGTERM');
      rmSync(dataDir, { recursive: true, force: true });
    },
  };
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function base32(s) {
  const abc = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = '';
  for (const c of s.replace(/=+$/, '').toUpperCase()) bits += abc.indexOf(c).toString(2).padStart(5, '0');
  const bytes = [];
  for (let i = 0; i + 8 <= bits.length; i += 8) bytes.push(parseInt(bits.slice(i, i + 8), 2));
  return Buffer.from(bytes);
}

export const totpStep = (ms = Date.now()) => Math.floor(ms / 1000 / 30);

/** RFC 6238 TOTP: SHA-1, 6 digits, 30 s. */
export function totp(secret, step = totpStep()) {
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(step));
  const h = createHmac('sha1', base32(secret)).update(msg).digest();
  const o = h[h.length - 1] & 0xf;
  const n = ((h[o] & 0x7f) << 24) | (h[o + 1] << 16) | (h[o + 2] << 8) | h[o + 3];
  return String(n % 1_000_000).padStart(6, '0');
}

/** Waits until the TOTP step is past `step`, so a fresh code isn't a replay. */
export async function nextStepAfter(step) {
  while (totpStep() <= step) await sleep(250);
  return totpStep();
}

export async function addVirtualAuthenticator(context, page) {
  const cdp = await context.newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
  return { cdp, authenticatorId };
}

export function codeFrom(text) {
  const m = /([0-9A-Z]{3}-[0-9A-Z]{3})/.exec(text);
  if (!m) throw new Error(`no code in ${JSON.stringify(text)}`);
  return m[1];
}
