import { describe, expect, it } from 'vitest';
import { cacheBustingUrl } from './reloadPage';

describe('cacheBustingUrl (Reload after the server refused this build)', () => {
  it('adds v=<time> to the same page', () => {
    expect(cacheBustingUrl('http://localhost:5173/', 1765800000123)).toBe('http://localhost:5173/?v=1765800000123');
  });

  it('keeps the other query parameters as written, the path and the fragment', () => {
    expect(cacheBustingUrl('http://127.0.0.1:5245/play?fake&zone=channel_flat_01&bots=3#x', 42)).toBe('http://127.0.0.1:5245/play?fake&zone=channel_flat_01&bots=3&v=42#x');
  });

  it('replaces an earlier v instead of piling them up', () => {
    expect(cacheBustingUrl('http://localhost:5173/?v=1&zone=a&v=2', 7)).toBe('http://localhost:5173/?zone=a&v=7');
  });
});
