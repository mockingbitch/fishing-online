// Package world holds the authoritative rules for moving a player around a
// zone. The functions are pure: no clock, no I/O, no shared state.
//
// The rule is defined by packages/game-data/movement.mjs, which the client
// uses for prediction. Both sides must produce identical doubles for
// identical inputs; packages/game-data/testdata/movement-vectors.json pins
// that and is replayed by this package's tests.
package world

import (
	"math"

	"github.com/ufj/server/internal/gamedata"
)

// State is the movement state of one player. Arithmetic is in float64.
type State struct {
	X, Z    float64
	Yaw     float64
	Moving  bool
	Running bool
}

// Input is one movement input, applied for exactly one tick.
type Input struct {
	DirX, DirZ float64
	Run        bool
	Yaw        float64
}

const tau = 2 * math.Pi

// WrapYaw wraps an angle to [-Pi, Pi). Non-finite input gives 0.
func WrapYaw(yaw float64) float64 {
	if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
		return 0
	}
	// math.Mod is C fmod, the same operation as JavaScript's %.
	wrapped := math.Mod(yaw+math.Pi, tau)
	if wrapped < 0 {
		wrapped += tau
	}
	return wrapped - math.Pi
}

// ClampDirection clamps a direction to length <= 1. Non-finite components
// give a zero vector.
func ClampDirection(dirX, dirZ float64) (float64, float64) {
	if !finite(dirX) || !finite(dirZ) {
		return 0, 0
	}
	// The float64 conversions stop the compiler from fusing multiply and add
	// (FMA), which would not match the reference bit for bit.
	length := math.Sqrt(float64(dirX*dirX) + float64(dirZ*dirZ))
	if length > 1 {
		return dirX / length, dirZ / length
	}
	return dirX, dirZ
}

// Step applies one input for one tick of dt seconds and returns the new
// state. It mirrors stepMovement in movement.mjs:
//
//  1. Clamp the direction to length <= 1.
//  2. Step = direction * speed * dt, with the run or walk speed.
//  3. Take the full step if it ends on walkable ground; otherwise the x part
//     alone; otherwise the z part alone; otherwise stay.
//  4. Yaw comes from the input, wrapped; it never affects the position.
func Step(s State, in Input, zone *gamedata.Zone, dt float64) State {
	dirX, dirZ := ClampDirection(in.DirX, in.DirZ)
	speed := zone.Movement.WalkSpeedMs
	if in.Run {
		speed = zone.Movement.RunSpeedMs
	}
	// Evaluated left to right like the reference, each product rounded to
	// float64 before the next operation (no FMA).
	stepX := float64(float64(dirX*speed) * dt)
	stepZ := float64(float64(dirZ*speed) * dt)

	x, z := s.X, s.Z
	if stepX != 0 || stepZ != 0 {
		nx := s.X + stepX
		nz := s.Z + stepZ
		switch {
		case zone.World.Walkable(nx, nz):
			x, z = nx, nz
		case stepX != 0 && zone.World.Walkable(nx, s.Z):
			x = nx
		case stepZ != 0 && zone.World.Walkable(s.X, nz):
			z = nz
		}
	}
	moving := x != s.X || z != s.Z
	return State{X: x, Z: z, Yaw: WrapYaw(in.Yaw), Moving: moving, Running: moving && in.Run}
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
