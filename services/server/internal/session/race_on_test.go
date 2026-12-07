//go:build race

package session

// raceEnabled: the race detector slows the room about tenfold, so the
// full-loop measurement (journey_measure_test.go) is skipped under it.
const raceEnabled = true
