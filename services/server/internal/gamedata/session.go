package gamedata

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Session holds the presence and seat-keeping durations of fishing.json's
// session block, in seconds (docs/design/phase-4-multiplayer.md section 7).
// Each one must be a whole number of server ticks; SessionTicks checks that
// against the real tick rate.
type Session struct {
	// PresentLeaseS: a fight runs only while a PlayerMove arrived this
	// recently; past it the fight freezes. Range [0.2, 2].
	PresentLeaseS float64
	// AwayAfterS: after this long without a PlayerMove the player shows as
	// away and may be taken over. Range [1, 10].
	AwayAfterS float64
	// LostAfterS: after this long without any message, Ping included, the
	// player is lost. Range [2, 30].
	LostAfterS float64
	// ReconnectGraceS: how long a lost player's seat is kept. Range [5, 300].
	ReconnectGraceS float64
	// HiddenSeatS: how long a connected player who sends no PlayerMove keeps
	// their seat. Range [30, 3600].
	HiddenSeatS float64
}

// SessionTicks is Session turned into server ticks at one tick rate.
type SessionTicks struct {
	PresentLease   uint32
	AwayAfter      uint32
	LostAfter      uint32
	ReconnectGrace uint32
	HiddenSeat     uint32
}

func readSession(o *object) Session {
	out := Session{
		PresentLeaseS:   o.numIn("presentLeaseS", 0.2, 2, false),
		AwayAfterS:      o.numIn("awayAfterS", 1, 10, false),
		LostAfterS:      o.numIn("lostAfterS", 2, 30, false),
		ReconnectGraceS: o.numIn("reconnectGraceS", 5, 300, false),
		HiddenSeatS:     o.numIn("hiddenSeatS", 30, 3600, false),
	}
	// A zero here means the value was already reported as out of range.
	if out.PresentLeaseS > 0 && out.AwayAfterS > 0 && out.PresentLeaseS >= out.AwayAfterS {
		o.fail("presentLeaseS", "must be below awayAfterS")
	}
	if out.AwayAfterS > 0 && out.LostAfterS > 0 && out.AwayAfterS >= out.LostAfterS {
		o.fail("awayAfterS", "must be below lostAfterS")
	}
	o.done()
	return out
}

// SessionTicks turns the session durations into ticks at tickRateHz. Every
// duration must be a whole number of ticks at that rate: rounding would
// quietly change a lease or a grace from what the data says.
func (f *Fishing) SessionTicks(tickRateHz int) (SessionTicks, error) {
	if tickRateHz < 1 {
		return SessionTicks{}, fmt.Errorf("fishing.session: tick rate %d must be >= 1", tickRateHz)
	}
	s := f.Session
	var errs []string
	ticks := func(key string, seconds float64) uint32 {
		exact := seconds * float64(tickRateHz)
		whole := math.Round(exact)
		if !(whole >= 1) || math.Abs(exact-whole) > 1e-9 || whole > math.MaxUint32 {
			errs = append(errs, fmt.Sprintf("fishing.session.%s: %g s is not a whole number of ticks at %d Hz", key, seconds, tickRateHz))
			return 0
		}
		return uint32(whole)
	}
	out := SessionTicks{
		PresentLease:   ticks("presentLeaseS", s.PresentLeaseS),
		AwayAfter:      ticks("awayAfterS", s.AwayAfterS),
		LostAfter:      ticks("lostAfterS", s.LostAfterS),
		ReconnectGrace: ticks("reconnectGraceS", s.ReconnectGraceS),
		HiddenSeat:     ticks("hiddenSeatS", s.HiddenSeatS),
	}
	if len(errs) > 0 {
		return SessionTicks{}, errors.New(strings.Join(errs, "; "))
	}
	return out, nil
}
