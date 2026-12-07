package gamedata

import (
	"fmt"
	"math"
)

// maxStampCount mirrors MAX_STAMP_COUNT in validate.mjs: a typo guard on
// stamp minCount.
const maxStampCount = 1_000_000

// Progression is progression.json: weight classes and journal stamps
// (docs/design/phase-5-journal.md section 2). It mirrors validateProgression
// in packages/game-data/validate.mjs field for field.
type Progression struct {
	// WeightClasses is in file order, which is rank order: FromFrac starts
	// at 0 and rises strictly.
	WeightClasses []WeightClass
	// Stamps is in file order.
	Stamps []Stamp
}

// WeightClass is one size class of a landed fish.
type WeightClass struct {
	ID     string
	NameVi string
	NameEn string
	// FromFrac is the share of a species' weight range, in [0, 1), from
	// which a fish takes this class.
	FromFrac float64
	// Highlight marks the class that gets a badge and a sound on the client.
	Highlight bool
}

// Stamp is one journal milestone.
type Stamp struct {
	ID     string
	NameVi string
	NameEn string
	When   StampRule
}

// StampRule is the condition of a stamp with its defaults filled in.
// Exactly one of Species and SpeciesAll is set. It holds when, for the
// species (or for every species of SpeciesAll), at least MinCount fish of
// class MinClass or better have been landed.
type StampRule struct {
	Species    string
	SpeciesAll []string
	MinCount   int
	MinClass   string
}

// ClassIndex returns the rank of the class with the given id, or -1.
func (p *Progression) ClassIndex(id string) int {
	for i, c := range p.WeightClasses {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// SpeciesRangeG is the species' weight range in whole grams, rounded the way
// a landed fish's weight is (fishing.Angler: uint32(math.Round(kg*1000))).
func SpeciesRangeG(sp *Species) (minG, maxG uint32) {
	return uint32(math.Round(sp.WeightKg[0] * 1000)), uint32(math.Round(sp.WeightKg[1] * 1000))
}

// classIndexOf mirrors classIndexOf in validate.mjs operation for operation.
// Grams are whole numbers, exact in a float64, so both sides divide the same
// two values.
func (p *Progression) classIndexOf(minG, maxG, weightG uint32) int {
	frac := 0.0
	if maxG > minG {
		frac = (float64(weightG) - float64(minG)) / (float64(maxG) - float64(minG))
		frac = min(1, max(0, frac))
	}
	index := 0
	for i, c := range p.WeightClasses {
		if c.FromFrac <= frac {
			index = i
		}
	}
	return index
}

// ClassOf returns the id of the class of a fish of the species weighing
// weightG grams: frac = (w - minG)/(maxG - minG) clamped to [0, 1], then the
// highest class whose FromFrac <= frac. It works in grams so that the class
// decided when a fish lands equals the class recomputed later from
// catch_records.weight_g.
func (p *Progression) ClassOf(sp *Species, weightG uint32) string {
	minG, maxG := SpeciesRangeG(sp)
	return p.WeightClasses[p.classIndexOf(minG, maxG, weightG)].ID
}

// ClassFloorG returns the smallest whole gram that reaches the class for the
// species. ok is false when the class id is unknown or the class cannot be
// reached (a species range of a single gram, which Load rejects).
func (p *Progression) ClassFloorG(sp *Species, classID string) (floorG uint32, ok bool) {
	ci := p.ClassIndex(classID)
	if ci < 0 {
		return 0, false
	}
	minG, maxG := SpeciesRangeG(sp)
	if ci == 0 {
		return minG, true
	}
	if maxG <= minG {
		return 0, false
	}
	// A first guess, then walked to the exact boundary with classIndexOf, so
	// the result never depends on how this line rounds. float64() keeps the
	// compiler from fusing the multiply and add.
	guess := math.Ceil(float64(minG) + float64(p.WeightClasses[ci].FromFrac*(float64(maxG)-float64(minG))))
	w := uint32(min(float64(maxG), max(float64(minG), guess)))
	for w > minG && p.classIndexOf(minG, maxG, w-1) >= ci {
		w--
	}
	for w <= maxG && p.classIndexOf(minG, maxG, w) < ci {
		w++
	}
	return w, true
}

// ParseProgression decodes progression.json. speciesIDs checks the species
// the stamps name.
func ParseProgression(raw []byte, speciesIDs map[string]bool) (*Progression, error) {
	doc, err := decodeDocument(raw, "progression")
	if err != nil {
		return nil, err
	}
	p := &problems{}
	file := newObject(p, "progression", doc)
	file.header()
	out := &Progression{}

	classIDs := map[string]bool{}
	for i, o := range file.list("weightClasses", "id", 2) {
		c := WeightClass{
			ID:        o.id("id"),
			NameVi:    o.str("nameVi"),
			NameEn:    o.str("nameEn"),
			Highlight: o.boolean("highlight"),
		}
		raw, _ := o.get("fromFrac")
		frac, isNum := raw.(float64)
		switch {
		case !isNum || frac < 0 || frac >= 1:
			o.fail("fromFrac", "must be a number in [0, 1)")
		case i == 0 && frac != 0:
			o.fail("fromFrac", "the first class must start at 0")
		case i > 0 && len(out.WeightClasses) == i && !(frac > out.WeightClasses[i-1].FromFrac):
			o.fail("fromFrac", "must be above the previous class's fromFrac")
		}
		c.FromFrac = frac
		o.done()
		if !o.ok {
			continue
		}
		if c.ID != "" && classIDs[c.ID] {
			p.add("%s: duplicate id", o.where)
		}
		classIDs[c.ID] = true
		out.WeightClasses = append(out.WeightClasses, c)
	}

	stampIDs := map[string]bool{}
	for _, o := range file.list("stamps", "id", 0) {
		s := Stamp{ID: o.id("id"), NameVi: o.str("nameVi"), NameEn: o.str("nameEn")}
		s.When = readStampRule(o.child("when"), speciesIDs, classIDs)
		if len(out.WeightClasses) > 0 && s.When.MinClass == "" {
			s.When.MinClass = out.WeightClasses[0].ID
		}
		o.done()
		if !o.ok {
			continue
		}
		if s.ID != "" && stampIDs[s.ID] {
			p.add("%s: duplicate id", o.where)
		}
		stampIDs[s.ID] = true
		out.Stamps = append(out.Stamps, s)
	}
	file.done()
	if err := p.err(); err != nil {
		return nil, err
	}
	return out, nil
}

func readStampRule(o *object, speciesIDs, classIDs map[string]bool) StampRule {
	r := StampRule{MinCount: 1}
	rawOne, hasOne := o.get("species")
	rawAll, hasAll := o.get("speciesAll")
	if o.ok && hasOne == hasAll {
		o.p.add("%s: needs exactly one of species, speciesAll", o.where)
	}
	if hasOne {
		id, isStr := rawOne.(string)
		if !isStr || !speciesIDs[id] {
			o.fail("species", fmt.Sprintf("unknown species %v", rawOne))
		}
		r.Species = id
	}
	if hasAll {
		list, isList := rawAll.([]any)
		if !isList || len(list) == 0 {
			o.fail("speciesAll", "must be a non-empty list of species ids")
		}
		seen := map[string]bool{}
		for _, v := range list {
			id, isStr := v.(string)
			if !isStr || !speciesIDs[id] {
				o.fail("speciesAll", fmt.Sprintf("unknown species %v", v))
				continue
			}
			if seen[id] {
				o.fail("speciesAll", "has duplicates")
			}
			seen[id] = true
			r.SpeciesAll = append(r.SpeciesAll, id)
		}
	}
	if o.has("minCount") {
		r.MinCount = o.integer("minCount", 1, maxStampCount)
	}
	if rawClass, present := o.get("minClass"); present {
		id, isStr := rawClass.(string)
		if !isStr || !classIDs[id] {
			o.fail("minClass", fmt.Sprintf("unknown weight class %v", rawClass))
		}
		r.MinClass = id
	}
	o.done()
	return r
}
