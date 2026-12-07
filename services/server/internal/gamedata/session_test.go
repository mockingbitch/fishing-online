package gamedata

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSessionFromFile(t *testing.T) {
	raw := readReal(t, "fishing.json")
	f, err := ParseFishing([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	// As written in the file, whatever the current values are.
	var file map[string]any
	if err := json.Unmarshal([]byte(raw), &file); err != nil {
		t.Fatal(err)
	}
	block := file["session"].(map[string]any)
	want := Session{
		PresentLeaseS:   block["presentLeaseS"].(float64),
		AwayAfterS:      block["awayAfterS"].(float64),
		LostAfterS:      block["lostAfterS"].(float64),
		ReconnectGraceS: block["reconnectGraceS"].(float64),
		HiddenSeatS:     block["hiddenSeatS"].(float64),
	}
	if f.Session != want {
		t.Fatalf("session = %+v, file says %+v", f.Session, want)
	}
	// The values chosen on 2026-12-03 (design section 7).
	if want != (Session{0.5, 3, 5, 20, 300}) {
		t.Errorf("session block %+v differs from the values of docs/design/phase-4-multiplayer.md section 7", want)
	}
	ticks, err := f.SessionTicks(30)
	if err != nil {
		t.Fatal(err)
	}
	if ticks != (SessionTicks{PresentLease: 15, AwayAfter: 90, LostAfter: 150, ReconnectGrace: 600, HiddenSeat: 9000}) {
		t.Fatalf("ticks at 30 Hz = %+v", ticks)
	}
}

func TestSessionTicks(t *testing.T) {
	base := Session{0.5, 3, 5, 20, 300}
	cases := []struct {
		name    string
		session Session
		hz      int
		wantErr string
	}{
		{"60 Hz", base, 60, ""},
		{"10 Hz", base, 10, ""},
		// 4.1 * 30 is 122.99999999999999 in floating point: still 123 ticks.
		{"rounding error", Session{0.5, 4.1, 5, 20, 300}, 30, ""},
		{"lease not whole at 30 Hz", Session{0.51, 3, 5, 20, 300}, 30, "presentLeaseS"},
		{"grace not whole at 30 Hz", Session{0.5, 3, 5, 20.01, 300}, 30, "reconnectGraceS"},
		{"lease not whole at 25 Hz", base, 25, "presentLeaseS: 0.5 s is not a whole number of ticks at 25 Hz"},
		{"lease not whole at 3 Hz", base, 3, "presentLeaseS"},
		{"zero tick rate", base, 0, "tick rate 0"},
		{"zero duration", Session{0, 3, 5, 20, 300}, 30, "presentLeaseS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &Fishing{Session: c.session}
			got, err := f.SessionTicks(c.hz)
			if c.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if got.PresentLease == 0 || got.HiddenSeat == 0 {
					t.Fatalf("ticks %+v", got)
				}
				if c.name == "rounding error" && got.AwayAfter != 123 {
					t.Fatalf("4.1 s at 30 Hz = %d ticks, want 123", got.AwayAfter)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
			if got != (SessionTicks{}) {
				t.Fatalf("ticks %+v returned with an error", got)
			}
		})
	}
}

func TestSessionRejectsInvalid(t *testing.T) {
	block := func(r map[string]any) map[string]any { return r["session"].(map[string]any) }
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		{"missing block", func(r map[string]any) { delete(r, "session") }, "fishing.session"},
		{"missing lease", func(r map[string]any) { delete(block(r), "presentLeaseS") }, "session.presentLeaseS"},
		{"string value", func(r map[string]any) { block(r)["lostAfterS"] = "5" }, "session.lostAfterS"},
		{"zero lease", func(r map[string]any) { block(r)["presentLeaseS"] = 0.0 }, "session.presentLeaseS"},
		{"negative away", func(r map[string]any) { block(r)["awayAfterS"] = -3.0 }, "session.awayAfterS"},
		{"lease above 2", func(r map[string]any) { block(r)["presentLeaseS"] = 2.5 }, "session.presentLeaseS"},
		{"lease below 0.2", func(r map[string]any) { block(r)["presentLeaseS"] = 0.1 }, "session.presentLeaseS"},
		{"away above 10", func(r map[string]any) { block(r)["awayAfterS"] = 11.0 }, "session.awayAfterS"},
		{"lost above 30", func(r map[string]any) { block(r)["lostAfterS"] = 31.0 }, "session.lostAfterS"},
		{"grace below 5", func(r map[string]any) { block(r)["reconnectGraceS"] = 4.0 }, "session.reconnectGraceS"},
		{"grace above 300", func(r map[string]any) { block(r)["reconnectGraceS"] = 301.0 }, "session.reconnectGraceS"},
		{"hidden below 30", func(r map[string]any) { block(r)["hiddenSeatS"] = 29.0 }, "session.hiddenSeatS"},
		{"hidden above 3600", func(r map[string]any) { block(r)["hiddenSeatS"] = 3601.0 }, "session.hiddenSeatS"},
		{"lease not below away", func(r map[string]any) { block(r)["presentLeaseS"] = 1.0; block(r)["awayAfterS"] = 1.0 }, "presentLeaseS: must be below awayAfterS"},
		{"away not below lost", func(r map[string]any) { block(r)["awayAfterS"] = 5.0 }, "awayAfterS: must be below lostAfterS"},
		{"unknown key", func(r map[string]any) { block(r)["reconnectGrace"] = 20.0 }, `unknown key "reconnectGrace"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseFishing([]byte(edit(t, "fishing.json", c.change)))
			if err == nil {
				t.Fatal("parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}
