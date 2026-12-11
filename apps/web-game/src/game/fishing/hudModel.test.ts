import { create } from '@bufbuild/protobuf';
import { CastRejected_Reason, FishingPhase, FishingResult_BreakCause, FishingResult_Outcome, FishingResultSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { fishingConfig } from './fishingConfig';
import { createFishingFrame, type FishingFrame } from './frame';
import { floatInsetWidthM, loadDefaultGear, speciesName } from './gear';
import { createHudModel, fightHint, fillHudModel, HINT_TEXT, noticeText, PROMPTS, resultText, resultTone } from './hudModel';
import { DEFAULT_ZONE_ID } from '../world/zone';

const gear = loadDefaultGear();
const P = FishingPhase;

function frame(changes: Partial<FishingFrame> = {}): FishingFrame {
  return Object.assign(createFishingFrame(), { connected: true, dragN: gear.initialDragN, tickSeconds: 1 / 30 }, changes);
}
/** A calm moment of a fight: no hint applies. */
function fight(changes: Partial<FishingFrame> = {}): FishingFrame {
  return frame({ status: 'fishing', phase: P.FIGHTING, tensionN: 12, breakN: 42, strain: 12 / 42, lineOutM: 15, spoolCapacityM: 50, ...changes });
}
const model = (f: FishingFrame) => fillHudModel(createHudModel(), f, gear);
const result = (init: Parameters<typeof create<typeof FishingResultSchema>>[1]) => create(FishingResultSchema, init);

describe('game-data the HUD relies on', () => {
  it('reads the default loadout', () => {
    expect(gear).toMatchObject({ rodPowerN: 42, maxDragN: 45, initialDragN: 16, dragStepN: 2, spoolCapacityM: 50, breakingStrengthN: 42, slackTensionN: 2, castFlightSeconds: 0.9, castCooldownSeconds: 1, maxFloatDriftM: 1 });
  });
  it('names species in English and does not invent a name for an unknown id', () => {
    expect(speciesName('tilapia')).toBe('Tilapia');
    expect(speciesName('common_carp')).toBe('Common Carp');
    expect(speciesName('grass_carp')).toBe('Grass Carp');
    expect(speciesName('kraken')).toBeNull();
    expect(speciesName('')).toBeNull();
  });
});

describe('float inset width', () => {
  it('shows the furthest drift in game-data with a margin on each side, and never less than the least width', () => {
    const { widthM, driftMarginM } = fishingConfig.zoom;
    // A grass carp carries the float 1 m: seen on the real server, where a 2.4 m inset put it at the very edge.
    expect(floatInsetWidthM(gear.maxFloatDriftM, widthM, driftMarginM)).toBe(3);
    expect(gear.maxFloatDriftM / (floatInsetWidthM(gear.maxFloatDriftM, widthM, driftMarginM) / 2)).toBeLessThanOrEqual(0.7);
    expect(floatInsetWidthM(0, widthM, driftMarginM)).toBe(widthM);
    expect(floatInsetWidthM(0.2, widthM, driftMarginM)).toBe(widthM);
    expect(floatInsetWidthM(2.5, widthM, driftMarginM)).toBe(6);
    expect(floatInsetWidthM(Number.NaN, widthM, driftMarginM)).toBe(widthM);
    expect(floatInsetWidthM(-3, widthM, driftMarginM)).toBe(widthM);
  });
});

describe('prompt line', () => {
  it('has one line per situation', () => {
    expect(model(frame()).prompt).toBe(PROMPTS.idle);
    expect(model(frame({ charging: true, castPower: 0.4 })).prompt).toBe(PROMPTS.charging);
    expect(model(frame({ status: 'cast-pending' })).prompt).toBe(PROMPTS.casting);
    expect(model(frame({ status: 'fishing', phase: P.CASTING })).prompt).toBe(PROMPTS.casting);
    expect(model(frame({ status: 'fishing', phase: P.WAITING })).prompt).toBe(PROMPTS.onWater);
    expect(model(fight()).prompt).toBe(PROMPTS.fighting);
    expect(model(frame({ result: result({ outcome: FishingResult_Outcome.RETRIEVED }), resultSerial: 1 })).prompt).toBe(PROMPTS.result);
  });

  it('does not give the bite away: waiting and biting read the same', () => {
    const waiting = model(frame({ status: 'fishing', phase: P.WAITING }));
    const biting = model(frame({ status: 'fishing', phase: P.BITING }));
    expect(biting).toEqual(waiting);
  });

  it('tells the player on the water to watch the water too, and marks no sign for them', () => {
    expect(PROMPTS.onWater).toMatch(/the float and the water/);
    // Nothing in the HUD model is about surface signs: seeing them is the skill.
    expect(Object.keys(createHudModel()).filter((key) => /sign|arrow|marker|fish/i.test(key))).toEqual([]);
  });

    it('hides everything without a session', () => {
    expect(model(frame({ connected: false })).visible).toBe(false);
    expect(model(frame()).visible).toBe(true);
  });
});

describe('coaching hints', () => {
  it('shows nothing in a calm fight and nothing outside a fight', () => {
    expect(fightHint(fight(), gear)).toBeNull();
    expect(fightHint(frame({ status: 'fishing', phase: P.WAITING, wearing: true, exhausted: true, strain: 1.5 }), gear)).toBeNull();
    expect(fightHint(frame({ status: 'idle', phase: P.FIGHTING, wearing: true }), gear)).toBeNull();
  });

  it('shows each hint for its condition', () => {
    expect(fightHint(fight({ lineOutM: 0.86 * 50 }), gear)).toBe('spool');
    expect(fightHint(fight({ strain: 0.86 }), gear)).toBe('break');
    expect(fightHint(fight({ wearing: true }), gear)).toBe('wearing');
    expect(fightHint(fight({ tensionN: gear.slackTensionN - 0.1 }), gear)).toBe('slack');
    expect(fightHint(fight({ exhausted: true }), gear)).toBe('exhausted');
    expect(fightHint(fight({ reeling: true, slipSpeedMs: 0.4 }), gear)).toBe('heavy');
  });

  it('is exact at the thresholds', () => {
    expect(fightHint(fight({ lineOutM: fishingConfig.hud.spoolWarnShare * 50 }), gear)).toBeNull();
    expect(fightHint(fight({ strain: fishingConfig.hud.strainWarn }), gear)).toBeNull();
    expect(fightHint(fight({ tensionN: gear.slackTensionN }), gear)).toBeNull();
    // Slipping without reeling, or reeling without slipping, is not "heavy".
    expect(fightHint(fight({ reeling: false, slipSpeedMs: 3 }), gear)).toBeNull();
    expect(fightHint(fight({ reeling: true, slipSpeedMs: 0 }), gear)).toBeNull();
  });

  it('orders them: spool, break, wearing, slack, exhausted, heavy', () => {
    const order = ['spool', 'break', 'wearing', 'slack', 'exhausted', 'heavy'] as const;
    expect(Object.keys(HINT_TEXT)).toEqual([...order]);
    const conditions: Record<(typeof order)[number], Partial<FishingFrame>> = {
      spool: { lineOutM: 49 },
      break: { strain: 0.95 },
      wearing: { wearing: true },
      slack: { tensionN: 0.5 },
      exhausted: { exhausted: true },
      heavy: { reeling: true, slipSpeedMs: 1 },
    };
    // With everything from position i on true at once, hint i wins.
    for (let i = 0; i < order.length; i++) {
      const all = Object.assign({}, ...order.slice(i).map((id) => conditions[id]));
      expect(fightHint(fight(all), gear)).toBe(order[i]);
    }
    // And every pair, in both priority directions.
    for (let i = 0; i < order.length; i++) {
      for (let j = i + 1; j < order.length; j++) {
        expect(fightHint(fight({ ...conditions[order[j]!], ...conditions[order[i]!] }), gear)).toBe(order[i]);
      }
    }
  });

  it('uses the spool size the server reports, and the reel from game-data when it reports none', () => {
    expect(fightHint(fight({ lineOutM: 90, spoolCapacityM: 200 }), gear)).toBeNull();
    expect(fightHint(fight({ lineOutM: 180, spoolCapacityM: 200 }), gear)).toBe('spool');
    expect(fightHint(fight({ lineOutM: 44, spoolCapacityM: 0 }), gear)).toBe('spool');
  });
});

describe('tension gauge', () => {
  const max = Math.max(gear.breakingStrengthN, gear.maxDragN) * fishingConfig.hud.gaugeHeadroom;

  it('maps tension, drag, slack zone and break zone onto the gauge', () => {
    const m = model(fight({ tensionN: 21, breakN: 42, strain: 0.5, dragN: 16 }));
    expect(m.gaugeActive).toBe(true);
    expect(m.fillPercent).toBeCloseTo((21 / max) * 100, 9);
    expect(m.dragPercent).toBeCloseTo((16 / max) * 100, 9);
    expect(m.slackPercent).toBeCloseTo((gear.slackTensionN / max) * 100, 9);
    expect(m.breakPercent).toBeCloseTo((42 / max) * 100, 9);
    expect(m.dragText).toBe('Drag 16 N');
    expect(m.lineText).toBe('Line out 15.0 / 50 m');
  });

  it('grows the break zone as the line weakens', () => {
    const fresh = model(fight({ breakN: 42 }));
    const worn = model(fight({ breakN: 30 }));
    expect(100 - worn.breakPercent).toBeGreaterThan(100 - fresh.breakPercent);
    expect(worn.breakPercent).toBeCloseTo((30 / max) * 100, 9);
  });

  it('colours the fill by strain', () => {
    expect(model(fight({ strain: 0.3 })).level).toBe('ok');
    expect(model(fight({ strain: 0.6 })).level).toBe('ok');
    expect(model(fight({ strain: 0.61 })).level).toBe('caution');
    expect(model(fight({ strain: 0.85 })).level).toBe('caution');
    expect(model(fight({ strain: 0.86 })).level).toBe('danger');
  });

  it('is dim and empty outside a fight, with the break zone at the line’s rating and the drag still shown', () => {
    const m = model(frame({ status: 'fishing', phase: P.WAITING, tensionN: 30, strain: 0.9, dragN: 20 }));
    expect(m.gaugeActive).toBe(false);
    expect(m.fillPercent).toBe(0);
    expect(m.level).toBe('ok');
    expect(m.breakPercent).toBeCloseTo((gear.breakingStrengthN / max) * 100, 9);
    expect(m.dragPercent).toBeCloseTo((20 / max) * 100, 9);
    expect(m.lineText).toBe('');
  });

  it('never leaves 0..100 and never shows NaN', () => {
    const m = model(fight({ tensionN: 1e6, breakN: 0, dragN: -5, strain: 2, lineOutM: 3 }));
    expect(m.fillPercent).toBe(100);
    expect(m.dragPercent).toBe(0);
    expect(m.breakPercent).toBeCloseTo((gear.breakingStrengthN / max) * 100, 9);
    const odd = model(fight({ tensionN: Number.NaN }));
    expect(odd.fillPercent).toBe(0);
  });
});

describe('cast power, reel-in button and zoom frame', () => {
  it('shows the power bar only while winding up', () => {
    expect(model(frame()).powerVisible).toBe(false);
    const m = model(frame({ charging: true, castPower: 0.37 }));
    expect(m.powerVisible).toBe(true);
    expect(m.powerPercent).toBeCloseTo(37, 9);
    expect(model(frame({ charging: true, castPower: 7 })).powerPercent).toBe(100);
  });

  it('offers reel-in and the float zoom only while the float is on the water', () => {
    for (const phase of [P.WAITING, P.BITING]) {
      const m = model(frame({ status: 'fishing', phase }));
      expect([m.retrieveVisible, m.zoomVisible]).toEqual([true, true]);
    }
    for (const f of [frame(), frame({ status: 'cast-pending' }), frame({ status: 'fishing', phase: P.CASTING }), fight()]) {
      const m = model(f);
      expect([m.retrieveVisible, m.zoomVisible]).toEqual([false, false]);
    }
    expect(model(frame({ status: 'fishing', phase: P.WAITING, zoomEnabled: false })).zoomVisible).toBe(false);
  });
});

describe('result card', () => {
  const ticks = 30 * 47;

  it('describes a landed fish with name, weight and fight time', () => {
    const text = resultText(result({ outcome: FishingResult_Outcome.LANDED, speciesId: 'common_carp', weightG: 2350, fightTicks: ticks }), 1 / 30);
    expect(text).toBe('Landed: Common Carp, 2.35 kg, after 47 s');
    expect(resultText(result({ outcome: FishingResult_Outcome.LANDED, speciesId: 'tilapia', weightG: 320, fightTicks: 0 }), 1 / 30)).toBe('Landed: Tilapia, 0.32 kg');
    expect(resultText(result({ outcome: FishingResult_Outcome.LANDED, speciesId: 'kraken', weightG: 1000, fightTicks: 30 }), 0)).toBe('Landed: a fish, 1.00 kg');
  });

  it('explains each cause of a broken line and names the fish that got away', () => {
    const text = (breakCause: FishingResult_BreakCause) => resultText(result({ outcome: FishingResult_Outcome.LINE_BREAK, speciesId: 'grass_carp', breakCause }), 1 / 30);
    expect(text(FishingResult_BreakCause.OVERLOAD)).toBe('The line snapped: the drag was too tight for this fish. The Grass Carp got away.');
    expect(text(FishingResult_BreakCause.WORN)).toBe('The line snapped: it was worn from reeling against the runs. The Grass Carp got away.');
    expect(text(FishingResult_BreakCause.SPOOL)).toBe('Out of line, and the line snapped. The Grass Carp got away.');
    expect(text(FishingResult_BreakCause.UNSPECIFIED)).toBe(text(FishingResult_BreakCause.OVERLOAD));
  });

  it('has a line for every other outcome', () => {
    const text = (outcome: FishingResult_Outcome, speciesId = '') => resultText(result({ outcome, speciesId }), 1 / 30);
    expect(text(FishingResult_Outcome.HOOK_LOST, 'tilapia')).toBe('The Tilapia came off: the line was slack for too long.');
    expect(text(FishingResult_Outcome.HOOK_LOST, '')).toBe('The fish came off: the line was slack for too long.');
    expect(text(FishingResult_Outcome.MISS_EARLY)).toBe('Too early: the fish had not taken the bait.');
    expect(text(FishingResult_Outcome.MISS_LATE)).toBe('Too late: the fish let go of the bait.');
    expect(text(FishingResult_Outcome.BAIT_STOLEN)).toBe('The fish stole the bait.');
    expect(text(FishingResult_Outcome.RETRIEVED)).toBe('Reeled in. No fish this time.');
    expect(text(FishingResult_Outcome.UNSPECIFIED)).toBe('The cast is over.');
    expect(text(42 as FishingResult_Outcome)).toBe('The cast is over.');
  });

  it('names no fish on a missed strike in the shipped lake: no zone there has an earlyMiss note (the lake reads as before)', () => {
    const miss = (outcome: FishingResult_Outcome, missedSpeciesId: string, speciesId = '', zoneId: string | null = DEFAULT_ZONE_ID) =>
      resultText(result({ outcome, missedSpeciesId, speciesId }), 1 / 30, zoneId);
    for (const zoneId of [DEFAULT_ZONE_ID, null]) {
      for (const missed of ['snakehead', 'tilapia', 'grass_carp', '', 'kraken']) {
        expect(miss(FishingResult_Outcome.MISS_EARLY, missed, '', zoneId)).toBe('Too early: the fish had not taken the bait.');
        expect(miss(FishingResult_Outcome.MISS_LATE, missed, '', zoneId)).toBe('Too late: the fish let go of the bait.');
      }
    }
    // species_id means "was hooked"; a miss never reads it.
    expect(miss(FishingResult_Outcome.MISS_LATE, '', 'common_carp')).toBe('Too late: the fish let go of the bait.');
    // Other outcomes ignore missed_species_id.
    expect(miss(FishingResult_Outcome.BAIT_STOLEN, 'tilapia')).toBe('The fish stole the bait.');
  });

  it('gives each outcome a tone', () => {
    expect(resultTone(FishingResult_Outcome.LANDED)).toBe('good');
    expect(resultTone(FishingResult_Outcome.RETRIEVED)).toBe('neutral');
    for (const outcome of [FishingResult_Outcome.LINE_BREAK, FishingResult_Outcome.HOOK_LOST, FishingResult_Outcome.MISS_EARLY, FishingResult_Outcome.MISS_LATE, FishingResult_Outcome.BAIT_STOLEN]) {
      expect(resultTone(outcome)).toBe('bad');
    }
  });

  it('puts the card in the model, keyed by the result counter', () => {
    const none = model(frame());
    expect([none.resultKey, none.resultText]).toEqual(['', '']);
    const landed = result({ outcome: FishingResult_Outcome.LANDED, speciesId: 'tilapia', weightG: 500, fightTicks: 300 });
    const m = model(frame({ result: landed, resultSerial: 3 }));
    expect(m).toMatchObject({ resultKey: '3', resultText: 'Landed: Tilapia, 0.50 kg, after 10 s', resultTone: 'good' });
    expect(model(frame({ result: landed, resultSerial: 4 })).resultKey).not.toBe(m.resultKey);
  });
});

describe('cast feedback', () => {
  it('says why a cast was refused, for every reason', () => {
    const text = (reason: CastRejected_Reason) => noticeText({ kind: 'rejected', reason });
    expect(text(CastRejected_Reason.MOVING)).toBe('Stand still to cast.');
    expect(text(CastRejected_Reason.TARGET_NOT_WATER)).toMatch(/would not reach the water/);
    expect(text(CastRejected_Reason.ALREADY_FISHING)).toBe('Your line is already out.');
    expect(text(CastRejected_Reason.INVALID_INPUT)).toMatch(/could not read that cast/);
    expect(text(CastRejected_Reason.TOO_SOON)).toBe('Too soon after the last cast. Wait a moment and cast again.');
    expect(text(CastRejected_Reason.UNSPECIFIED)).toBe('The server refused the cast.');
    expect(text(77 as CastRejected_Reason)).toBe('The server refused the cast.');
    const all = [CastRejected_Reason.MOVING, CastRejected_Reason.TARGET_NOT_WATER, CastRejected_Reason.ALREADY_FISHING, CastRejected_Reason.INVALID_INPUT, CastRejected_Reason.TOO_SOON, CastRejected_Reason.UNSPECIFIED].map(text);
    expect(new Set(all).size).toBe(all.length);
  });

  it('says when the server never answered', () => {
    expect(noticeText({ kind: 'timeout' })).toMatch(/did not answer the cast/);
    expect(model(frame({ notice: { kind: 'timeout' }, noticeSerial: 1 })).noticeText).toMatch(/did not answer/);
    expect(model(frame()).noticeText).toBe('');
  });
});
