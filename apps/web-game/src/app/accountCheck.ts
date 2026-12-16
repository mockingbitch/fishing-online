import type { AuthError } from '../net/auth';

/** What the page shows when /auth/me gave no account, and when it checks again by itself. */
export interface MeFailure {
  message: string;
  /** Check again by itself after this long; null: only the "Try again" button. */
  retryInMs: number | null;
}

/**
 * The "cannot check the account" screen for an /auth/me failure other than 401. A 429 is the
 * server's per-account limit (security review S5), not a server that cannot be reached: it
 * says so and checks again once Retry-After has passed.
 */
export function meFailure(error: Exclude<AuthError, { kind: 'unauthorized' }>): MeFailure {
  switch (error.kind) {
    case 'unavailable':
      return { message: 'The server is not available right now.', retryInMs: null };
    case 'rate-limited': {
      const s = Math.max(1, error.retryAfterS);
      return { message: `Too many requests for this account. Checking again in ${s} s.`, retryInMs: s * 1000 };
    }
    default:
      return { message: 'Cannot reach the server.', retryInMs: null };
  }
}
