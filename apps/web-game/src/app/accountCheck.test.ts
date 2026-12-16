import { describe, expect, it } from 'vitest';
import { meFailure } from './accountCheck';

describe('meFailure', () => {
  it('does not call a rate limit an unreachable server, and checks again after Retry-After', () => {
    expect(meFailure({ kind: 'rate-limited', retryAfterS: 3 })).toEqual({ message: 'Too many requests for this account. Checking again in 3 s.', retryInMs: 3000 });
  });

  it('waits at least a second even when Retry-After is 0', () => {
    expect(meFailure({ kind: 'rate-limited', retryAfterS: 0 }).retryInMs).toBe(1000);
  });

  it('keeps the old texts for a server or network that cannot answer', () => {
    expect(meFailure({ kind: 'unavailable' })).toEqual({ message: 'The server is not available right now.', retryInMs: null });
    expect(meFailure({ kind: 'network', message: 'Failed to fetch' })).toEqual({ message: 'Cannot reach the server.', retryInMs: null });
  });
});
