import { create } from '@bufbuild/protobuf';
import { CatchNewsSchema, FishingResult_Outcome, FishingResultSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { journalAudio, scheduleJournal } from '../audio/audioParams';
import { resultText, createHudModel, fillHudModel } from '../fishing/hudModel';
import { createFishingFrame } from '../fishing/frame';
import { landedBadge, RemoteActivity } from '../remote/remoteActivity';
import { journalConfig } from './journalConfig';
import { collectJournalSounds, PersonalNews, personalBestText, stampText, type JournalSound } from './personalNews';
import { weightClass } from './progression';
import { weightText } from '../fishing/weightText';

const landed = (more: object = {}) =>
  create(FishingResultSchema, { playerId: 1, outcome: FishingResult_Outcome.LANDED, speciesId: 'common_carp', weightG: 4810, fightTicks: 0, ...more });
const news = (more: object = {}) => create(CatchNewsSchema, { speciesId: 'common_carp', weightG: 4810, catchTick: 100n, ...more });

describe('weight class and stamp names from game-data', () => {
  it('maps server ids to names and knows which class is highlighted; an unknown id is nothing', () => {
    expect(weightClass('trophy')).toEqual({ id: 'trophy', nameEn: 'Trophy', highlight: true });
    expect(weightClass('good')?.highlight).toBe(false);
    expect(weightClass('')).toBeNull();
    expect(weightClass('legendary')).toBeNull();
    expect(stampText('first_tilapia')).toBe('Journal stamp: First Tilapia');
    expect(stampText('no_such_stamp')).toBeNull();
  });
});

describe('HUD result with the weight class', () => {
  it('adds the class name the server sent, and nothing for an unknown or missing class', () => {
    expect(resultText(landed({ weightClass: 'trophy' }), 1 / 30)).toBe('Landed: Common Carp, 4.81 kg · Trophy');
    expect(resultText(landed({ weightClass: 'normal', weightG: 2000 }), 1 / 30)).toBe('Landed: Common Carp, 2.00 kg · Regular');
    expect(resultText(landed({ weightClass: 'mythic' }), 1 / 30)).toBe('Landed: Common Carp, 4.81 kg');
    expect(resultText(landed({ weightClass: '' }), 1 / 30)).toBe('Landed: Common Carp, 4.81 kg');
  });

  it('marks the card only for a highlighted class of a landed fish', () => {
    const frame = createFishingFrame();
    frame.connected = true;
    const model = createHudModel();
    frame.result = landed({ weightClass: 'trophy' });
    frame.resultSerial = 1;
    expect(fillHudModel(model, frame, gearStub).resultHighlight).toBe(true);
    frame.result = landed({ weightClass: 'good' });
    expect(fillHudModel(model, frame, gearStub).resultHighlight).toBe(false);
    frame.result = create(FishingResultSchema, { outcome: FishingResult_Outcome.HOOK_LOST, weightClass: 'trophy' });
    expect(fillHudModel(model, frame, gearStub).resultHighlight).toBe(false);
  });
});

describe('lake board badge', () => {
  it('shows a badge for a highlighted class only', () => {
    expect(landedBadge(landed({ weightClass: 'trophy' }))).toBe('Trophy');
    expect(landedBadge(landed({ weightClass: 'good' }))).toBeNull();
    expect(landedBadge(landed({ weightClass: 'unknown' }))).toBeNull();
    const a = new RemoteActivity(() => 'Lan', 30);
    a.receive({ kind: 'result', result: landed({ playerId: 9, weightClass: 'trophy' }) });
    a.receive({ kind: 'result', result: landed({ playerId: 9, weightClass: 'normal', weightG: 1600 }) });
    expect(a.get().map((n) => [n.text, n.badge])).toEqual([
      ['\u2068Lan\u2069 – Common Carp 4.8 kg', 'Trophy'],
      ['\u2068Lan\u2069 – Common Carp 1.6 kg', null],
    ]);
  });
});

describe('PersonalNews', () => {
  it('says "New personal best … (was …)" and one line per known stamp, with their sounds in order', () => {
    const p = new PersonalNews();
    const sounds: JournalSound[] = [];
    expect(p.receive(news({ personalBest: true, previousBestG: 4100, newStamps: ['trophy_common_carp', 'made_up'] }), sounds)).toBe(true);
    expect(p.get().map((n) => n.text)).toEqual(['New personal best: Common Carp 4.81 kg (was 4.10 kg)', 'Journal stamp: Trophy Common Carp']);
    expect(sounds).toEqual(['personalBest', 'stamp']);
    expect(personalBestText({ speciesId: 'tilapia', weightG: 880, previousBestG: 700 })).toBe('New personal best: Tilapia 0.88 kg (was 0.70 kg)');
  });

  it('drops news whose catch_tick was already shown, as after a resume', () => {
    const p = new PersonalNews();
    let published = 0;
    p.subscribe(() => published++);
    const sounds: JournalSound[] = [];
    const first = news({ newStamps: ['first_common_carp'] });
    expect(p.receive(first, sounds)).toBe(true);
    expect(p.receive(news({ newStamps: ['first_common_carp'] }), sounds)).toBe(false);
    expect(p.receive(first, sounds)).toBe(false);
    expect(sounds).toEqual(['stamp']);
    expect(p.get()).toHaveLength(1);
    expect(published).toBe(1);
    expect(p.accepted).toBe(1);
    // Another fish (another tick) is news again.
    expect(p.receive(news({ catchTick: 101n, personalBest: true, previousBestG: 4810, weightG: 4900 }), sounds)).toBe(true);
    expect(p.get()).toHaveLength(2);
  });

  it('lets lines expire, publishing only then', () => {
    const p = new PersonalNews();
    let published = 0;
    p.subscribe(() => published++);
    p.receive(news({ newStamps: ['first_common_carp'] }), []);
    for (let t = 0; t < journalConfig.personalNoticeSeconds - 0.2; t += 0.1) p.update(0.1);
    expect(published).toBe(1);
    p.update(0.3);
    expect(p.get()).toEqual([]);
    expect(published).toBe(2);
  });

  it('news with nothing this build can name shows nothing and plays nothing', () => {
    const p = new PersonalNews();
    const sounds: JournalSound[] = [];
    p.receive(news({ newStamps: ['from_a_newer_server'] }), sounds);
    expect(p.get()).toEqual([]);
    expect(sounds).toEqual([]);
  });
});

describe('journal sounds of a frame', () => {
  it('plays the trophy sound for the own landed fish in a highlighted class, then the news', () => {
    const p = new PersonalNews();
    const out: JournalSound[] = [];
    const moved = collectJournalSounds(['landed'], landed({ weightClass: 'trophy' }), [news({ newStamps: ['trophy_common_carp'] })], p, out);
    expect(moved).toBe(true);
    expect(out).toEqual(['trophy', 'stamp']);
  });

  it('plays no trophy sound for a class without highlight, or without an own landing in this frame', () => {
    const p = new PersonalNews();
    const out: JournalSound[] = [];
    expect(collectJournalSounds(['landed'], landed({ weightClass: 'good' }), [], p, out)).toBe(true);
    expect(out).toEqual([]);
    // A spectator: another player's trophy reaches only the lake board; the own fishing has no landed cue.
    expect(collectJournalSounds([], landed({ weightClass: 'trophy' }), [], p, out)).toBe(false);
    expect(out).toEqual([]);
    const a = new RemoteActivity(() => 'Lan', 30);
    a.receive({ kind: 'result', result: landed({ playerId: 9, weightClass: 'trophy' }) });
    expect(a.get()[0]?.badge).toBe('Trophy');
  });

  it('spaces the sounds of one fish by the configured gap, after the landing chime and after sounds still scheduled', () => {
    const starts: number[] = [];
    const busy = scheduleJournal(3, 0, starts);
    expect(starts).toEqual([journalAudio.leadS, journalAudio.leadS + journalAudio.gapS, journalAudio.leadS + 2 * journalAudio.gapS]);
    expect(busy).toBeCloseTo(journalAudio.leadS + 3 * journalAudio.gapS);
    scheduleJournal(1, 2, starts);
    expect(starts).toEqual([2]);
    expect(scheduleJournal(0, 0.4, starts)).toBe(0.4);
    expect(journalAudio.gapS).toBeCloseTo(0.25);
  });
});

const gearStub = {
  breakingStrengthN: 60,
  maxDragN: 50,
  slackTensionN: 2,
  spoolCapacityM: 100,
  initialDragN: 20,
} as unknown as Parameters<typeof fillHudModel>[2];

describe('weight text', () => {
  it('writes the same fish the same way on the result card and in the personal-best line', () => {
    expect(weightText(6990)).toBe('6.99 kg');
    expect(weightText(320)).toBe('0.32 kg');
    expect(weightText(12345)).toBe('12.3 kg');
    expect(resultText(landed({ speciesId: 'grass_carp', weightG: 6990 }), 0)).toContain('6.99 kg');
    expect(personalBestText({ speciesId: 'grass_carp', weightG: 6990, previousBestG: 6900 })).toContain('6.99 kg (was 6.90 kg)');
  });
});
