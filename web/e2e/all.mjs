// Runs every e2e suite against one build: `make web` and `go build` once, then
// each suite starts its own throwaway server from the same binary.

import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { buildBinary } from './lib.mjs';

const suites = ['signin', 'home', 'rituals', 'plans', 'rocky'];
const bin = buildBinary();
const web = fileURLToPath(new URL('..', import.meta.url));

for (const suite of suites) {
  const result = spawnSync(process.execPath, [`e2e/${suite}.e2e.mjs`], {
    cwd: web, env: { ...process.env, ERID_BIN: bin }, stdio: 'inherit',
  });
  if (result.status !== 0) process.exit(result.status ?? 1);
}
