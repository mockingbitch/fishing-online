/**
 * Test fixtures over the shipped game data. A fixture is a JSON merge patch (RFC 7386) in
 * fixtures/<name>.patch.json, keyed by data file name without .json ("fishing", "zones", ...);
 * its top-level "note" is documentation and is not applied. The patched data goes through the
 * same validation as the real data, so a fixture is never a hidden switch in the server.
 *
 * The Go side applies the same files (services/server/internal/gamedata/gamedatatest).
 */
import { readFileSync } from 'node:fs';

/** The data file names, without .json. */
export const DATA_FILES = ['species', 'gear', 'zones', 'fishing', 'progression'];

const isObj = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);

/** RFC 7386 merge patch: objects merge key by key, null deletes, anything else replaces. Returns a new value. */
export function mergePatch(target, patch) {
  if (!isObj(patch)) return structuredClone(patch);
  const out = isObj(target) ? structuredClone(target) : {};
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) delete out[key];
    else out[key] = mergePatch(out[key], value);
  }
  return out;
}

/** Reads fixtures/<name>.patch.json. */
export function readFixture(name) {
  if (!/^[a-z][a-z0-9-]*$/.test(name)) throw new Error(`fixture name ${JSON.stringify(name)} is not kebab-case`);
  return JSON.parse(readFileSync(new URL(`./fixtures/${name}.patch.json`, import.meta.url), 'utf8'));
}

/** Reads the shipped data files into { species, gear, zones, fishing, progression }. */
export function loadData() {
  return Object.fromEntries(DATA_FILES.map((f) => [f, JSON.parse(readFileSync(new URL(`./data/${f}.json`, import.meta.url), 'utf8'))]));
}

/** Applies fixture `name` (or a patch object) to data and returns new data. Unknown file keys throw. */
export function applyFixture(data, nameOrPatch) {
  const patch = typeof nameOrPatch === 'string' ? readFixture(nameOrPatch) : nameOrPatch;
  const out = { ...data };
  for (const [file, filePatch] of Object.entries(patch)) {
    if (file === 'note') continue;
    if (!DATA_FILES.includes(file)) throw new Error(`fixture patches unknown data file ${JSON.stringify(file)}`);
    out[file] = mergePatch(data[file], filePatch);
  }
  return out;
}
