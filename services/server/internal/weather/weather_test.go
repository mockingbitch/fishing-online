package weather

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

const gameDataDir = "../../../../packages/game-data/data"

const zone = "freshwater_lake_01"

func realModel(t *testing.T, salt string) (*Model, *gamedata.Weather) {
	t.Helper()
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(&data.Fishing.Weather, []byte(salt))
	if err != nil {
		t.Fatal(err)
	}
	return m, &data.Fishing.Weather
}

// walk returns the slots of `days` whole days starting at day 20000, in order.
func walk(m *Model, zoneID string, days int) []Slot {
	out := make([]Slot, 0, days*144)
	s := m.At(zoneID, 20000*86400)
	for i := 0; i < days*144; i++ {
		out = append(out, s)
		s = m.Next(zoneID, s)
	}
	return out
}

// Spec section 3.3: clear 39 %, overcast 45 %, rain 16 % of the time (± 2
// points), spells of about 25, 17 and 14 minutes, never clear straight to
// rain within a day, rain intensity in [0.3, 1].
func TestChainMatchesTheSpec(t *testing.T) {
	m, _ := realModel(t, "test-salt")
	slots := walk(m, zone, 3000)
	count := make([]int, m.States())
	runs := make([]int, m.States())
	runSlots := make([]int, m.States())
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, s := range slots {
		count[s.State]++
		runSlots[s.State]++
		if i == 0 || s.State != slots[i-1].State {
			runs[s.State]++
		}
		if i > 0 && s.Index != 0 && m.Kind(slots[i-1].State) == "clear" && m.Kind(s.State) == "rain" {
			t.Fatalf("clear straight to rain at day %d slot %d", s.Day, s.Index)
		}
		switch m.Kind(s.State) {
		case "rain":
			if s.Intensity < 0.3 || s.Intensity > 1 {
				t.Fatalf("rain intensity %g", s.Intensity)
			}
			lo, hi = math.Min(lo, s.Intensity), math.Max(hi, s.Intensity)
		default:
			if s.Intensity != 0 {
				t.Fatalf("%s with intensity %g", m.Kind(s.State), s.Intensity)
			}
		}
	}
	if lo > 0.31 || hi < 0.99 {
		t.Errorf("rain intensity spans only [%.3f, %.3f]", lo, hi)
	}
	share := map[string]float64{"clear": 0.39, "overcast": 0.45, "rain": 0.16}
	spell := map[string]float64{"clear": 25, "overcast": 50.0 / 3, "rain": 100.0 / 7}
	for i := 0; i < m.States(); i++ {
		k := m.Kind(i)
		got := float64(count[i]) / float64(len(slots))
		minutes := float64(runSlots[i]) / float64(runs[i]) * float64(m.SlotS()) / 60
		t.Logf("%-8s %.1f %% of the time, spells of %.1f min", k, got*100, minutes)
		if math.Abs(got-share[k]) > 0.02 {
			t.Errorf("%s: %.3f of the time, want %.2f ± 0.02", k, got, share[k])
		}
		if math.Abs(minutes-spell[k]) > 1.5 {
			t.Errorf("%s: spells of %.1f min, want about %.1f", k, minutes, spell[k])
		}
	}
}

// At is a pure function of time and equals walking Next from the start of
// the day; Next crosses midnight; slot numbers never go back.
func TestAtAgreesWithNext(t *testing.T) {
	m, _ := realModel(t, "test-salt")
	for _, day := range []int64{-3, 0, 1, 20000, 20999} {
		s := m.At(zone, day*86400)
		if s.Day != day || s.Index != 0 || s.StartUnixS != day*86400 {
			t.Fatalf("At(start of day %d) = %+v", day, s)
		}
		for i := 0; i < 144+3; i++ {
			for _, off := range []int64{0, 1, 599} {
				if at := m.At(zone, s.StartUnixS+off); at != s {
					t.Fatalf("At(%d) = %+v, walking Next gives %+v", s.StartUnixS+off, at, s)
				}
			}
			next := m.Next(zone, s)
			if m.Abs(next) != m.Abs(s)+1 || next.StartUnixS != s.StartUnixS+600 || m.AbsAt(next.StartUnixS) != m.Abs(next) {
				t.Fatalf("slot numbers: %+v -> %+v", s, next)
			}
			s = next
		}
	}
	// Last second before midnight and first after.
	before, after := m.At(zone, 20001*86400-1), m.At(zone, 20001*86400)
	if before.Day != 20000 || before.Index != 143 || after.Day != 20001 || after.Index != 0 || m.Next(zone, before) != after {
		t.Fatalf("midnight: %+v then %+v", before, after)
	}
	if m.At(zone, -1).Day != -1 || m.At(zone, -1).Index != 143 {
		t.Fatalf("At(-1) = %+v", m.At(zone, -1))
	}
}

// The draw is exactly the documented HMAC construction, and the salt and the
// zone change the weather.
func TestHashAndSalt(t *testing.T) {
	m, _ := realModel(t, "test-salt")
	mac := hmac.New(sha256.New, []byte("test-salt"))
	mac.Write([]byte(zone))
	mac.Write([]byte{0})
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(20000)))
	mac.Write(binary.BigEndian.AppendUint32(nil, 17))
	mac.Write([]byte{'s'})
	want := float64(binary.BigEndian.Uint64(mac.Sum(nil)[:8])>>11) / (1 << 53)
	if got := m.uniform(zone, 20000, 17, 's'); got != want {
		t.Fatalf("uniform = %v, want %v", got, want)
	}
	if m.uniform(zone, 20000, 17, 'i') == want {
		t.Fatal("the tags give the same draw")
	}

	other, _ := realModel(t, "another-salt")
	a, b, c := walk(m, zone, 20), walk(other, zone, 20), walk(m, "another_zone", 20)
	sameSalt, sameZone := 0, 0
	for i := range a {
		if a[i].State == b[i].State {
			sameSalt++
		}
		if a[i].State == c[i].State {
			sameZone++
		}
	}
	// Two independent chains agree on about 0.39^2 + 0.45^2 + 0.16^2 = 38 % of slots.
	if sameSalt > len(a)*6/10 || sameZone > len(a)*6/10 {
		t.Fatalf("salt or zone barely matters: %d and %d of %d slots equal", sameSalt, sameZone, len(a))
	}
	again, _ := realModel(t, "test-salt")
	if walk(again, zone, 2)[200] != a[200] {
		t.Fatal("the same salt gives different weather")
	}
}

func TestNewRejects(t *testing.T) {
	_, w := realModel(t, "x")
	if _, err := New(nil, []byte("x")); err == nil {
		t.Error("nil data accepted")
	}
	if _, err := New(w, nil); err == nil {
		t.Error("empty salt accepted")
	}
	bad := *w
	bad.Stationary = nil
	if _, err := New(&bad, []byte("x")); err == nil {
		t.Error("data without a stationary distribution accepted")
	}
	bad = *w
	bad.SlotS = 700
	if _, err := New(&bad, []byte("x")); err == nil {
		t.Error("a slot that does not divide a day accepted")
	}
}

func TestPick(t *testing.T) {
	cum := []float64{0, 0.4, 0.4, 0.9999999999999999}
	for _, c := range []struct {
		u    float64
		want int
	}{{0, 1}, {0.39, 1}, {0.4, 3}, {0.99999999999999999, 3}, {math.Nextafter(1, 0), 3}} {
		if got := pick(cum, c.u); got != c.want {
			t.Errorf("pick(%v) = %d, want %d", c.u, got, c.want)
		}
	}
}
