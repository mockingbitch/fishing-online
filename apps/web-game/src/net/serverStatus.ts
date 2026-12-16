/**
 * Status check against the Go server's HTTP endpoints (Phase 0 contract):
 *   GET /readyz         -> 200 {"status":"ok","db":"ok"} | 503 {"status":"unavailable","db":"..."}
 *   GET /api/v1/version -> 200 {"version":"0.0.0","phase":"0",...} (other fields ignored)
 *
 * These are plain HTTP diagnostics, not game messages. Game messages will come
 * from generated code in packages/game-protocol and must not be declared here.
 */

export interface ServerVersion {
  version: string;
  phase: string;
}

export type ServerStatus =
  | { kind: 'checking' }
  /** Server and database are up. `version` is null if the version endpoint did not answer properly. */
  | { kind: 'online'; version: ServerVersion | null }
  /** Server answers but reports that it cannot reach its database. */
  | { kind: 'db-unavailable'; detail: string }
  /** No usable server: connection refused, timeout, or a response that is not ours. */
  | { kind: 'offline'; reason: string };

export type FetchLike = (input: string, init?: { signal?: AbortSignal }) => Promise<Response>;

const READY_PATH = '/readyz';
const VERSION_PATH = '/api/v1/version';

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch {
    return undefined;
  }
}

function parseVersion(body: unknown): ServerVersion | null {
  if (!isRecord(body)) return null;
  // goVersion was dropped from the endpoint before release (security review N1); an older
  // server still sends it, and it is ignored.
  const { version, phase } = body;
  if (typeof version !== 'string' || typeof phase !== 'string') {
    return null;
  }
  return { version, phase };
}

async function fetchVersion(fetchImpl: FetchLike, signal?: AbortSignal): Promise<ServerVersion | null> {
  try {
    const response = await fetchImpl(VERSION_PATH, { signal });
    if (!response.ok) return null;
    return parseVersion(await readJson(response));
  } catch {
    return null;
  }
}

/**
 * Asks the server once. Never rejects: every failure becomes a status.
 *
 * `versionSignal`, when given, is called once /readyz has said ok and supplies the signal of
 * the version request: the poller gives that request its own timeout, so a slow version answer
 * (a page busy drawing) cannot turn a server that answered into "offline".
 */
export async function fetchServerStatus(
  fetchImpl: FetchLike,
  signal?: AbortSignal,
  versionSignal?: () => AbortSignal,
): Promise<ServerStatus> {
  let response: Response;
  try {
    response = await fetchImpl(READY_PATH, { signal });
  } catch (error) {
    const timedOut = error instanceof DOMException && error.name === 'TimeoutError';
    return { kind: 'offline', reason: timedOut ? 'timed out' : 'unreachable' };
  }

  const body = await readJson(response);
  if (signal?.aborted) return { kind: 'offline', reason: 'cancelled' };
  if (response.status === 200 && isRecord(body) && body.status === 'ok') {
    return { kind: 'online', version: await fetchVersion(fetchImpl, versionSignal ? versionSignal() : signal) };
  }
  if (response.status === 503 && isRecord(body) && body.status === 'unavailable') {
    return {
      kind: 'db-unavailable',
      detail: typeof body.db === 'string' && body.db !== '' ? body.db : 'unknown',
    };
  }
  if (response.status === 502 || response.status === 504) {
    // What the Vite dev proxy (or any reverse proxy) answers when nothing listens behind it.
    return { kind: 'offline', reason: `unreachable (HTTP ${response.status} from proxy)` };
  }
  // E.g. a static host answering /readyz with index.html.
  return { kind: 'offline', reason: `unexpected response (HTTP ${response.status})` };
}

export function sameStatus(a: ServerStatus, b: ServerStatus): boolean {
  if (a.kind !== b.kind) return false;
  switch (a.kind) {
    case 'checking':
      return true;
    case 'online': {
      const other = (b as typeof a).version;
      if (a.version === null || other === null) return a.version === other;
      return (
        a.version.version === other.version &&
        a.version.phase === other.phase
      );
    }
    case 'db-unavailable':
      return a.detail === (b as typeof a).detail;
    case 'offline':
      return a.reason === (b as typeof a).reason;
  }
}

export interface PollingOptions {
  intervalMs: number;
  /** A single check that takes longer than this counts as offline. */
  timeoutMs: number;
  fetchImpl?: FetchLike;
}

/**
 * Checks the server now and then every `intervalMs` after the previous check
 * finished, so checks never overlap. Returns a function that stops polling;
 * `onStatus` is never called after it.
 */
export function startServerStatusPolling(
  onStatus: (status: ServerStatus) => void,
  options: PollingOptions,
): () => void {
  const fetchImpl = options.fetchImpl ?? ((input, init) => fetch(input, init));
  let stopped = false;
  let current: AbortController | undefined;
  let nextCheck: ReturnType<typeof setTimeout> | undefined;

  let last: ServerStatus | undefined;
  const timeoutAfter = (controller: AbortController) =>
    setTimeout(() => controller.abort(new DOMException('server status check timed out', 'TimeoutError')), options.timeoutMs);

  // Only /readyz decides online or offline, within timeoutMs. The version request that follows
  // gets a timeout of its own; when it fails or is late, the last version seen is kept.
  const check = async (): Promise<void> => {
    const ready = new AbortController();
    current = ready;
    const readyTimeout = timeoutAfter(ready);
    let readyAnswered = false;
    let versionTimeout: ReturnType<typeof setTimeout> | undefined;
    const status = await fetchServerStatus(fetchImpl, ready.signal, () => {
      readyAnswered = true;
      clearTimeout(readyTimeout);
      const version = new AbortController();
      current = version;
      versionTimeout = timeoutAfter(version);
      return version.signal;
    });
    clearTimeout(readyTimeout);
    clearTimeout(versionTimeout);
    if (stopped) return;
    let out: ServerStatus =
      // A fetch that ignores the abort reason still counts as a timeout.
      !readyAnswered && ready.signal.aborted ? { kind: 'offline', reason: 'timed out' } : status;
    if (out.kind === 'online' && out.version === null && last?.kind === 'online' && last.version !== null) {
      out = { kind: 'online', version: last.version };
    }
    last = out;
    onStatus(out);
    nextCheck = setTimeout(() => void check(), options.intervalMs);
  };
  void check();

  return () => {
    stopped = true;
    clearTimeout(nextCheck);
    current?.abort();
  };
}
