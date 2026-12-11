/**
 * Test fixtures over the shipped game data. A fixture is a JSON merge patch (RFC 7386) in
 * fixtures/<name>.patch.json, keyed by data file name without .json ("fishing", "zones", ...);
 * its top-level "note" is documentation and is not applied. The patched data goes through the
 * same validation as the real data, so a fixture is never a hidden switch in the server.
 *
 * One extension to RFC 7386 (docs/design/phase-6-snakehead.md section 3): a patch value
 * {"$byId": {"<id>": <patch>, ...}} applied to a list of objects with an "id" patches the
 * entries by id instead of replacing the list:
 *   - an entry with that id is merge-patched with <patch> (which may not change its id);
 *   - <patch> null removes the entry (an id that is not there is an error);
 *   - an id that is not there is appended as {"id": "<id>", ...<patch>}; new entries are
 *     appended in ascending id order, so the result does not depend on key order.
 * "$byId" must be the only key of its object, its target must be a list (or absent or null), and every
 * <patch> must be an object or null. Anything else throws. Order of the list is kept.
 *
 * Fixtures compose: applyFixtures(data, ['a', 'b']) applies a, then b.
 *
 * The Go side applies the same files with the same rules (services/server/internal/gamedata/
 * gamedatatest); testdata/merge-patch-cases.json is the shared set of cases both sides run.
 */
import { readFileSync } from 'node:fs';

/** The data file names, without .json. */
export const DATA_FILES = ['species', 'gear', 'zones', 'fishing', 'progression'];

/** The key of the by-id list patch. */
export const BY_ID = '$byId';

const isObj = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);

/**
 * RFC 7386 merge patch: objects merge key by key, null deletes, anything else replaces; plus the
 * "$byId" list patch described above. Returns a new value; throws on a malformed "$byId".
 */
export function mergePatch(target, patch, where = '') {
  if (!isObj(patch)) return structuredClone(patch);
  if (BY_ID in patch) return patchById(target, patch, where);
  const out = isObj(target) ? structuredClone(target) : {};
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) delete out[key];
    else out[key] = mergePatch(out[key], value, `${where}.${key}`);
  }
  return out;
}

function patchById(target, patch, where) {
  const at = where || '(root)';
  if (Object.keys(patch).length !== 1) throw new Error(`merge patch ${at}: "${BY_ID}" must be the only key of its object`);
  const byId = patch[BY_ID];
  if (!isObj(byId)) throw new Error(`merge patch ${at}.${BY_ID}: must be an object of id to patch`);
  // An absent target and a JSON null both start a new list (as in the Go MergePatch).
  if (target !== undefined && target !== null && !Array.isArray(target)) throw new Error(`merge patch ${at}: "${BY_ID}" needs a list to patch`);
  const out = Array.isArray(target) ? structuredClone(target) : [];
  const indexOf = (id) => out.findIndex((e) => isObj(e) && e.id === id);
  const added = [];
  for (const [id, entry] of Object.entries(byId)) {
    const ew = `${at}.${BY_ID}.${id}`;
    if (entry !== null && !isObj(entry)) throw new Error(`merge patch ${ew}: must be an object or null`);
    if (isObj(entry) && 'id' in entry && entry.id !== id) throw new Error(`merge patch ${ew}: may not change the id`);
    const i = indexOf(id);
    if (entry === null) {
      if (i < 0) throw new Error(`merge patch ${ew}: no entry with this id to remove`);
      out.splice(i, 1);
    } else if (i >= 0) {
      out[i] = mergePatch(out[i], entry, ew);
    } else {
      added.push([id, entry, ew]);
    }
  }
  added.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  for (const [id, entry, ew] of added) out.push(mergePatch({ id }, entry, ew));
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
    out[file] = mergePatch(data[file], filePatch, file);
  }
  return out;
}

/** Splits "a,b" into fixture names; empty parts are an error. */
export function fixtureNames(list) {
  const names = String(list).split(',').map((s) => s.trim());
  if (names.some((n) => n === '')) throw new Error(`fixture list ${JSON.stringify(list)} has an empty name`);
  return names;
}

/** Applies fixtures in order (names, or a comma-separated string of names). */
export function applyFixtures(data, names) {
  return (Array.isArray(names) ? names : fixtureNames(names)).reduce((d, n) => applyFixture(d, n), data);
}
