#!/usr/bin/env node
/**
 * Fails when the generated Go or TypeScript code does not match proto/.
 * It regenerates in place, so after a failure the files are up to date and
 * only need to be reviewed.
 */
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';

const generated = [
  new URL('./gen/ts/ufj/v1/game_pb.ts', import.meta.url),
  new URL('../../services/server/internal/protocol/ufj/v1/game.pb.go', import.meta.url),
];
const digest = () =>
  generated.map((file) => (existsSync(file) ? createHash('sha256').update(readFileSync(file)).digest('hex') : 'missing'));

const before = digest();
execFileSync('npm', ['run', '--silent', 'lint'], { stdio: 'inherit' });
execFileSync('npm', ['run', '--silent', 'generate'], { stdio: 'inherit' });
const after = digest();

const stale = generated.filter((_, i) => before[i] !== after[i]).map((file) => file.pathname);
if (stale.length > 0) {
  console.error('game-protocol: generated code was out of date and has been regenerated:');
  for (const file of stale) console.error(`  - ${file}`);
  console.error('Review the regenerated files and rerun.');
  process.exit(1);
}
console.log('game-protocol: generated code matches proto/');
