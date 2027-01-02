package entities

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// inEveryPack runs a test in every version that has all of the given types.
func inEveryPack(t *testing.T, sky testSky, f func(t *testing.T, b *lab), types ...string) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			own := sky
			b := newPackLab(t, version, &own)
			for _, name := range types {
				if !b.has(key.MC(name)) {
					t.Skipf("no %s", name)
				}
			}
			f(t, b)
		})
	}
}

func (b *lab) soundsOf(name string) (list []*out.Sound) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.MC(name) {
			list = append(list, x)
		}
	}
	return list
}

func (b *lab) blockIn(x, y, z int32) string {
	state, _ := b.blocks.Get(geom.BlockPos{X: x, Y: y, Z: z})
	return strings.TrimPrefix(string(b.data.AppendState(nil, state)), "minecraft:")
}

func (b *lab) hits(p *Player, e *entity.Entity, points float32) bool {
	return b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, points)
}

// pestMeddler does something of its own whenever it is asked about a being, and counts how often.
type pestMeddler struct {
	Quiet
	does   func(e *entity.Entity) bool
	asked  int
	deaths int
	parts  int32
	why    Shove
}

func (x *pestMeddler) ask(e *entity.Entity) bool { x.asked++; return x.does == nil || x.does(e) }

func (x *pestMeddler) Dying(*entity.Entity, *Death) bool                     { x.deaths++; return true }
func (x *pestMeddler) Teleporting(e *entity.Entity, _ *Place, _ string) bool { return x.ask(e) }
func (x *pestMeddler) Changing(e *entity.Entity, _ geom.BlockPos, _ registry.State) bool {
	return x.ask(e)
}
func (x *pestMeddler) Priming(e *entity.Entity, _ *float32, _ *bool) bool { return x.ask(e) }
func (x *pestMeddler) Shearing(e *entity.Entity, _ *Shears) bool          { return x.ask(e) }
func (x *pestMeddler) Transforming(_ *entity.Entity, into []*entity.Entity, _ string) bool {
	return x.ask(into[0])
}

func (x *pestMeddler) Dividing(_ *entity.Entity, count *int32) bool {
	*count = x.parts
	return true
}

func (x *pestMeddler) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	x.ask(nil)
	return points
}

func (x *pestMeddler) Shoving(_, _ *entity.Entity, why Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	x.why = why
	return push, true
}

// traits are the numbers of a being that its page lists.
func (b *lab) traits(m *Mob) [3]float64 {
	return [3]float64{m.Value(b.known.maxHealth), m.Value(b.known.attackDamage), m.Value(b.known.armor)}
}

var silverfishBlocks = map[string]string{
	"stone": "infested_stone", "cobblestone": "infested_cobblestone", "stone_bricks": "infested_stone_bricks", "mossy_stone_bricks": "infested_mossy_stone_bricks",
	"cracked_stone_bricks": "infested_cracked_stone_bricks", "chiseled_stone_bricks": "infested_chiseled_stone_bricks", "deepslate[axis=x]": "infested_deepslate[axis=x]",
}

func TestSilverfishHide(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		homes := newSilverfishHomes(b.data)
		n := 0
		for _, host := range homes.hosts {
			if host != 0 {
				n++
			}
		}
		equal(t, "states to live in", n, 6+3)
		for host, home := range silverfishBlocks {
			b.blocks.Fill(-1, 63, -1, 1, 63, 1, host)
			e, m := b.put("silverfish", 0.5, 64, 0.5)
			equal(t, "health, attack and armor", b.traits(m), [3]float64{8, 1, 0})
			b.rules.off["minecraft:mob_griefing"] = true
			b.pass(600)
			equal(t, "stays outside", alive(e), true)
			b.rules.off["minecraft:mob_griefing"] = false
			b.audience.watchers = nil
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.until("it hides in "+host, 3000, func() bool { return !alive(e) })
			found := 0
			for x := int32(-1); x <= 1; x++ {
				for z := int32(-1); z <= 1; z++ {
					if b.blockIn(x, 63, z) == home {
						found++
					}
				}
			}
			equal(t, home, found, 1)
			equal(t, "puffs", b.shown("SILVERFISH_MERGE_ANIM"), 1)
		}
	}, "silverfish")
}

// TestPoisonedSilverfishCall waits for the call after the first loss of health, from an even and an odd tick.
func TestPoisonedSilverfishCall(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	var waits []int
	for i := range 2 {
		if i > 0 {
			b.put("cow", 20.5, 64, 0.5) // takes a number, so that the next one thinks in the other ticks
		}
		b.blocks.Put(5, 64, 0, "infested_stone")
		e, m := b.put("silverfish", 0.5, 64, 0.5)
		b.AddEffect(e, Effect{ID: b.effect("poison"), Ticks: 60}, ByUnknown, nil)
		hurt, before := -1, m.Health
		for n := 0; b.blockIn(5, 64, 0) != "air" && n < 60; n++ {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			if b.pass(1); hurt < 0 && m.Health < before {
				hurt = n
			} else if b.blockIn(5, 64, 0) == "air" {
				waits = append(waits, n-hurt)
			}
		}
		for _, o := range b.of("silverfish") {
			b.Vanish(o)
		}
	}
	if slices.Sort(waits); !slices.Equal(waits, []int{18, 19}) {
		t.Errorf("they call after %v ticks, want 18 and 19", waits)
	}
}

// TestMobsAreHurtWhileTheyStand lets mobs without a will stand still in what hurts them.
func TestMobsAreHurtWhileTheyStand(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Put(0, 63, 0, "magma_block")
	b.blocks.Put(8, 64, 0, "cactus")
	for name, x := range map[string]float64{"on magma": 0.5, "in a cactus": 8.5} {
		_, m := b.put("cow", x, 64, 0.5)
		m.Health, m.Dull = 1000, true
		var gaps []int
		for n, last := 0, -1; n < 60; n++ {
			before := m.Health
			if b.pass(1); m.Health < before {
				if last >= 0 {
					gaps = append(gaps, n-last)
				}
				last = n
			}
		}
		if !slices.Equal(gaps, []int{10, 10, 10, 10, 10}) {
			t.Errorf("%s: %v ticks between losses, want 10", name, gaps)
		}
	}
}

func TestSilverfishCallOthers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 3.5)
		b.SetMode(p, Creative)
		far := geom.BlockPos{X: silverfishSide + 1, Y: 65}
		for i, c := range []struct {
			name  string
			hurt  func(e *entity.Entity)
			off   string
			want  string
			comes int
		}{
			{"hit", func(e *entity.Entity) { b.hits(p, e, 1) }, "", "air", 1},
			{"magic", func(e *entity.Entity) { b.Hurt(e, b.Damage(magic), 1) }, "", "air", 1},
			{"fall", func(e *entity.Entity) { b.Hurt(e, b.Damage(Fall), 1) }, "", "infested_stone", 0},
			{"death", func(e *entity.Entity) { b.hits(p, e, 100) }, "", "infested_stone", 0},
			{"no griefing", func(e *entity.Entity) { b.hits(p, e, 1) }, "minecraft:mob_griefing", "stone", 0},
			{"no drops", func(e *entity.Entity) { b.hits(p, e, 1) }, "minecraft:block_drops", "air", 0},
		} {
			at := geom.BlockPos{X: silverfishSide, Y: 64 + silverfishUp, Z: -silverfishSide}
			if i%2 == 1 {
				at = geom.BlockPos{X: -silverfishSide, Y: 64 - silverfishUp, Z: silverfishSide}
			}
			b.blocks.Put(at.X, at.Y, at.Z, "infested_stone")
			b.blocks.Put(far.X, far.Y, far.Z, "infested_stone")
			e, _ := b.put("silverfish", 0.5, 64, 0.5)
			b.rules.off[key.Key(c.off)] = true
			c.hurt(e)
			// It thinks in its first tick, and in every second one from then on.
			for n := range 2*silverfishDelay - 3 {
				if n == silverfishDelay {
					c.hurt(e) // it does not wait longer then
				}
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
				b.pass(1)
			}
			equal(t, c.name+" too early", b.blockIn(at.X, at.Y, at.Z), "infested_stone")
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.pass(2)
			equal(t, c.name, b.blockIn(at.X, at.Y, at.Z), c.want)
			equal(t, c.name+" beyond", b.blockIn(far.X, far.Y, far.Z), "infested_stone")
			list, others := b.of("silverfish"), 0
			for _, o := range list {
				if o != e && o.Body.Pos.X == float64(at.X)+0.5 && o.Body.Pos.Z == float64(at.Z)+0.5 {
					others++
				}
				if alive(o) {
					b.Vanish(o)
				}
			}
			equal(t, c.name+" lets out", others, c.comes)
			b.rules.off[key.Key(c.off)] = false
			b.blocks.Put(at.X, at.Y, at.Z, "air")
		}

		const calls = 300
		came, from := 0, map[geom.BlockPos]bool{}
		for range calls {
			b.blocks.Fill(-4, 67, -4, 4, 67, 4, "infested_stone")
			e, m := b.put("silverfish", 0.5, 64, 0.5)
			silverfishCalls(b.Entities, e, m, nil)
			for _, o := range b.of("silverfish") {
				if o != e {
					came++
					from[blockAt(o.Body.Pos)] = true
				}
				b.Vanish(o)
			}
		}
		b.env.Listener = &pestMeddler{does: func(e *entity.Entity) bool {
			b.Kill(e)
			return true
		}}
		for range 20 {
			b.blocks.Fill(-4, 67, -4, 4, 67, 4, "infested_stone")
			e, m := b.put("silverfish", 0.5, 64, 0.5)
			silverfishCalls(b.Entities, e, m, nil)
			equal(t, "calls after its death", len(b.of("silverfish")), 2)
			for _, o := range b.of("silverfish") {
				b.Vanish(o)
			}
		}
		if mean := float64(came) / calls; math.Abs(mean-silverfishLast) > 0.5 || len(from) < 60 {
			t.Errorf("%v come for each call, from %d of 81 places", mean, len(from))
		}
	}, "silverfish")
}

func TestSilverfishFeelPlayers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 64, 3, 4, 68, 3, "obsidian") // it cannot hide in that
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		e, m := b.put("silverfish", 0.5, 64, 0.5)
		b.until("it hunts behind a wall", 4000, func() bool { return TargetOf(e) == p.ID })
		b.pass(2 * forgets * 2)
		equal(t, "still", TargetOf(e), p.ID)
		equal(t, "experience", m.kind.worth, int32(5))

		b.blocks.Put(-20, 64, -20, "powder_snow")
		for _, kind := range []string{"silverfish", "endermite"} {
			small, x := b.put(kind, -19.5, 65, -19.5)
			x.Still = true
			b.pass(20)
			near(t, kind+" on powder snow", small.Body.Pos.Y, 65)
			b.Vanish(small)
		}

		w := &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}
		equal(t, "appears in the light", m.kind.spawns(w, 1, geom.BlockPos{X: 20, Y: 64, Z: 20}), false)
		w.room.darkness = night
		equal(t, "appears in the dark", m.kind.spawns(w, 1, geom.BlockPos{X: 20, Y: 64, Z: 20}), true)
		equal(t, "appears next to a player", m.kind.spawns(w, 1, geom.BlockPos{X: 4, Y: 64, Z: 8}), false)
	}, "silverfish")
}

func TestEndermitesGoAway(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("endermite", 0.5, 64, 0.5)
		equal(t, "health, attack and armor", b.traits(m), [3]float64{8, 2, 0})
		equal(t, "experience", m.kind.worth, int32(3))
		named, x := b.put("endermite", 4.5, 64, 0.5)
		x.Stays = true
		b.pass(1000)
		saved := b.again(e)
		equal(t, "saved age", number(saved, "Lifetime", -1), int32(1000))
		b.pass(endermiteLife - 1000)
		equal(t, "is there", alive(e), true)
		b.pass(1)
		equal(t, "is gone", alive(e), false)
		equal(t, "one with a name", alive(named), true)
	}, "endermite")
}

func TestEndermitesFollowPearls(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		const throws = 1000
		throw := func() (came int) {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			pearl := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ender_pearl"), By: p.Entity, At: geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
			x := pearl.Logic.(*Projectile)
			x.start = pearl.Body.Pos
			x.flight.lands(b.Entities, pearl, x, nil)
			near(t, "the player is there", p.Body.Pos.X, 9.5)
			b.Vanish(pearl)
			for _, e := range b.of("endermite") {
				near(t, "where the player was", e.Body.Pos.X, 0.5)
				b.Vanish(e)
				came++
			}
			return came
		}
		came := 0
		for range throws {
			came += throw()
		}
		if want := endermiteOdds * throws; math.Abs(float64(came)-want) > 5*math.Sqrt(want) {
			t.Errorf("%d endermites after %d pearls, want about %v", came, throws, want)
		}
		for _, rule := range []key.Key{"minecraft:spawn_monsters", "minecraft:spawn_mobs"} {
			b.rules.off[rule] = true
			for range 200 {
				if throw() > 0 {
					t.Fatalf("an endermite in a world without %s", rule)
				}
			}
			b.rules.off[rule] = false
		}

		b.env.Listener = &pestMeddler{does: func(*entity.Entity) bool { return false }}
		for range 200 {
			boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0)
			b.Seat(p.Entity, boat)
			pearl := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ender_pearl"), By: p.Entity, At: geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
			x := pearl.Logic.(*Projectile)
			x.flight.lands(b.Entities, pearl, x, nil)
			b.Vanish(pearl)
			b.Vanish(boat)
		}
		equal(t, "endermites of a player who may not jump", len(b.of("endermite")), 0)
	}, "endermite")
}

func TestPestsOfSpawners(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		sky := &testSky{}
		b.env.Sky = sky
		b.join("Anna", 2.5, 70, 0.5)
		for _, c := range []struct {
			kind, ground string
			light        uint8
			comes        bool
		}{
			{"silverfish", "grass_block", 11, true}, {"silverfish", "grass_block", 12, false}, {"silverfish", "stone", 12, true}, {"silverfish", "stone", 15, true}, {"silverfish", "oak_planks", 15, false},
			{"endermite", "stone", 11, true}, {"endermite", "stone", 12, false}, {"endermite", "grass_block", 11, true},
		} {
			b.blocks.Fill(-5, 68, -5, 5, 68, 5, c.ground)
			b.blocks.Fill(-5, 69, -5, 5, 72, 5, "air")
			sky.darkness = 15 - c.light
			b.pass(1)
			n := 0
			for range 40 {
				if e, _ := b.Uncage(b.level, geom.BlockPos{Y: 69}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:"+c.kind), Rules: nil, Reach: 4, Crowd: 1000, Why: FromCage}); e != nil {
					n++
					b.Vanish(e)
				}
			}
			equal(t, fmt.Sprintf("%s on %s in light %d", c.kind, c.ground, c.light), n > 0, c.comes)
		}
	})
}

func TestCagesNeedRoomForLargeCubes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-6, 68, -6, 6, 68, 6, "stone")
		comes := func(being *nbt.Compound) bool {
			for range 200 {
				if e, _ := b.Uncage(b.level, geom.BlockPos{Y: 69}, &Caged{Being: being, Reach: 4, Crowd: 1000, Why: FromCage}); e != nil {
					b.Vanish(e)
					return true
				}
			}
			return false
		}
		kind := func(name string) *nbt.Compound { return nbt.NewCompound().Put("id", "minecraft:"+name) }
		for _, high := range []int32{2, 3} {
			b.blocks.Fill(-6, 69, -6, 6, 73, 6, "stone")
			b.blocks.Fill(-6, 69, -6, 6, 68+high, 6, "air")
			b.pass(1)
			equal(t, fmt.Sprintf("a slime in a room %d high", high), comes(kind("slime")), high > 2)
			equal(t, fmt.Sprintf("a tiny slime in a room %d high", high), comes(kind("slime").Put("Size", int32(0))), high > 2)
			equal(t, fmt.Sprintf("a magma cube in a room %d high", high), comes(kind("magma_cube")), high > 2)
		}
		if !b.has("minecraft:sulfur_cube") {
			return
		}
		b.blocks.Fill(-6, 70, -6, 6, 73, 6, "stone")
		equal(t, "a sulfur cube in a room 1 high", comes(kind("sulfur_cube")), true)
		b.blocks.Fill(-6, 69, -6, 6, 69, 6, "stone_slab[type=top]")
		b.pass(1)
		equal(t, "a sulfur cube in half a block", comes(kind("sulfur_cube")), false)
		equal(t, "a small sulfur cube in half a block", comes(kind("sulfur_cube").Put("Age", int32(-24000))), false)
	}, "slime")
}

func TestCubesOfEverySize(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name                  string
			size                  int32
			health, attack, armor float64
			least, most           int32 // looks between two jumps
			jump, hurt            string
			pitch                 float32
		}{
			{"slime", 1, 1, 1, 0, 10, 29, "slime.jump_small", "", 1.4},
			{"slime", 2, 4, 2, 0, 10, 29, "slime.jump", "", 0.8},
			{"slime", 4, 16, 4, 0, 10, 29, "slime.jump", "", 0.8},
			{"magma_cube", 1, 1, 3, 3, 40, 119, "magma_cube.jump", "magma_cube.hurt_small", 1.4},
			{"magma_cube", 2, 4, 4, 6, 40, 119, "magma_cube.jump", "magma_cube.hurt", 0.8},
			{"magma_cube", 4, 16, 6, 12, 40, 119, "magma_cube.jump", "magma_cube.hurt", 0.8},
		} {
			e, m := b.put(c.name, 0.5, 64, 0.5)
			x := m.Nature.(*Slime)
			x.become(b.Entities, e, c.size)
			equal(t, c.name+" health, attack and armor", b.traits(m), [3]float64{c.health, c.attack, c.armor})
			near(t, "speed", m.Value(b.known.speed), 0.2+0.1*float64(c.size))
			least, most := int32(math.MaxInt32), int32(0)
			for range 400 {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
				edit(e, func(b *entity.Body) { b.OnGround, b.Vel = true, geom.Vec3{Y: -0.0784} })
				x.resting = 0
				b.pass(2)
				least, most = min(least, x.resting), max(most, x.resting)
			}
			if least < c.least || most > c.most || least > c.least*3/2 || most < c.most*3/4 {
				t.Errorf("%s of size %d rests for %d to %d looks", c.name, c.size, least, most)
			}
			b.audience.near = nil
			bounces(b.Entities, e, m, nil)
			if s, ok := last[*out.Sound](b.audience.near); !ok || s.Name != key.MC("entity."+c.jump) || s.ID == registry.None || s.Pitch < c.pitch*0.8 || s.Pitch > c.pitch*1.2 {
				t.Errorf("%s of size %d sounds like %+v", c.name, c.size, s)
			}
			if c.hurt != "" {
				name, volume, pitch := m.kind.sound(m, "hurt")
				equal(t, "hurt", name, key.MC("entity."+c.hurt))
				equal(t, "volume and pitch", [2]float32{volume, pitch}, [2]float32{0.4 * float32(c.size), 1})
				for _, sound := range []string{"hurt", "death", "jump", "squish"} {
					if name, _, _ := m.kind.sound(m, sound); b.data.ID(sounds, name) == registry.None {
						t.Errorf("there is no sound %s", name)
					}
				}
			}
			b.Vanish(e)
		}
	}, "magma_cube")
}

// TestMonstersFindTheirVictims has those whom no other test lets hunt and hit by themselves.
func TestMonstersFindTheirVictims(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.shorePond(-2, -2, 2, 8, 3)
		for _, x := range []struct {
			hunter, victim string
			y              float64
			hurt           bool // the victim hits first
		}{
			{"breeze", "player", 64, false}, {"endermite", "player", 64, false}, {"silverfish", "player", 64, false}, {"guardian", "player", 61, false},
			{"breeze", "iron_golem", 64, false}, {"witch", "player", 64, false}, {"drowned", "player", 61, false}, {"zoglin", "player", 64, false},
			{"witch", "cow", 64, true}, {"vex", "cow", 64, true}, {"llama", "cow", 64, true}, {"polar_bear", "cow", 64, true},
		} {
			z := 12.5
			if x.y < 64 {
				z = 0.5
			}
			e, _ := b.put(x.hunter, 0.5, x.y, z)
			var victim *entity.Entity
			if x.victim == "player" {
				p, _ := b.join("Anna", 0.5, x.y, z+6)
				victim = p.Entity
				b.afflict(victim, "water_breathing", 0, 1000)
			} else {
				o, m := b.put(x.victim, 0.5, x.y, z+6)
				victim, m.Still = o, true
			}
			if x.hurt {
				b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: victim}, 1)
			}
			full := LivingOf(victim).Health
			b.until(x.hunter+" hunts a "+x.victim, 200, func() bool { return TargetOf(e) == victim.ID })
			if !x.hurt {
				b.until(x.hunter+" hurts a "+x.victim, 400, func() bool { return LivingOf(victim).Health < full })
			}
			b.exit(e, entity.Discarded)
			b.exit(victim, entity.Discarded)
			b.shoreClear()
		}
	})
}

func TestCubesBite(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name string
			size int32
			want float32 // damage
		}{{"slime", 1, 0}, {"slime", 2, 2}, {"magma_cube", 1, 3}, {"magma_cube", 2, 4}} {
			p, _ := b.join(c.name, 0.5, 64, 0.5)
			e, m := b.put(c.name, 0.5, 64, 0.5)
			m.Nature.(*Slime).become(b.Entities, e, c.size)
			b.audience.near = nil
			b.pass(3)
			equal(t, c.name+" bites", float32(p.Value(b.known.maxHealth))-p.Health, c.want)
			equal(t, c.name+" sounds", len(b.soundsOf("entity.slime.attack")) > 0, c.want > 0)
			b.Vanish(e)
			b.Leave(p)

			golem, g := b.put("iron_golem", 8.5, 64, 0.5)
			g.Still = true
			g.SetBase(b.known.maxHealth, 1024)
			b.SetHealth(golem, 1024)
			e, m = b.put(c.name, 6.5, 64, 0.5)
			m.Nature.(*Slime).become(b.Entities, e, c.size)
			b.until(c.name+" hunts the golem", 200, func() bool { return TargetOf(e) == golem.ID })
			b.pass(600)
			equal(t, c.name+" remembers", TargetOf(e), golem.ID)
			b.Vanish(e)
			b.Vanish(golem)
		}
	}, "magma_cube")
}

func TestCubesBurnWhoTheyReach(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("magma_cube", 2.5, 64, 0.5)
		m.Nature.(*Slime).become(b.Entities, e, smallSlime)
		b.until("the first hit", 200, func() bool { return p.Health < 20 })
		hits := 0
		for range 10 * perSecond {
			if p.Health < 20 {
				hits, p.Health = hits+1, 20
			}
			b.pass(1)
		}
		if hits < 10 {
			t.Errorf("only %d hits in 10 s", hits)
		}
	}, "magma_cube")
}

func TestCubesHitGolemsTheyTouch(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		golem, g := b.put("iron_golem", 4.5, 64, 0.5)
		g.Still = true
		full := g.Health
		e, m := b.put("magma_cube", 0.5, 64, 0.5)
		m.Nature.(*Slime).become(b.Entities, e, smallSlime)
		touch := golem.Body.Box().Min.X - float64(e.Body.Size.Width)/2
		for range 60 {
			b.pin(e, touch-strikeReach/2, 64, 0.5)
			b.aimAt(m, golem)
			b.pass(1)
		}
		equal(t, "health next to it", g.Health, full)
		b.until("it hits who it touches", 60, func() bool {
			b.pin(e, touch+0.1, 64, 0.5)
			b.aimAt(m, golem)
			return g.Health < full
		})
	}, "magma_cube")
}

func TestCubesKeepTheirAttributes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"slime", "magma_cube", "sulfur_cube"} {
			if !b.has(key.MC(name)) {
				continue
			}
			c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("Size", int32(1)).Put("Health", float32(70)).
				Put("attributes", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:max_health").Put("base", 77.0)))
			e, err := b.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			m := e.Logic.(*Mob)
			equal(t, name+": health", [2]float64{float64(m.Health), m.Value(b.known.maxHealth)}, [2]float64{70, 77})
			near(t, name+": speed", m.Value(b.known.speed), 0.4)
		}
	})
}

func TestCubesInLava(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-6, 58, -6, 6, 62, 6, "lava[level=0]")
		b.blocks.Fill(-6, 63, -6, 6, 63, 6, "air")
		e, m := b.put("magma_cube", 0.5, 59, 0.5)
		m.Nature.(*Slime).become(b.Entities, e, 2)
		highest, health := 0.0, m.Health
		for range 100 {
			b.pass(1)
			highest = max(highest, e.Body.Pos.Y)
		}
		if highest < 63 {
			t.Errorf("it rose only to %v", highest)
		}
		equal(t, "health", m.Health, health)
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 60, Z: 0.5}, geom.Rot{})
		b.SetVelocity(e, geom.Vec3{X: 1})
		b.pass(1)
		equal(t, "is not slowed", e.Body.Vel.X > 0.8, true)
		e, m = b.put("magma_cube", 20.5, 100, 20.5)
		b.until("it lands", 200, func() bool { return e.Body.OnGround })
		b.pass(2)
		equal(t, "health after a fall", m.Health, float32(m.Value(b.known.maxHealth)))
	}, "magma_cube")
}

func TestCubesAndEggs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		for _, name := range []string{"slime", "magma_cube"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			b.hold(p, name+"_spawn_egg", 1)
			equal(t, name, b.Interact(p, e, Touch{}), false)
			equal(t, "how many", len(b.of(name)), 1)
			b.Vanish(e)
		}
		w := &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}
		spawns := b.kinds[b.Types.ID("minecraft:magma_cube")].spawns
		equal(t, "in the light", spawns(w, 1, geom.BlockPos{X: 10, Y: 64, Z: 10}), true)
		b.blocks.Put(11, 65, 10, "stone")
		equal(t, "no room", spawns(w, 1, geom.BlockPos{X: 10, Y: 64, Z: 10}), false)
		b.blocks.Put(11, 65, 10, "lava[level=0]")
		equal(t, "next to lava", spawns(w, 1, geom.BlockPos{X: 10, Y: 64, Z: 10}), false)
	}, "magma_cube")
}

func TestCubesClimb(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(0, 64, 2, 0, 72, 2, "stone")
		b.blocks.Fill(0, 64, 1, 0, 72, 1, "ladder[facing=north]")
		b.blocks.Fill(-1, 64, 0, -1, 72, 1, "stone")
		b.blocks.Fill(1, 64, 0, 1, 72, 1, "stone")
		e, m := b.put("slime", 0.5, 64, 1.2)
		m.Nature.(*Slime).become(b.Entities, e, 1)
		b.until("it climbs", 200, func() bool {
			m.Nature.(*Slime).heading, m.Nature.(*Slime).turning = 0, 20
			return e.Body.Pos.Y > 68
		})
	}, "slime")
}

func TestEndermenHuntEndermites(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		mite, m := b.put("endermite", 30.5, 64, 0.5)
		m.Still = true
		e, x := b.put("enderman", 0.5, 64, 0.5)
		b.until("it hunts", 400, func() bool { return TargetOf(e) == mite.ID })
		b.audience.near = nil
		b.call(e, "ambient")
		equal(t, "screams", len(b.soundsOf("entity.enderman.scream")), 1)
		x.mind.target = 0
		b.call(e, "ambient")
		equal(t, "calm", len(b.soundsOf("entity.enderman.ambient")), 1)
		b.until("it kills", 3000, func() bool { return m.Dead() || !alive(mite) })
	}, "endermite")
}

func TestEndermenDropTheirBlock(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.SetMode(p, Creative)
		kill := func(carries string) map[string]int32 {
			e, m := b.put("enderman", 0.5, 64, 0.5)
			state, err := b.data.ParseState(carries)
			if err != nil {
				t.Fatal(err)
			}
			m.Nature.(*Enderman).Carries = state
			b.hits(p, e, 1000)
			equal(t, "it has nothing any more", m.Nature.(*Enderman).Carries, registry.State(0))
			b.pass(pickedAfter - 1) // or she may pick it up
			all := b.dropped()
			delete(all, "minecraft:ender_pearl")
			for _, o := range b.of("item") {
				b.Vanish(o)
			}
			return all
		}
		for block, want := range map[string]string{"grass_block": "minecraft:grass_block", "melon": "minecraft:melon", "infested_stone": "minecraft:stone"} {
			got := kill(block)
			if len(got) != 1 || got[want] != 1 {
				t.Errorf("one with %s drops %v", block, got)
			}
		}
		equal(t, "bedrock", len(kill("bedrock")), 0)
		b.rules.off["minecraft:mob_drops"] = true
		equal(t, "without drops", len(kill("grass_block")), 0)
	}, "enderman")
}

func TestEndermenJumpAway(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		start := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		const tries = 60
		jumps := func(hurt func(e *entity.Entity)) (n int) {
			for range tries {
				e, _ := b.put("enderman", 0.5, 64, 0.5)
				b.audience.watchers, b.audience.near = nil, nil
				hurt(e)
				b.pass(1)
				if e.Body.Pos != start && b.shown("TELEPORT") == 1 {
					n++
					heard := b.soundsOf("entity.enderman.teleport")
					equal(t, "sounds", len(heard), 2)
					for _, x := range heard {
						equal(t, "a sound where it is now", x.At, e.Body.Pos)
					}
					_, known := b.data.LevelEvents["PARTICLES_ENDERMAN_TELEPORT"]
					equal(t, "a trail", b.events("PARTICLES_ENDERMAN_TELEPORT") == 1, known)
					if trail, ok := last[*out.WorldEvent](b.audience.near); ok {
						way := geom.BlockPos{X: trail.Data>>16&255 - 127, Y: trail.Data>>8&255 - 127, Z: trail.Data&255 - 127}
						equal(t, "the trail starts", trail.Pos, blockAt(start))
						equal(t, "the trail ends", geom.BlockPos{X: trail.Pos.X + way.X, Y: trail.Pos.Y + way.Y, Z: trail.Pos.Z + way.Z}, blockAt(e.Body.Pos))
					}
				}
				b.Vanish(e)
			}
			return n
		}
		for _, name := range []key.Key{onFire, cactus, hotFloor, Fall, drowning, magic} {
			n := jumps(func(e *entity.Entity) { b.Hurt(e, b.Damage(name), 1) })
			equal(t, string(name)+": it jumps in some cases", n > 0 && n < tries, true)
		}
		equal(t, "a hit", jumps(func(e *entity.Entity) { b.hits(p, e, 1) }), 0)
		equal(t, "death", jumps(func(e *entity.Entity) { b.Hurt(e, b.Damage(magic), 1000) }), 0)

		boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), start, 0)
		e, m := b.put("enderman", 0.5, 64, 0.5)
		equal(t, "sits", b.Seat(e, boat), true)
		b.Hurt(e, b.Damage(magic), 1)
		m.fluids.Water = 1
		b.rooms[0].raining = true
		b.env.Sky.(*testSky).raining = true
		b.pass(100)
		equal(t, "still sits", e.Vehicle, boat.ID)
		health, at := m.Health, e.Body.Pos
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: at.X, Y: at.Y + 1.5, Z: at.Z + 4}, Way: geom.Vec3{Z: -1}, Force: 2})
		b.pass(4)
		if len(b.data.Tags[blocks][endermanShuns]) > 0 {
			equal(t, "in the boat after an arrow that hurts", [3]any{e.Vehicle, m.Health < health, alive(arrow)}, [3]any{boat.ID, true, false})
		} else {
			equal(t, "in the boat after an arrow", [2]any{e.Vehicle, m.Health}, [2]any{boat.ID, health})
			equal(t, "the arrow comes back", arrow.Body.Pos.Z > at.Z, true)
			b.pass(20)
			equal(t, "the arrow falls down", arrow.Logic.(*Projectile).stuck, true)
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), By: p.Entity, At: geom.Vec3{X: at.X, Y: at.Y + 1.5, Z: at.Z + 4}, Way: geom.Vec3{Z: -1}, Force: 2})
			b.pass(4)
			equal(t, "a snowball bounces", alive(ball), false)
		}
	}, "enderman")
}

func TestEndermenDieOnce(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		x := &pestMeddler{}
		b.env.Listener = x
		x.does = func(e *entity.Entity) bool {
			b.Kill(e)
			return false
		}
		for range 60 { // not each of them finds a place to jump to
			e, m := b.put("enderman", 0.5, 64, 0.5)
			m.Nature.(*Enderman).Carries = b.state("grass_block")
			b.Hurt(e, b.Damage(magic), 1)
			b.pass(3)
			b.Vanish(e)
		}
		equal(t, "some jump", x.asked > 0, true)
		equal(t, "deaths", x.deaths, x.asked)
		equal(t, "blocks", b.dropped()["minecraft:grass_block"], int32(x.asked))
	}, "enderman")
}

func TestEndermenAvoidSomeGround(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-48, 63, -48, 48, 63, 48, "bedrock")
		picky := len(b.data.Tags[blocks][endermanShuns]) > 0
		equal(t, "tag", picky, b.has("minecraft:sulfur_cube") && b.data.ID(blocks, "minecraft:poplar_log") != registry.None)
		for range 60 {
			e, _ := b.put("enderman", 0.5, 64, 0.5)
			b.Hurt(e, b.Damage(magic), 1)
			b.pass(1)
			b.Vanish(e)
		}
		equal(t, "stays off bedrock", b.shown("TELEPORT") == 0, picky)
		e, m := b.put("enderman", 0.5, 64, 0.5)
		biteWeather(t, b)("plains", true, true)
		b.audience.watchers = nil
		m.SetBase(b.known.maxHealth, 1024)
		b.SetHealth(e, 1024)
		b.pass(200)
		equal(t, "stays in the rain", b.shown("TELEPORT") == 0, picky)
		b.env.Sky.(*testSky).raining = false
		b.blocks.Put(1, 64, 0, "grass_block")
		b.until("it takes a block from that ground", 20000, func() bool {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			return m.Nature.(*Enderman).Carries != 0
		})
	}, "enderman")
}

func TestRainHurtsEndermenUnderTheSky(t *testing.T) {
	for _, version := range versions {
		b, _ := newVisitorLab(t, version, &testSky{darkness: night, raining: true})
		for _, x := range []struct {
			biome, above string
			hurts        bool
		}{{"plains", "air", true}, {"plains", "glass", false}, {"desert", "air", false}, {"snowy_plains", "air", false}} {
			b.visitorBiome(x.biome)
			b.place(-2, 70, -2, 2, 70, 2, x.above)
			e, m := b.put("enderman", 0.5, 64, 0.5)
			was := m.Health
			b.pass(1)
			equal(t, version+": hurts in "+x.biome+" below "+x.above, m.Health < was, x.hurts)
			b.Vanish(e)
		}
	}
}

func TestStrollsGoWhereTheGroundIs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-48, 62, -48, 48, 62, 48, "bedrock") // so 3 of 15 heights are in the ground or right above it
		for _, x := range []struct {
			kind    string
			dark    bool // where it would rather be
			unmoved bool
		}{{"creeper", true, false}, {"endermite", true, false}, {"enderman", false, true}, {"silverfish", false, true}} {
			e, _ := b.put(x.kind, 0.5, 64, 0.5)
			th := b.shoreThought(e)
			const looks = 1500
			found := 0
			for range looks {
				if _, ok := th.spot(10, 7, nil, true); ok {
					found++
				}
			}
			if share, want := float64(found)/looks, 1-math.Pow(12.0/15, placeTries); math.Abs(share-want) > 0.05 {
				t.Errorf("a %s finds a place in %.3f of its looks, want %.3f", x.kind, share, want)
			}
			place := geom.BlockPos{X: 5, Y: 64, Z: 5}
			light := th.likes(place)
			b.rooms[0].darkness = 15
			if dark := th.likes(place); (light < dark) != x.dark || (light == dark) != x.unmoved {
				t.Errorf("a %s likes the light by %v and the dark by %v", x.kind, light, dark)
			}
			b.Vanish(e)
		}
	}, "enderman")
}

func TestBeingsMakeUpTheirMindsAtOnce(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for i := range 6 { // of each kind one with an odd number, one with an even number
			kind := [...]string{"silverfish", "bee", "bat"}[i/2]
			e, m := b.put(kind, 0.5, 64, 0.5)
			x := &thought{e: e, m: m}
			var thinks []int32
			for e.Age = 0; e.Age < 6; e.Age++ {
				if !x.odd() {
					thinks = append(thinks, e.Age)
				}
			}
			want := [][]int32{{0, 2, 4}, {0, 1, 3, 5}}[e.ID&1]
			if !slices.Equal(thinks, want) {
				t.Errorf("%s with the number %d thinks in ticks %v, want %v", kind, e.ID, thinks, want)
			}
		}
	}, "silverfish")
}

// stare lets a player look into the eyes of a being.
func (b *lab) stare(p *Player, e *entity.Entity) {
	from := p.Body.Pos
	from.Y += float64(b.eye(p.Entity))
	d := geom.Vec3{X: e.Body.Pos.X - from.X, Y: e.Body.Pos.Y + float64(e.Logic.(*Mob).eyes) - from.Y, Z: e.Body.Pos.Z - from.Z}
	b.Look(p.Entity, geom.Rot{Yaw: yawTo(d), Pitch: pitchTo(d)})
}

// hide puts a player into a room without doors.
func (b *lab) hide(p *Player, x, z int32) {
	b.blocks.Fill(x-3, 64, z-3, x+3, 69, z+3, "stone")
	b.blocks.Fill(x-1, 64, z-1, x+1, 67, z+1, "air")
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: float64(x) + 0.5, Y: 64, Z: float64(z) + 0.5}})
	b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
}

// looksOf returns whether an enderman shows that it is angry and that it is stared at.
func (b *lab) looksOf(e *entity.Entity) (looks [2]bool) {
	looks[0], _ = e.Meta[b.known.creepy].(bool)
	looks[1], _ = e.Meta[b.known.staredAt].(bool)
	return looks
}

func TestEndermenTakeTimeToGetAngry(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, ticks := range []int{3, 5, 7} { // it notices where the head turns to a tick later
			for late := range int32(2) {
				b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
				e, m := b.put("enderman", 0.5, 64, 10.5)
				e.Age = int32(e.ID)&1 + late
				b.audience.near = nil
				b.stare(p, e)
				noticed := false
				for range ticks {
					b.pass(1)
					noticed = noticed || b.looksOf(e) == [2]bool{false, true}
				}
				name := fmt.Sprintf("a look of %d ticks, %d later", ticks, late)
				equal(t, name+": it notices", noticed, true)
				b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
				b.pass(4)
				angry := ticks == 7
				equal(t, name+": it attacks", m.mind.target == p.ID, angry)
				equal(t, name+": its looks", b.looksOf(e), [2]bool{angry, angry})
				equal(t, name+": sounds", len(b.soundsOf("entity.enderman.stare")), 0)
				b.Vanish(e)
			}
		}
	}, "enderman")
}

func TestEndermenLookAngry(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
		zombie, z := b.put("zombie", 20.5, 64, 0.5)
		z.Still = true
		for _, by := range []*entity.Entity{p.Entity, zombie} {
			e, m := b.put("enderman", 0.5, 64, 10.5)
			e.Age = 2
			b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: by, Direct: by}, 1)
			type phase struct {
				looks  [2]bool // angry, stared at
				target entity.ID
			}
			var phases []phase
			lasted := map[phase]int{}
			for range 28 {
				b.pass(1)
				now := phase{b.looksOf(e), m.mind.target}
				if now != (phase{}) && lasted[now] == 0 {
					phases = append(phases, now)
				}
				lasted[now]++
			}
			hit, stares, hunts := phase{[2]bool{true, false}, by.ID}, phase{[2]bool{false, true}, 0}, phase{[2]bool{true, true}, by.ID}
			want := []phase{hit}
			if by == p.Entity {
				want = []phase{hit, stares, hunts}
				equal(t, "ticks until it looks and until it hunts", [2]int{lasted[hit], lasted[stares]}, [2]int{2, 4})
			}
			if !slices.Equal(phases, want) {
				t.Errorf("after a hit: %v, want %v", phases, want)
			}
			b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: p.Entity, Direct: p.Entity}, 1)
			b.pass(25)
			equal(t, "it does not turn to somebody else", m.mind.target, by.ID)
			m.attacker, m.mind.target = 0, 0
			m.Nature.(*Enderman).calmsDown()
			b.pass(2)
			equal(t, "its looks without a target", b.looksOf(e), [2]bool{})
			b.Vanish(e)
		}
	}, "enderman")
}

func TestEndermenStayAngry(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		pass := func(n int) {
			for range n {
				now++
				b.pass(1)
				if !p.Dead() {
					b.SetHealth(p.Entity, 20)
				}
			}
		}
		b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
		begin := func() (*entity.Entity, *Mob, *Enderman) {
			e, m := b.put("enderman", 0.5, 64, 10.5)
			m.Stays = true
			b.hits(p, e, 1)
			pass(8)
			equal(t, "it is after the player", m.mind.target, p.ID)
			equal(t, "it has seen the player", b.looksOf(e), [2]bool{true, true})
			return e, m, m.Nature.(*Enderman)
		}
		e, m, x := begin()
		b.hide(p, 0, 0)
		pass(200)
		equal(t, "behind a wall", m.mind.target, p.ID)
		saved := b.Save(e)
		until, _ := saved.Int64("anger_end_time")
		at, _ := saved.Get("angry_at")
		if who, _ := entity.ReadUUID(at); who != p.UUID || until < now+endermanRage-1 || until >= now+endermanRage+endermanRageMore {
			t.Errorf("at %d it is saved as %s", now, nbt.Format(saved))
		}
		b.hide(p, 0, -90)
		pass(1)
		equal(t, "far away", m.mind.target, p.ID)
		b.Move(p.Entity, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 64}})
		pass(200)
		equal(t, "in another level", m.mind.target, p.ID)
		equal(t, "it still looks angry", b.looksOf(e), [2]bool{true, true})
		b.SetMode(p, Creative)
		pass(2)
		equal(t, "a player who builds", [2]any{m.mind.target, x.Until}, [2]any{entity.ID(0), calm})
		b.SetMode(p, Survival)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 7.5}})
		pass(100)
		equal(t, "it has forgiven", m.mind.target, entity.ID(0))
		b.blocks.Fill(-3, 64, -3, 3, 69, 3, "air")
		b.Vanish(e)

		for _, forgives := range []bool{false, true} {
			b.rules.off["minecraft:forgive_dead_players"] = !forgives
			e, m, x = begin()
			b.Hurt(p.Entity, b.Damage(Killed), 1000)
			pass(3)
			equal(t, "a dead player", [2]any{m.mind.target, x.raging(now)}, [2]any{entity.ID(0), !forgives})
			b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 7.5}})
			b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
			pass(100)
			equal(t, "a player who is back", m.mind.target == p.ID, !forgives)
			b.Vanish(e)
		}
		e, m, x = begin()
		b.Leave(p)
		pass(3)
		equal(t, "a player who has left", [2]any{m.mind.target, x.raging(now)}, [2]any{entity.ID(0), true})
		pass(endermanRage + endermanRageMore)
		equal(t, "its anger ends", x.Until, calm)
		if saved := b.Save(e); saved.Has("angry_at") {
			t.Errorf("a calm one is saved as %s", nbt.Format(saved))
		}
	}, "enderman")
}

func TestMobsForgetWhomTheyDoNotSee(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hide(p, 0, 10)
		cow, c := b.put("cow", 0.5, 64, 10.5)
		c.Still = true
		for _, name := range []string{"enderman", "zombie", "spider"} {
			for _, by := range []*entity.Entity{p.Entity, cow} {
				e, m := b.put(name, 0.5, 64, 0.5)
				b.pass(2)
				b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: by, Direct: by}, 1)
				b.until(name+" is after who hit it", 3, func() bool { return m.mind.target == by.ID })
				equal(t, name+" gives up after", b.until(name+" gives up", 400, func() bool { return m.mind.target == 0 }), 302)
				if x, ok := m.Nature.(*Enderman); ok {
					equal(t, "it is still angry", x.raging(b.now(b.level, e)), true)
				}
				for range 400 {
					b.pass(1)
					if m.mind.target != 0 {
						t.Fatalf("%s hunts %d again", name, m.mind.target)
					}
				}
				b.Vanish(e)
			}
		}
	}, "enderman")
}

func TestEndermenForgetByDay(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hide(p, 10, 0)
		for _, c := range []struct {
			name     string
			darkness uint8
			roof     bool
			forgets  bool
		}{{"day", 0, false, true}, {"night", night, false, false}, {"under a roof", 0, true, false}} {
			b.env.Sky.(*testSky).darkness = c.darkness
			b.blocks.Column(geom.ChunkPos{}).LightValid = !c.roof
			e, m := b.put("enderman", 0.5, 64, 0.5)
			b.aimAt(m, p.Entity)
			b.pass(endermanHunts)
			equal(t, c.name+": for some time", m.mind.target, p.ID)
			b.audience.watchers = nil
			for i := 0; i < 50*endermanTires && m.mind.target != 0; i++ {
				b.pass(1)
			}
			equal(t, c.name+": it forgets", m.mind.target == 0, c.forgets)
			b.Vanish(e)
		}
	}, "enderman")
}

// sulfur is a sulfur cube with a block in it, "" for none.
func (b *lab) sulfur(block string, x, y, z float64) (*entity.Entity, *Mob, *SulfurCube) {
	e, m := b.put("sulfur_cube", x, y, z)
	if block != "" {
		b.sulfurSwallows(e, m, b.stack(block, 1))
	}
	return e, m, m.Nature.(*SulfurCube)
}

func (b *lab) settles(e *entity.Entity, at geom.Vec3) {
	b.setPlace(e, at, geom.Rot{})
	b.SetVelocity(e, geom.Vec3{})
}

func TestSulfurTraits(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		all, err := b.readSulfurTraits()
		if err != nil {
			t.Fatal(err)
		}
		cold := b.has("minecraft:frostbite")
		files := b.data.Dir("data/minecraft" + sulfurFolder)
		equal(t, "archetypes", len(all.list), len(files))
		equal(t, "archetypes", len(files), map[bool]int{false: 12, true: 13}[cold])
		type numbers struct {
			steady, bounce, friction, drag float64
			floats                         bool
			ahead, up                      float64
		}
		sliding := numbers{.5, .1, .05, .01, false, .6625, .09}
		for block, want := range map[string]numbers{
			"dirt": {-1, .5, .3, .1, true, .4125, .09}, "oak_planks": {-2, .9, .3, .01, true, .4125, .105}, "white_wool": {-1, 1, .3, 1.8, true, .4125, .18},
			"tnt": {-1, .5, .3, .3, true, .4125, .09}, "magma_block": {-1, .5, .3, .1, true, .4125, .09}, "melon": {-1, .5, .2, .01, false, .9125, .09},
			"iron_block": {.5, .4, .4, .1, false, .4125, .105}, "stone": {.4, .6, .3, .05, false, .4125, .24}, "packed_ice": sliding, "blue_ice": sliding,
			"mycelium": {.8, .1, .05, .01, false, .4125, .09}, "soul_sand": {.7, .2, 1, .01, false, .4125, .09}, "honeycomb_block": {-2, 0, 2, .01, false, .4125, .09},
		} {
			e, m, x := b.sulfur(block, 0.5, 64, 0.5)
			near(t, block+" steadiness", m.Value(b.known.steadiness), want.steady)
			near(t, block+" steadiness in blasts", m.Value(b.data.ID(attributes, "minecraft:explosion_knockback_resistance")), max(want.steady, 0))
			near(t, block+" bounciness", m.Value(b.known.bounces), want.bounce)
			near(t, block+" friction", m.Value(b.known.slides), want.friction)
			near(t, block+" drag", m.Value(b.known.drags), want.drag)
			near(t, block+" ahead", x.trait.ahead, want.ahead)
			near(t, block+" up", x.trait.up, want.up)
			equal(t, block+" floats", x.trait.floats, want.floats)
			b.sulfurSpits(e, m)
			b.pass(2)
			near(t, "steadiness without "+block, m.Value(b.known.steadiness), 0)
			near(t, "friction without "+block, m.Value(b.known.slides), 1)
			b.Vanish(e)
		}
		for block, acts := range map[string]bool{"blue_ice": cold, "packed_ice": false, "magma_block": true} {
			equal(t, block+" has habits", len(all.of(b.data, b.stack(block, 1)).habits) > 0, acts)
		}
		for _, id := range b.data.Tags[itemTypes][sulfurMeals] {
			x := all.of(b.data, item.Stack{Item: id, Count: 1})
			if x == sulfurPlain {
				t.Errorf("%s has no archetype", b.data.Items[id].Key)
			}
			if b.data.ID(sounds, x.hit) == registry.None || b.data.ID(sounds, x.push) == registry.None || x.pause <= 0 || x.loud <= 0 {
				t.Errorf("%s sounds like %+v", b.data.Items[id].Key, x)
			}
		}
	}, "sulfur_cube")
}

// TestSulfurCubesWithOtherData has new data with another block, and new data in the tick in which a cube gets its block.
func TestSulfurCubesWithOtherData(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		rewrite := func(e *entity.Entity, c *nbt.Compound) *Mob {
			t.Helper()
			if err := b.Rewrite(e, c); err != nil {
				t.Fatal(err)
			}
			b.pass(2)
			return e.Logic.(*Mob)
		}
		of := func(m *Mob) string {
			k := &b.known
			return fmt.Sprint(m.Value(k.steadiness), m.Value(k.bounces), m.Value(k.slides), m.Value(k.drags), len(m.charms.habits))
		}
		for _, c := range [][2]string{{"packed_ice", "iron_block"}, {"blue_ice", "dirt"}, {"stone", "blue_ice"}, {"tnt", "barrier"}} {
			_, want, _ := b.sulfur(c[1], 9.5, 64, 0.5)
			e, _, x := b.sulfur(c[0], 0.5, 64, 0.5)
			b.pass(2)
			m := rewrite(e, b.Save(e).Put("equipment", nbt.NewCompound().Put("body", b.env.Items.Encode(b.stack(c[1], 1)))))
			equal(t, fmt.Sprintf("%s in place of %s", c[1], c[0]), of(m), of(want))
			equal(t, "fits", x.fits(m), true)

			e, m, _ = b.sulfur("", 5.5, 64, 0.5)
			b.pass(2)
			b.equip(e, m, BodyArmor, b.stack(c[1], 1))
			equal(t, c[1]+" and new data at once", of(rewrite(e, b.Save(e).PutBool("Silent", true))), of(want))
			b.visitorsLeave()
		}
	}, "sulfur_cube")
}

func TestSulfurCubeGrows(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		look := func(name string, e *entity.Entity, m *Mob, health, speed, width float64) {
			t.Helper()
			near(t, name+" health", m.Value(b.known.maxHealth), health)
			near(t, name+" speed", m.Value(b.known.speed), speed)
			near(t, name+" width", float64(e.Body.Size.Width), width)
			near(t, name+" height", float64(e.Body.Size.Height), width)
			equal(t, name+" shows its size", e.Meta[b.known.size], any(int32(health/4)))
		}
		e, m, x := b.sulfur("", 0.5, 64, 0.5)
		look("a large one", e, m, 8, 0.4, 0.98)
		equal(t, "health", m.Health, float32(8))
		equal(t, "size", m.Nature.(interface{ detail(kind, name string) any }).detail("cube", "size"), any(int32(2)))
		b.SetGrowth(e, -childhood)
		b.pass(1)
		look("a small one", e, m, 4, 0.3, 0.49)
		equal(t, "health", m.Health, float32(4))
		saved := b.again(e)
		equal(t, "saved size", number(saved, "Size", -1), int32(0))
		b.pass(childhood - 100)
		equal(t, "is small", m.Baby(), true)
		b.pass(110)
		look("a grown one", e, m, 8, 0.4, 0.98)
		b.SetGrowth(e, -childhood)
		b.pass(1)
		b.SetGrowth(e, 0)
		grown, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "is small again after it was saved when it grew up", grown.Logic.(*Mob).Baby(), false)
		b.pass(1)

		x.Wait = 50
		b.sulfurSwallows(e, m, b.stack("tnt", 1))
		b.sulfurLights(e, x, 120)
		saved = b.again(e)
		equal(t, "saved numbers", [3]int32{number(saved, "Size", -1), number(saved, "pickup_timer", -1), number(saved, "fuse", -1)}, [3]int32{1, 50, 120})
		fresh, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "loaded block", fresh.Logic.(*Mob).Gear[BodyArmor], b.stack("tnt", 1))
		near(t, "loaded steadiness", fresh.Logic.(*Mob).Value(b.known.steadiness), -1)

		p, _ := b.join("Anna", 0.5, 64, 2.5)
		small, own, _ := b.sulfur("", 0.5, 64, 0.5)
		b.SetGrowth(small, -childhood)
		b.pass(1)
		b.hold(p, "slime_ball", 2)
		b.audience.near = nil
		equal(t, "eats", b.Interact(p, small, Touch{}), true)
		equal(t, "sound", len(b.soundsOf("entity.small_sulfur_cube.eat")), 1)
		equal(t, "is older by a tenth", -own.Growth < childhood*91/100, true)
		b.audience.near, b.audience.watchers = nil, nil
		own.Still = true
		b.pass(2 * thrives)
		well := 0
		for _, m := range b.audience.near {
			if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID(particleTypes, "minecraft:happy_villager") {
				well++
				at := small.Body
				if side, up := math.Abs(x.At.X-at.Pos.X), x.At.Y-at.Pos.Y; side > float64(at.Size.Width) || up < 0.5 || up > 0.5+float64(at.Size.Height) {
					t.Errorf("looks well at %v while it is at %v", x.At, at.Pos)
				}
			}
		}
		equal(t, "looks well", well, map[bool]int{true: thrives / thrivesGap}[b.data.Version.Protocol >= thrivesOn])
		equal(t, "event", b.shown("VILLAGER_HAPPY"), 0)
		b.Vanish(e)
	}, "sulfur_cube")
}

// The size in the data of a sulfur cube holds whatever its age is, until it grows up.
func TestSulfurCubesKeepTheirSize(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		loaded := func(data []any) (*entity.Entity, *Mob) {
			e := b.load(t, "sulfur_cube", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, append(data, "NoAI", int8(1))...)
			return e, e.Logic.(*Mob)
		}
		size, age := func(n int32) []any { return []any{"Size", n} }, func(n, ticks int32) []any { return []any{"Size", n, "Age", ticks} }
		for _, c := range []struct {
			data  []any
			size  int32
			young bool
			parts int // it divides into
			left  int32
		}{
			{nil, 0, false, 0, 0}, {size(0), 0, false, 0, 0}, {size(1), 1, false, 2, 0}, {size(2), 2, false, 2, 0}, {size(3), 3, false, 2, 1}, {size(13), 13, false, 2, 6}, {size(-3), 0, false, 0, 0}, {size(200), 126, false, 0, 0},
			{age(0, -childhood), 0, true, 0, 0}, {age(1, -childhood), 1, true, 2, 0}, {age(2, -childhood), 2, true, 2, 0},
		} {
			e, m := loaded(c.data)
			name := fmt.Sprint(c.data, " ")
			near(t, name+"width", float64(e.Body.Size.Width), 0.49*float64(c.size+1))
			near(t, name+"height", float64(e.Body.Size.Height), 0.49*float64(c.size+1))
			near(t, name+"health", float64(m.Health), 4*float64(c.size+1))
			near(t, name+"speed", m.Value(b.known.speed), 0.3+0.1*float64(c.size))
			equal(t, name+"is a baby", m.Baby(), c.young)
			equal(t, name+"pays", m.kind.pays(b.Entities, m) > 0, !c.young)
			equal(t, name+"saved", number(b.Save(e), "Size", -1), c.size)
			if b.Vanish(e); c.size > 13 {
				continue
			}
			m.Nature.(*SulfurCube).divide(b.Entities, e)
			parts := b.of("sulfur_cube")
			equal(t, name+"parts", len(parts), c.parts)
			for _, o := range parts {
				equal(t, name+"size of a part", number(b.Save(o), "Size", -1), c.left)
				equal(t, name+"a part is a baby", o.Logic.(*Mob).Baby(), true)
				near(t, name+"health of a part", float64(o.Logic.(*Mob).Health), 4*float64(c.left+1))
				b.Vanish(o)
			}
		}
		for _, data := range [][]any{age(0, -3), age(2, -3)} {
			e, m := loaded(data)
			b.pass(5)
			equal(t, fmt.Sprint(data, " grown"), [3]any{number(b.Save(e), "Size", -1), m.Health, m.Value(b.known.maxHealth)}, [3]any{int32(1), float32(8), 8.0})
			b.Vanish(e)
		}
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:sulfur_cube").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})))
		if err != nil {
			t.Fatal(err)
		}
		b.Vary(e, b.level, Summoned)
		equal(t, "one that nobody says anything about", [3]any{number(b.Save(e), "Size", -1), e.Logic.(*Mob).Health, e.Body.Size.Width}, [3]any{int32(1), float32(8), float32(0.98)})

		own := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:max_health").Put("base", 50.0), nbt.NewCompound().Put("id", "minecraft:movement_speed").Put("base", 0.75))
		for _, c := range []struct {
			data          []any
			told          string
			value         int32
			size          int32
			health, speed float64
		}{
			{size(2), "Air", 5, 2, 12, 0.5}, {size(2), "Size", 3, 3, 12, 0.5}, {size(2), "Size", 0, 0, 12, 0.5}, {size(2), "Age", -300, 2, 12, 0.5},
			{append(size(2), "attributes", own), "Air", 5, 2, 50, 0.75}, {append(size(2), "attributes", own), "Size", 0, 0, 50, 0.75},
		} {
			e, _ := loaded(c.data)
			if err := b.Rewrite(e, b.Save(e).Put(c.told, c.value)); err != nil {
				t.Fatal(err)
			}
			m := e.Logic.(*Mob)
			name := fmt.Sprint(c.data, " told ", c.told, " ", c.value, ": ")
			equal(t, name+"size", number(b.Save(e), "Size", -1), c.size)
			near(t, name+"width", float64(e.Body.Size.Width), 0.49*float64(c.size+1))
			near(t, name+"most health", m.Value(b.known.maxHealth), c.health)
			near(t, name+"speed", m.Value(b.known.speed), c.speed)
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

func TestSulfurCubeSwallows(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 2.5)
		e, m, x := b.sulfur("", 0.5, 64, 0.5)
		b.hold(p, "dirt", 2)
		b.audience.near, b.audience.watchers = nil, nil
		equal(t, "takes dirt", b.Interact(p, e, Touch{}), true)
		waved, _ := last[*out.Animation](c.got)
		equal(t, "moves the arm of the player", waved != nil && waved.ID == int32(p.ID), true)
		tells := slices.Contains(b.data.Packets["play.serverbound"], "swing")
		equal(t, "others see the arm", count[*out.Animation](b.audience.watchers) > 0, tells)
		equal(t, "has", m.Gear[BodyArmor], b.stack("dirt", 1))
		equal(t, "left", p.Inventory.Get(p.Held).Count, int32(1))
		equal(t, "sound", len(b.soundsOf("entity.sulfur_cube.absorb")), 1)
		at := e.Body.Pos
		b.pass(2)
		b.audience.near = nil
		b.pass(100)
		equal(t, "lies still", e.Body.Pos, at)
		equal(t, "and is silent", len(b.soundsOf("entity.sulfur_cube.bounce")), 0)
		b.hold(p, "stone", 1)
		equal(t, "takes stone", b.Interact(p, e, Touch{}), true)
		equal(t, "has", m.Gear[BodyArmor], b.stack("stone", 1))
		equal(t, "drops the dirt", b.dropped()["minecraft:dirt"], int32(1))
		fresh := b.of("item")[0].Body
		equal(t, "from its top", fresh.Pos, geom.Vec3{X: e.Body.Pos.X, Y: e.Body.Pos.Y + float64(e.Body.Size.Height), Z: e.Body.Pos.Z})
		if v := fresh.Vel; v.Y != 0.2 || math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 {
			t.Errorf("the dirt is as fast as %v", v)
		}
		b.hold(p, "stick", 1)
		equal(t, "does not take a stick", b.Interact(p, e, Touch{}), false)

		melon := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("melon", 1), 0)
		sulfurTakes(b.Entities, e, m, &deed{other: melon.ID})
		equal(t, "takes nothing when it has a block", [2]any{m.Gear[BodyArmor], alive(melon)}, [2]any{b.stack("stone", 1), true})
		b.Vanish(melon)

		b.hold(p, "shears", 1)
		b.env.Listener = &pestMeddler{does: func(e *entity.Entity) bool {
			b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.sulfurSpits(e, m), 0)
			return true
		}}
		equal(t, "shears one whose block somebody takes", b.Interact(p, e, Touch{}), false)
		equal(t, "drops the stone", b.dropped()["minecraft:stone"], int32(1))
		b.env.Listener = Quiet{}
		for _, o := range b.of("item") {
			b.Vanish(o)
		}
		b.sulfurSwallows(e, m, b.stack("stone", 1))
		equal(t, "sheared", b.Interact(p, e, Touch{}), true)
		equal(t, "shears twice", b.Interact(p, e, Touch{}), false)
		equal(t, "drops the stone", b.dropped()["minecraft:stone"], int32(1))
		equal(t, "is empty", [2]any{m.Gear[BodyArmor].Count, x.trait == nil}, [2]any{int32(0), true})
		equal(t, "pause", x.Wait, int32(100))
		b.Vanish(p.Entity)
		for _, o := range b.of("item") {
			b.Vanish(o)
		}
		lies := func() {
			b.settles(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			if len(b.of("item")) == 0 {
				b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("melon", 3), 0)
			}
			b.pass(1)
		}
		for range 95 {
			lies()
		}
		equal(t, "waits", m.Gear[BodyArmor].Count, int32(0))
		b.rules.off["minecraft:mob_griefing"] = true
		for range 60 {
			lies()
		}
		equal(t, "may not", m.Gear[BodyArmor].Count, int32(0))
		b.rules.off["minecraft:mob_griefing"] = false
		for range 25 {
			lies()
		}
		equal(t, "takes one off the ground", m.Gear[BodyArmor], b.stack("melon", 1))
		equal(t, "leaves the others", b.dropped()["minecraft:melon"], int32(2))
	}, "sulfur_cube")
}

func TestSulfurCubeFollows(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name, holds, lies string
			small, comes      bool
			off               key.Key
			mode              Mode
		}{
			{"block", "dirt", "", false, true, "", Survival}, {"block on the ground", "", "dirt", false, true, "", Spectator}, {"slime ball", "slime_ball", "", true, true, "", Survival},
			{"slime ball for a large one", "slime_ball", "", false, false, "", Survival}, {"block for a small one", "dirt", "dirt", true, false, "", Survival},
			{"block of a spectator", "dirt", "", false, false, "", Spectator}, {"block on the ground that it may not take", "", "dirt", false, false, "minecraft:mob_griefing", Spectator},
		} {
			const tries = 8 // some come by chance
			comes := 0
			b.rules.off[c.off] = true
			for range tries {
				e, m, _ := b.sulfur("", 0.5, 64, 0.5)
				if c.small {
					b.SetGrowth(e, -childhood)
				}
				at := geom.Vec3{X: 0.5, Y: 64, Z: 5}
				p, _ := b.join(c.name, at.X, at.Y, at.Z+1)
				if c.holds != "" {
					b.hold(p, c.holds, 1)
				}
				b.SetMode(p, c.mode)
				var o *entity.Entity
				if c.lies != "" {
					o = b.DropItem(b.level, at, geom.Vec3{}, b.stack(c.lies, 1), 0)
				}
				for range 400 {
					if b.pass(1); between(e.Body.Pos, at) < 4 || m.Gear[BodyArmor].Count > 0 {
						comes++
						break
					}
				}
				if alive(o) {
					b.Vanish(o)
				}
				b.Leave(p)
				b.Vanish(e)
			}
			b.rules.off[c.off] = false
			if c.comes && comes < tries || !c.comes && comes == tries {
				t.Errorf("%s: %d of %d came", c.name, comes, tries)
			}
		}

		e, _, x := b.sulfur("", 0.5, 64, 0.5)
		drawn := func(want bool, z float64) {
			t.Helper()
			for range 2 {
				b.settles(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.pass(1)
			}
			if equal(t, "is drawn", x.tempted, want); want {
				near(t, "the closest one", x.lure.Z, z)
			}
		}
		for _, z := range []float64{6.5, 4.5, 7.5} {
			b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: z}, geom.Vec3{}, b.stack("dirt", 1), 0)
		}
		drawn(true, 4.5)
		x.Wait = sulfurSheds
		drawn(false, 0)
		x.Wait = 0
		drawn(true, 4.5)
		clear := func() {
			for _, o := range b.of("item") {
				b.Vanish(o)
			}
		}
		clear()
		drawn(false, 0)
		for _, c := range []struct {
			at   geom.Vec3
			want bool
		}{
			{geom.Vec3{X: 0.5, Y: 64, Z: 9.05}, true}, {geom.Vec3{X: 0.5, Y: 64, Z: 9.2}, false},
			{geom.Vec3{X: 8.5, Y: 64, Z: 8.5}, true}, {geom.Vec3{X: 0.5, Y: 72.9, Z: 3.5}, true}, {geom.Vec3{X: 0.5, Y: 73.1, Z: 3.5}, false},
		} {
			b.DropItem(b.level, c.at, geom.Vec3{}, b.stack("dirt", 1), 0)
			b.settles(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.look(b.rooms[0])
			b.shoreThought(e).sulfurTempted(x)
			equal(t, "finds food at "+fmt.Sprint(c.at), x.tempted, c.want)
			clear()
		}
		b.audience.near = nil
		b.pass(200)
		equal(t, "sounds when it hops", len(b.soundsOf("entity.sulfur_cube.jump")) > 0 && len(b.soundsOf("entity.sulfur_cube.squish")) > 0, true)
		b.settles(e, geom.Vec3{X: 0.5, Y: 110, Z: 0.5})
		b.pass(1)
		b.audience.near = nil
		b.pass(30)
		equal(t, "jumps in the air", len(b.soundsOf("entity.sulfur_cube.jump")), 0)
	}, "sulfur_cube")
}

func TestCubesHandDownWhatTheyHave(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"slime", "magma_cube", "sulfur_cube"} {
			if !b.has(key.MC(name)) {
				continue
			}
			for _, full := range []bool{false, true} {
				e, m := b.put(name, 0.5, 64, 0.5)
				if x, ok := m.Nature.(*Slime); ok {
					x.become(b.Entities, e, 2)
				}
				if full {
					e.Replace(b.known.customName, &text.Text{Value: "Bob"})
					for _, f := range b.switches() {
						e.Set(f.slot, true)
					}
					e.Tags, m.Still, m.Invulnerable = []string{"mine"}, true, true
					e.Extra = nbt.NewCompound().Put("data", nbt.NewCompound().Put("q", int32(1)))
					b.AddEffect(e, Effect{ID: b.data.ID(effectTypes, "minecraft:speed"), Level: 1, Ticks: 2000}, ByUnknown, nil)
				}
				b.Kill(e)
				b.until("it falls apart", 40, func() bool { return !alive(e) })
				parts := b.of(name)
				if len(parts) < 2 {
					t.Fatalf("%d parts of a %s", len(parts), name)
				}
				for _, o := range parts {
					own, c := o.Logic.(*Mob), b.Save(o)
					data, _ := c.Compound("data")
					equal(t, name+" has a name", o.Meta[b.known.customName] != nil, full)
					equal(t, name+" is "+"still, safe and tagged", [3]bool{own.Still, own.Invulnerable, slices.Equal(o.Tags, []string{"mine"})}, [3]bool{full, full, full})
					equal(t, name+" has data", number(data, "q", 0) == 1, full)
					for _, f := range b.switches() {
						on, _ := o.Meta[f.slot].(bool)
						equal(t, name+" "+f.name, on, full)
					}
					equal(t, name+" is fast", len(own.Effects()) == 1 && own.Effects()[0].Level == 1 && own.Effects()[0].Ticks > 1900, full)
					b.Vanish(o)
				}
			}
		}
	})
}

func TestSulfurCubeDivides(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 20.5)
		inherits := b.has("minecraft:frostbite")
		for _, scooped := range []bool{false, true} {
			e, m, x := b.sulfur("dirt", 0.5, 64, 0.5)
			b.hold(p, "name_tag", 1)
			x.Bucket = scooped
			e.Replace(b.known.customName, &text.Text{Value: "Bob"})
			points := m.kind.pays(b.Entities, m)
			equal(t, "experience of a large one", points == 1 || points == 2, true)
			b.Hurt(e, b.Damage(magic), 100)
			equal(t, "drops its block", b.dropped()["minecraft:dirt"], int32(1))
			for _, o := range b.of("sulfur_cube") {
				if o != e {
					equal(t, "health and size at once", [2]any{o.Logic.(*Mob).Value(b.known.maxHealth), o.Meta[b.known.size]}, [2]any{4.0, any(int32(1))})
				}
			}
			b.pass(25)
			small := b.of("sulfur_cube")
			equal(t, "small ones", len(small), 2)
			for _, o := range small {
				own := o.Logic.(*Mob)
				equal(t, "size, health and experience", [3]any{own.Baby(), own.Health, own.kind.pays(b.Entities, own)}, [3]any{true, float32(4), int32(0)})
				equal(t, "name", o.Meta[b.known.customName].(*text.Text).Value, any("Bob"))
				equal(t, "from a bucket", own.Nature.(*SulfurCube).Bucket, scooped && inherits)
				equal(t, "remains", own.kind.stays(own), scooped && inherits)
				b.Hurt(o, b.Damage(magic), 100)
			}
			b.pass(25)
			equal(t, "small ones leave nothing", len(b.of("sulfur_cube")), 0)
			for _, o := range b.of("item") {
				b.Vanish(o)
			}
		}
		for _, c := range []struct{ stays, scooped, named, want bool }{
			{false, false, false, false}, {true, false, false, true}, {true, true, false, inherits}, {true, true, true, true},
		} {
			e, m, x := b.sulfur("", 0.5, 64, 0.5)
			if m.Stays, x.Bucket = c.stays, c.scooped; c.named {
				e.Replace(b.known.customName, &text.Text{Value: "Bob"})
			}
			b.Vanish(e)
			x.divide(b.Entities, e)
			for _, o := range b.of("sulfur_cube") {
				equal(t, "stays", o.Logic.(*Mob).Stays, c.want)
				b.Vanish(o)
			}
		}
		for _, parts := range []int32{-1, 0, 3} {
			l := &pestMeddler{parts: parts, does: func(first *entity.Entity) bool {
				equal(t, "level of the first", b.Level(first), b.level)
				b.enter(first, b.level)
				b.Vanish(first)
				return true
			}}
			b.env.Listener = l
			e, _, x := b.sulfur("", 0.5, 64, 0.5)
			x.divide(b.Entities, e)
			b.Vanish(e)
			equal(t, "parts without the first", len(b.of("sulfur_cube")), int(max(parts-1, 0)))
			for _, o := range b.of("sulfur_cube") {
				b.Vanish(o)
			}
		}
	}, "sulfur_cube")
}

// TestSulfurCubeLaunch compares with what the game itself did.
func TestSulfurCubeLaunch(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		zombie, _ := b.put("zombie", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 0.5, 64, 0.5)
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.3, Z: 0.5}, Way: geom.Vec3{Z: 1}, Force: 1})
		hit := func(block string, by *entity.Entity, x, y, z float64, rot geom.Rot, points float32) geom.Vec3 {
			e, _, _ := b.sulfur(block, x, y, z)
			b.settles(e, e.Body.Pos)
			by.Body.Rot = rot
			if by == arrow {
				by.Body.Vel = geom.Vec3{Z: 1}
			}
			b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: map[bool]*entity.Entity{true: by}[by != arrow], Direct: by}, points)
			b.Vanish(e)
			return e.Body.Vel
		}
		for _, c := range []struct {
			name       string
			by         *entity.Entity
			x, y, z    float64 // of the cube, seen from who hits it
			yaw, pitch float32
			want       geom.Vec3
		}{
			{"past it on the left", zombie, 0, 0, 2, 45, 0, geom.Vec3{X: 0.094154, Y: 0.0576, Z: 0.030594}},
			{"past it on the right", zombie, 0, 0, 2, -60, 0, geom.Vec3{X: -0.098457, Y: 0.0576, Z: -0.010355}},
			{"backwards", zombie, 0, 0, 2, 180, 0, geom.Vec3{X: 0.094154, Y: 0.0576, Z: 0.030594}},
			{"from far below, at its top", zombie, 0, 3, 1, 0, -89, geom.Vec3{Y: 0.1728, Z: 0.023009}},
			{"from far below, at its foot", zombie, 0, 3, 1, 0, 0, geom.Vec3{Y: 0.1728, Z: -0.029909}},
			{"from below", zombie, 0, 1, 1, 0, 0, geom.Vec3{Y: 0.1728, Z: 0.038159}},
			{"from far above, at its top", zombie, 0, -3, 1, 0, 0, geom.Vec3{Y: -0.1728, Z: 0.055094}},
			{"from far above, at its foot", zombie, 0, -3, 1, 0, 89, geom.Vec3{Y: 0.015259, Z: 0.099}},
			{"from right above", zombie, 0, -1, 0, 0, 45, geom.Vec3{Y: -0.061129}},
			{"from right below", zombie, 0, 1.98, 0, 0, 45, geom.Vec3{Y: 0.1728}},
			{"an arrow", arrow, 0, -0.3, 2, 0, 0, geom.Vec3{Y: 0.146984, Z: 0.099}},
			{"an arrow that is turned", arrow, 0, -0.3, 2, 20, 0, geom.Vec3{X: 0.052467, Y: 0.146984, Z: 0.083954}},
			{"an arrow that points down", arrow, 0, -0.3, 2, 0, 20, geom.Vec3{Y: 0.1728, Z: 0.042827}},
		} {
			from := c.by.Body.Pos
			v := hit("stone", c.by, from.X+c.x, from.Y+c.y, from.Z+c.z, geom.Rot{Yaw: c.yaw, Pitch: c.pitch}, 1)
			if d := plus(v, overlay(c.want, -1, -1, -1)); math.Sqrt(d.Squared()) > 2e-4 {
				t.Errorf("%s: it flies with %v, want %v", c.name, v, c.want)
			}
		}
		for block, want := range map[string][2]float64{"tnt": {0.33, 0.072}, "oak_planks": {0.495, 0.126}, "melon": {0.73, 0.072}, "sand": {0.132, 0.024}} {
			v := hit(block, zombie, 0.5, 64, 2.5, geom.Rot{}, 1)
			near(t, block+" ahead", v.Z, want[0])
			near(t, block+" up", v.Y, want[1])
			near(t, block+" ahead after four times the damage", hit(block, zombie, 0.5, 64, 2.5, geom.Rot{}, 4).Z, 2*want[0])
		}
		pushes := func(e *entity.Entity) float64 {
			e.Logic.(*Mob).SetBase(b.known.attackPush, 2)
			return hit("tnt", e, 0.5, 64, 2.5, geom.Rot{Pitch: -89}, 1).Z
		}
		near(t, "one that pushes harder", pushes(cow), 0.33*1.25)
	}, "sulfur_cube")
}

func TestSulfurCubeFlies(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, -44.5)
		b.SetMode(p, Creative)
		start := geom.Vec3{X: 0.5, Y: 64, Z: -42.5}
		flight := func(block string, points float32) (far, high float64) {
			e, m, _ := b.sulfur(block, start.X, start.Y, start.Z)
			b.pass(3)
			b.audience.near = nil
			health := m.Health
			equal(t, block+" is hurt", b.hits(p, e, points), false)
			equal(t, block+" health", m.Health, health)
			equal(t, block+" sound", len(b.soundsOf("entity.sulfur_cube."+map[string]string{"dirt": "regular", "oak_planks": "bouncy", "packed_ice": "fast_sliding", "honeycomb_block": "sticky", "iron_block": "slow_flat", "white_wool": "light"}[block]+".hit")), 1)
			for range 500 {
				b.pass(1)
				high = max(high, e.Body.Pos.Y-64)
			}
			equal(t, block+" goes away from the player", e.Body.Pos.Z > start.Z, true)
			near(t, block+" does not go aside", e.Body.Pos.X, start.X)
			if rest := math.Hypot(e.Body.Vel.X, e.Body.Vel.Z); rest > 0.02 {
				t.Errorf("%s still moves by %v", block, rest)
			}
			far = e.Body.Pos.Z - start.Z
			b.Vanish(e)
			return far, high
		}
		weak, low := flight("dirt", 1)
		strong, high := flight("dirt", 8)
		if strong < weak*1.3 || high < low*1.3 {
			t.Errorf("a weak hit: %v ahead, %v up, a strong one: %v, %v", weak, low, strong, high)
		}
		bouncy, _ := flight("oak_planks", 1)
		sticky, _ := flight("honeycomb_block", 1)
		heavy, _ := flight("iron_block", 1)
		light, _ := flight("white_wool", 1)
		if bouncy < weak || sticky > weak || heavy > weak || light > weak {
			t.Errorf("dirt flies %v, planks %v, honeycomb %v, iron %v, wool %v", weak, bouncy, sticky, heavy, light)
		}

		e, m, _ := b.sulfur("dirt", 0.5, 80, 0.5)
		b.hits(p, e, 1)
		up := e.Body.Vel.Y
		b.hits(p, e, 1)
		equal(t, "goes higher with a hit in the air", e.Body.Vel.Y > up*1.5, true)
		b.settles(e, e.Body.Pos)
		b.hits(p, e, 7)
		usual := e.Body.Vel.Y
		b.env.Spells = testSpells{}
		p.Inventory.Set(p.Held, b.enchanted("diamond_sword"))
		b.settles(e, e.Body.Pos)
		b.hits(p, e, 7)
		m.Fire = 0
		equal(t, "goes higher with an enchantment", e.Body.Vel.Y > usual*1.1, true)
		b.env.Spells = nil
		p.Inventory.Set(p.Held, item.Stack{})

		x := &pestMeddler{}
		b.env.Listener = x
		at := e.Body.Pos
		away := plus(at, geom.Vec3{Z: -2})
		pushed := func(before geom.Vec3, src Source) geom.Vec3 {
			b.settles(e, at)
			b.SetVelocity(e, before)
			b.Hurt(e, src, 1)
			return e.Body.Vel
		}
		hit := func(name key.Key) Source { return Source{Type: b.data.ID(damageTypes, name), By: p.Entity, At: &away} }
		still := pushed(geom.Vec3{}, hit(playerAttack))
		equal(t, "why", x.why, ShovedByHit)
		near(t, "straight away", still.X, 0)
		b.audience.near = nil
		b.pass(3)
		equal(t, "bounces on its way up", len(b.soundsOf("entity.sulfur_cube.bounce")), 0)
		falling := pushed(geom.Vec3{X: 1, Y: -1}, hit(playerAttack))
		near(t, "all of its speed is left", falling.X, 1)
		near(t, "and all of its fall", falling.Y, still.Y-1)
		equal(t, "a spear", pushed(geom.Vec3{}, hit("minecraft:spear")), still)
		equal(t, "an explosion", pushed(geom.Vec3{}, hit("minecraft:player_explosion")), geom.Vec3{})
		equal(t, "ground that is hot", pushed(geom.Vec3{}, Source{Type: b.data.ID(damageTypes, hotFloor), At: &away}), geom.Vec3{})
		near(t, "something that nobody does", pushed(geom.Vec3{}, Source{Type: b.Damage(playerAttack).Type, At: &away}).Z, hitPush*(1-m.Value(b.known.steadiness)))
		equal(t, "why", x.why, ShovedByDamage)
		m.SetBase(b.known.steadiness, 3)
		equal(t, "one that stands firm", pushed(geom.Vec3{X: 1}, hit(playerAttack)), geom.Vec3{X: 1})
		m.SetBase(b.known.steadiness, 0)
		b.env.Listener = Quiet{}
		for _, name := range b.data.Tags[damageTypes][sulfurImmune] {
			b.Hurt(e, Source{Type: name}, 5)
		}
		equal(t, "health", m.Health, float32(8))
		b.Hurt(e, b.Damage(inFire), 3)
		equal(t, "health after fire", m.Health, float32(5))
		b.settles(e, geom.Vec3{X: 0.5, Y: 66, Z: 0.5})
		b.audience.near = nil
		b.until("it bounces", 100, func() bool { return len(b.soundsOf("entity.sulfur_cube.bounce")) > 0 })
		b.pass(100)
		b.audience.near = nil
		b.pass(50)
		equal(t, "sounds when it has come to rest", len(b.soundsOf("entity.sulfur_cube.bounce")), 0)
		b.settles(e, geom.Vec3{X: 0.5, Y: 80, Z: 0.5})
		b.AddEffect(e, Effect{ID: b.effect("slow_falling"), Ticks: 20}, ByUnknown, nil)
		b.pass(19)
		equal(t, "falls slowly", e.Body.Vel.Y > -0.2, true)
		b.AddEffect(e, Effect{ID: b.effect("levitation"), Ticks: 40}, ByUnknown, nil)
		b.pass(30)
		equal(t, "rises", e.Body.Vel.Y > 0, true)
		b.Vanish(e)
		e, _, _ = b.sulfur("honeycomb_block", 0.5, 66, 0.5)
		b.audience.near = nil
		b.pass(40)
		equal(t, "sounds of a sticky one that lands", len(b.soundsOf("entity.sulfur_cube.bounce")), 1)
		b.Vanish(e)
		e, _, _ = b.sulfur("dirt", 0.5, 70, 0.5)
		e.Set(b.known.noGravity, true)
		b.pass(20)
		near(t, "height without gravity", e.Body.Pos.Y, 70)
		b.Vanish(e)
		b.blocks.Fill(8, 64, 8, 8, 80, 8, "vine[south=true]")
		e, _, _ = b.sulfur("dirt", 8.5, 78, 8.5)
		b.pass(20)
		equal(t, "is slow on vines", e.Body.Pos.Y > 74, true)
		b.Vanish(e)

		b.blocks.Fill(-3, 60, -3, 3, 63, 3, "water[level=0]")
		for block, floats := range map[string]bool{"dirt": true, "iron_block": false} {
			e, _, _ := b.sulfur(block, 0.5, 62, 0.5)
			b.pass(200)
			equal(t, block+" floats", e.Body.Pos.Y > 62, floats)
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

func TestSulfurCubePushed(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0)
		e, _, x := b.sulfur("packed_ice", 0.5, 64, 0.5)
		b.audience.near = nil
		times := 0
		for range 60 {
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: e.Body.Pos.Z - 0.6}, geom.Rot{})
			b.pass(1)
		}
		times = len(b.soundsOf("entity.sulfur_cube.fast_sliding.push"))
		equal(t, "pause", x.trait.pause, int32(20))
		if e.Body.Pos.Z < 2 || times < 2 || times > 3 {
			t.Errorf("got to %v and sounded %d times in 60 ticks", e.Body.Pos.Z, times)
		}
		b.SetMode(p, Spectator)
		b.audience.near = nil
		for range 30 {
			b.SetVelocity(e, geom.Vec3{X: 0.3})
			b.setPlace(p.Entity, e.Body.Pos, geom.Rot{})
			b.pass(1)
		}
		equal(t, "sounds of a spectator", len(b.soundsOf("entity.sulfur_cube.fast_sliding.push")), 0)
	}, "sulfur_cube")
}

// griefs notes whether the last explosion has kept the blocks.
type griefs struct {
	testBlasts
	keeps bool
}

func (g *griefs) Explode(_ *tick.Level, x Blast) { g.keeps = x.Spares }

// TestSlimesHurtGolemsThatTheyTouch: also when they are after a player, or in the team of the golem. Others they leave alone.
func TestSlimesHurtGolemsThatTheyTouch(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		side := ""
		b.env.Team = func(*entity.Entity) string { return side }
		p, _ := b.join("Anna", 0.5, 70, 0.5)
		for _, c := range []struct {
			cube, other string
			size        int32
			hunts       bool
			team        string
			points      float32
		}{
			{"slime", "iron_golem", 2, true, "", 2}, {"slime", "iron_golem", 2, false, "red", 2}, {"slime", "iron_golem", 4, true, "", 4},
			{"slime", "iron_golem", 1, true, "", 0}, {"magma_cube", "iron_golem", 1, true, "", 3}, {"magma_cube", "iron_golem", 2, true, "", 4},
			{"slime", "cow", 2, true, "", 0}, {"slime", "villager", 2, true, "", 0}, {"slime", "zombie", 2, true, "", 0}, {"slime", "copper_golem", 2, true, "", 0},
		} {
			side = c.team
			o, was := b.put(c.other, 0.5, 64, 0.5)
			was.Still = true
			health := was.Health
			e, m := b.put(c.cube, 0.5, 64, 0.5)
			m.Nature.(*Slime).become(b.Entities, e, c.size)
			if c.hunts {
				b.aimAt(m, p.Entity)
			}
			b.pass(3)
			equal(t, fmt.Sprintf("points that a %s takes from a %+v", c.other, c), health-was.Health, c.points)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

func TestSlimesNeedRoomForALargeOne(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		r, w := b.rooms[0], &b.workers[0]
		r.set.Slimes.Everywhere = true
		b.look(r)
		w.enter(b.Entities, r)
		fits := func(high, wide int32, top string) (n int) {
			b.blocks.Fill(4, 17, 4, 12, 26, 12, "stone")
			b.blocks.Fill(8-wide/2, 20, 8-wide/2, 8+wide/2, 19+high, 8+wide/2, "air")
			if top != "" {
				b.blocks.Fill(8-wide/2, 19+high, 8-wide/2, 8+wide/2, 19+high, 8+wide/2, top)
			}
			for seed := range 200 {
				if d := dice(seed); w.suits(&d, b.Types.ID("minecraft:slime"), geom.BlockPos{X: 8, Y: 20, Z: 8}, 30*30) {
					n++
				}
			}
			return n
		}
		equal(t, "in rooms 2 high", fits(2, 3, ""), 0)
		equal(t, "in rooms 1 wide", fits(3, 1, ""), 0)
		equal(t, "in a pond", fits(3, 3, "water[level=0]"), 0)
		equal(t, "in rooms 3 high", fits(3, 3, "") > 0, true)
	})
}

// TestColumnsCarryProjectiles compares with what the game itself did, with water up to 9 and a column in it.
func TestColumnsCarryProjectiles(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-2, 64, -2, 2, 72, 2, "water[level=0]")
		throw := func(drag bool, item string, y, speed float64) *entity.Entity {
			b.blocks.Fill(0, 64, 0, 0, 72, 0, fmt.Sprintf("bubble_column[drag=%t]", drag))
			e := b.Shoot(b.level, Shot{Item: b.stack(item, 1), Kind: b.Types.ID(key.MC(item)), At: geom.Vec3{X: 0.5, Y: y, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
			e.Logic.(*Projectile).wet = true
			b.SetVelocity(e, geom.Vec3{Y: speed})
			return e
		}
		for _, item := range []string{"ender_pearl", "snowball"} {
			e := throw(false, item, 68.7327, -0.2073)
			for i, want := range []float64{4.54286, 4.41499, 4.33669, 4.29805, 4.29114, 4.30961, 4.34839, 4.40341, 4.47143, 4.54984, 4.63658, 4.72996, 4.82867, 4.97963, 5.17241} {
				if b.pass(1); math.Abs(e.Body.Pos.Y-64-want) > 2e-4 {
					t.Fatalf("%s after %d ticks: at %v, want %v", item, i+1, e.Body.Pos.Y-64, want)
				}
			}
			b.pass(100)
			for range 200 {
				if b.pass(1); !alive(e) || e.Body.Pos.Y < 72.5 || e.Body.Pos.Y > 74.1 {
					t.Fatalf("%s does not stay on the column: %v", item, e.Body.Pos.Y)
				}
			}
			b.Vanish(e)
			e = throw(true, item, 70, 0)
			b.pass(8)
			equal(t, item+" goes down with a column", e.Body.Vel.Y < -0.25, true)
			b.Vanish(e)
		}
		pearl := throw(false, "ender_pearl", 71, 0)
		pearl.Logic.(*Projectile).wet = false
		b.until("the pearl is on the column", 40, func() bool { return pearl.Body.Pos.Y > 72.5 })
		b.audience.near = nil
		b.pass(100)
		seen := map[key.Key]int{}
		for _, m := range b.audience.near {
			if x, ok := m.(*out.Particles); ok {
				seen[b.data.Reg[particleTypes].Key(x.Type)]++
				if x.At.Y != 73 || x.At.X < 0 || x.At.X > 1 || x.At.Z < 0 || x.At.Z > 1 {
					t.Fatalf("foam at %v", x.At)
				}
			}
		}
		if n := seen["minecraft:splash"]; n < 20 || n > 200 || n%2 != 0 || n != seen["minecraft:bubble"] {
			t.Errorf("foam: %v", seen)
		}
		splashes := b.soundsOf("entity.generic.splash")
		if len(splashes) == 0 || len(splashes) > 10 {
			t.Errorf("a pearl on a column splashes %d times in 100 ticks", len(splashes))
		}
		for _, x := range splashes {
			if x.Volume <= 0 || x.Volume > 0.1 {
				t.Errorf("a splash as loud as %v", x.Volume)
			}
		}
		b.Vanish(pearl)
		e := throw(false, "arrow", 68, 0)
		b.pass(8)
		equal(t, "an arrow goes up", e.Body.Vel.Y > 0, true)
		b.Vanish(e)
		e = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:wind_charge"), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
		speed := e.Body.Vel.Y
		b.pass(8)
		near(t, "a wind charge", e.Body.Vel.Y, speed)
	})
}

func TestPearlsBringBackFromOtherLevels(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		nether := b.addLevel("minecraft:the_nether", 1)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 5.5, 64, 0.5)
		for _, dead := range []bool{false, true} {
			b.hold(p, "ender_pearl", 1)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{Pitch: -10})
			equal(t, "throws", b.ThrowItem(p, false), true)
			b.pass(3)
			b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: 50.5, Y: 80, Z: 50.5}})
			if dead {
				b.Hurt(p.Entity, b.Damage(magic), 1000)
			}
			b.until("the pearl lands", 100, func() bool { return len(b.of("ender_pearl")) == 0 })
			equal(t, "is back", b.Level(p.Entity) == b.level, !dead)
			if !dead {
				equal(t, "where the pearl was", p.Body.Pos.Z > 5 && p.Body.Pos.Y < 66, true)
				equal(t, "hurt by it", p.Health, float32(15))
			}
		}
		equal(t, "nobody else", q.Body.Pos, geom.Vec3{X: 5.5, Y: 64, Z: 0.5})
	})
}

func TestSoundsOfThrows(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, source := range map[string]uint8{
			"ender_pearl": sourceNeutral, "snowball": sourceNeutral, "experience_bottle": sourceNeutral, "wind_charge": sourceNeutral, "egg": sourcePlayers, "splash_potion": sourcePlayers, "lingering_potion": sourceNeutral, "ice_ball": sourcePlayers,
		} {
			if !b.has(key.MC(name)) {
				continue
			}
			b.hold(p, name, 1)
			b.audience.near = nil
			b.ThrowItem(p, false)
			all := b.soundsOf("entity." + name + ".throw")
			if len(all) != 1 || all[0].Source != source || all[0].Volume != 0.5 || all[0].Pitch < 0.33 || all[0].Pitch > 0.5 {
				t.Errorf("throwing a %s: %+v", name, all)
			}
		}
	})
}

// TestBorderStopsProjectiles compares with what the game itself did, 3.5 blocks from the border.
func TestBorderStopsProjectiles(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.env.Edges = func(*tick.Level) (west, north, east, south float64) { return -20, -20, 20.5, 20.5 }
		fly := func(name string, z, speed float64) *entity.Entity {
			e := b.Shoot(b.level, Shot{Item: b.stack("snowball", 1), Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 8.5, Y: 66.3, Z: z}, Way: geom.Vec3{Z: 1}, Force: 1})
			b.SetVelocity(e, geom.Vec3{Z: speed})
			return e
		}
		for _, name := range []string{"snowball", "ender_pearl", "experience_bottle", "small_fireball", "wind_charge"} {
			e := fly(name, 16.3, 0.8)
			b.pass(7)
			equal(t, name+" ends at the border", alive(e), false)
			e = fly(name, 21.3, 0.8)
			b.pass(5)
			equal(t, name+" flies on outside", alive(e) && e.Body.Pos.Z > 23, true)
			b.Vanish(e)
			e = fly(name, 21.3, -0.8)
			b.pass(4)
			equal(t, name+" comes in", alive(e) && e.Body.Pos.Z < 19.5, true)
			b.Vanish(e)
		}
		for _, name := range []string{"arrow", "trident"} {
			e := fly(name, 16.3, 0.8)
			for i, want := range [][2]float64{{17.1, 2.3}, {17.89, 2.25}, {18.68, 2.15}, {19.45, 2}, {20.22, 1.8}, {20.5, 1.56}, {20.42, 1.53}, {20.35, 1.46}, {20.28, 1.33}, {20.2, 1.16}} {
				b.pass(1)
				if at := e.Body.Pos; math.Abs(at.Z-want[0]) > 0.006 || math.Abs(at.Y-64-want[1]) > 0.006 {
					t.Fatalf("%s after %d ticks: %v, want %v", name, i+1, at, want)
				}
			}
			b.Vanish(e)
		}
		p, _ := b.join("Anna", 8.5, 64, 17.5)
		b.hold(p, "ender_pearl", 1)
		b.ThrowItem(p, false)
		b.until("the pearl ends", 20, func() bool { return len(b.of("ender_pearl")) == 0 })
		equal(t, "the thrower is before the border", p.Body.Pos.Z > 18 && p.Body.Pos.Z < 20.5, true)

		outside := 0
		for range 40 {
			e, _ := b.put("enderman", 8.5, 64, 10.5)
			if b.flees(e); !b.rooms[0].border.holds(e.Body.Pos) {
				outside++
			}
			b.Vanish(e)
		}
		equal(t, "endermen jump over it", outside > 0, !b.has("minecraft:cushion"))
	})
}

func TestWhatProjectilesHit(t *testing.T) {
	kinds := map[string]bool{"falling_block": true, "tnt": true, "minecart": true, "oak_boat": true, "fireball": true, "cow": true, "item": false, "experience_orb": false, "marker": false, "snowball": false}
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, thrown := range []string{"snowball", "ender_pearl", "arrow"} {
			for name, stops := range kinds {
				o, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 70, Z: 2.5})).Put("Item", b.env.Items.Encode(b.stack("stone", 1))).Put("PickupDelay", int16(1000)))
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Enter(o, b.level); err != nil {
					t.Fatal(err)
				}
				box := o.Body.Box()
				e := b.Shoot(b.level, Shot{Item: b.stack(thrown, 1), Kind: b.Types.ID(key.MC(thrown)), At: geom.Vec3{X: 0.5, Y: (box.Min.Y + box.Max.Y) / 2, Z: 0.5}, Way: geom.Vec3{Z: 1}, Force: 1})
				b.pass(5)
				equal(t, fmt.Sprintf("%s goes on through %s", thrown, name), alive(e) && e.Body.Pos.Z > 3.5, !stops)
				b.Vanish(e)
				b.Vanish(o)
			}
		}
	})
}

// wired is a ground where redstone lights TNT at some place, flowers break and cacti cannot stand.
type wired struct {
	struckGround
	live           geom.BlockPos
	flower, cactus registry.State
}

func (g *wired) Powered(_ *tick.Level, at geom.BlockPos) bool { return at == g.live }
func (g *wired) Settles(_ *tick.Level, _ geom.BlockPos, s registry.State) (registry.State, bool) {
	if s == g.flower {
		return 0, true
	}
	return s, s != g.cactus
}

func TestWhereEndermenPutBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.SetFeeling(&wired{flower: b.state("dandelion"), cactus: b.state("cactus")})
		e, m := b.put("enderman", 0.5, 64, 0.5)
		m.Still = true
		x := m.Nature.(*Enderman)
		for _, c := range []struct {
			ground, block string
			puts, keeps   bool
		}{
			{"stone", "sand", true, false}, {"glass", "sand", true, false}, {"stone", "cactus", false, true}, {"stone", "dandelion", false, false},
			{"bedrock", "sand", false, true}, {"stone_slab[type=top]", "sand", false, true}, {"soul_sand", "sand", false, true},
		} {
			b.blocks.Put(4, 63, 4, c.ground)
			x.Carries = b.state(c.block)
			putsBlock(b.Entities, e, m, &deed{at: geom.Vec3{X: 4.5, Y: 64, Z: 4.5}})
			equal(t, c.block+" is on "+c.ground, [2]bool{b.blockIn(4, 64, 4) == c.block, x.Carries != 0}, [2]bool{c.puts, c.keeps})
			b.blocks.Put(4, 64, 4, "air")
		}
	})
}

func TestRedstoneLightsSulfurCubes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.env.Blasts = &testBlasts{}
		ground := &wired{}
		b.SetFeeling(ground)
		for _, c := range []struct {
			name, block string
			live        geom.BlockPos
			off         bool // tnt_explodes
			fuse        int32
		}{
			{"where its middle is", "tnt", geom.BlockPos{Y: 64}, false, 119},
			{"beside it", "tnt", geom.BlockPos{X: 1, Y: 64}, false, -1},
			{"above it", "tnt", geom.BlockPos{Y: 65}, false, -1},
			{"with stone in it", "stone", geom.BlockPos{Y: 64}, false, -1},
			{"with nothing in it", "", geom.BlockPos{Y: 64}, false, -1},
			{"where nothing explodes", "tnt", geom.BlockPos{Y: 64}, true, -1},
		} {
			ground.live, b.rules.off["minecraft:tnt_explodes"] = c.live, c.off
			e, _, x := b.sulfur(c.block, 0.5, 64, 0.5)
			b.audience.near = nil
			b.pass(2)
			equal(t, "fuse of one with power "+c.name, x.Fuse, c.fuse)
			equal(t, "sounds of one with power "+c.name, len(b.soundsOf("entity.tnt.primed")), map[bool]int{true: 1}[c.fuse > 0])
			if x.Fuse > 0 {
				x.Fuse = 5
				sulfurFeels(b.Entities, e, e.Logic.(*Mob), nil)
				equal(t, "a fuse that burns already", x.Fuse, 5)
			}
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

func TestSulfurCubesAndDispensers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.env.Blasts = &testBlasts{}
		use := func(kind, name string, z float64, prepare func(e *entity.Entity, x *SulfurCube)) (*Mob, *SulfurCube, item.Stack, bool) {
			e, m, x := b.sulfur("", 0.5, 64, z)
			if prepare != nil {
				prepare(e, x)
			}
			left, ok := b.Dispense(kind, Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: b.stack(name, 1)})
			b.Vanish(e)
			return m, x, left, ok
		}
		holds := func(block string) func(e *entity.Entity, x *SulfurCube) {
			return func(e *entity.Entity, _ *SulfurCube) { b.sulfurSwallows(e, e.Logic.(*Mob), b.stack(block, 1)) }
		}
		for _, c := range []struct {
			name, item string
			at         float64
			prepare    func(e *entity.Entity, x *SulfurCube)
			has        string
			ok         bool
			drops      string
		}{
			{"an empty one", "stone", 1.5, nil, "stone", true, ""},
			{"one that reaches in", "stone", 2.3, nil, "stone", true, ""},
			{"one that is too far away", "stone", 2.6, nil, "", false, ""},
			{"one that must wait", "stone", 1.5, func(_ *entity.Entity, x *SulfurCube) { x.Wait = 100 }, "stone", true, ""},
			{"one with another block", "stone", 1.5, holds("dirt"), "stone", true, "dirt"},
			{"one with the same block", "stone", 1.5, holds("stone"), "stone", false, ""},
			{"what is no block", "stick", 1.5, nil, "", false, ""},
			{"a small one", "stone", 1.5, func(e *entity.Entity, _ *SulfurCube) { b.SetGrowth(e, -24000) }, "", false, ""},
			{"a lit one", "stone", 1.5, func(e *entity.Entity, x *SulfurCube) {
				holds("tnt")(e, x)
				b.sulfurLights(e, x, 100)
			}, "tnt", false, ""},
		} {
			m, _, left, ok := use("equip_sulfur_cube", c.item, c.at, c.prepare)
			equal(t, c.name+" takes it", ok, c.ok)
			if c.ok {
				equal(t, c.name+" leaves", left.Count, int32(0))
			}
			want := item.Stack{}
			if c.has != "" {
				want = b.stack(c.has, 1)
			}
			equal(t, c.name+" has", m.Gear[BodyArmor], want)
			if c.drops != "" {
				equal(t, c.name+" drops", b.dropped()["minecraft:"+c.drops], int32(1))
			}
			for _, o := range b.of("item") {
				b.Vanish(o)
			}
		}
		for _, c := range []struct {
			name    string
			prepare func(e *entity.Entity, x *SulfurCube)
			fuse    int32
			ok      bool
		}{
			{"with tnt", holds("tnt"), 120, true},
			{"with stone", holds("stone"), -1, false},
			{"empty", nil, -1, false},
			{"that burns already", func(e *entity.Entity, x *SulfurCube) {
				holds("tnt")(e, x)
				b.sulfurLights(e, x, 50)
			}, 50, false},
		} {
			_, x, left, ok := use("ignite", "flint_and_steel", 1.5, c.prepare)
			equal(t, "lights one "+c.name, [2]any{ok, x.Fuse}, [2]any{c.ok, c.fuse})
			if c.ok {
				worn, _ := b.wornDown(b.stack("flint_and_steel", 1), 1)
				equal(t, "wear", item.Equal(left, worn), true)
			}
		}
		b.rules.off["minecraft:tnt_explodes"] = true
		_, x, left, ok := use("ignite", "flint_and_steel", 1.5, holds("tnt"))
		equal(t, "lights one where nothing explodes", x.Fuse, int32(-1))
		equal(t, "it uses up the flint there", ok, !b.has("minecraft:frostbite"))
		if ok {
			worn, _ := b.wornDown(b.stack("flint_and_steel", 1), 1)
			equal(t, "wear there", item.Equal(left, worn), true)
		}
		b.rules.off["minecraft:tnt_explodes"] = false
		_, x, _, _ = use("shear", "shears", 1.5, holds("dirt"))
		equal(t, "shears", [2]any{x.trait == nil, b.dropped()["minecraft:dirt"]}, [2]any{true, int32(1)})
	}, "sulfur_cube")
}

func TestSulfurCubesAndLeads(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "lead", 1)
		for _, block := range []string{"", "stone"} {
			e, _, _ := b.sulfur(block, 0.5, 64, 0.5)
			led := block != ""
			equal(t, "takes a lead with "+block, b.Interact(p, e, Touch{}), led)
			equal(t, "is led with "+block, b.HolderOf(e) == p.Entity, led)
			equal(t, "leads left with "+block, p.Inventory.Get(p.Held).Count, map[bool]int32{false: 1, true: 0}[led])
		}
	}, "sulfur_cube")
}

func TestSulfurCubesTakeOtherBlocksOnly(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m, x := b.sulfur("stone", 0.5, 64, 0.5)
		b.hold(p, "stone", 2)
		equal(t, "takes the same block", b.Interact(p, e, Touch{}), false)
		equal(t, "keeps", [2]any{p.Inventory.Get(p.Held).Count, m.Gear[BodyArmor].Count}, [2]any{int32(2), int32(1)})
		b.sulfurSwallows(e, m, b.stack("tnt", 1))
		b.rules.off["minecraft:tnt_explodes"] = true
		for _, name := range []string{"flint_and_steel", "fire_charge"} {
			b.hold(p, name, 2)
			b.audience.near = nil
			equal(t, name+" where nothing explodes", b.Interact(p, e, Touch{}), false)
			equal(t, name+" is kept", [3]any{p.Inventory.Get(p.Held), x.Fuse, len(b.soundsOf("item.flintandsteel.use"))}, [3]any{b.stack(name, 2), int32(-1), 0})
		}
		b.rules.off["minecraft:tnt_explodes"] = false
	}, "sulfur_cube")
}

// Measured: who lights a cube where TNT may not explode is told so, and keeps all of the lighter.
func TestPlayersAreToldWhyCubesDoNotLight(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, client := b.join("Anna", 0.5, 64, 2.5)
		b.rules.off["minecraft:tnt_explodes"] = true
		for _, lighter := range []string{"flint_and_steel", "fire_charge", "stick"} {
			e, _, x := b.sulfur("tnt", 0.5, 64, 0.5)
			b.hold(p, lighter, 1)
			client.got = nil
			b.Interact(p, e, Touch{})
			said, _ := last[*out.SystemChat](client.got)
			if lighter == "stick" {
				equal(t, "words about a stick", said == nil, true)
			} else if said == nil || !said.ActionBar {
				t.Errorf("%s: no word about it", lighter)
			} else {
				name, _ := said.Text.Value.(*nbt.Compound).String("translate")
				equal(t, "words about "+lighter, name, "block.minecraft.tnt.disabled")
			}
			equal(t, "fuse after "+lighter, x.Fuse, int32(-1))
			equal(t, "what is left of "+lighter, item.Equal(p.Inventory.Get(p.Held), b.stack(lighter, 1)), true)
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

func TestSoundsOfSulfurCubes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		between := func(what string, got *out.Sound, volume, low, high float32) {
			t.Helper()
			if got == nil || got.Volume != volume || got.Pitch < low || got.Pitch > high {
				t.Errorf("%s: %+v, want volume %v and pitch %v to %v", what, got, volume, low, high)
			}
		}
		one := func(name string) *out.Sound {
			all := b.soundsOf(name)
			if len(all) != 1 {
				return nil
			}
			return all[0]
		}
		for _, c := range []struct {
			sound     string
			baby      bool
			name      string
			volume    float32
			low, high float32
		}{
			{"squish", false, "sulfur_cube.squish", 0.8, 1, 1.5},
			{"jump", false, "sulfur_cube.jump", 0.8, 0.64, 0.96},
			{"hurt", false, "sulfur_cube.hurt", 0.8, 0.8, 1.2},
			{"squish", true, "small_sulfur_cube.squish", 0.4, 1, 1.5},
			{"jump", true, "small_sulfur_cube.jump", 0.4, 1.12, 1.68},
			{"hurt", true, "small_sulfur_cube.hurt", 0.4, 1.3, 1.7},
		} {
			e, m, _ := b.sulfur("", 0.5, 64, 0.5)
			b.SetGrowth(e, map[bool]int32{true: -24000}[c.baby])
			b.audience.near = nil
			if c.sound == "hurt" {
				b.call(e, c.sound)
			} else {
				sulfurCries(b.Entities, e, m, &deed{name: key.Key(c.sound)})
			}
			between(c.name, one("entity."+c.name), c.volume, c.low, c.high)
			b.Vanish(e)
		}
		latest := b.has("minecraft:frostbite")
		for _, c := range []struct{ item, sound string }{{"flint_and_steel", "item.flintandsteel.use"}, {"fire_charge", "item.firecharge.use"}} {
			e, _, _ := b.sulfur("tnt", 0.5, 64, 0.5)
			b.hold(p, c.item, 2)
			b.audience.near = nil
			b.Interact(p, e, Touch{})
			between("fuse", one("entity.tnt.primed"), 0.8, 0.8, 1.2)
			if got := one(c.sound); latest {
				between(c.sound, got, 1, 0.8, 1.2)
				equal(t, "source of "+c.sound, got.Source, map[string]uint8{"flint_and_steel": sourcePlayers, "fire_charge": sourceBlocks}[c.item])
				equal(t, "place of "+c.sound, got.At, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5})
			} else {
				equal(t, c.sound+" before 26.4", got == nil, true)
			}
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

func TestSulfurCubeExplodes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		blasts := &testBlasts{}
		b.env.Blasts = blasts
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		for _, name := range []string{"flint_and_steel", "fire_charge"} {
			e, m, x := b.sulfur("tnt", 0.5, 64, 0.5)
			equal(t, "shows no fuse", e.Meta[b.Types.Of(e.Type, "SulfurCube", "MAX_FUSE")], any(int32(-1)))
			b.hold(p, name, 1)
			b.audience.near, b.audience.watchers = nil, nil
			equal(t, "lights it with "+name, b.Interact(p, e, Touch{}), true)
			equal(t, "fuse", x.Fuse, int32(120))
			equal(t, "shows its fuse", e.Meta[b.Types.Of(e.Type, "SulfurCube", "MAX_FUSE")], any(int32(120)))
			equal(t, "event and sound", [2]int{b.shown("TNT_PRIME"), len(b.soundsOf("entity.tnt.primed"))}, [2]int{0, 1})
			shorn := &pestMeddler{}
			b.env.Listener = shorn
			for _, tool := range []string{"shears", "bucket", "dirt", "flint_and_steel"} {
				b.hold(p, tool, 1)
				equal(t, tool+" on a lit one", b.Interact(p, e, Touch{}), false)
			}
			equal(t, "questions about shears", shorn.asked, 0)
			b.env.Listener = Quiet{}
			b.Hurt(e, b.Damage(magic), 5)
			equal(t, "health of a lit one", m.Health, float32(8))
			b.pass(119)
			equal(t, "explosions too early", len(blasts.list), 0)
			b.pass(1)
			equal(t, "explosions", len(blasts.list) == 1 && blasts.list[0] == 3, true)
			equal(t, "is gone, also in parts", len(b.of("sulfur_cube")), 0)
			blasts.list = nil
		}
		least, most := int32(1000), int32(0)
		for range 1000 {
			e, _, x := b.sulfur("tnt", 0.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.data.ID(damageTypes, "minecraft:explosion")}, 1)
			least, most = min(least, x.Fuse), max(most, x.Fuse)
			b.Vanish(e)
		}
		equal(t, "fuse from an explosion", [2]int32{least, most}, [2]int32{15, 44})
		e, m, x := b.sulfur("tnt", 0.5, 64, 0.5)
		m.Fire = 100
		b.until("fire lights it", 40, func() bool { return x.Fuse > 0 })
		b.Vanish(e)
		b.env.Spells = testSpells{}
		p.Inventory.Set(p.Held, b.enchanted("diamond_sword"))
		e, _, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.hits(p, e, 7)
		b.until("a burning weapon lights it", 40, func() bool { return x.Fuse > 0 })
		b.Vanish(e)
		e, m, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.sulfurLights(e, x, 5)
		b.sulfurSwallows(e, m, b.stack("dirt", 1))
		b.pass(10)
		equal(t, "one that lost its TNT", [2]any{alive(e), x.Fuse}, [2]any{true, int32(-1)})
		b.Vanish(e)
		e, _, x = b.sulfur("tnt", 0.5, 64, 0.5)
		x.Fuse = 0
		saved := b.Save(e)
		b.Vanish(e)
		e, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		b.pass(1)
		equal(t, "one that was saved at the last moment", alive(e), false)

		e, m, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.sulfurLights(e, x, 90)
		fresh, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "a loaded one shows its fuse", fresh.Meta[b.Types.Of(e.Type, "SulfurCube", "MAX_FUSE")], any(int32(90)))
		b.pass(10)
		b.Hurt(e, b.Damage(inFire), 1)
		equal(t, "fire does not light it again", x.Fuse, int32(80))
		b.Kill(e)
		equal(t, "one that is killed", m.Dead(), true)
		b.Vanish(e)

		blasts.list = nil
		b.env.Listener = &pestMeddler{does: func(*entity.Entity) bool { return false }}
		e, _, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.sulfurLights(e, x, 2)
		b.pass(5)
		equal(t, "one that may not explode", [3]any{alive(e), x.Fuse, e.Meta[b.Types.Of(e.Type, "SulfurCube", "MAX_FUSE")]}, [3]any{true, int32(-1), any(int32(-1))})
		b.Vanish(e)
		b.env.Listener = &pestMeddler{does: func(e *entity.Entity) bool {
			b.Vanish(e)
			return true
		}}
		e, _, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.sulfurLights(e, x, 2)
		b.pass(5)
		b.env.Listener = Quiet{}
		e, m, _ = b.sulfur("", 0.5, 64, 0.5)
		sulfurExplodes(b.Entities, e, m, nil)
		equal(t, "explosions of others", len(blasts.list), 0)
		b.Vanish(e)
		grief := &griefs{}
		b.env.Blasts = grief
		for _, off := range []bool{false, true} {
			b.rules.off["minecraft:mob_griefing"] = off
			e, _, x = b.sulfur("tnt", 0.5, 64, 0.5)
			b.sulfurLights(e, x, 1)
			b.pass(1)
			equal(t, "keeps the blocks", grief.keeps, off)
		}
		b.env.Blasts = blasts
		e, m, x = b.sulfur("tnt", 0.5, 64, 0.5)
		b.hold(p, "flint_and_steel", 1)
		b.env.Listener = &pestMeddler{does: func(*entity.Entity) bool {
			b.sulfurSpits(e, m)
			x.show(b.Entities, e)
			return true
		}}
		equal(t, "lights one that loses its TNT then", b.Interact(p, e, Touch{}), true)
		equal(t, "fuse without TNT", x.Fuse, int32(-1))
		b.env.Listener = Quiet{}
		b.Vanish(e)
		e, _, x = b.sulfur("dirt", 0.5, 64, 0.5)
		b.hold(p, "flint_and_steel", 1)
		equal(t, "lights dirt", b.Interact(p, e, Touch{}), false)
		b.Hurt(e, b.Damage(inFire), 1)
		equal(t, "fuse of dirt", x.Fuse, int32(-1))
	}, "sulfur_cube")
}

func TestSulfurCubeBurnsOthers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.sulfur("magma_block", 0.5, 64, 0.5)
		p, _ := b.join("Anna", 0.9, 64, 0.5)
		cow, m := b.put("cow", 0.1, 64, 0.5)
		other, own, _ := b.sulfur("dirt", 0.5, 64, 0.9)
		_, stand := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.1})
		q, _ := b.join("Bela", 0.5, 64, 0.5)
		b.SetMode(q, Spectator)
		b.pass(3)
		equal(t, "the player", p.Health, float32(19))
		equal(t, "a cow", m.Health, float32(9))
		equal(t, "a spectator", q.Health, float32(20))
		equal(t, "a stand", stand.Health, float32(20))
		equal(t, "a cube with a block", [2]any{alive(other), own.Health}, [2]any{true, float32(8)})
		b.Vanish(cow)
		b.pass(8)
		b.AddEffect(p.Entity, Effect{ID: b.effect("fire_resistance"), Ticks: 1000}, ByUnknown, nil)
		health := p.Health
		b.pass(30)
		equal(t, "with fire resistance", p.Health >= health, true)
	}, "sulfur_cube")
}

// icyGround asks somebody about each block that a being forms.
type icyGround struct {
	testGround
	asked int
	ask   func(by *entity.Entity)
}

func (g *icyGround) Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, _ key.Key) bool {
	if g.asked++; g.ask != nil {
		g.ask(by)
	}
	return g.Change(l, at, to)
}

func TestSulfurCubeFreezes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		cold, ground := b.has("minecraft:frostbite"), &icyGround{}
		b.env.Ground = ground
		for _, c := range []struct {
			name, block, water string
			griefs, freezes    bool
		}{{"blue ice", "blue_ice", "water[level=0]", true, cold}, {"no griefing", "blue_ice", "water[level=0]", false, false}, {"flowing", "blue_ice", "water[level=1]", true, false}, {"packed ice", "packed_ice", "water[level=0]", true, false}, {"lava", "blue_ice", "lava[level=0]", true, false}} {
			b.blocks.Fill(-6, 63, -6, 6, 63, 6, c.water)
			b.blocks.Put(0, 63, 0, "stone")
			b.blocks.Put(1, 64, 0, "torch")
			b.rules.off["minecraft:mob_griefing"] = !c.griefs
			cow, x := b.put("cow", -1.5, 63, 0.5)
			x.Still = true
			e, _, _ := b.sulfur(c.block, 0.5, 64.3, 0.5)
			b.pass(8)
			n := 0
			for x := int32(-6); x <= 6; x++ {
				for z := int32(-6); z <= 6; z++ {
					if b.blockIn(x, 63, z) == "frosted_ice[age=0]" {
						n++
						if x*x+z*z >= 9 {
							t.Errorf("%s: ice at %d %d", c.name, x, z)
						}
					}
				}
			}
			want := 0
			if c.freezes {
				want = 25 - 3 // the stone, the water below the torch and the one with the cow stay
			}
			equal(t, c.name, n, want)
			b.Vanish(e)
			b.Vanish(cow)
			b.blocks.Put(1, 64, 0, "air")
		}
		if !cold {
			return
		}

		b.rules.off["minecraft:mob_griefing"] = false
		frozen := func(e *entity.Entity) bool {
			b.blocks.Fill(-6, 63, -6, 6, 63, 6, "water[level=0]")
			b.blocks.Put(0, 63, 0, "stone")
			b.pass(8)
			defer b.Vanish(e)
			return b.blockIn(1, 63, 0) != "water[level=0]"
		}
		e, _, _ := b.sulfur("blue_ice", 0.5, 64.3, 0.5)
		equal(t, "where it lands", frozen(e), true)
		e, _, _ = b.sulfur("blue_ice", 0.5, 64, 0.5)
		equal(t, "below one that has always been there", frozen(e), false) // measured: nobody asks before it moves
		b.blocks.Fill(0, 63, 0, 1, 63, 0, "stone")
		e, _, _ = b.sulfur("blue_ice", 1.2, 64, 0.5)
		b.pass(3)
		equal(t, "before it moves", b.blockIn(0, 63, 1), "water[level=0]")
		b.SetVelocity(e, geom.Vec3{X: -0.4})
		b.pass(8)
		equal(t, "in the next block", b.blockIn(0, 63, 1), "frosted_ice[age=0]")
		b.Vanish(e)
		e, _, _ = b.sulfur("blue_ice", 0.5, 64.8, 0.5)
		e.Set(b.known.noGravity, true)
		equal(t, "below one in the air", frozen(e), false)
		e, _, _ = b.sulfur("blue_ice", 0.5, 64, 0.5)
		boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0)
		equal(t, "sits", b.Seat(e, boat), true)
		equal(t, "below one in a boat", frozen(e), false)
		ground.asked, ground.ask = 0, b.Vanish
		e, _, _ = b.sulfur("blue_ice", 0.5, 64.3, 0.5)
		frozen(e)
		equal(t, "questions about one that goes with the first", ground.asked, 1)
	}, "sulfur_cube")
}

// TestSulfurCubesOfDatapacks has archetypes that the official 26.2 and 26.4.1 were asked about.
func TestSulfurCubesOfDatapacks(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		files := map[string]string{}
		file := func(name, items, mod, more string) {
			if mod != "" {
				mod = `{"attribute":"max_health","id":"` + mod + `","amount":5,"operation":"add_value"}`
			}
			files["data/"+strings.Replace(name, ":", sulfurFolder, 1)+".json"] = `{"items":` + items + `,"attribute_modifiers":[` + mod + `],"knockback_modifiers":{"horizontal_power":0.4,"vertical_power":0.1},
				"sound_settings":{"hit_sound":{"sound_id":"minecraft:entity.sulfur_cube.regular.hit","range":9},"push_sound":"entity.sulfur_cube.regular.push","push_sound_cooldown":1,"push_sound_impulse_threshold":0.1}` + more + `}`
		}
		harm := func(amount string, own bool) string {
			return fmt.Sprintf(`,"contact_damage":{"amount":%s,"damage_type":"minecraft:cactus","attribute_to_source":%t}`, amount, own)
		}
		const ground = `{"condition":"entity_properties","type":"entity_properties","entity":"this","predicate":{"flags":{"is_on_ground":true}}}`
		file("aa:low", `["minecraft:glass","gold_block"]`, "aa:low", harm("1.0", true))
		file("pk:high", `"minecraft:gold_block"`, "pk:high", harm(`{"type":"minecraft:uniform","min_inclusive":3,"max_exclusive":5}`, false)+`,"explosion":{"causes_fire":true,"fuse":30,"power":2}`)
		file("pk:tagged", `"#minecraft:wool"`, "pk:tagged", "")
		file("zz:last", `"gold_block"`, "zz:last", `,"explosion":{"causes_fire":false,"fuse":90,"power":7}`)
		file("pk:broken", `"bricks"`, "", `,"contact_damage":{"amount":1,"damage_type":"pk:nothing","attribute_to_source":false}`)
		file("pk:places", `"bookshelf"`, "", `,"location_based_effects":[
			{"effect":{"type":"attribute","id":"pk:here","attribute":"max_health","amount":{"type":"linear","base":5,"per_level_above_first":100},"operation":"add_value"},"requirements":`+ground+`},
			{"effect":{"type":"run_function","function":"pk:any"}}, {"effect":{"type":"run_function","function":"pk:ground"},"requirements":`+ground+`}]`)
		read, dir := b.data.Files, b.data.Dir
		t.Cleanup(func() { b.data.Files, b.data.Dir = read, dir })
		b.data.Files = func(path string) ([]byte, bool) {
			if text, ok := files[path]; ok {
				return []byte(text), true
			}
			return read(path)
		}
		b.data.Dir = func(prefix string) []string { return slices.Sorted(maps.Keys(files)) }
		all, err := b.readSulfurTraits()
		if err == nil || !strings.Contains(err.Error(), "data/pk/sulfur_cube_archetype/broken.json") {
			t.Errorf("warns with %v", err)
		}
		called := map[key.Key]int{}
		b.env.Call = func(_ *entity.Entity, name key.Key) { called[name]++ }
		cube := func(block string, x float64) (*entity.Entity, *Mob, *SulfurCube) {
			e, m, c := b.sulfur("", x, 64, 0.5)
			c.all = all
			b.sulfurSwallows(e, m, b.stack(block, 1))
			return e, m, c
		}

		for block, want := range map[string]float64{"glass": 13, "red_wool": 13, "gold_block": 23, "bricks": 8, "dirt": 8} {
			e, m, x := cube(block, 0.5)
			near(t, "health with "+block, m.Value(b.known.maxHealth), want)
			if block == "gold_block" {
				equal(t, "explosion", [3]any{x.trait.fuse, x.trait.power, x.trait.fire}, [3]any{int32(30), float32(2), true})
			}
			b.sulfurSpits(e, m)
			b.pass(1)
			near(t, "health after "+block, m.Value(b.known.maxHealth), 8)
			b.Vanish(e)
		}

		for block, least := range map[string]float32{"glass": 1, "gold_block": 3} {
			cow, x := b.put("cow", 0.9, 64, 0.5)
			e, m, _ := cube(block, 0.5)
			x.Still, m.Still = true, true
			b.pass(3)
			if lost := 10 - x.Health; lost < least || lost >= least+2 || block == "glass" && lost != 1 {
				t.Errorf("a cow loses %v to %s", lost, block)
			}
			equal(t, block+" is who did it", x.attacker == e.ID, true)
			m.Health, x.Health, x.pause = 0, 10, 0
			b.pass(3)
			equal(t, block+" hurts while the cube dies", x.Health <= 10-least, true)
			b.Vanish(cow)
			b.Vanish(e)
		}

		e, m, x := cube("gold_block", 0.5)
		m.Still, x.Fuse = true, 30
		b.pass(5)
		equal(t, "ticks left without a will of its own", x.Fuse, int32(25))
		m.Health = 0
		b.pass(5)
		equal(t, "ticks left while it dies", x.Fuse, int32(20))
		b.Vanish(e)
		x.divide(b.Entities, e)
		equal(t, "parts of one that was about to explode", len(b.of("sulfur_cube")), 0)

		e, m, _ = cube("bookshelf", 1.2)
		counts := func(about string, all, ground int) {
			t.Helper()
			if !b.has("minecraft:frostbite") { // the official servers before 26.4 do not know these effects
				all, ground = 0, 0
			}
			equal(t, about, [2]int{called["pk:any"], called["pk:ground"]}, [2]int{all, ground})
		}
		b.pass(3)
		counts("calls of one that stands", 2, 0)
		b.SetVelocity(e, geom.Vec3{X: -0.4, Y: -0.08})
		b.pass(2)
		counts("calls in the next block", 3, 1)
		higher := map[bool]float64{true: 13, false: 8}[b.has("minecraft:frostbite")]
		near(t, "health there", m.Value(b.known.maxHealth), higher)
		b.SetVelocity(e, geom.Vec3{Y: -0.08})
		if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
			t.Fatal(err)
		}
		m = e.Logic.(*Mob)
		b.pass(2)
		counts("calls after a change of the data", 3, 1)
		near(t, "health after a change of the data", m.Value(b.known.maxHealth), higher)
		b.equip(e, m, BodyArmor, b.env.Items.With(b.stack("bookshelf", 1), b.data.ID(components, "minecraft:custom_name"), "Novels"))
		b.pass(1)
		counts("calls after another block of the same kind", 3, 1)
		near(t, "health with that", m.Value(b.known.maxHealth), 8) // measured: what it has got goes until somebody asks anew
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.2, Y: 64, Z: 0.5}})
		b.SetVelocity(e, geom.Vec3{Y: -0.08})
		b.pass(2)
		counts("calls in the first block", 4, 2)
		near(t, "health there again", m.Value(b.known.maxHealth), higher)
		b.sulfurSpits(e, m)
		b.pass(1)
		near(t, "health without the block", m.Value(b.known.maxHealth), 8)
		b.pass(20)
		counts("calls without the block", 4, 2)
		b.Vanish(e)

		e, m, _ = cube("bookshelf", 1.2)
		b.pass(3)
		b.equip(e, m, BodyArmor, b.stack("dirt", 1))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.pass(2)
		counts("calls after it got to the next block with another one", 6, 2)
		near(t, "health there with another block", m.Value(b.known.maxHealth), 8)
		b.equip(e, m, BodyArmor, b.stack("bookshelf", 1)) // as commands do it
		b.pass(1)
		counts("calls in the first tick with the block again", 7, 3)
		near(t, "health with the block again", m.Value(b.known.maxHealth), higher)
		b.equip(e, m, BodyArmor, b.stack("dirt", 1))
		b.pass(1)
		near(t, "health without it", m.Value(b.known.maxHealth), 8)
		b.equip(e, m, BodyArmor, b.stack("bookshelf", 1))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.2, Y: 64, Z: 0.5}})
		b.pass(1)
		counts("calls for the block and the place at once", 9, 5)
		near(t, "health after both at once", m.Value(b.known.maxHealth), higher)
		b.Vanish(e)

		clear(called)
		b.env.Call = func(e *entity.Entity, name key.Key) {
			called[name]++
			if err := b.Rewrite(e, b.Save(e).Put("equipment", nbt.NewCompound().Put("body", b.env.Items.Encode(b.stack("dirt", 1))))); err != nil {
				t.Fatal(err)
			}
		}
		e, _, _ = cube("bookshelf", 1.2)
		b.pass(3)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.pass(3)
		counts("calls of a block that the first one replaces", 1, 0)
		near(t, "health with what the function gave it", e.Logic.(*Mob).Value(b.known.maxHealth), 8)
	}, "sulfur_cube")
}

func TestSulfurCubeInBucket(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		small, _, _ := b.sulfur("", 0.5, 64, 0.5)
		b.SetGrowth(small, -childhood)
		b.hold(p, "bucket", 1)
		equal(t, "scoops a small one", b.Interact(p, small, Touch{}), false)
		b.Vanish(small)
		for _, block := range []string{"", "tnt"} {
			e, _, _ := b.sulfur(block, 0.5, 64, 0.5)
			b.SetHealth(e, 5)
			e.Replace(b.known.customName, &text.Text{Value: "Bob"})
			b.hold(p, "bucket", 1)
			b.audience.near = nil
			equal(t, "scoops", b.Interact(p, e, Touch{}), true)
			equal(t, "is gone", len(b.of("sulfur_cube")), 0)
			equal(t, "sound", len(b.soundsOf("item.bucket.fill_sulfur_cube")), 1)
			full := p.Inventory.Get(p.Held)
			equal(t, "bucket", b.isItem(full, "minecraft:sulfur_cube_bucket"), true)
			kept, _ := b.Entities.own(full, bucketData).(*nbt.Compound)
			locked, _ := kept.Bool("age_locked")
			equal(t, "what the bucket keeps", [4]any{kept.Len(), number(kept, "age", -1), locked, kept.Has("age_locked")}, [4]any{3, int32(0), false, true})
			out := b.Hatch(b.level, nil, full, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, FromBucket)
			m, x := out.Logic.(*Mob), out.Logic.(*Mob).Nature.(*SulfurCube)
			want := item.Stack{}
			if block != "" {
				want = b.stack(block, 1)
			}
			equal(t, "block", m.Gear[BodyArmor], want)
			equal(t, "health, bucket and fuse", [3]any{m.Health, x.Bucket, x.Fuse}, [3]any{float32(5), true, int32(-1)})
			equal(t, "shows the bucket", out.Meta[b.Types.Of(e.Type, "SulfurCube", "FROM_BUCKET")], any(true))
			equal(t, "name", out.Meta[b.known.customName].(*text.Text).Value, any("Bob"))
			on, _ := b.again(out).Bool("from_bucket")
			equal(t, "saved bucket", on, true)
			b.Vanish(out)
		}

		b.SetMode(p, Creative)
		b.hold(p, "bucket", 1)
		e, m, _ := b.sulfur("dirt", 0.5, 64, 0.5)
		m.Still, m.Invulnerable = true, true
		e.Set(b.known.silent, true)
		var filled item.Stack
		b.env.Feats = func(by *entity.Entity, f feat.Feat) {
			if by == p.Entity && f.Kind == "minecraft:filled_bucket" {
				filled = f.Item
			}
		}
		equal(t, "scoops in creative mode", b.Interact(p, e, Touch{}), true)
		equal(t, "keeps its bucket", p.Inventory.Get(p.Held), b.stack("bucket", 1))
		full := 0
		for i := range allSlots {
			if b.isItem(p.Inventory.Get(i), "minecraft:sulfur_cube_bucket") {
				full++
			}
		}
		equal(t, "gets another one", full, 1)
		equal(t, "counts", b.isItem(filled, "minecraft:sulfur_cube_bucket"), true)
		out := b.Hatch(b.level, nil, filled, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, FromBucket)
		m = out.Logic.(*Mob)
		equal(t, "still, invulnerable and silent", [3]any{m.Still, m.Invulnerable, out.Meta[b.known.silent]}, [3]any{true, true, any(true)})
	}, "sulfur_cube")
}

func TestSulfurCubeAppears(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.rules.difficulty = peaceful
		w := &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}
		k := b.kinds[b.Types.ID("minecraft:sulfur_cube")]
		equal(t, "in peaceful worlds and the light", k.gentle && k.spawns(w, 1, geom.BlockPos{X: 8, Y: 64, Z: 8}), true)
		b.blocks.Put(8, 64, 8, "water[level=0]")
		equal(t, "in water", k.spawns(w, 1, geom.BlockPos{X: 8, Y: 64, Z: 8}), false)
		e, m, _ := b.sulfur("", 0.5, 64, 0.5)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "sulfur_cube_spawn_egg", 1)
		equal(t, "egg on a cube", b.Interact(p, e, Touch{}), true)
		equal(t, "how many", len(b.of("sulfur_cube")), 2)
		for _, sound := range []string{"hurt", "death", "jump", "squish"} {
			for _, age := range []int32{0, -childhood} {
				b.SetGrowth(e, age)
				if name, _, _ := m.kind.sound(m, sound); b.data.ID(sounds, name) == registry.None {
					t.Errorf("there is no sound %s", name)
				}
			}
		}
		equal(t, "dispensers put something on it", m.kind.wears(m, BodyArmor), false)
		b.SetGrowth(e, 0)
		boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0)
		b.pass(20)
		equal(t, "takes no seat", [2]any{e.Vehicle, len(boat.Riders)}, [2]any{entity.ID(0), 0})
	}, "sulfur_cube")
}

// thinkers runs a tick in which several workers think at once.
func (b *lab) thinkers() {
	m, tk := motion{b.Entities}, &tick.Tick{}
	regions := m.Regions(tk, nil)
	slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	regions = slices.Compact(regions)
	intents := make([][]tick.Intent, len(regions))
	var all sync.WaitGroup
	for n := range b.workers {
		all.Go(func() {
			for i := n; i < len(regions); i += len(b.workers) {
				var chunks []geom.ChunkPos
				for j := range int32(16) {
					chunks = append(chunks, geom.ChunkPos{X: regions[i].X<<2 + j&3, Z: regions[i].Z<<2 + j>>2})
				}
				intents[i] = m.Compute(tk, n, regions[i], chunks, nil)
			}
		})
	}
	all.Wait()
	list := slices.Concat(intents...)
	for i := range list {
		if in := &list[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, b.level, in) {
			in.Entity = 0
		}
	}
	for i := range list {
		b.commit(tk, b.level, &list[i])
	}
	b.sweep(tk)
}

func TestPestsOnAnyNumberOfWorkers(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			got := map[int]string{}
			for _, workers := range []int{1, 4} {
				b := newPackLab(t, version, &testSky{darkness: night})
				b.workers = make([]worker, workers)
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				b.hold(p, "dirt", 1)
				b.blocks.Fill(-40, 63, -40, 40, 63, -20, "stone")
				b.blocks.Fill(-40, 60, 20, 40, 63, 40, "water[level=0]")
				r := rand.New(rand.NewPCG(1, 1))
				for i := range 120 {
					x, z := r.Float64()*80-40, r.Float64()*80-40
					b.DropItem(b.level, geom.Vec3{X: z, Y: 64, Z: x}, geom.Vec3{}, b.stack("dirt", 1), 0)
					if kind := i % 6; kind < 5 {
						e, m := b.put([]string{"silverfish", "endermite", "enderman", "slime", "magma_cube"}[kind], x, 64, z)
						if x, ok := m.Nature.(*Slime); ok {
							x.become(b.Entities, e, 2)
						}
					} else if b.has("minecraft:sulfur_cube") {
						e, _, _ := b.sulfur([]string{"", "dirt", "magma_block", "blue_ice"}[i/6%4], x, 64, z)
						b.SetVelocity(e, geom.Vec3{X: r.Float64() - 0.5, Y: 0.3, Z: r.Float64() - 0.5})
					}
				}
				for range 100 {
					b.thinkers()
				}
				got[workers] = b.hash()
			}
			equal(t, "with four workers", got[4], got[1])
		})
	}
}

func TestEndermenNoticeHeadsLate(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for late := range int32(2) {
			b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
			e, _ := b.put("enderman", 0.5, 64, 10.5)
			b.pass(1)
			e.Age = int32(e.ID)&1 + late
			b.stare(p, e)
			b.pass(1)
			equal(t, "in the tick of the turn", b.looksOf(e), [2]bool{})
			b.pass(2)
			equal(t, "afterwards", b.looksOf(e), [2]bool{false, true})
			b.Look(p.Entity, geom.Rot{Yaw: p.Body.Rot.Yaw, Pitch: 90})
			b.pass(2)
			equal(t, "when the player looks down", b.looksOf(e), [2]bool{})
			b.Vanish(e)
		}
	}, "enderman")
}

func TestEndermenEscapeAllShots(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		start := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		for _, x := range []struct{ kind, potion string }{{"snowball", ""}, {"egg", ""}, {"small_fireball", ""}, {"arrow", ""}, {"splash_potion", "harming"}, {"splash_potion", "water"}} {
			water, jumps := x.potion == "water", 0
			for range 20 {
				e, m := b.put("enderman", 0.5, 64, 0.5)
				shot := Shot{Kind: b.Types.ID(key.MC(x.kind)), At: geom.Vec3{X: 3.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: -1}, Force: 1.5}
				if x.potion != "" {
					shot.Item = b.with(b.stack(x.kind, 1), "minecraft:potion_contents", nbt.NewCompound().Put("potion", "minecraft:"+x.potion))
				}
				b.Shoot(b.level, shot)
				for i := 0; i < 5 && e.Body.Pos == start && m.Health == 40; i++ {
					b.pass(1)
				}
				want := [2]float32{40, 0}
				if water {
					want[0] = 39
				} else if x.kind == "small_fireball" && !b.has("minecraft:cushion") {
					want[1] = scorchTicks
				}
				equal(t, x.kind+" "+x.potion+": health and fire", [2]float32{m.Health, float32(max(m.Fire, 0))}, want)
				if between(e.Body.Pos, start) > 1 {
					jumps++
				}
				for _, o := range append(b.of("chicken"), e) { // out of an egg
					b.Vanish(o)
				}
			}
			equal(t, x.kind+" "+x.potion+": it always jumps", jumps, 20)
		}
	}, "enderman")
}

func TestStepsSoundLikeWhatCarries(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-20, 64, 0, 20, 64, 0, "grass_block")
		b.join("Anna", 0.5, 65, 2.5)
		e, m := b.put("enderman", 0.5, 65, -0.2) // beside the row, but not with all of its feet
		m.Still = false
		b.audience.near = nil
		for range 60 {
			edit(e, func(to *entity.Body) { to.Pos.Y, to.Pos.Z, to.Vel = 65, -0.2, geom.Vec3{X: 0.2, Y: -0.0784} })
			if e.Body.Pos.X > 8 {
				b.setPlace(e, geom.Vec3{X: -8, Y: 65, Z: -0.2}, geom.Rot{})
			}
			b.pass(1)
		}
		if n := len(b.soundsOf("block.grass.step")); n < 3 {
			t.Errorf("%d steps on grass", n)
		}
		equal(t, "steps on stone", len(b.soundsOf("block.stone.step")), 0)
	}, "enderman")
}

func TestSlimesSwimUpToTheSurface(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-6, -6, 6, 6, 3)
		b.join("Anna", 0.5, 70, 0.5)
		for kind, want := range map[string]float64{"slime": 0, "magma_cube": 0, "cow": wadeDepth} {
			e, m := b.put(kind, 0.5, 60.5, 0.5)
			if x, ok := m.Nature.(*Slime); ok {
				x.become(b.Entities, e, 2)
			}
			least := math.Inf(1)
			for range 400 {
				before := e.Body.Vel.Y
				b.setPlace(e, geom.Vec3{X: 0.5, Y: e.Body.Pos.Y, Z: 0.5}, e.Body.Rot)
				b.pass(1)
				if m.fluids.Water > 0 && e.Body.Vel.Y-before*0.8 > 0.015 {
					least = min(least, m.fluids.Water)
				}
			}
			if math.Abs(least-want) > 0.15 {
				t.Errorf("a %s swims up in water %.2f deep, want %.2f", kind, least, want)
			}
			b.Vanish(e)
		}
	}, "enderman")
}

func TestThingsBreakAsTheyShould(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		opaque := func(rgb uint32) int32 { return int32(0xFF000000 | rgb) }
		for _, x := range []struct {
			kind   string
			brew   *nbt.Compound
			pieces int
			tint   int32
		}{
			{"snowball", nil, 1, 0}, {"egg", nil, 1, 0}, {"ender_pearl", nil, 0, 0},
			{"splash_potion", nbt.NewCompound().Put("potion", "minecraft:water"), 0, opaque(0x385DC6)},
			{"splash_potion", nbt.NewCompound().Put("potion", "minecraft:swiftness"), 0, opaque(0x33EBFF)},
			{"splash_potion", nbt.NewCompound().Put("potion", "minecraft:swiftness").Put("custom_color", int32(255)), 0, 255},
		} {
			b.audience.near, b.audience.watchers = nil, nil
			shot := Shot{Kind: b.Types.ID(key.MC(x.kind)), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1}
			if x.brew != nil {
				shot.Item = b.with(b.stack(x.kind, 1), "minecraft:potion_contents", x.brew)
			}
			b.Shoot(b.level, shot)
			b.until("it breaks", 40, func() bool { return len(b.of(x.kind)) == 0 })
			pieces := 0
			for _, m := range b.audience.watchers {
				if m, ok := m.(*out.EntityStatus); ok && m.Code == b.known.death {
					pieces++
				}
			}
			equal(t, x.kind+": pieces", pieces, x.pieces)
			for _, m := range b.audience.near {
				if m, ok := m.(*out.WorldEvent); ok && m.Data != 0 {
					equal(t, x.kind+": color", m.Data, x.tint)
				}
			}
			for _, e := range b.of("chicken") {
				b.Vanish(e)
			}
		}
	}, "ender_pearl")
}

func TestMobsAreHeardWhenTheyFall(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		older := b.data.Version.Protocol < dustWhole
		type fall struct {
			kind         string
			fall         float64
			sound        string
			dust, before int32 // bits of the ground, and in versions that leave out the last move
		}
		falls := []fall{
			{"enderman", 3, "", 0, 0}, {"enderman", 4, "hostile.small_fall", 40, 0}, {"enderman", 8, "hostile.big_fall", 80, 70},
			{"cow", 5, "generic.small_fall", 50, 40}, {"cow", 6, "generic.small_fall", 60, 50}, {"iron_golem", 6, "", 60, 50}, {"cow", 42, "generic.big_fall", 375, 375},
			{"goat", 9, "", 90, 80}, {"goat", 20, "generic.big_fall", 200, 180}, {"frog", 7, "", 70, 60}, {"frog", 10, "generic.small_fall", 100, 90},
			{"horse", 12, "", 90, 70}, {"llama", 12, "", 90, 70},
		}
		hoofs := map[string]bool{"horse": true, "llama": true} // only the ground is heard under them
		b.env.Listener = &ranger{wants: Landings}
		for i, x := range append(falls, falls...) {
			if i >= len(falls) {
				b.Entities.hears = Landings // others are asked now
			}
			e, m := b.put(x.kind, 0.5, 64+x.fall, 0.5)
			m.Still = false
			b.audience.near = nil
			b.until("it lands", 100, func() bool { return e.Body.OnGround })
			b.pass(1)
			name := fmt.Sprintf("%s from %v, asked %v", x.kind, x.fall, b.Entities.hears != 0)
			want := x.dust
			if older {
				want = x.before
			}
			dust, seen := last[*out.Particles](b.audience.near)
			equal(t, name+": dust", seen, want > 0)
			if seen {
				equal(t, name+": bits", [2]any{dust.Count, dust.Options}, [2]any{want, any(b.state("grass_block"))})
			}
			heard := ""
			for _, of := range []string{"generic.small_fall", "generic.big_fall", "hostile.small_fall", "hostile.big_fall"} {
				if n := len(b.soundsOf("entity." + of)); n > 0 {
					heard += of
				}
			}
			equal(t, name+": sound", heard, x.sound)
			ground := b.soundsOf("block.grass.fall")
			equal(t, name+": sound of the ground", len(ground) == 1, x.sound != "" || hoofs[x.kind])
			if len(ground) == 1 {
				equal(t, name+": volume and pitch", [2]float32{ground[0].Volume, ground[0].Pitch}, [2]float32{0.5, 0.75})
			}
			b.Vanish(e)
		}
	}, "enderman")
}

func TestMobsAreHeardInWater(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.shorePond(-6, -6, 6, 6, 3)
		b.join("Anna", 0.5, 70, 0.5)
		for kind, kin := range map[string]string{"silverfish": "hostile", "slime": "generic", "cow": "generic"} {
			e, _ := b.put(kind, 0.5, 66, 0.5)
			b.audience.near = nil
			var speed, last geom.Vec3
			b.until("it falls into the water", 40, func() bool {
				if len(b.soundsOf("entity."+kin+".splash")) > 0 {
					return true
				}
				last, speed = speed, e.Body.Vel
				return false
			})
			if b.data.Version.Data <= version263 { // the speed of the move itself, not what is left of it
				speed = last
			}
			splash := b.soundsOf("entity." + kin + ".splash")
			equal(t, kind+": splashes", len(splash), 1)
			near(t, kind+": volume", float64(splash[0].Volume), 0.2*math.Sqrt(0.2*speed.X*speed.X+speed.Y*speed.Y+0.2*speed.Z*speed.Z))
			for range 300 {
				edit(e, func(b *entity.Body) { b.Vel.X = 0.1 })
				if e.Body.Pos.X > 4 {
					b.setPlace(e, geom.Vec3{X: -4, Y: 62.5, Z: 0.5}, geom.Rot{})
				}
				b.pass(1)
			}
			equal(t, kind+": is heard while it swims", len(b.soundsOf("entity."+kin+".swim")) > 0, kind != "silverfish")
			b.Vanish(e)

			e, _ = b.put(kind, 0.5, 62, 0.5)
			b.audience.near = nil
			b.pass(1)
			equal(t, kind+": born in the water", len(b.soundsOf("entity."+kin+".splash")), 0)
			b.Vanish(e)
		}
	}, "enderman")
}

func TestEndermenJumpToTheirPrey(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
		hunts := func(z float64) (*entity.Entity, *Mob) {
			e, m := b.put("enderman", 0.5, 64, z)
			b.pass(1)
			b.stare(p, e)
			b.until("it is angry", 20, func() bool { return m.mind.target == p.ID })
			b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
			b.pass(2)
			return e, m
		}
		tries := map[int]int{}
		for range 60 {
			e, _ := hunts(30.5)
			n := b.until("it jumps", 200, func() bool {
				if e.Body.Pos.Z < 25 {
					return true
				}
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 30.5}, e.Body.Rot)
				return false
			})
			tries[(n-28)/2]++
			d := 30.5 - e.Body.Pos.Z
			if d < 10.5 || d > 20.5 || math.Abs(e.Body.Pos.X-0.5) > 4.5 {
				t.Fatalf("it jumps to %v", e.Body.Pos)
			}
			b.Vanish(e)
		}
		if n := tries[0] + tries[1]; n < 15 || n > 45 || tries[-1] > 0 {
			t.Errorf("tries until it jumps: %v", tries)
		}
	}, "enderman")
}

func TestJumpsThroughSpaceGoDownByWholeBlocks(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.blocks.Put(3, 64, 3, "water")
		b.blocks.Put(6, 65, 6, "stone")
		size := entity.Size{Width: 0.6, Height: 2.9}
		for _, x := range []struct {
			from, to float64
			ok       bool
			x        float64
		}{{66, 64, true, 0.5}, {66.44, 64.44, true, 0.5}, {64.25, 64.25, true, 0.5}, {66, 64, false, 3.5}, {67.5, 66.5, true, 6.5}, {65.5, 64.5, false, 6.5}} {
			spot, ok := b.landing(b.rooms[0], b.rooms[0].space, size, geom.Vec3{X: x.x, Y: x.from, Z: x.x})
			equal(t, fmt.Sprintf("room at %v from %v", x.x, x.from), ok, x.ok)
			if ok {
				near(t, fmt.Sprintf("height at %v from %v", x.x, x.from), spot.Y, x.to)
			}
		}
	}, "enderman")
}

func TestPlayersRaiseDustWhenTheyFall(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 70, 0.5)
		for _, y := range []float64{68, 66, 64.4} {
			b.Walk(p, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, false)
		}
		b.audience.near = nil
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, true)
		dust, seen := last[*out.Particles](b.audience.near)
		equal(t, "dust", seen, true)
		if want := map[bool]int32{true: 60, false: 50}[b.data.Version.Protocol >= dustWhole]; seen {
			equal(t, "bits of the ground", dust.Count, want)
		}
	}, "enderman")
}

func TestSulfurCubesRollUpNoSteps(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(3, 64, -2, 8, 64, 2, "white_carpet")
		e, _, _ := b.sulfur("dirt", 0.5, 64, 0.5)
		b.pass(2)
		b.audience.near = nil
		b.SetVelocity(e, geom.Vec3{X: 0.8})
		most := 0.0
		for range 40 {
			b.pass(1)
			most = max(most, e.Body.Pos.X)
		}
		equal(t, "it comes back from a carpet", [2]bool{most > 2, most < 2.52 && e.Body.Pos.X < most-1}, [2]bool{true, true})
		equal(t, "sounds of steps", len(b.soundsOf("block.grass.step")), 0)
		b.Vanish(e)
	}, "sulfur_cube")
}

func TestSulfurCubesBobInWater(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 61, -4, 4, 63, 4, "water[level=0]")
		for _, x := range []struct {
			block string
			at    [4]float64 // heights above the ground after 10, 19, 31 and 50 ticks
		}{{"dirt", [4]float64{-1.0014, -0.5901, -0.2067, -0.4672}}, {"white_wool", [4]float64{-0.7818, -0.5953, -0.2671, -0.4633}}, {"packed_ice", [4]float64{-1.2626, -1.6824, -2.0105, -2.4875}}} {
			e, _, _ := b.sulfur(x.block, 0.5, 64, 0.5)
			var got [4]float64
			b.pass(10)
			got[0] = e.Body.Pos.Y - 64
			b.pass(9)
			got[1] = e.Body.Pos.Y - 64
			b.pass(12)
			got[2] = e.Body.Pos.Y - 64
			b.pass(19)
			got[3] = e.Body.Pos.Y - 64
			for i := range got {
				if math.Abs(got[i]-x.at[i]) > 2e-4 {
					t.Errorf("%s: heights %v, want %v", x.block, got, x.at)
					break
				}
			}
			b.Vanish(e)
		}
	}, "sulfur_cube")
}

// lastBlast remembers how something exploded.
type lastBlast struct{ Blast }

func (x *lastBlast) Explode(_ *tick.Level, b Blast) { x.Blast = b }

func TestSulfurCubesExplodeLikeTNT(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		blast := &lastBlast{}
		b.env.Blasts = blast
		e, _, x := b.sulfur("tnt", 0.5, 64, 0.5)
		b.sulfurLights(e, x, 2)
		b.pass(5)
		equal(t, "rule about what drops", blast.Decay, "minecraft:tnt_explosion_drop_decay")
		near(t, "height", blast.At.Y, 64+0.06125)
	}, "sulfur_cube")
}

func TestLavaHisses(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i, c := range []struct {
			name, block string
			health      float32
			want        int
		}{{"player", "lava", 20, 1}, {"cow", "lava", 10, 1}, {"cow", "fire", 10, 0}, {"magma_cube", "lava", 10, 0}} {
			x := int32(4 * i)
			b.blocks.Put(x, 64, 0, c.block)
			e := p.Entity
			if i > 0 {
				e, _ = b.put(c.name, float64(x)+0.5, 64, 0.5)
			}
			l := LivingOf(e)
			l.Health, l.pause = c.health, 0
			b.audience.near = nil
			b.pass(2)
			equal(t, fmt.Sprint(c), len(b.soundsOf("entity.generic.burn")), c.want)
			b.blocks.Put(x, 64, 0, "air")
		}
		cow, _ := b.put("cow", 5.5, 64, 8.5)
		LivingOf(cow).pause, b.audience.near = 0, nil
		equal(t, "hurt from afar", b.Hurt(cow, b.Damage(inLava), 1), true)
		equal(t, "sounds from afar", len(b.soundsOf("entity.generic.burn")), 0)
	}, "enderman")
}

// TestSulfurCubeLeavesItsBlock kills cubes with a block that they took themselves, and with one that a command gave them.
func TestSulfurCubeLeavesItsBlock(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	given := func(more ...any) *entity.Entity {
		gear := nbt.NewCompound().Put("body", nbt.NewCompound().Put("id", "minecraft:dirt").Put("count", int32(1)))
		return b.load(t, "sulfur_cube", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, append(more, "Size", int32(1), "equipment", gear)...)
	}
	own := func() *entity.Entity {
		e, _, _ := b.sulfur("dirt", 0.5, 64, 0.5)
		return e
	}
	for _, x := range []struct {
		name string
		put  func() *entity.Entity
		want int32
	}{
		{"its own", own, 1}, {"a given one", func() *entity.Entity { return given() }, 0},
		{"a given one with a chance", func() *entity.Entity { return given("drop_chances", nbt.NewCompound().Put("body", float32(2))) }, 1},
	} {
		e := x.put()
		equal(t, x.name+": has it", e.Logic.(*Mob).Gear[BodyArmor], b.stack("dirt", 1))
		b.Hurt(e, b.Damage(anything), 1000)
		equal(t, x.name, b.dropped()["minecraft:dirt"], x.want)
		for _, o := range append(b.of("item"), b.of("sulfur_cube")...) {
			b.Vanish(o)
		}
	}
}

// TestHeartsShowWhatIsLost strikes with much more than a victim has.
func TestHeartsShowWhatIsLost(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	hearts := b.data.ID(particleTypes, "minecraft:damage_indicator")
	p.SetBase(b.known.attackDamage, 1000)
	for _, x := range []struct {
		name   string
		health float32
		want   int32
	}{{"endermite", 8, 4}, {"cow", 10, 5}, {"cow", 1, 0}} {
		e, m := b.put(x.name, 2, 64, 0.5)
		m.Health, b.audience.near = x.health, nil
		b.pass(20)
		b.settles(e, geom.Vec3{X: 2, Y: 64, Z: 0.5})
		equal(t, x.name+" is hit", b.Strike(p, e), true)
		var shown int32
		for _, o := range b.audience.near {
			if s, ok := o.(*out.Particles); ok && s.Type == hearts {
				shown += s.Count
			}
		}
		equal(t, fmt.Sprint("hearts of a ", x.name, " with ", x.health), shown, x.want)
	}
}

// TestWindChargesOfCommandsGetFaster lets one fly that nobody has thrown, and one of a player.
func TestWindChargesOfCommandsGetFaster(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 20.5)
	summoned := b.load(t, "wind_charge", geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, "Motion", doubles(geom.Vec3{X: 1}))
	thrown := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:wind_charge"), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 75, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
	speed := thrown.Body.Vel.X
	for n := range 3 {
		b.pass(1)
		near(t, "speed of a summoned one", summoned.Body.Vel.X, 1+0.1*float64(n+1))
		near(t, "speed of a thrown one", thrown.Body.Vel.X, speed)
	}
}

// TestTinySlimesDoNotHurry counts jumps at somebody who stands still.
func TestTinySlimesDoNotHurry(t *testing.T) {
	jumps := func(name string, size int32) (n int) {
		b := newPackLab(t, "26.4.1", &testSky{darkness: night})
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.put(name, 0.5, 64, 0.5)
		m.Nature.(*Slime).become(b.Entities, e, size)
		for range 1000 {
			p.Health, e.Body.Pos.X, e.Body.Pos.Z = 20, 0.5, 0.5
			was := e.Body.OnGround
			if b.pass(1); was && e.Body.Vel.Y > 0.2 {
				n++
			}
		}
		equal(t, fmt.Sprint(name, " of ", size, " has an aim"), m.mind.target, p.ID)
		return n
	}
	tiny, small := jumps("slime", 1), jumps("slime", 2)
	if tiny < 20 || tiny > 45 || small < 2*tiny*4/5 {
		t.Errorf("a tiny slime jumps %d times, one that hurts %d", tiny, small)
	}
}

func TestMagmaCubesOfOlderBuildsJumpAsOthers(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		usual := float64(float32(0.42))
		for _, size := range []int32{1, 2, 4} {
			for name, x := range map[string]struct{ base, want float64 }{
				"of an older build": {usual + float64(float32(0.1))*float64(size), usual},
				"of a plugin":       {1.5, 1.5},
			} {
				e, m := b.put("magma_cube", 0.5, 64, 0.5)
				m.Nature.(*Slime).become(b.Entities, e, size)
				m.SetBase(b.known.jumpStrength, x.base)
				fresh, err := b.Load(b.Save(e))
				if err != nil {
					t.Fatal(err)
				}
				near(t, fmt.Sprintf("size %d, %s: base of its jumps", size, name), LivingOf(fresh).Base(b.known.jumpStrength), x.want)
				b.Vanish(e)
			}
		}
	}, "enderman")
}

// TestWhoShunsOthersNeedsFirmGround counts how often a look finds a place. Official ones set out after .36 of their looks on flat ground, .57 when
// there is a floor above, .75 with two of them and never on glass.
func TestWhoShunsOthersNeedsFirmGround(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			ground string
			floors []int32
			share  float64
		}{{"stone", nil, 0.36}, {"stone", []int32{67}, 0.58}, {"stone", []int32{67, 70}, 0.75}, {"glass", nil, 0}, {"stone_slab", nil, 0}} {
			b.blocks.Fill(-24, 63, -24, 24, 63, 24, c.ground)
			b.blocks.Fill(-24, 64, -24, 24, 72, 24, "air")
			for _, y := range c.floors {
				b.blocks.Fill(-24, y, -24, 24, y, 24, "stone")
			}
			for _, kind := range []string{"creeper", "skeleton", "wolf", "wandering_trader"} {
				e, _ := b.put(kind, 0.5, 64, 0.5)
				th := b.shoreThought(e)
				from := geom.Vec3{X: 4.5, Y: 64, Z: 0.5}
				const looks = 1500
				found := 0
				for range looks {
					to, ok := th.hideout(from)
					if ok {
						found++
					}
					if ok && to.X > e.Body.Pos.X {
						t.Errorf("a %s runs to %v from somebody at %v", kind, to, from)
					}
				}
				if share := float64(found) / looks; math.Abs(share-c.share) > 0.05 || c.share == 0 && found > 0 {
					t.Errorf("a %s on %s with floors at %v finds a place in %.3f of its looks, want %.2f", kind, c.ground, c.floors, share, c.share)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestNobodyClimbsOutOfAHole has beings in a hole with water one block deep and walls of two. None of them goes for the top of the walls.
func TestNobodyClimbsOutOfAHole(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-2, 64, -2, 2, 65, 2, "glass")
		b.blocks.Fill(-1, 64, -1, 1, 64, 1, "water")
		b.blocks.Fill(-1, 65, -1, 1, 65, 1, "air")
		for _, kind := range []string{"cow", "armadillo", "goat"} {
			e, _ := b.put(kind, 0.5, 64, 0.5)
			top, way := 0.0, 0.0
			for range 1500 {
				was := e.Body.Pos
				b.pass(1)
				top, way = max(top, e.Body.Pos.Y), way+math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
			}
			if top > 65.25 || way < 1 {
				t.Errorf("a %s gets up to %.2f and swims %.1f blocks", kind, top, way)
			}
			b.exit(e, entity.Discarded)
		}
	})
}
