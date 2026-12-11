import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describeUserAgent, formatCodeInput, groupSecret, splitCode } from './format';
import { stageFrom } from './stage';

describe('format', () => {
  it('names devices like the board', () => {
    expect(describeUserAgent('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15').name).toBe('Mac · Safari');
    expect(describeUserAgent('Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36 Erid/1.0')).toEqual({ name: 'Android phone · Erid app', short: 'Android phone', kind: 'phone' });
  });

  it('formats codes', () => {
    expect(formatCodeInput('r4t9wx')).toBe('R4T-9WX');
    expect(formatCodeInput('r4')).toBe('R4');
    expect(formatCodeInput('R4T-9WX-EXTRA')).toBe('R4T-9WX');
    expect(splitCode('K7Q-4M2')).toEqual(['K7Q', '4M2']);
    expect(groupSecret('HN4QTZ7KWB2MXR5P')).toEqual(['HN4Q TZ7K', 'WB2M XR5P']);
  });

  it('derives the stage from the device state', () => {
    expect(stageFrom(undefined).kind).toBe('loading');
    expect(stageFrom(null).kind).toBe('unpaired');
    expect(stageFrom({ id: 1, status: 'pending', signedIn: false }).kind).toBe('unpaired');
    expect(stageFrom({ id: 1, status: 'paired', setupNeeded: true, signedIn: false }).kind).toBe('setup');
    expect(stageFrom({ id: 1, status: 'paired', setupNeeded: false, signedIn: true }).kind).toBe('signedIn');
    expect(stageFrom({ id: 1, status: 'paired', setupNeeded: false, signedIn: false }).kind).toBe('signedOut');
  });
});

describe('core stays platform-neutral', () => {
  it('uses no browser-only globals', () => {
    const files: string[] = [];
    const walk = (d: string) => {
      for (const f of readdirSync(d)) {
        const p = join(d, f);
        if (statSync(p).isDirectory()) walk(p);
        else if (/\.tsx?$/.test(f) && !f.endsWith('.test.ts') && !f.endsWith('.d.ts')) files.push(p);
      }
    };
    walk(join(__dirname, '..'));
    for (const f of files) {
      const src = readFileSync(f, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '');
      expect(src, f).not.toMatch(/\b(window|document|navigator|localStorage|sessionStorage)\s*\./);
    }
  });
});
