import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { HASH_FILES, hashDataDir, hashDataFiles, MANIFEST_HEADER } from './datahash.mjs';
import { DATA_FILES } from './fixtures.mjs';

const vectors = JSON.parse(readFileSync(new URL('./testdata/datahash-vectors.json', import.meta.url), 'utf8'));
const dataDir = fileURLToPath(new URL('./data/', import.meta.url));
const decode = (files) => Object.fromEntries(Object.entries(files).map(([k, v]) => [k, new Uint8Array(Buffer.from(v, 'base64'))]));

test('the hash order is the fixture data file order, and the vectors use it', () => {
  assert.deepEqual([...HASH_FILES], DATA_FILES);
  assert.deepEqual(vectors.files, [...HASH_FILES]);
  assert.equal(vectors.manifestHeader, MANIFEST_HEADER);
});

for (const c of vectors.cases) {
  test(`vector ${c.name}`, () => {
    const files = decode(c.files);
    if (c.error) assert.throws(() => hashDataFiles(files), /missing/);
    else assert.equal(hashDataFiles(files), c.want);
  });
}

test('the vectors cover what they claim', () => {
  const byName = Object.fromEntries(vectors.cases.map((c) => [c.name, c]));
  const raw = (c, f) => Buffer.from(c.files[f], 'base64');
  assert.match(raw(byName['utf8-vietnamese-lf'], 'species').toString('utf8'), /Cá rô phi/);
  assert.ok(raw(byName.crlf, 'species').includes('\r\n'));
  assert.notEqual(byName.crlf.want, byName['utf8-vietnamese-lf'].want);
  assert.equal(raw(byName['empty-file'], 'fishing').length, 0);
  const noNl = raw(byName['no-final-newline'], 'progression');
  assert.notEqual(noNl[noNl.length - 1], 0x0a);
  assert.equal(byName['extra-file-ignored'].want, byName['utf8-vietnamese-lf'].want);
});

test('a hash is lowercase hex of 64 characters', () => {
  assert.match(hashDataDir(dataDir), /^[0-9a-f]{64}$/);
});

test('hashDataDir hashes the raw bytes of the five files', () => {
  const files = Object.fromEntries(HASH_FILES.map((f) => [f, readFileSync(join(dataDir, `${f}.json`))]));
  assert.equal(hashDataDir(dataDir), hashDataFiles(files));
  // One byte more anywhere changes it.
  const changed = { ...files, progression: Buffer.concat([files.progression, Buffer.from(' ')]) };
  assert.notEqual(hashDataFiles(changed), hashDataDir(dataDir));
});

test('make-fixture writes the marker, no temporary file, and data with another hash', () => {
  const out = mkdtempSync(join(tmpdir(), 'ufj-fixture-'));
  try {
    execFileSync(process.execPath, [fileURLToPath(new URL('./make-fixture.mjs', import.meta.url)), 'short-day,weather-clear', out], { stdio: 'pipe' });
    assert.deepEqual(JSON.parse(readFileSync(join(out, 'fixture.json'), 'utf8')), { fixtures: ['short-day', 'weather-clear'] });
    assert.deepEqual(readdirSync(out).sort(), ['fishing.json', 'fixture.json', 'gear.json', 'progression.json', 'species.json', 'zones.json']);
    assert.notEqual(hashDataDir(out), hashDataDir(dataDir));
    // Written again over itself: same bytes, same hash.
    const first = hashDataDir(out);
    execFileSync(process.execPath, [fileURLToPath(new URL('./make-fixture.mjs', import.meta.url)), 'short-day,weather-clear', out], { stdio: 'pipe' });
    assert.equal(hashDataDir(out), first);
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
});
