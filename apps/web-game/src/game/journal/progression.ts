import progressionFile from '@ufj/game-data/progression';

/**
 * Names for the ids the server sends (weight classes, journal stamps), from game-data's
 * progression.json. The client never works a class out from a weight: the server
 * decides it (CLAUDE.md invariant 2). An id this build does not know shows nothing.
 */
export interface WeightClassInfo {
  id: string;
  nameEn: string;
  /** Gets a badge on the lake board and, for the player's own fish, the trophy sound. */
  highlight: boolean;
}

export interface StampInfo {
  id: string;
  nameEn: string;
}

const classes = new Map<string, WeightClassInfo>(progressionFile.weightClasses.map((c) => [c.id, { id: c.id, nameEn: c.nameEn, highlight: c.highlight }]));
const stamps = new Map<string, StampInfo>(progressionFile.stamps.map((s) => [s.id, { id: s.id, nameEn: s.nameEn }]));

/** Weight classes in the order of game-data, lowest first. */
export const weightClassList: readonly WeightClassInfo[] = [...classes.values()];
/** Journal stamps in the order of game-data. */
export const stampList: readonly StampInfo[] = [...stamps.values()];

/** The class named by a server id, or null for '' and for an id this build does not know. */
export function weightClass(id: string): WeightClassInfo | null {
  return id === '' ? null : (classes.get(id) ?? null);
}

/** The stamp named by a server id, or null for an id this build does not know. */
export function stamp(id: string): StampInfo | null {
  return stamps.get(id) ?? null;
}
