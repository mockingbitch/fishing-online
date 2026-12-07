#!/usr/bin/env node
/**
 * Validates the shipped data files. Exits non-zero on any problem, so it can gate a build.
 *
 * Also checks progression.lock.json: stamp and weight-class conditions may only be loosened
 * (docs/design/phase-5-journal.md section 2). `--update-lock` rewrites the lock from the
 * current data, and only when every check, the lock check included, has passed.
 */
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { checkProgressionLock, progressionLock, validateAll } from './validate.mjs';

const updateLock = process.argv.includes('--update-lock');
const lockUrl = new URL('./progression.lock.json', import.meta.url);
const load = (name) => JSON.parse(readFileSync(new URL(`./data/${name}.json`, import.meta.url), 'utf8'));

function fail(problems) {
  console.error(`game-data: ${problems.length} problem(s)`);
  for (const problem of problems) console.error(`  - ${problem}`);
  process.exit(1);
}

let data;
let problems;
try {
  data = { species: load('species'), gear: load('gear'), zones: load('zones'), fishing: load('fishing'), progression: load('progression') };
  problems = validateAll(data);
} catch (error) {
  problems = [`could not read the data files: ${error.message}`];
}
if (problems.length > 0) fail(problems);

if (existsSync(lockUrl)) {
  let lock;
  try {
    lock = JSON.parse(readFileSync(lockUrl, 'utf8'));
  } catch (error) {
    fail([`could not read progression.lock.json: ${error.message}`]);
  }
  const lockProblems = checkProgressionLock(lock, data);
  if (lockProblems.length > 0) {
    fail([
      ...lockProblems,
      'progression is stricter than progression.lock.json; players would lose stamps or classes. Loosen the data, or tighten the lock by hand through /decision.',
    ]);
  }
} else if (!updateLock) {
  fail(['progression.lock.json is missing; create it with node packages/game-data/check.mjs --update-lock']);
}

if (updateLock) {
  writeFileSync(lockUrl, `${JSON.stringify(progressionLock(data), null, 2)}\n`);
  console.log('game-data: valid; progression.lock.json updated');
} else {
  console.log('game-data: valid');
}
