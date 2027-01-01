package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// newSpellLab is a meadow where the enchantments of a version work.
func newSpellLab(t *testing.T, version string) (*lab, *bang) {
	b := newPackLab(t, version, &testSky{})
	tables := b.env.Loot.(*loot.Tables)
	tables.Server = pace{nil, b}
	spells, err := tables.Spells()
	if err != nil {
		t.Fatal(err)
	}
	blasts := &bang{lab: b}
	b.env.Spells, b.env.Blasts, b.env.Ground = spells, blasts, &testGround{b: b}
	return b, blasts
}

// pace knows how fast everybody is, and nothing else.
type pace struct {
	loot.Server
	*lab
}

func (x pace) About(e *entity.Entity) loot.Entity { return x.lab.About(e) }
func (x pace) Speed(e *entity.Entity) (geom.Vec3, float64) {
	if l := LivingOf(e); l != nil {
		return x.flow(e), l.Fallen
	}
	return e.Body.Vel, 0
}

func (b *lab) spelled(name, spell string, level int32) item.Stack {
	b.t.Helper()
	return b.spelledWith(name, map[string]int32{spell: level})
}

func (b *lab) spelledWith(name string, spells map[string]int32) item.Stack {
	b.t.Helper()
	table, err := enchant.Load(b.env.Items.(*item.Catalog))
	if err != nil {
		b.t.Fatal(err)
	}
	var list []enchant.Level
	for spell, level := range spells {
		id := b.data.ID(enchant.Registry, key.MC(spell))
		if id == registry.None {
			b.t.Fatalf("no enchantment %s", spell)
		}
		list = append(list, enchant.Level{ID: id, Level: level})
	}
	return table.With(b.stack(name, 1), list)
}

func (b *lab) blockAt(x, y, z int32) key.Key {
	s, _ := b.blocks.Get(geom.BlockPos{X: x, Y: y, Z: z})
	return b.data.BlockOf(s).Key
}

func TestBootsThatWorkByThemselves(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			feet := inventorySlots[Feet]
			p.Inventory.Set(feet, b.spelled("iron_boots", "frost_walker", 2))
			b.blocks.Fill(1, 63, -8, 20, 63, 8, "water")
			b.pass(1)
			if got := b.blockAt(3, 63, 0); got != "minecraft:frosted_ice" {
				t.Errorf("the water is %s", got)
			}
			equal(t, "water far away", b.blockAt(4, 63, 0), key.Key("minecraft:water"))
			b.Hurt(p.Entity, b.Damage(hotFloor), 1)
			equal(t, "health on magma", p.Health, float32(20))

			plain := p.Value(b.known.speed)
			b.blocks.Fill(-8, 63, -1, -1, 63, 1, "soul_sand")
			boots := b.spelled("iron_boots", "soul_speed", 3)
			p.Inventory.Set(feet, boots)
			b.Move(p.Entity, at(b, -3.5, 64, 0.5))
			p.Body.OnGround, p.Next.OnGround = true, true
			b.pass(2)
			near(t, "speed on soul sand", p.Value(b.known.speed), plain+0.0405+2*0.0105)
			b.Move(p.Entity, at(b, -20.5, 64, 0.5))
			p.Body.OnGround, p.Next.OnGround = true, true
			b.pass(1)
			near(t, "speed on grass", p.Value(b.known.speed), plain)
			b.Move(p.Entity, at(b, -3.5, 64, 0.5))
			b.pass(1)
			p.Inventory.Set(feet, item.Stack{})
			b.pass(1)
			near(t, "speed without boots", p.Value(b.known.speed), plain)

			p.Inventory.Set(inventorySlots[Chest], b.spelled("iron_chestplate", "fire_protection", 4))
			b.pass(1)
			b.Ignite(p.Entity, 100)
			equal(t, "ticks in flames", p.Fire, int32(40))
		})
	}
}

func at(b *lab, x, y, z float64) Place {
	return Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}}
}

func TestLungeAndWindBurst(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, blasts := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.Look(p.Entity, geom.Rot{Yaw: -90, Pitch: 30})
			p.Inventory.Set(p.Held, b.spelled("iron_spear", "lunge", 2))
			b.pass(1)
			p.swung = 100
			equal(t, "stabs", b.Stab(p), true)
			near(t, "speed ahead", p.Body.Vel.X, 0.916*0.8660254)
			near(t, "speed up", p.Body.Vel.Y, 0)
			p.swung, p.Food.Level = 100, 6
			b.SetVelocity(p.Entity, geom.Vec3{})
			b.Stab(p)
			near(t, "speed ahead of the hungry", p.Body.Vel.X, 0)

			e, _ := b.put("cow", 2.5, 64, 0.5)
			p.Inventory.Set(p.Held, b.spelled("mace", "wind_burst", 3))
			b.pass(1)
			p.swung, p.Fallen, p.Body.OnGround = 100, 5, false
			equal(t, "smashes", b.Attack(p, e), true)
			equal(t, "the rest of its fall", p.Fallen, 0.0)
			if len(blasts.list) != 1 || blasts.list[0].Push != 2.2 || blasts.list[0].Power != 3.5 || !blasts.list[0].Works || blasts.list[0].Source != nil {
				t.Errorf("bursts %+v", blasts.list)
			}
		})
	}
}

func TestExplosionsOfEnchantments(t *testing.T) {
	b, blasts := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("cow", 2.5, 64, 0.5)
	bursts := func(about loot.Blast) Blast {
		about.Radius, about.Damage = 2, registry.None
		b.enact(b.roomOf(e), e, &deedOf{Deed: loot.Deed{Kind: loot.Explodes, Blast: &about}, owner: p.Entity})
		return blasts.list[len(blasts.list)-1]
	}
	if x := bursts(loot.Blast{Push: 0}); x.Push == 0 || !x.Spares {
		t.Errorf("one that neither pushes nor hurts is %+v", x)
	}
	const mobs = "minecraft:mob_explosion_drop_decay"
	if x := bursts(loot.Blast{Push: 1, Breaks: mobs}); x.Spares || x.Decay != mobs {
		t.Errorf("one like that of a mob is %+v", x)
	}
	b.rules.off["minecraft:mob_griefing"] = true
	if x := bursts(loot.Blast{Push: 1, Breaks: mobs}); !x.Spares {
		t.Errorf("one like that of a mob without mob_griefing is %+v", x)
	}
	if x := bursts(loot.Blast{Push: 1, Breaks: "minecraft:tnt_explosion_drop_decay"}); x.Spares {
		t.Errorf("one like that of TNT is %+v", x)
	}
}

func TestSmashes(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			q, _ := b.join("Bela", 3.5, 64, 0.5)
			far, _ := b.put("cow", 8.5, 64, 0.5)
			e, _ := b.put("cow", 2.0, 64, 0.5)
			b.hold(p, "mace", 1)
			b.pass(5)
			b.audience.near = nil
			p.swung, p.Fallen, p.Body.OnGround = 100, 8, false
			equal(t, "smashes", b.Attack(p, e), true)
			if v := q.Body.Vel; v.X < 1 || v.Y < 0.5 {
				t.Errorf("Bela flies with %v", v)
			}
			equal(t, "a cow far away", far.Body.Vel.X, 0.0)
			heavy := false
			for _, m := range b.audience.near {
				x, ok := m.(*out.Sound)
				heavy = heavy || ok && x.Name == "minecraft:item.mace.smash_ground_heavy"
			}
			equal(t, "a heavy sound", heavy, true)
			equal(t, "the way up stops", p.Body.Vel.Y, smashStops)
		})
	}
}

func TestRiptideHurts(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			_, m := b.put("zombie", 3.0, 64, 0.5)
			m.Still = true
			b.Look(p.Entity, geom.Rot{Yaw: -90})
			b.blocks.Fill(-1, 64, -1, 1, 65, 1, "water")
			p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 3))
			b.pass(1)
			equal(t, "aims", b.UseItem(p, false), true)
			b.pass(12)
			b.Release(p)
			near(t, "speed", p.Body.Vel.X, 3)
			equal(t, "spins", p.Flag(b.known.living, spinsFlag), true)
			before := m.Health
			b.Walk(p, geom.Vec3{X: 2.2, Y: 64, Z: 0.5}, true)
			b.pass(1)
			equal(t, "pose", p.Body.Pose, b.known.spinning)
			b.Walk(p, geom.Vec3{X: 2.9, Y: 64, Z: 0.5}, true)
			b.pass(2)
			if m.Health >= before {
				t.Errorf("the zombie has %v of %v", m.Health, before)
			}
			equal(t, "spins after the hit", p.Flag(b.known.living, spinsFlag), false)
		})
	}
}
