// Accounts for the browser scripts (Phase 4: the game needs a session cookie before /ws).
//
// The login runs as fetch() INSIDE the page, so the HttpOnly session cookie lands in that
// page's browser context, on the page's own origin (the Vite dev server proxies /api to the
// Go server, so it is same-origin). The login screen of the client is not used: its
// selectors are not something these scripts should depend on.
//
// The account is created on first use (login 401 -> register -> login). Every script has
// its own fixed account so two scripts running at the same time do not take each other's
// seat (one account, one seat per lake: design section 4).

/** Development password of every script account. 10+ characters, not equal to any user name. */
export const DEV_PASSWORD = 'ufj-dev-password-2026';

/** Fixed accounts: user name -> display name. User names follow ^[a-z][a-z0-9_]{2,19}$. */
export const ACCOUNTS = {
  smoke01: 'Smoke Bot',
  real01: 'Real Bot',
  shots01: 'Shots Bot',
  signs01: 'Signs Bot',
  pa01: 'Player A',
  pb01: 'Player B',
};

/** Longest single wait on a 429, and the most time spent waiting on 429s in one call. */
const MAX_RETRY_AFTER_S = 30;
const MAX_TOTAL_WAIT_S = 90;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** One request from inside the page, with the page's cookies. */
function pageFetch(page, method, path, body) {
  return page.evaluate(
    async (m, p, b) => {
      try {
        const response = await fetch(p, {
          method: m,
          credentials: 'same-origin',
          headers: m === 'POST' ? { 'Content-Type': 'application/json' } : { Accept: 'application/json' },
          body: m === 'POST' ? JSON.stringify(b ?? {}) : undefined,
        });
        return { status: response.status, retryAfter: response.headers.get('Retry-After'), text: await response.text() };
      } catch (error) {
        return { status: 0, retryAfter: null, text: String(error) };
      }
    },
    method,
    path,
    body ?? null,
  );
}

/** A POST that waits out 429 Retry-After, within the caps above. */
async function postWithRetry(page, path, body, budget, log) {
  for (;;) {
    const answer = await pageFetch(page, 'POST', path, body);
    if (answer.status !== 429) return answer;
    const retryS = Math.min(MAX_RETRY_AFTER_S, Math.max(1, Number(answer.retryAfter) || 1));
    if (budget.waitedS + retryS > MAX_TOTAL_WAIT_S) {
      throw new Error(`${path}: still 429 after waiting ${budget.waitedS} s in total (Retry-After ${answer.retryAfter})`);
    }
    log(`${path}: 429, waiting ${retryS} s (Retry-After ${answer.retryAfter})`);
    budget.waitedS += retryS;
    await sleep(retryS * 1000);
  }
}

class AuthUnavailableError extends Error {}

/**
 * Makes sure `page`'s browser context holds a valid session cookie for `username` on
 * `baseUrl`'s origin, creating the account if it does not exist yet.
 *
 * The page is navigated to `<origin>/healthz` (a same-origin URL that does not start the
 * game), so a game page opened afterwards starts with the cookie already there: callers
 * then `goto` the game (or reload it).
 *
 * @param {import('puppeteer-core').Page} page
 * @param {string} baseUrl  game URL, e.g. http://localhost:5173/
 * @param {string} username fixed script account, see ACCOUNTS
 * @param {string} [password]
 * @param {string} [displayName]
 * @param {{ optional?: boolean, log?: (text: string) => void }} [options]
 *   optional: when the server has no account API (unreachable, 404, 503) return
 *   `{ loggedIn: false, why }` instead of throwing. Wrong passwords and other errors still throw.
 * @returns {Promise<{ loggedIn: true, user: { userId: string, displayName: string }, created: boolean } | { loggedIn: false, why: string }>}
 */
export async function ensureLoggedIn(page, baseUrl, username, password = DEV_PASSWORD, displayName = ACCOUNTS[username] ?? username, options = {}) {
  const log = options.log ?? ((text) => console.log(`[account ${username}] ${text}`));
  const origin = new URL(baseUrl).origin;
  const budget = { waitedS: 0 };
  try {
    // Any response will do: the page only has to be on the origin for fetch to be same-origin.
    await page.goto(`${origin}/healthz`, { waitUntil: 'load', timeout: 15000 }).catch((error) => {
      throw new AuthUnavailableError(`cannot open ${origin}/healthz: ${error.message}`);
    });

    // Already logged in (cookie from an earlier call in this context)?
    const me = await pageFetch(page, 'GET', '/api/v1/auth/me');
    if (me.status === 200) {
      const user = JSON.parse(me.text);
      if (user.displayName !== displayName) log(`already logged in, display name "${user.displayName}"`);
      return { loggedIn: true, user, created: false };
    }
    if (me.status === 0) throw new AuthUnavailableError(`no answer from /api/v1/auth/me: ${me.text}`);
    if (me.status === 404 || me.status === 502 || me.status === 503 || me.status === 504) throw new AuthUnavailableError(`/api/v1/auth/me answered ${me.status}: the server has no account API or it is down`);

    let created = false;
    let login = await postWithRetry(page, '/api/v1/auth/login', { username, password }, budget, log);
    if (login.status === 401) {
      const register = await postWithRetry(page, '/api/v1/auth/register', { username, password, displayName }, budget, log);
      if (register.status === 409) throw new Error(`login of ${username} failed (401) but the name is taken (409): the account exists with another password`);
      if (register.status !== 201) throw new Error(`register ${username}: HTTP ${register.status} ${register.text}`);
      created = true;
      log(`account created (display name "${displayName}")`);
      login = await postWithRetry(page, '/api/v1/auth/login', { username, password }, budget, log);
    }
    if (login.status === 404 || login.status === 502 || login.status === 503 || login.status === 504) throw new AuthUnavailableError(`login answered ${login.status}`);
    if (login.status !== 200) throw new Error(`login ${username}: HTTP ${login.status} ${login.text}`);

    const check = await pageFetch(page, 'GET', '/api/v1/auth/me');
    if (check.status !== 200) throw new Error(`logged in as ${username} but /api/v1/auth/me answered ${check.status}: the cookie did not stick in this browser context`);
    const user = JSON.parse(check.text);
    log(`logged in as ${username} ("${user.displayName}", ${user.userId})`);
    return { loggedIn: true, user, created };
  } catch (error) {
    if (options.optional && error instanceof AuthUnavailableError) {
      log(`not logged in: ${error.message}`);
      return { loggedIn: false, why: error.message };
    }
    throw error;
  }
}

/**
 * For scripts that only use the in-page fake server (?fake): if the client put up its login
 * screen anyway, log in with a cookie and reload. Does nothing when the game is shown.
 * @returns {Promise<boolean>} whether a login and reload happened
 */
export async function loginIfAsked(page, gameUrl, username, { waitMs = 4000 } = {}) {
  const { loginScreenShown } = await import('./client-adapter.mjs');
  const deadline = Date.now() + waitMs;
  while (Date.now() < deadline) {
    if (await loginScreenShown(page)) {
      await ensureLoggedIn(page, gameUrl, username);
      await page.goto(gameUrl, { waitUntil: 'load' });
      return true;
    }
    if (await page.evaluate(() => window.__ufjDebug?.game?.() != null).catch(() => false)) return false;
    await sleep(200);
  }
  return false;
}
