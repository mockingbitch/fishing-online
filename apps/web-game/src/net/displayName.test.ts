import { describe, expect, it } from 'vitest';
import { MAX_NAME_LENGTH, normalizeDisplayName } from './displayName';

describe('normalizeDisplayName', () => {
  it('accepts ordinary names and trims them', () => {
    expect(normalizeDisplayName('  Angler  ')).toBe('Angler');
    expect(normalizeDisplayName('Ngư ông 42')).toBe('Ngư ông 42');
    expect(normalizeDisplayName('釣り人')).toBe('釣り人');
    expect(normalizeDisplayName('a')).toBe('a');
  });

  it('composes decomposed Vietnamese so it is not counted twice', () => {
    const composed = 'Nguyễn Thị Hồng Nhung'; // 21 code points composed: too long
    expect(normalizeDisplayName(composed)).toBeNull();
    const name = 'Trần Đức Hiếu Nghĩa'; // 19 composed, far more decomposed
    const decomposed = name.normalize('NFD');
    expect([...decomposed].length).toBeGreaterThan(MAX_NAME_LENGTH);
    expect(normalizeDisplayName(decomposed)).toBe(name.normalize('NFC'));
  });

  it('counts code points, not UTF-16 units', () => {
    // U+1D400 is a letter outside the BMP: two UTF-16 units, one code point.
    expect(normalizeDisplayName('\u{1d400}'.repeat(20))).toBe('\u{1d400}'.repeat(20));
    expect(normalizeDisplayName('\u{1d400}'.repeat(21))).toBeNull();
  });

  it('requires at least one letter or digit', () => {
    for (const bad of [':)', '...', '🎣', '🎣🎣🎣', '-_-', '$$$']) expect(normalizeDisplayName(bad), bad).toBeNull();
    expect(normalizeDisplayName('🎣 Ann')).toBe('🎣 Ann');
    expect(normalizeDisplayName('7')).toBe('7');
    expect(normalizeDisplayName('<b>x</b>')).toBe('<b>x</b>');
  });

  it('rejects characters that draw nothing', () => {
    const invisible = ['\u115f', '\u1160', '\u3164', '\uffa0', '\u034f', '\u2800', '\ufe0f', '\ufe00', '\u{e0100}', '\u200d', '\u2060', '\ufeff'];
    for (const point of invisible) {
      expect(normalizeDisplayName(`a${point}b`), `U+${point.codePointAt(0)!.toString(16)}`).toBeNull();
    }
    // An emoji with a variation selector is rejected because of the selector.
    expect(normalizeDisplayName('Ann ❤\ufe0f')).toBeNull();
    expect(normalizeDisplayName('Ann ❤')).toBe('Ann ❤');
  });

  it('limits combining marks: none first, at most three in a row', () => {
    expect(normalizeDisplayName('\u0301abc')).toBeNull();
    // q has no composed forms with these marks, so they survive NFC.
    expect(normalizeDisplayName('q\u0301\u0302\u0303')).toBe('q\u0301\u0302\u0303');
    expect(normalizeDisplayName('q\u0301\u0302\u0303\u0304')).toBeNull();
    expect(normalizeDisplayName('q\u0301\u0302\u0303q\u0301\u0302\u0303')).not.toBeNull();
  });

  it('rejects empty and overlong names', () => {
    expect(normalizeDisplayName('')).toBeNull();
    expect(normalizeDisplayName('   ')).toBeNull();
    expect(normalizeDisplayName('x'.repeat(21))).toBeNull();
    expect(normalizeDisplayName('x'.repeat(20))).toBe('x'.repeat(20));
  });

  it('rejects control, zero-width, bidirectional and non-ASCII space characters', () => {
    for (const bad of ['a\tb', 'a\nb', 'a\u0000b', 'a​b', 'a‮b', 'a b', 'a b', 'a　b', 'ab']) {
      expect(normalizeDisplayName(bad), JSON.stringify(bad)).toBeNull();
    }
  });
});
