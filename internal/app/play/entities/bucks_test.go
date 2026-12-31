package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestRidesOfUntamedMounts counts the ticks until an untamed mount throws its rider off, or gives in.
func TestRidesOfUntamedMounts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, name := range []string{"horse", "llama", "zombie_horse"} {
		const many = 500
		sum := 0
		for range many {
			e, _ := b.put(name, 0.5, 64, 0.5)
			for b.Mount(p.Entity, e); p.Vehicle != 0; sum++ {
				b.pass(1)
			}
			b.exit(e, entity.Discarded)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		}
		if mean := float64(sum) / many; mean < 36 || mean > 66 {
			t.Errorf("a rider sits on an untamed %s for %.1f ticks on average, want 48", name, mean)
		}
	}
}

// TestRidersLeaveUntamedMounts gets off in ticks of both kinds: a mount decides in every one.
func TestRidersLeaveUntamedMounts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("horse", 0.5, 64, 0.5)
	for i := range 200 {
		b.Mount(p.Entity, e)
		b.pass(3 + i%2)
		b.Dismount(p.Entity)
		b.pass(3)
		steedOf(m).Temper = 0 // it never gives in
	}
	equal(t, "somebody rides", len(e.Riders), 0)
}

// TestMountsBuckOnlyOnLand puts players on untamed mounts in a deep basin: hardly one finds a place to run to there.
func TestMountsBuckOnlyOnLand(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-60, 58, -60, 60, 63, 60, "water")
	b.blocks.Fill(-60, 57, -60, 60, 57, 60, "stone")
	stay := 0
	for i := range 20 {
		p, _ := b.join(fmt.Sprint("Anna", i), 0.5, 64, 0.5)
		e, _ := b.put("donkey", 0.5, 63, 0.5)
		b.Mount(p.Entity, e)
		b.pass(300)
		if p.Vehicle == e.ID {
			stay++
		}
		b.exit(e, entity.Discarded)
		b.Leave(p)
	}
	equal(t, "riders that stay on", stay, 20)
}

// TestMountsBuckTowardsFullBlocks looks from a basin for places to run to. One is a full block at just the height that was drawn, so nobody climbs the wall in mind.
func TestMountsBuckTowardsFullBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 264, 0.5)
		for _, c := range []struct {
			rim   string
			top   int32 // height of the rim
			finds bool
		}{{"stone", 66, true}, {"packed_ice", 66, true}, {"soul_sand", 66, true}, {"glass", 66, false}, {"ice", 66, false}, {"oak_leaves", 66, false}, {"dirt_path", 66, false}, {"stone_slab", 66, false}, {"stone", 69, false}} {
			b.blocks.Fill(-9, 58, -9, 9, 80, 9, "air")
			b.blocks.Fill(-4, 58, -4, 4, c.top, 4, c.rim)
			b.blocks.Fill(-3, 58, -3, 3, 80, 3, "air")
			b.blocks.Fill(-3, 58, -3, 3, 65, 3, "water")
			e, _ := b.put("llama", 0.5, 65.6, 0.5)
			th, found := b.shoreThought(e), false
			for range 500 {
				at, ok := th.firmSpot(5, 4)
				if found = found || ok; ok {
					equal(t, "height of a place to run to", at.Y, float64(c.top+1))
				}
			}
			equal(t, fmt.Sprint("places on ", c.rim, " at ", c.top), found, c.finds)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestMountsRunOnWithoutTheirRider lets one throw a player off: it does not stop.
func TestMountsRunOnWithoutTheirRider(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	on, times := 0, 20
	for range times {
		e, m := b.put("horse", 0.5, 64, 0.5)
		b.pass(5)
		b.until("it runs", 400, func() bool {
			if steedOf(m).Temper = 0; p.Vehicle == 0 {
				b.Mount(p.Entity, e)
			}
			return len(m.mind.way)-int(m.mind.at) > 2
		})
		b.Dismount(p.Entity)
		b.pass(3)
		if m.mind.want.pace == steedHurry && len(m.mind.way) > int(m.mind.at) {
			on++
		}
		b.exit(e, entity.Discarded)
	}
	equal(t, fmt.Sprint(on, " horses run on"), on >= times/2, true)
}
