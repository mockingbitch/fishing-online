import { authConfig } from './config';

/**
 * Client of the account endpoints (docs/design/phase-4-multiplayer.md, section 2.1).
 * The session lives in an HttpOnly cookie the page never sees; every request sends
 * it with `credentials: 'same-origin'`. Errors are told apart by status so the UI can
 * say what happened: wrong input (400 with a code), not logged in (401), name taken
 * (409), too many attempts (429 with Retry-After), server unavailable (503), or the
 * network itself.
 */

export interface AccountUser {
  userId: string;
  displayName: string;
}

/** One of the player's own catches, as the server stored it. */
export interface CatchEntry {
  speciesId: string;
  weightG: number;
  /** ISO 8601 time. */
  caughtAt: string;
  locationId: string;
}

/** One species the player has caught, from /api/v1/me/journal. Species never caught are not listed. */
export interface JournalSpecies {
  id: string;
  count: number;
  bestG: number;
  /** Weight class id of the best fish, decided by the server. */
  bestClass: string;
  /** ISO 8601 times. */
  bestAt: string;
  firstAt: string;
  /** Weight class ids the player has caught of this species. */
  classesSeen: string[];
}

/** The player's journal as the server works it out (docs/design/phase-5-journal.md, section 6). */
export interface JournalView {
  species: JournalSpecies[];
  /** Stamps earned, with the time of the catch that earned each. */
  stamps: Array<{ id: string; at: string }>;
  stats: { totalCatches: number; totalG: number };
}

export type AuthError =
  /** 400: what was typed breaks a rule; `code` is the server's (invalid_username, invalid_password, invalid_display_name, ...). */
  | { kind: 'invalid'; code: string }
  /** 401: wrong name or password at login; not logged in, or the session was revoked, elsewhere. */
  | { kind: 'unauthorized'; code: string }
  /** 409: the user name is taken. */
  | { kind: 'conflict'; code: string }
  /** 429: too many attempts; try again after this many seconds. */
  | { kind: 'rate-limited'; retryAfterS: number }
  /** 503: the server or its database is not available right now. */
  | { kind: 'unavailable' }
  /** No HTTP answer at all: offline, server down, request aborted. */
  | { kind: 'network'; message: string }
  /** Any other answer, or a body that is not what the contract says. */
  | { kind: 'unexpected'; status: number };

export type AuthResult<T> = { ok: true; value: T } | { ok: false; error: AuthError };

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export interface AuthApi {
  register(username: string, password: string, displayName: string): Promise<AuthResult<AccountUser>>;
  login(username: string, password: string): Promise<AuthResult<AccountUser | null>>;
  logout(): Promise<AuthResult<null>>;
  me(): Promise<AuthResult<AccountUser>>;
  catches(limit?: number): Promise<AuthResult<CatchEntry[]>>;
  /** GET /api/v1/me/journal: 401 without a valid cookie, 503 when the server cannot read it in time. */
  journal(): Promise<AuthResult<JournalView>>;
}

/** Seconds from a Retry-After header (delta-seconds or an HTTP date); 1 when missing or unreadable. */
export function parseRetryAfter(header: string | null, nowMs = Date.now()): number {
  if (header === null) return 1;
  const trimmed = header.trim();
  if (/^\d+$/.test(trimmed)) return Math.max(1, Number(trimmed));
  const at = Date.parse(trimmed);
  if (Number.isFinite(at)) return Math.max(1, Math.ceil((at - nowMs) / 1000));
  return 1;
}

async function errorCode(response: Response): Promise<string> {
  try {
    const body: unknown = await response.json();
    if (body && typeof body === 'object' && typeof (body as { error?: unknown }).error === 'string') return (body as { error: string }).error;
  } catch {
    // No JSON body: the status alone has to do.
  }
  return '';
}

/** Turns a non-2xx response into an AuthError. */
export async function authErrorOf(response: Response): Promise<AuthError> {
  switch (response.status) {
    case 400:
      return { kind: 'invalid', code: await errorCode(response) };
    case 401:
      return { kind: 'unauthorized', code: await errorCode(response) };
    case 409:
      return { kind: 'conflict', code: await errorCode(response) };
    case 429:
      return { kind: 'rate-limited', retryAfterS: parseRetryAfter(response.headers.get('Retry-After')) };
    case 503:
      return { kind: 'unavailable' };
    default:
      return { kind: 'unexpected', status: response.status };
  }
}

function isUser(value: unknown): value is AccountUser {
  return !!value && typeof value === 'object' && typeof (value as AccountUser).userId === 'string' && typeof (value as AccountUser).displayName === 'string';
}

function isCatch(value: unknown): value is CatchEntry {
  const c = value as CatchEntry;
  return !!value && typeof value === 'object' && typeof c.speciesId === 'string' && typeof c.weightG === 'number' && typeof c.caughtAt === 'string' && typeof c.locationId === 'string';
}

const isString = (value: unknown): value is string => typeof value === 'string';
const isCount = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value) && value >= 0;

/** The body of /me/journal checked field by field and copied, or undefined when it breaks the contract. */
export function parseJournal(body: unknown): JournalView | undefined {
  if (!body || typeof body !== 'object') return undefined;
  const { species, stamps, stats } = body as Record<string, unknown>;
  if (!Array.isArray(species) || !Array.isArray(stamps) || !stats || typeof stats !== 'object') return undefined;
  const out: JournalView = { species: [], stamps: [], stats: { totalCatches: 0, totalG: 0 } };
  for (const item of species as unknown[]) {
    const s = item as Record<string, unknown>;
    if (!item || typeof item !== 'object') return undefined;
    if (!isString(s.id) || !isCount(s.count) || !isCount(s.bestG) || !isString(s.bestClass) || !isString(s.bestAt) || !isString(s.firstAt)) return undefined;
    if (!Array.isArray(s.classesSeen) || !s.classesSeen.every(isString)) return undefined;
    out.species.push({ id: s.id, count: s.count, bestG: s.bestG, bestClass: s.bestClass, bestAt: s.bestAt, firstAt: s.firstAt, classesSeen: [...(s.classesSeen as string[])] });
  }
  for (const item of stamps as unknown[]) {
    const s = item as Record<string, unknown>;
    if (!item || typeof item !== 'object' || !isString(s.id) || !isString(s.at)) return undefined;
    out.stamps.push({ id: s.id, at: s.at });
  }
  const t = stats as Record<string, unknown>;
  if (!isCount(t.totalCatches) || !isCount(t.totalG)) return undefined;
  out.stats = { totalCatches: t.totalCatches, totalG: t.totalG };
  return out;
}

export function createAuthApi(fetchFn: FetchLike = (input, init) => fetch(input, init), base: string = authConfig.base): AuthApi {
  async function call<T>(method: 'GET' | 'POST', path: string, body: unknown, read: (response: Response) => Promise<T | undefined>): Promise<AuthResult<T>> {
    let response: Response;
    try {
      response = await fetchFn(`${base}${path}`, {
        method,
        credentials: 'same-origin',
        headers: method === 'POST' ? { 'Content-Type': 'application/json' } : { Accept: 'application/json' },
        body: method === 'POST' ? JSON.stringify(body ?? {}) : undefined,
      });
    } catch (cause) {
      return { ok: false, error: { kind: 'network', message: cause instanceof Error ? cause.message : String(cause) } };
    }
    if (!response.ok) return { ok: false, error: await authErrorOf(response) };
    let value: T | undefined;
    try {
      value = await read(response);
    } catch {
      value = undefined;
    }
    if (value === undefined) return { ok: false, error: { kind: 'unexpected', status: response.status } };
    return { ok: true, value };
  }
  const json = async (response: Response): Promise<unknown> => response.json();
  return {
    register: (username, password, displayName) =>
      call('POST', '/auth/register', { username, password, displayName }, async (response) => {
        const body = await json(response);
        return isUser(body) ? { userId: body.userId, displayName: body.displayName } : undefined;
      }),
    // The contract only promises 200 and the cookie; a body with the user is used when present.
    login: (username, password) =>
      call('POST', '/auth/login', { username, password }, async (response) => {
        const text = await response.text();
        if (text.trim() === '') return null;
        try {
          const body: unknown = JSON.parse(text);
          return isUser(body) ? { userId: body.userId, displayName: body.displayName } : null;
        } catch {
          return null;
        }
      }),
    logout: () => call('POST', '/auth/logout', {}, async () => null),
    me: () =>
      call('GET', '/auth/me', undefined, async (response) => {
        const body = await json(response);
        return isUser(body) ? { userId: body.userId, displayName: body.displayName } : undefined;
      }),
    catches: (limit = authConfig.catchesLimit) =>
      call('GET', `/me/catches?limit=${Math.min(50, Math.max(1, Math.trunc(limit)))}`, undefined, async (response) => {
        const body = await json(response);
        return Array.isArray(body) && body.every(isCatch) ? body.map((c) => ({ speciesId: c.speciesId, weightG: c.weightG, caughtAt: c.caughtAt, locationId: c.locationId })) : undefined;
      }),
    journal: () => call('GET', '/me/journal', undefined, async (response) => parseJournal(await json(response))),
  };
}

/**
 * What a logout attempt achieved. Only a 204 means the session was revoked everywhere (the
 * epoch moved). Every logout answer clears this device's cookie, so after any HTTP answer this
 * device is logged out; but after a 503, a 429 or no answer at all, other tabs and devices, and
 * any copy of the cookie, may still be logged in, and the player must be told so.
 * - done           revoked everywhere
 * - not-logged-in  401: the server no longer accepts this cookie (already revoked, or expired)
 * - failed         not revoked; `retry` says whether trying again from here can still work
 *                  (only when no answer arrived: the cookie is then still on this device)
 */
export type LogoutOutcome =
  | { kind: 'done'; text: string }
  | { kind: 'not-logged-in'; text: string }
  | { kind: 'failed'; text: string; retry: boolean };

export function logoutOutcome(result: AuthResult<null>): LogoutOutcome {
  if (result.ok) return { kind: 'done', text: 'Logged out on every device.' };
  const error = result.error;
  if (error.kind === 'unauthorized') {
    return { kind: 'not-logged-in', text: 'This device is logged out. If other devices may still be logged in, log in and log out again.' };
  }
  const why = authErrorText(error, 'other');
  if (error.kind === 'network') return { kind: 'failed', retry: true, text: `Could not log out on your other devices. ${why} Try again.` };
  return {
    kind: 'failed',
    retry: false,
    text: `Could not log out on your other devices: ${why} This device is logged out; log in and log out again to end the other sessions.`,
  };
}

/** Sentence for an AuthError on the login screen. `action` is what was being tried. */
export function authErrorText(error: AuthError, action: 'login' | 'register' | 'other'): string {
  switch (error.kind) {
    case 'invalid':
      switch (error.code) {
        case 'invalid_username':
          return 'User name: 3 to 20 characters, starting with a letter; only a–z, 0–9 and _.';
        case 'invalid_password':
          return 'Password: 10 to 128 characters, and not the same as the user name.';
        case 'invalid_display_name':
          return 'Display name: 1 to 20 characters, with at least one letter or digit.';
        default:
          return 'The server did not accept what was entered.';
      }
    case 'unauthorized':
      return action === 'login' ? 'Wrong user name or password.' : 'You are not logged in.';
    case 'conflict':
      return 'That user name is taken. Choose another one.';
    case 'rate-limited':
      return `Too many attempts. Try again in ${error.retryAfterS} s.`;
    case 'unavailable':
      return 'The server is not available right now. Try again in a moment.';
    case 'network':
      return 'Cannot reach the server. Check the connection and try again.';
    case 'unexpected':
      return `The server answered unexpectedly (HTTP ${error.status}).`;
  }
}
