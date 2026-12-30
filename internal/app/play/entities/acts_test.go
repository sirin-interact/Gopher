package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func (r *ranger) Escaping(_ *entity.Entity, from Scare) bool { return r.ask("escape", nil, from) }
func (r *ranger) Homebound(*entity.Entity) bool              { return r.ask("home", nil) }
func (r *ranger) Digging(_ *entity.Entity, at geom.BlockPos) bool {
	return r.ask("dig", nil, at.Y)
}
func (r *ranger) Laying(_ *entity.Entity, at geom.BlockPos, eggs *int) bool {
	return r.ask("lay", eggs, *eggs >= 1 && *eggs <= 4)
}
func (r *ranger) Potioning(_, at *entity.Entity, how Potioning, potion *item.Stack) bool {
	return r.ask("potion", potion, how, " ", at != nil)
}
func (r *ranger) Puffing(_ *entity.Entity, size int32) bool { return r.ask("puff", nil, size) }

// times returns how often something was asked, and forgets all.
func (r *ranger) times(what string) (n int) {
	for _, asked := range r.asked {
		if asked == what {
			n++
		}
	}
	r.asked = nil
	return n
}

func TestEndermenAskBeforeTheyEscape(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		r := &ranger{}
		b.env.Listener = r
		start := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		p, _ := b.join("Anna", 30.5, 64, 0.5)
		stays := func(what string, tries int, scare func(e *entity.Entity, m *Mob)) {
			t.Helper()
			for _, refuse := range []bool{true, false} {
				asked, gone := 0, 0
				r.refuse = refuse
				for range tries {
					e, m := b.put("enderman", 0.5, 64, 0.5)
					scare(e, m)
					if b.pass(1); between(e.Body.Pos, start) > 1 {
						gone++
					}
					asked += r.times(what)
					b.Vanish(e)
				}
				if asked == 0 || gone > asked || (gone == 0) != refuse {
					t.Errorf("%s: asked %d times, gone %d times, refused %t", what, asked, gone, refuse)
				}
			}
		}
		stays("escape2", 40, func(e *entity.Entity, _ *Mob) { b.Hurt(e, b.Damage(magic), 1) })
		stays("escape1", 10, func(e *entity.Entity, m *Mob) {
			health := m.Health
			arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65.5, Z: 4.5}, Way: geom.Vec3{Z: -1}, Force: 2, Fire: 100})
			b.pass(4)
			equal(t, "the arrow hurts it", m.Health, health)
			equal(t, "the arrow lights it", m.Fire, int32(0))
			if alive(arrow) {
				b.exit(arrow, entity.Discarded)
			}
		})
		b.rooms[0].raining = true
		b.env.Sky.(*testSky).raining = true
		stays("escape4", 40, func(e *entity.Entity, _ *Mob) { b.pass(4) })
	}, "enderman")
}

func TestTurtlesAskBeforeTheyLay(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		b.blocks.Fill(-24, 63, -4, -16, 63, 4, "sand")
		e, m := b.put("turtle", 0.5, 64, 0.5)
		x := m.Nature.(*Turtle)
		x.Eggs = true
		x.settles(geom.BlockPos{X: -20, Y: 64})
		b.pass(400)
		equal(t, "asked whether it goes home", r.times("home") > 1, true)
		equal(t, "it is far from home", x.farFromHome(e.Body.Pos), true)
		r.refuse = false
		b.until("it is home", 6000, func() bool { return !x.farFromHome(e.Body.Pos) })
		equal(t, "asked once", r.times("home"), 1)

		r.refuse = true
		b.until("it wants to dig", 3000, func() bool { return slices.Contains(r.asked, "dig64") })
		b.pass(turtleDigs + 20)
		equal(t, "it digs", e.Meta[b.Types.Slot("Turtle", "LAYING_EGG")] == any(true), false)
		equal(t, "it still carries them", x.Eggs, true)
		r.refuse, r.asked = false, nil
		b.until("it digs", 3000, func() bool { return x.digs > 0 })
		r.hears(t, "dig64")
		r.refuse = true
		b.until("it wants to lay", 3000, func() bool { return slices.Contains(r.asked, "laytrue") })
		b.pass(2)
		equal(t, "eggs", len(b.shoreCount("minecraft:turtle_egg")), 0)
		equal(t, "it still carries them", x.Eggs, true)
		r.refuse = false
		r.change = func(about any) {
			if eggs, ok := about.(*int); ok {
				*eggs = 9
			}
		}
		b.until("it has laid", 6000, func() bool { return !x.Eggs })
		list := b.shoreCount("minecraft:turtle_egg")
		equal(t, "nests", len(list), 1)
		state, _ := b.rooms[0].Blocks.Get(list[0])
		eggs, _ := b.data.BlockOf(state).Value(state, "eggs")
		equal(t, "eggs in it", eggs, "4")
	})
}

func TestWitchesAskAboutTheirPotions(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		e, m := b.put("witch", 0.5, 64, 0.5)
		x := m.Nature.(*Witch)
		b.SetHealth(e, 12)
		witchDrinks(b.Entities, e, m, &deed{name: "minecraft:healing"})
		r.hears(t, "potion0 false")
		equal(t, "drinks", x.drinks, int32(0))
		equal(t, "holds", m.Gear[MainHand].Count, int32(0))

		r.refuse = false
		r.change = func(about any) { *about.(*item.Stack) = b.witchBrew("minecraft:potion", "minecraft:swiftness") }
		witchDrinks(b.Entities, e, m, &deed{name: "minecraft:healing"})
		equal(t, "holds", b.witchBottle(m.Gear[MainHand]), "minecraft:swiftness")
		r.change = func(about any) { *about.(*item.Stack) = b.witchBrew("minecraft:potion", "minecraft:strength") }
		r.asked = nil
		witchSwallows(b.Entities, e, m, &deed{})
		r.hears(t, "potion1 false")
		equal(t, "is fast", m.Effect(b.effect("speed")) > 0, false)
		equal(t, "is strong", m.Effect(b.effect("strength")) > 0, true)
		r.refuse = true
		witchSwallows(b.Entities, e, m, &deed{})
		equal(t, "holds", m.Gear[MainHand].Count, int32(0))

		p, _ := b.join("Anna", 6.5, 64, 0.5)
		r.asked = nil
		witchHurls(b.Entities, e, m, &deed{other: p.ID})
		r.hears(t, "potion2 true")
		equal(t, "potions", len(b.of("splash_potion")), 0)
		r.refuse = false
		for _, bottle := range []key.Key{splashPotion, lingeringPotion} {
			r.change = func(about any) { *about.(*item.Stack) = b.witchBrew(bottle, "minecraft:strength") }
			witchHurls(b.Entities, e, m, &deed{other: p.ID})
			flying := b.of(string(bottle[len("minecraft:"):]))
			equal(t, "flying "+string(bottle), len(flying), 1)
			equal(t, "in it", b.witchBottle(flying[0].Logic.(*Projectile).Item), "minecraft:strength")
		}
	})
}

func TestPufferfishAskBeforeTheyPuff(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		r := &ranger{refuse: true}
		b.env.Listener = r
		e, m := b.put("pufferfish", 0.5, 56, 0.5)
		b.kinds[e.Type].goals = nil
		b.seaGo(p.Entity, 2.3, 56, 0.5)
		b.pass(2 * pufferLooks)
		equal(t, "size", m.Nature.(*Pufferfish).Puff, int32(0))
		equal(t, "asked", r.times("puff1") > 0, true)
		r.refuse = false
		b.pass(pufferLooks)
		equal(t, "size", m.Nature.(*Pufferfish).Puff, int32(1))
		equal(t, "asked", r.times("puff1"), 1)
	}
}
