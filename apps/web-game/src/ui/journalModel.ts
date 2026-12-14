import progressionFile from '@ufj/game-data/progression';
import zonesFile from '@ufj/game-data/zones';
import { speciesName } from '../game/fishing/gear';
import { stamp, weightClass, weightClassList, type StampInfo, type WeightClassInfo } from '../game/journal/progression';
import { DEFAULT_ZONE_ID } from '../game/world/zone';
import type { JournalView } from '../net/auth';

/** A species' hint for the journal, from the zone's journalHints in game-data. */
export interface JournalHint {
  speciesId: string;
  hintEn: string;
  region: string;
  /** When in the day the species behaves differently (game-data periodHintEn; the UI is English), or null. */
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
export function zoneHints(zoneId: string = DEFAULT_ZONE_ID): JournalHint[] {
  const zone = zonesFile.zones.find((z) => z.id === zoneId);
  if (!zone) return [];
  const hints = zone.journalHints as Record<string, { hintEn: string; region: string; periodHintEn?: string } | undefined>;
  const out: JournalHint[] = [];
  for (const speciesId of zone.species) {
    const hint = hints[speciesId];
    if (hint) out.push({ speciesId, hintEn: hint.hintEn, region: hint.region, periodHint: hint.periodHintEn ?? null });
  }
  return out;
}

/**
 * The stamps of game-data that can be earned in a zone, in game-data's order: those whose every
 * species (`when.species`, `when.speciesAll`) is one of the zone's species (zones.json `species`).
 * A stamp naming a species that does not live there (the snakehead's, while it reaches the lake only
 * through a fixture) is left out. An unknown zone has no stamps.
 */
export function zoneStamps(zoneId: string = DEFAULT_ZONE_ID): StampInfo[] {
  const zone = zonesFile.zones.find((z) => z.id === zoneId);
  if (!zone) return [];
  const here = new Set<string>(zone.species);
  const out: StampInfo[] = [];
  for (const s of progressionFile.stamps) {
    const when = s.when as { species?: unknown; speciesAll?: unknown };
    const named = [...(typeof when.species === 'string' ? [when.species] : []), ...(Array.isArray(when.speciesAll) ? when.speciesAll : [])];
    if (!named.every((id) => typeof id === 'string' && here.has(id))) continue;
    const info = stamp(s.id);
    if (info) out.push(info);
  }
  return out;
}

/**
 * What the journal shows, from the server's journal and game-data. One cell per species
 * of the zone (empty until caught; the server lists caught species only), the stamps of
 * game-data that can be earned in the zone (zoneStamps), earned or not, and the totals. Nothing is worked out here that the server
 * did not say: classes and stamps are the server's ids, only turned into names. A species
 * or stamp the server lists that this build does not know is left out.
 */
export function buildJournalModel(view: JournalView, hints: readonly JournalHint[] = zoneHints(), stamps: readonly StampInfo[] = zoneStamps()): JournalModel {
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
  return {
    cells,
    stamps: stamps.map((s) => ({ id: s.id, name: s.nameEn, earned: earned.has(s.id), at: earned.get(s.id) ?? null })),
    stats: {
      totalCatches: view.stats.totalCatches,
      totalG: view.stats.totalG,
      speciesCaught: cells.filter((c) => c.caught).length,
      speciesTotal: cells.length,
    },
  };
}

// The journal key lives in journalKey.ts so the main bundle does not pull the journal model in (the
// panel is loaded lazily); re-exported for the tests and callers that already import it from here.
export { isJournalKey } from './journalKey';
