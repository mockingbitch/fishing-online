import { useState, type FormEvent } from 'react';
import { authErrorText, type AccountUser, type AuthApi, type AuthError } from '../net/auth';
import { normalizeDisplayName } from '../net/displayName';

interface LoginScreenProps {
  api: AuthApi;
  /** Logged in or registered: the cookie is set; `user` is the account when the server said who it is. */
  onLoggedIn: (user: AccountUser | null) => void;
  /** Shown above the form, e.g. why the player was sent back here. */
  notice?: string | null;
  /** A button next to the notice, e.g. to try logging out again. */
  noticeAction?: { label: string; run: () => void } | null;
}

/** Client-side checks that mirror the server's rules (design 2.2), so the obvious mistakes are told at once. The server's answer still counts. */
const USERNAME = /^[a-z][a-z0-9_]{2,19}$/;
function localProblem(mode: 'login' | 'register', username: string, password: string, displayName: string): string | null {
  if (mode === 'login') return username === '' || password === '' ? 'Enter your user name and password.' : null;
  if (!USERNAME.test(username)) return authErrorText({ kind: 'invalid', code: 'invalid_username' }, 'register');
  const length = [...password.normalize('NFC')].length;
  if (length < 10 || length > 128 || password.normalize('NFC') === username) return authErrorText({ kind: 'invalid', code: 'invalid_password' }, 'register');
  if (normalizeDisplayName(displayName) === null) return authErrorText({ kind: 'invalid', code: 'invalid_display_name' }, 'register');
  return null;
}

/**
 * Log in or create an account. A static form: React state changes on typing and on
 * the server's answer only. Errors are told by the server's status: wrong input (400
 * with its code), wrong name or password (401), name taken (409), too many attempts
 * (429, with the wait), server unavailable (503).
 */
export function LoginScreen({ api, onLoggedIn, notice, noticeAction }: LoginScreenProps) {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const name = username.trim().normalize('NFC').toLowerCase();
    const problem = localProblem(mode, name, password, displayName);
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError(null);
    const result = mode === 'login' ? await api.login(name, password) : await api.register(name, password, normalizeDisplayName(displayName) ?? displayName);
    setBusy(false);
    if (result.ok) {
      setPassword('');
      onLoggedIn(result.value);
    } else {
      setError(authErrorText(result.error as AuthError, mode));
    }
  };

  const switchMode = (next: 'login' | 'register') => {
    setMode(next);
    setError(null);
  };

  return (
    <main className="login-screen" data-testid="login-screen">
      <form className="login-card" onSubmit={submit} noValidate>
        <h1>Ultimate Fishing Journey</h1>
        <div className="segmented" role="group" aria-label="Account">
          <button type="button" aria-pressed={mode === 'login'} onClick={() => switchMode('login')} data-testid="mode-login">
            Log in
          </button>
          <button type="button" aria-pressed={mode === 'register'} onClick={() => switchMode('register')} data-testid="mode-register">
            Create account
          </button>
        </div>
        {notice && (
          <p className="login-notice" role="status" data-testid="login-notice">
            {notice}
          </p>
        )}
        {noticeAction && (
          <button type="button" className="link-button" onClick={noticeAction.run} data-testid="login-notice-action">
            {noticeAction.label}
          </button>
        )}
        <label>
          <span>User name</span>
          <input name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} value={username} onChange={(e) => setUsername(e.target.value)} data-testid="username" />
        </label>
        <label>
          <span>Password</span>
          <input
            name="password"
            type="password"
            autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            data-testid="password"
          />
        </label>
        {mode === 'register' && (
          <label>
            <span>Display name</span>
            <input name="displayName" autoComplete="nickname" maxLength={40} value={displayName} onChange={(e) => setDisplayName(e.target.value)} data-testid="display-name" />
            <small>What other players see over your head. It does not have to be unique and cannot be changed yet.</small>
          </label>
        )}
        {error && (
          <p className="login-error" role="alert" data-testid="login-error">
            {error}
          </p>
        )}
        <button type="submit" className="login-submit" disabled={busy} data-testid="login-submit">
          {busy ? 'Please wait…' : mode === 'login' ? 'Log in' : 'Create account'}
        </button>
      </form>
    </main>
  );
}
