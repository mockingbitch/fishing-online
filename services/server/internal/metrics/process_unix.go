//go:build unix

package metrics

import (
	"math"
	"syscall"
)

func maxFDs() float64 {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		return math.NaN()
	}
	return float64(lim.Cur)
}
