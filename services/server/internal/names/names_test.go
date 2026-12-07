package names

import (
	"strings"
	"testing"
)

func TestNormalizeDisplayName(t *testing.T) {
	valid := []struct{ in, want string }{
		{"An", "An"},
		{"  Nguy\u1ec5n V\u0103n A \n", "Nguy\u1ec5n V\u0103n A"},
		{"x", "x"},
		{"7", "7"},
		{strings.Repeat("\u1ebf", MaxNameRunes), strings.Repeat("\u1ebf", MaxNameRunes)}, // limit is in code points, not bytes
		{"c\u00e1_ch\u00e9p-99 :)", "c\u00e1_ch\u00e9p-99 :)"},
		{"\u91e3\u308a\u4eba", "\u91e3\u308a\u4eba"},
		{"e\u0301", "\u00e9"},                 // decomposed input comes back as NFC
		{"Nguye\u0302\u0303n", "Nguy\u1ec5n"}, // Vietnamese typed in NFD
		{"e\u0323\u0302", "\u1ec7"},           // two marks on one letter
		{strings.Repeat("e\u0323\u0302", MaxNameRunes), strings.Repeat("\u1ec7", MaxNameRunes)}, // length counted after NFC
		{"<img src=x>", "<img src=x>"},                                             // legal: clients render names as plain text
		{"x\u0336\u0336\u0336", "x\u0336\u0336\u0336"},                             // exactly MaxConsecutiveMarks
		{"a\u0336\u0336b\u0336\u0336c\u0336", "a\u0336\u0336b\u0336\u0336c\u0336"}, // the limit is per run of marks, not per name
		{"\u1100\u1161", "\uac00"},                                                 // real Hangul jamo are letters, not fillers
	}
	for _, c := range valid {
		got, ok := NormalizeDisplayName(c.in)
		if !ok || got != c.want {
			t.Errorf("NormalizeDisplayName(%+q) = %+q, %v; want %+q, true", c.in, got, ok, c.want)
		}
	}
	invalid := []string{
		"",
		" ",
		"\t\n",
		strings.Repeat("a", MaxNameRunes+1),
		"a\x00b",
		"a\tb",
		"a\nb",
		"a\x7fb",       // DEL
		"a\u0085b",     // C1 control
		"a\u200bb",     // zero-width space
		"a\u202eb",     // right-to-left override
		"a\u2028b",     // line separator
		"a\u00a0b",     // no-break space
		"a\ue000b",     // private use
		"a\xffb",       // invalid UTF-8
		"\u200b",       // only an invisible character
		"a\U000e0001b", // language tag
		// Names that draw nothing: fillers Unicode classes as letters or symbols.
		"\u3164",             // Hangul filler
		"\u2800",             // braille pattern blank
		"\u115f",             // Hangul choseong filler
		"\u1160",             // Hangul jungseong filler
		"\uffa0",             // halfwidth Hangul filler
		"\u3164\u3164\u3164", // several fillers
		"A\u3164B",           // a filler hidden inside a normal name
		"A\u2800B",
		"A\u115fB",
		"A\u1160B",
		"A\uffa0B",
		"A\u034fB",     // combining grapheme joiner
		"A\ufe0f",      // variation selector 16
		"A\ufe00",      // variation selector 1
		"A\U000e0100",  // variation selector 17
		"\u0301",       // only a combining mark
		"\u0301\u0302", // only combining marks
		"\u0336abc",    // leading combining mark
		"a" + strings.Repeat("\u0336", MaxConsecutiveMarks+1), // too many stacked marks
		"a" + strings.Repeat("\u0336", 19),                    // one letter under 19 marks
		"...",                                                 // no letter or digit
		":)",                                                  // no letter or digit
		"\u2605\u2605",                                        // symbols only
	}
	for _, in := range invalid {
		if got, ok := NormalizeDisplayName(in); ok {
			t.Errorf("NormalizeDisplayName(%+q) accepted as %+q, want rejection", in, got)
		}
	}
}
