import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test } from 'node:test';
import { clampDirection, stepMovement, wrapYaw } from './movement.mjs';
import { isWalkable } from './validate.mjs';

const zone = JSON.parse(readFileSync(new URL('./data/zones.json', import.meta.url), 'utf8')).zones[0];
const DT = 1 / 30;
const at = (x, z) => ({ x, z, yaw: 0, moving: false, running: false });
const input = (dirX, dirZ, run = false, yaw = 0) => ({ dirX, dirZ, run, yaw });
const walk = (state, inp, ticks) => {
  let s = state;
  for (let i = 0; i < ticks; i++) s = stepMovement(s, inp, zone, DT);
  return s;
};

test('walking covers walkSpeed metres per second', () => {
  const end = walk(at(0, 6), input(1, 0), 30);
  assert.ok(Math.abs(end.x - zone.movement.walkSpeedMs) < 1e-9);
  assert.equal(end.z, 6);
  assert.equal(end.moving, true);
  assert.equal(end.running, false);
});

test('running covers runSpeed metres per second and sets running', () => {
  const end = walk(at(0, 6), input(-1, 0, true), 30);
  assert.ok(Math.abs(end.x + zone.movement.runSpeedMs) < 1e-9);
  assert.equal(end.running, true);
});

test('a diagonal or over-long direction is not faster than a straight one', () => {
  const diagonal = walk(at(0, 6), input(1, -1), 30);
  const long = walk(at(0, 6), input(9, 0), 30);
  assert.ok(Math.abs(Math.hypot(diagonal.x, diagonal.z - 6) - zone.movement.walkSpeedMs) < 1e-9);
  assert.ok(Math.abs(long.x - zone.movement.walkSpeedMs) < 1e-9);
});

test('a partial direction moves proportionally slower', () => {
  const end = walk(at(0, 6), input(0.5, 0), 30);
  assert.ok(Math.abs(end.x - zone.movement.walkSpeedMs / 2) < 1e-9);
});

test('the player cannot enter the water or leave the band, and never ends off the walkable area', () => {
  const intoWater = walk(at(0, 6), input(0, 1, true), 200);
  assert.ok(isWalkable(zone.world, intoWater.x, intoWater.z));
  assert.ok(intoWater.z <= 10 && intoWater.z > 9.8, `stopped at z=${intoWater.z}`);
  assert.equal(intoWater.moving, false);
  assert.equal(intoWater.running, false);
  const outward = walk(at(0, 6), input(0, -1, true), 400);
  assert.ok(isWalkable(zone.world, outward.x, outward.z));
  assert.ok(outward.z >= -4 && outward.z < -3.8, `stopped at z=${outward.z}`);
});

test('pushing diagonally into the shoreline slides along it instead of sticking', () => {
  const end = walk(at(20, 6), input(0.7, 0.7, true), 90);
  assert.ok(end.x > 22, `x=${end.x}`);
  assert.ok(isWalkable(zone.world, end.x, end.z));
});

test('non-finite input never moves the player and never produces NaN', () => {
  for (const inp of [input(NaN, 1), input(1, Infinity), input(-Infinity, NaN, true, NaN)]) {
    const end = stepMovement(at(0, 6), inp, zone, DT);
    assert.deepEqual([end.x, end.z, end.moving], [0, 6, false]);
    assert.ok(Number.isFinite(end.yaw));
  }
});

test('yaw is wrapped and does not affect position', () => {
  assert.ok(Math.abs(wrapYaw(7) - (7 - 2 * Math.PI)) < 1e-12);
  assert.equal(wrapYaw(Math.PI), -Math.PI);
  assert.equal(wrapYaw(NaN), 0);
  const a = stepMovement(at(0, 6), input(1, 0, false, 0), zone, DT);
  const b = stepMovement(at(0, 6), input(1, 0, false, 2), zone, DT);
  assert.deepEqual([a.x, a.z], [b.x, b.z]);
});

test('clampDirection leaves short vectors alone', () => {
  assert.deepEqual(clampDirection(0.3, -0.4), { dirX: 0.3, dirZ: -0.4 });
  const c = clampDirection(3, 4);
  assert.ok(Math.abs(c.dirX - 0.6) < 1e-12 && Math.abs(c.dirZ - 0.8) < 1e-12);
});

test('stepMovement does not mutate its input state', () => {
  const state = Object.freeze(at(0, 6));
  stepMovement(state, input(1, 0), zone, DT);
  assert.deepEqual(state, at(0, 6));
});

test('the shared test vectors match the reference implementation', () => {
  const script = fileURLToPath(new URL('./make-movement-vectors.mjs', import.meta.url));
  assert.doesNotThrow(() => execFileSync(process.execPath, [script, '--check'], { stdio: 'pipe' }));
});
