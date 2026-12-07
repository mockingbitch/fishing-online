import progressionFile from '@ufj/game-data/progression';
import speciesFile from '@ufj/game-data/species';
import type { CatchEntry, JournalView } from '../auth';

/**
 * TEST TOOL ONLY. The fake server's stand-in for the Go server's journal
 * (services/server/internal/progress), so tests and the `?fake` page can show weight
 * classes, CatchNews and the journal panel. It works classes out from game-data the
 * way the design says the server does (docs/design/phase-5-journal.md section 2:
 * frac of the species' gram range, highest class whose fromFrac <= frac). The real
 * client never does this (CLAUDE.md invariant 2); only this fake, which is not part
 * of a production build, does. The Go code is the reference; this copy may lag it.
 */

const classes = progressionFile.weightClasses;
const classIndex = new Map(classes.map((c, i) => [c.id, i]));

/** Weight class id of a fish, as the fake server decides it; '' for an unknown species. */
export function fakeClassOf(speciesId: string, weightG: number): string {
  const sp = speciesFile.species.find((s) => s.id === speciesId);
  if (!sp) return '';
  const minG = Math.round((sp.weightKg[0] ?? 0) * 1000);
  const maxG = Math.round((sp.weightKg[1] ?? 0) * 1000);
  const frac = maxG > minG ? Math.min(1, Math.max(0, (weightG - minG) / (maxG - minG))) : 0;
  let id = classes[0]?.id ?? '';
  for (const c of classes) if (c.fromFrac <= frac) id = c.id;
  return id;
}

interface SpeciesRecord {
  count: number;
  bestG: number;
  bestAt: string;
  firstAt: string;
  /** Fish per class index. */
  perClass: number[];
}

export interface FakeChange {
  personalBest: boolean;
  previousBestG: number;
  newStamps: string[];
}

interface When {
  species?: string;
  speciesAll?: readonly string[];
  minCount?: number;
  minClass?: string;
}

/** One account's journal on the fake server. */
export class FakeJournal {
  private readonly species = new Map<string, SpeciesRecord>();
  private readonly stamps = new Map<string, string>();
  private readonly catches: CatchEntry[] = [];
  private totalG = 0;

  /** Adds a landed fish; returns what it made new (nothing new: no news is sent). */
  add(speciesId: string, weightG: number, at: Date, locationId: string): FakeChange {
    const iso = at.toISOString();
    const cls = classIndex.get(fakeClassOf(speciesId, weightG)) ?? 0;
    let record = this.species.get(speciesId);
    const change: FakeChange = { personalBest: false, previousBestG: 0, newStamps: [] };
    if (!record) {
      record = { count: 0, bestG: 0, bestAt: iso, firstAt: iso, perClass: classes.map(() => 0) };
      this.species.set(speciesId, record);
    } else if (weightG > record.bestG) {
      change.personalBest = true;
      change.previousBestG = record.bestG;
    }
    record.count++;
    record.perClass[cls] = (record.perClass[cls] ?? 0) + 1;
    if (weightG > record.bestG) {
      record.bestG = weightG;
      record.bestAt = iso;
    }
    this.totalG += weightG;
    this.catches.unshift({ speciesId, weightG, caughtAt: iso, locationId });
    for (const s of progressionFile.stamps) {
      if (this.stamps.has(s.id) || !this.met(s.when as When)) continue;
      this.stamps.set(s.id, iso);
      change.newStamps.push(s.id);
    }
    return change;
  }

  view(): JournalView {
    return {
      species: [...this.species.entries()].map(([id, r]) => {
        const seen = classes.filter((_, i) => (r.perClass[i] ?? 0) > 0).map((c) => c.id);
        return { id, count: r.count, bestG: r.bestG, bestClass: fakeClassOf(id, r.bestG), bestAt: r.bestAt, firstAt: r.firstAt, classesSeen: seen };
      }),
      stamps: [...this.stamps.entries()].map(([id, at]) => ({ id, at })),
      stats: { totalCatches: this.catches.length, totalG: this.totalG },
    };
  }

  recent(limit = 20): CatchEntry[] {
    return this.catches.slice(0, limit).map((c) => ({ ...c }));
  }

  private met(when: When): boolean {
    const list = when.speciesAll ?? (when.species ? [when.species] : []);
    const minClass = when.minClass ? (classIndex.get(when.minClass) ?? 0) : 0;
    const minCount = when.minCount ?? 1;
    return list.length > 0 && list.every((id) => {
      const r = this.species.get(id);
      if (!r) return false;
      let n = 0;
      for (let i = minClass; i < r.perClass.length; i++) n += r.perClass[i] ?? 0;
      return n >= minCount;
    });
  }
}
