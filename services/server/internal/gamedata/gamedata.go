// Package gamedata loads the shared game data files (packages/game-data/data)
// into typed structs. The JSON files are the only source of world and balance
// numbers; nothing in this package or its users hardcodes them.
//
// The full schema is owned by packages/game-data/validate.mjs. For zones this
// package decodes only the fields the server uses and re-checks the
// invariants the server relies on. For species, gear and the fishing
// constants (fishing.go) it mirrors the validator field for field, unknown
// keys included, because the fishing simulation trusts those numbers. Either
// way a bad file stops the process at startup instead of corrupting a session
// later.
package gamedata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const (
	// maxPlayersLimit mirrors the upper bound in validate.mjs.
	maxPlayersLimit = 64
	// maxRunSpeedMs mirrors the typo guard in validate.mjs: nobody runs
	// faster than a sprinter.
	maxRunSpeedMs = 12
	// maxStepFraction is the largest share of the shore band's width, and of
	// the lake's smaller diameter, that one tick at run speed may cover. The
	// movement rule only tests where a step ends, so a step must be far too
	// short to end on the other side of anything. A tenth is orders of
	// magnitude stricter than what would be needed to jump the lake and
	// still passes any sane speed and tick rate.
	maxStepFraction = 0.1
)

// Data is everything the server reads from the game data directory.
type Data struct {
	// Zones is keyed by zone id.
	Zones map[string]*Zone
	// Species is in file order, which weighted picks depend on.
	Species []*Species
	// Gear is the default loadout; the MVP has no other.
	Gear *Gear
	// Fishing holds the constants of the fishing simulation.
	Fishing *Fishing
	// Progression holds the weight classes and journal stamps.
	Progression *Progression
	// Hash is the version hash of the five files as read (HashFiles):
	// lowercase hex, 64 characters. A client must declare the same value to
	// join. Set by Load; Data built by hand has none until a test sets it.
	Hash string
	// Fixtures lists the fixtures the data was made from, from the
	// directory's fixture.json; nil for the shipped data.
	Fixtures []string
}

// ZoneBaits returns the bait ids a cast may carry in the zone, the default
// bait first: the zone's own list, or the default bait alone when it has
// none.
func (d *Data) ZoneBaits(z *Zone) []string {
	if z != nil && len(z.Baits) > 0 {
		return z.Baits
	}
	if d.Gear == nil {
		return nil
	}
	return []string{d.Gear.BaitID}
}

// SpeciesByID returns the species with the given id, or nil.
func (d *Data) SpeciesByID(id string) *Species {
	for _, sp := range d.Species {
		if sp.ID == id {
			return sp
		}
	}
	return nil
}

// Zone is one fishing area. A session hosts exactly one zone.
type Zone struct {
	ID         string
	MaxPlayers int
	// Methods lists the fishing methods of the zone, from zones.json, in
	// file order: no duplicates, and the first is MethodFloat, the default
	// when a player joins (docs/design/phase-6-bottom-fishing.md section 1.7).
	// Nil only for a zone parsed on its own without the field; Load
	// requires it.
	Methods []Method
	// Baits lists the bait ids a cast may carry in this zone, from
	// zones.json, in file order: no duplicates. Nil when the zone does not
	// list them; then it offers the default bait only (Data.ZoneBaits).
	// Load requires the first to be defaultLoadout.bait (rule 10 of
	// docs/content/fish-ai/phase-3-fish-ai.md section 6).
	Baits    []string
	World    World
	Movement Movement
	// Fishing is nil only for a zone parsed on its own by ParseZones from a
	// document without the fishing fields. Load requires it.
	Fishing *ZoneFishing
	// Habitats says where fish live. Like Fishing it is nil only for a zone
	// parsed on its own without the fields; Load requires it.
	Habitats *Habitats
}

// ZoneFishing is what a zone contributes to the fishing simulation.
type ZoneFishing struct {
	// Species ids, in file order.
	Species []string
	// CastDistanceM maps cast power 0..1 onto a distance, metres.
	CastDistanceM [2]float64
}

// SpawnPoint is a starting position and facing angle.
type SpawnPoint struct {
	X, Z, Yaw float64
}

// Movement holds player speeds in metres per second.
type Movement struct {
	WalkSpeedMs float64
	RunSpeedMs  float64
}

// CheckTickRate verifies that one tick of movement at run speed is tiny
// compared with the zone's geometry, so that a single step can never land
// across the water or across the whole shore band. It depends on the tick
// rate, which is why it is separate from parsing.
func (z *Zone) CheckTickRate(tickRateHz int) error {
	if tickRateHz < 1 {
		return fmt.Errorf("zones.%s: tick rate %d must be >= 1", z.ID, tickRateHz)
	}
	step := z.Movement.RunSpeedMs / float64(tickRateHz)
	if z.World.Lake == nil {
		return z.checkChannelTickRate(tickRateHz, step)
	}
	smallerDiameter := 2 * min(z.World.Lake.RadiusX, z.World.Lake.RadiusZ)
	if limit := maxStepFraction * z.World.ShoreBandM; step > limit {
		return fmt.Errorf("zones.%s: one tick at run speed covers %.3f m (runSpeedMs %g at %d Hz), more than %g of shoreBandM (%g m); lower the speed, raise the tick rate or widen the band",
			z.ID, step, z.Movement.RunSpeedMs, tickRateHz, maxStepFraction, z.World.ShoreBandM)
	}
	if limit := maxStepFraction * smallerDiameter; step > limit {
		return fmt.Errorf("zones.%s: one tick at run speed covers %.3f m (runSpeedMs %g at %d Hz), more than %g of the lake's smaller diameter (%g m)",
			z.ID, step, z.Movement.RunSpeedMs, tickRateHz, maxStepFraction, smallerDiameter)
	}
	return nil
}

// checkChannelTickRate is CheckTickRate for a channel: one tick at run speed
// must be tiny compared with the walkable band across the channel and with
// the channel's width, so a step can never end across the water.
func (z *Zone) checkChannelTickRate(tickRateHz int, step float64) error {
	band := z.World.WalkNM[1] - z.World.WalkNM[0]
	if limit := maxStepFraction * band; step > limit {
		return fmt.Errorf("zones.%s: one tick at run speed covers %.3f m (runSpeedMs %g at %d Hz), more than %g of the walkable band (walkNM, %g m); lower the speed, raise the tick rate or widen the band",
			z.ID, step, z.Movement.RunSpeedMs, tickRateHz, maxStepFraction, band)
	}
	if limit := maxStepFraction * z.World.Channel.WidthM; step > limit {
		return fmt.Errorf("zones.%s: one tick at run speed covers %.3f m (runSpeedMs %g at %d Hz), more than %g of the channel's width (%g m)",
			z.ID, step, z.Movement.RunSpeedMs, tickRateHz, maxStepFraction, z.World.Channel.WidthM)
	}
	return nil
}

// Load reads and validates the game data in dir: zones, species, gear, the
// fishing constants and progression, plus the references between them. It
// hashes the very bytes it parsed (Data.Hash) and reads the fixture marker,
// if any (Data.Fixtures); a malformed marker is an error.
func Load(dir string) (*Data, error) {
	files := make(map[string][]byte, len(DataFiles))
	read := func(name string) ([]byte, string, error) {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, path, fmt.Errorf("read game data: %w", err)
		}
		files[name[:len(name)-len(".json")]] = raw
		return raw, path, nil
	}
	data := &Data{}

	raw, path, err := read("zones.json")
	if err != nil {
		return nil, err
	}
	if data.Zones, err = ParseZones(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if raw, path, err = read("species.json"); err != nil {
		return nil, err
	}
	if data.Species, err = ParseSpecies(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	speciesIDs := make(map[string]bool, len(data.Species))
	for _, sp := range data.Species {
		speciesIDs[sp.ID] = true
	}

	if raw, path, err = read("gear.json"); err != nil {
		return nil, err
	}
	if data.Gear, err = ParseGear(raw, speciesIDs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if raw, path, err = read("fishing.json"); err != nil {
		return nil, err
	}
	if data.Fishing, err = ParseFishing(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if raw, path, err = read("progression.json"); err != nil {
		return nil, err
	}
	if data.Progression, err = ParseProgression(raw, speciesIDs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if err := data.checkReferences(); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if data.Hash, err = HashFiles(files); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if data.Fixtures, err = ReadFixtureMarker(dir); err != nil {
		return nil, err
	}
	return data, nil
}

// checkReferences verifies what no single file can: every zone can be fished
// with the species and gear that exist.
func (d *Data) checkReferences() error {
	var errs []error
	// Weight classes split each species' range in whole grams, so the range
	// must span at least two (mirrors validateAll).
	for _, sp := range d.Species {
		if minG, maxG := SpeciesRangeG(sp); maxG <= minG {
			errs = append(errs, fmt.Errorf("species.%s.weightKg: must span more than one gram for weight classes", sp.ID))
		}
	}
	errs = append(errs, d.checkDensitySets()...)
	// Rule 5: no rod tip signal bends the tip further than the bound.
	if bottom, ok := d.Fishing.Methods[MethodBottom]; ok {
		for _, sp := range d.Species {
			if sp.BottomBite == nil {
				continue
			}
			for _, a := range sp.BottomBite.Amplitudes() {
				if a.Value > bottom.MaxTipDeflectM {
					errs = append(errs, fmt.Errorf("species.%s.bottomBite.%s: %g m exceeds fishing.methods.bottom.maxTipDeflectM", sp.ID, a.Name, a.Value))
				}
			}
		}
	}
	for _, id := range sortedZoneIDs(d.Zones) {
		zone := d.Zones[id]
		if zone.Fishing == nil {
			errs = append(errs, fmt.Errorf("zones.%s: species and castDistanceM are required", id))
			continue
		}
		if zone.Methods == nil {
			errs = append(errs, fmt.Errorf("zones.%s: methods is required", id))
		}
		bottom := false
		for _, m := range zone.Methods {
			if _, described := d.Fishing.Methods[m]; !described {
				errs = append(errs, fmt.Errorf("zones.%s.methods: %q is not described in fishing.methods", id, m))
			}
			bottom = bottom || m == MethodBottom
		}
		if bottom {
			for _, sp := range zone.Fishing.Species {
				if species := d.SpeciesByID(sp); species != nil && species.BottomBite == nil {
					errs = append(errs, fmt.Errorf("species.%s.bottomBite: is required, zone %s offers bottom fishing", sp, id))
				}
			}
		}
		if zone.Habitats == nil {
			errs = append(errs, fmt.Errorf("zones.%s: features and habitats are required", id))
			continue
		}
		// Fish AI cross-references (rules 9 and 10, and the notice radius
		// bound of rule 7): every species of a zone has its own surface
		// sign, notices within the active radius, and the bait says how
		// attractive it is to that species.
		kinds := map[string]string{}
		for _, sp := range zone.Fishing.Species {
			species := d.SpeciesByID(sp)
			if species == nil {
				continue
			}
			// Kind "none" is no sign at all, so species without one do
			// not share anything.
			if kind := species.AI.Signs.Kind; kind != SignNone {
				if other, taken := kinds[kind]; taken {
					errs = append(errs, fmt.Errorf("zones.%s: %s and %s share the surface sign %q", id, sp, other, kind))
				}
				kinds[kind] = sp
			}
			if species.AI.NoticeRadiusM >= d.Fishing.FishAI.ActiveRadiusM {
				errs = append(errs, fmt.Errorf("species.%s.ai.notice.radiusM: must be below fishing.fishAi.activeRadiusM", sp))
			}
			// A fish stops inspectDistM short of the bait. A "once" approach
			// sign drawn for a distance closer than that would never be
			// shown, and its chance would not mean what it says.
			if ap := species.AI.Signs.Approach; ap.Mode == ApproachOnce && ap.DistM[0] < d.Fishing.FishAI.InspectDistM {
				errs = append(errs, fmt.Errorf("species.%s.ai.signs.approach.distM: must start at or beyond fishing.fishAi.inspectDistM", sp))
			}
			// Rule 10: every bait says how attractive it is to every
			// species of every zone, in [0, 1].
			for _, b := range d.Gear.Baits {
				if v, ok := b.Attraction[sp]; !ok || v < 0 || v > 1 {
					errs = append(errs, fmt.Errorf("gear.baits.%s.attraction.%s: must be a number in [0, 1]", b.ID, sp))
				}
			}
		}
		errs = append(errs, d.checkZoneBaits(id, zone)...)
		for _, sp := range zone.Fishing.Species {
			if d.SpeciesByID(sp) == nil {
				errs = append(errs, fmt.Errorf("zones.%s.species: unknown value %q", id, sp))
			}
		}
		// A fight starts with about the cast distance of line out. A cast
		// longer than the spool would start with the spool already empty.
		if far := zone.Fishing.CastDistanceM[1]; far >= d.Gear.SpoolCapacityM {
			errs = append(errs, fmt.Errorf("zones.%s.castDistanceM: %g m reaches the spool capacity of %s (%g m)", id, far, d.Gear.ReelID, d.Gear.SpoolCapacityM))
		}
	}
	return errors.Join(errs...)
}

// checkZoneBaits is the rest of rule 10 for one zone: every bait it offers
// exists and attracts at least one of its species, and the first is the
// default bait with attraction 1 for every species, so that a cast without
// a bait id (and every cast on data that has only the default bait) is
// never filtered by rule B1'.
func (d *Data) checkZoneBaits(id string, zone *Zone) []error {
	var errs []error
	baits := d.ZoneBaits(zone)
	if len(baits) == 0 || baits[0] != d.Gear.BaitID {
		errs = append(errs, fmt.Errorf("zones.%s.baits: the first bait must be gear.defaultLoadout.bait (%s)", id, d.Gear.BaitID))
	}
	for i, baitID := range baits {
		b := d.Gear.BaitByID(baitID)
		if b == nil {
			errs = append(errs, fmt.Errorf("zones.%s.baits: unknown bait %q", id, baitID))
			continue
		}
		attracts := false
		for _, sp := range zone.Fishing.Species {
			v := b.Attraction[sp]
			attracts = attracts || v > 0
			if i == 0 && v != 1 {
				errs = append(errs, fmt.Errorf("zones.%s.baits: the first bait %s must have attraction 1 for %s, has %g", id, baitID, sp, v))
			}
		}
		if !attracts {
			errs = append(errs, fmt.Errorf("zones.%s.baits: %s attracts no species of the zone", id, baitID))
		}
	}
	return errs
}

// checkDensitySets holds rules 2 and 4 of docs/content/world/day-night-weather.md
// section 4 that tie fishing.json to zones.json: a period names
// DensitySetBase or a density set some zone defines, and every density set
// some zone defines is used by a period. A zone without a set uses its plain
// densities in that set's periods.
func (d *Data) checkDensitySets() []error {
	var errs []error
	defined := map[string]bool{}
	for _, id := range sortedZoneIDs(d.Zones) {
		if h := d.Zones[id].Habitats; h != nil {
			for _, set := range h.DensitySets()[1:] {
				defined[set] = true
			}
		}
	}
	used := map[string]bool{}
	for _, p := range d.Fishing.WorldClock.Periods {
		used[p.Fish] = true
		if p.Fish != DensitySetBase && !defined[p.Fish] {
			errs = append(errs, fmt.Errorf("fishing.worldClock.periods.%s.fish: %q is neither %s nor a density set of any zone (regions[].densityAt)", p.ID, p.Fish, DensitySetBase))
		}
	}
	sets := make([]string, 0, len(defined))
	for set := range defined {
		sets = append(sets, set)
	}
	sort.Strings(sets)
	for _, set := range sets {
		if !used[set] {
			errs = append(errs, fmt.Errorf("zones: density set %s is used by no period of fishing.worldClock", set))
		}
	}
	return errs
}

func sortedZoneIDs(zones map[string]*Zone) []string {
	ids := make([]string, 0, len(zones))
	for id := range zones {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// The raw types use pointers so a missing field is told apart from zero.
//
// The structs list every key validate.mjs allows and the decoder rejects any
// other, so a misspelt key stops the server here as it stops the JS check.
// Keys the server does not use are declared as raw JSON and left unread.
type rawZonesFile struct {
	BalanceStatus json.RawMessage `json:"balanceStatus"`
	PlaytestedOn  json.RawMessage `json:"playtestedOn"`
	Source        json.RawMessage `json:"source"`
	Note          json.RawMessage `json:"note"`
	Zones         []rawZone       `json:"zones"`
}

type rawZone struct {
	ID         string          `json:"id"`
	NameVi     json.RawMessage `json:"nameVi"`
	Kind       json.RawMessage `json:"kind"`
	InMvp      json.RawMessage `json:"inMvp"`
	Methods    *[]string       `json:"methods"`
	Baits      json.RawMessage `json:"baits"`
	MaxPlayers *int            `json:"maxPlayers"`
	World      *rawWorld       `json:"world"`
	Movement   *rawMovement    `json:"movement"`
	// Fishing fields. Optional here, required by Load.
	Species       *[]string    `json:"species"`
	CastDistanceM *[]float64   `json:"castDistanceM"`
	Features      *rawFeatures `json:"features"`
	Habitats      *rawHabitats `json:"habitats"`
	// JournalHints is shown by the client only; validate.mjs checks it.
	JournalHints json.RawMessage `json:"journalHints"`
}

type rawWorld struct {
	Lake *struct {
		CenterX *float64 `json:"centerX"`
		CenterZ *float64 `json:"centerZ"`
		RadiusX *float64 `json:"radiusX"`
		RadiusZ *float64 `json:"radiusZ"`
	} `json:"lake"`
	Channel *struct {
		OriginX *float64 `json:"originX"`
		OriginZ *float64 `json:"originZ"`
		LengthM *float64 `json:"lengthM"`
		WidthM  *float64 `json:"widthM"`
	} `json:"channel"`
	ShoreBandM  *float64    `json:"shoreBandM"`
	WalkNM      *[]*float64 `json:"walkNM"`
	Solids      *[]rawSolid `json:"solids"`
	SpawnPoints []struct {
		X   *float64 `json:"x"`
		Z   *float64 `json:"z"`
		Yaw *float64 `json:"yaw"`
	} `json:"spawnPoints"`
}

type rawSolid struct {
	ID   string `json:"id"`
	Rect *struct {
		SM *[]*float64 `json:"sM"`
		NM *[]*float64 `json:"nM"`
	} `json:"rect"`
}

type rawMovement struct {
	WalkSpeedMs *float64 `json:"walkSpeedMs"`
	RunSpeedMs  *float64 `json:"runSpeedMs"`
}

// ParseZones decodes zones.json and checks what the server depends on.
// All problems are reported together.
func ParseZones(raw []byte) (map[string]*Zone, error) {
	var file rawZonesFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode zones: %w", err)
	}
	if dec.More() {
		return nil, errors.New("decode zones: trailing data after the JSON document")
	}
	if len(file.Zones) == 0 {
		return nil, errors.New("zones: needs at least one zone")
	}

	var problems []error
	zones := make(map[string]*Zone, len(file.Zones))
	for i, rz := range file.Zones {
		where := fmt.Sprintf("zones.#%d", i)
		if rz.ID != "" {
			where = "zones." + rz.ID
		}
		zone, errs := buildZone(rz, where)
		if _, dup := zones[rz.ID]; dup && rz.ID != "" {
			errs = append(errs, fmt.Errorf("%s: duplicate id", where))
		}
		if len(errs) > 0 {
			problems = append(problems, errs...)
			continue
		}
		zones[zone.ID] = zone
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return zones, nil
}

func buildZone(rz rawZone, where string) (*Zone, []error) {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf(where+format, args...))
	}
	// positive reads a required number that must be > 0. JSON cannot carry
	// NaN or Infinity, so a decoded number is always finite.
	positive := func(v *float64, name string) float64 {
		if v == nil || !(*v > 0) {
			fail(".%s: must be a number > 0", name)
			return 0
		}
		return *v
	}
	number := func(v *float64, name string) float64 {
		if v == nil {
			fail(".%s: is required", name)
			return 0
		}
		return *v
	}

	zone := &Zone{ID: rz.ID}
	if rz.ID == "" {
		fail(".id: must be a non-empty string")
	}
	if rz.MaxPlayers == nil || *rz.MaxPlayers < 1 || *rz.MaxPlayers > maxPlayersLimit {
		fail(".maxPlayers: must be an integer in [1, %d]", maxPlayersLimit)
	} else {
		zone.MaxPlayers = *rz.MaxPlayers
	}

	if rz.Movement == nil {
		fail(".movement: is required")
	} else {
		zone.Movement.WalkSpeedMs = positive(rz.Movement.WalkSpeedMs, "movement.walkSpeedMs")
		zone.Movement.RunSpeedMs = positive(rz.Movement.RunSpeedMs, "movement.runSpeedMs")
		walk, run := zone.Movement.WalkSpeedMs, zone.Movement.RunSpeedMs
		if walk > 0 && run > 0 && run < walk {
			fail(".movement.runSpeedMs: must not be below walkSpeedMs")
		}
		if run > maxRunSpeedMs {
			fail(".movement.runSpeedMs: must be <= %d", maxRunSpeedMs)
		}
	}

	if rz.Species != nil || rz.CastDistanceM != nil {
		zone.Fishing = buildZoneFishing(rz, fail)
	}
	if rz.Methods != nil {
		zone.Methods = buildMethods(*rz.Methods, fail)
	}
	if rz.Baits != nil {
		// Present: a list of strings (a JSON null is not a list either).
		var baits []string
		if err := json.Unmarshal(rz.Baits, &baits); err != nil || baits == nil {
			fail(".baits: must be a non-empty list of bait ids when present")
		} else {
			zone.Baits = buildBaits(baits, fail)
		}
	}

	if rz.World == nil {
		fail(".world: is required")
		return nil, errs
	}
	buildWorld(rz.World, &zone.World, fail, positive, number)
	geometryOK := len(errs) == 0

	if rz.Features != nil || rz.Habitats != nil {
		var species []string
		if zone.Fishing != nil {
			species = zone.Fishing.Species
		}
		zone.Habitats = buildHabitats(rz.Features, rz.Habitats, zone.World, geometryOK, species, func(message string) { fail("%s", message) })
	}

	// Every player in a full session needs a spawn point of their own.
	if zone.MaxPlayers > 0 && len(rz.World.SpawnPoints) < zone.MaxPlayers {
		fail(".world.spawnPoints: needs at least maxPlayers (%d) points, has %d", zone.MaxPlayers, len(rz.World.SpawnPoints))
	}
	seen := make(map[[2]float64]bool, len(rz.World.SpawnPoints))
	for i, rp := range rz.World.SpawnPoints {
		name := fmt.Sprintf("world.spawnPoints.#%d", i)
		if rp.X == nil || rp.Z == nil || rp.Yaw == nil {
			fail(".%s: needs x, z and yaw", name)
			continue
		}
		p := SpawnPoint{X: *rp.X, Z: *rp.Z, Yaw: *rp.Yaw}
		key := [2]float64{p.X, p.Z}
		if seen[key] {
			fail(".%s: duplicate position", name)
		}
		seen[key] = true
		if geometryOK && !zone.World.Walkable(p.X, p.Z) {
			fail(".%s: is not on the walkable shore band", name)
		}
		zone.World.SpawnPoints = append(zone.World.SpawnPoints, p)
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return zone, nil
}

// supportedMethods are the fishing methods the server can simulate. The
// list in validate.mjs (METHODS) is the same; a method of a later phase must
// be refused here rather than run as another one.
var supportedMethods = map[Method]bool{MethodFloat: true, MethodBottom: true}

// buildMethods checks the methods of a zone (rule 1): not empty, no
// duplicates, every one supported, and the first is float.
func buildMethods(methods []string, fail func(format string, args ...any)) []Method {
	if len(methods) == 0 {
		fail(".methods: must be a non-empty list")
		return nil
	}
	out := make([]Method, 0, len(methods))
	seen := make(map[Method]bool, len(methods))
	ok := true
	for _, raw := range methods {
		m := Method(raw)
		if !supportedMethods[m] {
			fail(".methods: %q is not supported by the server (float, bottom)", raw)
			ok = false
			continue
		}
		if seen[m] {
			fail(".methods: %q is listed twice", raw)
			ok = false
		}
		seen[m] = true
		out = append(out, m)
	}
	if methods[0] != string(MethodFloat) {
		fail(".methods: the first method must be %q, the default when a player joins", MethodFloat)
		ok = false
	}
	if !ok {
		return nil
	}
	return out
}

// buildBaits checks the bait list of a zone: not empty, no empty or
// duplicate id. Which ids exist, and that the first is the default bait, is
// checked by Load, which knows the gear.
func buildBaits(baits []string, fail func(format string, args ...any)) []string {
	if len(baits) == 0 {
		fail(".baits: must be a non-empty list of bait ids when present")
		return nil
	}
	seen := make(map[string]bool, len(baits))
	ok := true
	for _, id := range baits {
		if !isSnakeID(id) || seen[id] {
			fail(".baits: has an invalid or duplicate entry %q", id)
			ok = false
		}
		seen[id] = true
	}
	if !ok {
		return nil
	}
	return append([]string(nil), baits...)
}

// buildZoneFishing reads the fishing fields of a zone. Once one of them is
// present all three are required.
func buildZoneFishing(rz rawZone, fail func(format string, args ...any)) *ZoneFishing {
	out := &ZoneFishing{}
	if rz.Species == nil || len(*rz.Species) == 0 {
		fail(".species: must be a non-empty list")
	} else {
		seen := make(map[string]bool, len(*rz.Species))
		for _, id := range *rz.Species {
			if id == "" || seen[id] {
				fail(".species: has an empty or duplicate entry %q", id)
			}
			seen[id] = true
		}
		out.Species = append([]string(nil), *rz.Species...)
	}
	span := func(v *[]float64, name string) [2]float64 {
		if v == nil || len(*v) != 2 || !((*v)[0] > 0) || (*v)[0] > (*v)[1] {
			fail(".%s: must be a [low, high] range with low > 0", name)
			return [2]float64{}
		}
		return [2]float64{(*v)[0], (*v)[1]}
	}
	out.CastDistanceM = span(rz.CastDistanceM, "castDistanceM")
	return out
}
