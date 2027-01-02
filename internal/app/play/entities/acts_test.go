package entities

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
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
		for _, kind := range []string{"fireball", "wither_skull", "firework_rocket"} {
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), At: geom.Vec3{X: 0.5, Y: 90, Z: 20.5}, Way: geom.Vec3{Y: 1}, Force: 1})
			blast := Source{Type: b.Damage("minecraft:explosion").Type, Direct: ball}
			stays("escape2", 40, func(e *entity.Entity, _ *Mob) { b.Hurt(e, blast, 1) })
			blast.By = p.Entity
			for range 40 {
				e, _ := b.put("enderman", 0.5, 64, 0.5)
				b.Hurt(e, blast, 1)
				equal(t, kind+" of somebody: places after the blast", e.Body.Pos, start)
				b.Vanish(e)
			}
			equal(t, kind+" of somebody: asked", len(r.asked), 0)
		}
		b.blocks.Put(0, 64, 0, "water")
		stays("escape4", 40, func(e *entity.Entity, _ *Mob) { b.pass(4) })
	}, "enderman")
}

// snatcher takes an enderman away, or its life, when it wants to escape.
type snatcher struct {
	Quiet
	takes func(e *entity.Entity)
	hurt  int
}

func (x *snatcher) Escaping(e *entity.Entity, _ Scare) bool { x.takes(e); return true }
func (x *snatcher) Hurting(e *entity.Entity, h *Hit) bool   { x.hurt++; return true }

func TestEndermenGoneBeforeTheyEscape(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for name, takes := range map[string]func(*entity.Entity){"taken away": b.Vanish, "dead": func(e *entity.Entity) { b.SetHealth(e, 0) }} {
			e, _ := b.put("enderman", 0.5, 64, 0.5)
			x := &snatcher{takes: takes}
			b.env.Listener = x
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), At: geom.Vec3{X: 0.5, Y: 90, Z: 20.5}, Way: geom.Vec3{Y: 1}, Force: 1})
			equal(t, name+": it is hurt", b.Hurt(e, Source{Type: b.Damage("minecraft:thrown").Type, Direct: ball}, 1), false)
			equal(t, name+": questions about the hit", x.hurt, 0)
			b.env.Listener = Quiet{}
			if alive(e) {
				b.Vanish(e)
			}
		}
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

func (r *ranger) Cursing(*entity.Entity, *Player) bool { return r.ask("curse", nil) }
func (r *ranger) Doubling(_, child *entity.Entity) bool {
	return r.ask("double", child)
}
func (r *ranger) Swallowing(_ *entity.Entity, _ *Player, was item.Stack, st *item.Stack) bool {
	return r.ask("swallow", st, was.Count)
}
func (r *ranger) Fertilizing(mother, father, by *entity.Entity, meal item.Stack, points *int32) bool {
	return r.ask("fertilize", points, mother != father, by != nil, meal.Count)
}
func (r *ranger) Sitting(_ *entity.Entity, down bool) bool { return r.ask("sit", nil, down) }
func (r *ranger) Mourning(_ *entity.Entity, why *text.Text) bool {
	return r.ask("mourn", why)
}
func (r *ranger) Bobbing(e *entity.Entity, now HookState) {
	x, _ := HookOf(e)
	r.ask("bob", nil, x.State, " ", now)
}
func (r *ranger) Constructing(e *entity.Entity, _ *tick.Level, of []geom.BlockPos) bool {
	return r.ask("build", e, len(of))
}
func (r *ranger) Sorting(_ *entity.Entity, _ *tick.Level, chest geom.BlockPos, _ item.Stack, usual func() bool) bool {
	r.ask("sort", nil, chest.X, usual())
	return r.sorts(usual())
}

func TestCursesAndDoublesMayBeRefused(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		r := &ranger{refuse: true}
		b.env.Listener = r
		e, m := b.put("elder_guardian", 0.5, 56, 0.5)
		client := p.Client.(*testClient)
		client.got = nil
		elderCursesAll(b.Entities, e, m, nil)
		_, seen := last[*out.Event](client.got)
		equal(t, "sees it", seen, false)
		equal(t, "is tired", p.Effect(b.effect("mining_fatigue")) > 0, false)
		r.refuse = false
		elderCursesAll(b.Entities, e, m, nil)
		equal(t, "is tired", p.Effect(b.effect("mining_fatigue")) > 0, true)
		r.hears(t, "curse", "curse")

		s, _ := b.put("shulker", 5.5, 70, 0.5)
		doubles := func() int {
			r.asked = nil
			b.shulkerDoubles(b.level, s, 3, geom.Vec3{X: 7.5, Y: 70, Z: 0.5}, geom.Down)
			r.hears(t, "double")
			return len(b.of("shulker"))
		}
		r.refuse = true
		equal(t, "shulkers", doubles(), 1)
		r.refuse = false
		equal(t, "shulkers", doubles(), 2)
	}
}

func TestCubesAskBeforeTheySwallow(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, _ := b.sulfur("", 1.5, 64, 0.5)
		gives := func(name string) (left int32) {
			b.hold(p, name, 5)
			b.Interact(p, e, Touch{})
			return p.Inventory.Get(p.Held).Count
		}
		equal(t, "blocks left after a refusal", gives("stone"), int32(5))
		equal(t, "in it", m.Gear[BodyArmor].Count, int32(0))
		r.refuse = false
		equal(t, "blocks left", gives("stone"), int32(4))
		equal(t, "in it", b.isItem(m.Gear[BodyArmor], "minecraft:stone"), true)
		r.change = func(about any) { *about.(*item.Stack) = b.stack("dirt", 1) }
		equal(t, "blocks left when it gets another one", gives("oak_planks"), int32(5))
		equal(t, "in it", b.isItem(m.Gear[BodyArmor], "minecraft:dirt"), true)
		r.hears(t, "swallow0", "swallow0", "swallow1")
	}, "sulfur_cube")
}

func one(is bool) int {
	if is {
		return 1
	}
	return 0
}

func TestOthersHearOfEggs(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for kind, meal := range map[string]string{"turtle": "seagrass", "frog": "slime_ball", "sniffer": "torchflower_seeds"} {
			var both [2]*entity.Entity
			breed := func() {
				for i := range both {
					m := both[i].Logic.(*Mob)
					m.Growth, m.Love, m.fed, m.meal = 0, 100, p.ID, b.stack(meal, 1)
				}
				givesBirth(b.Entities, both[0], both[0].Logic.(*Mob), &deed{other: both[1].ID})
			}
			carries := func() (n int) {
				for _, e := range both {
					switch x := e.Logic.(*Mob).Nature.(type) {
					case *Turtle:
						n += one(x.Eggs)
					case *Frog:
						n += one(x.Pregnant)
					}
				}
				return n + len(b.of("item"))
			}
			for i := range both {
				both[i], _ = b.put(kind, float64(i)*2+0.5, 64, 2.5)
			}
			r.refuse = true
			breed()
			equal(t, kind+" with eggs", carries(), 0)
			equal(t, "they love", both[0].Logic.(*Mob).Love+both[1].Logic.(*Mob).Love, int32(0))
			equal(t, "they rest", both[0].Logic.(*Mob).Growth, int32(0))
			r.refuse, r.change = false, func(about any) {
				if points, ok := about.(*int32); ok {
					*points = 50
				}
			}
			breed()
			equal(t, kind+" with eggs", carries(), 1)
			r.hears(t, "fertilizetrue true 1", "fertilizetrue true 1")
			_, points := b.things()
			equal(t, "experience", points, int32(50))
			b.shoreClear()
			r.change, r.asked = nil, nil
			for _, e := range both {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestBeingsAskBeforeTheySit has all that sit down by themselves or by an order.
func TestBeingsAskBeforeTheySit(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{}
		b.env.Listener = r
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind string
			wish func(e *entity.Entity, m *Mob, sits bool)
		}{
			{"wolf", func(_ *entity.Entity, m *Mob, sits bool) { petOf(m).Sits = sits }},
			{"cat", func(_ *entity.Entity, m *Mob, sits bool) { petOf(m).Sits = sits }},
			{"parrot", func(e *entity.Entity, m *Mob, sits bool) {
				if m.Nature.(*Parrot).Sits != sits {
					b.hold(p, "stick", 1)
					b.Interact(p, e, Touch{})
				}
			}},
			{"fox", func(_ *entity.Entity, m *Mob, sits bool) {
				bits := uint8(0)
				if sits {
					bits = foxSits
				}
				foxOf(m).poses(bits)
				m.mind.rule = &rule{dull: true} // or it gets up by itself
			}},
			{"panda", func(_ *entity.Entity, m *Mob, sits bool) {
				if item := b.stack("bamboo", 64); sits {
					m.Gear[MainHand], m.Nature.(*Panda).rests = item, 0
				} else {
					m.Gear[MainHand].Count = 0
				}
			}},
			{"camel", func(e *entity.Entity, m *Mob, sits bool) {
				if sits {
					camelLiesDown(b.Entities, e, m, nil)
				} else {
					b.camelRises(e, m, false)
				}
			}},
		} {
			e, m := b.put(x.kind, 1.5, 64, 0.5)
			calm := *m.kind
			if calm.goals = nil; x.kind == "fox" { // or it may sit down by itself
				m.kind = &calm
			}
			if own, ok := m.Nature.(pet); ok {
				own.pet().Owner = p.UUID
			}
			shown := func() bool {
				switch x := m.Nature.(type) {
				case *Fox:
					return x.shown&foxSits != 0
				case *Panda:
					return b.metaOf(e, "Panda", "DATA_ID_FLAGS").(int8)&int8(pandaEats) != 0
				case *Camel:
					return x.Since < 0
				}
				return b.sits(e)
			}
			wants := func(sits, refuse bool) {
				r.refuse, r.asked = refuse, nil
				x.wish(e, m, sits)
				b.pass(5)
			}
			for _, sits := range []bool{true, false} {
				wants(sits, true)
				equal(t, "a "+x.kind+" that may not", shown(), !sits)
				if want := fmt.Sprint("sit", sits); len(r.asked) == 0 || r.asked[0] != want {
					t.Errorf("a %s: asked %q, not %s", x.kind, r.asked, want)
				}
				wants(!sits, false) // it changes its mind again
				wants(sits, false)
				equal(t, "a "+x.kind+" that may", shown(), sits)
				equal(t, "times that others are asked about a "+x.kind, len(r.asked), 1)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestOthersHearOfDeadPets(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{}
		b.env.Listener = r
		p, client := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "parrot"} {
			for _, refuse := range []bool{true, false} {
				e, m := b.put(kind, 1.5, 64, 0.5)
				m.Nature.(pet).pet().Owner = p.UUID
				r.refuse, r.asked, client.got = false, nil, nil
				r.change = func(about any) {
					if why, ok := about.(*text.Text); ok {
						*why = text.Plain("Farewell")
						r.refuse = refuse
					}
				}
				b.Kill(e)
				b.pass(1)
				equal(t, "asked about a dead "+kind, r.times("mourn"), 1)
				said, heard := last[*out.SystemChat](client.got)
				equal(t, "heard", heard, !refuse)
				if heard {
					equal(t, "words", said.Text, text.Plain("Farewell"))
				}
			}
		}
	})
}

func TestFloatsTellTheirState(t *testing.T) {
	b, _, p := bobberShore(t, "")
	r := &ranger{}
	b.env.Listener = r
	cow, _ := b.put("cow", 0.5, 64, 6.5)
	cow.Logic.(*Mob).Still = true
	_, h := bobberTo(b, p, cow)
	r.asked = slices.DeleteFunc(r.asked, func(s string) bool { return !strings.HasPrefix(s, "bob") })
	r.hears(t, "bob0 1")
	b.exit(cow, entity.Discarded)
	b.pass(2)
	r.hears(t, "bob1 0")
	equal(t, "state", h.state, InTheAir)
}

func TestWhatIsBuiltMayBeRefused(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		of := []geom.BlockPos{{X: 1}, {X: 2}, {X: 3}}
		builds := func() (e *entity.Entity) {
			b.Built(of, func() {
				e = b.Spawn(b.level, b.Types.ID("minecraft:snow_golem"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "BUILD_SNOWMAN")
			})
			return e
		}
		equal(t, "appears", builds() != nil, false)
		r.refuse = false
		equal(t, "appears", builds() != nil, true)
		r.hears(t, "build3", "build3")
		b.put("snow_golem", 4.5, 64, 0.5)
		b.Spawn(b.level, b.Types.ID("minecraft:snow_golem"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		r.hears(t)
	})
}

func TestOthersSortForCopperGolems(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		c := b.testChests()
		full := b.chest(c, "chest", -4, 64, 2, b.stack("dirt", 1))
		empty := b.chest(c, "chest", -6, 64, -5)
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		r := &ranger{sorts: func(usual bool) bool { return !usual }}
		b.env.Listener = r
		m.Gear[MainHand] = b.stack("cobblestone", 16)
		uses := func(at geom.BlockPos) bool { return b.copperGolemUses(b.rooms[0], e, m, c, at, false) }
		equal(t, "a chest with something else", uses(full), true)
		equal(t, "an empty one", uses(empty), false)
		r.hears(t, "sort-4 false", "sort-6 true")
	})
}

func (r *ranger) Clashing(_, _ *entity.Entity) bool { return r.ask("clash", nil) }
func (r *ranger) Landing(_ *entity.Entity, at geom.BlockPos, fallen *float64) bool {
	return r.ask("land", fallen, at.Y, " ", math.Round(*fallen))
}
func (r *ranger) Aching(_ *entity.Entity, _ registry.ID, level int32) bool {
	return r.ask("ache", nil, level)
}
func (r *ranger) Scuffing(_ *entity.Entity, _ item.Stack, points int32) int32 {
	if !r.ask("scuff", &points, points) {
		return 0
	}
	return points
}
func (r *ranger) Drenching(_ *entity.Entity, x *Drench) bool {
	return r.ask("drench", x, len(x.Hurts), len(x.Quenches), len(x.Wets))
}

// TestNobodyIsAskedInVain has a listener that wants none of the frequent events.
func TestNobodyIsAskedInVain(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	r := &ranger{}
	b.env.Listener = r
	p, _ := b.join("Anna", 9.5, 66, 0.5)
	for range 2 {
		e, _ := b.put("cow", 0.5, 70, 0.5)
		b.afflict(e, "poison", 0, 200)
	}
	b.pass(60)
	b.Walk(p, geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, true)
	r.hears(t)
}

func TestClashesMayBeRefused(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true, wants: Clashes}
		b.env.Listener = r
		b.Entities.hears = r.Wants()
		one, m := b.put("cow", 0.5, 64, 0.5)
		other, n := b.put("cow", 0.7, 64, 0.5)
		m.kind = &species{hooks: m.kind.hooks}
		n.kind = m.kind
		apart := func() float64 { return other.Body.Pos.X - one.Body.Pos.X }
		b.pass(20)
		near(t, "way between them", apart(), 0.2)
		if n := r.times("clash"); n < 30 || n > 40 {
			t.Errorf("asked %d times", n)
		}
		r.refuse = false
		b.pass(40)
		equal(t, "they are apart", apart() > 0.8, true)

		r.refuse = true
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		third, x := b.put("cow", 9.7, 64, 0.5)
		x.kind = m.kind
		at := third.Body.Pos
		b.pass(20)
		equal(t, "a player pushes nobody either", third.Body.Pos, at)
		r.refuse = false
		b.pass(40)
		equal(t, "and then it does", third.Body.Pos.X > at.X+0.3, true)
		equal(t, "its own place", p.Body.Pos.X, 9.5)
	})
}

func TestOthersCushionFalls(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{wants: Landings}
		b.env.Listener = r
		b.Entities.hears = r.Wants()
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		p.Mode = Survival
		for _, x := range []struct {
			name    string
			refuse  bool
			becomes float64
			hurts   float32
		}{{"as it is", false, 0, 7}, {"not at all", true, 0, 0}, {"less", false, 5, 2}, {"no fall", false, -1, 0}} {
			r.refuse, r.asked = x.refuse, nil
			r.change = func(about any) {
				if fallen, ok := about.(*float64); ok && x.becomes != 0 {
					*fallen = x.becomes
				}
			}
			e, m := b.put("cow", 0.5, 74, 0.5)
			b.until("the cow lands", 60, func() bool { return e.Body.OnGround })
			b.pass(2)
			equal(t, "harm of a cow that falls "+x.name, 10-m.Health, x.hurts)
			r.hears(t, "land63 10")
			b.exit(e, entity.Discarded)

			p.pause, p.Fallen = 0, 0
			b.SetHealth(p.Entity, 20)
			b.goes(p, 9.5, 74, 0.5)
			r.asked = nil
			b.Walk(p, geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, true)
			equal(t, "harm of a player who falls "+x.name, 20-p.Health, x.hurts)
			r.hears(t, "land63 10")
			want := 10.0
			if x.refuse || x.becomes < 0 {
				want = 0
			} else if x.becomes > 0 {
				want = x.becomes
			}
			near(t, "what blocks feel of it", b.Felt(p, 10), want)
			b.Walk(p, geom.Vec3{X: 9.6, Y: 64, Z: 0.5}, true)
			near(t, "what blocks feel of a later one that nobody was asked about", b.Felt(p, 3), 3)
			equal(t, "distance that is left", p.Fallen, 0.0)
		}
	})
}

func TestEffectsAskBeforeTheyWork(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true, wants: Pangs}
		b.env.Listener = r
		b.Entities.hears = r.Wants()
		e, m := b.put("cow", 0.5, 64, 0.5)
		b.afflict(e, "poison", 1, 100)
		b.pass(100)
		equal(t, "health", m.Health, float32(10))
		if n := r.times("ache1"); n != 100/12 {
			t.Errorf("asked %d times", n)
		}
		harm := Effect{ID: b.effect("instant_damage"), Ticks: 1}
		b.dose(e, harm, 1, Source{Type: registry.None}, ByDrink)
		equal(t, "health", m.Health, float32(10))
		r.refuse = false
		b.dose(e, harm, 1, Source{Type: registry.None}, ByDrink)
		equal(t, "health", m.Health, float32(4))
		r.hears(t, "ache0", "ache0")
	})
}

func TestOthersSpareTheThingsOfMobs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{}
		b.env.Listener = r
		e, m := b.put("zombie", 0.5, 64, 0.5)
		helmet := b.stack("iron_helmet", 1)
		for _, x := range []struct {
			refuse bool
			change int32
			worn   int32
		}{{false, 0, 3}, {true, 0, 0}, {false, 5, 5}} {
			r.refuse, r.change = x.refuse, func(about any) {
				if x.change > 0 {
					*about.(*int32) = x.change
				}
			}
			left, broke, ok := b.scuffs(e, m, Head, helmet, 3)
			equal(t, "breaks, and goes on", [2]bool{broke, ok}, [2]bool{false, true})
			equal(t, "points", b.env.Items.Damage(left), x.worn)
		}
		r.hears(t, "scuff3", "scuff3", "scuff3")
	})
}

func TestOthersKeepTheWaterAway(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		r := &ranger{refuse: true}
		b.env.Listener = r
		blaze, hot := b.put("blaze", 0.5, 64, 0.5)
		cow, burning := b.put("cow", 1.5, 64, 0.5)
		_, dry := b.put("axolotl", -0.5, 64, 0.5)
		pig, wet := b.put("pig", 0.5, 64, 1.5)
		for _, m := range []*Mob{hot, burning, wet} {
			m.Still = true
		}
		dry.SetBase(b.known.speed, 0) // one without a will of its own would get its air back
		splash := func() {
			burning.Fire, dry.Air, wet.Fire = 200, 100, 200
			hot.pause, hot.Health, wet.Health, wet.pause = 0, 20, 10, 0
			r.asked = nil
			b.throwBottle("splash_potion", blaze)
			equal(t, "times that others were asked", r.times("drench1 2 1"), 1)
		}
		splash()
		equal(t, "nothing happens", fmt.Sprint(hot.Health, burning.Fire > 0, dry.Air < 100), "20 true true")
		r.refuse = false
		splash()
		equal(t, "all is as usual", fmt.Sprint(hot.Health, burning.Fire > 0, dry.Air > 100), "19 false true")
		r.change = func(about any) {
			if x, ok := about.(*Drench); ok {
				x.Hurts, x.Quenches, x.Wets = []*entity.Entity{pig}, []*entity.Entity{cow}, nil
			}
		}
		splash()
		equal(t, "it is as others want", fmt.Sprint(hot.Health, wet.Health < 10, burning.Fire > 0, wet.Fire > 0, dry.Air < 100), "20 true false true true")
	})
}
