package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestTrialPotions(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, blasts := newSpellLab(t, version)
			dies := func(effect string) {
				t.Helper()
				e, m := b.put("cow", 0.5, 64, 0.5)
				m.Still = true
				equal(t, effect, b.afflict(e, effect, 0, 1000), true)
				b.Hurt(e, b.Damage(magic), 1)
				b.Kill(e)
				b.pass(25)
			}
			dies("oozing")
			slimes := b.byClass("Slime")
			if len(slimes) != 2 || slimes[0].Logic.(*Mob).Nature.(*Slime).Size != 2 {
				t.Errorf("%d slimes", len(slimes))
			}
			dies("wind_charged")
			if len(blasts.list) != 1 || !blasts.list[0].Works || blasts.list[0].Power < 3 {
				t.Errorf("gusts %+v", blasts.list)
			}
			dies("weaving")
			webs := 0
			for x := int32(-1); x <= 1; x++ {
				for y := int32(63); y <= 65; y++ {
					for z := int32(-1); z <= 1; z++ {
						if b.blockAt(x, y, z) == "minecraft:cobweb" {
							webs++
						}
					}
				}
			}
			if webs < 1 || webs > 3 {
				t.Errorf("%d cobwebs", webs)
			}
			b.blocks.Fill(-2, 64, -2, 2, 66, 2, "air")
			p, _ := b.join("Anna", 9.5, 64, 0.5)
			b.afflict(p.Entity, "infested", 0, 10000)
			for range 60 {
				p.pause, p.Health = 0, 20
				b.Hurt(p.Entity, b.Damage(magic), 1)
			}
			if n := len(b.byClass("Silverfish")); n < 1 || n > 30 {
				t.Errorf("%d silverfish", n)
			}
		})
	}
}

func (b *lab) sounds() (names []key.Key) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok {
			names = append(names, x.Name)
		}
	}
	return names
}

func TestBreath(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[Head], b.stack("turtle_helmet", 1))
	b.pass(2)
	x := p.ailment(b.known.gills)
	if x == nil || x.Ticks < 190 {
		t.Fatalf("the helmet gives %+v", x)
	}
	b.blocks.Fill(-2, 64, -2, 2, 67, 2, "water")
	b.pass(100)
	if x = p.ailment(b.known.gills); x == nil || x.Ticks > 110 {
		t.Errorf("under water there is %+v left", x)
	}
	q, _ := b.join("Bela", 1.5, 64, 0.5)
	b.afflict(q.Entity, "breath_of_the_nautilus", 0, 1000)
	b.pass(100)
	equal(t, "air of Bela", q.Air, int32(fullAir))
	b.Move(p.Entity, at(b, 0.5, 80, 0.5))
	p.Inventory.Set(inventorySlots[Head], b.stack("stone", 0))
	b.audience.near = nil
	b.afflict(p.Entity, "bad_omen", 0, 100)
	if !slices.ContainsFunc(b.sounds(), func(name key.Key) bool { return name == "minecraft:event.mob_effect.bad_omen" }) {
		t.Errorf("a bad omen sounds like %v", b.sounds())
	}
}
