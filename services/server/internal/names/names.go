// Package names holds the display name rule shared by accounts and sessions.
package names

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Display name limits, counted in Unicode code points after trimming and
// NFC normalisation.
const (
	MinNameRunes = 1
	MaxNameRunes = 20
	// MaxConsecutiveMarks bounds a run of combining marks. Vietnamese needs
	// at most two on one letter when decomposed (e.g. e + dot below +
	// circumflex), and after NFC usually none; three leaves a margin while
	// stopping "zalgo" stacks that draw over neighbouring names.
	MaxConsecutiveMarks = 3
)

// NormalizeDisplayName applies the display name rule and returns the name to
// show to other players. The rule, in order:
//
//  1. The input must be valid UTF-8.
//  2. It is normalised to Unicode NFC, then leading and trailing white space
//     is trimmed.
//  3. The result must be MinNameRunes..MaxNameRunes code points long.
//  4. Every code point must be printable per unicode.IsPrint: letters,
//     combining marks, digits, punctuation, symbols and the ASCII space.
//     That rejects control characters, format characters (zero-width and
//     bidirectional controls), line and paragraph separators, non-ASCII
//     spaces, surrogates, private-use and unassigned code points.
//  5. Code points that are printable on paper but draw nothing are rejected
//     too: variation selectors, the Unicode "default ignorable" set (Hangul
//     fillers U+115F, U+1160, U+3164, U+FFA0, the combining grapheme joiner
//     U+034F, ...) and the blank braille pattern U+2800.
//  6. The name must contain at least one letter or digit.
//  7. It must not start with a combining mark, and no more than
//     MaxConsecutiveMarks combining marks may follow one another.
//
// Inner spaces are kept as typed. Names are not unique: the player id tells
// players apart. Markup characters such as < and > are legal, so a client
// must always render a name as plain text, never as HTML.
//
// This narrows the room for invisible and look-alike names; it does not
// remove it (Unicode has many confusable letters). A display name is not
// an identity: accounts are told apart by their id, never by this name.
func NormalizeDisplayName(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	name := strings.TrimSpace(norm.NFC.String(raw))
	n := utf8.RuneCountInString(name)
	if n < MinNameRunes || n > MaxNameRunes {
		return "", false
	}
	hasLetterOrDigit := false
	marks := 0
	for i, r := range name {
		if !unicode.IsPrint(r) || isInvisible(r) {
			return "", false
		}
		if unicode.IsMark(r) {
			marks++
			if i == 0 || marks > MaxConsecutiveMarks {
				return "", false
			}
			continue
		}
		marks = 0
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			hasLetterOrDigit = true
		}
	}
	if !hasLetterOrDigit {
		return "", false
	}
	return name, true
}

// isInvisible reports code points that pass unicode.IsPrint yet render as
// nothing or as blank space.
func isInvisible(r rune) bool {
	return r == 0x2800 || // braille pattern blank
		unicode.Is(unicode.Variation_Selector, r) ||
		unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}
