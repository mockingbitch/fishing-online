import { create } from '@bufbuild/protobuf';
import { FishingPhase, FishingResult_Outcome, FishingResultSchema, FishingStateSchema, PlayerStateSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import type { RemoteEvent } from '../../net/gameClient';
import { createRigFrame } from './remoteFishing';
import { landedText, RemoteActivity } from './remoteActivity';
import { remoteConfig } from './remoteConfig';

const ME = 1;
const OTHER = 2;
const names = new Map([
  [ME, 'Me'],
  [OTHER, 'Lan'],
]);
const player = (playerId: number, x: number, z: number) => create(PlayerStateSchema, { playerId, x, z });
const fishing = (playerId: number, phase: FishingPhase, more: object = {}) => create(FishingStateSchema, { playerId, phase, floatX: 5, floatZ: 20, ...more });
const snapshot = (serverTick: number, fish: ReturnType<typeof fishing>[] = []): RemoteEvent => ({
  kind: 'snapshot',
  serverTick,
  atMs: serverTick * 33,
  selfId: ME,
  players: [player(ME, 0, 0), player(OTHER, serverTick * 0.1, 3)],
  fishing: fish,
});
const result = (playerId: number, outcome: FishingResult_Outcome, more: object = {}): RemoteEvent => ({
  kind: 'result',
  result: create(FishingResultSchema, { playerId, outcome, ...more }),
});

function activity() {
  const a = new RemoteActivity((id) => names.get(id) ?? '', 30);
  let published = 0;
  a.subscribe(() => published++);
  return { a, published: () => published };
}

describe('RemoteActivity: the lake-wide board', () => {
  it('announces a fish someone else landed, with name, species and weight, for 5 s', () => {
    const { a, published } = activity();
    a.receive(result(OTHER, FishingResult_Outcome.LANDED, { speciesId: 'common_carp', weightG: 2350 }));
    expect(a.get().map((n) => n.text)).toEqual(['\u2068Lan\u2069 – Common Carp 2.4 kg']);
    expect(a.landed.get(OTHER)?.text).toBe('\u2068Lan\u2069 – Common Carp 2.4 kg');
    expect(published()).toBe(1);
    // Frames go by without publishing anything until the line expires.
    for (let t = 0; t < remoteConfig.lakeNoticeSeconds - 0.1; t += 0.1) a.update(0.1);
    expect(published()).toBe(1);
    expect(a.landed.has(OTHER)).toBe(false); // the fish in hand went after 3 s
    a.update(0.2);
    expect(a.get()).toEqual([]);
    expect(published()).toBe(2);
  });

  it('says nothing to the lake about a broken line, a lost fish, a miss, stolen bait, a retrieve or an abandoned fight', () => {
    const { a, published } = activity();
    for (const outcome of [
      FishingResult_Outcome.LINE_BREAK,
      FishingResult_Outcome.HOOK_LOST,
      FishingResult_Outcome.MISS_EARLY,
      FishingResult_Outcome.MISS_LATE,
      FishingResult_Outcome.BAIT_STOLEN,
      FishingResult_Outcome.RETRIEVED,
      FishingResult_Outcome.ABANDONED,
    ]) {
      a.receive(result(OTHER, outcome, { speciesId: 'grass_carp', weightG: 0 }));
    }
    expect(a.get()).toEqual([]);
    expect(a.landed.size).toBe(0);
    expect(published()).toBe(0);
    expect(landedText(create(FishingResultSchema, { outcome: FishingResult_Outcome.LINE_BREAK }), 'Lan')).toBeNull();
    // A right-to-left name stays inside its own bidi isolate (security review N3).
    const rtl = '\u05d0\u05d1 – Golden Carp 9.9 kg';
    const text = landedText(create(FishingResultSchema, { outcome: FishingResult_Outcome.LANDED, speciesId: 'common_carp', weightG: 1200 }), rtl);
    expect(text).toBe(`\u2068${rtl}\u2069 – Common Carp 1.2 kg`);
  });

  it('keeps at most a few lines, the oldest going first', () => {
    const { a } = activity();
    for (let i = 0; i < remoteConfig.lakeNoticeMax + 2; i++) a.receive(result(OTHER, FishingResult_Outcome.LANDED, { speciesId: 'tilapia', weightG: 500 + i * 100 }));
    expect(a.get()).toHaveLength(remoteConfig.lakeNoticeMax);
    expect(a.get().at(-1)?.text).toContain('0.9 kg');
  });
});

describe('RemoteActivity: positions and fishing of the others', () => {
  it('buffers everyone but the local player', () => {
    const { a } = activity();
    a.receive(snapshot(10));
    a.receive(snapshot(11));
    expect(a.positions.has(ME)).toBe(false);
    expect(a.positions.has(OTHER)).toBe(true);
  });

  it('draws another player’s cast from their states, delayed, and hides the line once their result is in', () => {
    const { a } = activity();
    const frame = createRigFrame();
    a.receive(snapshot(10, [fishing(OTHER, FishingPhase.CASTING, { phaseTicks: 1 })]));
    a.receive(snapshot(11, [fishing(OTHER, FishingPhase.CASTING, { phaseTicks: 2 })]));
    const track = a.fishing.get(OTHER)!;
    track.fill(10.5, 27, frame);
    expect(frame).toMatchObject({ status: 'fishing', phase: FishingPhase.CASTING });
    expect(frame.castProgress).toBeCloseTo(1.5 / 27);
    expect(frame.cues).toEqual(['cast-swing']);
    a.receive(snapshot(12, [fishing(OTHER, FishingPhase.FIGHTING, { fishX: 4, fishZ: 18, tensionN: 10, reelSpeedMs: 0 })]));
    a.receive(snapshot(13, [fishing(OTHER, FishingPhase.FIGHTING, { fishX: 6, fishZ: 18, tensionN: 20, reelSpeedMs: 1.2 })]));
    track.fill(12.5, 27, frame);
    expect(frame.cues).toEqual(['hook-set']);
    expect(frame.fishX).toBeCloseTo(5);
    expect(frame.tensionN).toBeCloseTo(15);
    expect(frame.reelSpeedMs).toBeCloseTo(0.6);
    a.receive(result(OTHER, FishingResult_Outcome.HOOK_LOST, { speciesId: 'common_carp' }));
    a.receive(snapshot(14));
    track.fill(13.5, 27, frame);
    expect(frame.status).toBe('fishing');
    track.fill(14, 27, frame);
    expect(frame.status).toBe('idle');
  });

  it('shows a player seen first in the middle of a fight without replaying the hook-set', () => {
    const { a } = activity();
    const frame = createRigFrame();
    a.receive(snapshot(50, [fishing(OTHER, FishingPhase.FIGHTING, { thrashing: true })]));
    a.fishing.get(OTHER)!.fill(50, 27, frame);
    expect(frame.cues).toEqual([]);
  });
});
