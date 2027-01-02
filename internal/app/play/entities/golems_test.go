package entities

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// newGolemField is newPackLab with its blocks in the world model, in one biome.
func newGolemField(t *testing.T, version string, sky *testSky, biome key.Key) *lab {
	b, _ := newGolemWorld(t, version, sky, biome)
	return b
}

func newGolemWorld(t *testing.T, version string, sky *testSky, biome key.Key) (*lab, world.Slots) {
	t.Helper()
	b := newPackLab(t, version, sky)
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-3); x < 3; x++ {
		for z := int32(-3); z < 3; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			for i := range int32(16 * 16 * 16) {
				if !c.SetBiome(i&15, 64+i>>8, i>>4&15, b.data.ID(biomes, biome)) {
					t.Fatalf("no biome %s", biome)
				}
			}
			if err := w.Add(c); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.place(-48, 63, -48, 47, 63, 47, "grass_block")
	b.light(64)
	return b, arena
}

func (b *lab) names(list []registry.ID) (names []string) {
	for _, id := range list {
		names = append(names, b.data.Entities[id].Class)
	}
	return names
}

func inEveryVersion(t *testing.T, f func(t *testing.T, version string)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) { f(t, v) })
	}
}

func TestGolemPrey(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		var prey [2][]string
		for i, name := range []string{"iron_golem", "snow_golem"} {
			_, m := b.put(name, 0.5, 64, 0.5)
			th := thought{w: &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}, m: m}
			for k := range b.data.Entities {
				if !b.Types.Info(registry.ID(k)).Is("Mob") {
					continue
				}
				e := b.newMob(registry.ID(k), geom.Vec3{X: 3.5, Y: 64, Z: 0.5})
				b.enter(e, b.level)
				th.e, th.b = b.of(name)[0], &b.of(name)[0].Body
				m.mind.target = 0
				for range 40 * snowGolemOdds {
					if m.kind.hunts[len(m.kind.hunts)-1].begin(&th) {
						prey[i] = append(prey[i], b.data.Entities[k].Class)
						break
					}
				}
				b.exit(e, entity.Discarded)
			}
		}
		for _, x := range []string{"Ghast", "SulfurCube", "ZombieNautilus", "CamelHusk", "ZombieHorse", "Cow", "Villager", "IronGolem", "SnowGolem"} {
			if slices.Contains(prey[0], x) || slices.Contains(prey[1], x) {
				t.Errorf("a golem hunts %s", x)
			}
		}
		for _, x := range []string{"Zombie", "Husk", "Skeleton", "Spider", "Slime", "Phantom", "Hoglin", "Shulker", "Enderman", "Witch", "Blaze"} {
			if !slices.Contains(prey[0], x) || !slices.Contains(prey[1], x) {
				t.Errorf("a golem does not hunt %s", x)
			}
		}
		equal(t, "creepers", [2]bool{slices.Contains(prey[0], "Creeper"), slices.Contains(prey[1], "Creeper")}, [2]bool{false, true})
		equal(t, "prey of snow golems", len(prey[1]), len(prey[0])+1)
	})
}

func TestGolemsFollowOnALead(t *testing.T) {
	for _, name := range []string{"iron_golem", "snow_golem", "copper_golem"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put(name, 6, 64, 0.5)
		equal(t, name+" is on a lead", b.Lead(e, p.Entity), true)
		b.until(name+" is with the player", 60, func() bool { return flat(e, p.Entity) < 4.2 })
	}
}

// golemShears asks somebody who changes something meanwhile.
type golemShears struct {
	Quiet
	asks func() bool
}

func (x golemShears) Shearing(*entity.Entity, *Shears) bool { return x.asks() }

// TestGolemsAskBeforeShearing changes something while somebody is asked. Nothing falls down then.
func TestGolemsAskBeforeShearing(t *testing.T) {
	for _, name := range []string{"snow_golem", "copper_golem"} {
		for i, what := range []string{"refused", "removed", "taken off"} {
			b := newPackLab(t, "26.4.1", &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Gear[Saddle] = b.stack("poppy", 1)
			b.env.Listener = golemShears{asks: func() bool {
				switch i {
				case 0:
					return false
				case 1:
					b.exit(e, entity.Discarded)
				case 2:
					if m.Gear[Saddle] = (item.Stack{}); name == "snow_golem" {
						m.Nature.(*SnowGolem).Pumpkin = false
					}
				}
				return true
			}}
			b.holdsNow(p, "shears", 1)
			equal(t, name+" "+what, b.Interact(p, e, Touch{}), false)
			equal(t, "drops", len(b.dropped()), 0)
		}
	}
}

func TestGolemsPanic(t *testing.T) {
	for _, name := range []string{"copper_golem", "wandering_trader"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.put(name, 0.5, 64, 0.5)
		b.Hurt(e, b.Damage(mobAttack), 1)
		b.pass(4)
		equal(t, name+" runs", len(m.mind.way) > 0, true)
	}
}

// --- iron golems --------------------------------------------------------------------------------------------------------

func TestIronGolemBlows(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		least, most := float32(math.Inf(1)), float32(0)
		for range 10000 {
			x := b.hitsFor(e, m, nil)
			least, most = min(least, x), max(most, x)
		}
		equal(t, "damage", [2]float32{least, most}, [2]float32{7.5, 21.5})
		equal(t, "each one is seen", b.shown("START_ATTACKING"), 10000)

		cow, x := b.put("cow", 1.5, 64, 0.5)
		x.SetBase(b.known.maxHealth, 1000)
		b.SetHealth(cow, 1000)
		b.pass(2)
		b.quiet()
		b.SetTarget(e, cow, AimByPlugin)
		b.until("it hits", 100, func() bool { return x.Health < 1000 })
		if lost := 1000 - x.Health; lost < 7.5 || lost > 21.5 {
			t.Errorf("a cow lost %v", lost)
		}
		equal(t, "sound", b.heard("minecraft:entity.iron_golem.attack"), 1)
		if cow.Body.Vel.Y < ironGolemLift-0.08 { // it stood on the ground before
			t.Errorf("thrown up by %v", cow.Body.Vel.Y)
		}
		x.SetBase(b.known.steadiness, 1)
		edit(cow, func(b *entity.Body) { b.Vel = geom.Vec3{} })
		m.kind.hit(b.Entities, e, m, cow)
		equal(t, "a steady one is not", cow.Body.Vel, geom.Vec3{})
	})
}

func TestIronGolemAnger(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, built := range []bool{false, true} {
			b := newPackLab(t, v, &testSky{})
			var now int64
			b.env.Clock = func(*tick.Level) int64 { return now }
			p, _ := b.join("Anna", 4.5, 64, 0.5)
			e, m := b.put("iron_golem", 0.5, 64, 0.5)
			x := m.Nature.(*IronGolem)
			x.Built = built
			x.show(b.Entities, e)
			equal(t, "flag", e.Meta[b.Types.Slot("IronGolem", "DATA_FLAGS_ID")], any(int8(len(map[bool][]int{true: {1}}[built]))))
			b.Hurt(e, Source{Type: b.Damage(thrown).Type, By: p.Entity}, 0)
			b.pass(3)
			equal(t, "hunts who has hit it", TargetOf(e) == p.ID, !built)
			equal(t, "is angry", x.raging(now), !built)
			if built {
				b.pass(blameTicks)
				wolf, _ := b.put("wolf", 8.5, 64, 0.5)
				b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: wolf}, 1)
				b.pass(3)
				equal(t, "hunts the wolf", TargetOf(e), wolf.ID)
				continue
			}
			if x.Until < now+ironGolemRage || x.Until > now+ironGolemRage+ironGolemRageMore {
				t.Errorf("angry until %d", x.Until)
			}
			saved := b.again(e)
			at, _ := saved.Get("angry_at")
			who, _ := entity.ReadUUID(at)
			until, _ := saved.Int64("anger_end_time")
			equal(t, "saved anger", who, p.UUID)
			equal(t, "saved end", until, x.Until)

			m.mind.target, m.mind.hunts = 0, 0
			b.pass(3)
			equal(t, "goes on", TargetOf(e), p.ID)
			m.mind.target, m.mind.hunts = 0, 0
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 60.5, Y: 64, Z: 0.5}})
			b.pass(3)
			equal(t, "too far away", TargetOf(e), entity.ID(0))
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 4.5, Y: 64, Z: 0.5}})
			b.blocks.Fill(2, 64, -9, 2, 69, 9, "stone")
			b.pass(3)
			equal(t, "behind a wall", TargetOf(e), entity.ID(0))
			b.blocks.Fill(2, 64, -9, 2, 69, 9, "air")
			m.mind.target, m.mind.hunts, now = 0, 0, x.Until
			b.pass(3)
			equal(t, "until it calms down", TargetOf(e), entity.ID(0))
			equal(t, "and forgets", x.Until, calm)

			b.Hurt(e, Source{Type: b.Damage(thrown).Type, By: p.Entity}, 0)
			b.pass(3)
			b.rules.off["minecraft:forgive_dead_players"] = true
			b.Kill(p.Entity)
			b.pass(3)
			equal(t, "forgives nobody", x.raging(now), true)
			b.rules.off["minecraft:forgive_dead_players"] = false
			b.pass(3)
			equal(t, "forgives the dead", x.Until, calm)
		}
	})
}

func TestIronGolemUniversalAnger(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Clock = func(*tick.Level) int64 { return 5 }
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	q, _ := b.join("Bela", 3.5, 64, 0.5)
	for _, on := range []bool{false, true} {
		b.rules.off["minecraft:universal_anger"] = !on
		e, _ := b.put("iron_golem", 0.5, 64, 0.5)
		b.Hurt(e, Source{Type: b.Damage(thrown).Type, By: p.Entity}, 0)
		b.until("it hunts somebody", 90, func() bool { return TargetOf(e) != 0 })
		b.pass(1)
		saved := b.again(e)
		b.exit(e, entity.Unloaded)
		e, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		b.enter(e, b.level)
		b.pass(3)
		equal(t, "whom it hunts", TargetOf(e), map[bool]entity.ID{false: p.ID, true: q.ID}[on])
		b.exit(e, entity.Discarded)
	}
}

func TestIronGolemsAvengeVillagers(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		beside, near := geom.Vec3{X: 0.5, Y: 64, Z: 3.5}, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}
		for _, c := range []struct {
			name             string
			villager, player geom.Vec3
			points           int32
			change           func(b *lab, p *Player, golem *IronGolem)
			want             bool
		}{
			{"the worst that a kill does", beside, near, 25, nil, true},
			{"-100", beside, near, 20, nil, true},
			{"-95", beside, near, 19, nil, false},
			{"built by a player", beside, near, 20, func(_ *lab, _ *Player, x *IronGolem) { x.Built = true }, false},
			{"villager at the border", geom.Vec3{X: 0.5, Y: 64, Z: 11.4}, near, 20, nil, true},
			{"villager outside", geom.Vec3{X: 0.5, Y: 64, Z: 11.6}, near, 20, nil, false},
			{"player at the border", beside, geom.Vec3{X: 11.1, Y: 64, Z: 0.5}, 20, nil, true},
			{"player outside", beside, geom.Vec3{X: 11.3, Y: 64, Z: 0.5}, 20, nil, false},
			{"creative player", beside, near, 20, func(b *lab, p *Player, _ *IronGolem) { b.SetMode(p, Creative) }, false},
			{"invisible player close by", beside, geom.Vec3{X: 4.8, Y: 64, Z: 0.5}, 20, func(b *lab, p *Player, _ *IronGolem) {
				b.AddEffect(p.Entity, Effect{ID: b.effect("invisibility"), Ticks: 100}, ByUnknown, nil)
			}, true},
			{"invisible player", beside, near, 20, func(b *lab, p *Player, _ *IronGolem) {
				b.AddEffect(p.Entity, Effect{ID: b.effect("invisibility"), Ticks: 100}, ByUnknown, nil)
			}, false},
			{"wall before the villager", beside, near, 20, func(b *lab, _ *Player, _ *IronGolem) { b.blocks.Fill(-9, 64, 2, 9, 69, 2, "stone") }, false},
			{"wall before the player", beside, near, 20, func(b *lab, _ *Player, _ *IronGolem) { b.blocks.Fill(3, 64, -9, 3, 69, 9, "stone") }, false},
		} {
			b := newPackLab(t, v, &testSky{})
			p, _ := b.join("Anna", c.player.X, c.player.Y, c.player.Z)
			golem, m := b.put("iron_golem", 0.5, 64, 0.5)
			villager, x := b.put("villager", c.villager.X, c.villager.Y, c.villager.Z)
			x.Still = true
			villagerIn(villager).notes(p.UUID, hasKilled, c.points)
			if c.change != nil {
				c.change(b, p, m.Nature.(*IronGolem))
			}
			b.pass(3)
			equal(t, c.name, TargetOf(golem) == p.ID, c.want)
			equal(t, c.name+": anger", m.Nature.(*IronGolem).At == p.UUID, c.want)
		}
	})
}

// TestIronGolemsLookForPlayersFirst has many villagers who hate somebody. While that one is far away they cost nothing.
func TestIronGolemsLookForPlayersFirst(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 85.5, 64, 0.5)
	q, _ := b.join("Bela", 5.5, 64, 2.5)
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	for i := range 20 {
		v, _ := b.put("villager", 0.5+float64(i%5), 64, 0.5+float64(i/5))
		villagerIn(v).notes(p.UUID, hasKilled, 25)
	}
	avenges, th := m.kind.hunts[0], b.shoreThought(e)
	b.SetMode(q, Creative)
	equal(t, "memory for a look without players", testing.AllocsPerRun(10, func() { avenges.begin(th) }), 0)
	b.SetMode(q, Survival)
	b.look(b.rooms[0])
	equal(t, "hunts somebody whom nobody hates", avenges.begin(th), false)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 0.5}})
	b.look(b.rooms[0])
	equal(t, "hunts whom all hate", avenges.begin(th) && m.mind.target == p.ID, true)
}

func TestIronGolemsStayAngry(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	now := int64(5)
	b.env.Clock = func(*tick.Level) int64 { return now }
	b.join("Anna", 0.5, 64, 20.5)
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	x := m.Nature.(*IronGolem)
	husk, _ := b.put("husk", 9.5, 64, 0.5)
	b.until("it hunts the husk", 100, func() bool { return TargetOf(e) == husk.ID })
	now += 1000
	b.pass(1)
	equal(t, "at whom", x.At, husk.UUID)
	if x.Until < now+ironGolemRage || x.Until > now+ironGolemRage+ironGolemRageMore {
		t.Errorf("angry until %d at %d", x.Until, now)
	}
	b.Kill(husk)
	b.pass(4)
	equal(t, "after the death of the husk", x.Until, calm)
}

// TestWhomIronGolemsForget hides somebody from an iron golem that cannot walk, behind a wall or far away.
func TestWhomIronGolemsForget(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		anna, _ := b.join("Anna", 0.5, 64, -20.5)
		villager, x := b.put("villager", 0.5, 64, 3.5)
		x.Still = true
		villagerIn(villager).notes(anna.UUID, hasKilled, 25)
		for _, c := range []struct {
			foe  string // a cow only because it has hit the golem
			wall bool
			at   float64
			want bool
		}{
			{"husk", true, 5.5, true}, {"pillager", true, 5.5, true}, {"husk", false, 15.5, true}, {"husk", false, 17.5, false},
			{"cow", true, 5.5, false}, {"player", true, 5.5, true}, {"player", false, 60.5, true},
		} {
			golem, m := b.put("iron_golem", 0.5, 64, 0.5)
			m.SetBase(b.known.speed, 0)
			foe := anna.Entity
			if c.foe != "player" {
				foe, x = b.put(c.foe, 5.5, 64, 0.5)
				x.Still = true
			} else {
				b.Move(foe, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 0.5}})
			}
			if c.foe == "cow" {
				b.Hurt(golem, Source{Type: b.Damage(mobAttack).Type, By: foe}, 1)
			}
			b.until("it hunts a "+c.foe, 200, func() bool { return TargetOf(golem) == foe.ID })
			if c.wall {
				b.blocks.Fill(3, 64, -9, 3, 69, 9, "stone")
			}
			b.Move(foe, Place{Level: b.level, Pos: geom.Vec3{X: c.at, Y: 64, Z: 0.5}})
			b.pass(2*longMemory + 4)
			equal(t, fmt.Sprintf("hunts a %s at %v, behind a wall %v", c.foe, c.at, c.wall), TargetOf(golem) == foe.ID, c.want)
			b.blocks.Fill(3, 64, -9, 3, 69, 9, "air")
			b.exit(golem, entity.Discarded)
			if foe != anna.Entity {
				b.exit(foe, entity.Discarded)
			}
		}
	})
}

func TestIronGolemBumps(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	th := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
	for _, x := range []struct {
		name string
		want bool
	}{{"cow", false}, {"creeper", false}, {"dying zombie", false}, {"zombie", true}} {
		name, dying := strings.CutPrefix(x.name, "dying ")
		o, _ := b.put(name, 0.6, 64, 0.5)
		if dying {
			b.Kill(o)
		}
		for range 100 * ironGolemBumpOdds {
			if m.kind.act(&th); len(m.deeds) > 0 {
				break
			}
		}
		b.carryOut(b.level, e.ID)
		equal(t, x.name, TargetOf(e) == o.ID, x.want)
		b.exit(o, entity.Discarded)
	}
}

func TestIronGolemMending(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		b.holdsNow(p, "iron_ingot", 3)
		equal(t, "full health", b.Interact(p, e, Touch{}), false)
		equal(t, "ingots", p.Inventory.Get(p.Held).Count, 3)
		b.SetHealth(e, 60)
		equal(t, "mends", b.Interact(p, e, Touch{}), true)
		equal(t, "health", m.Health, 60+ironGolemIngot)
		equal(t, "ingots after that", p.Inventory.Get(p.Held).Count, 2)
		equal(t, "sound", b.heard("minecraft:entity.iron_golem.repair"), 1)
	})
}

func TestIronGolemCracks(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		for _, x := range []struct {
			health float32
			want   int
		}{{75, 0}, {74, 1}, {50, 0}, {49, 1}, {30, 0}, {25, 0}, {24, 1}, {10, 0}} {
			b.quiet()
			m.pause = 0
			b.Hurt(e, b.Damage(anything), m.Health-x.health)
			equal(t, "health", m.Health, x.health)
			if got := b.heard("minecraft:entity.iron_golem.damage"); got != x.want {
				t.Errorf("%d cracks at %v, want %d", got, x.health, x.want)
			}
		}
		b.SetHealth(e, 100)
		b.pass(1)
		b.quiet()
		m.pause = 0
		b.Hurt(e, b.Damage(anything), 30)
		equal(t, "cracks again after mending", b.heard("minecraft:entity.iron_golem.damage"), 1)
		again, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		b.quiet()
		b.enter(again, b.level)
		b.Hurt(again, b.Damage(anything), 1)
		equal(t, "old cracks are silent", b.heard("minecraft:entity.iron_golem.damage"), 0)
	})
}

func TestIronGolemNeverDrownsOrFalls(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(-3, 58, -3, 3, 63, 3, "water")
		b.blocks.Fill(-3, 57, -3, 3, 57, 3, "stone")
		for _, name := range []string{"iron_golem", "copper_golem"} {
			e, m := b.put(name, 0.5, 75, 0.5)
			b.pass(fullAir + 200)
			equal(t, name+" is unhurt", m.Health, float32(m.Value(b.known.maxHealth)))
			b.exit(e, entity.Discarded)
		}
	})
}

func TestIronGolemGift(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		sky := &testSky{}
		b := newPackLab(t, v, sky)
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		x, at := m.Nature.(*IronGolem), slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.rank == 5 && g.each })
		g := &m.kind.goals[at]
		begins := func(tries int) bool {
			b.look(b.rooms[0])
			th := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
			for range tries {
				if g.begin(&th) {
					return true
				}
			}
			return false
		}
		const often = 20 * ironGolemGiftOdds
		equal(t, "to nobody", begins(often), false)
		child, _ := b.put("villager", 2.5, 64, 0.5)
		b.SetGrowth(child, -1000)
		equal(t, "to a child", begins(often), true)
		b.exit(child, entity.Discarded)
		m.deeds = nil
		friend, y := b.put("copper_golem", 2.5, 64, 0.5)
		y.Still = true
		sky.darkness = night
		equal(t, "at night", begins(often), false)
		home := b.level.Dim.Type
		sky.darkness, b.level.Dim.Type = 0, b.data.ID("minecraft:dimension_type", "minecraft:the_nether")
		equal(t, "where it is never day", begins(often), false)
		b.level.Dim.Type = home
		sky.raining, m.mind.target = true, friend.ID
		equal(t, "while it hunts", begins(often), false)
		m.mind.target = 0
		if !begins(often) {
			t.Fatal("never offers a poppy")
		}
		equal(t, "whom", x.friend, friend.ID)
		m.mind.goals |= 1 << at
		stroll := goalOf(t, m, "golem_random_stroll_in_village")
		stroll.begin = func(*thought) bool { return false }
		b.pass(ironGolemGiftTicks - 10)
		equal(t, "offers", [2]int{b.shown("OFFER_FLOWER"), b.shown("STOP_OFFER_FLOWER")}, [2]int{1, 0})
		equal(t, "nothing yet", y.Gear[Saddle].Count, 0)
		b.pass(20)
		equal(t, "stops", b.shown("STOP_OFFER_FLOWER"), 1)
		equal(t, "wears a poppy", b.isItem(y.Gear[Saddle], "minecraft:poppy"), true)
		ironGolemStops(b.Entities, e, m, &deed{other: friend.ID})
		equal(t, "keeps it", len(b.dropped()), 0)
		adult, z := b.put("villager", 20.5, 64, 0.5)
		ironGolemStops(b.Entities, e, m, &deed{other: adult.ID})
		equal(t, "a villager only looks", z.Gear[Saddle].Count, 0)
		b.exit(adult, entity.Discarded)
		b.quiet()

		b.rearm(friend, y, Saddle, item.Stack{})
		b.settles(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		if !begins(often) {
			t.Fatal("offers no other poppy")
		}
		m.mind.goals |= 1 << at
		b.pass(100)
		b.Hurt(e, b.Damage(anything), 1)
		b.pass(3)
		equal(t, "a hit ends it", b.shown("STOP_OFFER_FLOWER"), 1)
		equal(t, "without a gift", y.Gear[Saddle].Count, 0)

		b.exit(e, entity.Discarded)
		e, m = b.put("iron_golem", 0.5, 64, 0.5)
		if !begins(often) {
			t.Fatal("another one offers no poppy")
		}
		m.mind.goals |= 1 << at
		b.pass(50)
		b.quiet()
		stroll.begin = func(*thought) bool { return true }
		b.pass(4)
		equal(t, "a stroll ends it", b.shown("STOP_OFFER_FLOWER"), 1)
		b.exit(friend, entity.Discarded)
		for away, want := range map[float64]bool{5.5: true, 6.5: false} {
			o, _ := b.put("villager", 0.5+away, 64, 0.5)
			equal(t, "to somebody so many blocks away", begins(often), want)
			b.exit(o, entity.Discarded)
		}
	})
}

// --- snow golems --------------------------------------------------------------------------------------------------------

func TestSnowGolemMelts(t *testing.T) {
	type place struct {
		biome, dimension key.Key
		rain, fireproof  bool
		hurt             bool
	}
	const plains, overworld, nether key.Key = "minecraft:plains", "minecraft:overworld", "minecraft:the_nether"
	places := []place{
		{plains, overworld, false, false, false}, {"minecraft:snowy_plains", overworld, false, false, false}, {plains, overworld, true, false, true},
		{plains, overworld, true, true, true}, {"minecraft:desert", overworld, false, false, true}, {"minecraft:desert", overworld, false, true, false},
		{"minecraft:savanna", overworld, false, false, true}, {"minecraft:badlands", overworld, false, false, true},
		{"minecraft:nether_wastes", nether, false, false, true}, {"minecraft:nether_wastes", nether, false, true, false},
	}
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, x := range places {
			b := newGolemField(t, v, &testSky{raining: x.rain}, x.biome)
			b.level.Dim.Type = b.data.ID("minecraft:dimension_type", x.dimension)
			e, m := b.put("snow_golem", 0.5, 64, 0.5)
			if x.fireproof {
				b.afflict(e, "fire_resistance", 0, 1000)
			}
			_, idle := b.put("snow_golem", 3.5, 64, 0.5)
			idle.Still = true
			b.pass(25)
			if hurt := m.Health < 4; hurt != x.hurt {
				t.Errorf("%+v: hurt %v", x, hurt)
			}
			if hurt := idle.Health < 4; !x.fireproof && hurt != x.hurt {
				t.Errorf("%+v: hurt without a will %v", x, hurt)
			}
		}
		warm := newGolemField(t, v, &testSky{}, "minecraft:desert")
		heard := listens(warm)
		melting, _ := warm.put("snow_golem", 0.5, 64, 0.5)
		equal(t, "the heat", heard.first(warm, "the heat", melting), hitNote{manner: Melted})
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		e, m := b.put("snow_golem", 0.5, 64, 0.5)
		b.douse(b.rooms[0], e, &Projectile{flight: &flight{}}, []Splash{{Entity: e}}, b.Damage(magic))
		equal(t, "a splash of water hurts", m.Health < 4, true)
		m.pause = 0
		b.SetHealth(e, 4)
		b.place(-1, 64, -1, 1, 64, 1, "water")
		b.pass(2)
		equal(t, "water hurts", m.Health < 4, true)
	})
}

func TestSnowGolemTrail(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, griefs := range []bool{true, false} {
			b := newGolemField(t, v, &testSky{}, "minecraft:plains")
			b.rules.off["minecraft:mob_griefing"] = !griefs
			b.place(0, 63, 0, 0, 63, 0, "ice")
			b.place(0, 64, 1, 0, 64, 1, "short_grass")
			b.place(1, 63, 1, 1, 63, 1, "honey_block")
			e, m := b.put("snow_golem", 0.9, 64, 0.9)
			b.look(b.rooms[0])
			m.kind.ever(&thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body})
			equal(t, "has something to do", len(m.deeds) > 0, griefs)
			b.carryOut(b.level, e.ID)
			var left []string
			for _, p := range []geom.BlockPos{{X: 0, Y: 64, Z: 0}, {X: 1, Y: 64, Z: 0}, {X: 0, Y: 64, Z: 1}, {X: 1, Y: 64, Z: 1}} {
				state, _ := b.level.Blocks.Get(p)
				left = append(left, string(b.data.BlockOf(state).Key))
			}
			want := []string{"minecraft:air", "minecraft:snow", "minecraft:short_grass", "minecraft:snow"}
			if !griefs {
				want[1], want[3] = want[0], want[0]
			}
			if !slices.Equal(left, want) {
				t.Errorf("mob_griefing %v: %v", griefs, left)
			}
			for x, still := range map[int32]bool{-6: false, 6: true} {
				_, m := b.put("snow_golem", float64(x)+0.5, 64, 0.5)
				m.Still = still
				b.pass(1)
				state, _ := b.level.Blocks.Get(geom.BlockPos{X: x, Y: 64})
				equal(t, fmt.Sprintf("snow after the first tick, without a will %v", still), string(b.data.BlockOf(state).Key), want[1])
				b.place(x, 64, 0, x, 64, 0, "air")
				b.pass(1)
				state, _ = b.level.Blocks.Get(geom.BlockPos{X: x, Y: 64})
				equal(t, fmt.Sprintf("snow again in the next one, without a will %v", still), string(b.data.BlockOf(state).Key), want[1])
			}
		}
	})
}

func TestSnowGolemShearing(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.put("snow_golem", 0.5, 64, 0.5)
		m.Still = true
		slot := b.Types.Slot("SnowGolem", "DATA_PUMPKIN_ID")
		b.holdsNow(p, "shears", 1)
		equal(t, "head", e.Meta[slot], any(int8(snowGolemHead)))
		equal(t, "sheared", b.Interact(p, e, Touch{}), true)
		equal(t, "pumpkins", b.dropped()["minecraft:carved_pumpkin"], 1)
		equal(t, "sound", b.heard("minecraft:entity.snow_golem.shear"), 1)
		equal(t, "face", e.Meta[slot], any(int8(0)))
		equal(t, "sheared twice", b.Interact(p, e, Touch{}), false)
		equal(t, "still one pumpkin", b.dropped()["minecraft:carved_pumpkin"], 1)
		saved := b.again(e)
		on, known := saved.Bool("Pumpkin")
		equal(t, "saved", [2]bool{on, known}, [2]bool{false, true})
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "face when loaded", again.Meta[slot], any(int8(0)))
	})
}

func TestSnowGolemThrows(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		b.mindless("blaze")
		e, _ := b.put("snow_golem", 0.5, 64, 0.5)
		blaze, x := b.put("blaze", 7.5, 64, 0.5)
		x.Still = true
		was := x.Health
		b.until("the blaze is hurt", 400, func() bool { return x.Health < was })
		equal(t, "damage", was-x.Health, snowOnBlaze)
		b.quiet()
		x.Invulnerable = false
		x.SetBase(b.known.maxHealth, 1000)
		b.SetHealth(blaze, 1000)
		b.pass(200)
		equal(t, "one each second", b.heard("minecraft:entity.snow_golem.shoot"), 200/snowGolemPause)
		if far := flat(e, blaze); far < 4 || far > snowGolemReach {
			t.Errorf("it is %v blocks away", far)
		}
	})
}

func TestSnowGolemThrowsFarWhenStuck(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	b.place(-1, 64, -1, 1, 64, 1, "oak_fence")
	b.place(0, 64, 0, 0, 64, 0, "air")
	b.put("snow_golem", 0.5, 64, 0.5)
	_, x := b.put("blaze", 13.5, 64, 0.5)
	x.Still = true
	b.until("it throws", 400, func() bool { return b.heard("minecraft:entity.snow_golem.shoot") > 0 })
	b.place(3, 64, -20, 3, 70, 20, "stone")
	b.quiet()
	b.pass(100)
	equal(t, "through a wall", b.heard("minecraft:entity.snow_golem.shoot"), 0)
}

func TestSnowballsPushPlayers(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, client := b.join("Anna", 4.5, 64, 0.5)
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
		was := p.Health
		b.until("it lands", 20, func() bool { return len(b.of("snowball")) == 0 })
		push, _ := last[*out.EntityVelocity](client.got)
		equal(t, "pushed", push != nil && push.Vel.X > 0.1, b.has("minecraft:frostbite"))
		equal(t, "health", p.Health, was)

		b.Hurt(p.Entity, b.Damage(anything), 1)
		b.pass(1)
		client.got = nil
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
		b.until("another one lands", 9, func() bool { return len(b.of("snowball")) == 0 })
		_, pushed := last[*out.EntityVelocity](client.got)
		equal(t, "pushed right after a hit", pushed, false)

		b.pass(hurtPause)
		b.env.Listener, client.got = &harms{refuses: true}, nil
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
		b.until("one that a listener refuses lands", 20, func() bool { return len(b.of("snowball")) == 0 })
		_, pushed = last[*out.EntityVelocity](client.got)
		equal(t, "pushed against the will of a listener", pushed, false)

		b.env.Listener = Quiet{}
		p.Abilities.Invulnerable = true
		client.got = nil
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
		b.until("the last one lands", 20, func() bool { return len(b.of("snowball")) == 0 })
		_, pushed = last[*out.EntityVelocity](client.got)
		equal(t, "pushed in creative mode", pushed, false)
	})
}

// --- copper golems ------------------------------------------------------------------------------------------------------

// testChests keeps items at places. Each may refuse something.
type testChests struct {
	struckGround
	t       testing.TB
	slots   map[geom.BlockPos][]item.Stack
	users   map[geom.BlockPos]entity.ID
	opened  []geom.BlockPos
	refuses func() bool
	asks    func()        // while it opens and while a slot changes
	named   *nbt.Compound // the last statue
}

func (*testChests) Kindle(*tick.Level, geom.BlockPos, *entity.Entity) {}

func (c *testChests) SetEntityData(_ *tick.Level, _ geom.BlockPos, data *nbt.Compound) bool {
	c.named = data
	return true
}

func (c *testChests) no() bool { return c.refuses != nil && c.refuses() }

func (c *testChests) OpenChest(_ *tick.Level, at geom.BlockPos, by *entity.Entity, open bool) bool {
	user, used := c.users[at]
	if !open {
		if user != by.ID {
			c.t.Errorf("%d closes the chest of %d", by.ID, user)
		}
		delete(c.users, at)
		return true
	}
	if used || c.slots[at] == nil || c.no() {
		return false
	}
	c.users[at], c.opened = by.ID, append(c.opened, at)
	if c.asks != nil {
		c.asks()
	}
	return true
}

func (c *testChests) ChestTaken(_ *tick.Level, at geom.BlockPos, by *entity.Entity) bool {
	user, used := c.users[at]
	return used && user != by.ID
}

func (c *testChests) ChestSlots(_ *tick.Level, at geom.BlockPos) int { return len(c.slots[at]) }

func (c *testChests) ChestSlot(_ *tick.Level, at geom.BlockPos, slot int) item.Stack {
	return c.slots[at][slot]
}

func (c *testChests) SwapChestSlot(_ *tick.Level, at geom.BlockPos, slot int, was, now item.Stack) bool {
	if c.slots[at][slot] != was || c.no() {
		return false
	}
	c.slots[at][slot] = now
	if c.asks != nil {
		c.asks()
	}
	return true
}

func (c *testChests) count(at geom.BlockPos) (n int32) {
	for _, st := range c.slots[at] {
		n += st.Count
	}
	return n
}

func (b *lab) testChests() *testChests {
	c := &testChests{t: b.t, slots: map[geom.BlockPos][]item.Stack{}, users: map[geom.BlockPos]entity.ID{}}
	b.SetFeeling(c)
	return c
}

func (b *lab) chest(c *testChests, name string, x, y, z int32, list ...item.Stack) geom.BlockPos {
	at := geom.BlockPos{X: x, Y: y, Z: z}
	b.place(x, y, z, x, y, z, name)
	c.slots[at] = append(list, make([]item.Stack, 27-len(list))...)
	return at
}

// TestCopperGolemChangedAtAChest changes a golem at work, as commands and plugins do.
func TestCopperGolemChangedAtAChest(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		c := b.testChests()
		from := b.chest(c, "copper_chest", 5, 64, 0, b.stack("cobblestone", 40))
		to := b.chest(c, "chest", -6, 64, -5)
		e, _ := b.put("copper_golem", 0.5, 64, 0.5)
		change := func() {
			if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
				t.Fatal(err)
			}
		}
		for _, at := range []geom.BlockPos{from, to} {
			b.until("it opens a chest", 1000, func() bool { return c.users[at] == e.ID })
			change()
			b.pass(3)
			equal(t, "seen at work", e.Logic.(*Mob).Nature.(*CopperGolem).state != copperGolemIdle, true)
			change()
			b.pass(copperGolemStays)
			equal(t, "still open", c.users[at], entity.ID(0))
			equal(t, "carried", [2]int32{c.count(from), c.count(to)}, [2]int32{40 - copperGolemMost, map[bool]int32{at == to: copperGolemMost}[true]})
		}
	})
}

func TestCopperGolemCarries(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		c := b.testChests()
		from := b.chest(c, "copper_chest", 5, 64, 0, item.Stack{}, b.stack("cobblestone", 40))
		other := b.chest(c, "chest", -4, 64, 2, b.stack("dirt", 1))
		to := b.chest(c, "trapped_chest", -6, 64, -5, b.stack("dirt", 64), b.stack("cobblestone", 60))
		_, m := b.put("copper_golem", 0.5, 64, 0.5)
		b.until("it takes something", 400, func() bool { return m.Gear[MainHand].Count > 0 })
		equal(t, "at once", m.Gear[MainHand].Count, copperGolemMost)
		equal(t, "left", c.count(from), 40-copperGolemMost)
		equal(t, "seen", m.Nature.(*CopperGolem).state, copperGolemIdle)
		equal(t, "sound", b.heard("minecraft:entity.copper_golem.no_item_get"), 1)
		equal(t, "shut at once", c.users[from], entity.ID(0))
		b.until("everything is there", 4000, func() bool { return c.count(to) == 64+60+40 })
		equal(t, "the frontmost slots", [2]int32{c.slots[to][1].Count, c.slots[to][2].Count}, [2]int32{64, 36})
		equal(t, "nothing else", [2]int32{c.count(from), c.count(other)}, [2]int32{0, 1})
		equal(t, "sounds", [2]int{b.heard("minecraft:entity.copper_golem.item_drop"), b.heard("minecraft:entity.copper_golem.item_no_drop")}, [2]int{3, 3})
		b.pass(10)
		equal(t, "all are shut", len(c.users), 0)
		equal(t, "seen at last", m.Nature.(*CopperGolem).state, copperGolemIdle)
	})
}

func TestCopperGolemPausesAfterTenChests(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		c := b.testChests()
		for i := range int32(11) {
			b.chest(c, "waxed_exposed_copper_chest", 2*i-10, 64, 3)
		}
		_, m := b.put("copper_golem", 0.5, 64, 0.5)
		x, start := m.Nature.(*CopperGolem), 0
		x.wait = 0
		b.until("it has been at some", 3000, func() bool {
			if start == 0 && len(c.opened) > 0 {
				start = 1
				b.pass(copperGolemStays - 5)
				equal(t, "stays", len(c.users), 1)
				b.pass(10)
			}
			return x.wait > 0
		})
		equal(t, "chests", len(c.opened), copperGolemTries)
		seen := map[geom.BlockPos]bool{}
		for _, at := range c.opened {
			seen[at] = true
		}
		equal(t, "different ones", len(seen), copperGolemTries)
		b.pass(copperGolemRests - 5)
		equal(t, "wanders", len(c.opened), copperGolemTries)
		b.until("it tries again", 400, func() bool { return len(c.opened) > copperGolemTries })
	})
}

func TestCopperGolemDoubleChests(t *testing.T) {
	for _, x := range []float64{0.5, 7.5} {
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		c := b.testChests()
		b.chest(c, "copper_chest[facing=south,type=left]", 4, 64, -3)
		b.chest(c, "copper_chest[facing=south,type=right]", 3, 64, -3)
		_, m := b.put("copper_golem", x, 64, 0.5)
		m.Nature.(*CopperGolem).wait = 0
		b.until("it gives up", 1000, func() bool { return m.Nature.(*CopperGolem).wait > 0 })
		equal(t, "visits", len(c.opened), 1)
	}
}

// TestCopperGolemMixesNothing puts an arrow to another one that only has the same type.
func TestCopperGolemMixesNothing(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	at := b.chest(c, "chest", 3, 64, 0, b.potion("tipped_arrow", "swiftness"))
	_, m := b.put("copper_golem", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.potion("tipped_arrow", "healing")
	b.until("its hand is empty", 400, func() bool { return m.Gear[MainHand].Count == 0 })
	equal(t, "slots", [2]int32{c.slots[at][0].Count, c.slots[at][1].Count}, [2]int32{1, 1})
}

func TestCopperGolemOpensDoors(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	b.place(4, 64, -48, 4, 66, 47, "stone")
	b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower]")
	b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper]")
	at := b.chest(c, "copper_chest", 8, 64, 0)
	b.put("copper_golem", 0.5, 64, 0.5)
	b.until("it is at the chest", 400, func() bool { return slices.Contains(c.opened, at) })
}

// TestCopperGolemRides lets a golem in a minecart use a chest, but only one next to it.
func TestCopperGolemRides(t *testing.T) {
	for x, want := range map[int32]int{1: 1, 2: 0} {
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		c := b.testChests()
		b.chest(c, "copper_chest", x, 64, 0)
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		m.Nature.(*CopperGolem).wait = 0
		equal(t, "sits", b.Seat(e, b.launch("minecart", 0.5, 64.0625, 0.5)), true)
		b.until("it is done", 400, func() bool { return m.Nature.(*CopperGolem).wait > 0 })
		equal(t, "opened", len(c.opened), want)
	}
}

func TestCopperGolemInTheAir(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	b.chest(c, "copper_chest", 12, 64, 0)
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	b.until("it is on its way", 100, func() bool { return e.Body.Pos.X > 2 })
	b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{Y: 6})})
	edit(e, func(b *entity.Body) { b.OnGround = false })
	b.pass(5)
	equal(t, "gives up", m.Nature.(*CopperGolem).tried, 0)
	b.until("it is there", 400, func() bool { return len(c.opened) > 0 })
}

func TestCopperGolemReach(t *testing.T) {
	for _, x := range []struct {
		up   int32
		want bool
	}{{-3, false}, {-2, true}, {-1, true}, {0, true}, {1, true}, {2, false}} {
		for _, from := range []float64{0.5, 1.7} {
			b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
			c := b.testChests()
			b.place(2, 60, -1, 4, 63, 1, "stone")
			b.place(3, 60, 0, 3, 63+max(x.up, 0), 0, "stone")
			b.place(3, 64+x.up, 0, 3, 64, 0, "air")
			at := b.chest(c, "copper_chest", 3, 64+x.up, 0)
			_, m := b.put("copper_golem", from, 64, 0.5)
			m.Nature.(*CopperGolem).wait = 0
			b.until("it is done", 1000, func() bool { return m.Nature.(*CopperGolem).wait > 0 })
			if got := slices.Contains(c.opened, at); got != x.want {
				t.Errorf("%d blocks above, from %v: %v", x.up, from, got)
			}
		}
	}
}

// TestCopperGolemsLoseNothing lets several golems and somebody else at the same chests, which refuse now and then.
func TestCopperGolemsLoseNothing(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		c := b.testChests()
		c.refuses = func() bool { return b.rand.IntN(3) == 0 }
		var from, all []geom.BlockPos
		for i := range int32(3) {
			from = append(from, b.chest(c, "copper_chest", 4*i-4, 64, 6, b.stack("cobblestone", 30), b.stack("dirt", 50), b.stack("iron_sword", 1)))
		}
		all = append(all, from...)
		for i := range int32(4) {
			all = append(all, b.chest(c, "chest", 4*i-6, 64, -6))
		}
		var golems []*Mob
		for i := range 4 {
			_, m := b.put("copper_golem", float64(i)*2-3, 64, 0.5)
			golems = append(golems, m)
		}
		total := func() (n int32) {
			for _, at := range all {
				n += c.count(at)
			}
			for _, m := range golems {
				n += m.Gear[MainHand].Count
			}
			for _, k := range b.dropped() {
				n += k
			}
			return n
		}
		want, moved := total(), int32(0)
		for n := range 4000 {
			b.pass(1)
			if got := total(); got != want {
				t.Fatalf("%d items after %d ticks, want %d", got, n, want)
			}
			if n%50 == 0 {
				at := from[b.rand.IntN(len(from))]
				i, j := b.rand.IntN(5), b.rand.IntN(5)
				c.slots[at][i], c.slots[at][j] = c.slots[at][j], c.slots[at][i]
			}
		}
		for _, at := range all[len(from):] {
			moved += c.count(at)
		}
		if moved < 40 {
			t.Errorf("only %d items were moved", moved)
		}
	})
}

// TestCopperGolemInterrupted changes something while a golem is at a chest. The chest keeps what is in it.
func TestCopperGolemInterrupted(t *testing.T) {
	for name, x := range map[string]struct {
		full bool // whether the golem holds something at first
		do   func(b *lab, e *entity.Entity, m *Mob, at geom.BlockPos)
	}{
		"its hand is emptied": {true, func(b *lab, e *entity.Entity, m *Mob, _ geom.BlockPos) { b.rearm(e, m, MainHand, item.Stack{}) }},
		"its hand is filled": {false, func(b *lab, e *entity.Entity, m *Mob, _ geom.BlockPos) {
			b.equip(e, m, MainHand, b.stack("diamond", 5))
		}},
		"it is moved away": {false, func(b *lab, e *entity.Entity, _ *Mob, _ geom.BlockPos) {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: -40.5, Y: 64, Z: 0.5}})
		}},
		"the chest is another one": {false, func(b *lab, _ *entity.Entity, _ *Mob, at geom.BlockPos) {
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "chest")
		}},
	} {
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		c := b.testChests()
		kind := "copper_chest"
		if x.full {
			kind = "chest"
		}
		at := b.chest(c, kind, 3, 64, 0, b.stack("diamond", 20))
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		if x.full {
			m.Gear[MainHand] = b.stack("diamond", 5)
		}
		b.until("it is there", 400, func() bool { return len(c.users) > 0 })
		x.do(b, e, m, at)
		b.pass(copperGolemStays + 5)
		equal(t, name+": items", c.count(at), 20)
		equal(t, name+": users", len(c.users), 0)
	}
}

// TestCopperGolemAsked changes something while a chest asks others. No item is lost or doubled.
func TestCopperGolemAsked(t *testing.T) {
	for i := range 8 {
		full, opens, dies := i&1 != 0, i&2 != 0, i&4 != 0
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		c := b.testChests()
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		var at geom.BlockPos
		want := int32(copperGolemMost)
		if full {
			at = b.chest(c, "chest", 3, 64, 0)
			b.equip(e, m, MainHand, b.stack("diamond", copperGolemMost))
		} else {
			at = b.chest(c, "copper_chest", 3, 64, 0, b.stack("diamond", copperGolemMost))
		}
		if full && !dies {
			want = 0 // somebody else has them
		}
		c.asks = func() {
			if opens != (m.Nature.(*CopperGolem).opened == 0) {
				return
			}
			if c.asks = nil; dies {
				b.Kill(e)
				return
			}
			m.Gear[MainHand] = item.Stack{}
			b.equip(e, m, MainHand, b.stack("stick", 1))
		}
		b.pass(200)
		got := b.dropped()["minecraft:diamond"]
		for _, st := range c.slots[at] {
			if b.isItem(st, "minecraft:diamond") {
				got += st.Count
			}
		}
		if alive(e) && b.isItem(m.Gear[MainHand], "minecraft:diamond") {
			got += m.Gear[MainHand].Count
		}
		if opens && dies {
			equal(t, "a dead one does nothing", m.Nature.(*CopperGolem).state, copperGolemIdle)
		}
		if got != want || c.asks != nil {
			t.Errorf("full %v, opens %v, dies %v: %d items, want %d", full, opens, dies, got, want)
		}
	}
}

func TestCopperGolemGivesUpWhatIsOutOfReach(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	b.chest(c, "copper_chest", 20, 64, 0)
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	post, y := b.put("cow", -3.5, 64, 0.5)
	y.Still = true
	y.SetBase(b.known.steadiness, 1)
	equal(t, "tied", b.Lead(e, post), true)
	b.until("it gives up", 2000, func() bool { return m.Nature.(*CopperGolem).wait > 0 })
}

func TestCopperGolemInAnotherLevel(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	at := b.chest(c, "copper_chest", 3, 64, 0, b.stack("diamond", 20))
	e, _ := b.put("copper_golem", 0.5, 64, 0.5)
	b.until("it is there", 400, func() bool { return len(c.users) > 0 })
	b.pass(1)
	other := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains").level
	other.Index, other.Dim.Key = 1, "minecraft:the_end"
	b.AddLevel(other)
	state, _ := b.level.Blocks.Get(at)
	other.Blocks.Set(at, state)
	c.users[at] = 1 << 20 // somebody there
	e = b.Move(e, Place{Level: other, Pos: e.Body.Pos})
	b.pass(copperGolemStays + 5)
	equal(t, "items", c.count(at), 20)
	equal(t, "empty hand", e.Logic.(*Mob).Gear[MainHand].Count, 0)
}

func TestCopperGolemWithoutChests(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	b.place(3, 64, 0, 3, 64, 0, "copper_chest")
	b.join("Anna", 2.5, 64, 5.5)
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	from := e.Body.Pos
	b.until("it wanders", 2000, func() bool { return between(from, e.Body.Pos) > 9 })
	equal(t, "calm", m.Nature.(*CopperGolem).state, copperGolemIdle)
}

func TestCopperGolemAges(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		x := m.Nature.(*CopperGolem)
		b.pass(1)
		if x.Older < now+copperGolemAge || x.Older > now+copperGolemAge+copperGolemAgeMore {
			t.Fatalf("gets older at %d", x.Older)
		}
		for weather, name := range copperGolemWeathers {
			equal(t, "weather", int(x.Weather), weather)
			equal(t, "seen", e.Meta[b.Types.Slot("CopperGolem", "DATA_WEATHER_STATE")], any(uint8(weather)))
			b.quiet()
			b.call(e, "hurt")
			kind := map[int]string{2: "_weathered", 3: "_oxidized"}[weather]
			equal(t, "voice when "+name, b.heard(key.Key("minecraft:entity.copper_golem"+kind+".hurt")), 1)
			if weather == copperGolemOxidized {
				break
			}
			now = x.Older - 2
			b.pass(1)
			equal(t, "not yet", int(x.Weather), weather)
			// Time goes on while nobody is there.
			saved := b.again(e)
			got, _ := saved.String("weather_state")
			equal(t, "saved", got, name)
			b.exit(e, entity.Unloaded)
			now += 3
			var err error
			if e, err = b.Load(saved); err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(e, b.level); err != nil {
				t.Fatal(err)
			}
			m = e.Logic.(*Mob)
			x = m.Nature.(*CopperGolem)
			b.pass(1)
		}
		e, m = b.put("copper_golem", 4.5, 64, 0.5)
		x = m.Nature.(*CopperGolem)
		x.Older = copperGolemWaxed
		now += 10 * copperGolemAge
		b.pass(5)
		equal(t, "waxed", [2]int64{int64(x.Weather), x.Older}, [2]int64{0, copperGolemWaxed})
		_, m = b.put("copper_golem", 8.5, 64, 0.5)
		x = m.Nature.(*CopperGolem)
		m.Still, x.Older = true, now
		b.pass(1)
		equal(t, "weather without a will", int(x.Weather), 1)
	})
}

func TestCopperGolemBecomesAStatue(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, x := range []struct {
			on    string
			waxed bool
			want  bool
		}{{"air", false, true}, {"air", true, false}, {"oak_slab", false, false}, {"water", false, false}} {
			b := newPackLab(t, v, &testSky{})
			e, m := b.put("copper_golem", 0.5, 64, 0.5)
			b.blocks.Put(0, 64, 0, x.on)
			c := b.testChests()
			rusty := text.Plain("Rusty")
			e.Set(b.known.customName, &rusty)
			g := m.Nature.(*CopperGolem)
			g.Weather, m.Gear[MainHand], m.Gear[Saddle], m.Gear[Head] = copperGolemOxidized, b.stack("cobblestone", 7), b.stack("poppy", 1), b.stack("iron_helmet", 1)
			SetDropChance(e, MainHand, alwaysDropped)
			SetDropChance(e, Saddle, 1)
			if x.waxed {
				g.Older = copperGolemWaxed
			}
			equal(t, "free", b.copperGolemFree(b.rooms[0], &e.Body), x.on == "air")
			copperGolemSets(b.Entities, e, m, nil)
			equal(t, x.on+" makes a statue", !alive(e), x.want)
			state, _ := b.level.Blocks.Get(geom.BlockPos{Y: 64})
			block := b.data.BlockOf(state)
			equal(t, "statue", block.Key == "minecraft:oxidized_copper_golem_statue", x.want)
			if !x.want {
				continue
			}
			parts, _ := c.named.Compound("components")
			name, _ := parts.Get("minecraft:custom_name")
			equal(t, "name", nbt.Equal(name, rusty.Value), true)
			equal(t, "sound", b.heard("minecraft:entity.copper_golem_become_statue"), 1)
			left := b.dropped()
			equal(t, "drops", [3]int32{left["minecraft:cobblestone"], left["minecraft:poppy"], left["minecraft:iron_helmet"]}, [3]int32{7, 0, 0})
		}
		b := newPackLab(t, v, &testSky{})
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		m.Nature.(*CopperGolem).Weather = copperGolemOxidized
		b.until("it stands still", 3000, func() bool { return !alive(e) })

		poses := map[string]bool{}
		for i := range 40 {
			b.blocks.Put(0, 64, 0, "air")
			e, m := b.put("copper_golem", 0.5, 64, 0.5)
			edit(e, func(b *entity.Body) { b.Rot.Yaw = float32(90*i) + 2 })
			m.Nature.(*CopperGolem).Weather = copperGolemOxidized
			copperGolemSets(b.Entities, e, m, nil)
			state, _ := b.level.Blocks.Get(geom.BlockPos{Y: 64})
			front, _ := b.data.BlockOf(state).Value(state, "facing")
			equal(t, "looks", front, []string{"south", "west", "north", "east"}[i%4])
			pose, _ := b.data.BlockOf(state).Value(state, "copper_golem_pose")
			poses[pose] = true
		}
		equal(t, "poses", len(poses), 4)
	})
}

// golemGround removes a golem as soon as it becomes a statue.
type golemGround struct {
	Ground
	removes func()
}

func (g golemGround) Change(*tick.Level, geom.BlockPos, registry.State) bool {
	g.removes()
	return true
}

func TestCopperGolemGoneBeforeItIsAStatue(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	m.Nature.(*CopperGolem).Weather, m.Gear[MainHand] = copperGolemOxidized, b.stack("cobblestone", 7)
	SetDropChance(e, MainHand, alwaysDropped)
	b.env.Ground = golemGround{removes: func() { b.exit(e, entity.Discarded) }}
	copperGolemSets(b.Entities, e, m, nil)
	equal(t, "drops", len(b.dropped()), 0)
}

func TestCopperGolemClicks(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		x := m.Nature.(*CopperGolem)
		use := func(name string, n int32) bool {
			if b.quiet(); n == 0 {
				p.Inventory.Set(p.Held, item.Stack{})
			} else {
				b.holdsNow(p, name, n)
			}
			return b.Interact(p, e, Touch{})
		}
		equal(t, "an empty hand", use("", 0), false)
		m.Gear[MainHand], m.Gear[Saddle] = b.stack("cobblestone", 7), b.stack("poppy", 1)
		equal(t, "a full hand", use("stick", 1), false)
		equal(t, "the other hand", b.Interact(p, e, Touch{Off: true}), false)
		equal(t, "takes", use("", 0), true)
		equal(t, "it falls", b.dropped()["minecraft:cobblestone"], 7)
		equal(t, "gone", m.Gear[MainHand].Count, 0)
		equal(t, "shears", use("shears", 1), true)
		equal(t, "poppy", b.dropped()["minecraft:poppy"], 1)
		equal(t, "sound of the shears", b.heard("minecraft:entity.copper_golem.shear"), 1)
		equal(t, "shears again", use("shears", 1), false)
		m.Gear[Saddle] = b.stack("stone", 1)
		equal(t, "shears at something else", use("shears", 1), false)

		x.Weather = 1
		x.show(b.Entities, e)
		equal(t, "honeycomb", use("honeycomb", 2), true)
		equal(t, "used up", p.Inventory.Get(p.Held).Count, 1)
		equal(t, "waxed", x.Older, copperGolemWaxed)
		equal(t, "one can hear that", b.heard("minecraft:item.honeycomb.wax_on") == 0, b.data.LevelEvents[copperGolemWaxHeard].Number != 0)
		equal(t, "more honeycomb", use("honeycomb", 2), false)
		equal(t, "scrapes the wax", use("iron_axe", 1), true)
		equal(t, "sound of the wax", b.heard("minecraft:item.axe.wax_off"), 1)
		equal(t, "the axe wears off", p.Inventory.Get(p.Held) != b.stack("iron_axe", 1), true)
		equal(t, "as old as before", [2]int64{int64(x.Weather), x.Older}, [2]int64{1, copperGolemUnset})
		equal(t, "scrapes", use("iron_axe", 1), true)
		equal(t, "sound of scraping", b.heard("minecraft:item.axe.scrape"), 1)
		equal(t, "who it comes from", b.voice(t, "item.axe.scrape"), int32(e.ID))
		equal(t, "younger", e.Meta[b.Types.Slot("CopperGolem", "DATA_WEATHER_STATE")], any(uint8(0)))
		equal(t, "nothing left", use("iron_axe", 1), false)
	})
}

func TestLightningBrightensCopperGolems(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.SetFeeling(&struckGround{})
		var golems []*CopperGolem
		want := [][2]int64{{1, copperGolemUnset}, {1, copperGolemUnset}, {0, 5000}, {0, copperGolemWaxed}}
		if b.has("minecraft:frostbite") {
			want[1] = [2]int64{2, copperGolemWaxed}
		}
		for i, x := range [][2]int64{{2, 5000}, {2, copperGolemWaxed}, {0, 5000}, {0, copperGolemWaxed}} {
			_, m := b.put("copper_golem", float64(i)-0.5, 64, 0.5)
			golem := m.Nature.(*CopperGolem)
			golem.Weather, golem.Older = uint8(x[0]), x[1]
			golems = append(golems, golem)
		}
		b.Flash(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, ByWeather, false, nil)
		b.pass(60)
		for i, x := range golems {
			equal(t, []string{"without wax", "waxed", "new", "new with wax"}[i], [2]int64{int64(x.Weather), x.Older}, want[i])
		}
	})
}

// --- wandering traders --------------------------------------------------------------------------------------------------

func TestTraderOffers(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		for range 20 {
			e, m := b.put("wandering_trader", 0.5, 64, 0.5)
			b.holdsNow(p, "stone", 1)
			equal(t, "opens", b.Interact(p, e, Touch{}), true)
			x := m.Nature.(*Trader)
			offers := x.Trader.Offers
			if len(offers) != 9 {
				t.Fatalf("%d offers", len(offers))
			}
			seen := map[[3]registry.ID]bool{}
			for i, o := range offers {
				equal(t, "it pays", b.isItem(o.Result, "minecraft:emerald"), i < 2)
				seen[[3]registry.ID{o.First.Item, o.Second.Item, o.Result.Item}] = true
			}
			if len(seen) < 8 { // some items, such as potions, only differ in their components
				t.Errorf("%d different offers", len(seen))
			}
			equal(t, "level", [2]int32{x.Trader.Level, int32(len(map[bool][]int{true: {1}}[x.Trader.Villager]))}, [2]int32{1, 0})
			for i := range offers {
				offers[i].Uses++
				x.Trader.Traded(&offers[i], true)
				b.pass(1)
			}
			equal(t, "learns nothing", x.Trader.XP, 0)
			b.quiet()
			b.call(e, "ambient")
			equal(t, "calls", b.heard("minecraft:entity.wandering_trader.trade"), 1)
			b.EndTrade(p, e)
			b.call(e, "ambient")
			equal(t, "calls again", b.heard("minecraft:entity.wandering_trader.ambient"), 1)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestTraderLeaves(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.put("wandering_trader", 0.5, 64, 0.5)
		stays, _ := b.put("wandering_trader", 9.5, 64, 0.5)
		x := m.Nature.(*Trader)
		x.Leaves, m.Stays = 100, true
		b.pass(40)
		equal(t, "trades", b.Trade(p, e), true)
		b.pass(30)
		equal(t, "waits meanwhile", x.Leaves, 60)
		b.EndTrade(p, e)
		b.pass(59)
		equal(t, "is there", alive(e), true)
		equal(t, "never vanishes", stays.Logic.(*Mob).remains(stays), true)
		b.pass(1)
		equal(t, "is gone", alive(e), false)
		equal(t, "the other one", alive(stays), true)
	})
}

func TestTraderForgetsCustomers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, m := b.put("wandering_trader", 0.5, 64, 0.5)
	m.Nature.(*Trader).Leaves = 50
	equal(t, "trades", b.Trade(p, e), true)
	b.Leave(p)
	b.until("it leaves", 60, func() bool { return !alive(e) })
}

func TestTraderWithoutOffers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, m := b.put("wandering_trader", 0.5, 64, 0.5)
	b.SetOffers(e, nil)
	b.audience.near = nil
	equal(t, "it takes the click", b.Interact(p, e, Touch{}), true)
	equal(t, "it shakes its head", m.mind.pout, 0)
	equal(t, "it says no", len(b.soundsOf("entity.wandering_trader.no")), 0)
}

func TestTraderWatchesOthers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	_, m := b.put("wandering_trader", 0.5, 64, 0.5)
	b.mindless("cow")
	cow, _ := b.put("cow", 4.5, 64, 0.5)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
	b.until("it looks at the cow", 2000, func() bool { return m.mind.watch == cow.ID })
}

func TestTraderDrinksNothingWithoutASky(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.level.Dim.SkyLight = false
	_, m := b.put("wandering_trader", 0.5, 64, 0.5)
	b.pass(5)
	equal(t, "hand", m.Gear[MainHand].Count, 0)
}

func TestTraderDrinks(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		sky := &testSky{}
		b := newPackLab(t, v, sky)
		e, m := b.put("wandering_trader", 0.5, 64, 0.5)
		b.pass(50)
		equal(t, "by day", m.Gear[MainHand].Count, 0)
		sky.darkness = night
		b.until("it holds a potion", 5, func() bool { return b.isItem(m.Gear[MainHand], "minecraft:potion") })
		b.pass(traderQuiet - 2)
		equal(t, "one hears nothing yet", b.heard("minecraft:entity.wandering_trader.drink_potion"), 0)
		equal(t, "drinks", e.Flag(b.known.living, usesItem), true)
		b.until("its cup is empty", traderDrinksFor, func() bool { return b.heard("minecraft:entity.wandering_trader.disappeared") > 0 })
		equal(t, "hidden", e.Flag(b.known.flags, flagInvisible), true)
		equal(t, "sounds", [2]int{b.heard("minecraft:entity.wandering_trader.drink_potion"), b.heard("minecraft:entity.wandering_trader.disappeared")}, [2]int{7, 1})
		equal(t, "drinks another one", [2]bool{b.isItem(m.Gear[MainHand], "minecraft:potion"), e.Flag(b.known.living, usesItem)}, [2]bool{true, true})
		b.pass(traderDrinksFor)
		equal(t, "sounds of both", [2]int{b.heard("minecraft:entity.wandering_trader.drink_potion"), b.heard("minecraft:entity.wandering_trader.disappeared")}, [2]int{14, 2})
		equal(t, "holds the empty bottle", b.isItem(m.Gear[MainHand], "minecraft:glass_bottle"), true)
		b.pass(1)
		if left := m.Effects()[0].Ticks; left < 3590 || left > 3600 {
			t.Errorf("hidden for %d ticks", left)
		}
		equal(t, "empty hand", [2]bool{m.Gear[MainHand].Count == 0, e.Flag(b.known.living, usesItem)}, [2]bool{true, false})
		b.pass(100)
		equal(t, "drinks no more", b.heard("minecraft:entity.wandering_trader.disappeared"), 2)
		sky.darkness = 0
		b.pass(5)
		equal(t, "holds milk", b.isItem(m.Gear[MainHand], traderMilk), true)
		b.pass(traderDrinksFor + 2)
		equal(t, "seen again", e.Flag(b.known.flags, flagInvisible), false)
		equal(t, "sounds of milk", [2]bool{b.heard("minecraft:entity.wandering_trader.drink_milk") > 3, b.heard("minecraft:entity.wandering_trader.reappeared") == 1}, [2]bool{true, true})

		sky.darkness = night
		b.pass(5)
		b.equip(e, m, MainHand, b.stack("iron_sword", 1))
		b.pass(traderDrinksFor + 2)
		equal(t, "keeps what it was given", b.isItem(m.Gear[MainHand], "minecraft:iron_sword"), true)
		equal(t, "drinks nothing", [2]bool{e.Flag(b.known.living, usesItem), e.Flag(b.known.flags, flagInvisible)}, [2]bool{})
	})
}

// TestTraderLosesNothingToItsDrink: a thirsty trader drinks first and takes what lies there afterwards, as on the official server.
func TestTraderLosesNothingToItsDrink(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{darkness: night})
		e, m := b.put("wandering_trader", 0.5, 64, 0.5)
		e.Extra.PutBool(mayGather, true)
		b.drop("quartz", 3, 0.5, 64, 0.5)
		b.until("it holds a potion", 5, func() bool { return b.isItem(m.Gear[MainHand], "minecraft:potion") })
		equal(t, "on the ground", len(b.of("item")), 1)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 9.5}})
		b.pass(2*traderDrinksFor + 5)
		b.Move(e, Place{Level: b.level, Pos: b.of("item")[0].Body.Pos})
		b.pass(2)
		equal(t, "takes it afterwards", m.Gear[MainHand], b.stack("quartz", 3))

		m.Nature.(*Trader).sips = traderDrinksFor
		traderRaises(b.Entities, e, m, &deed{})
		equal(t, "got something before it drank", m.Gear[MainHand], b.stack("quartz", 3))
		equal(t, "drinks nothing", [2]bool{m.Nature.(*Trader).sips >= 0, e.Flag(b.known.living, usesItem)}, [2]bool{})
	})
}

func TestTraderFears(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		var feared []registry.ID
		ok := b.kinds[b.Types.ID("minecraft:wandering_trader")] != nil
		equal(t, "known", ok, true)
		want := []string{"Drowned", "Evoker", "Frostbite", "Husk", "Illusioner", "Pillager", "Vex", "Vindicator", "Zoglin", "Zombie", "ZombieVillager", "ZombifiedPiglin"}
		e, m := b.put("wandering_trader", 0.5, 64, 0.5)
		shuns := m.kind.goals[slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.rank == 1 && g.uses == walks })]
		for k := range b.data.Entities {
			if info := b.Types.Info(registry.ID(k)); !info.Is("Mob") || k == int(e.Type) {
				continue
			}
			o := b.newMob(registry.ID(k), geom.Vec3{X: 3.5, Y: 64, Z: 0.5})
			b.enter(o, b.level)
			b.until("it had a chance", 20, func() bool { return e.Body.OnGround })
			for range 100 {
				if m.mind.way, m.mind.at = nil, 0; b.begins(e, m, &shuns) {
					feared = append(feared, registry.ID(k))
					break
				}
			}
			b.exit(o, entity.Discarded)
		}
		if !b.has("minecraft:frostbite") {
			want = slices.DeleteFunc(want, func(x string) bool { return x == "Frostbite" })
		}
		got := b.names(feared)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("it fears %v, want %v", got, want)
		}
	})
}

func (b *lab) begins(e *entity.Entity, m *Mob, g *goal) bool {
	r := b.rooms[0]
	b.look(r)
	w := &b.workers[0]
	w.enter(b.Entities, r)
	return g.begin(&thought{w: w, e: e, m: m, b: &e.Next})
}

// TestTraderGoesWhereItWants has the time that a trader of the official server takes.
func TestTraderGoesWhereItWants(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		e, m := b.put("wandering_trader", -20.5, 64, 0.5)
		m.Nature.(*Trader).Goal = &geom.BlockPos{X: 15, Y: 64, Z: 4}
		if n := b.until("it is there", 4000, func() bool { return math.Hypot(e.Body.Pos.X-15.5, e.Body.Pos.Z-4.5) <= traderNear }); n < 240 || n > 330 {
			t.Errorf("it goes 34 blocks in %d ticks", n)
		}
		b.pass(4)
		equal(t, "it forgets the place", m.Nature.(*Trader).Goal == nil, true)
		m.Nature.(*Trader).Goal = &geom.BlockPos{X: -20, Y: 64}
		b.pass(20)
		b.Hurt(e, Source{Type: b.Damage("minecraft:on_fire").Type}, 1)
		b.pass(4)
		equal(t, "it forgets the place when it runs", m.Nature.(*Trader).Goal == nil, true)
	})
}

// TestTraderStaysAroundItsHome has traders of the official server: one that came by itself has a home, one that was summoned has none.
func TestTraderStaysAroundItsHome(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 5.5, 64, 0.5)
		b.place(-48, 40, -48, 48, 62, 48, "stone")
		for _, c := range []struct {
			what        string
			home        geom.BlockPos
			reach       int32
			least, most float64 // blocks to the side of its home that it gets away
			hurt        bool
		}{
			{"with a home", geom.BlockPos{Y: 64}, 16, 10, 17, false},
			{"with a small home", geom.BlockPos{Y: 64}, 4, 1, 5, false},
			{"with a small home, hurt", geom.BlockPos{Y: 64}, 4, 1, 5, true},
			{"with a home below", geom.BlockPos{Y: 52}, 16, 5, 11.6, false},
			{"with a home far below", geom.BlockPos{Y: 44}, 16, 3, 9, false},
			{"without a home", geom.BlockPos{Y: 64}, -1, 20, 200, false},
		} {
			e, m := b.put("wandering_trader", 0.5, 64, 0.5)
			x, far := m.Nature.(*Trader), 0.0
			x.Goal, x.Home, x.reach = &geom.BlockPos{Y: 64}, c.home, c.reach
			for i := range 6000 {
				b.pass(1)
				if c.hurt && i%100 == 0 {
					m.Health = 20
					b.Hurt(e, Source{Type: b.Damage("minecraft:cactus").Type}, 1)
				}
				far = max(far, math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5))
			}
			if far < c.least || far > c.most {
				t.Errorf("a trader %s gets %.1f blocks away, want %v to %v", c.what, far, c.least, c.most)
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("wandering_trader", 30.5, 64, 0.5)
		m.Nature.(*Trader).Home, m.Nature.(*Trader).reach = geom.BlockPos{Y: 64}, 16
		walks, went := 0, false
		n := b.until("it is home again", 1200, func() bool {
			if m.mind.at < len(m.mind.way) != went {
				went = !went
				walks += int(switched(went))
			}
			return e.Body.Pos.X <= 16.5
		})
		if n < 90 || n > 600 || walks < 2 {
			t.Errorf("it comes home from 30 blocks away in %d ticks and %d walks", n, walks)
		}
	})
}

// TestTraderWaitsForAWay has places that a trader of the official server cannot reach either: it stands as near as it gets.
func TestTraderWaitsForAWay(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.place(-24, 40, -24, 24, 62, 24, "stone")
		walls := func(name string) {
			b.place(6, 64, -3, 12, 67, 3, name)
			b.place(7, 64, -2, 11, 66, 2, "air")
		}
		walls("stone")
		for _, c := range []struct {
			what string
			goal geom.BlockPos
			near float64
		}{{"below the ground", geom.BlockPos{X: 1, Y: 44}, 1.5}, {"above it", geom.BlockPos{X: 1, Y: 75}, 1.5}, {"behind walls", geom.BlockPos{X: 9, Y: 64}, 5}} {
			e, m := b.put("wandering_trader", -8.5, 64, 0.5)
			m.Nature.(*Trader).Goal = &c.goal
			b.pass(300)
			at, looks := e.Body.Pos, 0
			if far := math.Hypot(at.X-float64(c.goal.X)-0.5, at.Z-float64(c.goal.Z)-0.5); far > c.near {
				t.Errorf("%s: it stands %.1f blocks from there", c.what, far)
			}
			for range 100 {
				b.pass(1)
				if b.workers[0].paths.Looked > 0 {
					looks++
				}
			}
			equal(t, c.what+": it stands still", e.Body.Pos, at)
			equal(t, c.what+": it still wants to go there", m.Nature.(*Trader).Goal != nil, true)
			equal(t, c.what+": looks for a way", looks, 10)
			if c.goal.X == 9 {
				walls("air")
				b.until("it goes on", 14, func() bool { return e.Body.Pos != at })
				b.until("it is there", 100, func() bool { return m.Nature.(*Trader).Goal == nil })
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestTraderEgg(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _ := b.put("wandering_trader", 0.5, 64, 0.5)
		b.holdsNow(p, "wandering_trader_spawn_egg", 1)
		b.Interact(p, e, Touch{})
		equal(t, "traders", len(b.of("wandering_trader")), 1)
		equal(t, "eggs", p.Inventory.Get(p.Held).Count, 1)
		equal(t, "leads", b.canLead(e.Type), false)
	})
}

// TestGolemsAreSaved compares everything that golems and traders have in a file.
func TestGolemsAreSaved(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.env.Clock = func(*tick.Level) int64 { return 10 }
		for name, fields := range map[string]map[string]any{
			"iron_golem":       {"PlayerCreated": int8(1), "anger_end_time": int64(700), "angry_at": []int32{1, 2, 3, 4}},
			"snow_golem":       {"Pumpkin": int8(0)},
			"copper_golem":     {"weather_state": "weathered", "next_weather_age": int64(600000)},
			"wandering_trader": {"DespawnDelay": int32(4000), "wander_target": []int32{5, 64, -7}, "home_pos": []int32{5, 64, -7}, "home_radius": int32(16)},
		} {
			c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}))
			for k, x := range fields {
				c.Put(k, x)
			}
			e, err := b.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			b.again(e)
			e.Extra = nbt.NewCompound()
			saved := b.Save(e)
			for k, want := range fields {
				if got, _ := saved.Get(k); !nbt.Equal(got, want) {
					t.Errorf("%s: %s is %s, want %s", name, k, nbt.Format(got), nbt.Format(want))
				}
			}
		}
		e, _ := b.put("wandering_trader", 0.5, 64, 0.5)
		offers := len(b.Trader(e).Offers)
		again, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "offers", len(b.Trader(again).Offers), offers)
	})
}

// TestGolemsOnAnyNumberOfWorkers runs a crowd at night in the real engine. With -race it finds out what thinks and writes at once.
func TestGolemsOnAnyNumberOfWorkers(t *testing.T) {
	run := func(t *testing.T, workers int) (hash string) {
		b, slots := newGolemWorld(t, "26.4.1", &testSky{darkness: night, raining: true}, "minecraft:plains")
		b.env.Clock = func(*tick.Level) int64 { return 5 }
		c := b.testChests()
		c.refuses = func() bool { return b.rand.IntN(4) == 0 }
		for i := range int32(12) {
			b.chest(c, "copper_chest", 7*i-40, 64, 20, b.stack("cobblestone", 60))
			b.chest(c, "chest", 7*i-40, 64, 12)
		}
		pool := work.NewPool(workers)
		defer pool.Close()
		var skipped atomic.Int64 // so that nobody waits for the next tick
		now := func() time.Duration { return clock.Now() + time.Duration(skipped.Load()) }
		e := tick.New(tick.Options{
			Clock: tick.Clock{Now: now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
			Online: func() int { return 0 }, Log: testLog{t},
		})
		e.AddLevel(b.level)
		b.Install(e, workers)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		names := []string{"iron_golem", "snow_golem", "copper_golem", "wandering_trader", "zombie", "copper_golem", "snow_golem", "blaze"}
		for i := range 160 {
			_, m := b.put(names[i%len(names)], float64(i%16*5)-39.5, 64, float64(i/16*7)-34.5)
			if x, ok := m.Nature.(*IronGolem); ok {
				x.rages(5, 1000, p.Entity)
			}
		}
		done := 0
		e.AddEnd(system{"count", func(*tick.Tick) {
			skipped.Add(int64(tick.Period))
			if done++; done == 300 {
				hash = b.hash()
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(c.opened) < 10 {
			t.Errorf("only %d chests were opened", len(c.opened))
		}
		return hash
	}
	equal(t, "the same", run(t, 8), run(t, 1))
}
