package metrics

import (
	"bytes"
	"math"
	"os"
	"runtime"
	"strconv"
	"time"
)

// BuildInfo identifies the running binary in ufj_build_info. Every value is
// fixed for the life of the process.
type BuildInfo struct{ Version, Commit, GameDataSHA256 string }

// RegisterProcess registers the process metrics under their conventional
// names (process_*, go_goroutines) and ufj_build_info. The memory and file
// descriptor gauges read /proc/self; where it does not exist they are left
// out of the scrape rather than reported as zero.
func RegisterProcess(r *Registry, info BuildInfo) {
	start := float64(time.Now().UnixNano()) / 1e9
	r.GaugeFunc("process_start_time_seconds",
		"Start time of the process since the Unix epoch in seconds (taken when the metrics were registered, at startup).",
		func() float64 { return start })
	r.GaugeFunc("process_resident_memory_bytes", "Resident memory size in bytes.", residentMemory)
	r.GaugeFunc("process_open_fds", "Number of open file descriptors.", openFDs)
	r.GaugeFunc("process_max_fds", "Maximum number of open file descriptors (soft limit).", maxFDs)
	r.GaugeFunc("go_goroutines", "Number of goroutines that currently exist.",
		func() float64 { return float64(runtime.NumGoroutine()) })
	r.GaugeFunc("ufj_build_info", "Always 1; the labels identify the running build and its game data.",
		func() float64 { return 1 },
		Label{"version", info.Version}, Label{"commit", info.Commit}, Label{"game_data_sha256", info.GameDataSHA256})
}

// residentMemory reads the second field of /proc/self/statm (pages).
func residentMemory() float64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return math.NaN()
	}
	fields := bytes.Fields(b)
	if len(fields) < 2 {
		return math.NaN()
	}
	pages, err := strconv.ParseUint(string(fields[1]), 10, 64)
	if err != nil {
		return math.NaN()
	}
	return float64(pages * uint64(os.Getpagesize()))
}

// openFDs counts the entries of /proc/self/fd. The directory handle used to
// read it is one of them, as in the reference client.
func openFDs() float64 {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return math.NaN()
	}
	return float64(len(entries))
}
