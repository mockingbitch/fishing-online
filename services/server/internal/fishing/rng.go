package fishing

import (
	crand "crypto/rand"
	"math"
	mrand "math/rand/v2"
)

// Rand is the randomness the simulation draws from: uniform values in
// [0, 1). Every function that needs randomness takes one as an argument and
// the package has no other source.
//
// Two implementations exist. A live game must use NewSecureRand: whatever a
// client can observe of a fish (the float's motion, the fish's position, the
// tension) is a function of this stream, so a stream that can be reconstructed
// from its output tells the client the fish's weight before the strike and
// its runs before they happen. RNG (mulberry32) has 32 bits of state and can
// be reconstructed in seconds; it exists for the recorded reference vectors
// and for tests.
type Rand interface {
	Float64() float64
}

// NewSecureRand returns an unpredictable stream: ChaCha8 keyed with 32 bytes
// from the operating system's cryptographic source. The key is read here,
// once (a short call that does not block); drawing from the stream
// afterwards costs no system call, so it is safe to draw inside a tick.
// Create one per angler.
func NewSecureRand() Rand {
	var key [32]byte
	// crypto/rand.Read does not fail on supported platforms: it aborts the
	// process rather than hand out weak randomness.
	_, _ = crand.Read(key[:])
	return NewChaCha8Rand(key)
}

// NewChaCha8Rand returns the ChaCha8 stream of a given key. With a fixed key
// it is deterministic, which is what tests want; production keys come from
// NewSecureRand.
func NewChaCha8Rand(key [32]byte) Rand {
	return mrand.New(mrand.NewChaCha8(key))
}

// RNG is the mulberry32 generator, the one the reference model was tuned and
// recorded with. It is NOT for a live game (see Rand): use it to replay the
// reference vectors and to make tests reproducible.
//
// The zero value is a valid generator with seed 0. An RNG is a plain value:
// copying it forks the stream.
type RNG struct {
	a uint32
}

// NewRNG returns a generator for the given seed.
func NewRNG(seed uint32) *RNG {
	return &RNG{a: seed}
}

// Float64 returns the next value in [0, 1). It has 32 bits of resolution.
func (r *RNG) Float64() float64 {
	r.a += 0x6d2b79f5
	t := r.a
	t = (t ^ t>>15) * (t | 1)
	t ^= t + (t^t>>7)*(t|61)
	return float64(t^t>>14) / 4294967296
}

// The float64 conversions in this package are load-bearing wherever a product
// feeds a sum or a difference: they forbid the compiler from fusing the two
// into one FMA instruction (it does on arm64), which rounds once instead of
// twice and would drift from the recorded reference within a few steps.

// randRange returns a value in [span[0], span[1]).
func randRange(rng Rand, span [2]float64) float64 {
	return span[0] + float64((span[1]-span[0])*rng.Float64())
}

// randInt returns a whole number in [span[0], span[1]], both inclusive.
func randInt(rng Rand, span [2]float64) int {
	return int(math.Floor(randRange(rng, [2]float64{span[0], span[1] + 1})))
}

// pickWeighted returns the index of one entry, chosen with probability
// proportional to its weight. n must be at least 1.
func pickWeighted(rng Rand, n int, weight func(i int) float64) int {
	total := 0.0
	for i := 0; i < n; i++ {
		total += weight(i)
	}
	roll := float64(rng.Float64() * total)
	for i := 0; i < n; i++ {
		roll -= weight(i)
		if roll <= 0 {
			return i
		}
	}
	return n - 1
}

// clamp mirrors the reference: NaN passes through, so callers check for
// finite input first.
func clamp(value, lo, hi float64) float64 {
	if value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
