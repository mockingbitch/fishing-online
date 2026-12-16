import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  fetchServerStatus,
  sameStatus,
  startServerStatusPolling,
  type FetchLike,
  type ServerStatus,
} from './serverStatus';

const VERSION = { version: '0.0.0', phase: '0' };

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

/** Fake server: one handler per path; unknown paths fail the test. */
function fakeFetch(routes: Record<string, () => Response | Promise<Response>>) {
  const calls: string[] = [];
  const fetchImpl: FetchLike = async (input) => {
    calls.push(input);
    const route = routes[input];
    if (!route) throw new Error(`unexpected request to ${input}`);
    return route();
  };
  return { fetchImpl, calls };
}

describe('fetchServerStatus', () => {
  it('reports online with the version when the server is ready', async () => {
    const { fetchImpl, calls } = fakeFetch({
      '/readyz': () => json(200, { status: 'ok', db: 'ok' }),
      '/api/v1/version': () => json(200, VERSION),
    });
    expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'online', version: VERSION });
    expect(calls).toEqual(['/readyz', '/api/v1/version']);
  });

  it('reports database unavailable on 503 and does not ask for the version', async () => {
    const { fetchImpl, calls } = fakeFetch({
      '/readyz': () => json(503, { status: 'unavailable', db: 'connection refused' }),
    });
    expect(await fetchServerStatus(fetchImpl)).toEqual({
      kind: 'db-unavailable',
      detail: 'connection refused',
    });
    expect(calls).toEqual(['/readyz']);
  });

  it('reports offline when the request fails at the network level', async () => {
    const fetchImpl: FetchLike = async () => {
      throw new TypeError('Failed to fetch');
    };
    expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'offline', reason: 'unreachable' });
  });

  it('reports offline with a timeout reason when the request times out', async () => {
    const fetchImpl: FetchLike = async () => {
      throw new DOMException('signal timed out', 'TimeoutError');
    };
    expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'offline', reason: 'timed out' });
  });

  it('reports offline when a proxy cannot reach the server (Vite dev proxy answers 502)', async () => {
    for (const status of [502, 504]) {
      const { fetchImpl } = fakeFetch({ '/readyz': () => new Response('', { status }) });
      expect(await fetchServerStatus(fetchImpl)).toEqual({
        kind: 'offline',
        reason: `unreachable (HTTP ${status} from proxy)`,
      });
    }
  });

  it('reports offline when the body is not JSON (server error, SPA fallback)', async () => {
    const serverError = fakeFetch({ '/readyz': () => new Response('', { status: 500 }) });
    expect(await fetchServerStatus(serverError.fetchImpl)).toEqual({
      kind: 'offline',
      reason: 'unexpected response (HTTP 500)',
    });

    const spaFallback = fakeFetch({
      '/readyz': () => new Response('<!doctype html><html></html>', { status: 200 }),
    });
    expect(await fetchServerStatus(spaFallback.fetchImpl)).toEqual({
      kind: 'offline',
      reason: 'unexpected response (HTTP 200)',
    });
  });

  it('reports offline when the JSON does not match the contract', async () => {
    const bodies: Array<[number, unknown]> = [
      [200, { status: 'unavailable' }],
      [200, ['ok']],
      [200, null],
      [200, 'ok'],
      [503, { status: 'ok' }],
      [503, { error: 'bad gateway' }],
      [404, { status: 'ok' }],
    ];
    for (const [status, body] of bodies) {
      const { fetchImpl } = fakeFetch({ '/readyz': () => json(status, body) });
      expect((await fetchServerStatus(fetchImpl)).kind, JSON.stringify([status, body])).toBe(
        'offline',
      );
    }
  });

  it('falls back to "unknown" when a 503 gives no database detail', async () => {
    const { fetchImpl } = fakeFetch({ '/readyz': () => json(503, { status: 'unavailable' }) });
    expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'db-unavailable', detail: 'unknown' });
  });

  it('ignores goVersion from an older server', async () => {
    const { fetchImpl } = fakeFetch({
      '/readyz': () => json(200, { status: 'ok', db: 'ok' }),
      '/api/v1/version': () => json(200, { ...VERSION, goVersion: 'go1.25.0', gameDataSha256: 'ab' }),
    });
    expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'online', version: VERSION });
  });

  it('stays online with a null version when the version endpoint misbehaves', async () => {
    const cases: Array<() => Response | Promise<Response>> = [
      () => json(500, {}),
      () => new Response('not json', { status: 200 }),
      () => json(200, { version: 1, phase: '0' }),
      () => json(200, { version: '0.0.0' }),
      () => Promise.reject(new TypeError('Failed to fetch')),
    ];
    for (const version of cases) {
      const { fetchImpl } = fakeFetch({
        '/readyz': () => json(200, { status: 'ok', db: 'ok' }),
        '/api/v1/version': version,
      });
      expect(await fetchServerStatus(fetchImpl)).toEqual({ kind: 'online', version: null });
    }
  });

  it('passes the abort signal to every request', async () => {
    const signals: Array<AbortSignal | undefined> = [];
    const fetchImpl: FetchLike = async (input, init) => {
      signals.push(init?.signal);
      return input === '/readyz' ? json(200, { status: 'ok', db: 'ok' }) : json(200, VERSION);
    };
    const controller = new AbortController();
    await fetchServerStatus(fetchImpl, controller.signal);
    expect(signals).toEqual([controller.signal, controller.signal]);
  });
});

describe('sameStatus', () => {
  it('compares by value', () => {
    const online: ServerStatus = { kind: 'online', version: VERSION };
    expect(sameStatus(online, { kind: 'online', version: { ...VERSION } })).toBe(true);
    expect(sameStatus(online, { kind: 'online', version: { ...VERSION, version: '0.0.1' } })).toBe(false);
    expect(sameStatus(online, { kind: 'online', version: null })).toBe(false);
    expect(sameStatus({ kind: 'online', version: null }, { kind: 'online', version: null })).toBe(true);
    expect(sameStatus({ kind: 'offline', reason: 'a' }, { kind: 'offline', reason: 'a' })).toBe(true);
    expect(sameStatus({ kind: 'offline', reason: 'a' }, { kind: 'offline', reason: 'b' })).toBe(false);
    expect(sameStatus({ kind: 'db-unavailable', detail: 'x' }, { kind: 'db-unavailable', detail: 'y' })).toBe(false);
    expect(sameStatus({ kind: 'checking' }, { kind: 'offline', reason: 'a' })).toBe(false);
    expect(sameStatus({ kind: 'checking' }, { kind: 'checking' })).toBe(true);
  });
});

describe('startServerStatusPolling', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  const options = { intervalMs: 5000, timeoutMs: 3000 };

  it('checks immediately and then once per interval, following status changes', async () => {
    let up = false;
    const { fetchImpl, calls } = fakeFetch({
      '/readyz': () => {
        if (!up) throw new TypeError('Failed to fetch');
        return json(200, { status: 'ok', db: 'ok' });
      },
      '/api/v1/version': () => json(200, VERSION),
    });
    const seen: ServerStatus[] = [];
    const stop = startServerStatusPolling((s) => seen.push(s), { ...options, fetchImpl });

    await vi.advanceTimersByTimeAsync(0);
    expect(seen).toEqual([{ kind: 'offline', reason: 'unreachable' }]);

    await vi.advanceTimersByTimeAsync(4999);
    expect(seen).toHaveLength(1);

    up = true;
    await vi.advanceTimersByTimeAsync(1);
    expect(seen).toHaveLength(2);
    expect(seen[1]).toEqual({ kind: 'online', version: VERSION });
    expect(calls).toEqual(['/readyz', '/readyz', '/api/v1/version']);
    stop();
  });

  it('never overlaps checks: the next one waits for the previous to finish', async () => {
    let inFlight = 0;
    let maxInFlight = 0;
    let requests = 0;
    const fetchImpl: FetchLike = async () => {
      requests++;
      inFlight++;
      maxInFlight = Math.max(maxInFlight, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 12_000)); // slower than the interval
      inFlight--;
      return json(503, { status: 'unavailable', db: 'down' });
    };
    const stop = startServerStatusPolling(() => {}, { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(60_000);
    stop();
    expect(maxInFlight).toBe(1);
    expect(requests).toBeGreaterThanOrEqual(3);
    expect(requests).toBeLessThanOrEqual(4); // 12 s request + 5 s pause per cycle
  });

  it('stops: no callback and no request after stop(), and the in-flight request is aborted', async () => {
    let signal: AbortSignal | undefined;
    let requests = 0;
    let release: (response: Response) => void = () => {};
    const fetchImpl: FetchLike = (_input, init) => {
      requests++;
      signal = init?.signal;
      return new Promise<Response>((resolve) => {
        release = resolve;
      });
    };
    const onStatus = vi.fn();
    const stop = startServerStatusPolling(onStatus, { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(0);
    expect(requests).toBe(1);
    expect(signal?.aborted).toBe(false);

    stop();
    expect(signal?.aborted).toBe(true);
    release(json(200, { status: 'ok', db: 'ok' }));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(onStatus).not.toHaveBeenCalled();
    expect(requests).toBe(1);
  });

  it('stays online when /readyz and the version answer within their own timeouts but not within one', async () => {
    // A page busy drawing: each answer takes 2 s, 4 s in all, more than one 3 s timeout.
    const slow = (response: () => Response) => () => new Promise<Response>((resolve) => setTimeout(() => resolve(response()), 2000));
    const { fetchImpl } = fakeFetch({
      '/readyz': slow(() => json(200, { status: 'ok', db: 'ok' })),
      '/api/v1/version': slow(() => json(200, VERSION)),
    });
    const seen: ServerStatus[] = [];
    const stop = startServerStatusPolling((s) => seen.push(s), { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(4000);
    stop();
    expect(seen).toEqual([{ kind: 'online', version: VERSION }]);
  });

  it('keeps the last version when a later version request times out', async () => {
    let versionHangs = false;
    const fetchImpl: FetchLike = (input, init) => {
      if (input === '/readyz') return Promise.resolve(json(200, { status: 'ok', db: 'ok' }));
      if (!versionHangs) return Promise.resolve(json(200, VERSION));
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(init.signal?.reason));
      });
    };
    const seen: ServerStatus[] = [];
    const stop = startServerStatusPolling((s) => seen.push(s), { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(0);
    versionHangs = true;
    await vi.advanceTimersByTimeAsync(5000 + 3000);
    stop();
    expect(seen).toEqual([
      { kind: 'online', version: VERSION },
      { kind: 'online', version: VERSION },
    ]);
  });

  it('aborts a request that exceeds the timeout', async () => {
    let signal: AbortSignal | undefined;
    const fetchImpl: FetchLike = (_input, init) => {
      signal = init?.signal;
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(init.signal?.reason));
      });
    };
    const seen: ServerStatus[] = [];
    const stop = startServerStatusPolling((s) => seen.push(s), { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(2999);
    expect(seen).toEqual([]);
    await vi.advanceTimersByTimeAsync(1);
    await vi.advanceTimersByTimeAsync(0);
    stop();
    expect(signal?.aborted).toBe(true);
    expect(seen).toEqual([{ kind: 'offline', reason: 'timed out' }]);
  });

  it('stop() while waiting between polls: no further request is ever made', async () => {
    const { fetchImpl, calls } = fakeFetch({
      '/readyz': () => json(503, { status: 'unavailable', db: 'down' }),
    });
    const onStatus = vi.fn();
    const stop = startServerStatusPolling(onStatus, { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(0);
    expect(calls).toHaveLength(1);
    expect(onStatus).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(2000); // in the pause before the next poll
    stop();
    expect(vi.getTimerCount()).toBe(0);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(calls).toHaveLength(1);
    expect(onStatus).toHaveBeenCalledTimes(1);
  });

  it('reports a timeout even when fetch ignores the abort and answers late', async () => {
    const fetchImpl: FetchLike = async (input) => {
      await new Promise((resolve) => setTimeout(resolve, 4000)); // > timeoutMs, signal ignored
      return input === '/readyz' ? json(200, { status: 'ok', db: 'ok' }) : json(200, VERSION);
    };
    const seen: ServerStatus[] = [];
    const stop = startServerStatusPolling((s) => seen.push(s), { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(4000);
    stop();
    expect(seen).toEqual([{ kind: 'offline', reason: 'timed out' }]);
  });

  it('cancels the timeout once a check has finished', async () => {
    const signals: AbortSignal[] = [];
    const fetchImpl: FetchLike = async (_input, init) => {
      if (init?.signal) signals.push(init.signal);
      return json(503, { status: 'unavailable', db: 'down' });
    };
    const stop = startServerStatusPolling(() => {}, { ...options, fetchImpl });
    await vi.advanceTimersByTimeAsync(0);
    // Only the pause before the next poll may be pending, not a stale timeout.
    expect(vi.getTimerCount()).toBe(1);
    await vi.advanceTimersByTimeAsync(options.timeoutMs + 500); // still before the next poll
    expect(signals).toHaveLength(1);
    expect(signals[0]?.aborted).toBe(false);
    stop();
  });
});
