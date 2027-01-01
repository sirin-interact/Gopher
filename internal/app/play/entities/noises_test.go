package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// listeningGround hears everything, or nothing.
type listeningGround struct {
	struckGround
	deaf  bool
	takes bool
	heard []noise.Event
	died  []int32
}

func (g *listeningGround) Noise(_ *tick.Level, what noise.Event, _ geom.Vec3, _ *entity.Entity, _ registry.State) {
	g.heard = append(g.heard, what)
}
func (g *listeningGround) Listens(*tick.Level) bool { return !g.deaf }
func (g *listeningGround) Within(_ *tick.Level, f func(geom.ChunkPos)) bool {
	f(geom.ChunkPos{})
	return false
}
func (g *listeningGround) Dies(_ *tick.Level, _ geom.Vec3, points int32) bool {
	g.died = append(g.died, points)
	return g.takes
}

func TestBeingsMakeNoise(t *testing.T) {
	b := newMeadow(t, nil)
	ground := &listeningGround{}
	b.SetFeeling(ground)
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	b.pass(2)
	walk := func(blocks float64) {
		for range int(blocks / 0.25) {
			edit(p.Entity, func(b *entity.Body) { b.Pos.X += 0.25 })
			b.pass(1)
		}
	}
	ground.heard = nil
	walk(10)
	if n := len(ground.heard); n < 5 || n > 7 || slices.ContainsFunc(ground.heard, func(e noise.Event) bool { return e != noise.Step }) {
		t.Errorf("10 blocks make the noises %v", ground.heard)
	}
	ground.heard, ground.deaf = nil, true
	edit(p.Entity, func(b *entity.Body) { b.Pos.X = 2.5 })
	if walk(10); len(ground.heard) != 0 {
		t.Error("it makes noises that nobody hears")
	}
	ground.deaf = false
	edit(p.Entity, func(b *entity.Body) { b.Pos.X = 2.5 })
	b.pass(2)
	ground.heard = nil
	edit(p.Entity, func(b *entity.Body) { b.OnGround, b.Pos.Y = false, 65 })
	b.pass(1)
	edit(p.Entity, func(b *entity.Body) { b.Pos.Y = 64.2 })
	b.pass(1)
	edit(p.Entity, func(b *entity.Body) { b.OnGround, b.Pos.Y = true, 64 })
	if b.pass(1); !slices.Contains(ground.heard, noise.HitGround) {
		t.Errorf("a fall makes the noises %v", ground.heard)
	}
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, Summoned)
	ground.heard = nil
	b.Hurt(cow, Source{Type: b.Damage(anything).Type}, 1)
	if !slices.Equal(ground.heard, []noise.Event{noise.Hurt}) {
		t.Errorf("a hit makes the noises %v", ground.heard)
	}
	ground.takes = true
	b.Hurt(cow, Source{Type: b.Damage(anything).Type, By: p.Entity}, 1000)
	if ground.heard[len(ground.heard)-1] != noise.Die || len(ground.died) != 1 || ground.died[0] < 1 {
		t.Errorf("it dies with the noises %v and the experience %v", ground.heard, ground.died)
	}
	if len(b.byClass("ExperienceOrb")) != 0 {
		t.Error("the experience is there twice")
	}
}

func TestHandsMakeNoise(t *testing.T) {
	b := newMeadow(t, nil)
	ground := &listeningGround{}
	b.SetFeeling(ground)
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	b.pass(2)
	makes := func(what string, want []noise.Event, f func()) {
		t.Helper()
		ground.heard = nil
		if f(); !slices.Equal(ground.heard, want) {
			t.Errorf("%s makes the noises %v, want %v", what, ground.heard, want)
		}
	}
	b.hold(p, "bread", 2)
	makes("bread with a full stomach", nil, func() { b.UseItem(p, false) })
	p.Food.Level = 10
	makes("a meal", []noise.Event{noise.UseStart, noise.UseFinish, noise.Eat}, func() {
		b.UseItem(p, false)
		b.pass(33)
	})
	makes("an interrupted meal", []noise.Event{noise.UseStart, noise.UseFinish}, func() {
		b.UseItem(p, false)
		b.Release(p)
	})
	p.Inventory.Set(p.Held, b.potion("potion", "swiftness"))
	makes("a drink", []noise.Event{noise.UseStart, noise.UseFinish, noise.Drink}, func() {
		b.UseItem(p, false)
		b.pass(33)
	})
	b.hold(p, "iron_chestplate", 1)
	makes("another item in the hand", nil, func() { b.pass(2) })
	makes("armor", []noise.Event{noise.Equip}, func() {
		b.UseItem(p, false)
		b.pass(2)
	})
	makes("armor that is taken off", []noise.Event{noise.Unequip}, func() {
		p.Inventory.Set(inventorySlots[Chest], item.Stack{})
		b.pass(2)
	})
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 3.5, Y: 64, Z: 2.5}, Summoned)
	b.hold(p, "bucket", 1)
	makes("milking", []noise.Event{noise.Interact}, func() { b.Interact(p, cow, Touch{}) })
	b.hold(p, "shield", 1)
	makes("a shield on a cow", nil, func() { b.Interact(p, cow, Touch{}) })
}

func TestShriekersCountTheirWarnings(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			at := geom.BlockPos{X: 0, Y: 64, Z: 0}
			anna, _ := b.join("Anna", 2.5, 64, 2.5)
			bert, _ := b.join("Bert", 8.5, 64, 2.5)
			far, _ := b.join("Carl", 30.5, 64, 2.5)
			if level, ok := b.Warn(b.level, at, anna.Entity); !ok || level != 1 {
				t.Fatalf("the first warning is %d, %v", level, ok)
			}
			if _, ok := b.Warn(b.level, at, bert.Entity); ok {
				t.Error("it warns twice at once")
			}
			for want := int32(2); want <= 5; want++ {
				b.pass(dreadPause)
				if level, ok := b.Warn(b.level, at, bert.Entity); !ok || level != min(want, mostDread) {
					t.Errorf("the next warning is %d, %v, want %d", level, ok, want)
				}
			}
			if anna.dread.level != mostDread || far.dread.level != 0 {
				t.Errorf("Anna was warned %d times, Carl %d times", anna.dread.level, far.dread.level)
			}
			saved := b.SavePlayer(anna)
			if c, _ := saved.Compound(savedDread); number(c, "warning_level", 0) != mostDread {
				t.Errorf("it saves %s", nbt.Format(saved))
			}
			b.Darken(b.level, at, mostDread)
			if anna.Effect(b.data.ID(effectTypes, darkness)) == 0 {
				t.Error("it does not get dark")
			}
			if raised := b.byClass("Warden"); len(raised) != 1 || raised[0].Body.Pose != b.Types.Pose("emerging") {
				t.Errorf("%d wardens come out of the ground", len(raised))
			}
		})
	}
}

// TestShriekersAndOtherWardens has one that keeps others away.
func TestShriekersAndOtherWardens(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		at := geom.BlockPos{X: 0, Y: 64, Z: 0}
		anna, _ := b.join("Anna", 2.5, 64, 2.5)
		for _, c := range []struct {
			far  float64
			ends bool
		}{{26, true}, {24, false}} {
			e, _, _ := b.warden(c.far+0.5, 0.5)
			anna.dread = dread{}
			_, ok := b.Warn(b.level, at, anna.Entity)
			equal(t, fmt.Sprint("warns with a warden ", c.far, " blocks away"), ok, c.ends)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWardensComeUp(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		at := geom.BlockPos{X: 0, Y: 64, Z: 0}
		b.blocks.Fill(-7, 58, -7, 7, 62, 7, "air")
		for _, c := range []struct {
			what, in, above string
			comes           bool
			calls           float32
		}{{"dry ground", "air", "air", true, 1}, {"water", "water", "water", false, wardenTries}, {"a plate below water", "stone_pressure_plate", "water", true, 1}} {
			b.blocks.Fill(-7, 64, -7, 7, 64, 7, c.in)
			b.blocks.Fill(-7, 65, -7, 7, 65, 7, c.above)
			b.audience.near = nil
			b.Darken(b.level, at, mostDread)
			up := b.of("warden")
			equal(t, "comes up from "+c.what, len(up), map[bool]int{true: 1}[c.comes])
			n, volume := b.deepHeard("entity.warden.agitated")
			equal(t, "is heard from "+c.what, [2]float32{float32(n), volume}, [2]float32{c.calls, 5})
			for _, e := range up {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestMobsMakeNoise(t *testing.T) {
	act, shear := []noise.Event{noise.Action}, []noise.Event{noise.Shear}
	everyVersion(t, func(t *testing.T, b *lab) {
		ground := &listeningGround{}
		b.SetFeeling(ground)
		p, _ := b.join("Anna", 8.5, 64, 8.5)
		cuts := func(e *entity.Entity, _ *Mob) { b.Shear(e, &Shears{Tool: b.stack("shears", 1)}) }
		for _, c := range []struct {
			what, mob string
			does      func(e *entity.Entity, m *Mob)
			want      []noise.Event
		}{
			{"is shorn", "sheep", cuts, shear},
			{"is shorn", "mooshroom", cuts, shear},
			{"is shorn", "bogged", cuts, shear},
			{"is cut loose", "cow", func(e *entity.Entity, _ *Mob) {
				if b.Lead(e, p.Entity) {
					ground.heard = nil
					b.snip(b.rooms[0], e, nil, false)
				}
			}, shear},
			{"rolls up", "armadillo", func(e *entity.Entity, m *Mob) { armadilloTurns(b.Entities, e, m, &deed{n: float32(armadilloRolling)}) }, act},
			{"is rolled up", "armadillo", func(e *entity.Entity, m *Mob) { armadilloTurns(b.Entities, e, m, &deed{n: float32(armadilloScared)}) }, nil},
			{"unrolls", "armadillo", func(e *entity.Entity, m *Mob) {
				armadilloTurns(b.Entities, e, m, &deed{n: float32(armadilloUnrolling)})
			}, act},
			{"freezes", "creaking", func(e *entity.Entity, m *Mob) { creakingStiffens(b.Entities, e, m, &deed{n: 1}) }, act},
			{"moves again", "creaking", func(e *entity.Entity, m *Mob) { creakingStiffens(b.Entities, e, m, &deed{}) }, act},
			{"shrugs", "creaking", func(e *entity.Entity, m *Mob) {
				m.Nature.(*Creaking).Home = &geom.BlockPos{Y: 63}
				b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
			}, act},
			{"digs", "sniffer", func(e *entity.Entity, m *Mob) { snifferTurns(b.Entities, e, m, &deed{n: float32(snifferDigs)}) }, act},
			{"sniffs", "sniffer", func(e *entity.Entity, m *Mob) { snifferTurns(b.Entities, e, m, &deed{n: float32(snifferSniffs)}) }, nil},
			{"picks berries", "fox", func(e *entity.Entity, m *Mob) {
				b.blocks.Put(6, 64, 6, "sweet_berry_bush[age=3]")
				foxHarvests(b.Entities, e, m, &deed{at: geom.Vec3{X: 6.5, Y: 64, Z: 6.5}})
				b.blocks.Put(6, 64, 6, "air")
			}, []noise.Event{noise.BlockChange, noise.Action}},
			{"comes out of a heart", "creaking", func(*entity.Entity, *Mob) { b.CreakingAt(b.level, geom.BlockPos{Y: 64}) }, []noise.Event{noise.Place}},
			{"takes something", "fox", func(e *entity.Entity, m *Mob) { b.foxHolds(e, m, b.stack("beef", 1)) }, act},
			{"swallows", "panda", func(e *entity.Entity, m *Mob) {
				m.Gear[MainHand] = b.stack("bamboo", 1)
				pandaSwallows(b.Entities, e, m, nil)
			}, []noise.Event{noise.Eat}},
			{"eats grass", "sheep", func(e *entity.Entity, m *Mob) { bites(b.Entities, e, m, nil) }, []noise.Event{noise.Eat}},
			{"drinks", "witch", func(e *entity.Entity, m *Mob) { witchDrinks(b.Entities, e, m, &deed{name: "minecraft:healing"}) }, act},
			{"calls vexes", "evoker", func(e *entity.Entity, _ *Mob) { evokerCallsVexes(b.Entities, e, nil, nil) }, []noise.Event{noise.Place}},
			{"calls fangs", "evoker", func(e *entity.Entity, _ *Mob) { evokerPlantsFangs(b.Entities, e, nil, p.Entity) }, []noise.Event{noise.Place}},
			{"gives its item away", "copper_golem", func(e *entity.Entity, m *Mob) {
				m.Gear[MainHand] = b.stack("stone", 1)
				b.offers(p, e, "", 0, false)
			}, []noise.Event{noise.Action, noise.Interact}},
			{"gets an item", "allay", func(e *entity.Entity, _ *Mob) { b.offers(p, e, "stone", 1, false) }, []noise.Event{noise.Action, noise.Interact}},
			{"gives its item back", "allay", func(e *entity.Entity, m *Mob) {
				m.Gear[MainHand] = b.stack("stone", 1)
				b.offers(p, e, "", 0, false)
			}, []noise.Event{noise.Action, noise.Interact}},
			{"flies", "bat", func(*entity.Entity, *Mob) { b.pass(2 * glideEvery) }, []noise.Event{noise.Flap}},
			{"falls", "chicken", func(e *entity.Entity, m *Mob) {
				m.Still = false
				edit(e, func(b *entity.Body) { b.Pos.Y += 5 })
				beats := []int{}
				for i := range 32 {
					ground.heard = nil
					if b.pass(1); len(ground.heard) > 0 {
						beats = append(beats, i)
					}
				}
				if len(beats) < 2 || beats[0] < 17 || beats[0] > 19 || beats[1]-beats[0] != 8 {
					t.Errorf("wings are heard in the ticks %v", beats)
				}
			}, nil},
			{"hangs", "bat", func(e *entity.Entity, m *Mob) {
				b.place(7, 71, 6, 7, 71, 6, "stone")
				m.Nature.(*Bat).Hangs = true
				b.pass(2 * glideEvery)
			}, nil},
		} {
			if !b.has(key.MC(c.mob)) {
				continue
			}
			y := 64.0
			if c.mob == "bat" {
				y = 70
			}
			e, m := b.put(c.mob, 7.5, y, 6.5)
			ground.heard = nil
			c.does(e, m)
			if heard := slices.Compact(ground.heard); !slices.Equal(heard, c.want) {
				t.Errorf("a %s that %s makes the noises %v, want %v", c.mob, c.what, heard, c.want)
			}
			for _, e := range slices.Collect(b.rooms[0].ents.All()) {
				if e != p.Entity {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// noisyChests also takes down what sculk hears.
type noisyChests struct {
	*testChests
	heard []noise.Event
}

func (g *noisyChests) Noise(_ *tick.Level, what noise.Event, _ geom.Vec3, _ *entity.Entity, _ registry.State) {
	g.heard = append(g.heard, what)
}
func (*noisyChests) Listens(*tick.Level) bool                           { return true }
func (*noisyChests) Within(*tick.Level, func(geom.ChunkPos)) (all bool) { return false }

func TestCopperGolemsAreHeard(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		ground := &noisyChests{testChests: b.testChests()}
		b.SetFeeling(ground)
		b.chest(ground.testChests, "copper_chest", 5, 64, 0, b.stack("cobblestone", 5))
		to := b.chest(ground.testChests, "chest", -6, 64, 0)
		b.put("copper_golem", 0.5, 64, 0.5)
		b.until("it has carried everything", 4000, func() bool { return ground.count(to) == 5 })
		equal(t, "noises", slices.Equal(ground.heard, []noise.Event{noise.Action, noise.Action}), true)
	})
}
