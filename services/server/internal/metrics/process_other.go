//go:build !unix

package metrics

import "math"

func maxFDs() float64 { return math.NaN() }
