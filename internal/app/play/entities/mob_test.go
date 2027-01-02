package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// testSky is a sky that the test sets.
type testSky struct {
	raining  bool
	thunder  bool
	darkness uint8
	day      int64
}

func (s *testSky) Raining(*tick.Level) bool    { return s.raining }
func (s *testSky) Thundering(*tick.Level) bool { return s.thunder }
func (s *testSky) Darkness(*tick.Level) uint8  { return s.darkness }

// DayTime is midnight for tests that only say how dark it is.
func (s *testSky) DayTime(*tick.Level) int64 {
	if s.day == 0 && s.darkness == night {
		return 18000
	}
	return s.day
}

// Clock goes on in every level, also where nobody sees it.
func (s *testSky) Clock(l *tick.Level, _ key.Key) int64 { return s.DayTime(l) }

const night = 11

// newMeadow is a lab with grass at the height of 64.
func newMeadow(t testing.TB, change func(*Env)) *lab {
	b := newLab(t, change)
	b.blocks.Fill(-48, 63, -48, 48, 63, 48, "grass_block")
	return b
}

// soil makes the ground as deep as in real worlds. Who strolls looks for places in it.
func (b *lab) soil(side int32) { b.blocks.Fill(-side, 56, -side, side, 62, side, "dirt") }

// put lets a mob appear without anything that is up to chance.
func (b *lab) put(name string, x, y, z float64) (*entity.Entity, *Mob) {
	b.t.Helper()
	kind := b.Types.ID(key.MC(name))
	if kind == registry.None {
		b.t.Fatalf("no type %s", name)
	}
	e := b.newMob(kind, geom.Vec3{X: x, Y: y, Z: z})
	e.Body.Rot, e.Body.HeadYaw = geom.Rot{}, 0
	e.Next = e.Body
	m := e.Logic.(*Mob)
	m.mind.noted = -1 // it strikes back at once, unlike others who have just appeared
	b.present(e, m)
	b.enter(e, b.level)
	return e, m
}

func (b *lab) hold(p *Player, name string, n int32) {
	p.Inventory.Set(p.Held, b.stack(name, n))
	p.wear(b.Entities)
}

func (b *lab) of(name string) (list []*entity.Entity) {
	for e := range b.level.Ents.(*entity.Index).All() {
		if b.data.Entities[e.Type].Key == key.MC(name) {
			list = append(list, e)
		}
	}
	return list
}

// until runs ticks until something is true.
func (b *lab) until(what string, most int, ok func() bool) int {
	b.t.Helper()
	for n := range most {
		if ok() {
			return n
		}
		b.pass(1)
	}
	b.t.Fatalf("not after %d ticks: %s", most, what)
	return most
}

func flat(a, b *entity.Entity) float64 {
	return math.Hypot(a.Body.Pos.X-b.Body.Pos.X, a.Body.Pos.Z-b.Body.Pos.Z)
}

func TestMobsStrollWhilePlayersAreClose(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-12, 64, -12, 12, 65, -12, "stone")
	b.blocks.Fill(-12, 64, 12, 12, 65, 12, "stone")
	b.blocks.Fill(-12, 64, -12, -12, 65, 12, "stone")
	b.blocks.Fill(12, 64, -12, 12, 65, 12, "stone")
	b.blocks.Fill(4, 64, -4, 6, 64, 4, "stone")
	for i, name := range []string{"cow", "pig", "sheep", "chicken", "villager"} {
		b.put(name, float64(2*i)-6.5, 64, 6.5)
	}
	way := map[entity.ID]float64{}
	last := map[entity.ID]geom.Vec3{}
	watch := func(ticks int) {
		clear(way)
		for range ticks {
			b.pass(1)
			for e := range b.level.Ents.(*entity.Index).All() {
				if _, ok := e.Logic.(*Mob); !ok {
					continue
				}
				if p, ok := last[e.ID]; ok {
					way[e.ID] += math.Sqrt(between(p, e.Body.Pos))
				}
				last[e.ID] = e.Body.Pos
				if p := e.Body.Pos; max(math.Abs(p.X), math.Abs(p.Z)) > 12 || p.Y < 64 || p.Y > 65.5 {
					t.Fatalf("%s got to %v", b.data.Entities[e.Type].Key, p)
				}
				if !b.rooms[0].space.Free(entity.Grow(e.Body.Box(), -1e-6, -1e-6, -1e-6), entity.Stance{}) {
					t.Fatalf("%s is inside of a block at %v", b.data.Entities[e.Type].Key, e.Body.Pos)
				}
			}
		}
	}
	watch(300)
	watch(400)
	for e := range b.level.Ents.(*entity.Index).All() {
		if m, ok := e.Logic.(*Mob); ok && way[e.ID] > 0.5 != m.kind.roves {
			t.Errorf("with nobody around the %s walked %.1f blocks", b.data.Entities[e.Type].Key, way[e.ID])
		}
	}
	b.join("Anna", 9, 64, 9)
	watch(1500)
	for e := range b.level.Ents.(*entity.Index).All() {
		if m, ok := e.Logic.(*Mob); ok && way[e.ID] < 3 {
			t.Errorf("%s walked only %.1f blocks, %+v", b.data.Entities[e.Type].Key, way[e.ID], m.mind.way)
		}
	}
}

func TestPanic(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	for _, name := range []string{"cow", "pig", "sheep", "chicken"} {
		e, m := b.put(name, 0.5, 64, 0.5)
		from := e.Body.Pos
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.pass(60)
		if d := math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z); d < 2 {
			t.Errorf("a %s that was hit ran only %.1f blocks, %d %d", name, d, m.scared, e.Age)
		}
		b.exit(e, entity.Discarded)
	}
}

func TestTemptation(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	for name, food := range map[string]string{"cow": "wheat", "pig": "carrot", "sheep": "wheat", "chicken": "wheat_seeds"} {
		e, _ := b.put(name, 0.5, 64, 0.5)
		b.hold(p, "stone", 1)
		b.pass(5)
		b.hold(p, food, 1)
		b.until(name+" follows "+food, 300, func() bool { return flat(e, p.Entity) < 2.6 })
		b.exit(e, entity.Discarded)
	}
}

func TestBreeding(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	a, am := b.put("cow", 0.5, 64, 0.5)
	c, cm := b.put("cow", 3.5, 64, 0.5)
	a.Extra.Put("variant", "minecraft:cold")
	c.Extra.Put("variant", "minecraft:cold")
	b.hold(p, "wheat", 3)
	equal(t, "feeds one", b.Interact(p, a, Touch{}), true)
	equal(t, "feeds it twice", b.Interact(p, a, Touch{}), false)
	equal(t, "feeds the other", b.Interact(p, c, Touch{}), true)
	equal(t, "wheat that is left", p.Inventory.Get(0).Count, 1)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 15.5}})
	b.until("a calf", 300, func() bool { return len(b.of("cow")) == 3 })
	equal(t, "orbs", len(b.of("experience_orb")), 1)
	calf := b.of("cow")[2]
	m := calf.Logic.(*Mob)
	if !m.Baby() || am.Growth <= 0 || cm.Growth <= 0 || am.Love+cm.Love != 0 {
		t.Errorf("growth %d of the calf, %d and %d of the parents, love %d %d", m.Growth, am.Growth, cm.Growth, am.Love, cm.Love)
	}
	equal(t, "size", calf.Body.Size, entity.Size{Width: 0.45, Height: 0.7})
	equal(t, "shown as a baby", calf.Meta[b.babies[calf.Type]], any(true))
	look, _ := calf.Extra.String("variant")
	equal(t, "look", look, "minecraft:cold")
	items, points := b.things()
	points += p.XP.Total // she may have picked it up already
	if points < 1 || points > 7 || len(items) > 0 {
		t.Errorf("birth left %v and %d points", items, points)
	}
	b.hold(p, "wheat", 1)
	before := m.Growth
	b.Move(p.Entity, Place{Level: b.level, Pos: calf.Body.Pos})
	equal(t, "feeds the calf", b.Interact(p, calf, Touch{}), true)
	if saved := m.Growth - before; saved < 2300 || saved > 2500 {
		t.Errorf("a meal saves %d ticks", saved)
	}
	equal(t, "breeds again at once", b.Breed(a), false)
	m.Growth = -3
	b.pass(5)
	equal(t, "grown up", [2]any{m.Growth, calf.Body.Size}, [2]any{int32(0), entity.Size{Width: 0.9, Height: 1.4}})
	equal(t, "still shown as a baby", calf.Meta[b.babies[calf.Type]], any(false))
}

// TestBlowsEndLove: on the official servers animals of every kind stop looking for a partner when something hurts them, also when that
// does no damage.
func TestBlowsEndLove(t *testing.T) {
	b := newMeadow(t, nil)
	for _, c := range []struct {
		name, damage string
		amount       float32
		immune       bool
		left         int32
	}{
		{"cow", "player_attack", 1, false, 0}, {"cow", "starve", 1, false, 0}, {"cow", "player_attack", 0, false, 0},
		{"pig", "fall", 1, false, 0}, {"sheep", "magic", 1, false, 0}, {"cow", "player_attack", 1, true, 600},
	} {
		e, m := b.put(c.name, 0.5, 64, 0.5)
		m.Love, m.Invulnerable = 600, c.immune
		b.Hurt(e, b.Damage(key.MC(c.damage)), c.amount)
		equal(t, fmt.Sprintf("love of a %s after %v of %s", c.name, c.amount, c.damage), m.Love, c.left)
		b.exit(e, entity.Discarded)
	}
}

func TestBabiesFollow(t *testing.T) {
	b := newMeadow(t, nil)
	mother, _ := b.put("sheep", 6.5, 64, 0.5)
	mother.Logic.(*Mob).Still = true
	lamb, _ := b.put("sheep", 0.5, 64, 0.5)
	b.SetGrowth(lamb, -childhood)
	b.until("the lamb is with its mother", 300, func() bool { return flat(mother, lamb) < 3.2 })
}

func TestBabiesThatGoTheirOwnWay(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for name, want := range map[string]bool{"villager": false, "turtle": false, "cow": true} {
			mother, m := b.put(name, 6.5, 64, 0.5)
			child, young := b.put(name, 0.5, 64, 0.5)
			m.Still = true
			b.SetGrowth(child, -childhood)
			b.pass(100)
			equal(t, name+" follows its mother", young.mind.parent == mother.ID, want)
		}
	})
}

// testLoot gives one stone for every table.
type testLoot struct {
	b    *lab
	seen []key.Key
	last lootView
}

type lootView struct {
	byPlayer, fire, baby bool
	color                any
	size                 any
}

func TestSheep(t *testing.T) {
	tables := &testLoot{}
	b := newMeadow(t, func(e *Env) { e.Loot = tables })
	tables.b = b
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, m := b.put("sheep", 0.5, 64, 0.5)
	x := m.Nature.(*Sheep)
	b.hold(p, "red_dye", 1)
	equal(t, "dyes", b.Interact(p, e, Touch{}), true)
	equal(t, "color", e.Meta[b.known.wool], any(int8(14)))
	equal(t, "dye that is left", p.Inventory.Get(0).Count, 0)
	b.hold(p, "shears", 1)
	equal(t, "shears", b.Interact(p, e, Touch{}), true)
	equal(t, "shears again", b.Interact(p, e, Touch{}), false)
	equal(t, "naked", e.Meta[b.known.wool], any(int8(14|16)))
	equal(t, "table", tables.seen[0], key.Key("minecraft:shearing/sheep"))
	equal(t, "color in the table", tables.last.color, any("red"))
	m.mind.goals = 0
	b.until("the sheep eats grass", 60000, func() bool { return !x.Sheared })
	at := blockAt(e.Body.Pos)
	at.Y--
	if s, _ := b.blocks.Get(at); b.data.BlockOf(s).Key != "minecraft:dirt" {
		t.Errorf("there is %s below the sheep", b.data.BlockOf(s).Key)
	}
	equal(t, "wool", e.Meta[b.known.wool], any(int8(14)))
	b.rules.off["minecraft:mob_griefing"] = true
	b.blocks.Fill(-48, 63, -48, 48, 63, 48, "grass_block")
	x.Sheared = true
	b.until("the sheep eats without harm", 60000, func() bool { return !x.Sheared })
	at = blockAt(e.Body.Pos)
	at.Y--
	if s, _ := b.blocks.Get(at); b.data.BlockOf(s).Key != "minecraft:grass_block" {
		t.Error("the grass is gone although mobs may not change blocks")
	}
}

// The official server plays the sound of the shears for silent sheep, too.
func TestShearsAreHeardOnSilentSheep(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	for _, silent := range []bool{false, true} {
		e, m := b.put("sheep", 0.5, 64, 0.5)
		e.Set(b.known.silent, silent)
		b.hold(p, "shears", 1)
		b.quiet()
		equal(t, "shears", b.Interact(p, e, Touch{}), true)
		equal(t, "shorn", m.Nature.(*Sheep).Sheared, true)
		if list := b.soundsOf("entity.sheep.shear"); len(list) != 1 || list[0].Source != sourcePlayers || list[0].Entity != int32(e.ID) {
			t.Errorf("silent %t: shears sound like %+v", silent, list)
		}
	}
}

// Nobody has watched the official server for other silent mobs.
func TestShearsStayQuietOnOtherSilentMobs(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, _ := b.put("cow", 0.5, 64, 0.5)
	for _, name := range []string{"entity.bogged.shear", "entity.snow_golem.shear", "entity.copper_golem.shear"} {
		for silent, want := range map[bool]int{false: 1, true: 0} {
			e.Set(b.known.silent, silent)
			b.quiet()
			b.clipped(e, &Shears{By: p, Tool: b.stack("shears", 1)}, key.MC(name))
			equal(t, fmt.Sprintf("%s, silent %t", name, silent), len(b.soundsOf(name)), want)
		}
	}
}

// TestHowOftenSheepEat counts how often sheep that stand on fresh grass begin to eat.
func TestHowOftenSheepEat(t *testing.T) {
	b := newMeadow(t, nil)
	eats := grazesOn(5)
	e, m := b.put("sheep", 0.5, 64, 0.5)
	for _, c := range []struct {
		growth      int32
		least, most int // in 200000 ticks, half of which ask
	}{{0, 150, 250}, {-childhood, 3700, 4300}} {
		m.Growth = c.growth
		n := 0
		x := &thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Next}
		for range 100000 {
			if eats.begin(x) {
				n++
			}
		}
		if n < c.least || n > c.most {
			t.Errorf("growth %d: it eats %d times", c.growth, n)
		}
	}
}

// TestSheepStopToEat: they do so on their way, and others see how the grass breaks.
func TestSheepStopToEat(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{})
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "grass_block")
	b.blocks.Fill(-9, 64, -9, 9, 65, 9, "stone")
	b.blocks.Fill(-8, 64, -8, 8, 65, 8, "air")
	b.join("Anna", 4.5, 64, 0.5) // near nobody it would soon stand still for good
	e, m := b.put("sheep", 0.5, 64, 0.5)
	m.Growth = -200000
	walked, stops, n := false, 0, 0
	b.until("a lamb stops to eat", 40000, func() bool {
		if m.mind.chew > 0 && walked {
			stops++
		}
		walked = m.mind.chew <= 0 && len(m.mind.way) > 0 && flatSquare(e.Body.Vel) > 0.001
		return stops > 0
	})
	b.audience.near = nil
	b.until("it bites", 60, func() bool { n = b.undeadHeard("PARTICLES_AND_SOUND_DESTROY_BLOCK"); return n > 0 })
	equal(t, "blocks that break", n, 1)
}

func TestChickens(t *testing.T) {
	tables := &testLoot{}
	b := newMeadow(t, func(e *Env) { e.Loot = tables })
	tables.b = b
	e, m := b.put("chicken", 0.5, 80, 0.5)
	b.pass(150)
	equal(t, "lands unhurt", [2]any{m.Health, e.Body.OnGround}, [2]any{float32(4), true})
	m.Nature.(*Chicken).Egg = 3
	b.pass(5)
	if got, _ := b.things(); got["minecraft:stone"] != 1 {
		t.Errorf("laid %v", got)
	}
	if egg := m.Nature.(*Chicken).Egg; egg < layEvery-5 || egg > 2*layEvery {
		t.Errorf("the next egg comes in %d ticks", egg)
	}
}

func TestMilkNamesAndEggs(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	b.hold(p, "bucket", 2)
	equal(t, "milks", b.Interact(p, e, Touch{}), true)
	equal(t, "buckets", [2]item.Stack{p.Inventory.Get(0), p.Inventory.Get(1)}, [2]item.Stack{b.stack("bucket", 1), b.stack("milk_bucket", 1)})
	tag := b.stack("name_tag", 1)
	p.Inventory.Set(0, tag)
	equal(t, "plain tag", b.Interact(p, e, Touch{}), false)
	tag.Patch = &item.Patch{Set: []item.Value{{Type: b.data.ID(components, "minecraft:custom_name"), Data: "Berta"}}}
	p.Inventory.Set(0, tag)
	equal(t, "names", b.Interact(p, e, Touch{}), true)
	equal(t, "name", *e.Meta[b.known.customName].(*text.Text), text.Plain("Berta"))
	equal(t, "stays", m.Stays, true)
	b.hold(p, "cow_spawn_egg", 1)
	equal(t, "hatches", b.Interact(p, e, Touch{}), true)
	if list := b.of("cow"); len(list) != 2 || !list[1].Logic.(*Mob).Baby() {
		t.Error("no calf next to the cow")
	}
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20, Y: 64, Z: 0.5}})
	b.hold(p, "bucket", 1)
	equal(t, "milks from far away", b.Interact(p, e, Touch{}), false)
}

// TestCreativePlayersGetWhatTheyMilk: one bucket of a kind, but a stew each time, and bowls from no pet.
func TestCreativePlayersGetWhatTheyMilk(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			kind, with, gets string
			baby             bool
			times            int // that it is there after two clicks
		}{
			{"cow", "bucket", "milk_bucket", false, 1}, {"goat", "bucket", "milk_bucket", false, 1}, {"mooshroom", "bucket", "milk_bucket", false, 1},
			{"mooshroom", "bowl", "mushroom_stew", false, 2}, {"axolotl", "tropical_fish_bucket", "water_bucket", false, 1},
			{"axolotl", "tropical_fish_bucket", "water_bucket", true, 1}, {"wolf", "rabbit_stew", "bowl", false, 0},
		} {
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			b.SetMode(p, Creative)
			e, m := b.put(c.kind, 0.5, 64, 0.5)
			if c.baby {
				b.SetGrowth(e, -childhood)
			}
			if x, ok := m.Nature.(*Wolf); ok {
				x.Owner = p.UUID
				b.SetHealth(e, 4)
			}
			b.hold(p, c.with, 3)
			for range 2 {
				b.Interact(p, e, Touch{})
				b.pass(1)
			}
			equal(t, c.kind+": what stays in the hand", p.Inventory.Get(p.Held), b.stack(c.with, 3))
			got := 0
			for i := range allSlots {
				if p.Inventory.Get(i) == b.stack(c.gets, 1) {
					got++
				}
			}
			equal(t, fmt.Sprintf("%s: %s", c.kind, c.gets), got, c.times)
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

func TestDrowningAndSwimming(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-6, 56, -6, 6, 63, 6, "water")
	b.blocks.Fill(-6, 55, -6, 6, 55, 6, "stone")
	cow, m := b.put("cow", 0.5, 60, 0.5)
	zombie, z := b.put("zombie", 3.5, 60, 0.5)
	b.pass(500)
	if top := cow.Body.Pos.Y; !alive(cow) || top < 62.5 || m.Health != 10 {
		t.Errorf("the cow is at %v with %v health", top, m.Health)
	}
	if !alive(zombie) || z.Air != fullAir || zombie.Body.Pos.Y > 58 {
		t.Errorf("the zombie at %v has %d air", zombie.Body.Pos, z.Air)
	}
	b.blocks.Fill(-6, 62, -6, 6, 62, 6, "stone")
	b.blocks.Fill(-6, 56, -6, 6, 61, 6, "water")
	b.Move(cow, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 57, Z: 0.5}})
	b.until("the cow below the ice drowns", 1000, func() bool { return m.Dead() })
}

func TestMobsWithBigLungs(t *testing.T) {
	b := newMeadow(t, nil)
	_, m := b.put("cow", 0.5, 64, 0.5)
	m.Lungs, m.Air = 4*fullAir, 3*fullAir
	b.pass(fullAir)
	equal(t, "air", m.Air, m.Lungs)
}

func TestFallsOfMobs(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("cow", 0.5, 71, 0.5)
	b.until("lands", 100, func() bool { return e.Body.OnGround })
	b.pass(1)
	equal(t, "health after a fall of 7 blocks", m.Health, float32(6))
	e, m = b.put("pig", 8.5, 90, 0.5)
	b.until("dies", 100, func() bool { return m.Dead() })
	b.pass(deathLasts)
	equal(t, "gone", alive(e), false)
}

func TestHarmfulPlacesForMobs(t *testing.T) {
	for name, want := range map[string]string{"cactus": "dies", "fire": "burns", "lava": "burns", "magma_block": "dies", "sweet_berry_bush[age=3]": "nothing"} {
		b := newMeadow(t, nil)
		e, m := b.put("cow", 0.5, 64, 0.5)
		m.Dull = true
		if name == "magma_block" {
			b.blocks.Fill(-2, 63, -2, 2, 63, 2, name)
		} else {
			b.blocks.Put(0, 64, 0, name)
		}
		burned := false
		for range 400 {
			b.pass(1)
			burned = burned || e.Flag(b.known.flags, flagBurning)
		}
		if got := map[bool]string{true: "burns", false: map[bool]string{true: "dies", false: "nothing"}[m.Dead()]}[burned]; got != want {
			t.Errorf("a cow in %s: %s, want %s, health %v", name, got, want, m.Health)
		}
	}
}

// TestBushesHoldTheLiving: berry bushes slow everybody down who lives, but no bees and no foxes.
func TestBushesHoldTheLiving(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.blocks.Put(0, 64, 0, "sweet_berry_bush[age=0]")
		for _, c := range []struct {
			name string
			want [3]float64
		}{{"pig", [3]float64{0.0588, 0.0588, 0.0588}}, {"armor_stand", [3]float64{0.0588, 0.0588, 0.0588}}, {"warden", [3]float64{0.0588, 0.0588, 0.0588}},
			{"fox", [3]float64{0.0784, 0.1552, 0.2305}}} {
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+c.name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64.99, Z: 0.5})))
			if err == nil {
				err = b.Enter(e, b.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			b.pass(1)
			for i, want := range c.want {
				y := e.Body.Pos.Y
				if b.pass(1); math.Abs(y-e.Body.Pos.Y-want) > 1e-4 {
					t.Errorf("%s falls %.4f in tick %d, want %.4f", c.name, y-e.Body.Pos.Y, i, want)
				}
			}
			b.exit(e, entity.Discarded)
		}
		for _, c := range []struct {
			name, more string
			want       geom.Vec3
		}{{"bee", "", geom.Vec3{}}, {"parrot", "", bushGrip}, {"pig", "NoAI", bushGrip}, {"bee", "NoAI", geom.Vec3{}}, {"mannequin", "immovable", bushGrip}} {
			saved := nbt.NewCompound().Put("id", "minecraft:"+c.name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64.2, Z: 0.5}))
			if c.more != "" {
				saved.Put(c.more, int8(1))
			}
			e, err := b.Load(saved)
			if err == nil {
				err = b.Enter(e, b.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			b.pass(1)
			m, ok := e.Logic.(*Mob)
			if !ok {
				m = &e.Logic.(*Mannequin).Mob
			}
			equal(t, "how a bush holds the "+c.name+" "+c.more, m.grip, c.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestNothingMovesTheStill: plugins make shopkeepers and holograms of beings that they take the will from, also in the air.
func TestNothingMovesTheStill(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	for _, y := range []float64{64, 70.5} {
		cow, m := b.put("cow", 0.5, y, 0.5)
		m.Still = true
		b.put("cow", 0.7, y, 0.5)
		b.Hurt(cow, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.shove(cow, p.Entity, 2, ShovedByHit)
		b.pass(100)
		equal(t, "place", cow.Body.Pos, geom.Vec3{X: 0.5, Y: y, Z: 0.5})
		equal(t, "health", m.Health, float32(9))
	}
	cow, m := b.put("cow", 5.5, 64, 5.5)
	m.Still = true
	b.blocks.Put(5, 64, 5, "lava")
	b.pass(200)
	equal(t, "dead in lava", m.Dead() || !alive(cow), true)
}

func TestMobsPushEachOther(t *testing.T) {
	b := newMeadow(t, nil)
	x, m := b.put("cow", 0.5, 64, 0.5)
	y, n := b.put("cow", 0.7, 64, 0.5)
	m.Dull, n.Dull = true, true
	b.pass(60)
	if entity.Overlap(x.Body.Box(), y.Body.Box()) {
		t.Errorf("cows still overlap at %v and %v", x.Body.Pos, y.Body.Pos)
	}
	b.blocks.Fill(9, 64, 9, 11, 65, 11, "stone")
	b.blocks.Fill(10, 64, 10, 10, 65, 10, "air")
	var herd []*Mob
	for range 40 {
		_, m := b.put("cow", 10.5, 64, 10.5)
		m.Dull = true
		herd = append(herd, m)
	}
	b.rules.cramming = 24
	b.pass(400)
	left := 0
	for _, m := range herd {
		if !m.Dead() {
			left++
		}
	}
	if left > 25 || left < 20 {
		t.Errorf("%d of 40 cows survive in one hole", left)
	}
}

func TestSavedMobs(t *testing.T) {
	b := newMeadow(t, nil)
	common := func(name string) *nbt.Compound {
		return nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})).Put("UUID", []int32{1, 2, 3, 4}).Put("Health", float32(3)).
			PutBool("PersistenceRequired", true).Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound()))
	}
	for _, saved := range []*nbt.Compound{
		common("cow").Put("Age", int32(-500)).Put("variant", "minecraft:warm").Put("ForcedAge", int32(3)),
		common("sheep").Put("Color", int8(5)).PutBool("Sheared", true).Put("InLove", int32(40)),
		common("chicken").Put("EggLayTime", int32(77)).PutBool("IsChickenJockey", true),
		common("creeper").PutBool("powered", true).Put("Fuse", int16(20)).Put("ExplosionRadius", int8(6)).PutBool("ignited", true),
		common("slime").Put("Size", int32(3)).PutBool("wasOnGround", true),
		common("enderman").Put("carriedBlockState", "minecraft:grass_block"),
		common("zombie").PutBool("IsBaby", true).PutBool("NoAI", true).Put("equipment", nbt.NewCompound().Put("mainhand", nbt.NewCompound().Put("id", "minecraft:iron_sword").Put("count", int32(1)))),
		common("villager").Put("VillagerData", nbt.NewCompound().Put("type", "minecraft:desert").Put("profession", "minecraft:farmer").Put("level", int32(2))).Put("Xp", int32(12)).
			Put("Offers", nbt.NewCompound().Put("Recipes", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("buy", nbt.NewCompound().Put("id", "minecraft:wheat").Put("count", int32(20))).
				Put("sell", nbt.NewCompound().Put("id", "minecraft:emerald").Put("count", int32(1))).Put("uses", int32(3)).Put("maxUses", int32(16)).PutBool("rewardExp", true).
				Put("xp", int32(2)).Put("priceMultiplier", float32(0.05)).Put("specialPrice", int32(0)).Put("demand", int32(1))))),
	} {
		name, _ := saved.String("id")
		e, err := b.Load(saved.Clone())
		if err != nil {
			t.Fatal(err)
		}
		again := b.Save(e)
		for k, v := range saved.All() {
			if got, ok := again.Get(k); !ok || !nbt.Equal(got, v) {
				t.Errorf("%s: %s is %v, want %v", name, k, got, v)
			}
		}
		second, err := b.Load(again)
		if err != nil {
			t.Fatal(err)
		}
		if third := b.Save(second); !nbt.Equal(third, again) {
			t.Errorf("%s changes when it is saved twice:\n%s\n%s", name, nbt.Format(again), nbt.Format(third))
		}
	}
}

func TestPassengersWithoutAPlace(t *testing.T) {
	b := newMeadow(t, nil)
	below, err := b.Load(nbt.NewCompound().Put("id", "minecraft:chicken").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).
		Put("Passengers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:zombie"))))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := b.Introduce(below, b.level, Summoned); !ok || err != nil {
		t.Fatal(ok, err)
	}
	equal(t, "riders", len(below.Riders), 1)
}

func TestPassengers(t *testing.T) {
	b := newMeadow(t, nil)
	at := doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})
	rider := nbt.NewCompound().Put("id", "minecraft:zombie").Put("Pos", at).Put("UUID", []int32{5, 6, 7, 8})
	saved := nbt.NewCompound().Put("id", "minecraft:chicken").Put("Pos", at).Put("UUID", []int32{1, 2, 3, 4}).Put("Passengers", nbt.NewList(nbt.CompoundKind, rider))
	e, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	zombies := b.of("zombie")
	if len(zombies) != 1 || zombies[0].Vehicle != e.ID || len(e.Riders) != 1 {
		t.Fatalf("riders %v, zombies %d", e.Riders, len(zombies))
	}
	b.pass(50)
	z := zombies[0]
	if flat(z, e) > 0.5 || z.Body.Pos.Y-e.Body.Pos.Y < 0.3 {
		t.Errorf("the zombie is at %v, its chicken at %v", z.Body.Pos, e.Body.Pos)
	}
	list := b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))
	if len(list) != 1 {
		t.Fatalf("%d entities are saved for a chicken with a rider", len(list))
	}
	if inner, _ := list[0].List("Passengers"); inner.Len() != 1 {
		t.Errorf("saved without its rider: %s", nbt.Format(list[0]))
	}
	b.Kill(e)
	b.pass(deathLasts + 1)
	equal(t, "rides on nothing", z.Vehicle, entity.ID(0))
	b.pass(10)
	equal(t, "stands on the ground", z.Body.OnGround, true)
}

func TestLooks(t *testing.T) {
	b := newMeadow(t, nil)
	e, _ := b.put("creeper", 0.5, 64, 0.5)
	x := e.Logic.(*Mob).Nature.(*Creeper)
	x.Charge = true
	x.show(b.Entities, e)
	equal(t, "charged", e.Meta[b.known.charged], any(true))
	c, _ := last[*out.EntityStatus](b.audience.watchers)
	if c != nil {
		t.Errorf("unexpected %v", c)
	}
}

// sunlight makes the test world know its light: full light of the sky everywhere.
func (b *lab) sunlight() { b.blocks.Sunlight() }

func TestVillagersAreCalledByTheirProfession(t *testing.T) {
	b := newLab(t, nil)
	for job, want := range map[string]string{"minecraft:farmer": "entity.minecraft.villager.farmer"} {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:villager").Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})).Put("VillagerData", nbt.NewCompound().Put("profession", job)))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []text.Text{b.NameOf(e), b.TypeName(e)} {
			if said, _ := name.Value.(*nbt.Compound).String("translate"); said != want {
				t.Errorf("%q is called %q", job, said)
			}
		}
	}
}

// TestHeadsTurnUpAtOnce but not farther than 40 degrees.
func TestHeadsTurnUpAtOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, m := b.put("cow", 0.5, 64, 0.5)
		for _, c := range []struct{ up, want float64 }{{8, -40}, {-8, 40}, {0.2, -11.3}} {
			th := b.shoreThought(e)
			th.lookAt(geom.Vec3{X: 0.5, Y: 64 + float64(m.eyes) + c.up, Z: 1.5}, headTurn)
			th.turnHead()
			near(t, fmt.Sprint("looks at something above it by blocks: ", c.up), math.Round(float64(th.b.Rot.Pitch)*10)/10, c.want)
		}
	})
}

// TestFirstCalls: a being may call soon after its birth, also one without a will of its own.
func TestFirstCalls(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		soon, n := 0, 400
		for i := range n {
			_, m := b.put("cow", float64(i%20)-9.5, 64, float64(i/20)-9.5)
			m.Still = i%2 == 0
		}
		b.audience.near = nil
		b.pass(60)
		for _, m := range b.audience.near {
			if x, ok := m.(*out.Sound); ok && x.Name == "minecraft:entity.cow.ambient" {
				soon++
			}
		}
		// 1 - (1 - 1/1000)(1 - 2/1000)... for 60 ticks is 0.84
		if soon < n*7/10 {
			t.Errorf("%d of %d call in their first 60 ticks", soon, n)
		}
	})
}

// TestTheDyingPushOthers: each tick whoever touches one gets the push of a single one of a pair, and the dying mob none by itself.
func TestTheDyingPushOthers(t *testing.T) {
	b := newMeadow(t, nil)
	x, _ := b.put("cow", 0.5, 64, 0.5)
	y, n := b.put("cow", 0.8, 64, 0.5)
	n.Still = true
	b.Hurt(x, b.Damage("minecraft:generic_kill"), 1000)
	edit(x, func(b *entity.Body) { b.Vel = geom.Vec3{} })
	b.pass(1)
	near(t, "the push", y.Body.Vel.X, 0.3/math.Sqrt(0.3)*shove)
	near(t, "the dying one", x.Body.Vel.X, 0)
	b.exit(y, entity.Discarded)
	cart := b.launch("minecart", 0.2, 64, 0.5)
	b.pass(2)
	if cart.Body.Pos.X >= 0.2 || cart.Vehicle != 0 || len(cart.Riders) != 0 {
		t.Errorf("the cart is at %v with %d riders", cart.Body.Pos, len(cart.Riders))
	}
}
