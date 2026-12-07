/** Display name limits of the game server, counted in Unicode code points after NFC and trimming. */
export const MIN_NAME_LENGTH = 1;
export const MAX_NAME_LENGTH = 20;
/** Longest run of combining marks the server accepts. */
export const MAX_CONSECUTIVE_MARKS = 3;

// Letters, combining marks, digits, punctuation, symbols and the ASCII space: the
// characters Go's unicode.IsPrint accepts. Control, format (zero-width, bidirectional),
// separator, private-use and unassigned characters are in none of these classes.
const PRINTABLE = /^[\p{L}\p{M}\p{N}\p{P}\p{S} ]$/u;
// Printable on paper but drawing nothing: variation selectors, the default-ignorable
// set (Hangul fillers, combining grapheme joiner, ...) and the blank braille pattern.
const INVISIBLE = /^[\p{Variation_Selector}\p{Default_Ignorable_Code_Point}⠀]$/u;
const MARK = /^\p{M}$/u;
const LETTER_OR_DIGIT = /^[\p{L}\p{N}]$/u;

/**
 * Applies the server's display name rule (services/server/internal/session/name.go,
 * NormalizeDisplayName), so a bad name is caught before the server rejects the join:
 *
 * 1. NFC, then trim. Vietnamese typed in decomposed form uses two or three code
 *    points per letter and would otherwise hit the length limit early.
 * 2. 1 to 20 code points.
 * 3. Only printable characters, and none that draw nothing.
 * 4. At least one letter or digit: ":)" and "..." are not names.
 * 5. No combining mark first, and at most three in a row.
 *
 * The two sides use the Unicode tables of their own runtime, so for characters added
 * to Unicode recently they can disagree; the server's answer is the one that counts.
 *
 * @returns the name to send, or null if the server would reject it
 */
export function normalizeDisplayName(raw: string): string | null {
  const name = raw.normalize('NFC').trim();
  const points = [...name];
  if (points.length < MIN_NAME_LENGTH || points.length > MAX_NAME_LENGTH) return null;
  let hasLetterOrDigit = false;
  let marks = 0;
  for (let i = 0; i < points.length; i++) {
    const point = points[i] ?? '';
    if (!PRINTABLE.test(point) || INVISIBLE.test(point)) return null;
    if (MARK.test(point)) {
      marks++;
      if (i === 0 || marks > MAX_CONSECUTIVE_MARKS) return null;
      continue;
    }
    marks = 0;
    if (LETTER_OR_DIGIT.test(point)) hasLetterOrDigit = true;
  }
  return hasLetterOrDigit ? name : null;
}
