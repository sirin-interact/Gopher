package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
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

// In the official 1.21.11 and 26.4.1 two effects bring air back, and the third keeps what is left.
func TestAirUnderEffects(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-8, 64, -8, 8, 70, 8, "water")
	for _, x := range []struct {
		effects []string
		want    int32
	}{{nil, 80}, {[]string{"water_breathing"}, 180}, {[]string{"conduit_power"}, 180}, {[]string{"breath_of_the_nautilus"}, 100}, {[]string{"breath_of_the_nautilus", "water_breathing"}, 180}} {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("cow", 4.5, 64, 0.5)
		m.Still = true
		for _, effect := range x.effects {
			b.afflict(p.Entity, effect, 0, 1000)
			b.afflict(e, effect, 0, 1000)
		}
		p.Air, m.Air = 100, 100
		b.pass(20)
		equal(t, fmt.Sprint("air of a player with ", x.effects), p.Air, x.want)
		equal(t, fmt.Sprint("air of a cow with ", x.effects), m.Air, x.want)
		b.Leave(p)
		b.exit(e, entity.Discarded)
	}
}

// Cobwebs hold those less who have the effect that weaves them, as in the official 26.4.1.
func TestWeavingLoosensCobwebs(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-8, 64, -8, 8, 80, 8, "cobweb")
	sinks := func(effect string) float64 {
		e, m := b.put("cow", 0.5, 75, 0.5)
		m.kind = &species{}
		if effect != "" {
			b.afflict(e, effect, 0, 1000)
		}
		b.pass(10)
		y := e.Body.Pos.Y
		b.pass(1)
		return y - e.Body.Pos.Y
	}
	near(t, "without it", sinks(""), 0.00392)
	near(t, "with it", sinks("weaving"), 0.0196)
}

// The official 26.4.1 leaves cobwebs only on these floors.
func TestFloorsForCobwebs(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	for floor, holds := range map[string]bool{
		"stone": true, "glass": true, "oak_slab[type=top]": true, "oak_stairs[half=top]": true, "soul_sand": true, "mud": true, "honey_block": true, "scaffolding": true, "oak_trapdoor[half=top]": true,
		"oak_slab[type=bottom]": false, "oak_stairs[half=bottom]": false, "oak_fence": false, "cobblestone_wall": false, "oak_leaves": false, "farmland": false, "snow[layers=7]": false,
		"hopper": false, "anvil": false, "chest": false, "cauldron": false, "iron_bars": false, "oak_sign": false, "cobweb": false,
	} {
		b.blocks.Fill(-3, 62, -3, 3, 62, 3, "stone")
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, floor)
		b.blocks.Fill(-3, 64, -3, 3, 66, 3, "air")
		for range 5 {
			e, _ := b.put("cow", 0.5, 64, 0.5)
			b.afflict(e, "weaving", 0, 1000)
			b.Kill(e)
			b.pass(25)
		}
		webs := 0
		for x := int32(-1); x <= 1; x++ {
			for z := int32(-1); z <= 1; z++ {
				if b.blockAt(x, 64, z) == "minecraft:cobweb" {
					webs++
				}
			}
		}
		equal(t, "cobwebs on "+floor, webs > 0, holds)
	}
}
