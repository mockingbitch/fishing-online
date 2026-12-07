import type { CatchNews, FishingResult } from '@ufj/game-protocol';
import type { FrameCue } from '../fishing/frame';
import { speciesName } from '../fishing/gear';
import { weightText } from '../fishing/weightText';
import { journalConfig } from './journalConfig';
import { stamp, weightClass } from './progression';

/** Journal sounds; only ever for the local player's own fish. */
export type JournalSound = 'trophy' | 'personalBest' | 'stamp';

/** One line only the local player sees. */
export interface PersonalNotice {
  id: number;
  kind: 'personal-best' | 'stamp';
  text: string;
}

const kg = weightText;

/** "New personal best: Common Carp 4.81 kg (was 4.10 kg)" */
export function personalBestText(news: Pick<CatchNews, 'speciesId' | 'weightG' | 'previousBestG'>): string {
  const name = speciesName(news.speciesId) ?? 'fish';
  return `New personal best: ${name} ${kg(news.weightG)} (was ${kg(news.previousBestG)})`;
}

/** "Journal stamp: First Tilapia", or null for a stamp id this build does not know. */
export function stampText(id: string): string | null {
  const info = stamp(id);
  return info ? `Journal stamp: ${info.nameEn}` : null;
}

/**
 * The local player's CatchNews as lines on screen, the way React reads them
 * (useSyncExternalStore): it changes only when news arrives or a line expires.
 *
 * The server may send news again after a resume; a news whose catch_tick was already
 * shown is dropped (design section 11, item 4). The key also holds species and weight,
 * so a restarted server whose tick count happens to meet an old one is not mistaken
 * for a repeat.
 */
export class PersonalNews {
  private notices: readonly PersonalNotice[] = [];
  private readonly ages = new Map<number, number>();
  private readonly listeners = new Set<() => void>();
  private readonly shown: string[] = [];
  private nextId = 1;
  /** Accepted news since start; the journal panel fetches again when it moves. */
  accepted = 0;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly get = (): readonly PersonalNotice[] => this.notices;

  /**
   * Takes one CatchNews. Returns the sounds it calls for, in order, appended to `sounds`;
   * nothing for a repeat.
   * @returns whether the news was new
   */
  receive(news: CatchNews, sounds: JournalSound[]): boolean {
    const key = `${news.catchTick}:${news.speciesId}:${news.weightG}`;
    if (this.shown.includes(key)) return false;
    this.shown.push(key);
    if (this.shown.length > journalConfig.dedupeMemory) this.shown.shift();
    this.accepted++;
    const added: PersonalNotice[] = [];
    if (news.personalBest) {
      added.push({ id: this.nextId++, kind: 'personal-best', text: personalBestText(news) });
      sounds.push('personalBest');
    }
    let anyStamp = false;
    for (const id of news.newStamps) {
      const text = stampText(id);
      if (text === null) continue;
      added.push({ id: this.nextId++, kind: 'stamp', text });
      anyStamp = true;
    }
    if (anyStamp) sounds.push('stamp');
    if (added.length > 0) {
      this.notices = [...this.notices, ...added].slice(-journalConfig.personalNoticeMax);
      for (const notice of added) this.ages.set(notice.id, 0);
      this.prune();
      this.publish();
    }
    return true;
  }

  /** Ages the lines; publishes only when one goes away. */
  update(frameSeconds: number): void {
    if (this.notices.length === 0) return;
    let expired = false;
    for (const [id, age] of this.ages) {
      const next = age + frameSeconds;
      this.ages.set(id, next);
      if (next >= journalConfig.personalNoticeSeconds) expired = true;
    }
    if (!expired) return;
    this.notices = this.notices.filter((n) => (this.ages.get(n.id) ?? 0) < journalConfig.personalNoticeSeconds);
    this.prune();
    this.publish();
  }

  dispose(): void {
    this.listeners.clear();
  }

  private prune(): void {
    for (const id of [...this.ages.keys()]) if (!this.notices.some((n) => n.id === id)) this.ages.delete(id);
  }

  private publish(): void {
    for (const listener of [...this.listeners]) listener();
  }
}

/**
 * The journal side of one rendered frame of the local player's fishing: the trophy sound
 * when the player's own fish just landed in a highlighted class (the server's
 * weight_class), then the sounds of any new CatchNews. Another player's fish never gets
 * here: its result goes to the lake board (RemoteActivity), which makes no sound.
 * @param ownResult the local player's newest FishingResult
 * @returns whether the journal changed (a fish landed or news was accepted)
 */
export function collectJournalSounds(
  cues: readonly FrameCue[],
  ownResult: FishingResult | null,
  news: readonly CatchNews[],
  personal: PersonalNews,
  out: JournalSound[],
): boolean {
  out.length = 0;
  let moved = false;
  for (let i = 0; i < cues.length; i++) {
    if (cues[i] !== 'landed') continue;
    moved = true;
    if (weightClass(ownResult?.weightClass ?? '')?.highlight) out.push('trophy');
  }
  for (let i = 0; i < news.length; i++) {
    const item = news[i];
    if (item && personal.receive(item, out)) moved = true;
  }
  return moved;
}
