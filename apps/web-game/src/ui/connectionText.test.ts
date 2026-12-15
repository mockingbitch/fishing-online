import { describe, expect, it } from 'vitest';
import type { ConnectionState } from '../net/gameClient';
import { connectionText, UPDATE_MESSAGE } from './connectionText';

describe('connectionText', () => {
  it('tells the player nothing is wrong while idle, connecting or joined', () => {
    const quiet: ConnectionState[] = [
      { kind: 'idle' },
      { kind: 'connecting' },
      { kind: 'joined', playerId: 1, tickRateHz: 30, maxPlayers: 8 },
    ];
    for (const state of quiet) {
      expect(connectionText(state).message).toBeNull();
      expect(connectionText(state).canRetry).toBe(false);
      expect(connectionText(state).canReload).toBe(false);
    }
  });

  it('answers both refusals of this build with one neutral sentence and Reload instead of Retry', () => {
    // Either side may be the older one during a deploy (docs/design/phase-7-game-data-version.md section 13.2).
    for (const reason of ['protocol-version', 'game-data-mismatch'] as const) {
      const text = connectionText({ kind: 'rejected', reason });
      expect(text.message).toBe(UPDATE_MESSAGE);
      expect(text.message).toMatch(/updated.*Reload the page.*server is still updating/);
      expect(text.message).not.toMatch(/out of date/);
      expect(text.canReload).toBe(true);
      expect(text.canRetry).toBe(false);
    }
  });

  it('gives every other rejection and every disconnect its own sentence and a retry, no reload', () => {
    const states: ConnectionState[] = [
      { kind: 'rejected', reason: 'session-full' },
      { kind: 'rejected', reason: 'unknown-zone' },
      { kind: 'rejected', reason: 'invalid-name' },
      { kind: 'rejected', reason: 'unspecified' },
      { kind: 'disconnected', reason: 'connect-failed', detail: '', code: null },
      { kind: 'disconnected', reason: 'join-timeout', detail: '', code: null },
      { kind: 'disconnected', reason: 'closed', detail: '', code: null },
      { kind: 'disconnected', reason: 'timeout', detail: '', code: null },
      { kind: 'disconnected', reason: 'protocol-error', detail: '', code: null },
      { kind: 'disconnected', reason: 'server-shutdown', detail: '', code: null },
      { kind: 'disconnected', reason: 'slow-connection', detail: '', code: null },
      { kind: 'disconnected', reason: 'idle', detail: '', code: null },
      { kind: 'disconnected', reason: 'refused-by-server', detail: '', code: null },
    ];
    const messages = states.map((state) => connectionText(state));
    expect(new Set(messages.map((m) => m.message)).size).toBe(states.length);
    for (const text of messages) {
      expect(text.message).toBeTruthy();
      expect(text.canRetry).toBe(true);
      expect(text.canReload).toBe(false);
    }
    expect(messages.map((m) => m.message)).not.toContain(UPDATE_MESSAGE);
  });

  it('does not name the lake: the same words fit every fishing spot', () => {
    const states: ConnectionState[] = [
      { kind: 'rejected', reason: 'session-full' },
      { kind: 'rejected', reason: 'unknown-zone' },
      { kind: 'disconnected', reason: 'seat-released', detail: '', code: 4006 },
    ];
    for (const state of states) {
      const message = connectionText(state).message!;
      expect(message).not.toMatch(/lake/i);
      expect(message).toMatch(/fishing spot/);
    }
  });
});
