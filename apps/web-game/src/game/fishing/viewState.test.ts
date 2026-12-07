import { create, type MessageInitShape } from '@bufbuild/protobuf';
import {
  BiteSignalSchema,
  CastRejected_Reason,
  FishingPhase,
  FishingResult_Outcome,
  FishingResultSchema,
  FishingStateSchema,
  type FishingState,
} from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import type { FishingEvent } from '../../net/gameClient';
import { FishingViewState } from './viewState';

const P = FishingPhase;
const state = (phase: FishingPhase, more: MessageInitShape<typeof FishingStateSchema> = {}): FishingState => create(FishingStateSchema, { playerId: 1, phase, floatX: 3, floatZ: 30, ...more });
const snap = (serverTick: number, self: FishingState | null): FishingEvent => ({ kind: 'snapshot', serverTick, atMs: serverTick * 33, self });
const bite = (startTick: number): FishingEvent => ({
  kind: 'bite',
  signal: create(BiteSignalSchema, { playerId: 1, startTick: BigInt(startTick) }),
});
const result = (outcome: FishingResult_Outcome, more: object = {}): FishingEvent => ({
  kind: 'result',
  result: create(FishingResultSchema, { playerId: 1, outcome, ...more }),
});
const rejected = (reason: CastRejected_Reason): FishingEvent => ({ kind: 'cast-rejected', reason });

function feed(view: FishingViewState, ...events: FishingEvent[]) {
  for (const event of events) view.apply(event);
  return view;
}
const cues = (view: FishingViewState) => view.cues.splice(0);

/** A view that has cast and been acknowledged up to `phase` at tick 10. */
function fishingAt(phase: FishingPhase) {
  const view = new FishingViewState();
  view.castSent();
  feed(view, snap(9, state(P.CASTING)), snap(10, state(phase)));
  cues(view);
  return view;
}

describe('FishingViewState: a normal cast', () => {
  it('goes idle -> cast-pending -> fishing -> idle and locks movement in between', () => {
    const view = new FishingViewState();
    expect(view.status).toBe('idle');
    expect(view.movementLocked).toBe(false);
    view.castSent();
    expect(view.status).toBe('cast-pending');
    expect(view.movementLocked).toBe(true);

    feed(view, snap(5, state(P.CASTING)));
    expect(view.status).toBe('fishing');
    expect(view.phase).toBe(P.CASTING);
    expect(cues(view)).toEqual(['cast']);

    feed(view, snap(6, state(P.CASTING)), snap(7, state(P.WAITING)));
    expect(cues(view)).toEqual(['landing']);
    feed(view, bite(12), snap(8, state(P.BITING)));
    expect(view.bite?.startTick).toBe(12n);
    expect(cues(view)).toEqual([]);

    feed(view, snap(9, state(P.FIGHTING, { tensionN: 5 })));
    expect(cues(view)).toEqual(['hook-set']);
    expect(view.bite).toBeNull();
    expect(view.movementLocked).toBe(true);

    feed(view, result(FishingResult_Outcome.LANDED, { speciesId: 'tilapia', weightG: 600 }), snap(10, null));
    expect(view.status).toBe('idle');
    expect(view.movementLocked).toBe(false);
    expect(view.result?.weightG).toBe(600);
    expect(view.resultSerial).toBe(1);
    expect(cues(view)).toEqual(['landed']);
    expect(view.current).toBeNull();
  });

  it('keeps the state before the newest one, and says whether it is in the same phase', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, snap(5, state(P.FIGHTING, { tensionN: 5 })));
    expect(view.previous).toBeNull();
    expect(view.previousSamePhase).toBe(false);
    feed(view, snap(6, state(P.FIGHTING, { tensionN: 7 })));
    expect(view.previous?.tensionN).toBe(5);
    expect(view.current?.tensionN).toBe(7);
    expect(view.previousSamePhase).toBe(true);
    expect([view.previousTick, view.currentTick]).toEqual([5, 6]);
  });

  it('keeps the earlier state across WAITING and BITING, so the float does not jump when a bite starts', () => {
    const view = fishingAt(P.WAITING);
    feed(view, snap(11, state(P.BITING, { floatDy: -0.02 })));
    expect(view.previous?.phase).toBe(P.WAITING);
    expect(view.previousSamePhase).toBe(false);
    expect([view.previousTick, view.currentTick]).toEqual([10, 11]);
    // A snapshot went missing: the two states are simply further apart.
    feed(view, snap(14, state(P.BITING, { floatDy: -0.08 })));
    expect([view.previousTick, view.currentTick]).toEqual([11, 14]);
    // The same snapshot again changes nothing.
    feed(view, snap(14, state(P.BITING, { floatDy: -0.5 })));
    expect(view.current?.floatDy).toBeCloseTo(-0.08, 6);
    expect([view.previousTick, view.currentTick]).toEqual([11, 14]);
  });

  it('raises a thrash cue on each rising edge only', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, snap(11, state(P.FIGHTING, { thrashing: true })), snap(12, state(P.FIGHTING, { thrashing: true })));
    expect(cues(view)).toEqual(['thrash']);
    feed(view, snap(13, state(P.FIGHTING)), snap(14, state(P.FIGHTING, { thrashing: true })));
    expect(cues(view)).toEqual(['thrash']);
  });

  it('gives each outcome its cue', () => {
    const expected: Array<[FishingResult_Outcome, string[]]> = [
      [FishingResult_Outcome.LANDED, ['landed']],
      [FishingResult_Outcome.LINE_BREAK, ['line-break']],
      [FishingResult_Outcome.HOOK_LOST, ['hook-lost']],
      [FishingResult_Outcome.MISS_EARLY, ['miss']],
      [FishingResult_Outcome.MISS_LATE, ['miss']],
      [FishingResult_Outcome.BAIT_STOLEN, ['bait-stolen']],
      [FishingResult_Outcome.RETRIEVED, ['retrieved']],
      [FishingResult_Outcome.UNSPECIFIED, []],
    ];
    for (const [outcome, cue] of expected) {
      const view = fishingAt(P.WAITING);
      feed(view, result(outcome));
      expect(cues(view)).toEqual(cue);
      expect(view.status).toBe('idle');
    }
  });
});

describe('FishingViewState: rejected and unanswered casts', () => {
  it('a rejection ends a pending cast and says why', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, snap(5, null), rejected(CastRejected_Reason.TARGET_NOT_WATER));
    expect(view.status).toBe('idle');
    expect(view.movementLocked).toBe(false);
    expect(view.notice).toEqual({ kind: 'rejected', reason: CastRejected_Reason.TARGET_NOT_WATER });
    expect(view.noticeSerial).toBe(1);
  });

  it('ignores a rejection that has no pending cast: a repeat, or one while fishing', () => {
    const view = new FishingViewState();
    feed(view, rejected(CastRejected_Reason.MOVING));
    expect(view.notice).toBeNull();
    view.castSent();
    feed(view, rejected(CastRejected_Reason.MOVING), rejected(CastRejected_Reason.MOVING));
    expect(view.noticeSerial).toBe(1);
    const fishing = fishingAt(P.WAITING);
    feed(fishing, rejected(CastRejected_Reason.ALREADY_FISHING));
    expect(fishing.status).toBe('fishing');
    expect(fishing.notice).toBeNull();
  });

  it('stays pending through snapshots without an entry: the cast is still on its way', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, snap(5, null), snap(6, null), snap(7, null));
    expect(view.status).toBe('cast-pending');
    expect(view.movementLocked).toBe(true);
  });

  it('gives up on a cast the server never answers, and still accepts a late answer', () => {
    const view = new FishingViewState();
    view.castSent();
    view.castTimedOut();
    expect(view.status).toBe('idle');
    expect(view.notice).toEqual({ kind: 'timeout' });
    view.castTimedOut();
    expect(view.noticeSerial).toBe(1);
    // The server was only slow: its state wins, the player is fishing after all.
    feed(view, snap(40, state(P.CASTING)));
    expect(view.status).toBe('fishing');
    expect(view.notice).toBeNull();
    feed(view, snap(41, state(P.WAITING)), result(FishingResult_Outcome.RETRIEVED));
    expect(view.resultSerial).toBe(1);
  });

  it('a new cast clears the last result and notice', () => {
    const view = fishingAt(P.WAITING);
    feed(view, result(FishingResult_Outcome.RETRIEVED));
    expect(view.result).not.toBeNull();
    view.castSent();
    expect(view.result).toBeNull();
    expect(view.resultSerial).toBe(1);
  });
});

describe('FishingViewState: awkward message orders', () => {
  it('a snapshot without an entry while fishing means idle, even with no result at all', () => {
    const view = fishingAt(P.WAITING);
    feed(view, bite(20), snap(11, null));
    expect(view.status).toBe('idle');
    expect(view.bite).toBeNull();
    expect(view.result).toBeNull();
  });

  it('shows the result when it arrives after the snapshot that dropped the entry', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, snap(11, null));
    expect(view.status).toBe('idle');
    feed(view, result(FishingResult_Outcome.HOOK_LOST, { speciesId: 'tilapia' }));
    expect(view.result?.outcome).toBe(FishingResult_Outcome.HOOK_LOST);
    expect(cues(view)).toEqual(['hook-lost']);
  });

  it('is not pulled back into fishing by the snapshot of the tick the result was decided in', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, result(FishingResult_Outcome.LINE_BREAK), snap(11, state(P.FIGHTING)));
    expect(view.status).toBe('idle');
    expect(view.movementLocked).toBe(false);
    feed(view, snap(12, null));
    expect(view.status).toBe('idle');
    expect(cues(view)).toEqual(['line-break']);
  });

  it('believes a server that keeps reporting a fishing state after a result', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, result(FishingResult_Outcome.LINE_BREAK), snap(11, state(P.FIGHTING)), snap(12, state(P.FIGHTING)));
    expect(view.status).toBe('fishing');
    expect(view.movementLocked).toBe(true);
  });

  it('takes one result per cast: a repeat changes nothing', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, result(FishingResult_Outcome.LANDED, { weightG: 500 }), result(FishingResult_Outcome.LINE_BREAK), snap(11, null), result(FishingResult_Outcome.LANDED));
    expect(view.resultSerial).toBe(1);
    expect(view.result?.outcome).toBe(FishingResult_Outcome.LANDED);
    expect(cues(view)).toEqual(['landed']);
  });

  it('ignores a result when this client never cast', () => {
    const view = new FishingViewState();
    feed(view, result(FishingResult_Outcome.LANDED));
    expect(view.result).toBeNull();
    expect(view.cues).toEqual([]);
  });

  it('a result can end a cast that was never acknowledged by a snapshot', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, result(FishingResult_Outcome.RETRIEVED));
    expect(view.status).toBe('idle');
    expect(view.resultSerial).toBe(1);
  });

  it('recovers when a repeated old result lands on a new cast', () => {
    const view = fishingAt(P.WAITING);
    feed(view, result(FishingResult_Outcome.RETRIEVED), snap(11, null));
    view.castSent();
    // The same result again, now taken for the new cast: wrong, but not sticky.
    feed(view, result(FishingResult_Outcome.RETRIEVED), snap(12, null), snap(13, state(P.CASTING)), snap(14, state(P.CASTING)));
    expect(view.status).toBe('fishing');
    expect(view.movementLocked).toBe(true);
  });

  it('skips a state older than the one it has', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, snap(12, state(P.FIGHTING, { tensionN: 9 })), snap(11, state(P.FIGHTING, { tensionN: 1 })), snap(12, state(P.FIGHTING, { tensionN: 2 })));
    expect(view.current?.tensionN).toBe(9);
    expect(view.currentTick).toBe(12);
  });

  it('keeps a bite signal that arrives before the snapshot showing BITING, or while the cast is pending', () => {
    const waiting = fishingAt(P.WAITING);
    feed(waiting, bite(30));
    expect(waiting.bite?.startTick).toBe(30n);
    const pending = new FishingViewState();
    pending.castSent();
    feed(pending, bite(30), snap(5, state(P.WAITING)));
    expect(pending.bite?.startTick).toBe(30n);
  });

  it('ignores a repeated or older bite signal and takes a newer one', () => {
    const view = fishingAt(P.WAITING);
    feed(view, bite(30));
    const first = view.bite;
    feed(view, bite(30), bite(12));
    expect(view.bite).toBe(first);
    feed(view, bite(90));
    expect(view.bite?.startTick).toBe(90n);
  });

  it('ignores a bite signal while idle or in a fight', () => {
    const idle = new FishingViewState();
    feed(idle, bite(5));
    expect(idle.bite).toBeNull();
    const fight = fishingAt(P.FIGHTING);
    feed(fight, bite(50));
    expect(fight.bite).toBeNull();
  });

  it('accepts a bite signal whose start is long past or far ahead; playing it is up to the clock', () => {
    const view = fishingAt(P.WAITING);
    feed(view, bite(0));
    expect(view.bite?.startTick).toBe(0n);
    feed(view, bite(10_000_000));
    expect(view.bite?.startTick).toBe(10_000_000n);
  });

  it('does not carry a bite signal into the next cast', () => {
    const view = fishingAt(P.WAITING);
    feed(view, bite(30), result(FishingResult_Outcome.MISS_EARLY));
    expect(view.bite).toBeNull();
    view.castSent();
    feed(view, snap(20, state(P.WAITING)));
    expect(view.bite).toBeNull();
  });

  it('copes with a phase this client does not know', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, snap(5, state(99 as FishingPhase)));
    expect(view.status).toBe('fishing');
    expect(view.movementLocked).toBe(true);
    feed(view, snap(6, null));
    expect(view.status).toBe('idle');
  });

  it('reset forgets everything, including ticks, so a new session on a restarted server works', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, result(FishingResult_Outcome.LANDED));
    view.reset();
    expect(view.status).toBe('idle');
    expect(view.result).toBeNull();
    expect(view.cues).toEqual([]);
    // Ticks start low again after a reconnect.
    view.castSent();
    feed(view, snap(2, state(P.CASTING)));
    expect(view.status).toBe('fishing');
  });
});

describe('FishingViewState: the own float for surface signs (G1, as room.go counts it)', () => {
  const far = { floatX: 0, floatZ: 24 };
  it('counts the float from the tick it lands, through bite and fight, not while it flies', () => {
    const view = new FishingViewState();
    view.castSent();
    feed(view, snap(9, state(P.CASTING, far)));
    expect(view.ownFloatAt(9)).toBeNull();
    feed(view, snap(10, state(P.WAITING, far)), snap(11, state(P.BITING, far)), snap(12, state(P.FIGHTING, { floatX: 1, floatZ: 23 })));
    expect(view.ownFloatAt(9)).toBeNull();
    // Only the newest position is kept: signs are drawn within a frame or two of their tick.
    expect(view.ownFloatAt(10)).toEqual({ x: 1, z: 23 });
    expect(view.ownFloatAt(12)).toEqual({ x: 1, z: 23 });
    // Still fighting: later ticks too.
    expect(view.ownFloatAt(40)).toEqual({ x: 1, z: 23 });
  });

  it('still counts it on the tick a result arrives for, before that tick\'s snapshot, and not after', () => {
    const view = fishingAt(P.BITING);
    // The result of tick 11 comes before the snapshot of tick 11.
    feed(view, result(FishingResult_Outcome.MISS_EARLY), snap(11, null));
    expect(view.status).toBe('idle');
    expect(view.ownFloatAt(11)).toEqual({ x: 3, z: 30 });
    expect(view.ownFloatAt(12)).toBeNull();
  });

  it('ends on the tick a snapshot has no entry or a phase off the water, and forgets everything on reset', () => {
    const quiet = fishingAt(P.WAITING);
    feed(quiet, snap(11, null));
    expect(quiet.ownFloatAt(11)).not.toBeNull();
    expect(quiet.ownFloatAt(12)).toBeNull();
    const view = fishingAt(P.WAITING);
    view.reset();
    expect(view.ownFloatAt(10)).toBeNull();
    // A new cast starts a new span; signs from the old one's ticks after it ended stay without it.
    const again = fishingAt(P.WAITING);
    feed(again, result(FishingResult_Outcome.RETRIEVED), snap(11, null));
    again.castSent();
    feed(again, snap(20, state(P.CASTING)), snap(21, state(P.WAITING, far)));
    expect(again.ownFloatAt(15)).toBeNull();
    expect(again.ownFloatAt(21)).toEqual({ x: 0, z: 24 });
  });
});

describe('FishingViewState: resync after Welcome.resumed', () => {
  it('takes the first state as the way things are: no hook-set, no thrash, no cast cue', () => {
    const view = fishingAt(P.WAITING);
    feed(view, { kind: 'resumed' }, snap(500, state(P.FIGHTING, { thrashing: true, tensionN: 12 })));
    expect(view.status).toBe('fishing');
    expect(view.phase).toBe(P.FIGHTING);
    expect(cues(view)).toEqual([]);
    // From there on, moments are news again.
    feed(view, snap(501, state(P.FIGHTING, { thrashing: false })), snap(502, state(P.FIGHTING, { thrashing: true })));
    expect(cues(view)).toEqual(['thrash']);
    feed(view, result(FishingResult_Outcome.LANDED, { speciesId: 'common_carp', weightG: 2000 }));
    expect(view.result?.outcome).toBe(FishingResult_Outcome.LANDED);
    expect(cues(view)).toEqual(['landed']);
  });

  it('a page that never cast (castSerial 0) still shows the result resent after a resume', () => {
    const view = new FishingViewState();
    feed(view, result(FishingResult_Outcome.LANDED));
    expect(view.result).toBeNull(); // a stray, without a resume
    feed(view, { kind: 'resumed' }, result(FishingResult_Outcome.ABANDONED, { speciesId: 'grass_carp' }));
    expect(view.result?.outcome).toBe(FishingResult_Outcome.ABANDONED);
    expect(view.status).toBe('idle');
    // Only that one: a second resend is a repeat.
    const serial = view.resultSerial;
    feed(view, result(FishingResult_Outcome.ABANDONED, { speciesId: 'grass_carp' }));
    expect(view.resultSerial).toBe(serial);
  });

  it('does not show twice a result it already showed before the connection dropped', () => {
    const view = fishingAt(P.FIGHTING);
    feed(view, result(FishingResult_Outcome.LINE_BREAK, { speciesId: 'common_carp', fightTicks: 90 }));
    const serial = view.resultSerial;
    cues(view);
    feed(view, { kind: 'resumed' }, result(FishingResult_Outcome.LINE_BREAK, { speciesId: 'common_carp', fightTicks: 90 }));
    expect(view.resultSerial).toBe(serial);
    expect(cues(view)).toEqual([]);
  });

  it('after a resume into a cast, a result of that cast is accepted once', () => {
    const view = new FishingViewState();
    feed(view, { kind: 'resumed' }, snap(40, state(P.WAITING)));
    expect(cues(view)).toEqual([]);
    feed(view, result(FishingResult_Outcome.BAIT_STOLEN), result(FishingResult_Outcome.BAIT_STOLEN));
    expect(view.resultSerial).toBe(1);
    expect(cues(view)).toEqual(['bait-stolen']);
  });
});
