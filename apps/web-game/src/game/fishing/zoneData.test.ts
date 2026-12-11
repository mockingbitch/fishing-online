import { create } from '@bufbuild/protobuf';
import { FishingResult_Outcome, FishingResultSchema } from '@ufj/game-protocol';
import { describe, expect, it, vi } from 'vitest';

// A stand-in for zones.json: the shipped lake has no snakehead yet (it reaches it only through the
// snakehead-lake fixture), so the zone-dependent paths are checked on small made-up zones.
vi.mock('@ufj/game-data/zones', () => ({
  default: {
    zones: [
      {
        id: 'carp_pond',
        species: ['tilapia', 'common_carp'],
        journalHints: { tilapia: { hintEn: 'x', region: 'r' }, common_carp: { hintEn: 'y', region: 'r' } },
      },
      {
        id: 'reed_lake',
        species: ['tilapia', 'common_carp', 'grass_carp', 'snakehead'],
        journalHints: {
          snakehead: { hintEn: 'z', region: 'r', earlyMissVi: 'Giật sớm: cá lóc chưa nuốt mồi', earlyMissEn: 'Too early: the snakehead had not swallowed yet' },
        },
      },
    ],
  },
}));

const { earlyMissNote, loadDefaultGear, maxFloatDriftM } = await import('./gear');
const { createHudModel, fillHudModel, resultText } = await import('./hudModel');
const { createFishingFrame } = await import('./frame');
const { zoneStamps } = await import('../../ui/journalModel');

describe('zone-dependent game-data on the client', () => {
  it('widens the float inset only for the species of the zone', () => {
    // Carp run 0.8 m; the grass carp drifts and the snakehead runs 1.0 m, but neither lives in the pond.
    expect(maxFloatDriftM('carp_pond')).toBe(0.8);
    expect(maxFloatDriftM('reed_lake')).toBe(1);
    // No zone given, or one game-data does not have: every species counts.
    expect(maxFloatDriftM()).toBe(1);
    expect(maxFloatDriftM('nowhere')).toBe(1);
  });

  it('names the fish of a missed strike only where the zone being fished has an earlyMiss note for it', () => {
    expect(earlyMissNote('snakehead', 'reed_lake')).toBe('Too early: the snakehead had not swallowed yet');
    // A note of another zone never shows; no zone, no note.
    expect(earlyMissNote('snakehead', 'carp_pond')).toBeNull();
    expect(earlyMissNote('snakehead', null)).toBeNull();
    expect(earlyMissNote('snakehead', undefined)).toBeNull();
    expect(earlyMissNote('tilapia', 'reed_lake')).toBeNull();
    const miss = (outcome: FishingResult_Outcome, missedSpeciesId: string, zoneId: string | null) =>
      resultText(create(FishingResultSchema, { outcome, missedSpeciesId }), 1 / 30, zoneId);
    expect(miss(FishingResult_Outcome.MISS_EARLY, 'snakehead', 'reed_lake')).toBe('Too early: the snakehead had not swallowed yet');
    expect(miss(FishingResult_Outcome.MISS_LATE, 'snakehead', 'reed_lake')).toBe('Too late: the Snakehead let go of the bait.');
    // A species without a note in the zone, or a zone without one: the old lines, no name.
    expect(miss(FishingResult_Outcome.MISS_EARLY, 'tilapia', 'reed_lake')).toBe('Too early: the fish had not taken the bait.');
    expect(miss(FishingResult_Outcome.MISS_LATE, 'tilapia', 'reed_lake')).toBe('Too late: the fish let go of the bait.');
    for (const zoneId of ['carp_pond', null]) {
      expect(miss(FishingResult_Outcome.MISS_EARLY, 'snakehead', zoneId)).toBe('Too early: the fish had not taken the bait.');
      expect(miss(FishingResult_Outcome.MISS_LATE, 'snakehead', zoneId)).toBe('Too late: the fish let go of the bait.');
    }
    expect(miss(FishingResult_Outcome.MISS_EARLY, '', 'reed_lake')).toBe('Too early: the fish had not taken the bait.');
  });

  it('the HUD reads the zone from the gear (loadDefaultGear(zone id))', () => {
    const frame = createFishingFrame();
    frame.result = create(FishingResultSchema, { outcome: FishingResult_Outcome.MISS_EARLY, missedSpeciesId: 'snakehead' });
    const gear = loadDefaultGear('reed_lake');
    expect(gear.zoneId).toBe('reed_lake');
    expect(fillHudModel(createHudModel(), frame, gear).resultText).toBe('Too early: the snakehead had not swallowed yet');
    expect(fillHudModel(createHudModel(), frame, loadDefaultGear('carp_pond')).resultText).toBe('Too early: the fish had not taken the bait.');
  });

  it('lists only the stamps whose every species lives in the zone', () => {
    const pond = zoneStamps('carp_pond').map((s) => s.id);
    expect(pond).toEqual(['first_tilapia', 'first_common_carp', 'trophy_tilapia', 'trophy_common_carp']);
    const lake = zoneStamps('reed_lake').map((s) => s.id);
    expect(lake).toContain('journal_complete');
    expect(lake).toContain('first_snakehead');
    expect(lake).toContain('journal_complete_snakehead');
    expect(zoneStamps('nowhere')).toEqual([]);
  });
});
