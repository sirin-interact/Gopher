package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// drowsyLab is a lab where everything rests that is farther than 32 blocks from a player.
func drowsyLab(t *testing.T, version string) *lab {
	b := newPackLab(t, version, &testSky{darkness: night})
	set := b.rooms[0].set
	for h := range set.Dozes {
		set.Dozes[h] = Doze{Beyond: 32}
	}
	set.Tireless, set.Fearful = true, true
	b.rooms[0].settle(b.Entities, set)
	return b
}

// rests reports whether a being has done nothing in the last ticks.
func (b *lab) rests(m *Mob) bool { return m.awake+2 < b.clock }

func TestEveryKindRests(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := drowsyLab(t, version)
			b.rules.difficulty = normal
			p, _ := b.join("Anna", -100.5, 64, 0.5)
			away, z := p.Body.Pos, &zoo{lab: b}
			for _, kind := range z.minds() {
				if z.swimmer(kind) {
					continue
				}
				e := b.Spawn(b.level, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
				m := e.Logic.(*Mob)
				m.Stays = true
				b.SetGrowth(e, 0)
				b.pass(3 * perSecond)
				equal(t, z.name(kind)+" rests", alive(e) && b.rests(m), true)
				b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
				b.pass(3)
				equal(t, z.name(kind)+" rests near a player", b.rests(m), false)
				b.Move(p.Entity, Place{Level: b.level, Pos: away})
				b.visitorsLeave() // with a rider, if there is one
			}
		})
	}
}

// TestWhatGoesOnWhileOthersRest counts on after the players have left.
func TestWhatGoesOnWhileOthersRest(t *testing.T) {
	b := drowsyLab(t, "26.4.1")
	b.join("Anna", -100.5, 64, 0.5)
	cube, m, _ := b.sulfur("tnt", 0.5, 64, 0.5)
	m.Nature.(*SulfurCube).Fuse = 30
	vex, m := b.put("vex", 10.5, 64, 0.5)
	m.Nature.(*Vex).Life = 30
	trader, m := b.put("wandering_trader", 20.5, 64, 0.5)
	m.Nature.(*Trader).Leaves = 30
	warden, _ := b.put("warden", 30.5, 64, 0.5)
	cod, _ := b.put("cod", 40.5, 64, 0.5)
	b.pass(40)
	equal(t, "cube and trader are gone", alive(cube) || alive(trader), false)
	b.until("the vex starves", 400, func() bool { return !alive(vex) || LivingOf(vex).Dead() })
	b.until("the cod dries out", 1200, func() bool { return !alive(cod) || LivingOf(cod).Dead() })
	b.until("the warden digs itself in", wardenCalm+wardenDigging, func() bool { return !alive(warden) })
}

// TestCubesCatchTheirBreathAlone has a cube that nobody is near to, and that is short of air.
func TestCubesCatchTheirBreathAlone(t *testing.T) {
	b := drowsyLab(t, "26.4.1")
	b.join("Anna", -100.5, 64, 0.5)
	_, m, _ := b.sulfur("stone", 0.5, 64, 0.5)
	b.pass(3 * perSecond)
	equal(t, "rests", b.rests(m), true)
	m.Air = 20
	b.pass(100)
	equal(t, "air", m.Air, int32(fullAir))
}

func TestRestingVillagersRun(t *testing.T) {
	for _, version := range versions {
		b := drowsyLab(t, version)
		b.join("Anna", 0.5, 64, 0.5)
		names := []string{"zombie"}
		for _, x := range villagerScares {
			names = append(names, strings.ToLower(x.class))
		}
		for _, name := range names {
			var all []*entity.Entity
			for range 5 {
				e, m := b.put("villager", 45.5, 64, 0.5)
				m.Stays = true
				all = append(all, e)
			}
			b.pass(3 * perSecond)
			equal(t, "a villager rests", b.rests(all[0].Logic.(*Mob)), true)
			o, m := b.put(name, 45.5, 64, 5.5)
			m.Stays, m.Still = true, true
			ran := map[*entity.Entity]int{} // ticks
			for range 200 {
				b.pass(1)
				for _, e := range all {
					if math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.15 {
						ran[e]++
					}
				}
			}
			for _, e := range all {
				equal(t, version+": runs from a "+name, ran[e] > 5, true)
				b.exit(e, entity.Discarded)
			}
			b.exit(o, entity.Discarded)
		}
	}
}

func TestRestingPetsMissTheirOwner(t *testing.T) {
	for _, version := range versions {
		b := drowsyLab(t, version)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"wolf", "cat", "parrot"} {
			for _, sits := range []bool{true, false} {
				e, m := b.put(name, 45.5, 64, 0.5)
				b.befriend(e, m, p)
				m.Nature.(pet).pet().Sits = sits
				m.Nature.show(b.Entities, e)
				b.pass(3 * perSecond)
				equal(t, fmt.Sprintf("%s: a %s comes, sits %v", version, name, sits), between(e.Body.Pos, p.Body.Pos) < 100, !sits)
				b.exit(e, entity.Discarded)
			}
		}
		e, _, _ := b.skyHelper(p, "stone")
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 45.5, Y: 64, Z: 0.5}})
		b.until(version+": an allay comes", 300, func() bool { return between(e.Body.Pos, p.Body.Pos) <= allayFar*allayFar })
	}
}

func TestLlamasLeaveWithTheirTrader(t *testing.T) {
	for _, version := range versions {
		b := drowsyLab(t, version)
		b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			trader, llama, want int32 // ticks that they stay, and after which the llama is gone
		}{{100, traderLlamaFor, 101}, {0, 200, 200}} {
			trader, m := b.put("wandering_trader", 45.5, 64, 0.5)
			m.Nature.(*Trader).Leaves = c.trader
			llama, m := b.put("trader_llama", 46.5, 64, 0.5)
			x := m.Nature.(*TraderLlama)
			x.belongsTo(trader.UUID)
			x.Leaves = c.llama
			b.Lead(llama, trader)
			n := b.until("the llama is gone", 400, func() bool { return !alive(llama) })
			if int32(n) > c.want+2 || int32(n) < c.want-2 {
				t.Errorf("%s: the llama of a trader that stays for %d ticks leaves after %d", version, c.trader, n)
			}
			b.pass(2)
			equal(t, "the trader is there", alive(trader), c.trader == 0)
			if alive(trader) {
				b.exit(trader, entity.Discarded)
			}
		}
	}
}

func TestRestingCatsAndOcelots(t *testing.T) {
	for _, version := range versions {
		b := drowsyLab(t, version)
		b.join("Anna", 0.5, 64, 0.5)
		stray, m := b.put("cat", 45.5, 64, 0.5)
		stray.Age, m.mind.idle = petStrayAge, boredAfter
		_, m = b.put("ocelot", 45.5, 64, 8.5)
		m.Nature.(*Ocelot).young = ocelotFamily
		b.pass(3)
		equal(t, version+": ocelots", len(b.of("ocelot")), 1+ocelotFamily)
		b.until(version+": a stray goes away", 8000, func() bool { return !alive(stray) })
		for _, e := range b.of("ocelot") {
			b.exit(e, entity.Discarded)
		}
		const many, most = 40, 15 // 5 are to be expected
		for range many {
			e, m := b.put("ocelot", 45.5, 64, 0.5)
			e.Age, m.mind.idle = petStrayAge, boredAfter
		}
		b.pass(1600)
		if n := len(b.of("ocelot")); n > most {
			t.Errorf("%s: %d of %d ocelots are left", version, n, many)
		}
	}
}

// TestFishRest puts everybody that never leaves the water into a pond far away from a player.
func TestFishRest(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			z := &zoo{lab: drowsyLab(t, version)}
			z.rules.difficulty = normal
			z.blocks.Fill(-41, 49, -41, -23, 63, -23, "stone")
			z.blocks.Fill(-40, 50, -40, -24, 63, -24, "water")
			p, _ := z.join("Anna", 40.5, 64, 40.5)
			away, rested := p.Body.Pos, 0
			for _, kind := range z.minds() {
				if z.kinds[kind].roams != swims {
					continue
				}
				e := z.Spawn(z.level, kind, pondAt, Summoned)
				m, name := e.Logic.(*Mob), z.name(kind)
				m.Stays = true
				z.SetGrowth(e, 0)
				z.pass(5 * perSecond)
				rests := z.herds[kind] == Water && name != "tadpole"
				equal(t, name+" rests", z.rests(m) && m.rest.now, rests)
				if rests {
					rested++
					was := e.Body.Pos
					z.pass(5 * perSecond)
					equal(t, name+" stays where it is", e.Body.Pos, was)
					z.SetVelocity(e, geom.Vec3{X: 0.4})
					z.pass(5)
					equal(t, name+" can be pushed", e.Body.Pos.X > was.X+0.4, true)
					z.pass(5 * perSecond)
					equal(t, name+" rests again", z.rests(m), true)
					z.Move(p.Entity, Place{Level: z.level, Pos: geom.Vec3{X: -20.5, Y: 64, Z: -20.5}})
					was = e.Body.Pos
					z.until(name+" swims around a player", 60*perSecond, func() bool { return between(e.Body.Pos, was) > 1 })
					z.Move(p.Entity, Place{Level: z.level, Pos: away})
					z.pass(5 * perSecond)
					z.blocks.Fill(-40, 50, -40, -24, 63, -24, "air")
					z.until(name+" falls when its pond is gone", 2*perSecond, func() bool { return e.Body.Vel.Y < -0.1 })
					z.blocks.Fill(-40, 50, -40, -24, 63, -24, "water")
				}
				z.exit(e, entity.Discarded)
			}
			equal(t, "some rest", rested > 5, true)
		})
	}
}

// TestFliersRest lets those that fly rest high in the air. Some of them come down first.
func TestFliersRest(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := drowsyLab(t, version)
			b.rules.difficulty = normal
			p, _ := b.join("Anna", 60.5, 64, 0.5)
			away, z := p.Body.Pos, &zoo{lab: b}
			for _, kind := range z.minds() {
				if b.kinds[kind].roams < flies {
					continue
				}
				e := b.Spawn(b.level, kind, geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, Summoned)
				m, name := e.Logic.(*Mob), z.name(kind)
				m.Stays = true
				b.SetGrowth(e, 0)
				b.pass(20 * perSecond)
				equal(t, name+" rests", b.rests(m) && m.rest.now, true)
				was := e.Body.Pos
				b.pass(5 * perSecond)
				equal(t, name+" stays where it is", e.Body.Pos, was)
				b.SetVelocity(e, geom.Vec3{X: 0.4})
				b.pass(5)
				equal(t, name+" can be pushed", e.Body.Pos.X > was.X+0.2, true)
				b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 10.5, Y: 64, Z: 0.5}})
				was = e.Body.Pos
				b.until(name+" flies around a player", 60*perSecond, func() bool { return between(e.Body.Pos, was) > 1 })
				b.Move(p.Entity, Place{Level: b.level, Pos: away})
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// TestMonstersInDimLight: from a light of 12 on, time without players counts three times as much.
func TestMonstersInDimLight(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 60.5, 64, 0.5)
	b.env.Sky = &testSky{darkness: night}
	for light, want := range map[uint8]int32{11: 40, 12: 120} {
		b.gunnerLamps(light)
		b.level.Blocks.Column(geom.ChunkPos{}).LightValid = true
		e, m := b.put("zombie", 0.5, 64, 0.5)
		m.Still = true
		b.pass(40)
		equal(t, "ticks that count in 40", m.mind.idle, want)
		b.exit(e, entity.Discarded)
	}
}

func TestRestingMobsHearAndTake(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := drowsyLab(t, version)
			b.join("Anna", -100.5, 64, 0.5)
			for _, kind := range []string{"zombie", "skeleton", "cow"} {
				e, m := b.put(kind, 0.5, 64, 0.5)
				m.Stays = true
				e.Extra.PutBool(mayGather, true)
				b.pass(3 * perSecond)
				equal(t, kind+" rests", b.rests(m), true)
				b.drop("iron_helmet", 1, 0.5, 64, 0.5)
				b.pass(2)
				equal(t, kind+": what it wears", b.data.Items[m.Gear[Head].Item].Key, key.Key("minecraft:iron_helmet"))
				equal(t, kind+" still rests", b.rests(m), true)
				b.exit(e, entity.Discarded)
			}
			e, m := b.put("allay", 0.5, 64, 0.5)
			b.pass(3 * perSecond)
			equal(t, "the allay rests", b.rests(m), true)
			b.blocks.Put(8, 64, 0, "note_block")
			b.HearNote(b.level, geom.BlockPos{X: 8, Y: 64})
			b.until("the note arrives", 20, func() bool { return m.Nature.(*Allay).Heeds > 0 })
			b.blocks.Put(8, 64, 0, "air")
			b.until("it forgets the block", 40, func() bool { return m.Nature.(*Allay).Heeds == 0 })
			b.exit(e, entity.Discarded)
		})
	}
}

// TestWithersTake has beings whose minds are elsewhere.
func TestWithersTake(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			for _, c := range []struct{ still, may, griefs bool }{{false, true, true}, {true, true, true}, {false, false, true}, {false, true, false}} {
				b.rules.off["minecraft:mob_griefing"] = !c.griefs
				e, m := b.put("wither", 0.5, 64, 0.5)
				m.Still = c.still
				e.Extra.PutBool(mayGather, c.may)
				for _, name := range []string{"iron_helmet", "wooden_sword", "iron_sword"} {
					b.drop(name, 1, 0.5, 64, 0.5)
					b.pass(2)
				}
				name := func(slot uint8) key.Key { return b.data.Items[m.Gear[slot].Item].Key }
				want := [2]key.Key{"minecraft:air", "minecraft:air"}
				if c.may && c.griefs {
					want = [2]key.Key{"minecraft:iron_helmet", "minecraft:iron_sword"}
				}
				equal(t, fmt.Sprintf("what it has, %+v", c), [2]key.Key{name(Head), name(MainHand)}, want)
				b.exit(e, entity.Discarded)
				b.shoreClear()
			}
			b.rules.off["minecraft:mob_griefing"] = false
			e, m := b.put("wither", 0.5, 64, 0.5)
			e.Extra.PutBool(mayGather, true)
			b.Hurt(e, b.Damage("minecraft:player_attack"), 1)
			b.drop("iron_helmet", 1, 0.5, 64, 0.5)
			b.pass(2)
			equal(t, "what one that was just hurt has on", b.data.Items[m.Gear[Head].Item].Key, key.Key("minecraft:iron_helmet"))
		})
	}
}
