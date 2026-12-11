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
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { applyFixtures, DATA_FILES, loadData } from './fixtures.mjs';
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
for (const file of DATA_FILES) writeFileSync(join(dir, `${file}.json`), `${JSON.stringify(data[file], null, 2)}\n`);
console.log(`make-fixture: ${name} written to ${dir}`);
