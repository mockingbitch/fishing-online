package fishing

import (
	"math"

	"github.com/ufj/server/internal/gamedata"
)

// This file places the fish shown during a fight on the water
// (PLAN.md section 16, "Fight ở nước hẹp (Phase 6)";
// docs/content/world/river-reach.md section 4.4 and R13b).
//
// The fight model is one-dimensional: D along the line and a sideways angle
// Phi that does not affect the outcome. The shown point
// raw = origin + D·(sin, cos)(yaw + Phi) knows nothing of the shore, so on
// narrow water it can fall on land. View then shows the water point nearest
// to raw (the Euclidean projection onto the water), a hair inside the shore.
// The fight itself is never touched. The costs accepted with the decision:
// the point drawn may be nearer the angler than D and off the bearing of the
// pull, and the bank does not stop the fish.
//
// Why the nearest point and not "keep D, turn the bearing": on convex water
// (the lake, the channel away from its groyne) the projection is
// 1-Lipschitz, so the shown fish never moves farther in a tick than the raw
// point does. Keeping D cannot be continuous: on a channel the circle of
// radius D meets the water in two arcs, and when yaw + Phi crosses the bank
// normal the nearest arc switches sides, a jump of tens of metres.

// fishViewInsetM is how far inside the shore a projected point is put, so
// that it is still water once rounded to float32 for the wire
// (FishingState.fish_x/z). A technical constant, not a balance number: the
// float32 spacing at 256 m from the origin is 3.1e-5 m, so 1 mm is about 30
// spacings and invisible.
const fishViewInsetM = 1e-3

// fishViewRootIterations bounds the bisection of the ellipse projection
// (ellipseRoot). It stops much sooner, when the midpoint can no longer
// split the interval: the interval starts within a few hundred of zero and
// float64 bisection needs about 60 halvings to reach its spacing there.
const fishViewRootIterations = 200

// fishPlacement says how fishOnWater found its point. Only tests read it.
type fishPlacement uint8

const (
	// placedRaw: the raw point is water and is returned unchanged.
	placedRaw fishPlacement = iota
	// placedShore: projected onto convex water (the lake's ellipse, the
	// channel's rectangle), fishViewInsetM inside its edge.
	placedShore
	// placedSolid: the channel point nearest raw is on the edge of a solid
	// (a groyne), fishViewInsetM outside it. The water is not convex there,
	// so a small move of raw can swap one edge for another.
	placedSolid
	// placedNonFinite: raw is not finite and is returned as it is, so the
	// session's check of the view (wireFishingState) resets the angler
	// rather than a broken fight being drawn as a fish at the shore.
	placedNonFinite
	// placedFloat: no candidate was water (solids overlapping each other or
	// covering the channel's corner). Never happens on the zones of the
	// game data; the float, which Cast checked is water, is shown.
	placedFloat
)

// fishOnWater returns where to show a fish whose fight puts it at
// (rawX, rawZ). (fx, fz) is the float, which Cast checked is water. It is a
// pure function of its arguments.
//
// raw is returned bit for bit when it is water: when InWater holds for it
// both as computed and rounded to float32 (wetOnWire; only a point within a
// few micrometres of the shore can pass the first and fail the second).
// Otherwise:
//
//   - lake: the nearest point of the shoreline ellipse (ellipseNearest),
//     moved fishViewInsetM inward along the ellipse's normal there;
//   - channel: raw clamped into the rectangle shrunk by fishViewInsetM; if
//     that lands in a solid, the nearest point of the solids' edges grown by
//     fishViewInsetM, within the shrunk rectangle (channelNearest).
//
// A point that still is not water is replaced by the float (placedFloat).
func fishOnWater(w gamedata.World, rawX, rawZ, fx, fz float64) (x, z float64, how fishPlacement) {
	if wetOnWire(w, rawX, rawZ) {
		return rawX, rawZ, placedRaw
	}
	if !finite(rawX) || !finite(rawZ) {
		return rawX, rawZ, placedNonFinite
	}
	if w.Lake != nil {
		x, z = lakeNearest(w.Lake, rawX, rawZ)
		how = placedShore
	} else {
		x, z, how = channelNearest(w, rawX, rawZ)
	}
	if !wetOnWire(w, x, z) {
		return fx, fz, placedFloat
	}
	return x, z, how
}

// wetOnWire reports whether (x, z) is water both as computed and as it goes
// on the wire, rounded to float32.
func wetOnWire(w gamedata.World, x, z float64) bool {
	return w.InWater(x, z) && w.InWater(float64(float32(x)), float64(float32(z)))
}

// lakeNearest is the point fishViewInsetM inside the shoreline nearest to
// (x, z), a point on or outside it.
func lakeNearest(l *gamedata.Lake, x, z float64) (float64, float64) {
	dx, dz := x-l.CenterX, z-l.CenterZ
	a, b := l.RadiusX, l.RadiusZ
	// ellipseNearest wants the longer semi-axis first and the first
	// quadrant; the answer is mirrored back.
	swap := a < b
	e0, e1, y0, y1 := a, b, math.Abs(dx), math.Abs(dz)
	if swap {
		e0, e1, y0, y1 = b, a, math.Abs(dz), math.Abs(dx)
	}
	q0, q1 := ellipseNearest(e0, e1, y0, y1)
	qx, qz := q0, q1
	if swap {
		qx, qz = q1, q0
	}
	qx = math.Copysign(qx, dx)
	qz = math.Copysign(qz, dz)
	// The outward normal of x²/a² + z²/b² = 1 at q is (qx/a², qz/b²).
	nx, nz := qx/float64(a*a), qz/float64(b*b)
	length := math.Sqrt(float64(nx*nx) + float64(nz*nz))
	if !(length > 0) {
		return l.CenterX + qx, l.CenterZ + qz
	}
	nx, nz = nx/length, nz/length
	return l.CenterX + (qx - float64(fishViewInsetM*nx)), l.CenterZ + (qz - float64(fishViewInsetM*nz))
}

// ellipseNearest returns the point of the ellipse x0²/e0² + x1²/e1² = 1
// nearest to (y0, y1), for e0 >= e1 > 0 and y0, y1 >= 0 (D. Eberly,
// "Distance from a Point to an Ellipse, an Ellipsoid, or a Hyperellipsoid",
// the robust two-dimensional algorithm). The float64 conversions around
// products stop the compiler from fusing multiply and add (FMA) on some
// architectures, so every machine computes the same bits.
func ellipseNearest(e0, e1, y0, y1 float64) (x0, x1 float64) {
	if y1 > 0 {
		if y0 > 0 {
			z0, z1 := y0/e0, y1/e1
			g := float64(z0*z0) + float64(z1*z1) - 1
			if g == 0 {
				return y0, y1
			}
			ratio := e0 / e1
			r0 := float64(ratio * ratio)
			s := ellipseRoot(r0, z0, z1, g)
			return float64(r0*y0) / (s + r0), y1 / (s + 1)
		}
		return 0, e1
	}
	numer0 := float64(e0 * y0)
	denom0 := float64(e0*e0) - float64(e1*e1)
	if numer0 < denom0 {
		xde0 := numer0 / denom0
		return float64(e0 * xde0), float64(e1 * math.Sqrt(1-float64(xde0*xde0)))
	}
	return e0, 0
}

// ellipseRoot bisects for the root s of
// (r0·z0/(s + r0))² + (z1/(s + 1))² - 1, given its value g at s = 0.
func ellipseRoot(r0, z0, z1, g float64) float64 {
	n0 := float64(r0 * z0)
	s0 := z1 - 1
	s1 := 0.0
	if g >= 0 {
		s1 = math.Sqrt(float64(n0*n0)+float64(z1*z1)) - 1
	}
	s := 0.0
	for i := 0; i < fishViewRootIterations; i++ {
		s = (s0 + s1) / 2
		if s == s0 || s == s1 {
			break
		}
		ratio0, ratio1 := n0/(s+r0), z1/(s+1)
		g = float64(ratio0*ratio0) + float64(ratio1*ratio1) - 1
		switch {
		case g > 0:
			s0 = s
		case g < 0:
			s1 = s
		default:
			return s
		}
	}
	return s
}

// channelNearest is the water point nearest (x, z) on a channel, kept
// fishViewInsetM inside the banks and ends and outside the solids.
//
// The rectangle shrunk by the inset is convex: clamping into it is the
// nearest point, unless that lands in a solid. Then the nearest water lies
// on the edge of a solid (grown by the inset) inside the shrunk rectangle:
// each edge of each solid, cut to the rectangle, gives its point nearest
// (x, z), and the nearest of those that are water wins. On equal distances
// the first in a fixed order wins: solids in file order, and for each the
// edges at s0, s1, n0, n1. For one solid inside the channel this is the
// exact nearest point; with overlapping solids an edge point may lie in
// another solid and is skipped, and if none is left fishOnWater shows the
// float.
func channelNearest(w gamedata.World, x, z float64) (float64, float64, fishPlacement) {
	c := w.Channel
	const e = fishViewInsetM
	s, n := c.Coords(x, z)
	sLo, sHi, nLo, nHi := e, c.LengthM-e, e, c.WidthM-e
	cs, cn := clamp(s, sLo, sHi), clamp(n, nLo, nHi)
	if px, pz := c.OriginX+cs, c.OriginZ+cn; wetOnWire(w, px, pz) {
		return px, pz, placedShore
	}
	bestX, bestZ := math.NaN(), math.NaN()
	bestD2 := math.Inf(1)
	try := func(ps, pn float64) {
		px, pz := c.OriginX+ps, c.OriginZ+pn
		if !wetOnWire(w, px, pz) {
			return
		}
		ddx, ddz := px-x, pz-z
		if d2 := float64(ddx*ddx) + float64(ddz*ddz); d2 < bestD2 {
			bestX, bestZ, bestD2 = px, pz, d2
		}
	}
	// An edge across the flow at s = at, from n lo to hi, cut to the
	// shrunk rectangle; and one along the flow at n = at.
	across := func(at, lo, hi float64) {
		lo, hi = max(lo, nLo), min(hi, nHi)
		if at >= sLo && at <= sHi && lo <= hi {
			try(at, clamp(n, lo, hi))
		}
	}
	along := func(at, lo, hi float64) {
		lo, hi = max(lo, sLo), min(hi, sHi)
		if at >= nLo && at <= nHi && lo <= hi {
			try(clamp(s, lo, hi), at)
		}
	}
	for i := range w.Solids {
		sd := &w.Solids[i]
		s0, s1, n0, n1 := sd.SM[0]-e, sd.SM[1]+e, sd.NM[0]-e, sd.NM[1]+e
		across(s0, n0, n1)
		across(s1, n0, n1)
		along(n0, s0, s1)
		along(n1, s0, s1)
	}
	return bestX, bestZ, placedSolid
}
