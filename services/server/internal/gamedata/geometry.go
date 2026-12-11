package gamedata

import "fmt"

// This file is the geometry of a zone's world: where a player may stand,
// where a float may land, and the box around the water. It mirrors
// packages/game-data/geometry.mjs operation for operation
// (docs/design/phase-6-river-step0.md section 1); the shared vectors are
// packages/game-data/testdata/geometry-vectors.json and the movement vectors.

// World is the walkable geometry of a zone: exactly one of Lake and Channel
// is non-nil (a tagged union; the loader guarantees it).
type World struct {
	Lake    *Lake
	Channel *Channel
	// ShoreBandM is the width of the walkable band around a lake. Lake only.
	ShoreBandM float64
	// WalkNM is where players walk across a channel, [n0, n1] with
	// n0 < n1 <= 0 (behind the near bank). Channel only.
	WalkNM [2]float64
	// Solids are closed rectangles in the channel's (s, n) that are not
	// water (a groyne). Channel only; may be empty.
	Solids      []Solid
	SpawnPoints []SpawnPoint
}

// Lake is an axis-aligned ellipse on the ground plane, in metres.
type Lake struct {
	CenterX, CenterZ float64
	RadiusX, RadiusZ float64
}

// Channel is a straight reach along +x. In its coordinates s = x - OriginX
// runs along the flow from 0 to LengthM and n = z - OriginZ across it, from
// 0 at the near bank to WidthM at the far bank.
type Channel struct {
	OriginX, OriginZ float64
	LengthM, WidthM  float64
}

// Solid is a closed rectangle of a channel, SM along and NM across, in
// metres of (s, n).
type Solid struct {
	ID     string
	SM, NM [2]float64
}

// Coords returns the channel coordinates (s, n) of (x, z).
func (c *Channel) Coords(x, z float64) (s, n float64) {
	return x - c.OriginX, z - c.OriginZ
}

// contains reports whether the closed rectangle holds (s, n).
func (sd *Solid) contains(s, n float64) bool {
	return s >= sd.SM[0] && s <= sd.SM[1] && n >= sd.NM[0] && n <= sd.NM[1]
}

// Walkable reports whether a player may stand at (x, z). NaN is never
// walkable.
//
// Lake: on or outside the shoreline and on or inside the outer edge of the
// shore band. Channel: s in [0, LengthM] and n in WalkNM, ends inclusive.
//
// It mirrors isWalkable in packages/game-data/geometry.mjs operation for
// operation. In the lake branch the float64 conversions around the products
// are load-bearing: they forbid the compiler from fusing a multiply and an
// add into one FMA instruction (it does on arm64), which would round
// differently from the JavaScript reference at the boundary.
func (w World) Walkable(x, z float64) bool {
	if w.Lake == nil {
		s, n := w.Channel.Coords(x, z)
		return s >= 0 && s <= w.Channel.LengthM && n >= w.WalkNM[0] && n <= w.WalkNM[1]
	}
	dx := x - w.Lake.CenterX
	dz := z - w.Lake.CenterZ
	sx := dx / w.Lake.RadiusX
	sz := dz / w.Lake.RadiusZ
	shore := float64(sx*sx) + float64(sz*sz)
	ox := dx / (w.Lake.RadiusX + w.ShoreBandM)
	oz := dz / (w.Lake.RadiusZ + w.ShoreBandM)
	outer := float64(ox*ox) + float64(oz*oz)
	return shore >= 1 && outer <= 1
}

// InWater reports whether (x, z) is water, which is where a float may land.
// Non-finite input is not water.
//
// Lake: strictly inside the shoreline; it is the complement of the first
// half of Walkable, so a point exactly on the shoreline is ground. Channel:
// 0 < s < LengthM, 0 < n < WidthM and in no solid; a cast past either end of
// the channel or onto a groyne is therefore refused as not water.
func (w World) InWater(x, z float64) bool {
	if w.Lake == nil {
		s, n := w.Channel.Coords(x, z)
		if !(s > 0 && s < w.Channel.LengthM && n > 0 && n < w.Channel.WidthM) {
			return false
		}
		for i := range w.Solids {
			if w.Solids[i].contains(s, n) {
				return false
			}
		}
		return true
	}
	dx := x - w.Lake.CenterX
	dz := z - w.Lake.CenterZ
	sx := dx / w.Lake.RadiusX
	sz := dz / w.Lake.RadiusZ
	shore := float64(sx*sx) + float64(sz*sz)
	return shore < 1
}

// Bounds returns the axis-aligned box around the water: the lake's bounding
// box, or the channel's rectangle. The fish AI draws ambient signs (G2) in it.
func (w World) Bounds() (minX, minZ, sizeX, sizeZ float64) {
	if w.Lake == nil {
		c := w.Channel
		return c.OriginX, c.OriginZ, c.LengthM, c.WidthM
	}
	l := w.Lake
	return l.CenterX - l.RadiusX, l.CenterZ - l.RadiusZ, 2 * l.RadiusX, 2 * l.RadiusZ
}

// buildWorld reads the geometry of a zone's world (rules 1 to 3 of
// docs/design/phase-6-river-step0.md section 2, mirrored from validate.mjs):
// exactly one of lake and channel; a lake needs shoreBandM and has no walkNM
// or solids; a channel needs walkNM with n0 < n1 <= 0, has no shoreBandM,
// and its solids (default none) have distinct ids and lie inside it. The
// spawn points (rule 6) are checked by the caller once the geometry is known
// to be sound.
func buildWorld(rw *rawWorld, out *World, fail func(format string, args ...any), positive, number func(v *float64, name string) float64) {
	if (rw.Lake == nil) == (rw.Channel == nil) {
		fail(".world: needs exactly one of lake, channel")
		return
	}
	if rw.Lake != nil {
		out.Lake = &Lake{
			CenterX: number(rw.Lake.CenterX, "world.lake.centerX"),
			CenterZ: number(rw.Lake.CenterZ, "world.lake.centerZ"),
			RadiusX: positive(rw.Lake.RadiusX, "world.lake.radiusX"),
			RadiusZ: positive(rw.Lake.RadiusZ, "world.lake.radiusZ"),
		}
		out.ShoreBandM = positive(rw.ShoreBandM, "world.shoreBandM")
		if rw.WalkNM != nil {
			fail(".world: unknown key \"walkNM\" (a lake has a shoreBandM)")
		}
		if rw.Solids != nil {
			fail(".world: unknown key \"solids\" (channel only)")
		}
		return
	}
	c := &Channel{
		OriginX: number(rw.Channel.OriginX, "world.channel.originX"),
		OriginZ: number(rw.Channel.OriginZ, "world.channel.originZ"),
		LengthM: positive(rw.Channel.LengthM, "world.channel.lengthM"),
		WidthM:  positive(rw.Channel.WidthM, "world.channel.widthM"),
	}
	out.Channel = c
	if rw.ShoreBandM != nil {
		fail(".world: unknown key \"shoreBandM\" (a channel has walkNM)")
	}
	if n0, n1, ok := pair(rw.WalkNM); !ok || !(n0 < n1 && n1 <= 0) {
		fail(".world.walkNM: must be [n0, n1] with n0 < n1 <= 0")
	} else {
		out.WalkNM = [2]float64{n0, n1}
	}
	if rw.Solids == nil {
		return
	}
	seen := map[string]bool{}
	for i, rs := range *rw.Solids {
		where := fmt.Sprintf(".world.solids.#%d", i)
		if rs.ID != "" {
			where = ".world.solids." + rs.ID
		}
		if !isSnakeID(rs.ID) {
			fail("%s.id: must be a snake_case id", where)
		}
		if seen[rs.ID] {
			fail("%s: duplicate id", where)
		}
		seen[rs.ID] = true
		if rs.Rect == nil {
			fail("%s.rect: must be an object", where)
			continue
		}
		sd := Solid{ID: rs.ID}
		var ok bool
		if sd.SM, ok = spanIn(rs.Rect.SM, 0, c.LengthM); !ok {
			fail("%s.rect.sM: must be [from, to] with 0 <= from < to <= %g (inside the channel)", where, c.LengthM)
		}
		if sd.NM, ok = spanIn(rs.Rect.NM, 0, c.WidthM); !ok {
			fail("%s.rect.nM: must be [from, to] with 0 <= from < to <= %g (inside the channel)", where, c.WidthM)
		}
		out.Solids = append(out.Solids, sd)
	}
}

// spanIn reads [from, to] with min <= from < to <= max. A span of a channel
// that is not itself valid (max <= 0) is never ok, as no span fits.
// pair reads a two-number JSON array. A null element is rejected (decoding null into a
// float64 would leave 0 and accept [-14, null] as [-14, 0]; validate.mjs rejects it).
func pair(v *[]*float64) (float64, float64, bool) {
	if v == nil || len(*v) != 2 || (*v)[0] == nil || (*v)[1] == nil {
		return 0, 0, false
	}
	return *(*v)[0], *(*v)[1], true
}

func spanIn(v *[]*float64, min, max float64) ([2]float64, bool) {
	from, to, ok := pair(v)
	if !ok {
		return [2]float64{}, false
	}
	if !(from >= min && from < to && to <= max) {
		return [2]float64{}, false
	}
	return [2]float64{from, to}, true
}
