import { describe, expect, it } from 'vitest';
import type { ConnectionState, DisconnectReason, NetView } from './gameClient';
import { reconnectConfig } from './config';
import { classifyLoss, Reconnector, updateReasonOf, type AuthCheck, type ReconnectClient } from './reconnect';
import type { SessionTiming } from './sessionTiming';

const timing: SessionTiming = { presentLeaseS: 0.5, awayAfterS: 3, lostAfterS: 5, reconnectGraceS: 20, hiddenSeatS: 300 };
const lost = (reason: DisconnectReason, code: number | null = null): ConnectionState => ({ kind: 'disconnected', reason, detail: '', code });
const joined: ConnectionState = { kind: 'joined', playerId: 1, tickRateHz: 30, maxPlayers: 8 };

describe('classifyLoss: the table of section 7', () => {
  it.each<[string, ConnectionState, string]>([
    ['timeout', lost('timeout'), 'auto'],
    ['connect-failed', lost('connect-failed'), 'auto'],
    ['connect-failed with 1006 (refused upgrade)', lost('connect-failed', 1006), 'auto'],
    ['join-timeout', lost('join-timeout'), 'auto'],
    ['1006 after the join', lost('closed', 1006), 'auto'],
    ['1001 server restarting', lost('server-shutdown', 1001), 'auto'],
    ['4002 too slow', lost('slow-connection', 4002), 'auto'],
    ['closed without a code', lost('closed'), 'auto'],
    ['1000 normal close', lost('closed', 1000), 'manual'],
    ['1007 malformed', lost('refused-by-server', 1007), 'manual'],
    ['1008 too many messages', lost('refused-by-server', 1008), 'manual'],
    ['4003 idle', lost('idle', 4003), 'manual'],
    ['4004 replaced', lost('replaced', 4004), 'elsewhere'],
    ['4005 logged out', lost('logged-out', 4005), 'login'],
    ['4006 seat released', lost('seat-released', 4006), 'manual'],
    ['protocol error', lost('protocol-error'), 'manual'],
    ['already playing', { kind: 'rejected', reason: 'already-playing' }, 'already-playing'],
    ['lake full', { kind: 'rejected', reason: 'session-full' }, 'manual'],
    // Phase 7: refused builds are manual (Reload); only the Reconnector's sparse update retry follows.
    ['game data mismatch', { kind: 'rejected', reason: 'game-data-mismatch' }, 'manual'],
    ['protocol version', { kind: 'rejected', reason: 'protocol-version' }, 'manual'],
  ])('%s', (_name, state, expected) => {
    expect(classifyLoss(state)).toBe(expected);
  });

  it('has nothing to do while connecting or joined', () => {
    expect(classifyLoss(joined)).toBeNull();
    expect(classifyLoss({ kind: 'connecting' })).toBeNull();
  });
});

/** A client whose state the test sets, recording every connect. */
function harness(options: { checkAuth?: AuthCheck | null; visible?: boolean } = {}) {
  let view: NetView = { state: { kind: 'idle' }, playerCount: 0, rttMs: null };
  const listeners = new Set<() => void>();
  const connects: Array<{ noTakeover: boolean; atMs: number }> = [];
  let nowMs = 0;
  const timers: Array<{ at: number; run: () => void; id: number }> = [];
  let nextId = 1;
  let visible = options.visible ?? true;
  const visibilityListeners = new Set<() => void>();
  let loggedOut = 0;
  const client: ReconnectClient = {
    connect: (o) => {
      connects.push({ noTakeover: o?.noTakeover ?? false, atMs: nowMs });
      set({ kind: 'connecting' });
    },
    subscribe: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    getView: () => view,
  };
  const set = (state: ConnectionState) => {
    view = { state, playerCount: 0, rttMs: null };
    for (const l of [...listeners]) l();
  };
  const reconnector = new Reconnector({
    client,
    timing,
    now: () => nowMs,
    setTimeout: (run, ms) => {
      const id = nextId++;
      timers.push({ at: nowMs + ms, run, id });
      return id;
    },
    clearTimeout: (id) => {
      const i = timers.findIndex((t) => t.id === id);
      if (i >= 0) timers.splice(i, 1);
    },
    isVisible: () => visible,
    onVisibilityChange: (l) => {
      visibilityListeners.add(l);
      return () => visibilityListeners.delete(l);
    },
    checkAuth: options.checkAuth ?? null,
    onLoggedOut: () => loggedOut++,
  });
  const advance = (ms: number) => {
    const until = nowMs + ms;
    for (;;) {
      timers.sort((a, b) => a.at - b.at);
      const next = timers[0];
      if (!next || next.at > until) break;
      timers.shift();
      nowMs = next.at;
      next.run();
    }
    nowMs = until;
  };
  return {
    reconnector,
    connects,
    set,
    advance,
    setVisible: (v: boolean) => {
      visible = v;
      for (const l of [...visibilityListeners]) l();
    },
    get loggedOut() {
      return loggedOut;
    },
    get now() {
      return nowMs;
    },
  };
}

/** Lets pending promise callbacks run. */
const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

describe('Reconnector', () => {
  it('connects first without no_takeover, then reconnects with it after 0.5, 1, 2, 4, 8, 8 s', () => {
    const h = harness();
    h.reconnector.start();
    expect(h.connects).toEqual([{ noTakeover: false, atMs: 0 }]);
    h.set(joined);
    h.set(lost('timeout'));
    const gaps: number[] = [];
    let last = h.now;
    for (let i = 0; i < 6; i++) {
      const before = h.connects.length;
      while (h.connects.length === before) h.advance(50);
      gaps.push(h.now - last);
      expect(h.connects.at(-1)?.noTakeover).toBe(true);
      h.set(lost('connect-failed', 1006));
      last = h.now;
    }
    expect(gaps).toEqual([500, 1000, 2000, 4000, 8000, 8000]);
  });

  it('stops after lostAfterS + reconnectGraceS (25 s) and offers Retry; Retry starts over with no_takeover', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set(lost('closed', 1006));
    for (let t = 0; t < 40_000; t += 100) {
      h.advance(100);
      if (h.reconnector.get().kind === 'trying') h.set(lost('connect-failed', 1006));
    }
    expect(h.reconnector.get().kind).toBe('gave-up');
    expect(h.connects.every((c, i) => i === 0 || c.atMs <= 25_000)).toBe(true);
    const count = h.connects.length;
    h.reconnector.retry();
    expect(h.connects.length).toBe(count + 1);
    expect(h.connects.at(-1)?.noTakeover).toBe(true);
    h.set(joined);
    expect(h.reconnector.get().kind).toBe('idle');
  });

  it('does not reconnect by itself after 1000, 1008, 4003, 4006; 4004 offers "Play here", which takes the seat', () => {
    for (const state of [lost('closed', 1000), lost('refused-by-server', 1008), lost('idle', 4003), lost('seat-released', 4006)]) {
      const h = harness();
      h.reconnector.start();
      h.set(joined);
      h.set(state);
      h.advance(30_000);
      expect(h.connects).toHaveLength(1);
      expect(h.reconnector.get().kind).toBe('gave-up');
    }
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set(lost('replaced', 4004));
    h.advance(30_000);
    expect(h.connects).toHaveLength(1);
    expect(h.reconnector.get().kind).toBe('elsewhere');
    h.reconnector.playHere();
    expect(h.connects.at(-1)?.noTakeover).toBe(false);
  });

  it('goes to the login screen on 4005', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set(lost('logged-out', 4005));
    expect(h.reconnector.get().kind).toBe('logged-out');
    expect(h.loggedOut).toBe(1);
    h.advance(30_000);
    expect(h.connects).toHaveLength(1);
  });

  it('retries ALREADY_PLAYING once, awayAfterS + 0.5 s later; refused again, it offers "Play here"', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set(lost('timeout'));
    h.advance(500);
    expect(h.connects).toHaveLength(2);
    h.set({ kind: 'rejected', reason: 'already-playing' });
    h.advance(3499);
    expect(h.connects).toHaveLength(2);
    h.advance(1);
    expect(h.connects).toHaveLength(3);
    expect(h.connects.at(-1)).toEqual({ noTakeover: true, atMs: 4000 });
    h.set({ kind: 'rejected', reason: 'already-playing' });
    expect(h.reconnector.get().kind).toBe('elsewhere');
    h.advance(30_000);
    expect(h.connects).toHaveLength(3);
    h.reconnector.playHere();
    expect(h.connects.at(-1)?.noTakeover).toBe(false);
  });

  it('after the one retry succeeds, a later ALREADY_PLAYING gets its retry again', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set({ kind: 'rejected', reason: 'already-playing' });
    h.advance(3500);
    h.set(joined);
    h.set({ kind: 'rejected', reason: 'already-playing' });
    expect(h.reconnector.get().kind).toBe('waiting');
  });

  it('asks /auth/me after a failed handshake: 401 goes to the login screen, 503 keeps trying', async () => {
    const answers: Array<'unauthorized' | 'unavailable'> = ['unavailable', 'unauthorized'];
    const h = harness({ checkAuth: async () => answers.shift() ?? 'ok' });
    h.reconnector.start();
    h.set(joined);
    h.set(lost('connect-failed', 1006));
    await flush();
    expect(h.reconnector.get().kind).toBe('waiting');
    h.advance(500);
    expect(h.connects).toHaveLength(2);
    h.set(lost('connect-failed', 1006));
    await flush();
    expect(h.reconnector.get().kind).toBe('logged-out');
    expect(h.loggedOut).toBe(1);
    h.advance(30_000);
    expect(h.connects).toHaveLength(2);
  });

  it('does not ask /auth/me after a timeout of a joined connection', async () => {
    let asked = 0;
    const h = harness({
      checkAuth: async () => {
        asked++;
        return 'ok';
      },
    });
    h.reconnector.start();
    h.set(joined);
    h.set(lost('timeout'));
    await flush();
    expect(asked).toBe(0);
  });

  it('waits while the tab is hidden and tries as soon as it shows, within the window', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.setVisible(false);
    h.set(lost('timeout'));
    h.advance(10_000);
    expect(h.connects).toHaveLength(1);
    expect(h.reconnector.get().kind).toBe('paused');
    h.setVisible(true);
    h.advance(0);
    expect(h.connects).toHaveLength(2);
    // Hidden past the window: Retry instead.
    h.set(lost('connect-failed', 1006));
    h.setVisible(false);
    h.advance(20_000);
    h.setVisible(true);
    expect(h.reconnector.get().kind).toBe('gave-up');
  });

  it('stops everything when disposed', () => {
    const h = harness();
    h.reconnector.start();
    h.set(joined);
    h.set(lost('timeout'));
    h.reconnector.dispose();
    h.advance(30_000);
    expect(h.connects).toHaveLength(1);
  });
});

describe('Reconnector after the server refused this build (phase-7-game-data-version.md section 13.2)', () => {
  const mismatch: ConnectionState = { kind: 'rejected', reason: 'game-data-mismatch' };

  it('knows exactly the two update reasons', () => {
    expect(updateReasonOf(mismatch)).toBe('game-data-mismatch');
    expect(updateReasonOf({ kind: 'rejected', reason: 'protocol-version' })).toBe('protocol-version');
    for (const reason of ['session-full', 'unknown-zone', 'invalid-name', 'already-playing', 'unspecified'] as const) {
      expect(updateReasonOf({ kind: 'rejected', reason })).toBeNull();
    }
    expect(updateReasonOf(lost('connect-failed'))).toBeNull();
  });

  it('uses 20 s and 5 minutes, marked as assumed in the network config', () => {
    expect(reconnectConfig.updateRetryMs).toBe(20_000);
    expect(reconnectConfig.updateRetryWindowMs).toBe(300_000);
  });

  it('tries again only every 20 s, with no_takeover, and stops after 5 minutes on gave-up', () => {
    const h = harness();
    h.reconnector.start();
    h.set(mismatch);
    expect(h.reconnector.get()).toEqual({ kind: 'update-wait', reason: 'game-data-mismatch', attempt: 1, atMs: 20_000 });
    // Each attempt is refused again a little later (the server answers at once).
    for (let guard = 0; guard < 100 && h.reconnector.get().kind === 'update-wait'; guard++) {
      const before = h.connects.length;
      h.advance(20_000);
      if (h.connects.length > before) {
        expect(h.reconnector.get()).toMatchObject({ kind: 'update-wait', atMs: null });
        h.advance(30);
        h.set(mismatch);
      }
    }
    const attempts = h.connects.slice(1);
    expect(attempts.every((c) => c.noTakeover)).toBe(true);
    const gaps = attempts.map((c, i) => c.atMs - (i === 0 ? 0 : attempts[i - 1]!.atMs + 30));
    expect(new Set(gaps)).toEqual(new Set([20_000]));
    // No attempt later than 5 minutes after the first refusal, and none sooner than 20 s apart.
    expect(attempts.at(-1)!.atMs).toBeLessThanOrEqual(300_000);
    expect(attempts.length).toBe(14);
    // gave-up remembers why, so the banner keeps Reload (bannerContent).
    expect(h.reconnector.get()).toEqual({ kind: 'gave-up', update: 'game-data-mismatch' });
    // Nothing more, however long the page stays open.
    h.advance(3_600_000);
    expect(h.connects).toHaveLength(15);
  });

  it('counts the 5 minutes from the first refusal, also for protocol-version', () => {
    const h = harness();
    h.reconnector.start();
    h.set({ kind: 'rejected', reason: 'protocol-version' });
    expect(h.reconnector.get()).toMatchObject({ kind: 'update-wait', reason: 'protocol-version' });
    let refusals = 0;
    while (h.now < 400_000) {
      const before = h.connects.length;
      h.advance(1_000);
      if (h.connects.length > before) {
        refusals++;
        h.set({ kind: 'rejected', reason: 'protocol-version' });
      }
    }
    expect(refusals).toBe(15);
    expect(h.connects.at(-1)!.atMs).toBe(300_000);
    expect(h.reconnector.get().kind).toBe('gave-up');
  });

  it('keeps the 20 s pace when the server is away during its update, instead of the 0.5 s backoff', () => {
    const h = harness();
    h.reconnector.start();
    h.set(mismatch);
    h.advance(20_000);
    expect(h.connects).toHaveLength(2);
    h.set(lost('connect-failed', 1006));
    h.advance(19_999);
    expect(h.connects).toHaveLength(2);
    expect(h.reconnector.get().kind).toBe('update-wait');
    h.advance(1);
    expect(h.connects).toHaveLength(3);
    // The updated server lets the same build in: everything is back to normal.
    h.set(joined);
    expect(h.reconnector.get()).toEqual({ kind: 'idle' });
    // A later ordinary loss gets the ordinary backoff again.
    h.set(lost('timeout'));
    h.advance(500);
    expect(h.connects).toHaveLength(4);
  });

  it('waits for a hidden tab to show before an attempt, and gives up if that is past the 5 minutes', () => {
    const h = harness();
    h.reconnector.start();
    h.set(mismatch);
    h.setVisible(false);
    h.advance(60_000);
    expect(h.connects).toHaveLength(1);
    expect(h.reconnector.get()).toMatchObject({ kind: 'update-wait', atMs: null });
    h.setVisible(true);
    expect(h.connects).toHaveLength(2);
    h.set(mismatch);
    h.setVisible(false);
    h.advance(400_000);
    h.setVisible(true);
    expect(h.connects).toHaveLength(2);
    expect(h.reconnector.get().kind).toBe('gave-up');
  });

  it('leaves other refusals alone: a full lake gives up with no attempt at all', () => {
    const h = harness();
    h.reconnector.start();
    h.set({ kind: 'rejected', reason: 'session-full' });
    h.advance(600_000);
    expect(h.connects).toHaveLength(1);
    expect(h.reconnector.get()).toEqual({ kind: 'gave-up' });
  });
});
