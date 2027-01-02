package entities

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// inUndeadLabs runs a test in every version that has a being.
func inUndeadLabs(t *testing.T, name string, test func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newPackLab(t, v, &testSky{darkness: night})
			if b.has(key.MC(name)) {
				test(t, b)
			} else if v == "26.4.1" {
				t.Errorf("no %s in the newest version", name)
			}
		})
	}
}

// undeadWitness hears what becomes of the undead, and forbids it at will.
type undeadWitness struct {
	Quiet
	b     *lab
	stays bool // nothing turns into anything
	calm  bool // nobody hunts anybody
	asked []string
	shots []*entity.Entity
	does  func(e *entity.Entity) // when it is asked about a being
}

func (x *undeadWitness) Transforming(e *entity.Entity, to []*entity.Entity, why string) bool {
	x.asked = append(x.asked, string(x.b.data.Entities[to[0].Type].Key)+" "+why)
	x.meddles(e)
	return !x.stays
}

func (x *undeadWitness) Afflicting(e *entity.Entity, _, _ Effect, _ Affliction, yields bool) (replaces, ok bool) {
	x.meddles(e)
	return yields, true
}

func (x *undeadWitness) Shearing(e *entity.Entity, _ *Shears) bool {
	x.meddles(e)
	return true
}

func (x *undeadWitness) Targeting(*entity.Entity, **entity.Entity, Aim) bool { return !x.calm }

func (x *undeadWitness) meddles(e *entity.Entity) {
	if x.does != nil {
		x.does(e)
	}
}

func (x *undeadWitness) Launching(e, _ *entity.Entity) bool {
	x.shots = append(x.shots, e)
	return true
}

func (b *lab) undeadWitness() *undeadWitness {
	x := &undeadWitness{b: b}
	b.env.Listener = x
	return x
}

func (b *lab) undeadHeard(event string) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.WorldEvent); ok && x.Code == b.data.LevelEvents[event] {
			n++
		}
	}
	return n
}

// frost returns how many ticks a being has been in powder snow.
func (b *lab) frost(e *entity.Entity) int32 {
	ticks, _ := e.Meta[b.known.frozen].(int32)
	return ticks
}

func (b *lab) undeadFlag(e *entity.Entity, class, field string) bool {
	slot := b.Types.Of(e.Type, class, field)
	if slot == entity.NoSlot {
		return false
	}
	on, _ := e.Meta[slot].(bool)
	return on
}

func (b *lab) undeadStrikes(e, o *entity.Entity) {
	LivingOf(o).pause = 0
	b.SetHealth(o, 20)
	strikes(b.Entities, e, e.Logic.(*Mob), &deed{other: o.ID})
}

func (b *lab) undeadAiling(e *entity.Entity, effect string) (ticks int32) {
	x, _ := LivingOf(e).effect(b.effect(effect))
	return x.Ticks
}

// undeadLoads lets a being appear out of a file.
func (b *lab) undeadLoads(c *nbt.Compound) (*entity.Entity, *Mob) {
	b.t.Helper()
	e, err := b.Load(c)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		b.t.Fatal(err)
	}
	return e, e.Logic.(*Mob)
}

var undeadNames = []string{"husk", "zombie_villager", "frostbite", "stray", "bogged", "parched", "wither_skeleton", "cave_spider", "giant"}

func TestUndeadOfEveryVersion(t *testing.T) {
	for _, name := range undeadNames {
		t.Run(name, func(t *testing.T) {
			inUndeadLabs(t, name, func(t *testing.T, b *lab) {
				k := b.kinds[b.Types.ID(key.MC(name))]
				if k == nil {
					t.Fatal("no behaviour")
				}
				equal(t, "never appears by itself", k.lurks, name == "giant")
				equal(t, "experience", k.worth, int32(5))
				burns := name == "zombie_villager" || name == "frostbite" || name == "stray" || name == "bogged"
				equal(t, "burns in the sun", k.burns, burns)
				said := []string{"hurt", "death", "ambient", "step"}
				if name == "giant" {
					said = said[:2]
				}
				for range 20 {
					e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Summoned)
					for _, sound := range said {
						b.audience.near = nil
						b.call(e, sound)
						if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
							t.Fatalf("no sound %s: %v", sound, x)
						}
					}
					b.pass(1)
					saved := b.Save(e)
					again, err := b.Load(saved.Clone())
					if err != nil {
						t.Fatal(err)
					}
					if third := b.Save(again); !nbt.Equal(third, saved) {
						t.Fatalf("changes when it is saved twice:\n%s\n%s", nbt.Format(saved), nbt.Format(third))
					}
					b.exit(e, entity.Discarded)
				}
			})
		})
	}
}

func TestUndeadAreBorn(t *testing.T) {
	const many = 1000
	holds := map[string]string{"stray": "bow", "bogged": "bow", "parched": "bow", "wither_skeleton": "stone_sword"}
	for _, name := range []string{"husk", "zombie_villager", "frostbite", "stray", "bogged", "parched", "wither_skeleton"} {
		t.Run(name, func(t *testing.T) {
			inUndeadLabs(t, name, func(t *testing.T, b *lab) {
				b.rules.difficulty = hard
				babies, armed, jobs, armored := 0, 0, map[registry.ID]bool{}, 0
				for range many {
					e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
					b.finish(e, b.level, Summoned)
					m := e.Logic.(*Mob)
					if m.Baby() {
						babies++
						near(t, "speed of a baby", m.Value(b.known.speed), m.Base(b.known.speed)*(1+babySpeed))
					}
					if want := holds[name]; want != "" {
						equal(t, "weapon", b.isItem(m.Gear[MainHand], key.MC(want)), true)
					}
					if b.isItem(m.Gear[MainHand], iceBallItem) {
						armed++
					}
					if m.Gear[Head].Count > 0 {
						armored++
					}
					if hand := m.Gear[MainHand]; name == "frostbite" && hand.Count > 0 && !b.isItem(hand, iceBallItem) {
						t.Errorf("it holds %v", b.data.Items[hand.Item].Key)
					}
					if x, ok := m.Nature.(*deadVillager); ok {
						jobs[x.Job] = true
						if slot := b.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA_FINALIZED"); slot != entity.NoSlot {
							told := e.Meta[b.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA")]
							equal(t, "clients know that its job is settled, but not which", [2]any{e.Meta[slot], told}, [2]any{true, nil})
						}
					}
				}
				if like := holds[name] == ""; like != (babies > 0) || babies > many/10 {
					t.Errorf("%d babies", babies)
				}
				if bare := name == "wither_skeleton" || name == "frostbite"; bare != (armored == 0) {
					t.Errorf("%d wear something", armored)
				}
				if share := float64(armed) / many; name == "frostbite" && math.Abs(share-0.25) > 0.05 {
					t.Errorf("%v of them hold ice", share)
				}
				if name == "zombie_villager" {
					equal(t, "jobs", len(jobs), len(b.data.Reg[professions].Keys))
				}
			})
		})
	}
}

// TestCaveSpidersAreAlike: other mobs see more or less far, and one in twenty is left-handed.
func TestCaveSpidersAreAlike(t *testing.T) {
	inUndeadLabs(t, "cave_spider", func(t *testing.T, b *lab) {
		for name, want := range map[string]bool{"cave_spider": false, "spider": true} {
			left, sights := false, map[float64]bool{}
			for range 300 {
				e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.finish(e, b.level, Summoned)
				lefty, _ := e.Extra.Bool("LeftHanded")
				left, sights[e.Logic.(*Mob).Value(b.known.followRange)] = left || lefty, true
			}
			equal(t, "left-handed "+name, left, want)
			equal(t, "sights differ, "+name, len(sights) > 1, want)
		}
	})
}

func TestHuskStarves(t *testing.T) {
	inUndeadLabs(t, "husk", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		e, m := b.put("husk", 0.5, 64, 0.5)
		for difficulty, full := range map[uint8]int32{easy: 0, normal: 1, hard: 2} {
			b.rules.difficulty = difficulty
			equal(t, "full points of difficulty", int32(b.adversity(b.level, geom.BlockPos{Y: 64})), full)
			b.undeadStrikes(e, p.Entity)
			equal(t, "hunger", b.undeadAiling(p.Entity, "hunger"), 140*full)
			b.ClearEffects(p.Entity, ByUnknown)
		}
		b.rules.difficulty, m.Fire = hard, 1<<20
		b.until("a burning one sets fire", 100, func() bool {
			b.undeadStrikes(e, p.Entity)
			return p.Fire > 0
		})
		b.ClearEffects(p.Entity, ByUnknown)
		m.Gear[MainHand] = b.stack("iron_sword", 1)
		b.undeadStrikes(e, p.Entity)
		equal(t, "hunger from a sword", b.undeadAiling(p.Entity, "hunger"), int32(0))
	})
}

func TestCaveSpiderPoisons(t *testing.T) {
	inUndeadLabs(t, "cave_spider", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		e, _ := b.put("cave_spider", 0.5, 64, 0.5)
		for difficulty, ticks := range map[uint8]int32{easy: 0, normal: 140, hard: 300} {
			b.rules.difficulty = difficulty
			b.undeadStrikes(e, p.Entity)
			equal(t, "poison", b.undeadAiling(p.Entity, "poison"), ticks)
			b.ClearEffects(p.Entity, ByUnknown)
		}
		equal(t, "poisons itself", b.afflict(e, "poison", 0, 100), false)
	})
}

// TestSpidersPassCobwebs, which hold everybody else.
func TestSpidersPassCobwebs(t *testing.T) {
	inUndeadLabs(t, "cave_spider", func(t *testing.T, b *lab) {
		b.blocks.Fill(2, 64, -8, 7, 67, 8, "cobweb")
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		for name, passes := range map[string]bool{"cave_spider": true, "spider": true, "zombie": false} {
			e, m := b.put(name, 0.5, 64, 0.5)
			for range 100 {
				b.SetHealth(p.Entity, 20)
				b.aimAt(m, p.Entity)
				b.pass(1)
			}
			equal(t, name+" gets through", e.Body.Pos.X > 7, passes)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestSpidersStayWithTheirPrey: they do not run around. The pushes of the player hold them in front of it.
func TestSpidersStayWithTheirPrey(t *testing.T) {
	inUndeadLabs(t, "cave_spider", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 64, 2.5)
		e, m := b.put("cave_spider", 0.5, 64, 0.5)
		b.until("it is there", 100, func() bool { return flat(e, p.Entity) < 0.8 })
		closest, farthest := 9.0, 0.0
		for range 1000 {
			b.SetHealth(p.Entity, 20)
			b.aimAt(m, p.Entity)
			b.pass(1)
			d := flat(e, p.Entity)
			closest, farthest = min(closest, d), max(farthest, d)
		}
		if closest < 0.25 || farthest > 1.5 {
			t.Errorf("it is %.2f to %.2f blocks away", closest, farthest)
		}
	})
}

// TestSpidersGoToTheCorner: once its way is over, a spider goes straight to the corner of the block of its prey, if it is far enough from the
// middle of that by then.
func TestSpidersGoToTheCorner(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 12.5)
	prey, x := b.put("silverfish", 6.5, 64, 0.5)
	x.Still = true
	for at, goes := range map[float64]bool{0.45: false, 0.6: true} {
		e, m := b.put("cave_spider", 6.5-at, 64, 0.5)
		m.mind.target, m.mind.pursuit = prey.ID, pursuit{climbs: true, over: true, up: geom.BlockPos{X: 6, Y: 64}}
		think := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
		to, on := think.climbsOn()
		equal(t, fmt.Sprintf("goes on from %v blocks away", at), on, goes)
		if on {
			equal(t, "to", to, geom.Vec3{X: 6, Y: 64})
		}
		b.exit(e, entity.Discarded)
	}
}

// TestSpidersStopAtTheirPrey has one with a home that ends each fight at once, as its prey is outside of it.
func TestSpidersStopAtTheirPrey(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 12.5)
		_, x := b.put("iron_golem", 12.5, 64, 0.5)
		x.Still = true
		e := b.load(t, "spider", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, homed(4, 0, 64, 0)...)
		farthest := 0.0
		for range 300 {
			b.pass(1)
			farthest = max(farthest, e.Body.Pos.X-0.5)
		}
		if farthest < 10.5 || farthest > 11.7 {
			t.Errorf("it goes %.2f blocks, want 11.1", farthest)
		}
	})
}

// TestSpidersPushInTheAir measures leaps in parts of 1/200 blocks. Wolves do not push in theirs.
func TestSpidersPushInTheAir(t *testing.T) {
	for kind, want := range map[string][3]float64{"spider": {102, 57, 53}, "wolf": {84, 46, 42}} {
		b := newPackLab(t, "26.4.1", &testSky{darkness: night})
		b.raidWatcher(0.5, 12.5)
		prey, x := b.put(map[string]string{"spider": "iron_golem", "wolf": "sheep"}[kind], 9.5, 64, 0.5)
		x.Still = true
		e, m := b.put(kind, 0.5, 64, 0.5)
		m.mind.target = prey.ID
		went := func() float64 {
			was := e.Body.Pos
			b.pass(1)
			return math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
		}
		leaps := false
		for last, tries := 0.0, 0; !leaps && tries < 3000; tries++ {
			if e.Body.OnGround && prey.Body.Pos.X-e.Body.Pos.X < 2.2 {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			}
			high := e.Body.Pos.Y
			now := went()
			if leaps = e.Body.Pos.Y-high > 0.3 && last > 0.19 && last < 0.2; leaps {
				equal(t, kind+": how far it gets in each tick of its leap", [3]float64{math.Round(now * 200), math.Round(went() * 200), math.Round(went() * 200)}, want)
			}
			last = now
		}
		equal(t, kind+" leaps at full speed", leaps, true)
	}
}

func TestSpidersHuntGolemsInTheDark(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 12.5)
		golem, x := b.put("iron_golem", 6.5, 64, 0.5)
		x.Still = true
		for _, name := range []string{"spider", "cave_spider"} {
			for _, dark := range []uint8{0, night} {
				b.env.Sky.(*testSky).darkness = dark
				e, _ := b.put(name, 0.5, 64, 0.5)
				hunts := false
				for range 200 {
					b.pass(1)
					hunts = hunts || TargetOf(e) == golem.ID
				}
				equal(t, fmt.Sprintf("a %s hunts a golem at darkness %d", name, dark), hunts, dark == night)
				b.exit(e, entity.Discarded)
				b.SetHealth(golem, 100)
			}
		}
	})
}

func TestWitherSkeleton(t *testing.T) {
	inUndeadLabs(t, "wither_skeleton", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		e := b.Spawn(b.level, b.Types.ID("minecraft:wither_skeleton"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		m := e.Logic.(*Mob)
		for difficulty, points := range map[uint8][2]float32{easy: {5, 3}, normal: {8, 4}, hard: {12, 6}} {
			b.rules.difficulty = difficulty
			for i, weapon := range []item.Stack{b.stack("stone_sword", 1), {}} {
				b.rearm(e, m, MainHand, weapon)
				b.undeadStrikes(e, p.Entity)
				near(t, "damage", float64(20-p.Health), float64(points[i]))
				equal(t, "wither", b.undeadAiling(p.Entity, "wither"), int32(200))
				b.ClearEffects(p.Entity, ByUnknown)
			}
		}
		b.exit(p.Entity, entity.Discarded)
		pig, _ := b.put("piglin_brute", 4.5, 64, 0.5)
		b.until("it hunts a piglin", 200, func() bool { return m.mind.target == pig.ID })
	})
}

// TestSkeletonsPoison lets each kind of skeleton shoot, and compares its pauses and arrows.
func TestSkeletonsPoison(t *testing.T) {
	for _, x := range []struct {
		name, effect string
		ticks        int32
		usual, top   int32 // ticks between two shots
		burns        bool
	}{
		{"skeleton", "", 0, 60, 40, false}, {"stray", "slowness", 600, 60, 40, false}, {"bogged", "poison", 100, 90, 70, false},
		{"parched", "weakness", 600, 90, 70, false}, {"wither_skeleton", "", 0, 60, 40, true},
	} {
		t.Run(x.name, func(t *testing.T) {
			inUndeadLabs(t, x.name, func(t *testing.T, b *lab) {
				heard := b.undeadWitness()
				p, _ := b.join("Anna", 8.5, 64, 0.5)
				e, m := b.put(x.name, 0.5, 64, 0.5)
				b.rearm(e, m, MainHand, b.stack("bow", 1))
				for difficulty, pause := range map[uint8]int32{normal: x.usual, hard: x.top} {
					b.rules.difficulty, heard.shots = difficulty, nil
					var at []int
					for n := range 400 {
						b.aimAt(m, p.Entity)
						b.SetHealth(p.Entity, 20)
						before := len(heard.shots)
						if b.pass(1); len(heard.shots) > before {
							at = append(at, n)
						}
					}
					if len(at) < 3 {
						t.Fatalf("only %d shots", len(at))
					}
					if gap := int32(at[2] - at[1]); gap < pause || gap > pause+3 {
						t.Errorf("%d ticks between two shots, want %d", gap, pause)
					}
				}
				shot := heard.shots[0]
				arrow := shot.Logic.(*Projectile)
				equal(t, "burns for a long time", arrow.Fire > fireOnHit, x.burns)
				color, _ := shot.Meta[b.Types.Of(shot.Type, "Arrow", "ID_EFFECT_COLOR")].(int32)
				if x.effect == "" {
					equal(t, "color", color, int32(-1))
					return
				}
				equal(t, "color", uint32(color), uint32(b.data.Effects[b.effect(x.effect)].Color)|0xff000000)
				b.ClearEffects(p.Entity, ByUnknown)
				poisons(b.Entities, arrow, p.Entity, e)
				equal(t, x.effect, b.undeadAiling(p.Entity, x.effect), x.ticks)
				b.rearm(e, m, OffHand, b.with(b.stack("tipped_arrow", 5), "minecraft:potion_contents", nbt.NewCompound().Put("potion", "minecraft:harming")))
				heard.shots = nil
				b.until("it shoots again", 200, func() bool { b.aimAt(m, p.Entity); return len(heard.shots) > 0 })
				list, _ := b.potionIn(heard.shots[0].Logic.(*Projectile).Item, 1)
				equal(t, "effects of an arrow from its other hand", len(list), 2)
				equal(t, "arrows in its other hand", m.Gear[OffHand].Count, int32(5))
				m.Fire, heard.shots = 1000, nil
				b.until("it shoots while it burns", 200, func() bool { b.aimAt(m, p.Entity); return len(heard.shots) > 0 })
				equal(t, "arrows of a burning one burn", heard.shots[0].Logic.(*Projectile).Fire, int32(0))
			})
		})
	}
}

func TestBoggedIsShornOnce(t *testing.T) {
	inUndeadLabs(t, "bogged", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		e, m := b.put("bogged", 0.5, 64, 0.5)
		b.hold(p, "shears", 1)
		b.quiet()
		equal(t, "shears", b.Interact(p, e, Touch{}), true)
		snip, ok := last[*out.Sound](b.audience.near)
		equal(t, "sound of the shears", ok && snip.Entity == int32(e.ID) && snip.Source == sourcePlayers, true)
		equal(t, "shears again", b.Interact(p, e, Touch{}), false)
		items, _ := b.things()
		equal(t, "mushrooms", items["minecraft:red_mushroom"]+items["minecraft:brown_mushroom"], int32(2))
		equal(t, "seen", b.undeadFlag(e, "Bogged", "DATA_SHEARED"), true)
		again, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "saved", again.Logic.(*Mob).Nature.(*Bogged).Sheared, true)
		equal(t, "seen again", b.undeadFlag(again, "Bogged", "DATA_SHEARED"), true)
		equal(t, "lives", m.Dead(), false)

		e, _ = b.put("bogged", 0.5, 64, 0.5)
		b.undeadWitness().does = b.Kill
		equal(t, "shears a dead one", b.Interact(p, e, Touch{}), false)
		items, _ = b.things()
		equal(t, "mushrooms of two", items["minecraft:red_mushroom"]+items["minecraft:brown_mushroom"], int32(2))
	})
}

func TestGiantStands(t *testing.T) {
	inUndeadLabs(t, "giant", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("giant", 0.5, 64, 0.5)
		b.pass(100)
		equal(t, "at", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		equal(t, "hunts", m.mind.target, entity.ID(0))
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
		b.setPlace(p.Entity, geom.Vec3{X: 40, Y: 64, Z: 40}, geom.Rot{})
		b.pass(30)
		_, points := b.things()
		equal(t, "experience", points, int32(5))
	})
}

// --- turning ------------------------------------------------------------------------------------------------------------

// undeadTurn is one way in which a being becomes another one.
type undeadTurn struct {
	from, to, in, event string
	late                bool // since there are frostbites
	class, field        string
}

var undeadTurns = []undeadTurn{
	{"zombie", "drowned", "water", "SOUND_ZOMBIE_TO_DROWNED", false, "Zombie", "DATA_DROWNED_CONVERSION_ID"},
	{"husk", "zombie", "water", "SOUND_HUSK_TO_ZOMBIE", false, "Zombie", "DATA_DROWNED_CONVERSION_ID"},
	{"frostbite", "zombie", "water", "SOUND_FROSTBITE_TO_ZOMBIE", true, "Zombie", "DATA_DROWNED_CONVERSION_ID"},
	{"skeleton", "stray", "powder_snow", "SOUND_SKELETON_TO_STRAY", false, "Skeleton", "DATA_STRAY_CONVERSION_ID"},
	{"zombie", "frostbite", "powder_snow", "SOUND_ZOMBIE_TO_FROSTBITE", true, "Zombie", "DATA_FROSTBITE_CONVERSION_ID"},
	{"husk", "zombie", "powder_snow", "SOUND_HUSK_TO_ZOMBIE", true, "Zombie", "DATA_FROSTBITE_CONVERSION_ID"},
	{"drowned", "zombie", "powder_snow", "SOUND_DROWNED_TO_ZOMBIE", true, "Zombie", "DATA_FROSTBITE_CONVERSION_ID"},
}

// lasts returns the ticks until a being begins to shake, and until it has turned.
func (x *undeadTurn) lasts() (shakes, turns int) {
	if x.in == "water" {
		return 600, 600 + 300
	}
	return 140, 140 + 300
}

// drownedThatStays makes drowned ones that do not walk out of the snow.
func (b *lab) drownedThatStays(goals ...goal) {
	k := monster("drowned", nil, goals)
	k.nature = newDrowned(&shoreline{}).nature
	b.teach("drowned", k)
}

func (b *lab) undeadPool(of string) { b.blocks.Fill(-6, 64, -6, 6, 74, 6, of) }

func TestUndeadTurn(t *testing.T) {
	for _, x := range undeadTurns {
		t.Run(x.from+" in "+x.in, func(t *testing.T) {
			inUndeadLabs(t, x.from, func(t *testing.T, b *lab) {
				if x.late && !b.has("minecraft:frostbite") {
					b.undeadPool(x.in)
					e, m := b.put(x.from, 0.5, 64, 0.5)
					for range 500 {
						b.SetHealth(e, 20)
						b.pass(1)
					}
					equal(t, "stays what it is", alive(e) && !m.Dead(), true)
					return
				}
				if x.from == "drowned" {
					b.drownedThatStays(fights(3, 1, nil))
				}
				b.undeadPool(x.in)
				e, m := b.put(x.from, 0.5, 64, 0.5)
				b.rearm(e, m, MainHand, b.stack("iron_sword", 1))
				b.rearm(e, m, Chest, b.stack("iron_chestplate", 1))
				b.SetGrowth(e, forever)
				e.Replace(b.known.customName, &text.Text{Value: "Bob"})
				e.Tags = []string{"old"}
				b.SetHealth(e, 15)
				heard := b.undeadWitness()
				shakes, turns := x.lasts()
				n := b.until("it shakes", turns, func() bool { return b.undeadFlag(e, x.class, x.field) })
				if n < shakes || n > shakes+3 {
					t.Errorf("shakes after %d ticks, want %d", n, shakes)
				}
				equal(t, "heard too early", b.undeadHeard(x.event), 0)
				n += b.until("it turns", turns, func() bool { return !alive(e) })
				if n < turns || n > turns+4 {
					t.Errorf("turns after %d ticks, want %d", n, turns)
				}
				list := b.of(x.to)
				if len(list) != 1 {
					t.Fatalf("%d of what it becomes", len(list))
				}
				to, o := list[0], list[0].Logic.(*Mob)
				why := map[string]Reason{"water": Drowned, "powder_snow": Frozen}[x.in]
				equal(t, "asked", heard.asked[0], "minecraft:"+x.to+" "+string(why))
				equal(t, "asked once", len(heard.asked), 1)
				equal(t, "heard", b.undeadHeard(x.event), 1)
				equal(t, "sword", o.Gear[MainHand], b.stack("iron_sword", 1))
				equal(t, "chestplate", o.Gear[Chest], b.stack("iron_chestplate", 1))
				equal(t, "baby", o.Baby(), true)
				equal(t, "health", o.Health, float32(o.Value(b.known.maxHealth)))
				equal(t, "tags", slices.Equal(to.Tags, []string{"old"}), true)
				name, _ := to.Meta[b.known.customName].(*text.Text)
				equal(t, "name", name != nil && name.Value == any("Bob"), true)
				equal(t, "still shakes", b.undeadFlag(to, x.class, x.field), false)
			})
		})
	}
}

func TestUndeadThatNeverTurn(t *testing.T) {
	for _, in := range []string{"water", "powder_snow"} {
		t.Run(in, func(t *testing.T) {
			inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
				b.undeadPool(in)
				b.teach("zombified_piglin", b.kinds[b.Types.ID("minecraft:zombie")].like("zombified_piglin"))
				var all []*entity.Entity
				for i, name := range []string{"zombie_villager", "bogged", "parched", "wither_skeleton", "zombified_piglin", "stray"} {
					e, _ := b.put(name, float64(i)*2-4.5, 64, 0.5)
					all = append(all, e)
				}
				file := b.Save(all[4]).Put("DrownedConversionTime", int32(5)).Put("FrostbiteConversionTime", int32(5))
				file.Delete("UUID")
				late, _ := b.undeadLoads(file)
				still, m := b.put("zombie", 5.5, 64, 4.5)
				m.Still = true
				all = append(all, late, still)
				heard := b.undeadWitness()
				for range 1000 {
					for _, e := range all {
						b.SetHealth(e, 20)
					}
					b.pass(1)
				}
				for _, e := range all {
					name := string(b.data.Entities[e.Type].Key)
					equal(t, name+" is still itself", alive(e) && !LivingOf(e).Dead(), true)
					equal(t, name+" shakes", b.undeadFlag(e, "Zombie", "DATA_DROWNED_CONVERSION_ID") || b.undeadFlag(e, "Zombie", "DATA_FROSTBITE_CONVERSION_ID"), false)
				}
				equal(t, "asked", len(heard.asked), 0)
			})
		})
	}
}

func TestUndeadTurningIsRefused(t *testing.T) {
	const times = 5
	for _, x := range []undeadTurn{undeadTurns[0], undeadTurns[3], undeadTurns[6]} {
		t.Run(x.from, func(t *testing.T) {
			inUndeadLabs(t, x.from, func(t *testing.T, b *lab) {
				if x.late && !b.has("minecraft:frostbite") {
					return
				}
				if x.from == "drowned" {
					b.drownedThatStays()
				}
				b.undeadPool(x.in)
				e, _ := b.put(x.from, 0.5, 64, 0.5)
				heard := b.undeadWitness()
				heard.stays = true
				pass := func(n int) {
					for range n {
						b.SetHealth(e, 20)
						b.pass(1)
					}
				}
				_, turns := x.lasts()
				pass(turns + 5)
				equal(t, "asked", len(heard.asked), 1)
				pass(times * 20)
				equal(t, "asked again", len(heard.asked), 1+times)
				equal(t, "lives", alive(e), true)
				heard.stays = false
				pass(20)
				equal(t, "turns at last", alive(e), false)
			})
		})
	}
}

func TestUndeadTurningIsSaved(t *testing.T) {
	for _, x := range undeadTurns {
		t.Run(x.from+" in "+x.in, func(t *testing.T) {
			inUndeadLabs(t, x.from, func(t *testing.T, b *lab) {
				if x.late && !b.has("minecraft:frostbite") {
					return
				}
				if x.from == "drowned" {
					b.drownedThatStays()
				}
				b.undeadPool(x.in)
				e, m := b.put(x.from, 0.5, 64, 0.5)
				shakes, turns := x.lasts()
				b.pass(100)
				early, err := b.Load(b.Save(e))
				if err != nil {
					t.Fatal(err)
				}
				equal(t, "ticks in water", turningOf(early.Logic.(*Mob)).Wet, turningOf(m).Wet)
				b.pass(shakes)
				was := *turningOf(m)
				saved := b.Save(e)
				b.exit(e, entity.Discarded)
				again, err := b.Load(saved)
				if err != nil {
					t.Fatal(err)
				}
				now := *turningOf(again.Logic.(*Mob))
				equal(t, "ticks left", [3]int32{now.Wet, now.Sinks, now.Turns}, [3]int32{was.Wet, was.Sinks, was.Turns})
				equal(t, "shakes", b.undeadFlag(again, x.class, x.field), true)
				if err := b.Enter(again, b.level); err != nil {
					t.Fatal(err)
				}
				if x.in == "water" {
					b.undeadPool("air") // nothing stops it any more
				}
				n := b.until("it turns", turns, func() bool { return !alive(again) })
				if want := 300 - 100; n < want-3 || n > want+4 {
					t.Errorf("turns %d ticks later, want %d", n, want)
				}
			})
		})
	}
}

func TestSnowIsLeftInTime(t *testing.T) {
	for _, x := range []undeadTurn{undeadTurns[3], undeadTurns[6]} {
		t.Run(x.from, func(t *testing.T) {
			inUndeadLabs(t, x.from, func(t *testing.T, b *lab) {
				if x.late && !b.has("minecraft:frostbite") {
					return
				}
				if x.from == "drowned" {
					b.drownedThatStays()
				}
				b.undeadPool("powder_snow")
				e, _ := b.put(x.from, 0.5, 64, 0.5)
				b.pass(140 + 200)
				equal(t, "shakes", b.undeadFlag(e, x.class, x.field), true)
				b.undeadPool("air")
				b.pass(3)
				equal(t, "still shakes", b.undeadFlag(e, x.class, x.field), false)
				b.undeadPool("powder_snow")
				b.pass(200)
				equal(t, "is still itself", alive(e), true)
			})
		})
	}
}

func TestRidersLeaveTheSnow(t *testing.T) {
	inUndeadLabs(t, "skeleton", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		e, m := b.put("skeleton", 0.5, 64, 0.5)
		horse, _ := b.put("skeleton_horse", 0.5, 64, 0.5)
		b.pass(50)
		equal(t, "counts", turningOf(m).Iced > 40, true)
		equal(t, "rides", b.Seat(e, horse), true)
		b.pass(5)
		equal(t, "goes on in the snow", turningOf(m).Iced > 40, true)
		b.undeadPool("air")
		b.pass(5)
		equal(t, "counts outside", turningOf(m).Iced, int32(0))
	})
}

func TestShallowWaterTurnsNobody(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		b.blocks.Fill(-20, 64, -20, 20, 64, 20, "water")
		_, m := b.put("zombie", 0.5, 64, 0.5)
		b.pass(100)
		equal(t, "counts", turningOf(m).Wet, int32(-1))
	})
}

func TestUndeadLeaveShallowWater(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		b.shorePond(-3, -3, 3, 3, 1)
		p, _ := b.join("Anna", 7.5, 64, 0.5)
		for _, name := range []string{"zombie", "husk", "zombie_villager", "skeleton", "stray", "bogged", "parched", "wither_skeleton", "frostbite", "piglin"} {
			if !b.has(key.MC(name)) {
				continue
			}
			e, _ := b.put(name, 0.5, 63, 0.5)
			b.until(name+" is ashore", 900, func() bool {
				p.Health = 20
				return e.Body.OnGround && e.Body.Pos.Y >= 64
			})
			b.exit(e, entity.Discarded)
		}
	})
}

func TestLeatherKeepsWarm(t *testing.T) {
	inUndeadLabs(t, "skeleton", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		e, m := b.put("skeleton", 0.5, 64, 0.5)
		b.rearm(e, m, Feet, b.stack("leather_boots", 1))
		b.pass(140 + 300 + 10)
		if b.has("minecraft:frostbite") {
			equal(t, "is still itself", alive(e), true)
		} else {
			e = b.of("stray")[0] // leather only keeps it from being hurt there
		}
		equal(t, "frost", b.frost(e), int32(0))
		equal(t, "health", LivingOf(e).Health, float32(20))
		cow, c := b.put("cow", 0.5, 64, 0.5)
		b.rearm(cow, c, BodyArmor, b.stack("leather_horse_armor", 1))
		b.pass(140 + 2*40)
		equal(t, "health of a cow", c.Health, float32(10))
	})
}

// --- frost --------------------------------------------------------------------------------------------------------------

func TestFrost(t *testing.T) {
	inUndeadLabs(t, "cow", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		e, m := b.put("cow", 0.5, 64, 0.5)
		speed := m.Value(b.known.speed)
		b.pass(140 - 5)
		equal(t, "health before it is frozen", m.Health, float32(10))
		if v := m.Value(b.known.speed); v >= speed || v <= speed-0.05 {
			t.Errorf("speed %v of %v", v, speed)
		}
		b.pass(10)
		near(t, "speed", m.Value(b.known.speed), speed-0.05)
		equal(t, "seen", e.Meta[b.known.frozen], any(int32(140)))
		equal(t, "saved", number(b.Save(e), "TicksFrozen", 0), int32(140))
		health := m.Health
		b.until("it hurts", 41, func() bool { return m.Health < health })
		equal(t, "ticks until it hurts again", b.until("it hurts again", 60, func() bool { return m.Health < health-1 }), 40)
		near(t, "health", float64(m.Health), float64(health-2))

		saved := b.Save(e)
		b.exit(e, entity.Discarded)
		again, m := b.undeadLoads(saved)
		b.pass(5)
		near(t, "speed when it is back", m.Value(b.known.speed), speed-0.05)
		b.undeadPool("air")
		b.pass(140/2 + 2)
		equal(t, "seen", again.Meta[b.known.frozen], any(int32(0)))
		near(t, "speed when it is warm", m.Value(b.known.speed), speed)
		equal(t, "saved when it is warm", number(b.Save(again), "TicksFrozen", 0), int32(0))
	})
}

func TestFrostByPlugins(t *testing.T) {
	inUndeadLabs(t, "cow", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		e, m := b.put("cow", 0.5, 64, 0.5)
		speed := m.Value(b.known.speed)
		for range 140 + 2*40 {
			e.SetInt(b.known.frozen, 0)
			b.pass(1)
		}
		equal(t, "health of one that is kept warm", m.Health, float32(10))
		b.pass(140)
		near(t, "speed of a cold one", m.Value(b.known.speed), speed-0.05)
		b.undeadPool("air")
		b.teach("drowned", monster("drowned", nil, nil))
		for _, name := range []string{"cow", "drowned"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			e.SetInt(b.known.frozen, 100)
			b.pass(1)
			equal(t, "frost", b.frost(e), int32(98))
			b.pass(60)
			equal(t, "frozen for good", e.Meta[b.known.frozen], any(int32(0)))
		}
	})
}

func TestFrostSparesSome(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		_, stray := b.put("stray", 0.5, 64, 0.5)
		_, zombie := b.put("zombie_villager", 0.5, 64, 2.5)
		b.pass(140 + 3*40)
		equal(t, "a stray", stray.Health, float32(20))
		equal(t, "a zombie villager", zombie.Health == 20, b.has("minecraft:frostbite"))
	})
}

func TestSnowPutsOut(t *testing.T) {
	inUndeadLabs(t, "cow", func(t *testing.T, b *lab) {
		b.teach("drowned", monster("drowned", nil, nil))
		for _, name := range []string{"cow", "drowned"} {
			for _, may := range []bool{false, true} {
				b.rules.off["minecraft:mob_griefing"] = !may
				b.blocks.Fill(0, 64, 0, 1, 64, 0, "powder_snow")
				e, m := b.put(name, 1, 64, 0.5)
				b.Ignite(e, 100)
				b.pass(4)
				equal(t, name+" burns", m.Fire > 0, false)
				left := 0
				for x := range int32(2) {
					if state, _ := b.blocks.Get(geom.BlockPos{X: x, Y: 64}); state == b.state("powder_snow") {
						left++
					}
				}
				equal(t, "blocks of snow", left, map[bool]int{true: 1, false: 2}[may])
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestFreezingEffect(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		e, m := b.put("cow", 0.5, 64, 0.5)
		equal(t, "works", b.afflict(e, "freezing", 0, 10000), true)
		b.pass(140 - 5)
		equal(t, "health before it is frozen", m.Health, float32(10))
		b.pass(5 + 2*40)
		near(t, "health", float64(m.Health), 10-2*1.5)
		blaze, x := b.put("blaze", -4.5, 64, 0.5)
		blaze.SetInt(b.known.frozen, frozenAt)
		b.afflict(blaze, "freezing", 0, 10000)
		b.pass(40)
		near(t, "health of a blaze", float64(x.Health), 20-7.5)
		m.Fire = 1 << 20
		b.pass(140)
		equal(t, "frost while it burns", b.frost(e), int32(0))
		z, _ := b.put("zombie", 5.5, 64, 0.5)
		equal(t, "works on the undead", b.afflict(z, "freezing", 0, 100), false)
		b.blocks.Fill(8, 63, 8, 10, 65, 10, "lava")
		b.teach("strider", monster("strider", nil, nil))
		strider, _ := b.put("strider", 9.5, 63.5, 9.5)
		b.afflict(strider, "freezing", 0, 10000)
		b.pass(50)
		equal(t, "frost in lava", b.frost(strider), int32(0))
		b.undeadPool("powder_snow")
		cold, _ := b.put("cow", 0.5, 64, 0.5)
		b.afflict(cold, "freezing", 0, 10000)
		b.pass(20)
		equal(t, "frost in snow", b.frost(cold) >= 38, true)
	})
}

// --- frostbites ---------------------------------------------------------------------------------------------------------

func TestFrostbiteThrows(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		heard := b.undeadWitness()
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		e, m := b.put("frostbite", 0.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("ice_ball", 1))
		for difficulty, pause := range map[uint8]int32{easy: 60, normal: 32, hard: 24} { // from 10 blocks away
			b.rules.difficulty, heard.shots = difficulty, nil
			var at []int
			for n := range 240 {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
				b.SetHealth(p.Entity, 20)
				b.aimAt(m, p.Entity)
				before := len(heard.shots)
				if b.pass(1); len(heard.shots) > before {
					at = append(at, n)
				}
			}
			if len(at) < 3 {
				t.Fatalf("only %d balls", len(at))
			}
			equal(t, "ticks between two balls", int32(at[2]-at[1]), pause)
			equal(t, "arms are raised", e.Flag(b.known.mobFlags, mobAngry), true)
		}
		b.rules.difficulty = normal
		b.pass(20)
		b.SetHealth(p.Entity, 20)
		b.until("a ball hits", 2000, func() bool {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.aimAt(m, p.Entity)
			return p.Health < 20
		})
		if harm := 20 - p.Health; harm != 2 && harm != 3 { // by its speed
			t.Errorf("damage %v", harm)
		}

		balls := len(heard.shots)
		b.setPlace(p.Entity, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, geom.Rot{})
		b.ClearEffects(p.Entity, ByUnknown)
		b.until("it strikes", 100, func() bool {
			b.aimAt(m, p.Entity)
			b.setPlace(p.Entity, geom.Vec3{X: e.Body.Pos.X + 1, Y: 64, Z: e.Body.Pos.Z}, geom.Rot{})
			return b.undeadAiling(p.Entity, "freezing") > 0
		})
		if ticks := b.undeadAiling(p.Entity, "freezing"); ticks < 59 || ticks > 60 {
			t.Errorf("freezes for %d ticks", ticks)
		}
		equal(t, "balls from close by", len(heard.shots), balls)
	})
}

// TestFrostbiteAims counts the balls that it throws and that hit, by the distance.
func TestFrostbiteAims(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		for _, x := range []struct {
			far         float64
			wall        bool
			balls, hits int
		}{{3, false, 0, 0}, {4, false, 20, 18}, {10, false, 16, 12}, {15, false, 13, 7}, {17, false, 0, 0}, {10, true, 0, 0}} {
			heard := b.undeadWitness()
			b.blocks.Fill(3, 64, -5, 3, 70, 5, map[bool]string{true: "stone", false: "air"}[x.wall])
			p, _ := b.join("Anna", 0.5+x.far, 64, 0.5)
			e, m := b.put("frostbite", 0.5, 64, 0.5)
			b.rearm(e, m, MainHand, b.stack("ice_ball", 1))
			hits := 0
			for range 20*20 + 15 {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
				b.setPlace(p.Entity, geom.Vec3{X: 0.5 + x.far, Y: 64, Z: 0.5}, geom.Rot{})
				b.aimAt(m, p.Entity)
				b.SetHealth(p.Entity, 20)
				if b.pass(1); p.Health < 20 {
					hits++
				}
			}
			if len(heard.shots) < x.balls || x.balls == 0 && len(heard.shots) > 0 {
				t.Errorf("%d balls from %v blocks away", len(heard.shots), x.far)
			}
			if hits < x.hits {
				t.Errorf("only %d of %d balls hit from %v blocks away", hits, len(heard.shots), x.far)
			}
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

func TestFrostbiteWithoutIce(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		heard := b.undeadWitness()
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m := b.put("frostbite", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it strikes", 200, func() bool { return p.Health < 20 })
		equal(t, "balls", len(heard.shots), 0)
		m.Fire = 1 << 20
		b.until("a burning one sets fire", 100, func() bool {
			b.undeadStrikes(e, p.Entity)
			return p.Fire > 0
		})

		e, m = b.put("frostbite", -9.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("ice_ball", 1))
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("one with ice comes closer", 200, func() bool {
			b.SetHealth(p.Entity, 20) // she burns and freezes
			return flat(e, p.Entity) < 4
		})
	})
}

func TestFrostbiteWalksOnSnow(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		b.undeadPool("powder_snow")
		e, _ := b.put("frostbite", 0.5, 75.5, 0.5)
		z, _ := b.put("zombie", 2.5, 75.5, 0.5)
		b.pass(60)
		equal(t, "stands on the snow", e.Body.Pos.Y, 75.0)
		equal(t, "a zombie sinks", z.Body.Pos.Y < 75, true)
	})
}

func TestFrostbiteCrossesSnow(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		b.blocks.Fill(3, 63, -30, 9, 63, 30, "powder_snow")
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		e, m := b.put("frostbite", 0.5, 64, 0.5)
		b.until("it is on the other side", 300, func() bool {
			b.aimAt(m, p.Entity)
			b.SetHealth(p.Entity, 20)
			return e.Body.Pos.X > 10
		})
	})
}

func TestIceBallBreaks(t *testing.T) {
	inUndeadLabs(t, "ice_ball", func(t *testing.T, b *lab) {
		ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ice_ball"), At: geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
		b.pass(1)
		near(t, "speed", ball.Body.Vel.X, 0.99)
		near(t, "falls", ball.Body.Vel.Y, -0.03*0.99)
		b.exit(ball, entity.Discarded)
		cow, m := b.put("cow", 5.5, 64, 5.5)
		for force, points := range map[float32]float64{1.5: 2, 3: 4} {
			b.SetHealth(cow, 10)
			m.pause = 0
			b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ice_ball"), At: geom.Vec3{X: 5.5, Y: 66, Z: 5.5}, Way: geom.Vec3{Y: -1}, Force: force})
			b.until("it hits", 5, func() bool { return m.Health < 10 })
			near(t, "damage", float64(10-m.Health), points)
		}
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ice_ball"), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: throwForce})
		b.audience.near, b.audience.watchers = nil, nil
		b.pass(5)
		equal(t, "balls", len(b.of("ice_ball")), 0)
		x, _ := last[*out.Sound](b.audience.near)
		equal(t, "sound", x.Name, key.Key("minecraft:entity.ice_ball.break"))
		equal(t, "loudness", x.Volume, float32(0.5))
		if x.Pitch < 0.33 || x.Pitch > 0.51 {
			t.Errorf("a pitch of %v", x.Pitch)
		}
		equal(t, "known sound", x.ID != registry.None, true)
		seen, _ := last[*out.EntityStatus](b.audience.watchers)
		equal(t, "seen", seen.Code, b.known.death)
	})
}

// --- zombie villagers ---------------------------------------------------------------------------------------------------

// undeadTrader makes a villager with a job and something to sell.
func (b *lab) undeadTrader(x, z float64) (*entity.Entity, *Mob) {
	e, m := b.put("villager", x, 64, z)
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 3)
	b.SetOffers(e, []item.Offer{{First: b.stack("wheat", 20), Result: b.stack("emerald", 1), MaxUses: 16, Uses: 4, XP: 2}})
	m.Nature.(*Villager).Trader.XP = 100
	return e, m
}

func (b *lab) undeadKill(e, by *entity.Entity) bool {
	return b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: by}, 1000)
}

func TestZombiesInfectVillagers(t *testing.T) {
	const many = 60
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		z, _ := b.put("zombie", 3.5, 64, 0.5)
		for _, x := range []struct {
			difficulty  uint8
			least, most int
		}{{easy, 0, 0}, {normal, many / 4, many * 3 / 4}, {hard, many, many}} {
			b.rules.difficulty = x.difficulty
			for range many {
				e, _ := b.put("villager", 0.5, 64, 0.5)
				b.undeadKill(e, z)
			}
			list := b.of("zombie_villager")
			if n := len(list); n < x.least || n > x.most {
				t.Errorf("%d of %d are infected with difficulty %d", n, many, x.difficulty)
			}
			for _, e := range list {
				b.exit(e, entity.Discarded)
			}
			b.pass(25)
			equal(t, "dead villagers", len(b.of("villager")), 0)
		}
		e, _ := b.put("villager", 0.5, 64, 0.5)
		c, _ := b.put("spider", 1.5, 64, 0.5)
		b.undeadKill(e, c)
		equal(t, "infected by a spider", len(b.of("zombie_villager")), 0)
		heard := b.undeadWitness()
		heard.stays = true
		e, m := b.put("villager", 0.5, 64, 0.5)
		b.undeadKill(e, z)
		equal(t, "asked", slices.Equal(heard.asked, []string{"minecraft:zombie_villager INFECTION"}), true)
		equal(t, "dies all the same", m.Dead() && len(b.of("zombie_villager")) == 0, true)
	})
}

// TestUndeadDropOnce lets a plugin kill a villager while it is asked what becomes of it.
func TestUndeadDropOnce(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		heard := b.undeadWitness()
		heard.does = func(e *entity.Entity) {
			if b.Types.Info(e.Type).Class == "Villager" {
				b.Kill(e)
			}
		}
		z, _ := b.put("zombie", 3.5, 64, 0.5)
		e, m := b.put("villager", 0.5, 64, 0.5)
		b.equip(e, m, MainHand, b.stack("iron_sword", 1))
		b.undeadKill(e, z)
		b.pass(25)
		equal(t, "bodies", len(b.of("villager"))+len(b.of("zombie_villager")), 0)
		items, _ := b.things()
		equal(t, "swords of an infected one", items["minecraft:iron_sword"], int32(1))

		e, m = b.put("zombie_villager", 0.5, 64, 0.5)
		b.equip(e, m, MainHand, b.stack("golden_sword", 1))
		b.afflict(e, "strength", 0, 1000) // the villager is asked about it
		m.Nature.(*deadVillager).Left = 1
		b.pass(25)
		equal(t, "is still a zombie", alive(e), false)
		items, _ = b.things()
		equal(t, "swords of a cured one", items["minecraft:golden_sword"], int32(1))
	})
}

func TestCureEndsInSpiteOfPlugins(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		b.undeadWitness().calm = true
		e, m := b.put("zombie_villager", 0.5, 64, 0.5)
		hunted := false
		m.kind.hunts = []goal{{uses: aims, begin: func(t *thought) bool {
			if hunted {
				return false
			}
			hunted = true
			t.aim(p.Entity, AtPlayer)
			return true
		}, stay: keeps, end: gives}}
		m.Nature.(*deadVillager).Left = 1
		b.pass(5)
		equal(t, "is still a zombie", alive(e), false)
	})
}

// TestInfectionsInterrupted has a plugin that does something while it hears how the killing blow throws the villager back.
func TestInfectionsInterrupted(t *testing.T) {
	for _, x := range []struct {
		name           string
		does           func(b *lab, z, e *entity.Entity)
		zombies, alive int
	}{
		{"nothing", func(*lab, *entity.Entity, *entity.Entity) {}, 1, 0},
		{"the zombie goes", func(b *lab, z, _ *entity.Entity) { b.exit(z, entity.Discarded) }, 1, 0},
		{"the villager goes", func(b *lab, _, e *entity.Entity) { b.exit(e, entity.Discarded) }, 0, 0},
		{"the villager is healed", func(b *lab, _, e *entity.Entity) { b.SetHealth(e, 20) }, 0, 1},
	} {
		t.Run(x.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			b.rules.difficulty = hard
			z, _ := b.put("zombie", 1.5, 64, 0.5)
			e, _ := b.put("villager", 0.5, 64, 0.5)
			b.env.Listener = &intruder{shoving: func(e *entity.Entity) { x.does(b, z, e) }}
			b.undeadKill(e, z)
			living := 0
			for _, o := range b.of("villager") {
				if !LivingOf(o).Dead() {
					living++
				}
			}
			equal(t, "zombie villagers and villagers alive", [2]int{len(b.of("zombie_villager")), living}, [2]int{x.zombies, x.alive})
			b.pass(deathLasts + 1)
			equal(t, "hits seen", len(b.audience.hits(e)), 1)
		})
	}
}

func TestInfectionKeepsTheVillager(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		z, _ := b.put("zombie", 3.5, 64, 0.5)
		e, m := b.undeadTrader(0.5, 0.5)
		was := *m.Nature.(*Villager)
		e.Replace(b.known.customName, &text.Text{Value: "Bob"})
		m.Nature.(*Villager).notes(entity.UUID{1}, hasTraded, 5)
		b.SetGrowth(e, -500)
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		b.SetGrowth(e, 0)
		b.Interact(p, e, Touch{})
		equal(t, "sells before", m.Nature.(*Villager).Trader.Traded != nil, true)
		b.SetGrowth(e, -500)
		m.Nature.(*Villager).unread = []*nbt.Compound{nbt.NewCompound()}
		equal(t, "killed", b.undeadKill(e, z), true)
		equal(t, "heard", [2]int{b.undeadHeard("SOUND_ZOMBIE_INFECTED"), len(b.soundsOf("entity.villager.death"))}, [2]int{1, 1})
		for _, m := range b.audience.near {
			if x, ok := m.(*out.WorldEvent); ok && x.Code == b.data.LevelEvents["SOUND_ZOMBIE_INFECTED"] {
				equal(t, "heard from the zombie", x.Pos, blockAt(z.Body.Pos))
			}
		}
		equal(t, "hits seen", len(b.audience.hits(e)), 1)
		to := b.of("zombie_villager")[0]
		equal(t, "is thrown back by the hit", to.Body.Vel.X < 0, true)
		o := to.Logic.(*Mob)
		x := o.Nature.(*deadVillager)
		equal(t, "job and type", [2]registry.ID{x.Job, x.Type}, [2]registry.ID{was.Job, was.Type})
		equal(t, "level", [2]int32{x.Trader.Level, x.Trader.XP}, [2]int32{3, 100})
		equal(t, "seen", to.Meta[b.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA")], any([3]int32{int32(was.Type), int32(was.Job), 3}))
		equal(t, "offers", [2]int{len(x.Trader.Offers), len(x.unread)}, [2]int{1, 1})
		_, restocks := b.Save(to).Get("RestocksToday")
		equal(t, "saves when it was restocked", restocks, false)
		equal(t, "health", o.Health, float32(20))
		equal(t, "baby", o.Growth, int32(forever))
		near(t, "speed", o.Value(b.known.speed), o.Base(b.known.speed)*(1+babySpeed))
		equal(t, "gossip", x.reputation(entity.UUID{1}), int32(5))
		equal(t, "stays after it has traded", o.remains(to), true)
		equal(t, "sells", b.Trader(to) == (*container.Trader)(nil), true)
		equal(t, "holds on to the villager", x.Trader.Traded != nil, false)

		e, m = b.put("villager", 0.5, 64, 0.5)
		e.Set(b.known.silent, true)
		b.undeadKill(e, z)
		equal(t, "a silent one is infected", alive(e), false)
		equal(t, "heard", b.undeadHeard("SOUND_ZOMBIE_INFECTED"), 1)
		e, m = b.put("villager", 0.5, 64, 0.5)
		b.rearm(e, m, OffHand, b.stack("totem_of_undying", 1))
		b.undeadKill(e, z)
		equal(t, "a totem saves", alive(e) && !m.Dead(), true)
	})
}

// undeadBound curses everything that is enchanted.
type undeadBound struct{ noSpells }

func (undeadBound) Binds(st item.Stack) bool { return st.Patch != nil }

func TestZombieVillagerIsCured(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		var trigger key.Key
		var h feat.Feat
		b.env.Feats = func(_ *entity.Entity, x feat.Feat) { trigger, h = x.Kind, x }
		z, _ := b.put("zombie", 30.5, 64, 0.5)
		v, _ := b.undeadTrader(0.5, 0.5)
		b.SetGrowth(v, -500)
		b.undeadKill(v, z)
		b.exit(z, entity.Discarded)
		e := b.of("zombie_villager")[0]
		m := e.Logic.(*Mob)
		x := m.Nature.(*deadVillager)
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		p.Mode = Spectator
		b.pass(1)
		p.Mode = Survival

		b.hold(p, "golden_apple", 3)
		b.Interact(p, e, Touch{})
		equal(t, "apples when it is not weak", p.Inventory.Get(p.Held).Count, int32(3))
		b.afflict(e, "weakness", 0, 1000)
		b.hold(p, "enchanted_golden_apple", 1)
		b.Interact(p, e, Touch{})
		equal(t, "cure by an enchanted apple", x.Left, int32(-1))
		b.hold(p, "golden_apple", 3)
		equal(t, "begins", b.Interact(p, e, Touch{}), true)
		equal(t, "apples", p.Inventory.Get(p.Held).Count, int32(2))
		if x.Left < 3600 || x.Left > 6000 {
			t.Errorf("lasts %d ticks", x.Left)
		}
		equal(t, "shakes", b.undeadFlag(e, "ZombieVillager", "DATA_CONVERTING_ID"), true)
		equal(t, "weak", m.Effect(b.effect("weakness")), int32(0))
		equal(t, "strong", b.undeadAiling(e, "strength"), x.Left)
		status, _ := last[*out.EntityStatus](b.audience.watchers)
		equal(t, "event", status.Code, b.data.EntityEvents["ZOMBIE_CONVERTING"])
		x.Trader.XP = 0
		equal(t, "stays", m.remains(e), true)
		x.Trader.XP = 100

		again, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		saved := again.Logic.(*Mob).Nature.(*deadVillager)
		equal(t, "saved", saved.Left, x.Left)
		equal(t, "saved player", saved.By, p.UUID)
		equal(t, "saved offers", len(saved.Trader.Offers), 1)

		b.env.Spells = undeadBound{}
		b.rearm(e, m, Legs, b.enchanted("iron_leggings"))
		b.equip(e, m, MainHand, b.stack("iron_sword", 1))
		b.rearm(e, m, Head, b.stack("iron_helmet", 1))
		chances, _ := e.Extra.Compound("drop_chances")
		chances.Put(gearNames[Head], float32(1)) // as sure as it gets for what it came with
		p.Mode = Spectator
		x.Left = 30
		heard := b.undeadWitness()
		heard.stays = true
		b.pass(30 + 20)
		equal(t, "asked", len(heard.asked), 2)
		heard.stays = false
		b.pass(20)
		equal(t, "is still a zombie", alive(e), false)
		to := b.of("villager")[0]
		o := to.Logic.(*Mob)
		y := o.Nature.(*Villager)
		equal(t, "why", heard.asked[2], "minecraft:villager CURED")
		equal(t, "level", [2]int32{y.Trader.Level, y.Trader.XP}, [2]int32{3, 100})
		equal(t, "trades like a villager", y.Trader.Villager, true)
		offers := b.Trader(to).Offers
		equal(t, "offers", len(offers), 1)
		equal(t, "offer", [2]int32{offers[0].Uses, offers[0].First.Count}, [2]int32{4, 20})
		equal(t, "heard", b.undeadHeard("SOUND_ZOMBIE_CONVERTED"), 1)
		equal(t, "dizzy", b.undeadAiling(to, "nausea") > 190, true)
		equal(t, "strong", o.Effect(b.effect("strength")) > 0, true)
		if o.Growth >= 0 || o.Growth < -childhood {
			t.Errorf("grows up in %d ticks", -o.Growth)
		}
		equal(t, "wears", o.Gear, [gearSlots]item.Stack{})
		kept, _ := b.Save(to).List("Inventory")
		equal(t, "keeps what is cursed", kept.Len(), 1)
		items, _ := b.things()
		equal(t, "sword that it has found", items["minecraft:iron_sword"], int32(1))
		equal(t, "helmet that it came with", items["minecraft:iron_helmet"], int32(0))
		equal(t, "happened", trigger, key.Key("minecraft:cured_zombie_villager"))
		equal(t, "to whom", h.Entity == to && h.Partner == e, true)
	})
}

// TestCureThanksWhoIsThere cures in a desert. Only the villagers of 26.1 look like those around them then.
func TestCureThanksWhoIsThere(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		c := b.blocks.Column(geom.ChunkPos{})
		b.undeadBiomes(c.Dim)
		equal(t, "a desert", c.SetBiome(0, 64, 0, b.data.ID(biomes, "minecraft:desert")), true)
		nether := b.addLevel("minecraft:the_nether", 1)
		for name, c := range map[string]struct {
			leaves func(p *Player)
			want   int32
		}{
			"who stays":                 {func(*Player) {}, 125},
			"who has left":              {b.Leave, 0},
			"who is in another country": {func(p *Player) { b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{Y: 70}}) }, 0},
		} {
			p, _ := b.join("Anna", 2.5, 64, 0.5)
			e, m := b.put("zombie_villager", 0.5, 64, 0.5)
			x := m.Nature.(*deadVillager)
			x.Type, x.By, x.Left = b.data.ID(villagerTypes, "minecraft:snow"), p.UUID, 2
			c.leaves(p)
			b.until("the cure is over", 5, func() bool { return !alive(e) })
			to := b.of("villager")[0]
			equal(t, "thanks for somebody "+name, villagerOf(to).reputation(p.UUID), c.want)
			look := map[bool]key.Key{true: "minecraft:desert", false: "minecraft:snow"}[b.data.Version.Name == "26.1.2"]
			equal(t, "look", b.data.Reg[villagerTypes].Key(villagerOf(to).Type), look)
			b.exit(to, entity.Discarded)
			if alive(p.Entity) {
				b.Leave(p)
			}
		}
	})
}

func TestCureTakesTime(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		b.hold(p, "golden_apple", 64)
		p.Abilities.Instabuild = true
		least, most := int32(math.MaxInt32), int32(0)
		for range 400 {
			e, m := b.put("zombie_villager", 0.5, 64, 0.5)
			b.afflict(e, "weakness", 0, 1000)
			b.Interact(p, e, Touch{})
			left := m.Nature.(*deadVillager).Left
			least, most = min(least, left), max(most, left)
			b.exit(e, entity.Discarded)
		}
		if least < 3600 || least > 3700 || most > 6000 || most < 5900 {
			t.Errorf("between %d and %d ticks", least, most)
		}
	})
}

func TestCureCountsWhatHelps(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		remedies := b.statesOf(b.cureHelped)
		look := func(what string, want int32) {
			t.Helper()
			equal(t, what, b.rooms[0].cureHelpers(geom.BlockPos{Y: 64}, remedies), want)
		}
		look("nothing", 0)
		for _, p := range [...]geom.BlockPos{{X: 4, Y: 64}, {Y: 68}, {Y: 64, Z: 4}, {X: -5, Y: 64}, {Y: 59}, {Y: 64, Z: -5}} {
			b.blocks.Put(p.X, p.Y, p.Z, "iron_bars")
		}
		look("too far away", 0)
		b.blocks.Put(3, 67, 3, "iron_bars")
		b.blocks.Put(-4, 60, -4, "red_bed")
		look("in the corners", 2)
		b.blocks.Fill(-4, 66, -4, 3, 66, 3, "iron_bars")
		look("more than count", 14)
	})
}

func TestBedsSpeedUpTheCure(t *testing.T) {
	const ticks = 3000
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		cure := func() int32 {
			e, m := b.put("zombie_villager", 0.5, 64, 0.5)
			x := m.Nature.(*deadVillager)
			x.Left = 1 << 20
			b.pass(ticks)
			b.exit(e, entity.Discarded)
			return 1<<20 - ticks - x.Left
		}
		equal(t, "ticks saved by nothing", cure(), int32(0))
		b.blocks.Fill(-1, 64, -1, 1, 65, 1, "iron_bars") // more than count
		b.blocks.Fill(2, 64, -1, 2, 64, 1, "white_bed")
		b.blocks.Fill(0, 64, 0, 0, 65, 0, "air")
		if got, want := float64(cure()), ticks/100*14*0.3; got < want/2 || got > want*2 {
			t.Errorf("%v ticks saved, want about %v", got, want)
		}
	})
}

// --- the others ---------------------------------------------------------------------------------------------------------

func TestVillagersOpenDoors(t *testing.T) {
	inUndeadLabs(t, "villager", func(t *testing.T, b *lab) {
		plain := *b.kinds[b.Types.ID("minecraft:villager")]
		plain.goals = []goal{opensDoors(0)} // or it goes for a walk instead
		b.teach("villager", &plain)
		b.blocks.Fill(4, 64, -30, 4, 68, 30, "stone")
		b.blocks.Put(4, 64, 0, "oak_door[facing=west,half=lower]")
		b.blocks.Put(4, 65, 0, "oak_door[facing=west,half=upper]")
		e, m := b.put("villager", 1.5, 64, 0.5)
		for x := range int32(8) {
			m.mind.way = append(m.mind.way, geom.BlockPos{X: 1 + x, Y: 64})
		}
		m.mind.pace = 0.5
		b.until("it is through", 300, func() bool { return e.Body.Pos.X > 5 })
		b.until("the door is closed", 60, func() bool {
			at, _ := b.blocks.Get(geom.BlockPos{X: 4, Y: 64})
			is, _ := b.data.BlockOf(at).Value(at, "open")
			return is == "false"
		})
	})
}

func TestZombiesHuntGolemsAndTurtles(t *testing.T) {
	for _, name := range []string{"zombie", "skeleton", "husk", "stray", "wither_skeleton"} {
		t.Run(name, func(t *testing.T) {
			inUndeadLabs(t, name, func(t *testing.T, b *lab) {
				b.mindless("turtle") // or it leaves its water
				e, m := b.put(name, 0.5, 64, 0.5)
				golem, _ := b.put("iron_golem", 5.5, 64, 0.5)
				b.until("it hunts a golem", 300, func() bool { return m.mind.target == golem.ID })
				b.exit(golem, entity.Discarded)
				b.exit(e, entity.Discarded)

				_, m = b.put(name, 0.5, 64, 0.5)
				turtle, x := b.put("turtle", 5.5, 64, 0.5)
				b.pass(200)
				equal(t, "hunts a turtle that has grown up", m.mind.target, entity.ID(0))
				b.SetGrowth(turtle, -100000)
				b.blocks.Put(5, 64, 0, "water")
				b.pass(200)
				equal(t, "hunts one in water", m.mind.target, entity.ID(0))
				b.blocks.Put(5, 64, 0, "air")
				b.until("it hunts a baby on land", 400, func() bool { return m.mind.target == turtle.ID })
				equal(t, "baby", x.Baby(), true)
			})
		})
	}
}

// TestTurtlesAreFoundAsSoonAsOthers: on the official servers zombies, skeletons and drowned have seen a young turtle after 7.8 to 11.3
// ticks on average.
func TestTurtlesAreFoundAsSoonAsOthers(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		b.mindless("turtle")
		turtle, _ := b.put("turtle", 5.5, 64, 0.5)
		b.SetGrowth(turtle, -100000)
		for _, name := range []string{"zombie", "skeleton", "drowned"} {
			ticks := 0
			const tries = 100
			for range tries {
				e, m := b.put(name, 0.5, 64, 0.5)
				ticks += b.until("it hunts the turtle", 400, func() bool { return m.mind.target == turtle.ID })
				b.exit(e, entity.Discarded)
			}
			if mean := float64(ticks) / tries; mean < 6 || mean > 12.5 {
				t.Errorf("a %s needs %.1f ticks", name, mean)
			}
		}
	})
}

// undeadBiomes lets the columns of a dimension hold biomes.
func (b *lab) undeadBiomes(d *world.Dimension) world.Slots {
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := d.Bind(arena, states); err != nil {
		b.t.Fatal(err)
	}
	return arena
}

// undeadScene lets everything of the undead happen at once in the real engine, and returns what is left.
func undeadScene(t *testing.T, version string, workers int) (left string, now map[string]int) {
	const ticks = 60
	b := newPackLab(t, version, &testSky{darkness: night})
	dim := &world.Dimension{Key: "minecraft:overworld", Type: b.level.Dim.Type, MinY: -64, Sections: 24, SkyLight: true}
	slots := b.undeadBiomes(dim)
	w := world.New(dim)
	for i := range int32(64) {
		if err := w.Add(dim.NewColumn(geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})); err != nil {
			t.Fatal(err)
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.rules.difficulty = hard
	b.place(-64, 60, -64, 63, 63, 63, "stone")
	b.place(-40, 64, -40, -8, 66, -8, "water")
	b.place(8, 64, -40, 40, 66, -8, "powder_snow")
	b.place(-40, 64, 20, -8, 64, 20, "iron_bars")

	pool := work.NewPool(workers)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
		Online: func() int { return 0 }, Log: testLog{t},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	for i := range 4 {
		p, _ := b.join(fmt.Sprint("Player", i), float64(i*16-24), 64, 2.5)
		b.Heal(p.Entity, 20, ByCommand)
	}
	r := rand.New(rand.NewPCG(3, 3))
	names := append(slices.Clone(undeadNames), "zombie", "skeleton", "villager", "cow", "iron_golem", "turtle")
	for i := range 450 {
		name := names[i%len(names)]
		if !b.has(key.MC(name)) {
			continue
		}
		at := geom.Vec3{X: r.Float64()*30 - 39, Y: 64, Z: r.Float64()*30 - 39} // in water, in snow, or on dry land
		if at.X += float64(i/len(names)%2) * 48; i%4 == 0 {
			at.Z += 48
		}
		e := b.Spawn(b.level, b.Types.ID(key.MC(name)), at, Summoned)
		m := e.Logic.(*Mob)
		if x := turningOf(m); x != nil {
			if x.Wet, x.Turns = turnSoaks-5, 25; i%2 == 0 {
				x.Wet, x.Sinks = -1, 25
			}
		}
		if x, ok := m.Nature.(*deadVillager); ok && i%2 == 0 {
			x.Left = 30
		}
		if name == "cow" {
			e.SetInt(b.known.frozen, frozenAt-20)
		}
	}
	done := 0
	e.AddEnd(system{"count", func(*tick.Tick) {
		if done++; done == ticks {
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	now = map[string]int{}
	saved := fnv.New64a()
	for x := range b.level.Ents.(*entity.Index).All() {
		now[string(b.data.Entities[x.Type].Key)]++
	}
	for id := range entity.ID(5000) {
		if x := b.rooms[0].ents.ByID(id); x != nil && LivingOf(x) != nil {
			if _, ok := x.Logic.(*Mob); ok {
				fmt.Fprint(saved, nbt.Format(b.Save(x)))
			}
		}
	}
	return fmt.Sprintf("%s, %x", b.hash(), saved.Sum64()), now
}

func TestUndeadOnAnyNumberOfWorkers(t *testing.T) {
	for _, v := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(v, func(t *testing.T) {
			loadPack(t, v) // skips without the data
			counts := []int{1, 3, 8}
			left, now := make([]string, len(counts)), make([]map[string]int, len(counts))
			t.Run("group", func(t *testing.T) {
				for i, n := range counts {
					t.Run(fmt.Sprint(n), func(t *testing.T) {
						t.Parallel()
						left[i], now[i] = undeadScene(t, v, n)
					})
				}
			})
			for i, n := range counts {
				if left[i] != left[0] {
					t.Errorf("%d workers: %s, one worker: %s", n, left[i], left[0])
				}
			}
			for name, least := range map[string]int{"drowned": 1, "arrow": 1, "stray": 31, "villager": 31} {
				if n := now[0]["minecraft:"+name]; n < least {
					t.Errorf("%d of %s are no good scene", n, name)
				}
			}
		})
	}
}

func TestUndeadAppear(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		c := b.blocks.Column(geom.ChunkPos{})
		b.undeadBiomes(c.Dim)
		at := geom.BlockPos{Y: 64}
		w := &b.workers[0]
		b.look(b.rooms[0])
		w.enter(b.Entities, b.rooms[0])
		appear := func(where string, names ...string) {
			t.Helper()
			for _, name := range []string{"husk", "parched", "zombie_villager", "bogged", "cave_spider", "stray", "frostbite"} {
				if !b.has(key.MC(name)) {
					continue
				}
				k, does := b.kinds[b.Types.ID(key.MC(name))], false
				for n := range 200 {
					does = does || k.spawns(w, dice(n), at)
				}
				equal(t, name+" "+where, does, slices.Contains(names, name))
			}
		}
		appear("under the sky", "husk", "parched", "zombie_villager", "bogged", "cave_spider", "stray", "frostbite")
		for i := range c.Sec {
			if err := c.SetLevels(world.Sky, i, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
		}
		appear("below a roof", "zombie_villager", "bogged", "cave_spider")
		if !b.has("minecraft:frostbite") {
			return
		}
		if !c.SetBiome(0, 64, 0, b.data.ID(biomes, "minecraft:ice_caves")) {
			t.Fatal("no caves of ice")
		}
		appear("in a cave of ice", "zombie_villager", "bogged", "cave_spider", "stray", "frostbite")
		b.rooms[0].gloom.blocks = 15 // others may appear in the light of lamps
		for i := range c.Sec {
			if err := c.SetLevels(world.Glow, i, world.Uniform(true)); err != nil {
				t.Fatal(err)
			}
		}
		b.rooms[0].gloom.least, b.rooms[0].gloom.most = 15, 15
		appear("next to a lamp", "zombie_villager", "bogged", "cave_spider")
	})
}

func TestWitherSkeletonsCrossLava(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	costs := &b.kinds[b.Types.ID("minecraft:wither_skeleton")].costs
	equal(t, "cost of lava", costs[path.Lava], float32(8))
	equal(t, "cost for others", b.kinds[b.Types.ID("minecraft:skeleton")].costs[path.Lava], float32(-1))
}

// TestToldJobs of zombie villagers: clients hear of those from a file, but not of one that somebody has just drawn.
func TestToldJobs(t *testing.T) {
	inUndeadLabs(t, "zombie_villager", func(t *testing.T, b *lab) {
		job, final := b.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA"), b.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA_FINALIZED")
		if final == entity.NoSlot {
			return
		}
		told := func(what string, e *entity.Entity, want, settled bool) {
			t.Helper()
			equal(t, what, [2]bool{e.Meta[job] != nil, e.Meta[final] == any(true)}, [2]bool{want, settled})
		}
		loads := func(c *nbt.Compound) *entity.Entity {
			e, err := b.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			return e
		}
		bare := func() *nbt.Compound {
			return nbt.NewCompound().Put("id", "minecraft:zombie_villager").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}))
		}
		plain := bare().Put("VillagerData", nbt.NewCompound().Put("profession", "minecraft:farmer"))
		told("nothing is known of it", loads(bare()), false, false)
		told("its job is known", loads(plain.Clone()), true, true)
		told("its job is known, but not settled", loads(plain.PutBool(deadSettled, false)), true, true)
		e := b.Spawn(b.level, b.Types.ID("minecraft:zombie_villager"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
		told("it was born", e, false, true)
		told("it comes back", loads(b.Save(e)), true, true)
		if err := b.Rewrite(e, b.Save(e).Put("CustomName", "Bob")); err != nil {
			t.Fatal(err)
		}
		told("it gets a name", e, false, true)
		x := e.Logic.(*Mob).Nature.(*deadVillager)
		other := b.data.ID(professions, "minecraft:farmer")
		if x.Job == other {
			other = b.data.ID(professions, "minecraft:mason")
		}
		c := b.Save(e)
		about, _ := c.Compound("VillagerData")
		if err := b.Rewrite(e, c.Put("VillagerData", about.Put("profession", string(b.data.Reg[professions].Key(other))))); err != nil {
			t.Fatal(err)
		}
		told("it gets another job", e, true, true)

		jobs := map[registry.ID]bool{}
		for range 60 {
			jobs[loads(bare()).Logic.(*Mob).Nature.(*deadVillager).Job] = true
		}
		if len(jobs) < 5 {
			t.Errorf("those of files without a job have %d jobs", len(jobs))
		}
		b.exit(e, entity.Discarded)
		e, m := b.put("zombie_villager", 0.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("iron_sword", 1))
		SetDropChance(e, MainHand, 2)
		m.Nature.(*deadVillager).Left = 1
		b.pass(1)
		cured, sword := b.of("villager"), b.of("item")
		if len(cured) != 1 || len(sword) != 1 {
			t.Fatalf("%d villagers and %d items after a cure", len(cured), len(sword))
		}
		equal(t, "a cured one has its job for good", cured[0].Meta[b.Types.Slot("Villager", "DATA_VILLAGER_DATA_FINALIZED")], any(true))
		kept, _ := b.Save(cured[0]).Bool(deadSettled)
		equal(t, "in its file", kept, true)
		equal(t, "place of its sword", sword[0].Body.Pos.Y, 64.0)
		equal(t, "ticks until it can be picked up", sword[0].Logic.(*Item).Delay, int32(pickedAfter))
	})
}

// TestBallsOfFrostbites: they fly at 1.6 blocks per tick, and higher by 0.12 blocks for each block to the target.
func TestBallsOfFrostbites(t *testing.T) {
	inUndeadLabs(t, "frostbite", func(t *testing.T, b *lab) {
		const throws, far = 400, 12
		p, _ := b.join("Anna", 0.5+far, 64, 0.5)
		e, m := b.put("frostbite", 0.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("ice_ball", 1))
		heard := b.undeadWitness()
		var sum geom.Vec3
		fast := 0.0
		for range throws {
			frostThrowsBall(b.Entities, e, m, &deed{other: p.ID})
			v := heard.shots[len(heard.shots)-1].Body.Vel
			sum, fast = plus(sum, v), fast+math.Sqrt(v.X*v.X+v.Y*v.Y+v.Z*v.Z)/throws
		}
		if math.Abs(fast-1.6) > 0.03 {
			t.Errorf("%v blocks per tick", fast)
		}
		rise := (float64(p.Body.Size.Height)/3 - float64(m.eyes) + mouthGap) / far
		if lob := sum.Y/sum.X - rise; math.Abs(lob-0.12) > 0.01 {
			t.Errorf("aims %v blocks higher for each block", lob)
		}
	})
}

func TestStruckSpidersGoOnInTheLight(t *testing.T) {
	inUndeadLabs(t, "cave_spider", func(t *testing.T, b *lab) {
		b.sunlight()
		b.env.Sky.(*testSky).darkness = 0
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for range 30 {
			b.SetHealth(p.Entity, 20)
			e, _ := b.put("cave_spider", 9.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
			b.until("it bites", 400, func() bool { return p.Health < 20 })
			b.exit(e, entity.Discarded)
			b.ClearEffects(p.Entity, ByUnknown)
			b.pass(20)
		}
	})
}

// TestKillingBlows give their effects to the mobs that die of them, too.
func TestKillingBlows(t *testing.T) {
	for kind, effect := range map[string]string{"husk": "hunger", "wither_skeleton": "wither", "cave_spider": "poison", "bogged": "poison"} {
		inUndeadLabs(t, kind, func(t *testing.T, b *lab) {
			victim, o := b.put("cow", 0.5, 64, 1.5)
			o.Still = true
			b.SetHealth(victim, 1)
			if kind == "bogged" {
				at := victim.Body.Pos
				at.Y += 3
				b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), Item: b.potion("tipped_arrow", effect), At: at, Way: geom.Vec3{Y: -1}, Force: 1})
				b.pass(5)
			} else {
				e, m := b.put(kind, 0.5, 64, 0.5)
				m.Still = true
				strikes(b.Entities, e, m, &deed{other: victim.ID})
			}
			equal(t, "it dies of "+kind, o.Dead(), true)
			equal(t, "with "+effect, b.undeadAiling(victim, effect) > 0, true)
			if effect == "poison" && b.AddEffect(victim, Effect{ID: b.effect("speed"), Ticks: 100}, ByOrder, nil) {
				t.Error("a dead mob gets an effect by a command")
			}
		})
	}
}
