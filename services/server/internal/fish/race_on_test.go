//go:build race

package fish

// raceEnabled: the race detector slows the simulations about tenfold, so
// the measurement tests use fewer runs under it. The figures quoted in
// reports come from a run without -race.
const raceEnabled = true
