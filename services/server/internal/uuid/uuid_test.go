package uuid

import "testing"

func TestNewIsVersion4AndRoundTrips(t *testing.T) {
	seen := map[UUID]bool{}
	for range 100 {
		u, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if u[6]>>4 != 4 || u[8]>>6 != 2 {
			t.Fatalf("%s: wrong version or variant", u)
		}
		if seen[u] {
			t.Fatalf("duplicate %s", u)
		}
		seen[u] = true
		back, err := Parse(u.String())
		if err != nil || back != u {
			t.Fatalf("Parse(%s) = %s, %v", u, back, err)
		}
	}
}

func TestParse(t *testing.T) {
	u, err := Parse("0123ABCD-4567-89ab-cdef-0123456789AB")
	if err != nil {
		t.Fatal(err)
	}
	if u.String() != "0123abcd-4567-89ab-cdef-0123456789ab" {
		t.Fatalf("got %s", u)
	}
	const good = "0123abcd-4567-89ab-cdef-0123456789ab"
	bad := []string{"", "0123abcd456789abcdef0123456789ab", "0123abcd-4567-89ab-cdef-0123456789a", "0123abcd-4567-89ab-cdef-0123456789ag", "0123abcd_4567-89ab-cdef-0123456789ab",
		"{" + good[1:35] + "}", good + " ", " " + good[1:]}
	// A wrong character instead of each of the four dashes.
	for _, at := range []int{8, 13, 18, 23} {
		for _, c := range []byte{'_', '0', ' ', ':'} {
			b := []byte(good)
			b[at] = c
			bad = append(bad, string(b))
		}
	}
	// A dash moved by one: the dash inside a hex group, a hex digit where it was.
	for _, at := range []int{8, 13, 18, 23} {
		b := []byte(good)
		b[at], b[at+1] = b[at+1], b[at]
		bad = append(bad, string(b))
	}
	// Characters that are not hex digits in each group.
	for _, at := range []int{0, 7, 9, 12, 14, 17, 19, 22, 24, 35} {
		for _, c := range []byte{'g', 'G', 'x', '-', ' ', '+', 0, 0xff} {
			b := []byte(good)
			b[at] = c
			bad = append(bad, string(b))
		}
	}
	// A multi-byte character keeps the length at 36 bytes only by
	// shortening the text.
	bad = append(bad, "0123abcd-4567-89ab-cdef-0123456789\u00e9")
	for _, s := range bad {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) accepted", s)
		}
	}
	if _, err := Parse(good); err != nil {
		t.Fatalf("Parse(%q): %v", good, err)
	}
	if Nil.String() != "00000000-0000-0000-0000-000000000000" {
		t.Fatal(Nil.String())
	}
}
