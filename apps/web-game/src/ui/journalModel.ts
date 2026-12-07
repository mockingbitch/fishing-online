import zonesFile from '@ufj/game-data/zones';
import { speciesName } from '../game/fishing/gear';
import { stampList, weightClass, weightClassList, type WeightClassInfo } from '../game/journal/progression';
import { MVP_ZONE_ID } from '../game/world/zone';
import type { JournalView } from '../net/auth';

/** A species' hint for the journal, from the zone's journalHints in game-data. */
export interface JournalHint {
  speciesId: string;
  hintEn: string;
  region: string;
  /** When in the day the species behaves differently (game-data periodHintVi), or null. */
  periodHint: string | null;
}

export type JournalCell =
  /** Not caught yet: a dark silhouette and where to look. */
  | { speciesId: string; caught: false; hint: string; periodHint: string | null }
  | {
      speciesId: string;
      caught: true;
      /** As in the empty cell: when in the day to look for it. */
      periodHint: string | null;
      name: string;
      count: number;
      bestG: number;
      /** Name of the best fish's class; null for an id this build does not know. */
      bestClass: WeightClassInfo | null;
      firstAt: string;
      /** Every class caught of this species that this build knows, lowest first. */
      badges: WeightClassInfo[];
    };

export interface JournalModel {
  cells: JournalCell[];
  stamps: Array<{ id: string; name: string; earned: boolean; at: string | null }>;
  stats: { totalCatches: number; totalG: number; speciesCaught: number; speciesTotal: number };
}

/** The hints of a zone, in the zone's species order. */
export function zoneHints(zoneId: string = MVP_ZONE_ID): JournalHint[] {
  const zone = zonesFile.zones.find((z) => z.id === zoneId);
  if (!zone) return [];
  const hints = zone.journalHints as Record<string, { hintEn: string; region: string; periodHintVi?: string } | undefined>;
  const out: JournalHint[] = [];
  for (const speciesId of zone.species) {
    const hint = hints[speciesId];
    if (hint) out.push({ speciesId, hintEn: hint.hintEn, region: hint.region, periodHint: hint.periodHintVi ?? null });
  }
  return out;
}

/**
 * What the journal shows, from the server's journal and game-data. One cell per species
 * of the zone (empty until caught; the server lists caught species only), the stamps of
 * game-data earned or not, and the totals. Nothing is worked out here that the server
 * did not say: classes and stamps are the server's ids, only turned into names. A species
 * or stamp the server lists that this build does not know is left out.
 */
export function buildJournalModel(view: JournalView, hints: readonly JournalHint[] = zoneHints()): JournalModel {
  const caught = new Map(view.species.map((s) => [s.id, s]));
  const cells: JournalCell[] = hints.map((hint) => {
    const s = caught.get(hint.speciesId);
    if (!s || s.count <= 0) return { speciesId: hint.speciesId, caught: false, hint: hint.hintEn, periodHint: hint.periodHint };
    const seen = new Set(s.classesSeen);
    return {
      speciesId: s.id,
      caught: true,
      periodHint: hint.periodHint,
      name: speciesName(s.id) ?? s.id,
      count: s.count,
      bestG: s.bestG,
      bestClass: weightClass(s.bestClass),
      firstAt: s.firstAt,
      badges: weightClassList.filter((c) => seen.has(c.id)),
    };
  });
  const earned = new Map(view.stamps.map((s) => [s.id, s.at]));
  const stamps = stampList.map((s) => ({ id: s.id, name: s.nameEn, earned: earned.has(s.id), at: earned.get(s.id) ?? null }));
  return {
    cells,
    stamps,
    stats: {
      totalCatches: view.stats.totalCatches,
      totalG: view.stats.totalG,
      speciesCaught: cells.filter((c) => c.caught).length,
      speciesTotal: cells.length,
    },
  };
}

/** True when this key press should toggle the journal: J, no modifier, not typing in a field, not a repeat. */
export function isJournalKey(event: Pick<KeyboardEvent, 'code' | 'repeat' | 'ctrlKey' | 'metaKey' | 'altKey'> & { target: EventTarget | null }): boolean {
  if (event.code !== 'KeyJ' || event.repeat || event.ctrlKey || event.metaKey || event.altKey) return false;
  return !isTypingTarget(event.target);
}

function isTypingTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== 'object') return false;
  const el = target as { tagName?: unknown; isContentEditable?: unknown };
  const tag = typeof el.tagName === 'string' ? el.tagName.toUpperCase() : '';
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable === true;
}
