package world

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// Paths are relative to this package directory, which is where go test runs.
const (
	gameDataDir = "../../../../packages/game-data/data"
	vectorsPath = "../../../../packages/game-data/testdata/movement-vectors.json"
)

// jsNumber decodes a JSON number or one of the strings "NaN", "Infinity",
// "-Infinity", which is how the vector file carries non-finite values.
type jsNumber float64

func (n *jsNumber) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		switch s {
		case "NaN":
			*n = jsNumber(math.NaN())
		case "Infinity":
			*n = jsNumber(math.Inf(1))
		case "-Infinity":
			*n = jsNumber(math.Inf(-1))
		default:
			return fmt.Errorf("unknown number string %q", s)
		}
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*n = jsNumber(f)
	return nil
}

type vectorFile struct {
	ZoneID   string  `json:"zoneId"`
	Dt       float64 `json:"dt"`
	Walkable []struct {
		X      float64 `json:"x"`
		Z      float64 `json:"z"`
		Expect bool    `json:"expect"`
	} `json:"walkable"`
	Clamp []struct {
		DirX    float64 `json:"dirX"`
		DirZ    float64 `json:"dirZ"`
		ExpectX float64 `json:"expectX"`
		ExpectZ float64 `json:"expectZ"`
	} `json:"clamp"`
	Cases []struct {
		Name  string `json:"name"`
		Start struct {
			X float64 `json:"x"`
			Z float64 `json:"z"`
		} `json:"start"`
		Steps []struct {
			Input struct {
				DirX jsNumber `json:"dirX"`
				DirZ jsNumber `json:"dirZ"`
				Run  bool     `json:"run"`
				Yaw  jsNumber `json:"yaw"`
			} `json:"input"`
			Expect struct {
				X       float64 `json:"x"`
				Z       float64 `json:"z"`
				Yaw     float64 `json:"yaw"`
				Moving  bool    `json:"moving"`
				Running bool    `json:"running"`
			} `json:"expect"`
		} `json:"steps"`
	} `json:"cases"`
}

// sameDouble is bit equality, except that it does not tell +0 from -0: JSON
// written by JavaScript loses the sign of zero.
func sameDouble(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b) || (a == 0 && b == 0)
}

func loadZone(t *testing.T, id string) *gamedata.Zone {
	t.Helper()
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatalf("load game data: %v", err)
	}
	zone := data.Zones[id]
	if zone == nil {
		t.Fatalf("zone %q not in game data", id)
	}
	return zone
}

// TestMovementVectors replays every step generated from the JavaScript
// reference and requires the same doubles, bit for bit.
func TestMovementVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash(vectorsPath))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file vectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	zone := loadZone(t, file.ZoneID)

	steps, moved := 0, 0
	for _, c := range file.Cases {
		state := State{X: c.Start.X, Z: c.Start.Z}
		for i, step := range c.Steps {
			in := Input{DirX: float64(step.Input.DirX), DirZ: float64(step.Input.DirZ), Run: step.Input.Run, Yaw: float64(step.Input.Yaw)}
			state = Step(state, in, zone, file.Dt)
			want := step.Expect
			if !sameDouble(state.X, want.X) || !sameDouble(state.Z, want.Z) || !sameDouble(state.Yaw, want.Yaw) ||
				state.Moving != want.Moving || state.Running != want.Running {
				t.Fatalf("case %q step %d: got x=%v z=%v yaw=%v moving=%v running=%v (bits %x %x), want x=%v z=%v yaw=%v moving=%v running=%v (bits %x %x)",
					c.Name, i, state.X, state.Z, state.Yaw, state.Moving, state.Running, math.Float64bits(state.X), math.Float64bits(state.Z),
					want.X, want.Z, want.Yaw, want.Moving, want.Running, math.Float64bits(want.X), math.Float64bits(want.Z))
			}
			steps++
			if want.Moving {
				moved++
			}
		}
	}
	// Guard against a truncated or empty vector file passing vacuously.
	if len(file.Cases) < 13 || steps < 871 {
		t.Fatalf("replayed %d cases / %d steps, want at least 13 / 871", len(file.Cases), steps)
	}
	if moved == 0 || moved == steps {
		t.Fatalf("%d of %d steps moved; vectors should cover both moving and blocked steps", moved, steps)
	}
}

func TestVectorDtIsOneThirtieth(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash(vectorsPath))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file vectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	// The session derives dt as 1/tickRate; it must be the same double.
	if file.Dt != 1.0/30 {
		t.Fatalf("vector dt = %v, want 1/30", file.Dt)
	}
}

func TestWrapYaw(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{0, 0},
		{math.Pi, -math.Pi},
		{-math.Pi, -math.Pi},
		{3 * math.Pi / 2, -math.Pi / 2},
		{math.NaN(), 0},
		{math.Inf(1), 0},
		{math.Inf(-1), 0},
	}
	for _, c := range cases {
		if got := WrapYaw(c.in); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("WrapYaw(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	for _, in := range []float64{-100, -7, -0.1, 0.1, 7, 100, 1e9} {
		if got := WrapYaw(in); got < -math.Pi || got >= math.Pi {
			t.Errorf("WrapYaw(%v) = %v, outside [-Pi, Pi)", in, got)
		}
	}
}

func TestClampDirection(t *testing.T) {
	if x, z := ClampDirection(3, 4); math.Abs(x-0.6) > 1e-15 || math.Abs(z-0.8) > 1e-15 {
		t.Errorf("ClampDirection(3,4) = %v,%v, want 0.6,0.8", x, z)
	}
	if x, z := ClampDirection(0.3, -0.4); x != 0.3 || z != -0.4 {
		t.Errorf("short vector changed: %v,%v", x, z)
	}
	for _, bad := range [][2]float64{{math.NaN(), 1}, {1, math.Inf(1)}, {math.Inf(-1), 0}} {
		if x, z := ClampDirection(bad[0], bad[1]); x != 0 || z != 0 {
			t.Errorf("ClampDirection(%v) = %v,%v, want zero vector", bad, x, z)
		}
	}
}

// TestStepNeverLeavesWalkableGround drives a player with hostile inputs and
// checks the invariant the server depends on: the position stays walkable
// and never moves further than one tick at run speed.
func TestStepNeverLeavesWalkableGround(t *testing.T) {
	zone := loadZone(t, "freshwater_lake_01")
	const dt = 1.0 / 30
	maxStep := zone.Movement.RunSpeedMs*dt + 1e-9
	spawn := zone.World.SpawnPoints[0]
	state := State{X: spawn.X, Z: spawn.Z}

	seed := uint32(7)
	rnd := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(seed) / 4294967296
	}
	extremes := []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e308, -1e308, 5e-324, 0}
	for i := 0; i < 20000; i++ {
		in := Input{DirX: rnd()*4 - 2, DirZ: rnd()*4 - 2, Run: rnd() < 0.5, Yaw: rnd()*20 - 10}
		if i%17 == 0 {
			in.DirX = extremes[i%len(extremes)]
		}
		if i%23 == 0 {
			in.DirZ = extremes[(i/23)%len(extremes)]
		}
		next := Step(state, in, zone, dt)
		if !zone.World.Walkable(next.X, next.Z) {
			t.Fatalf("step %d left walkable ground: %+v after input %+v", i, next, in)
		}
		if d := math.Hypot(next.X-state.X, next.Z-state.Z); d > maxStep {
			t.Fatalf("step %d moved %v m, more than one run tick (%v)", i, d, maxStep)
		}
		if next.Moving != (next.X != state.X || next.Z != state.Z) || (next.Running && !next.Moving) {
			t.Fatalf("step %d: inconsistent flags %+v", i, next)
		}
		state = next
	}
}

// TestSlidePrefersXAxis pins the order of the fallback: when the full step is
// blocked and either axis alone would be allowed, the x part is taken. The
// generated vectors do not contain such a step, so it is searched for here.
func TestSlidePrefersXAxis(t *testing.T) {
	zone := loadZone(t, "freshwater_lake_01")
	const dt = 1.0 / 30
	lake := zone.World.Lake
	found := 0
	for deg := 0.0; deg < 360 && found < 20; deg += 0.25 {
		a := deg * math.Pi / 180
		// A point less than one step outside the shoreline, stepping
		// diagonally: each axis alone stays dry, both together do not.
		for _, eps := range []float64{0.02, 0.04, 0.06, 0.08, 0.1} {
			start := State{X: lake.CenterX + (lake.RadiusX+eps)*math.Cos(a), Z: lake.CenterZ + (lake.RadiusZ+eps)*math.Sin(a)}
			if !zone.World.Walkable(start.X, start.Z) {
				continue
			}
			for _, dir := range [][2]float64{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				in := Input{DirX: dir[0], DirZ: dir[1], Run: true}
				dx, dz := ClampDirection(in.DirX, in.DirZ)
				sx := dx * zone.Movement.RunSpeedMs * dt
				sz := dz * zone.Movement.RunSpeedMs * dt
				full := zone.World.Walkable(start.X+sx, start.Z+sz)
				xOnly := zone.World.Walkable(start.X+sx, start.Z)
				zOnly := zone.World.Walkable(start.X, start.Z+sz)
				if full || !xOnly || !zOnly {
					continue
				}
				found++
				got := Step(start, in, zone, dt)
				if got.X == start.X || got.Z != start.Z {
					t.Fatalf("at %+v with dir %v: got (%v, %v), want the x part only", start, dir, got.X, got.Z)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("no position found where both single-axis slides are possible; the test checks nothing")
	}
}

func loadVectors(t *testing.T) vectorFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(vectorsPath))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file vectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	return file
}

// TestWalkableBoundaryVectors replays points within a few ulps of the
// shoreline and the outer edge. This is where a fused multiply-add, or any
// other deviation from the reference arithmetic, changes the answer.
func TestWalkableBoundaryVectors(t *testing.T) {
	file := loadVectors(t)
	zone := loadZone(t, file.ZoneID)
	if len(file.Walkable) < 3000 {
		t.Fatalf("vector file has %d walkable points, want at least 3000", len(file.Walkable))
	}
	yes, wrong := 0, 0
	for i, p := range file.Walkable {
		if p.Expect {
			yes++
		}
		if got := zone.World.Walkable(p.X, p.Z); got != p.Expect {
			wrong++
			if wrong <= 5 {
				t.Errorf("walkable point %d (%v, %v): got %v, want %v", i, p.X, p.Z, got, p.Expect)
			}
		}
	}
	if wrong > 0 {
		t.Fatalf("%d of %d boundary points differ from the reference", wrong, len(file.Walkable))
	}
	if yes == 0 || yes == len(file.Walkable) {
		t.Fatalf("%d of %d points are walkable; the vectors should cover both sides", yes, len(file.Walkable))
	}
}

// TestClampBoundaryVectors replays directions whose length is within a few
// ulps of 1, where the decision to normalise depends on the last bit.
func TestClampBoundaryVectors(t *testing.T) {
	file := loadVectors(t)
	if len(file.Clamp) < 600 {
		t.Fatalf("vector file has %d clamp directions, want at least 600", len(file.Clamp))
	}
	changed, wrong := 0, 0
	for i, c := range file.Clamp {
		if c.ExpectX != c.DirX || c.ExpectZ != c.DirZ {
			changed++
		}
		x, z := ClampDirection(c.DirX, c.DirZ)
		if !sameDouble(x, c.ExpectX) || !sameDouble(z, c.ExpectZ) {
			wrong++
			if wrong <= 5 {
				t.Errorf("clamp %d (%v, %v): got (%v, %v), want (%v, %v)", i, c.DirX, c.DirZ, x, z, c.ExpectX, c.ExpectZ)
			}
		}
	}
	if wrong > 0 {
		t.Fatalf("%d of %d clamp directions differ from the reference", wrong, len(file.Clamp))
	}
	if changed == 0 || changed == len(file.Clamp) {
		t.Fatalf("%d of %d directions are clamped; the vectors should cover both outcomes", changed, len(file.Clamp))
	}
}
