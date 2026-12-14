import { describe, expect, it } from 'vitest';
import type { JournalView } from '../net/auth';
import { buildJournalModel, isJournalKey, zoneHints, zoneStamps } from './journalModel';

const empty: JournalView = { species: [], stamps: [], stats: { totalCatches: 0, totalG: 0 } };

describe('journal model', () => {
  it('has one empty cell per species of the lake, with its hint, before anything is caught', () => {
    const hints = zoneHints();
    expect(hints.map((h) => h.speciesId)).toEqual(['tilapia', 'common_carp', 'grass_carp']);
    const model = buildJournalModel(empty);
    expect(model.cells).toEqual(hints.map((h) => ({ speciesId: h.speciesId, caught: false, hint: h.hintEn, periodHint: h.periodHint })));
    // When in the day each species bites differently comes from game-data (periodHintEn: the UI is English); not every species has one.
    expect(hints.find((h) => h.speciesId === 'common_carp')?.periodHint).toBe('Comes close to the bank at dusk and at night');
    expect(hints.find((h) => h.speciesId === 'tilapia')?.periodHint).toBe('Feeds little at night');
    expect(hints.find((h) => h.speciesId === 'grass_carp')?.periodHint).toBeNull();
    expect(model.cells[2]).toMatchObject({ caught: false, hint: 'Cruises along the reed edge; drags the float sideways' });
    expect(model.stamps.every((s) => !s.earned && s.at === null)).toBe(true);
    expect(model.stamps.map((s) => s.id)).toContain('journal_complete');
    expect(model.stats).toEqual({ totalCatches: 0, totalG: 0, speciesCaught: 0, speciesTotal: 3 });
  });

  it('fills a caught species from the server and marks earned stamps; unknown ids are left out', () => {
    const model = buildJournalModel({
      species: [
        { id: 'common_carp', count: 12, bestG: 4810, bestClass: 'trophy', bestAt: '2026-12-03T10:00:00Z', firstAt: '2026-12-01T09:00:00Z', classesSeen: ['normal', 'trophy', 'shiny'] },
        { id: 'sea_monster', count: 1, bestG: 99000, bestClass: 'trophy', bestAt: '2026-12-03T10:00:00Z', firstAt: '2026-12-03T10:00:00Z', classesSeen: [] },
      ],
      stamps: [
        { id: 'first_common_carp', at: '2026-12-01T09:00:00Z' },
        { id: 'stamp_from_the_future', at: '2026-12-01T09:00:00Z' },
      ],
      stats: { totalCatches: 13, totalG: 52340 },
    });
    expect(model.cells.map((c) => c.speciesId)).toEqual(['tilapia', 'common_carp', 'grass_carp']);
    const carp = model.cells[1];
    expect(carp).toMatchObject({ caught: true, name: 'Common Carp', count: 12, bestG: 4810, firstAt: '2026-12-01T09:00:00Z' });
    expect(carp?.caught && carp.bestClass?.nameEn).toBe('Trophy');
    expect(carp?.caught && carp.badges.map((b) => b.id)).toEqual(['normal', 'trophy']);
    expect(model.stamps.filter((s) => s.earned).map((s) => s.id)).toEqual(['first_common_carp']);
    expect(model.stamps.some((s) => s.id === 'stamp_from_the_future')).toBe(false);
    expect(model.stats).toMatchObject({ totalCatches: 13, totalG: 52340, speciesCaught: 1 });
  });

  it('lists only the stamps the lake can give: none of a species that does not live there', () => {
    const ids = zoneStamps().map((s) => s.id);
    expect(ids).toEqual(['first_tilapia', 'first_common_carp', 'first_grass_carp', 'journal_complete', 'trophy_tilapia', 'trophy_common_carp', 'trophy_grass_carp']);
    // The snakehead's stamps are in progression.json but the shipped lake has no snakehead.
    expect(ids.some((id) => id.includes('snakehead'))).toBe(false);
    expect(buildJournalModel(empty).stamps.map((s) => s.id)).toEqual(ids);
  });

  it('toggles on J only, not while typing, not on repeat or with a modifier', () => {
    const key = (more: object = {}) => ({ code: 'KeyJ', repeat: false, ctrlKey: false, metaKey: false, altKey: false, target: null, ...more });
    expect(isJournalKey(key())).toBe(true);
    expect(isJournalKey(key({ target: { tagName: 'INPUT' } as unknown as EventTarget }))).toBe(false);
    expect(isJournalKey(key({ target: { tagName: 'textarea' } as unknown as EventTarget }))).toBe(false);
    expect(isJournalKey(key({ target: { tagName: 'DIV', isContentEditable: true } as unknown as EventTarget }))).toBe(false);
    expect(isJournalKey(key({ target: { tagName: 'CANVAS' } as unknown as EventTarget }))).toBe(true);
    expect(isJournalKey(key({ repeat: true }))).toBe(false);
    expect(isJournalKey(key({ ctrlKey: true }))).toBe(false);
    expect(isJournalKey(key({ code: 'KeyK' }))).toBe(false);
  });
});
