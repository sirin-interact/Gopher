package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// icy counts the frosted ice in the lake of newLake.
func (b *lab) icy() (n int) {
	for x := int32(-8); x <= 8; x++ {
		for z := int32(-8); z <= 8; z++ {
			if b.blockAt(x, 63, z) == "minecraft:frosted_ice" {
				n++
			}
		}
	}
	return n
}

func (b *lab) newLake() {
	b.blocks.Fill(-8, 62, -8, 8, 62, 8, "stone")
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "water")
	b.blocks.Put(0, 63, 0, "stone")
}

// The numbers of the blocks were counted on the official servers.
func TestFrostWalkerOnStands(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			for _, c := range []struct {
				name   string
				level  int32
				height float64
				more   []any
				ticks  int
				want   int
			}{
				{"on the ground", 1, 0, nil, 2, 24},
				{"level 2", 2, 0, nil, 2, 44},
				{"marker", 1, 0, []any{"OnGround", int8(1), "Marker", int8(1)}, 1, 24},
				{"without gravity", 1, 0, []any{"OnGround", int8(1), "NoGravity", int8(1)}, 1, 24},
				{"falls a bit", 1, 0.3, nil, 8, 24},
				{"hangs in the air", 1, 0.3, []any{"NoGravity", int8(1)}, 8, 0},
				{"bare feet", 0, 0, []any{"OnGround", int8(1)}, 8, 0},
			} {
				b.newLake()
				e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64 + c.height, Z: 0.5}, c.more...)
				if c.height == 0 {
					b.pass(5)
				}
				if c.level > 0 {
					b.Wear(e, Feet, b.spelled("iron_boots", "frost_walker", c.level))
				}
				b.pass(c.ticks)
				equal(t, "ice around one that is "+c.name, b.icy(), c.want)
				b.Erase(e, Erased)
			}

			b.newLake()
			e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.Wear(e, Feet, b.spelled("iron_boots", "frost_walker", 1))
			b.pass(40)
			b.newLake()
			b.blocks.Fill(0, 63, 0, 1, 63, 0, "stone")
			b.SetVelocity(e, geom.Vec3{X: 0.9})
			b.pass(8)
			if b.icy() == 0 {
				t.Error("one that is pushed into the next block freezes nothing")
			}
		})
	}
}

func TestLandingFreezes(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			b.newLake()
			e, m := b.put("zombie", 0.5, 64.3, 0.5)
			m.Dull = true
			b.Wear(e, Feet, b.spelled("iron_boots", "frost_walker", 1))
			b.pass(2)
			equal(t, "ice before it lands", b.icy(), 0)
			b.pass(8)
			equal(t, "ice after that", b.icy(), 24)
			b.Erase(e, Erased)

			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.Inventory.Set(inventorySlots[Feet], b.spelled("iron_boots", "frost_walker", 1))
			b.pass(2)
			b.newLake()
			b.pass(2)
			equal(t, "ice around a player who stands", b.icy(), 0)
			for _, y := range []float64{64.4, 64.6, 64.3, 64} {
				b.Walk(p, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, y == 64)
				b.pass(1)
			}
			equal(t, "ice around one who has jumped", b.icy(), 24)
		})
	}
}

func TestStandsOnPowderSnow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-8, 64, -8, 8, 65, 8, "powder_snow")
		for _, c := range []struct {
			boots  string
			height float64
			more   []any
			want   float64
		}{
			{"leather_boots", 66.2, nil, 66}, {"leather_boots", 66.2, []any{"Small", int8(1)}, 66}, {"leather_boots", 65.5, nil, 65}, {"iron_boots", 66.2, nil, 64},
			{"leather_boots", 69, nil, 65}, // it breaks through the first block
		} {
			e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: c.height, Z: 0.5}, c.more...)
			b.Wear(e, Feet, b.stack(c.boots, 1))
			b.pass(100)
			near(t, "feet in "+c.boots, e.Body.Pos.Y, c.want)
			b.Wear(e, Feet, item.Stack{})
			b.pass(100)
			near(t, "feet without "+c.boots, e.Body.Pos.Y, 64)
			b.Erase(e, Erased)
		}
	})
}

// busySpells are enchantments that do something in every tick, as those of data packs can.
type busySpells struct {
	noSpells
	ticks *int
}

func (busySpells) Lives(_ string, st item.Stack) (moves, ticks bool) { return false, st.Patch != nil }

func (x busySpells) Ticked(dst []loot.Deed, _ string, _ item.Stack, _ *loot.Context) []loot.Deed {
	*x.ticks++
	return dst
}

func TestEnchantmentsWorkOnStandsThatRest(t *testing.T) {
	n := 0
	b := newMeadow(t, func(e *Env) { e.Spells = busySpells{ticks: &n} })
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
	b.Wear(e, MainHand, b.enchanted("iron_sword"))
	b.pass(20)
	n = 0
	b.pass(10)
	equal(t, "ticks in which they did something", n, 10)
}
