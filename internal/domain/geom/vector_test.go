package geom

import (
	"math"
	"testing"
)

func TestPlaces(t *testing.T) {
	v := Vec3{X: -0.5, Y: 64, Z: 16}
	if got, want := v.Block(), (BlockPos{X: -1, Y: 64, Z: 16}); got != want {
		t.Errorf("Block() = %v, want %v", got, want)
	}
	if got, want := v.Chunk(), (ChunkPos{X: -1, Z: 1}); got != want {
		t.Errorf("Chunk() = %v, want %v", got, want)
	}
	p := BlockPos{X: -3, Y: 5, Z: 7}
	if got, want := p.Corner(), (Vec3{X: -3, Y: 5, Z: 7}); got != want || got.Block() != p {
		t.Errorf("Corner() = %v, want %v", got, want)
	}
	if got, want := p.Foot(), (Vec3{X: -2.5, Y: 5, Z: 7.5}); got != want || got.Block() != p {
		t.Errorf("Foot() = %v, want %v", got, want)
	}
}

func TestVectors(t *testing.T) {
	a, b := Vec3{X: 1, Y: 2, Z: 3}, Vec3{X: 4, Y: -5, Z: 6}
	if got, want := a.Plus(b), (Vec3{X: 5, Y: -3, Z: 9}); got != want {
		t.Errorf("Plus() = %v, want %v", got, want)
	}
	if got, want := a.Minus(b), (Vec3{X: -3, Y: 7, Z: -3}); got != want {
		t.Errorf("Minus() = %v, want %v", got, want)
	}
	if got, want := a.Times(-2), (Vec3{X: -2, Y: -4, Z: -6}); got != want {
		t.Errorf("Times() = %v, want %v", got, want)
	}
	if got := b.Squared(); got != 77 {
		t.Errorf("Squared() = %v, want 77", got)
	}
}

func TestDirection(t *testing.T) {
	for look, want := range map[Rot]Vec3{
		{}: {Z: 1}, {Yaw: 90}: {X: -1}, {Yaw: 180}: {Z: -1}, {Yaw: -90}: {X: 1}, {Pitch: 90}: {Y: -1}, {Yaw: 30, Pitch: -90}: {Y: 1},
	} {
		if got := look.Direction(); math.Sqrt(got.Minus(want).Squared()) > 1e-9 {
			t.Errorf("%v looks to %v, want %v", look, got, want)
		}
	}
}
