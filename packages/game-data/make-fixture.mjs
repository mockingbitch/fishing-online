#!/usr/bin/env node
/**
 * Writes the shipped game data with a fixture applied into a directory, for a real server:
 *
 *   node packages/game-data/make-fixture.mjs short-day <out-dir>
 *   node packages/game-data/make-fixture.mjs snakehead-lake,ten-minute-day <out-dir>
 *   GAME_DATA_DIR=<out-dir> go run ./cmd/server
 *
 * Several fixtures, comma-separated, are applied in order.
 *
 * Refuses (exit 1, nothing written) when the patched data does not validate.
 *
 * Besides the five data files it writes fixture.json, {"fixtures":["<name>",...]}: the server
 * refuses to start on data with this marker unless GAME_DATA_ALLOW_FIXTURE=1
 * (docs/design/phase-7-game-data-version.md section 7). The marker is written first, so a run
 * cut short still leaves a directory marked as fixture data. Each file is written to a temporary
 * name (pid and random suffix) and renamed into place, so a server reading the directory while
 * another run rewrites it never sees a half-written file. The five files together are not
 * replaced atomically.
 */
import { randomBytes } from 'node:crypto';
import { mkdirSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { applyFixtures, DATA_FILES, fixtureNames, loadData } from './fixtures.mjs';
import { validateAll } from './validate.mjs';

const [name, outDir] = process.argv.slice(2);
if (!name || !outDir) {
  console.error('usage: node make-fixture.mjs <fixture-name>[,<fixture-name>...] <out-dir>');
  process.exit(2);
}
let data;
try {
  data = applyFixtures(loadData(), name);
} catch (error) {
  console.error(`make-fixture: ${error.message}`);
  process.exit(1);
}
const problems = validateAll(data);
if (problems.length > 0) {
  console.error(`make-fixture: fixture ${name} gives invalid data, ${problems.length} problem(s)`);
  for (const p of problems) console.error(`  - ${p}`);
  process.exit(1);
}
const dir = resolve(outDir);
mkdirSync(dir, { recursive: true });

/** Writes text to dir/file through a temporary file in the same directory and a rename. */
function writeReplacing(file, text) {
  const target = join(dir, file);
  const tmp = join(dir, `.${file}.${process.pid}.${randomBytes(6).toString('hex')}.tmp`);
  try {
    writeFileSync(tmp, text);
    renameSync(tmp, target);
  } catch (error) {
    rmSync(tmp, { force: true });
    throw error;
  }
}

writeReplacing('fixture.json', `${JSON.stringify({ fixtures: fixtureNames(name) })}\n`);
for (const file of DATA_FILES) writeReplacing(`${file}.json`, `${JSON.stringify(data[file], null, 2)}\n`);
console.log(`make-fixture: ${name} written to ${dir}`);
