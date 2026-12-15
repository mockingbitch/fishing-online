import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { checkRulesLock, localImports, maxProtocolVersion, nextRulesLock, PROTO_URL, readRulesLock, RULES_ENTRIES, rulesFiles, rulesHashes, rulesLockAdvice } from './rules-lock.mjs';

test('rules.lock.json matches the shared rule modules and the protocol version', () => {
  const lock = readRulesLock();
  assert.ok(lock, 'rules.lock.json is missing; create it with node packages/game-data/check.mjs --update-rules-lock');
  const problems = checkRulesLock(lock, rulesHashes(), maxProtocolVersion(readFileSync(PROTO_URL, 'utf8')));
  assert.deepEqual(problems, [], rulesLockAdvice(problems));
});

test('the locked modules are the rule entries and every local module they import', () => {
  const files = rulesFiles();
  for (const entry of RULES_ENTRIES) assert.ok(files.includes(entry), `${entry} missing`);
  // movement.mjs imports isWalkable from geometry.mjs.
  assert.deepEqual(localImports(readFileSync(new URL('./movement.mjs', import.meta.url), 'utf8')), ['./geometry.mjs']);
  // Closed under import: every local import of a locked module is locked.
  for (const f of files) {
    for (const spec of localImports(readFileSync(new URL(f, import.meta.url), 'utf8'))) {
      const rel = new URL(spec, new URL(f, import.meta.url)).href.slice(new URL('./', import.meta.url).href.length);
      assert.ok(files.includes(rel), `${f} imports ${rel}, which is not locked`);
    }
  }
  // Data and the validator are not locked: the game data hash covers data, and no rule imports them.
  assert.ok(!files.some((f) => f.endsWith('.json') || f === 'validate.mjs'), `unexpected: ${files}`);
  assert.deepEqual(Object.keys(readRulesLock().files).sort(), files);
});

test('localImports reads static, re-export, bare and dynamic imports, not types or packages', () => {
  const src = [
    "import { a } from './a.mjs';",
    "import './side.mjs';",
    "export { b } from \"./b.mjs\";",
    "export * from './c.mjs';",
    "const d = await import('./d.mjs');",
    "import { readFileSync } from 'node:fs';",
    "import x from '@ufj/game-data/zones';",
    "/** @param {import('./bell.d.mts').BellState} s */",
  ].join('\n');
  assert.deepEqual(localImports(src), ['./a.mjs', './b.mjs', './c.mjs', './d.mjs', './side.mjs']);
});

test('rulesFiles follows imports transitively and refuses one that leaves the package', () => {
  const dir = mkdtempSync(join(tmpdir(), 'ufj-rules-'));
  try {
    writeFileSync(join(dir, 'entry.mjs'), "import { x } from './lib/x.mjs';\n");
    rmSync(join(dir, 'lib'), { recursive: true, force: true });
    writeFileSync(join(dir, 'x.mjs'), '');
    const base = pathToFileURL(`${dir}/`);
    assert.throws(() => rulesFiles(['entry.mjs'], base), /does not exist/);
    writeFileSync(join(dir, 'entry.mjs'), "import { x } from './x.mjs';\n");
    writeFileSync(join(dir, 'x.mjs'), "import { y } from './y.mjs';\nexport const x = 1;\n");
    writeFileSync(join(dir, 'y.mjs'), 'export const y = 2;\n');
    assert.deepEqual(rulesFiles(['entry.mjs'], base), ['entry.mjs', 'x.mjs', 'y.mjs']);
    writeFileSync(join(dir, 'y.mjs'), "import '../outside.mjs';\n");
    assert.throws(() => rulesFiles(['entry.mjs'], base), /leaves/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

const proto = (values) => `enum Other { X = 9; }\nenum ProtocolVersion {\n${values.map((v, i) => `  PROTOCOL_VERSION_V${v} = ${v}; // ${i}`).join('\n')}\n}\n`;

test('maxProtocolVersion reads the enum ProtocolVersion only', () => {
  assert.equal(maxProtocolVersion(proto([0, 1, 2, 3])), 3);
  assert.throws(() => maxProtocolVersion('enum Foo { A = 1; }'), /no enum ProtocolVersion/);
});

const hashes = { 'a.mjs': 'aa', 'b.mjs': 'bb' };

test('checkRulesLock finds a changed, missing or extra file and a lagging version', () => {
  assert.deepEqual(checkRulesLock({ protocolVersion: 3, files: hashes }, hashes, 3), []);
  assert.equal(checkRulesLock({ protocolVersion: 3, files: { ...hashes, 'a.mjs': 'xx' } }, hashes, 3).length, 1);
  assert.equal(checkRulesLock({ protocolVersion: 3, files: { 'a.mjs': 'aa' } }, hashes, 3).length, 1);
  assert.equal(checkRulesLock({ protocolVersion: 3, files: { ...hashes, 'c.mjs': 'cc' } }, hashes, 3).length, 1);
  assert.match(checkRulesLock({ protocolVersion: 3, files: hashes }, hashes, 4)[0], /protocolVersion 3, game.proto is at 4/);
});

test('nextRulesLock refuses a rule change without a new protocol version', () => {
  const existing = { protocolVersion: 3, files: hashes };
  const changed = { ...hashes, 'a.mjs': 'a2' };
  assert.throws(() => nextRulesLock(existing, changed, 3), /protocol version 3/);
  assert.deepEqual(nextRulesLock(existing, changed, 4).files, changed);
  assert.equal(nextRulesLock(existing, changed, 4).protocolVersion, 4);
  // No change: rewriting is harmless, and a lock lagging the proto catches up.
  assert.equal(nextRulesLock(existing, hashes, 3).protocolVersion, 3);
  assert.equal(nextRulesLock(existing, hashes, 5).protocolVersion, 5);
  assert.throws(() => nextRulesLock(existing, hashes, 2), /below/);
  // First lock.
  assert.equal(nextRulesLock(null, hashes, 3).protocolVersion, 3);
});
