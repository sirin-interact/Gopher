package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWhoCountsForCramming has what the official servers say from 1.21.11 to 26.4.1, for a being among others where 4 are too many.
func TestWhoCountsForCramming(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			for _, x := range []struct {
				name string
				n    int // of them
				pigs int // besides
				on   string
				in   string // block
				over string // what is below that
				sits bool   // the victim, on the first of them
				hurt bool
			}{
				{name: "pig", n: 3}, {name: "pig", n: 4, hurt: true},
				{name: "oak_boat", n: 3}, {name: "oak_boat", n: 4, hurt: true}, {name: "oak_chest_boat", n: 4, hurt: true},
				{name: "minecart", n: 4, hurt: true}, {name: "hopper_minecart", n: 4, hurt: true},
				{name: "bat", n: 5}, {name: "armor_stand", n: 5},
				{name: "minecart", n: 1, pigs: 2, sits: true}, {name: "minecart", n: 1, pigs: 3, sits: true, hurt: true},
				{name: "pig", n: 4, on: "item_display"}, {name: "pig", n: 2, on: "minecart"},
				{name: "pig", n: 5, in: "ladder"}, {name: "husk", n: 5, in: "vine"}, {name: "husk", n: 5, in: "scaffolding"},
				{name: "spider", n: 5, in: "ladder", hurt: true}, {name: "cave_spider", n: 5, in: "ladder", hurt: true},
				{name: "pig", n: 5, in: "oak_trapdoor[open=true,facing=west]", over: "ladder[facing=west]"}, {name: "pig", n: 5, in: "oak_trapdoor[open=true,facing=west]", over: "ladder[facing=north]", hurt: true},
			} {
				b := newPackLab(t, version, &testSky{})
				b.place(-4, 63, -4, 4, 63, 4, "stone")
				if b.rules.cramming = 4; x.in != "" {
					b.place(0, 64, 0, 0, 66, 0, x.in)
				}
				if x.over != "" {
					b.place(0, 63, 0, 0, 63, 0, x.over)
				}
				victim, m := b.put("iron_golem", at.X, at.Y, at.Z)
				m.Still = true
				appears := func(name string) *entity.Entity {
					e := b.load(t, name, at, "NoAI", int8(1), "Invulnerable", int8(1), "NoGravity", int8(1))
					edit(e, func(now *entity.Body) { now.Pos = at })
					b.rooms[0].ents.Moved(e)
					return e
				}
				for i := range x.n {
					e := appears(x.name)
					if x.sits && i == 0 {
						equal(t, "gets in", b.Mount(victim, e), true)
					}
					if x.on != "" {
						equal(t, "gets on", b.Mount(e, appears(x.on)), true)
					}
				}
				for range x.pigs {
					appears("pig")
				}
				full := m.Health
				b.pass(60)
				if hurt := m.Health < full; hurt != x.hurt {
					t.Errorf("%+v: hurt %t", x, hurt)
				}
			}
		})
	}
}

// TestClimbersAreCrammed puts a being on a ladder, next to which others stand.
func TestClimbersAreCrammed(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.cramming = 4
	b.blocks.Fill(0, 64, 0, 0, 66, 0, "ladder")
	_, m := b.put("cow", 0.9, 64, 0.5)
	m.Still = true
	for range 4 {
		_, o := b.put("pig", 1.1, 64, 0.5)
		o.Still, o.Invulnerable = true, true
	}
	b.pass(60)
	equal(t, "hurt", m.Health < 10, true)
}
