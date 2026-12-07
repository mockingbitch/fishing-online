import { describe, expect, it } from 'vitest';
import { authErrorText, createAuthApi, logoutOutcome, parseRetryAfter, type FetchLike } from './auth';

type Call = { url: string; init: RequestInit | undefined };

function fakeFetch(respond: (call: Call) => Response | Promise<Response>) {
  const calls: Call[] = [];
  const fetchFn: FetchLike = async (url, init) => {
    const call = { url, init };
    calls.push(call);
    return respond(call);
  };
  return { calls, api: createAuthApi(fetchFn, '/api/v1') };
}

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } });

describe('auth API', () => {
  it('registers with JSON, the cookie sent same-origin, and returns the account', async () => {
    const { calls, api } = fakeFetch(() => json(201, { userId: 'u-1', displayName: 'Ngư ông' }));
    const result = await api.register('ngu_ong', 'long enough pw', 'Ngư ông');
    expect(result).toEqual({ ok: true, value: { userId: 'u-1', displayName: 'Ngư ông' } });
    expect(calls[0]?.url).toBe('/api/v1/auth/register');
    expect(calls[0]?.init?.method).toBe('POST');
    expect(calls[0]?.init?.credentials).toBe('same-origin');
    expect((calls[0]?.init?.headers as Record<string, string>)['Content-Type']).toBe('application/json');
    expect(JSON.parse(String(calls[0]?.init?.body))).toEqual({ username: 'ngu_ong', password: 'long enough pw', displayName: 'Ngư ông' });
  });

  it('tells 400 codes, 401, 409, 429 with Retry-After, 503 and a network failure apart', async () => {
    const cases: Array<[Response | Error, unknown]> = [
      [json(400, { error: 'invalid_username' }), { kind: 'invalid', code: 'invalid_username' }],
      [json(400, { error: 'invalid_password' }), { kind: 'invalid', code: 'invalid_password' }],
      [json(400, { error: 'invalid_display_name' }), { kind: 'invalid', code: 'invalid_display_name' }],
      [json(409, { error: 'username_taken' }), { kind: 'conflict', code: 'username_taken' }],
      [json(401, { error: 'invalid_credentials' }), { kind: 'unauthorized', code: 'invalid_credentials' }],
      [json(429, { error: 'rate_limited' }, { 'Retry-After': '7' }), { kind: 'rate-limited', retryAfterS: 7 }],
      [json(429, undefined), { kind: 'rate-limited', retryAfterS: 1 }],
      [json(503, { error: 'unavailable' }), { kind: 'unavailable' }],
      [new Response('oops', { status: 500 }), { kind: 'unexpected', status: 500 }],
      [new TypeError('Failed to fetch'), { kind: 'network', message: 'Failed to fetch' }],
    ];
    for (const [answer, error] of cases) {
      const { api } = fakeFetch(() => {
        if (answer instanceof Error) throw answer;
        return answer;
      });
      expect(await api.register('abc', 'pw', 'n')).toEqual({ ok: false, error });
    }
  });

  it('logs in with an empty 200 body or one that carries the user', async () => {
    expect(await fakeFetch(() => new Response(null, { status: 200 })).api.login('abc', 'pw')).toEqual({ ok: true, value: null });
    expect(await fakeFetch(() => json(200, { userId: 'u', displayName: 'D' })).api.login('abc', 'pw')).toEqual({ ok: true, value: { userId: 'u', displayName: 'D' } });
    expect(await fakeFetch(() => json(401, { error: 'invalid_credentials' })).api.login('abc', 'pw')).toEqual({ ok: false, error: { kind: 'unauthorized', code: 'invalid_credentials' } });
  });

  it('asks who is logged in with GET /auth/me: 200, 401 or 503', async () => {
    const ok = fakeFetch(() => json(200, { userId: 'u', displayName: 'D' }));
    expect(await ok.api.me()).toEqual({ ok: true, value: { userId: 'u', displayName: 'D' } });
    expect(ok.calls[0]?.init?.method).toBe('GET');
    expect(ok.calls[0]?.init?.credentials).toBe('same-origin');
    expect(await fakeFetch(() => json(401, { error: 'unauthorized' })).api.me()).toMatchObject({ ok: false, error: { kind: 'unauthorized' } });
    expect(await fakeFetch(() => json(503, {})).api.me()).toEqual({ ok: false, error: { kind: 'unavailable' } });
    // A 200 without the fields the contract promises is not a login.
    expect(await fakeFetch(() => json(200, { id: 1 })).api.me()).toEqual({ ok: false, error: { kind: 'unexpected', status: 200 } });
  });

  it('logs out with POST and an empty object, 204 is success', async () => {
    const { calls, api } = fakeFetch(() => new Response(null, { status: 204 }));
    expect(await api.logout()).toEqual({ ok: true, value: null });
    expect(calls[0]?.url).toBe('/api/v1/auth/logout');
    expect(calls[0]?.init?.body).toBe('{}');
  });

  it('reads the own catches, clamping the limit to 1..50', async () => {
    const rows = [{ speciesId: 'common_carp', weightG: 2350, caughtAt: '2026-12-03T10:00:00Z', locationId: 'lake_1' }];
    const { calls, api } = fakeFetch(() => json(200, rows));
    expect(await api.catches(200)).toEqual({ ok: true, value: rows });
    expect(calls[0]?.url).toBe('/api/v1/me/catches?limit=50');
    await api.catches(0);
    expect(calls[1]?.url).toBe('/api/v1/me/catches?limit=1');
    expect(await fakeFetch(() => json(200, [{ speciesId: 1 }])).api.catches()).toEqual({ ok: false, error: { kind: 'unexpected', status: 200 } });
    expect(await fakeFetch(() => json(401, {})).api.catches()).toMatchObject({ ok: false, error: { kind: 'unauthorized' } });
  });

  it('reads the journal with a GET to /me/journal and checks its shape', async () => {
    const body = {
      species: [{ id: 'common_carp', count: 12, bestG: 4810, bestClass: 'trophy', bestAt: '2026-12-03T10:00:00Z', firstAt: '2026-12-01T09:00:00Z', classesSeen: ['normal', 'trophy'] }],
      stamps: [{ id: 'first_common_carp', at: '2026-12-01T09:00:00Z' }],
      stats: { totalCatches: 31, totalG: 52340 },
    };
    const { calls, api } = fakeFetch(() => json(200, body));
    expect(await api.journal()).toEqual({ ok: true, value: body });
    expect(calls[0]?.url).toBe('/api/v1/me/journal');
    expect(calls[0]?.init?.method).toBe('GET');
    expect(calls[0]?.init?.credentials).toBe('same-origin');
    // A body that breaks the contract is an unexpected answer, not a half-filled journal.
    for (const broken of [{}, { ...body, stats: { totalCatches: 'many', totalG: 0 } }, { ...body, species: [{ ...body.species[0], classesSeen: [1] }] }, { ...body, stamps: [{ id: 'x' }] }]) {
      expect(await fakeFetch(() => json(200, broken)).api.journal()).toEqual({ ok: false, error: { kind: 'unexpected', status: 200 } });
    }
  });

  it('tells the journal errors apart: 401 not logged in, 503 unavailable, no answer', async () => {
    expect(await fakeFetch(() => json(401, { error: 'unauthorized' })).api.journal()).toEqual({ ok: false, error: { kind: 'unauthorized', code: 'unauthorized' } });
    expect(await fakeFetch(() => json(503, { error: 'unavailable' })).api.journal()).toEqual({ ok: false, error: { kind: 'unavailable' } });
    expect(await fakeFetch(() => json(500, {})).api.journal()).toEqual({ ok: false, error: { kind: 'unexpected', status: 500 } });
    const offline = await fakeFetch(() => {
      throw new Error('offline');
    }).api.journal();
    expect(offline).toEqual({ ok: false, error: { kind: 'network', message: 'offline' } });
  });

  it('reads Retry-After as seconds or as a date', () => {
    expect(parseRetryAfter('5')).toBe(5);
    expect(parseRetryAfter(null)).toBe(1);
    expect(parseRetryAfter('0')).toBe(1);
    expect(parseRetryAfter(new Date(10_000 + 3_000).toUTCString(), 10_000)).toBe(3);
    expect(parseRetryAfter('soon')).toBe(1);
  });

  it('has a sentence for every error the login screen can show', () => {
    expect(authErrorText({ kind: 'unauthorized', code: 'invalid_credentials' }, 'login')).toBe('Wrong user name or password.');
    expect(authErrorText({ kind: 'rate-limited', retryAfterS: 12 }, 'login')).toContain('12 s');
    expect(authErrorText({ kind: 'conflict', code: 'username_taken' }, 'register')).toContain('taken');
    expect(authErrorText({ kind: 'invalid', code: 'invalid_password' }, 'register')).toContain('10 to 128');
  });

  it('counts a logout as done everywhere only on 204; 503, 429 or no answer say the other devices may still be logged in', async () => {
    const outcome = async (respond: () => Response) =>
      logoutOutcome(
        await fakeFetch(() => {
          return respond();
        }).api.logout(),
      );
    expect(await outcome(() => new Response(null, { status: 204 }))).toMatchObject({ kind: 'done' });
    const unavailable = await outcome(() => json(503, { error: 'unavailable' }));
    expect(unavailable).toMatchObject({ kind: 'failed', retry: false });
    expect(unavailable.text).toContain('Could not log out on your other devices');
    const limited = await outcome(() => json(429, {}, { 'Retry-After': '5' }));
    expect(limited).toMatchObject({ kind: 'failed', retry: false });
    // No answer: the cookie was not cleared, so trying again from this device can still work.
    const offline = await outcome(() => {
      throw new TypeError('Failed to fetch');
    });
    expect(offline).toMatchObject({ kind: 'failed', retry: true });
    expect(offline.text).toContain('Try again');
    expect(await outcome(() => json(401, { error: 'unauthorized' }))).toMatchObject({ kind: 'not-logged-in' });
  });
});

