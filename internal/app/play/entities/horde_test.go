package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var (
	zombieKinds   = []string{"zombie", "husk", "zombie_villager", "frostbite", "drowned", "zombified_piglin"}
	skeletonKinds = []string{"skeleton", "stray", "bogged", "parched", "wither_skeleton"}
)

// share fails when a count is further away from its share of all than chance explains.
func share(t *testing.T, what string, got, all int, want float64) {
	t.Helper()
	n := float64(all)
	if math.Abs(float64(got)-n*want) > 6*math.Sqrt(n*want*(1-want))+0.5 {
		t.Errorf("%s: %d of %d, want a share of %.4f", what, got, all, want)
	}
}

// births makes new beings of a kind in a place that is as hard as said.
func (b *lab) births(name string, harsh float32, n int, each func(e *entity.Entity, m *Mob)) {
	kind := b.Types.ID(key.MC(name))
	for range n {
		e := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		m := e.Logic.(*Mob)
		b.vary(e, m, b.level, registry.None, harsh)
		m.kind.born(b.Entities, e, m, &birth{level: b.level, hard: harsh, why: ByPlugin})
		b.SetHealth(e, b.firstHealth(m))
		each(e, m)
	}
}

func TestWhatNewZombiesAreLike(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		calls := b.data.ID(attributes, callsAttr)
		for _, name := range zombieKinds {
			if !b.has(key.MC(name)) {
				continue
			}
			const n = 3000
			leaders, doors, takes, far := 0, 0, 0, 0
			b.births(name, 1, n, func(e *entity.Entity, m *Mob) {
				breaks, _ := e.Extra.Bool(mayBreak)
				usual := m.Base(b.known.maxHealth)
				if may, _ := e.Extra.Bool(mayGather); may {
					takes++
				}
				if breaks {
					doors++
				}
				if v := m.modifier(b.known.steadiness, bonusKey); v < 0 || v > zombieFirm {
					t.Fatalf("%s: %v steadier", name, v)
				}
				if v := m.modifier(b.known.followRange, sightKey); v != 0 {
					if far++; v <= 1 || v > zombieSees {
						t.Fatalf("%s: sees %v farther", name, v)
					}
				}
				if v := m.Base(calls); v < 0 || v > zombieCalls || (v == 0) != (name == "zombified_piglin") {
					t.Fatalf("%s: calls others with a chance of %v", name, v)
				}
				if !m.modified(calls, leaderKey) {
					equal(t, name+": health", float64(m.Health), usual)
					return
				}
				leaders++
				equal(t, name+": a leader breaks doors", breaks, true)
				if v := m.modifier(calls, leaderKey); v < 0.5 || v > 0.75 {
					t.Errorf("%s: %v more calls of a leader", name, v)
				}
				most := m.Value(b.known.maxHealth)
				if most < 2*usual || most > 5*usual {
					t.Errorf("%s: a leader has %v of %v health", name, most, usual)
				}
				if b.data.Version.Name == "1.21.11" {
					most = usual
				}
				near(t, name+": health of a leader", float64(m.Health), most)
			})
			share(t, name+": leaders", leaders, n, zombieLeads)
			share(t, name+": break doors", doors, n, zombieLeads+(1-zombieLeads)*zombieBreaks)
			share(t, name+": pick things up", takes, n, scavengers)
			share(t, name+": see farther", far, n, 1.0/3)
			b.births(name, 0, 300, func(e *entity.Entity, m *Mob) {
				equal(t, name+": special in an easy place", e.Extra.Has(mayBreak) || e.Extra.Has(mayGather) || m.modified(calls, leaderKey), false)
			})
		}
		for _, name := range skeletonKinds {
			takes := 0
			b.births(name, 1, 1000, func(e *entity.Entity, _ *Mob) {
				if e.Extra.Has(mayGather) {
					takes++
				}
				equal(t, name+" breaks doors", e.Extra.Has(mayBreak), false)
			})
			share(t, name+": pick things up", takes, 1000, scavengers)
		}
	})
}

func TestGearOfNewUndead(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		b.look(b.rooms[0])
		magic := func(m *Mob, slot uint8) bool {
			_, usual := b.component(m.Gear[slot], "minecraft:enchantments")
			return !usual
		}
		helmets, weapons, all, charmed, armed, spelled := map[string]int{}, map[key.Key]int{}, 0, 0, 0, 0
		b.births("husk", 1, 60000, func(_ *entity.Entity, m *Mob) {
			if st := m.Gear[Head]; st.Count > 0 {
				all++
				for _, tier := range tiers {
					if b.isItem(st, key.Key("minecraft:"+tier+"_helmet")) {
						helmets[tier]++
					}
				}
				if magic(m, Head) {
					charmed++
				}
			}
			if st := m.Gear[MainHand]; st.Count > 0 {
				armed++
				weapons[b.data.Items[st.Item].Key]++
				if magic(m, MainHand) {
					spelled++
				}
			}
		})
		share(t, "with armor", all, 60000, 0.15)
		for tier, want := range map[string]float64{"leather": 0.236, "copper": 0.3223, "golden": 0.3329, "chainmail": 0.0973, "iron": 0.011, "diamond": 0.0004} {
			share(t, tier, helmets[tier], all, want)
		}
		share(t, "enchanted helmets", charmed, all, armorMagic)
		share(t, "with a weapon", armed, 60000, 0.05)
		for name, want := range map[key.Key]float64{"minecraft:iron_sword": 1.0 / 6, "minecraft:iron_spear": 1.0 / 6, "minecraft:iron_shovel": 4.0 / 6} {
			share(t, string(name), weapons[name], armed, want)
		}
		share(t, "enchanted weapons", spelled, armed, illagerMagic)
		for name, want := range map[string]float64{"stray": illagerMagic, "bogged": illagerMagic, "parched": illagerMagic, "zombified_piglin": illagerMagic, "wither_skeleton": 0} {
			got := 0
			b.births(name, 1, 1000, func(_ *entity.Entity, m *Mob) {
				if magic(m, MainHand) {
					got++
				}
			})
			share(t, name+": enchanted weapons", got, 1000, want)
			b.births(name, 0, 100, func(_ *entity.Entity, m *Mob) {
				equal(t, name+": enchanted in an easy place", magic(m, MainHand), false)
			})
		}
		got := 0
		for range 1000 {
			e := b.newMob(b.Types.ID("minecraft:skeleton"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			m := e.Logic.(*Mob)
			m.Gear[MainHand] = b.stack("bow", 1)
			if b.charms(m, 1); magic(m, MainHand) {
				got++
			}
		}
		share(t, "enchanted bows", got, 1000, illagerMagic)
	})
}

func TestBabyZombiesRideChickens(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for _, name := range zombieKinds {
			if !b.has(key.MC(name)) {
				continue
			}
			b.births(name, 1, 200, func(_ *entity.Entity, m *Mob) { equal(t, name+": may ride", m.mind.mounts, m.Baby()) })
			appears := func(growth int32) *entity.Entity {
				e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				e.Logic.(*Mob).mind.mounts = true
				b.SetGrowth(e, growth)
				b.appear(e, b.level, Naturally)
				return e
			}
			for range 100 {
				e := appears(0)
				equal(t, name+": rides only as a baby", e.Vehicle, 0)
				b.exit(e, entity.Discarded)
			}
			riders := 0
			for range 1500 {
				e := appears(forever)
				if e.Vehicle != 0 {
					riders++
					x := b.level.Ents.ByID(e.Vehicle)
					equal(t, name+": a grown chicken of its own", !x.Logic.(*Mob).Baby() && x.Logic.(*Mob).Nature.(*Chicken).Ridden, true)
					b.exit(x, entity.Discarded)
				}
				b.exit(e, entity.Discarded)
			}
			share(t, name+": ride", riders, 1500, 0.0475)
		}
	})
}

func TestZombiesCallOthers(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		calls := b.data.ID(attributes, callsAttr)
		for _, name := range zombieKinds {
			if !b.has(key.MC(name)) || name == "drowned" { // which needs water
				continue
			}
			p, _ := b.join("Anna", 0.5, 64, 3.5)
			// hurt hits zombies one after the other, and returns how many of them have called one.
			hurt := func(times int, chance float64, by *entity.Entity, target entity.ID) (called int) {
				b.look(b.rooms[0])
				for range times {
					e, m := b.put(name, 0.5, 64, 0.5)
					m.SetBase(calls, chance)
					m.mind.target = target
					src := b.Damage("minecraft:mob_attack")
					src.By = by
					b.Hurt(e, src, 1)
					b.exit(e, entity.Discarded)
					for _, o := range b.of(name) {
						called++
						near(t, name+": the next call of one that has called", m.Value(calls), chance-callLoses)
						x, at := o.Logic.(*Mob), o.Body.Pos
						equal(t, name+": it hunts", x.mind.target, p.ID)
						near(t, name+": its own calls", x.modifier(calls, calleeKey), -callLoses)
						for _, far := range [...]float64{at.X, at.Y - 64, at.Z} { // from the block of the one that was hurt
							if far != math.Trunc(far) || far != 0 && (math.Abs(far) < callNear || math.Abs(far) > callFar) {
								t.Errorf("%s: called to %v", name, at)
							}
						}
						if between(at, p.Body.Pos) < (callNear-1)*(callNear-1) {
							t.Errorf("%s: called next to a player to %v", name, at)
						}
						b.exit(o, entity.Discarded)
					}
				}
				return called
			}
			b.rules.difficulty = normal
			equal(t, name+": called in a normal world", hurt(10, 1, p.Entity, 0), 0)
			b.rules.difficulty = hard
			equal(t, name+": called without a chance", hurt(10, 0, p.Entity, 0), 0)
			equal(t, name+": called when nobody has hurt it", hurt(10, 1, nil, 0), 0)
			for _, rule := range []key.Key{"minecraft:spawn_mobs", "minecraft:spawn_monsters"} {
				b.rules.off[rule] = true
				equal(t, name+": called against a rule", hurt(10, 1, p.Entity, 0), 0)
				delete(b.rules.off, rule)
			}
			if n := hurt(40, 1, nil, p.ID); n < 20 || n > 40 { // not every place is good
				t.Errorf("%s: %d of 40 have called one while they hunt", name, n)
			}
			if n := hurt(40, 1, p.Entity, 0); n < 20 || n > 40 {
				t.Errorf("%s: %d of 40 have called one", name, n)
			}
			b.exit(p.Entity, entity.Discarded)
		}
		e, m := b.put("zombie", 0.5, 64, 0.5)
		for range 3 {
			m.Modify(calls, out.Modifier{Key: callerKey, Amount: m.modifier(calls, callerKey) - callLoses}, false)
		}
		saved, _ := b.Save(e).List("attributes")
		equal(t, "one charge that grows", saved.Len() > 0 && math.Abs(m.modifier(calls, callerKey)+3*callLoses) < 1e-9, true)
	})
}

func TestZombiesBreakDoors(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.place(4, 64, -30, 4, 68, 30, "stone")
		stages := func() (list []int8) {
			for _, m := range b.audience.near {
				if x, ok := m.(*out.BreakProgress); ok && x.Pos == (geom.BlockPos{X: 4, Y: 65}) {
					list = append(list, x.Stage)
				}
			}
			return list
		}
		for _, name := range zombieKinds {
			if !b.has(key.MC(name)) {
				continue
			}
			for _, x := range []struct {
				difficulty uint8
				may, rule  bool
			}{{hard, true, true}, {hard, false, true}, {normal, true, true}, {hard, true, false}} {
				b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower]")
				b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper]")
				b.rules.difficulty, b.rules.off["minecraft:mob_griefing"] = x.difficulty, !x.rule
				b.quiet()
				e, m := b.put(name, 6.5, 64, 0.5)
				e.Extra.PutBool(mayBreak, x.may)
				behind := geom.Vec3{X: 1.5, Y: 64, Z: 0.5}
				gone := func() bool { s, _ := b.level.Blocks.Get(geom.BlockPos{X: 4, Y: 65}); return s == 0 }
				wanders := func(ticks int) {
					for n := 0; n < ticks && !gone(); n++ {
						b.pass(1)
						th := b.shoreThought(e)
						if !th.walking() || m.mind.goal != behind {
							th.walk(behind, 1, 0)
						}
					}
				}
				wanders(doorBreaks + 80)
				if breaks := x.may && x.rule && x.difficulty == hard; breaks {
					equal(t, name+": the door is gone, although nobody is around", gone(), true)
					b.pass(3)
					equal(t, name+": cracks", slices.Equal(stages(), []int8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, -1}), true)
				} else {
					equal(t, name+": it does nothing to the door", len(stages()) == 0 && !gone(), true)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}
