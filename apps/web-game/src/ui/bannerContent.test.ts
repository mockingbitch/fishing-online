import { describe, expect, it } from 'vitest';
import type { ConnectionState } from '../net/gameClient';
import type { ReconnectStatus } from '../net/reconnect';
import { bannerContent, sessionLabel, UPDATE_STOPPED_LINE, UPDATE_STOPPED_MESSAGE } from './bannerContent';
import { UPDATE_MESSAGE } from './connectionText';

const prod = { devGameDataSha256: null };
const dev = { devGameDataSha256: 'ab'.repeat(32) };
const mismatch: ConnectionState = { kind: 'rejected', reason: 'game-data-mismatch' };
const connecting: ConnectionState = { kind: 'connecting' };
const connectFailed: ConnectionState = { kind: 'disconnected', reason: 'connect-failed', detail: 'the server closed the connection', code: 1006 };
const waiting: ReconnectStatus = { kind: 'update-wait', reason: 'game-data-mismatch', attempt: 3, atMs: 60_000 };
const attempting: ReconnectStatus = { kind: 'update-wait', reason: 'game-data-mismatch', attempt: 3, atMs: null };

describe('bannerContent after the server refused this build (phase-7-game-data-version.md 13.2)', () => {
  it('keeps the update sentence and Reload through the brief "connecting" of each sparse attempt', () => {
    const between = bannerContent(mismatch, waiting, prod);
    const during = bannerContent(connecting, attempting, prod);
    for (const content of [between, during]) {
      expect(content).toMatchObject({ state: 'rejected', reason: 'game-data-mismatch', title: UPDATE_MESSAGE, actions: ['reload'] });
      expect(content!.line).toMatch(/every 20 seconds/);
    }
    // Identical apart from nothing: the banner does not change when an attempt starts.
    expect(during).toEqual(between);
  });

  it('after the 5 minutes, stops promising that waiting helps and keeps Reload', () => {
    const content = bannerContent(mismatch, { kind: 'gave-up', update: 'game-data-mismatch' }, prod)!;
    expect(content).toMatchObject({ state: 'rejected', reason: 'game-data-mismatch', title: UPDATE_STOPPED_MESSAGE, line: UPDATE_STOPPED_LINE, actions: ['reload'] });
    expect(`${content.title} ${content.line}`).not.toMatch(/wait a minute|Trying again/);
  });

  it('keeps Reload when the last attempt found the server down, with Retry next to it', () => {
    const content = bannerContent(connectFailed, { kind: 'gave-up', update: 'protocol-version' }, prod)!;
    expect(content.actions).toEqual(['reload', 'retry']);
    expect(content.title).toBe(UPDATE_STOPPED_MESSAGE);
    expect(content.detail).toBe('the server closed the connection');
  });

  it('shows the build hash and where to compare it only in development and only for game data', () => {
    expect(bannerContent(mismatch, waiting, prod)!.devLine).toBeNull();
    const line = bannerContent(mismatch, waiting, dev)!.devLine!;
    expect(line).toContain('ab'.repeat(32));
    expect(line).toMatch(/\/api\/v1\/version/);
    expect(line).toMatch(/UFJ_GAME_DATA_DIR/);
    expect(bannerContent(mismatch, { kind: 'gave-up', update: 'game-data-mismatch' }, dev)!.devLine).toBe(line);
    expect(bannerContent({ kind: 'rejected', reason: 'protocol-version' }, { kind: 'update-wait', reason: 'protocol-version', attempt: 1, atMs: 1 }, dev)!.devLine).toBeNull();
  });
});

describe('bannerContent, everything else as before', () => {
  it('has nothing to say while joined', () => {
    expect(bannerContent({ kind: 'joined', playerId: 1, tickRateHz: 30, maxPlayers: 8 }, { kind: 'idle' }, prod)).toBeNull();
  });

  it('offers Retry, not Reload, when an ordinary loss gave up', () => {
    const content = bannerContent(connectFailed, { kind: 'gave-up' }, prod)!;
    expect(content).toMatchObject({ state: 'disconnected', reason: 'connect-failed', actions: ['retry'] });
    expect(bannerContent({ kind: 'rejected', reason: 'session-full' }, { kind: 'gave-up' }, dev)).toMatchObject({ state: 'rejected', actions: ['retry'], devLine: null });
  });

  it('says it is reconnecting during the backoff, and offers Play here when the seat is elsewhere', () => {
    expect(bannerContent(connectFailed, { kind: 'waiting', attempt: 1, atMs: 500 }, prod)).toMatchObject({ state: 'reconnecting', actions: [] });
    expect(bannerContent({ kind: 'disconnected', reason: 'replaced', detail: '', code: 4004 }, { kind: 'elsewhere' }, prod)).toMatchObject({ state: 'elsewhere', actions: ['play-here'] });
  });
});

describe('sessionLabel', () => {
  it('stays "Waiting for update" through the sparse attempts instead of flashing Connecting…', () => {
    expect(sessionLabel(mismatch, waiting)).toEqual({ label: 'Waiting for update', state: 'rejected' });
    expect(sessionLabel(connecting, attempting)).toEqual({ label: 'Waiting for update', state: 'rejected' });
  });

  it('follows the connection otherwise', () => {
    expect(sessionLabel(connecting, { kind: 'trying', attempt: 1 })).toEqual({ label: 'Connecting…', state: 'connecting' });
    expect(sessionLabel(mismatch, { kind: 'gave-up', update: 'game-data-mismatch' })).toEqual({ label: 'Rejected', state: 'rejected' });
    expect(sessionLabel({ kind: 'joined', playerId: 1, tickRateHz: 30, maxPlayers: 8 }, { kind: 'idle' })).toEqual({ label: 'Connected', state: 'joined' });
  });
});
