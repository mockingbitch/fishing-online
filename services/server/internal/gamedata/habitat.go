package gamedata

import (
	"fmt"
	"math"
	"sort"
)

// This file holds where fish live: the reed arcs and habitat regions of a
// zone, and the geometry the fish AI asks of them. All of it is data; see
// docs/content/fish-ai/phase-3-fish-ai.md section 2 for the definitions.

// Arc is a stretch of shoreline given by two angles around the lake centre,
// in degrees. It runs from FromDeg to ToDeg in the direction of growing
// angles and includes both ends; FromDeg > ToDeg means it passes through 0.
type Arc struct {
	ID      string
	FromDeg float64
	ToDeg   float64
}

// Contains reports whether an angle in degrees lies on the arc. The angle
// may be any finite number; it is taken modulo 360.
func (a Arc) Contains(deg float64) bool {
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	if a.FromDeg <= a.ToDeg {
		return deg >= a.FromDeg && deg <= a.ToDeg
	}
	return deg >= a.FromDeg || deg <= a.ToDeg
}

// Region is one habitat: a shape and the density of every species of the
// zone in it, in fish per 100 square metres. Exactly one of the shapes is
// set: Circle or Band in a lake, Strip or Rect in a channel.
type Region struct {
	ID      string
	Circle  *RegionCircle
	Band    *RegionBand
	Strip   *RegionStrip
	Rect    *RegionRect
	Density map[string]float64
	// DensityAt overrides Density for some species in a named density set
	// (regions[].densityAt): set id -> species id -> density. A species a set
	// does not list keeps its Density. Never holds DensitySetBase.
	DensityAt map[string]map[string]float64
}

// DensityIn returns the density of a species in a density set: the set's
// override when it has one, otherwise the plain density. DensitySetBase and
// sets the region does not define give the plain density.
func (r *Region) DensityIn(set, speciesID string) float64 {
	if set != DensitySetBase {
		if v, ok := r.DensityAt[set][speciesID]; ok {
			return v
		}
	}
	return r.Density[speciesID]
}

// RegionCircle matches points closer than RadiusM to (X, Z).
type RegionCircle struct {
	X, Z    float64
	RadiusM float64
}

// RegionBand matches points whose shore distance is in [FromM, ToM). ToM is
// +Inf for a band that reaches the lake centre. With ReedArcsOnly the
// point's angle must also lie on a reed arc.
type RegionBand struct {
	FromM, ToM   float64
	ReedArcsOnly bool
}

// RegionStrip matches the points of a channel whose n is in [NM[0], NM[1]):
// a band along the whole channel.
type RegionStrip struct {
	NM [2]float64
}

// RegionRect matches the points of a channel with s in [SM[0], SM[1]) and n
// in [NM[0], NM[1]).
type RegionRect struct {
	SM, NM [2]float64
}

// Habitats is the fish map of a zone.
type Habitats struct {
	ReedArcs []Arc
	// Regions are tested in order; the first match wins. The last one
	// matches every remaining point in the water.
	Regions []Region
}

// AngleDeg returns the angle of (x, z) around the lake centre in [0, 360):
// 0 along +x, growing toward +z. The centre itself has angle 0.
func (w World) AngleDeg(x, z float64) float64 {
	deg := math.Atan2(z-w.Lake.CenterZ, x-w.Lake.CenterX) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	if deg >= 360 { // -0 and rounding at the seam
		deg = 0
	}
	return deg
}

// ShoreRadiusM returns the distance from the lake centre to the shoreline
// along the ray at angle theta (radians).
func (w World) ShoreRadiusM(theta float64) float64 {
	rx, rz := w.Lake.RadiusX, w.Lake.RadiusZ
	return rx * rz / math.Hypot(rz*math.Cos(theta), rx*math.Sin(theta))
}

// ShoreDistM is how far (x, z) is from the shoreline, measured along the ray
// from the lake centre through the point: shoreRadius(theta) - |p - centre|.
// It is positive in the water and zero or negative on land.
//
// This is the definition the design gives (section 2), computed exactly; it
// is not the perpendicular distance to the ellipse. The two agree on the
// axes and differ most where the ellipse is most oblique to its radius: for
// the MVP lake (70 x 50 m) the radial figure is larger than the
// perpendicular one by at most about 8 % of the distance (0.5 m at 8 m from
// the shore; see TestShoreDistAgainstPerpendicular). Habitat bands are
// defined in terms of this number, so nothing depends on the difference.
func (w World) ShoreDistM(x, z float64) float64 {
	dx := x - w.Lake.CenterX
	dz := z - w.Lake.CenterZ
	r := math.Hypot(dx, dz)
	if r == 0 {
		return math.Min(w.Lake.RadiusX, w.Lake.RadiusZ)
	}
	return w.ShoreRadiusM(math.Atan2(dz, dx)) - r
}

// PointAt returns the point at the given angle (degrees) whose shore
// distance is shoreDistM: the inverse of AngleDeg and ShoreDistM.
func (w World) PointAt(angleDeg, shoreDistM float64) (x, z float64) {
	theta := angleDeg * math.Pi / 180
	r := w.ShoreRadiusM(theta) - shoreDistM
	return w.Lake.CenterX + r*math.Cos(theta), w.Lake.CenterZ + r*math.Sin(theta)
}

// InReeds reports whether an angle lies on one of the reed arcs.
func (h *Habitats) InReeds(deg float64) bool {
	for _, arc := range h.ReedArcs {
		if arc.Contains(deg) {
			return true
		}
	}
	return false
}

// RegionAt returns the index of the habitat region that contains (x, z), or
// -1 when the point is not in the water. The first region that matches wins;
// a point that matches none is in the last region.
func (z *Zone) RegionAt(x, zz float64) int {
	if z.Habitats == nil || !z.World.InWater(x, zz) {
		return -1
	}
	if c := z.World.Channel; c != nil {
		return z.channelRegionAt(c, x, zz)
	}
	dist := z.World.ShoreDistM(x, zz)
	reeds, reedsKnown := false, false
	for i := range z.Habitats.Regions {
		region := &z.Habitats.Regions[i]
		if c := region.Circle; c != nil {
			if math.Hypot(x-c.X, zz-c.Z) < c.RadiusM {
				return i
			}
			continue
		}
		b := region.Band
		if dist < b.FromM || dist >= b.ToM {
			continue
		}
		if b.ReedArcsOnly {
			if !reedsKnown {
				reeds, reedsKnown = z.Habitats.InReeds(z.World.AngleDeg(x, zz)), true
			}
			if !reeds {
				continue
			}
		}
		return i
	}
	// Not reachable for validated data: the last region catches everything.
	return len(z.Habitats.Regions) - 1
}

// channelRegionAt is RegionAt in a channel, for a point known to be in the
// water. Strips and rects are half-open.
func (z *Zone) channelRegionAt(c *Channel, x, zz float64) int {
	s, n := c.Coords(x, zz)
	for i := range z.Habitats.Regions {
		region := &z.Habitats.Regions[i]
		if r := region.Rect; r != nil {
			if s >= r.SM[0] && s < r.SM[1] && n >= r.NM[0] && n < r.NM[1] {
				return i
			}
			continue
		}
		if st := region.Strip; st != nil && n >= st.NM[0] && n < st.NM[1] {
			return i
		}
	}
	// Not reachable for validated data: the strips cover the channel.
	return len(z.Habitats.Regions) - 1
}

// Density returns the density of a species at (x, z) in fish per 100 square
// metres; 0 outside the water and for a species the zone does not have.
func (z *Zone) Density(speciesID string, x, zz float64) float64 {
	i := z.RegionAt(x, zz)
	if i < 0 {
		return 0
	}
	return z.Habitats.Regions[i].Density[speciesID]
}

// MaxDensity returns the largest density of a species in any region.
func (h *Habitats) MaxDensity(speciesID string) float64 {
	best := 0.0
	for i := range h.Regions {
		best = math.Max(best, h.Regions[i].Density[speciesID])
	}
	return best
}

// DensitySets returns DensitySetBase followed by every other density set some
// region defines, sorted.
func (h *Habitats) DensitySets() []string {
	seen := map[string]bool{}
	var sets []string
	for i := range h.Regions {
		for set := range h.Regions[i].DensityAt {
			if !seen[set] {
				seen[set] = true
				sets = append(sets, set)
			}
		}
	}
	sort.Strings(sets)
	return append([]string{DensitySetBase}, sets...)
}

// MaxDensityAll returns the largest density of a species in any region and
// any density set, base included.
func (h *Habitats) MaxDensityAll(speciesID string) float64 {
	best := 0.0
	for _, set := range h.DensitySets() {
		for i := range h.Regions {
			best = math.Max(best, h.Regions[i].DensityIn(set, speciesID))
		}
	}
	return best
}

// Raw JSON shapes. Pointers tell a missing field from zero.
type rawFeatures struct {
	ReedArcs *[]rawArc `json:"reedArcs"`
}

type rawArc struct {
	ID      string   `json:"id"`
	FromDeg *float64 `json:"fromDeg"`
	ToDeg   *float64 `json:"toDeg"`
}

type rawHabitats struct {
	Regions []rawRegion `json:"regions"`
}

type rawRegion struct {
	ID      string              `json:"id"`
	NameVi  *string             `json:"nameVi"`
	Density map[string]*float64 `json:"density"`
	// DensityAt: set id -> species id -> density. Optional.
	DensityAt map[string]map[string]*float64 `json:"densityAt"`
	Circle    *struct {
		X       *float64 `json:"x"`
		Z       *float64 `json:"z"`
		RadiusM *float64 `json:"radiusM"`
	} `json:"circle"`
	ShoreBand *struct {
		DistM        *[]*float64 `json:"distM"`
		ReedArcsOnly *bool       `json:"reedArcsOnly"`
	} `json:"shoreBand"`
	Strip *struct {
		NM *[]*float64 `json:"nM"`
	} `json:"strip"`
	Rect *struct {
		SM *[]*float64 `json:"sM"`
		NM *[]*float64 `json:"nM"`
	} `json:"rect"`
}

// buildHabitats checks the features and habitats of a zone (rules 1 to 6 of
// section 6) and returns them. species is the zone's species list.
func buildHabitats(rf *rawFeatures, rh *rawHabitats, world World, worldOK bool, species []string, fail func(message string)) *Habitats {
	out := &Habitats{}
	lake, channel := world.Lake != nil, world.Channel != nil
	// Rule 4 of docs/design/phase-6-river-step0.md section 2: reed arcs are
	// angles around a lake centre, so a lake needs them (possibly empty) and
	// a channel may not have them.
	switch {
	case channel:
		if rf != nil && rf.ReedArcs != nil {
			fail(".features.reedArcs: a channel has no reed arcs (lake only)")
		}
	case rf == nil || rf.ReedArcs == nil:
		fail(".features.reedArcs: must be a list")
	default:
		seen := map[string]bool{}
		for i, ra := range *rf.ReedArcs {
			where := fmt.Sprintf(".features.reedArcs.#%d", i)
			if ra.ID != "" {
				where = ".features.reedArcs." + ra.ID
			}
			if !isSnakeID(ra.ID) {
				fail(where + ".id: must be a snake_case id")
			}
			if seen[ra.ID] {
				fail(where + ": duplicate id")
			}
			seen[ra.ID] = true
			okDeg := func(v *float64, name string) bool {
				if v == nil || !(*v >= 0 && *v < 360) {
					fail(where + "." + name + ": must be a number in [0, 360)")
					return false
				}
				return true
			}
			if !okDeg(ra.FromDeg, "fromDeg") || !okDeg(ra.ToDeg, "toDeg") {
				continue
			}
			arc := Arc{ID: ra.ID, FromDeg: *ra.FromDeg, ToDeg: *ra.ToDeg}
			if arc.FromDeg == arc.ToDeg {
				fail(where + ": fromDeg and toDeg must differ")
			}
			for _, other := range out.ReedArcs {
				if other.Contains(arc.FromDeg) || other.Contains(arc.ToDeg) || arc.Contains(other.FromDeg) {
					fail(where + ": overlaps " + other.ID)
				}
			}
			out.ReedArcs = append(out.ReedArcs, arc)
		}
	}

	if rh == nil {
		fail(".habitats: is required")
		return out
	}
	if len(rh.Regions) == 0 {
		fail(".habitats.regions: needs at least 1 entry")
		return out
	}
	inZone := make(map[string]bool, len(species))
	for _, id := range species {
		inZone[id] = true
	}
	present := map[string]bool{}
	seen := map[string]bool{}
	for i, rr := range rh.Regions {
		where := fmt.Sprintf(".habitats.regions.#%d", i)
		if rr.ID != "" {
			where = ".habitats.regions." + rr.ID
		}
		if !isSnakeID(rr.ID) {
			fail(where + ".id: must be a snake_case id")
		}
		if seen[rr.ID] {
			fail(where + ": duplicate id")
		}
		seen[rr.ID] = true
		if rr.NameVi == nil || *rr.NameVi == "" {
			fail(where + ".nameVi: must be a non-empty string")
		}
		region := Region{ID: rr.ID, Density: map[string]float64{}}
		// Rule 5: a lake uses circle and shoreBand, a channel strip and rect.
		lakeShapes, channelShapes := 0, 0
		for _, set := range []bool{rr.Circle != nil, rr.ShoreBand != nil} {
			if set {
				lakeShapes++
			}
		}
		for _, set := range []bool{rr.Strip != nil, rr.Rect != nil} {
			if set {
				channelShapes++
			}
		}
		switch {
		case channel:
			if rr.Circle != nil {
				fail(where + ".circle: a channel region uses strip or rect")
			}
			if rr.ShoreBand != nil {
				fail(where + ".shoreBand: a channel region uses strip or rect")
			}
			if channelShapes != 1 {
				fail(where + ": needs exactly one of strip, rect")
			}
		case lake:
			if rr.Strip != nil {
				fail(where + ".strip: a lake region uses circle or shoreBand")
			}
			if rr.Rect != nil {
				fail(where + ".rect: a lake region uses circle or shoreBand")
			}
			if lakeShapes != 1 {
				fail(where + ": needs exactly one of circle, shoreBand")
			}
		default:
			if lakeShapes+channelShapes != 1 {
				fail(where + ": needs exactly one of circle, shoreBand, strip, rect")
			}
		}
		if channel {
			buildChannelShape(rr, &region, world.Channel, where, fail)
		}
		if c := rr.Circle; c != nil && !channel {
			if c.X == nil || c.Z == nil {
				fail(where + ".circle: needs x and z")
			} else if c.RadiusM == nil || !(*c.RadiusM >= 2 && *c.RadiusM <= 60) {
				fail(where + ".circle.radiusM: must be a number in [2, 60]")
			} else {
				region.Circle = &RegionCircle{X: *c.X, Z: *c.Z, RadiusM: *c.RadiusM}
				if worldOK && !world.InWater(*c.X, *c.Z) {
					fail(where + ".circle: the centre must be in the water")
				}
			}
		}
		if b := rr.ShoreBand; b != nil && !channel {
			band := &RegionBand{}
			d := b.DistM
			switch {
			case d == nil || len(*d) != 2 || (*d)[0] == nil || !(*(*d)[0] >= 0) || ((*d)[1] != nil && !(*(*d)[1] > *(*d)[0])):
				fail(where + ".shoreBand.distM: must be [from, to] with 0 <= from < to, or to = null")
			default:
				band.FromM, band.ToM = *(*d)[0], math.Inf(1)
				if (*d)[1] != nil {
					band.ToM = *(*d)[1]
				}
			}
			if b.ReedArcsOnly == nil {
				fail(where + ".shoreBand.reedArcsOnly: must be a boolean")
			} else {
				band.ReedArcsOnly = *b.ReedArcsOnly
				if band.ReedArcsOnly && len(out.ReedArcs) == 0 {
					fail(where + ".shoreBand: reedArcsOnly needs features.reedArcs")
				}
			}
			region.Band = band
		}
		if rr.Density == nil {
			fail(where + ".density: must be an object of species id to fish per 100 square metres")
		} else {
			for _, id := range species {
				v := rr.Density[id]
				if v == nil || !(*v >= 0 && *v <= 10) {
					fail(where + ".density." + id + ": must be a number in [0, 10]")
					continue
				}
				region.Density[id] = *v
				if *v > 0 {
					present[id] = true
				}
			}
			for id := range rr.Density {
				if !inZone[id] {
					fail(where + ".density: " + id + " is not a species of this zone")
				}
			}
		}
		region.DensityAt = buildDensityAt(rr.DensityAt, inZone, where, fail)
		out.Regions = append(out.Regions, region)
	}
	if channel {
		checkChannelRegions(out.Regions, world.Channel, fail)
	}
	// The last region must catch every remaining point in the water, and
	// only the last one may be open-ended.
	for i, region := range out.Regions {
		if channel {
			break
		}
		openEnded := region.Band != nil && math.IsInf(region.Band.ToM, 1)
		last := i == len(out.Regions)-1
		if last && !(openEnded && !region.Band.ReedArcsOnly) {
			fail(".habitats.regions: the last region must be a shoreBand with reedArcsOnly false and distM ending in null")
		}
		if !last && openEnded {
			fail(".habitats.regions." + region.ID + ": only the last region may end in null")
		}
	}
	for _, id := range species {
		if !present[id] {
			fail(".habitats: " + id + " has no density above zero anywhere, so it could never bite")
		}
	}
	// Rule 3 of docs/content/world/day-night-weather.md section 4: in every
	// density set every species lives somewhere, or it could never bite in
	// the periods that use the set.
	for _, set := range out.DensitySets()[1:] {
		for _, id := range species {
			somewhere := false
			for i := range out.Regions {
				if out.Regions[i].DensityIn(set, id) > 0 {
					somewhere = true
					break
				}
			}
			if !somewhere {
				fail(".habitats: " + id + " has no density above zero anywhere in density set " + set + ", so it could never bite then")
			}
		}
	}
	if worldOK && lake {
		checkReedBandsNotShadowed(out, world, fail)
	}
	return out
}

// buildChannelShape reads the strip or rect of a channel region: half-open
// spans inside the channel.
func buildChannelShape(rr rawRegion, region *Region, c *Channel, where string, fail func(message string)) {
	if st := rr.Strip; st != nil {
		nm, ok := spanIn(st.NM, 0, c.WidthM)
		if !ok {
			fail(fmt.Sprintf("%s.strip.nM: must be [from, to] with 0 <= from < to <= %g", where, c.WidthM))
		}
		region.Strip = &RegionStrip{NM: nm}
	}
	if r := rr.Rect; r != nil {
		sm, ok := spanIn(r.SM, 0, c.LengthM)
		if !ok {
			fail(fmt.Sprintf("%s.rect.sM: must be [from, to] with 0 <= from < to <= %g", where, c.LengthM))
		}
		nm, ok := spanIn(r.NM, 0, c.WidthM)
		if !ok {
			fail(fmt.Sprintf("%s.rect.nM: must be [from, to] with 0 <= from < to <= %g", where, c.WidthM))
		}
		region.Rect = &RegionRect{SM: sm, NM: nm}
	}
}

// checkChannelRegions holds rule 5 for a channel: the last region is a
// strip, and the strips cover n in [0, WidthM], so every point of the water
// has a region of its own and the fallback of RegionAt is never needed.
func checkChannelRegions(regions []Region, c *Channel, fail func(message string)) {
	if len(regions) > 0 && regions[len(regions)-1].Strip == nil {
		fail(".habitats.regions: the last region of a channel must be a strip")
	}
	var spans [][2]float64
	for i := range regions {
		if st := regions[i].Strip; st != nil && st.NM[0] < st.NM[1] {
			spans = append(spans, st.NM)
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	covered := 0.0
	for _, sp := range spans {
		if sp[0] > covered {
			break
		}
		covered = math.Max(covered, sp[1])
	}
	if covered < c.WidthM {
		fail(fmt.Sprintf(".habitats.regions: the strips must cover nM [0, %g] of the channel; nM %g is not covered", c.WidthM, covered))
	}
}

// buildDensityAt checks regions[].densityAt (rule 3): set ids are snake_case
// and not DensitySetBase, species are the zone's, values are in [0, 10].
func buildDensityAt(raw map[string]map[string]*float64, inZone map[string]bool, where string, fail func(message string)) map[string]map[string]float64 {
	if raw == nil {
		return nil
	}
	out := make(map[string]map[string]float64, len(raw))
	for _, set := range sortedSetKeys(raw) {
		densities := raw[set]
		if !isSnakeID(set) || set == DensitySetBase {
			fail(fmt.Sprintf("%s.densityAt: %q is not a valid density set id (snake_case, not %q)", where, set, DensitySetBase))
			continue
		}
		if densities == nil {
			fail(where + ".densityAt." + set + ": must be an object of species id to fish per 100 square metres")
			continue
		}
		values := make(map[string]float64, len(densities))
		for id, v := range densities {
			if !inZone[id] {
				fail(where + ".densityAt." + set + ": " + id + " is not a species of this zone")
				continue
			}
			if v == nil || !(*v >= 0 && *v <= 10) {
				fail(where + ".densityAt." + set + "." + id + ": must be a number in [0, 10]")
				continue
			}
			values[id] = *v
		}
		out[set] = values
	}
	return out
}

func sortedSetKeys(m map[string]map[string]*float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// reedShadowStepDeg is the angle step of checkReedBandsNotShadowed. It
// mirrors REED_SHADOW_STEP_DEG in packages/game-data/validate.mjs.
const reedShadowStepDeg = 0.05

// checkReedBandsNotShadowed rejects data in which a region listed before a
// reed-only band takes part of that band on a reed arc: regions are matched
// first-match-wins, so such a region would quietly replace the reed habitat
// there. The same rule is in packages/game-data/validate.mjs.
//
// Earlier shore bands are checked exactly: their distance ranges must not
// overlap. Earlier circles are checked by sweeping each arc in
// reedShadowStepDeg steps; at one angle the band is a radial segment and its
// distance to the circle centre is exact. Between two samples a point of the
// segment moves about as far as the chord between them, which is largest at
// one of the segment's ends (it is affine in the shore distance), so the
// segment must clear the circle by that chord too (about 0.06 m for the MVP
// lake). The check can only err towards rejecting.
func checkReedBandsNotShadowed(h *Habitats, w World, fail func(message string)) {
	if len(h.ReedArcs) == 0 {
		return
	}
	type seg struct{ ux, uz, r1, r2, ax, az, bx, bz float64 }
	segment := func(deg float64, b *RegionBand) seg {
		theta := deg * math.Pi / 180
		s := w.ShoreRadiusM(theta)
		r1 := math.Max(0, s-b.ToM)
		r2 := math.Max(0, s-b.FromM)
		ux, uz := math.Cos(theta), math.Sin(theta)
		return seg{ux, uz, r1, r2,
			w.Lake.CenterX + r1*ux, w.Lake.CenterZ + r1*uz,
			w.Lake.CenterX + r2*ux, w.Lake.CenterZ + r2*uz}
	}
	for i := range h.Regions {
		band := h.Regions[i].Band
		if band == nil || !band.ReedArcsOnly {
			continue
		}
		dist := fmt.Sprintf("distM %g-%g", band.FromM, band.ToM)
		where := ".habitats.regions." + h.Regions[i].ID + ": "
		for j := 0; j < i; j++ {
			earlier := &h.Regions[j]
			if o := earlier.Band; o != nil {
				if o.FromM < band.ToM && band.FromM < o.ToM {
					fail(where + earlier.ID + " is listed first and its shoreBand overlaps " + dist + ", so it takes the reed band")
				}
				continue
			}
			c := earlier.Circle
			if c == nil {
				continue
			}
			px, pz := c.X-w.Lake.CenterX, c.Z-w.Lake.CenterZ
			for _, arc := range h.ReedArcs {
				span := math.Mod(math.Mod(arc.ToDeg-arc.FromDeg, 360)+360, 360)
				steps := int(math.Max(1, math.Ceil(span/reedShadowStepDeg)))
				var prev *seg
				for k := 0; k <= steps; k++ {
					deg := arc.FromDeg + span*float64(k)/float64(steps)
					sg := segment(deg, band)
					slack := 0.0
					if prev != nil {
						slack = math.Max(math.Hypot(sg.ax-prev.ax, sg.az-prev.az), math.Hypot(sg.bx-prev.bx, sg.bz-prev.bz))
					}
					prev = &sg
					along := math.Min(sg.r2, math.Max(sg.r1, px*sg.ux+pz*sg.uz))
					gap := math.Hypot(px-along*sg.ux, pz-along*sg.uz) - c.RadiusM
					if gap < slack {
						fail(fmt.Sprintf("%s%s is listed first and its circle covers part of the reed band of %s (near %.2f deg, %s)",
							where, earlier.ID, arc.ID, math.Mod(deg, 360), dist))
						break
					}
				}
			}
		}
	}
}
