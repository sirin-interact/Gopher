package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestSleepersAreSentBackAsleep is about clients that still walk when they get to bed.
func TestSleepersAreSentBackAsleep(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	bed := Bed{Head: geom.BlockPos{Y: 64}, Foot: geom.BlockPos{Y: 64, Z: 1}, Way: geom.North}
	equal(t, "result", b.GoToBed(p, bed, Sleeps), Sleeps)
	b.Move(p.Entity, Place{Level: b.Level(p.Entity), Pos: p.Body.Pos, Rot: p.Body.Rot})
	if _, asleep := p.Asleep(); !asleep {
		t.Error("whoever is sent back to bed wakes up")
	}
	b.Move(p.Entity, Place{Level: b.Level(p.Entity), Pos: geom.Vec3{X: 3.5, Y: 64, Z: 0.5}})
	if _, asleep := p.Asleep(); asleep || p.Body.Pos.X != 3.5 {
		t.Errorf("asleep %v at %v after a teleport", asleep, p.Body.Pos)
	}
}
