import { stepMovement, type MoveInput, type MoveState } from '@ufj/game-data/movement';
import { describe, expect, it } from 'vitest';
import { loadZone, MVP_ZONE_ID } from '../world/zone';
import { CorrectionSmoother, MovementPredictor } from './prediction';

const zone = loadZone(MVP_ZONE_ID);
const DT = 1 / 30;
const start: MoveState = { x: 0, z: 0, yaw: 0, moving: false, running: false };
const walk: MoveInput = { dirX: 1, dirZ: 0, run: false, yaw: 0 };
const idle: MoveInput = { dirX: 0, dirZ: 0, run: false, yaw: 0 };

/** The authoritative side: applies inputs one by one. */
function serverAfter(inputs: MoveInput[], from: MoveState = start): MoveState {
  return inputs.reduce((state, input) => stepMovement(state, input, zone, DT), from);
}

describe('MovementPredictor', () => {
  it('applies an input immediately and numbers inputs from 1', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    expect(predictor.applyInput(walk)).toBe(1);
    expect(predictor.applyInput(walk)).toBe(2);
    expect(predictor.current.x).toBeCloseTo(2 * zone.movement.walkSpeedMs * DT, 12);
    expect(predictor.previous.x).toBeCloseTo(zone.movement.walkSpeedMs * DT, 12);
    expect(predictor.pendingCount).toBe(2);
  });

  it('finds nothing to correct when the server agrees', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    for (let i = 0; i < 5; i++) predictor.applyInput(walk);
    const predicted = { ...predictor.current };
    const correction = predictor.reconcile(serverAfter([walk, walk, walk]), 3);
    expect(correction.distance).toBe(0);
    expect(predictor.current.x).toBe(predicted.x);
    expect(predictor.pendingCount).toBe(2);
    expect(predictor.ackedSeq).toBe(3);
  });

  it('replays unacknowledged inputs on top of a server state that differs', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    for (let i = 0; i < 4; i++) predictor.applyInput(walk);
    // The server did not move the player for input 1 and applied input 2 normally.
    const server = serverAfter([idle, walk]);
    const before = { ...predictor.current };
    const previousBefore = { ...predictor.previous };
    const correction = predictor.reconcile(server, 2);
    const expected = serverAfter([walk, walk], server);
    expect(predictor.current.x).toBe(expected.x);
    expect(predictor.current.z).toBe(expected.z);
    expect(correction.dx).toBeCloseTo(expected.x - before.x, 12);
    expect(correction.distance).toBeCloseTo(zone.movement.walkSpeedMs * DT, 9);
    // The interpolation start moves by the same offset.
    expect(predictor.previous.x).toBeCloseTo(previousBefore.x + correction.dx, 12);
  });

  it('equals the server exactly once everything is acknowledged', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    const inputs = [walk, walk, { ...walk, run: true }, idle];
    for (const input of inputs) predictor.applyInput(input);
    const server = { ...serverAfter(inputs), x: Math.fround(serverAfter(inputs).x) };
    predictor.reconcile(server, 4);
    expect(predictor.pendingCount).toBe(0);
    expect(predictor.current.x).toBe(server.x);
    expect(predictor.current.z).toBe(server.z);
  });

  it('ignores a state older than one it already processed', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    for (let i = 0; i < 4; i++) predictor.applyInput(walk);
    predictor.reconcile(serverAfter([walk, walk, walk]), 3);
    const after = { ...predictor.current };
    expect(predictor.reconcile({ ...start, x: -5 }, 1).distance).toBe(0);
    expect(predictor.current).toEqual(after);
    expect(predictor.pendingCount).toBe(1);
  });

  it('takes a new server state with an unchanged acknowledgement', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    predictor.applyInput(idle);
    predictor.reconcile(start, 1);
    const moved = { ...start, x: 2 };
    expect(predictor.reconcile(moved, 1).distance).toBeCloseTo(2, 12);
    expect(predictor.current.x).toBe(2);
  });

  it('never holds more than maxPending inputs: a full buffer refuses input and the player stands still', () => {
    const predictor = new MovementPredictor(zone, DT, 3, start);
    expect([predictor.applyInput(walk), predictor.applyInput(walk), predictor.applyInput(walk)]).toEqual([1, 2, 3]);
    expect(predictor.canAcceptInput).toBe(false);
    const stuck = { ...predictor.current };
    for (let i = 0; i < 50; i++) expect(predictor.applyInput(walk)).toBe(0);
    expect(predictor.pendingCount).toBe(3);
    expect(predictor.current).toEqual(stuck);
    // Standing still also means interpolation has nowhere to go.
    expect(predictor.previous).toEqual(stuck);
  });

  it('resumes with the next sequence number once the server acknowledges again', () => {
    const predictor = new MovementPredictor(zone, DT, 3, start);
    for (let i = 0; i < 10; i++) predictor.applyInput(walk);
    predictor.reconcile(serverAfter([walk, walk]), 2);
    expect(predictor.canAcceptInput).toBe(true);
    expect(predictor.applyInput(walk)).toBe(4);
    expect(predictor.pendingCount).toBe(2);
    // The refused inputs were never applied, so the replay still matches the server.
    expect(predictor.current.x).toBeCloseTo(serverAfter([walk, walk, walk, walk]).x, 12);
  });

  it('stops at the shoreline like the reference rule', () => {
    const spawn = zone.world.spawnPoints[0]!;
    const predictor = new MovementPredictor(zone, DT, 600, { ...start, x: spawn.x, z: spawn.z });
    const intoLake: MoveInput = { dirX: 0, dirZ: 1, run: true, yaw: 0 };
    for (let i = 0; i < 300; i++) predictor.applyInput(intoLake);
    const { x, z } = predictor.current;
    const { centerX, centerZ, radiusX, radiusZ } = zone.world.lake;
    expect(((x - centerX) / radiusX) ** 2 + ((z - centerZ) / radiusZ) ** 2).toBeGreaterThanOrEqual(1);
    expect(z).toBeGreaterThan(spawn.z + 3);
  });

  it('rebases onto a confirmed state: pending inputs are abandoned and the difference is reported', () => {
    const predictor = new MovementPredictor(zone, DT, 10, start);
    for (let i = 0; i < 6; i++) predictor.applyInput({ ...walk, yaw: 1.5 });
    const confirmed = serverAfter([walk, walk]);
    const correction = predictor.rebase(confirmed);
    expect(predictor.pendingCount).toBe(0);
    expect(predictor.current).toMatchObject({ x: confirmed.x, z: confirmed.z, moving: false, yaw: 1.5 });
    expect(predictor.previous).toEqual(predictor.current);
    expect(correction.dx).toBeCloseTo(-4 * zone.movement.walkSpeedMs * DT, 12);
    expect(predictor.rebase(confirmed).distance).toBe(0);
  });

  it('rejects a capacity that cannot hold an input', () => {
    expect(() => new MovementPredictor(zone, DT, 0, start)).toThrow(RangeError);
  });
});

describe('CorrectionSmoother', () => {
  it('keeps the drawn position in place when a correction arrives, then lets it catch up', () => {
    const smoother = new CorrectionSmoother(0.1, 3);
    smoother.absorb({ dx: 0.4, dz: -0.3, distance: 0.5 });
    // simulated moved by (+0.4, -0.3); drawn = simulated + offset is unchanged
    expect(smoother.offsetX).toBeCloseTo(-0.4, 12);
    expect(smoother.offsetZ).toBeCloseTo(0.3, 12);
    smoother.decay(0.1);
    expect(smoother.offsetX).toBeCloseTo(-0.4 / Math.E, 9);
    for (let i = 0; i < 200; i++) smoother.decay(1 / 60);
    expect(smoother.offsetX).toBe(0);
    expect(smoother.offsetZ).toBe(0);
  });

  it('decays by the same amount whatever the frame rate', () => {
    const a = new CorrectionSmoother(0.1, 3);
    const b = new CorrectionSmoother(0.1, 3);
    a.absorb({ dx: 1, dz: 0, distance: 1 });
    b.absorb({ dx: 1, dz: 0, distance: 1 });
    for (let i = 0; i < 6; i++) a.decay(1 / 30);
    for (let i = 0; i < 24; i++) b.decay(1 / 120);
    expect(a.offsetX).toBeCloseTo(b.offsetX, 9);
  });

  it('shows a correction larger than the snap distance at once', () => {
    const smoother = new CorrectionSmoother(0.1, 3);
    smoother.absorb({ dx: 5, dz: 0, distance: 5 });
    expect(smoother.offsetX).toBe(0);
  });
});
