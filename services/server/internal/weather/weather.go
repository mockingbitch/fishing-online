// Package weather decides the weather of a zone from wall time alone
// (docs/content/world/day-night-weather.md section 3.3,
// docs/design/phase-6-day-night-weather.md section 3).
//
// The weather is a Markov chain over slots of gamedata.Weather.SlotS seconds,
// counted from 00:00 UTC. The first slot of each UTC day is drawn from the
// chain's stationary distribution; every later slot from the row of the
// previous slot's state. Each draw is a uniform number derived from
// HMAC-SHA256 keyed with a salt, so the weather needs no stored state and
// every room, and every restart, agrees on it. At midnight the state may
// change abruptly; the spec accepts that.
//
// Everything here is a pure function of (salt, data, zone, time). Nothing
// reads the clock.
package weather

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/ufj/server/internal/gamedata"
)

// Tags separate the two draws of one slot.
const (
	tagState     = 's'
	tagIntensity = 'i'
)

// Model is the weather chain of the game data with a salt. Safe for
// concurrent use: it is never changed after New.
type Model struct {
	slotS       int64
	slotsPerDay int64
	salt        []byte
	// kinds[i] is the id of state i (one of gamedata.WeatherKinds).
	kinds []string
	// stationary and rows hold cumulative weights; the last entry of each
	// is 1 up to rounding, and pick treats it as 1.
	stationary []float64
	rows       [][]float64
	intensity  [][2]float64
}

// Slot is the weather of one slot.
type Slot struct {
	// Day is the UTC day number (days since 1970-01-01) and Index the slot
	// within the day, in [0, slots per day).
	Day   int64
	Index int
	// State indexes gamedata.Weather.States (see Model.Kind).
	State int
	// Intensity is in the state's range, or 0 for a state without one.
	Intensity float64
	// StartUnixS is the Unix second at which the slot begins.
	StartUnixS int64
}

// New builds the model. The data must have passed gamedata validation; New
// still refuses what would make it misbehave, and an empty salt.
func New(w *gamedata.Weather, salt []byte) (*Model, error) {
	if w == nil {
		return nil, errors.New("weather: no weather data")
	}
	if len(salt) == 0 {
		return nil, errors.New("weather: the salt is empty")
	}
	n := len(w.States)
	if n == 0 || w.SlotS < 1 || 86400%w.SlotS != 0 || len(w.Stationary) != n {
		return nil, fmt.Errorf("weather: invalid data (%d states, slot %d s, %d stationary weights)", n, w.SlotS, len(w.Stationary))
	}
	m := &Model{
		slotS:       int64(w.SlotS),
		slotsPerDay: w.SlotsPerDay(),
		salt:        append([]byte(nil), salt...),
		stationary:  cumulative(w.Stationary),
	}
	for i, st := range w.States {
		if len(st.Next) != n {
			return nil, fmt.Errorf("weather: state %s has %d transition weights, want %d", st.ID, len(st.Next), n)
		}
		m.kinds = append(m.kinds, st.ID)
		m.rows = append(m.rows, cumulative(st.Next))
		m.intensity = append(m.intensity, st.Intensity)
		if !(m.rows[i][n-1] > 0) {
			return nil, fmt.Errorf("weather: state %s leads nowhere", st.ID)
		}
	}
	return m, nil
}

func cumulative(weights []float64) []float64 {
	out := make([]float64, len(weights))
	sum := 0.0
	for i, w := range weights {
		sum += w
		out[i] = sum
	}
	return out
}

// pick returns the index of the first cumulative weight above u. Rounding
// can leave the last cumulative weight just below 1; u above it falls to the
// last state with a positive weight.
func pick(cum []float64, u float64) int {
	last, prev := 0, 0.0
	for i, c := range cum {
		if c > prev { // state i has a positive weight
			if u < c {
				return i
			}
			last = i
		}
		prev = c
	}
	return last
}

// uniform returns the draw for (zone, day, slot, tag) in [0, 1):
// HMAC-SHA256(salt, zoneID || 0x00 || day as 8 bytes big-endian ||
// slot index as 4 bytes big-endian || tag), first 8 bytes big-endian,
// shifted right by 11, times 2^-53.
func (m *Model) uniform(zoneID string, day int64, index int, tag byte) float64 {
	mac := hmac.New(sha256.New, m.salt)
	msg := make([]byte, 0, len(zoneID)+14)
	msg = append(msg, zoneID...)
	msg = append(msg, 0)
	msg = binary.BigEndian.AppendUint64(msg, uint64(day))
	msg = binary.BigEndian.AppendUint32(msg, uint32(index))
	msg = append(msg, tag)
	mac.Write(msg)
	sum := mac.Sum(nil)
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) * 0x1p-53
}

func (m *Model) slot(zoneID string, day int64, index, state int) Slot {
	s := Slot{Day: day, Index: index, State: state, StartUnixS: (day*m.slotsPerDay + int64(index)) * m.slotS}
	if r := m.intensity[state]; r[1] > 0 {
		s.Intensity = r[0] + m.uniform(zoneID, day, index, tagIntensity)*(r[1]-r[0])
	}
	return s
}

// first is slot 0 of a day, drawn from the stationary distribution.
func (m *Model) first(zoneID string, day int64) Slot {
	return m.slot(zoneID, day, 0, pick(m.stationary, m.uniform(zoneID, day, 0, tagState)))
}

// Next returns the slot after s.
func (m *Model) Next(zoneID string, s Slot) Slot {
	if int64(s.Index)+1 >= m.slotsPerDay {
		return m.first(zoneID, s.Day+1)
	}
	index := s.Index + 1
	return m.slot(zoneID, s.Day, index, pick(m.rows[s.State], m.uniform(zoneID, s.Day, index, tagState)))
}

// At returns the slot that contains the Unix second unixS. It walks the day
// from its first slot, so it equals repeated Next from there.
func (m *Model) At(zoneID string, unixS int64) Slot {
	abs := floorDiv(unixS, m.slotS)
	day := floorDiv(abs, m.slotsPerDay)
	index := int(abs - day*m.slotsPerDay)
	s := m.first(zoneID, day)
	for s.Index < index {
		s = m.Next(zoneID, s)
	}
	return s
}

// Abs is the absolute slot number of s: Day * slots per day + Index. It
// grows by one from each slot to the next, midnight included.
func (m *Model) Abs(s Slot) int64 { return s.Day*m.slotsPerDay + int64(s.Index) }

// AbsAt is the absolute slot number of the Unix second unixS, without
// computing the weather.
func (m *Model) AbsAt(unixS int64) int64 { return floorDiv(unixS, m.slotS) }

// Kind returns the id of state i (one of gamedata.WeatherKinds).
func (m *Model) Kind(state int) string { return m.kinds[state] }

// States returns the number of states.
func (m *Model) States() int { return len(m.kinds) }

// SlotS returns the length of a slot in seconds.
func (m *Model) SlotS() int64 { return m.slotS }

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
