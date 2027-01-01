package entities

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// seaLab is a meadow with a lake from 50 to 63 that reaches 20 blocks in all directions, and somebody above it.
func seaLab(t *testing.T, version string) (*lab, *Player) {
	b := newPackLab(t, version, &testSky{})
	b.blocks.Fill(-21, 49, -21, 21, 63, 21, "stone")
	b.blocks.Fill(-20, 50, -20, 20, 63, 20, "water")
	p, _ := b.join("Anna", 0.5, 74, 0.5)
	return b, p
}

func (b *lab) seaBlow(by *entity.Entity) Source {
	return Source{Type: b.Damage(playerAttack).Type, By: by}
}

func (b *lab) seaGo(e *entity.Entity, x, y, z float64) {
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}})
}

// seaHears counts how often a sound was played around, and forgets it.
func (b *lab) seaHears(name string) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.Key("minecraft:entity."+name) {
			n++
		}
	}
	b.audience.near = nil
	return n
}

// --- schools ------------------------------------------------------------------------------------------------------------

func TestSchoolSizes(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		for name, most := range map[string]int32{"cod": codSchool, "salmon": salmonSchool, "tropical_fish": tropicalSchool} {
			for i := range 30 {
				b.put(name, float64(i%5)*2-4, 56+float64(i/5), 0.5)
			}
			largest := int32(0)
			for range 5 * schoolLooks / 20 { // they swim apart again
				schools := map[entity.ID]int32{}
				b.pass(20)
				for _, e := range b.of(name) {
					if x := schoolIn(e.Logic.(*Mob)); x.Leader != 0 {
						schools[x.Leader]++
						if schoolIn(b.level.Ents.ByID(x.Leader).Logic.(*Mob)).Leader != 0 {
							t.Errorf("%s: a leader of %s follows another one", v, name)
						}
					}
				}
				for _, n := range schools {
					largest = max(largest, n+1)
				}
			}
			if largest > most || largest < 3 {
				t.Errorf("%s: %d %s in a school of at most %d", v, largest, name, most)
			}
			for _, e := range b.of(name) {
				b.exit(e, entity.Discarded)
			}
		}
	}
}

// TestSchoolGathers has a crowd on a grid. On the official server nobody joins before the first look after 200 ticks. That one gathers all
// around at once, and they get a new way every 10 ticks, so that they swim close together.
func TestSchoolGathers(t *testing.T) {
	for _, kind := range []string{"cod", "salmon", "tropical_fish"} {
		moves, n := 0.0, 0.0
		for round := range 4 {
			b, _ := seaLab(t, "26.4.1")
			for range round { // every round has other numbers
				e, _ := b.put(kind, 0, 54, 0)
				b.exit(e, entity.Discarded)
			}
			for i := range 12 {
				b.put(kind, float64(5*(i%4))-7, 54+float64(3*(i%2)), float64(6*(i/4))-6)
			}
			alone := func() (n int) {
				for _, e := range b.of(kind) {
					if x := schoolIn(e.Logic.(*Mob)); x.Leader == 0 && x.Mates == 0 {
						n++
					}
				}
				return n
			}
			b.pass(schoolLooks - 1)
			equal(t, kind+": alone before the first look", alone(), 12)
			b.pass(schoolLater + 3)
			if n := alone(); round == 0 && n > 3 {
				t.Errorf("%s: %d of 12 are still alone after the first looks", kind, n)
			}
			b.pass(200)
			for range 800 {
				b.pass(1)
				for _, e := range b.of(kind) {
					if schoolIn(e.Logic.(*Mob)).Leader != 0 {
						if n++; math.Sqrt(between(e.Body.Vel, geom.Vec3{})) > 0.01 {
							moves++
						}
					}
				}
			}
		}
		if moves /= n; moves < 0.84 {
			t.Errorf("%s: mates swim in %.0f %% of the time", kind, 100*moves)
		}
	}
}

// TestSchoolFindsNewWays has a leader that is somewhere else in every tick. Official fish turn to where it is every 10 ticks.
func TestSchoolFindsNewWays(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	leader, x := b.put("cod", 0.5, 56, 0.5)
	x.Still = true
	_, m := b.put("cod", 6.5, 56, 0.5)
	schoolGathers(b.Entities, leader, x, &deed{n: codSchool})
	b.pass(20)
	var turns []int
	for i := range 100 {
		b.seaGo(leader, 0.5, 56, 0.5+float64(i%8))
		was := m.mind.goal
		if b.pass(1); m.mind.goal != was {
			turns = append(turns, i)
		}
	}
	equal(t, "turns in 100 ticks", len(turns), 10)
	for i := range turns[1:] {
		equal(t, "ticks between two turns", turns[i+1]-turns[i], schoolRenew)
	}
}

func TestSchoolLosesItsLeader(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	leader, _ := b.put("cod", 0.5, 56, 0.5)
	e, m := b.put("cod", 6.5, 56, 0.5)
	schoolGathers(b.Entities, leader, leader.Logic.(*Mob), &deed{n: codSchool})
	equal(t, "follows", schoolIn(m).Leader, leader.ID)
	b.until("it is with its leader", 200, func() bool { return between(e.Body.Pos, leader.Body.Pos) < 9 })
	b.seaGo(leader, -18.5, 56, 0.5)
	b.pass(5)
	equal(t, "follows one far away", schoolIn(m).Leader, entity.ID(0))
	schoolGathers(b.Entities, leader, leader.Logic.(*Mob), &deed{n: codSchool})
	b.exit(leader, entity.Killed)
	b.pass(5)
	equal(t, "follows a dead one", schoolIn(m).Leader, entity.ID(0))
}

func TestSchoolLosesItsMates(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	leader, m := b.put("cod", 0.5, 56, 0.5)
	e, _ := b.put("cod", 2.5, 56, 0.5)
	schoolGathers(b.Entities, leader, leader.Logic.(*Mob), &deed{n: codSchool})
	equal(t, "mates", schoolIn(m).Mates, int32(1))
	b.exit(e, entity.Killed)
	b.pass(schoolLooks)
	equal(t, "mates that are left", schoolIn(m).Mates, int32(0))
}

func TestSchoolIsFull(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	leader, _ := b.put("cod", 0.5, 56, 0.5)
	for i := range 4 {
		b.put("cod", 2.5, 56, float64(i))
		schoolGathers(b.Entities, leader, leader.Logic.(*Mob), &deed{n: 3})
	}
	equal(t, "mates", schoolIn(leader.Logic.(*Mob)).Mates, int32(2))
	follows := 0
	for _, e := range b.of("cod") {
		if schoolIn(e.Logic.(*Mob)).Leader == leader.ID {
			follows++
		}
	}
	equal(t, "follow", follows, 2)
}

func TestSchoolFleesFromPlayers(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("cod", 0.5, 56, 0.5)
	b.seaGo(p.Entity, 3.5, 56, 0.5)
	b.until("it is away", 200, func() bool { return between(e.Body.Pos, p.Body.Pos) > 49 })
}

func TestSalmonSizes(t *testing.T) {
	const n = 10000
	b := newPackLab(t, "26.4.1", &testSky{})
	var got [len(salmonSizes)]float64
	for range n {
		e := b.newMob(b.Types.ID("minecraft:salmon"), geom.Vec3{Y: 64})
		b.finish(e, b.level, Summoned)
		x := e.Logic.(*Mob).Nature.(*Salmon)
		got[x.Size]++
		equal(t, "width", e.Body.Size.Width, 0.7*salmonSizes[x.Size].scale)
		equal(t, "shown", e.Meta[b.Types.Of(e.Type, "Salmon", "DATA_TYPE")], any(x.Size))
	}
	for i, x := range salmonSizes {
		if want := [...]float64{30, 50, 15}[i] / 95; math.Abs(got[i]/n-want) > 0.02 {
			t.Errorf("%.3f are %s, want %.3f", got[i]/n, x.name, want)
		}
	}
}

func TestTropicalVarieties(t *testing.T) {
	const n = 10000
	b := newPackLab(t, "26.4.1", &testSky{})
	usual, seen := 0, map[int32]int{}
	for range n {
		seen[b.tropicalVariety(&shoal{})]++
	}
	for _, v := range tropicalUsual {
		usual += seen[v]
		if share := float64(seen[v]) / n; math.Abs(share-tropicalOdds/float64(len(tropicalUsual))) > 0.02 {
			t.Errorf("%.3f have the variety %d", share, v)
		}
	}
	if share := float64(usual) / n; math.Abs(share-tropicalOdds) > 0.02 {
		t.Errorf("%.3f have a usual variety", share)
	}
}

// TestTropicalSchoolsAppear lets schools appear in one chunk on one day. As on the official server 26.4.1 most have a usual variety,
// and one in ten starts with a fish that looks like no other.
func TestTropicalSchoolsAppear(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-40, 49, -40, 40, 63, 40, "water")
	kind := b.Types.ID("minecraft:tropical_fish")
	b.join("Anna", 40.5, 64, 8.5)
	odd, varieties := 0, map[int32]bool{}
	for school := range 100 {
		spawning{b.Entities}.Regions(&tick.Tick{Number: 400}, nil) // counts who is there
		for i := range int32(5) {
			b.commitSpawn(nil, b.level, &tick.Intent{Kind: tick.SpawnEntity, Pos: geom.BlockPos{X: 8 + 2*i, Y: 56, Z: 8}, State: registry.State(kind), Amount: float64(school+1) / 200})
		}
		var looks []int32
		for _, e := range b.of("tropical_fish") {
			looks = append(looks, e.Logic.(*Mob).Nature.(*TropicalFish).Variant)
			b.exit(e, entity.Discarded)
		}
		equal(t, "fish in a school", len(looks), 5)
		first := slices.IndexFunc(looks, func(v int32) bool { return slices.Contains(tropicalUsual[:], v) })
		if first != 0 {
			odd++
		}
		if first >= 0 {
			varieties[looks[first]] = true
			for _, v := range looks[first:] {
				equal(t, "variety of the others", v, looks[first])
			}
		}
	}
	if odd < 2 || odd > 25 || len(varieties) < 15 {
		t.Errorf("%d of 100 schools start with an odd fish, and there are %d varieties", odd, len(varieties))
	}
}

// TestTropicalSchoolsShareLuck looks at what tells the fish of one school from those of another.
func TestTropicalSchoolsShareLuck(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:zombie", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.join("Anna", 0.5, 64, 0.5)
	x, all, most := spawning{b.Entities}, map[float64]int{}, 0
	for n := range 200 {
		for _, k := range x.Regions(&tick.Tick{Number: uint64(n)}, nil) {
			for _, in := range x.Compute(&tick.Tick{Number: uint64(n)}, 0, k, []geom.ChunkPos{{X: k.X << 2, Z: k.Z << 2}}, nil) {
				all[in.Amount]++
				most = max(most, all[in.Amount])
			}
		}
	}
	if len(all) < 10 || most < 2 || most > 4 {
		t.Errorf("%d groups of up to %d", len(all), most)
	}
}

func TestSchoolInBuckets(t *testing.T) {
	const betty = 1025 | 3<<tropicalBody | 14<<tropicalPattern
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"cod", "salmon", "tropical_fish", "pufferfish"} {
			e, m := b.put(name, 1.5, 64, 0.5)
			switch x := m.Nature.(type) {
			case *Salmon:
				x.Size = 2
			case *TropicalFish:
				x.Variant = betty
			}
			b.hold(p, "water_bucket", 1)
			equal(t, v+": scoops "+name, b.Interact(p, e, Touch{}), true)
			equal(t, "still there", alive(e), false)
			st := p.Inventory.Get(p.Held)
			equal(t, "bucket", b.data.Items[st.Item].Key, key.MC(name+"_bucket"))
			o := b.Hatch(b.level, nil, st, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, FromBucket)
			saved := b.Save(o)
			from, _ := saved.Bool("FromBucket")
			equal(t, "from a bucket", from, true)
			equal(t, "shows it", o.Meta[b.Types.Of(o.Type, "AbstractFish", "FROM_BUCKET")], any(true))
			again, err := b.Load(saved.Clone())
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range []*entity.Entity{o, again} {
				switch y := x.Logic.(*Mob).Nature.(type) {
				case *Salmon:
					equal(t, "size", y.Size, int32(2))
					equal(t, "width", x.Body.Size.Width, float32(0.7)*1.5)
				case *TropicalFish:
					equal(t, "variety", y.Variant, int32(betty))
				}
				equal(t, "never vanishes", x.Logic.(*Mob).remains(x), true)
			}
			b.exit(o, entity.Discarded)
		}
		kinds, bettys, sizes := map[int32]int{}, map[int32]int{}, map[int32]int{}
		half := b.env.Items.With(b.stack("tropical_fish_bucket", 1), b.data.ID(components, "minecraft:tropical_fish/pattern"), "betty")
		for range 50 {
			pour := func(st item.Stack) nature {
				e := b.Hatch(b.level, nil, st, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, FromBucket)
				b.exit(e, entity.Discarded)
				return e.Logic.(*Mob).Nature
			}
			kinds[pour(b.stack("tropical_fish_bucket", 1)).(*TropicalFish).Variant]++
			sizes[pour(b.stack("salmon_bucket", 1)).(*Salmon).Size]++
			variant := pour(half).(*TropicalFish).Variant
			equal(t, "pattern that the bucket names", variant&(1<<tropicalBody-1), int32(betty&(1<<tropicalBody-1)))
			bettys[variant]++
		}
		if len(kinds) < 10 || len(bettys) < 10 || len(sizes) != len(salmonSizes) {
			t.Errorf("%s: buckets that say nothing have fish of %d varieties, %d bettys and salmon of %d sizes", v, len(kinds), len(bettys), len(sizes))
		}
	}
}

func TestSchoolVanishes(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("cod", 0.5, 56, 0.5)
	kept, _ := b.put("cod", 4.5, 56, 0.5)
	kept.Extra.PutBool(savedBucket, true)
	named, _ := b.put("cod", 2.5, 56, 0.5)
	named.Replace(b.known.customName, &text.Text{Value: "Bob"})
	b.seaGo(p.Entity, 0.5, 56+60, 0.5)
	b.pass(8)
	equal(t, "there 60 blocks away", alive(e), true)
	b.seaGo(p.Entity, 0.5, 56+66, 0.5)
	b.pass(8)
	equal(t, "there 66 blocks away", alive(e), false)
	equal(t, "one from a bucket", alive(kept), true)
	equal(t, "one with a name", alive(named), true)
}

func TestSchoolOnLand(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		for _, name := range []string{"cod", "salmon", "tropical_fish", "pufferfish"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			high := 0.0
			n := b.until("it is dead on land", 600, func() bool { high = max(high, e.Body.Pos.Y-64); return m.Dead() })
			if high < 0.5 || n < fullAir-drownsAt || n > fullAir-drownsAt+3*20 {
				t.Errorf("%s: %s hops %.1f high and lives for %d ticks", v, name, high, n)
			}
		}
	}
}

// seaEar counts what hurts beings.
type seaEar struct {
	Quiet
	hurts map[registry.ID]int
}

func (x *seaEar) Hurting(_ *entity.Entity, h *Hit) bool {
	x.hurts[h.Type]++
	return true
}

// TestSeaHurtsOnLand has the damage of the official servers: fish and squids drown in the air, others dry out.
func TestSeaHurtsOnLand(t *testing.T) {
	for _, v := range versions {
		for name, want := range map[string]key.Key{
			"cod": drowning, "salmon": drowning, "tropical_fish": drowning, "pufferfish": drowning, "squid": drowning, "glow_squid": drowning,
			"nautilus": driedOut, "dolphin": driedOut,
		} {
			b := newPackLab(t, v, &testSky{})
			ear := &seaEar{hurts: map[registry.ID]int{}}
			b.env.Listener = ear
			_, m := b.put(name, 0.5, 64, 0.5)
			m.Air = 0
			if x, ok := m.Nature.(*Dolphin); ok {
				x.Moistness = 0
			}
			b.pass(25)
			if len(ear.hurts) != 1 || ear.hurts[b.Damage(want).Type] == 0 {
				t.Errorf("%s: a %s on land suffers from %v, want %s", v, name, ear.hurts, want)
			}
		}
	}
}

func TestSalmonInAWaterfall(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-1, 64, -1, 1, 74, 1, "stone")
	b.blocks.Fill(0, 64, 0, 0, 73, 0, "water[level=8]")
	b.blocks.Fill(0, 74, 0, 0, 74, 0, "water")
	b.join("Anna", 0.5, 64, 9.5)
	leader, x := b.put("salmon", 0.5, 73, 0.5)
	x.Still, leader.Body.Vel = true, geom.Vec3{}
	e, _ := b.put("salmon", 0.5, 65, 0.5)
	schoolGathers(b.Entities, leader, leader.Logic.(*Mob), &deed{n: salmonSchool})
	b.until("it is up", 600, func() bool { return e.Body.Pos.Y > 69 })
}

// --- places -------------------------------------------------------------------------------------------------------------

func TestSeaPlaces(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(0, 20, 0, 8, 70, 8, "water")
		b.blocks.Fill(1, 57, 1, 1, 57, 1, "oak_slab[type=top,waterlogged=true]")
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		suits := func(name string, x, y int32) bool {
			d := dice(1)
			k := b.kinds[b.Types.ID(key.MC(name))]
			return k.spawns(w, d, geom.BlockPos{X: x, Y: y, Z: x})
		}
		for _, c := range []struct {
			name string
			x, y int32
			want bool
		}{
			{"cod", 4, 49, false}, {"cod", 4, 50, true}, {"cod", 4, 63, true}, {"cod", 4, 64, false}, {"cod", 1, 56, false}, {"cod", 1, 58, true},
			{"nautilus", 4, 37, false}, {"nautilus", 4, 38, true}, {"nautilus", 4, 59, false}, {"glow_squid", 4, 25, false}, {"nautilus", 4, 58, true},
			{"tropical_fish", 4, 30, false}, {"tropical_fish", 4, 55, true}, {"pufferfish", 4, 55, true}, {"salmon", 4, 70, false},
		} {
			equal(t, v+": "+c.name+" appears", suits(c.name, c.x, c.y), c.want)
		}
		column := b.blocks.Column(geom.ChunkPos{})
		for i := range column.Sec {
			if err := column.SetLevels(world.Sky, i, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
		}
		equal(t, v+": a glow squid in the dark", suits("glow_squid", 4, 30), true)
		equal(t, "a glow squid too high up", suits("glow_squid", 4, 31), false)
		for i := range column.Sec {
			if err := column.SetLevels(world.Glow, i, world.Uniform(true)); err != nil {
				t.Fatal(err)
			}
		}
		equal(t, "a glow squid beside a lamp", suits("glow_squid", 4, 30), false)
	}
}

func TestSeaPlacesByBiome(t *testing.T) {
	const n = 20000
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(0, 20, 0, 8, 70, 8, "water")
		w, d := &b.workers[0], dice(1)
		w.enter(b.Entities, b.rooms[0])
		here := w.room.Biome(geom.BlockPos{X: 4, Y: 30, Z: 4})
		suits := func(name string, y int32) bool {
			return b.kinds[b.Types.ID(key.MC(name))].spawns(w, dice(d.next()), geom.BlockPos{X: 4, Y: y, Z: 4})
		}
		tags := b.data.Tags[biomes]
		tags["minecraft:allows_tropical_fish_spawns_at_any_height"] = []registry.ID{here}
		equal(t, v+": a tropical fish in a cave", suits("tropical_fish", 30), true)
		equal(t, "a cod in a cave", suits("cod", 30), false)
		tags["minecraft:reduce_water_ambient_spawns"] = []registry.ID{here}
		got := 0
		for range n {
			if suits("salmon", 55) {
				got++
			}
		}
		if share := float64(got) / n; math.Abs(share-schoolRiver) > 0.005 {
			t.Errorf("%s: %.3f of the salmon appear in a river", v, share)
		}
	}
}

// --- pufferfish ---------------------------------------------------------------------------------------------------------

func TestPufferFears(t *testing.T) {
	for _, v := range versions {
		for name, scary := range map[string]bool{"cod": false, "turtle": false, "cow": true, "axolotl": true, "zombie": true} {
			b, _ := seaLab(t, v)
			_, m := b.put("pufferfish", 0.5, 56, 0.5)
			_, x := b.put(name, 1.5, 56, 0.5)
			x.Still = true
			b.pass(pufferLooks)
			equal(t, v+": afraid of "+name, m.Nature.(*Pufferfish).Puff > 0, scary)
		}
		for mode, scary := range map[Mode]bool{Survival: true, Adventure: true, Creative: false, Spectator: false} {
			b, p := seaLab(t, v)
			_, m := b.put("pufferfish", 0.5, 56, 0.5)
			p.Mode = mode
			b.seaGo(p.Entity, 1.5, 56, 0.5)
			b.pass(pufferLooks)
			equal(t, fmt.Sprint(v, ": afraid in mode ", mode), m.Nature.(*Pufferfish).Puff > 0, scary)
		}
	}
}

func TestPufferGrowsAndShrinks(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("pufferfish", 0.5, 56, 0.5)
		b.kinds[e.Type].goals = nil
		x := m.Nature.(*Pufferfish)
		equal(t, "size", b.pufferWidth(e), float32(0.35))
		stay := func() bool {
			b.seaGo(p.Entity, e.Body.Pos.X+1.8, e.Body.Pos.Y, e.Body.Pos.Z)
			return x.Puff == pufferFull
		}
		b.seaGo(p.Entity, 2.3, 56, 0.5)
		b.pass(pufferLooks)
		equal(t, "at once", x.Puff, int32(1))
		equal(t, "size", b.pufferWidth(e), float32(0.49))
		x.quiet = pufferSinks - 2
		n := b.until("it is as big as it gets", 60, stay)
		if n < pufferSwells-2 || n > pufferSwells+2 {
			t.Errorf("%s: full after %d ticks", v, n)
		}
		equal(t, "size", b.pufferWidth(e), float32(0.7))
		equal(t, "shows it", e.Meta[b.Types.Of(e.Type, "Pufferfish", "PUFF_STATE")], any(int32(2)))
		state, _ := b.Save(e).Int32("PuffState")
		equal(t, "saved", state, int32(2))
		b.seaGo(p.Entity, 10.5, 56, 0.5)
		n = b.until("it is smaller", 80, func() bool { return x.Puff == 1 })
		n += b.until("it is small", 80, func() bool { return x.Puff == 0 })
		if n < pufferFlat-2 || n > pufferFlat+2 {
			t.Errorf("%s: small again after %d ticks", v, n)
		}
	}
}

// TestPufferGrowsBesideAWall has one in a shaft. The official server moves it in the tick in which it grows, so that it is in no wall.
func TestPufferGrowsBesideAWall(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		b.blocks.Fill(-1, 50, -1, 1, 62, 1, "stone")
		b.blocks.Fill(0, 51, 0, 0, 60, 0, "water")
		e, m := b.put("pufferfish", 0.5, 56, 0.5)
		pufferPuffs(b.Entities, e, m, &deed{n: 1})
		edit(e, func(b *entity.Body) { b.Pos = geom.Vec3{X: 0.755, Y: 60.51, Z: 0.245} })
		pufferPuffs(b.Entities, e, m, &deed{n: 2})
		near(t, v+": east", e.Body.Pos.X, 0.65)
		near(t, v+": up", e.Body.Pos.Y, 60.3)
		near(t, v+": south", e.Body.Pos.Z, 0.35)
		b.seaGo(p.Entity, 0.5, 51, 0.5)
		b.pass(400)
		if q := e.Body.Pos; q.X < 0 || q.X > 1 || q.Z < 0 || q.Z > 1 || m.Health < 3 {
			t.Errorf("%s: it is at %v with %v points of health", v, q, m.Health)
		}
	}
}

func TestPufferFearsArmorStands(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		_, m := b.put("pufferfish", 0.5, 56, 0.5)
		_, x := b.stand(t, geom.Vec3{X: 0.9, Y: 56, Z: 0.5}, "NoGravity", int8(1))
		b.pass(pufferLooks)
		equal(t, v+": size next to an armor stand", m.Nature.(*Pufferfish).Puff, int32(1))
		b.pass(pufferSwells + 10)
		equal(t, "size after a while", m.Nature.(*Pufferfish).Puff, int32(pufferFull))
		equal(t, "sounds and harm", [2]any{b.seaHears("puffer_fish.sting"), x.Health}, [2]any{0, float32(20)})
	}
}

// TestPufferReach has the numbers of the official servers, where players are stung from farther away than mobs, but not from above.
func TestPufferReach(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			who   string
			far   float64 // between their boxes
			above float64
			stung bool
		}{{"player", 0.95, 0, true}, {"player", 1.05, 0, false}, {"player", 0.3, 0.45, true}, {"player", 0.3, 0.55, false}, {"cow", 0.25, 0, true}, {"cow", 0.35, 0, false}} {
			b, p := seaLab(t, v)
			e, m := b.put("pufferfish", 0.5, 56, 0.5)
			m.Nature.(*Pufferfish).Puff, m.Still = pufferFull, false
			b.kinds[e.Type].goals = nil
			b.resize(e, m)
			victim, l := p.Entity, &p.Living
			if c.who != "player" {
				o, x := b.put(c.who, 10.5, 56, 0.5)
				victim, l, x.Still = o, &x.Living, true
			}
			health := l.Health
			high := 56.0
			if c.above > 0 {
				high += float64(e.Body.Size.Height) + c.above
			}
			b.seaGo(victim, 0.5+float64(e.Body.Size.Width+victim.Body.Size.Width)/2+c.far, high, 0.5)
			b.audience.near = nil
			b.pass(1)
			equal(t, fmt.Sprintf("%s: a %s is stung from %.2f blocks away and %.2f above", v, c.who, c.far, c.above), l.Health < health, c.stung)
			equal(t, "others hear it", b.seaHears("puffer_fish.sting") > 0, c.stung && c.who != "player")
		}
	}
}

func (b *lab) pufferWidth(e *entity.Entity) float32 {
	return float32(math.Round(float64(e.Body.Size.Width)*100) / 100)
}

func TestPufferStings(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			puff       int32
			difficulty uint8
			harm       float32
			poison     int32
		}{
			{1, easy, 2, 60}, {1, normal, 2, 60}, {1, hard, 3, 60}, {2, easy, 2.5, 120}, {2, normal, 3, 120}, {2, hard, 4.5, 120}, {2, peaceful, 0, 0},
		} {
			b, p := seaLab(t, v)
			b.rules.difficulty = c.difficulty
			client := p.Client.(*testClient)
			e, m := b.put("pufferfish", 0.5, 56, 0.5)
			m.Nature.(*Pufferfish).Puff = c.puff
			b.resize(e, m)
			b.seaGo(p.Entity, 0.5, 56, 0.5)
			b.pass(1)
			equal(t, v+": health", p.Health, 20-c.harm)
			x, ok := p.effect(b.effect("poison"))
			equal(t, "poisoned", ok, c.poison > 0)
			if ok && (x.Ticks > c.poison || x.Ticks < c.poison-2) {
				t.Errorf("%s: poison for %d ticks, want %d", v, x.Ticks, c.poison)
			}
			if event, heard := last[*out.Event](client.got); c.poison > 0 && (!heard || event.Code != pufferStung) {
				t.Errorf("%s: the player hears nothing", v)
			}
		}
	}
}

func TestPufferStingsMobs(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("pufferfish", 0.5, 56, 0.5)
		m.Nature.(*Pufferfish).Puff = 1
		b.resize(e, m)
		z, x := b.put("creeper", 0.5, 56, 0.5)
		c, y := b.put("cod", 0.5, 56, 0.5)
		b.pass(1)
		equal(t, v+": health of a creeper", x.Health, float32(18))
		equal(t, "whom it blames", x.attacker, e.ID)
		equal(t, "health of a cod", y.Health, float32(3))
		b.exit(z, entity.Discarded)
		b.exit(c, entity.Discarded)
		b.Hurt(e, b.seaBlow(p.Entity), 100)
		cow, w := b.put("cow", 0.5, 56, 0.5)
		for range deathLasts - 5 {
			at := e.Body.Pos
			b.seaGo(p.Entity, at.X, at.Y, at.Z)
			b.seaGo(cow, at.X, at.Y, at.Z)
			b.pass(1)
		}
		equal(t, "a dying one stings a cow", w.Health < 10, false)
		equal(t, "a dying one stings a player", p.Health < 20, true)
	}
}

// --- squid --------------------------------------------------------------------------------------------------------------

// TestWhereSwimmersAre looks at how long they are in the lowest block of a pond.
func TestWhereSwimmersAre(t *testing.T) {
	const ticks, each = 2000, 8
	for name, sinks := range map[string]bool{"cod": false, "salmon": false, "tropical_fish": false, "pufferfish": false, "tadpole": false, "nautilus": false, "guardian": true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.blocks.Fill(-9, 57, -9, 9, 63, 9, "stone")
		b.blocks.Fill(-8, 58, -8, 8, 63, 8, "water")
		b.join("Anna", 20.5, 64, 0.5)
		low := 0
		for i := range each {
			b.put(name, float64(i-4)+0.5, 61, 0.5)
		}
		for range ticks {
			b.pass(1)
			for _, e := range b.of(name) {
				if e.Body.Pos.Y < 59 {
					low++
				}
			}
		}
		if share := float64(low) / (ticks * each); share > 0.5 != sinks {
			t.Errorf("%s: %.0f %% of the time in the lowest block", name, share*100)
		}
	}
}

func TestSquidInAPool(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"squid", "glow_squid"} {
			b := newPackLab(t, v, &testSky{})
			b.blocks.Fill(-2, 63, -2, 2, 66, 2, "stone")
			b.blocks.Fill(-1, 64, -1, 1, 66, 1, "water")
			b.join("Anna", 0.5, 70, 0.5)
			e, m := b.put(name, 0.5, 65, 0.5)
			way, was := 0.0, e.Body.Pos
			for range 2000 {
				b.pass(1)
				way += math.Sqrt(between(e.Body.Pos, was))
				if was = e.Body.Pos; math.Abs(was.X-0.5) > 1.5 || math.Abs(was.Z-0.5) > 1.5 || was.Y < 64 || was.Y > 67 {
					t.Fatalf("%s: a %s is out of its pool at %v", v, name, was)
				}
			}
			if way < 20 || m.Dead() {
				t.Errorf("%s: a %s swims %.1f blocks, dead %v", v, name, way, m.Dead())
			}
			equal(t, "says that it pushes", count[*out.EntityStatus](b.audience.watchers) > 10, true)
		}
	}
}

func TestSquidWithoutAWill(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		for _, name := range []string{"squid", "glow_squid"} {
			for who, dulls := range map[string]func(*entity.Entity, *Mob){
				"without a will": func(_ *entity.Entity, m *Mob) { m.Dull = true },
				"without a goal": func(e *entity.Entity, _ *Mob) { b.Mute(e, 0, true) },
			} {
				e, m := b.put(name, 0.5, 58, 0.5)
				dulls(e, m)
				b.pass(400)
				near(t, v+": how far a "+name+" "+who+" swims", math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5), 0)
				b.Hurt(e, b.seaBlow(p.Entity), 1)
				b.pass(100)
				at := e.Body.Pos
				if b.pass(100); between(e.Body.Pos, at) > 0.01 || m.Dead() {
					t.Errorf("%s: a %s %s swims on after a hit, from %v to %v, dead %v", v, name, who, at, e.Body.Pos, m.Dead())
				}
				b.exit(e, entity.Discarded)
			}
		}
	}
}

func TestSquidOnLand(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		e, m := b.put("squid", 0.5, 64, 0.5)
		n := b.until("it is dead", 600, m.Dead)
		if n < 15*20 || n > 25*20 {
			t.Errorf("%s: it lives for %d ticks", v, n)
		}
		near(t, v+": how far it is", math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5), 0)
	}
}

// TestMonumentsKeepOthersOut has the lists of the structure itself: no water animals of the kinds that it names.
func TestMonumentsKeepOthersOut(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.builds("minecraft:monument", []int32{0, 60, 0, 4, 70, 4}, []int32{16, 60, 0, 20, 70, 4})
		for group, empty := range map[string]bool{"axolotls": true, "underground_water_creature": true, "water_ambient": false} {
			i := uint8(slices.IndexFunc(b.data.Categories, func(c registry.Category) bool { return c.Name == group }))
			biome := b.habitatOf(map[string][]spawnEntry{group: {{Type: "minecraft:cod", Weight: 1}}})
			equal(t, "nothing of "+group+" between its pieces", len(b.haunted(b.rooms[0], &biome, i, geom.BlockPos{X: 10, Y: 64, Z: 2}).spawns[i]) == 0, empty)
			equal(t, "nothing of "+group+" outside", len(b.haunted(b.rooms[0], &biome, i, geom.BlockPos{X: 21, Y: 64, Z: 2}).spawns[i]) == 0, false)
		}
	})
}

func TestSquidResistsTheCurrent(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-8, 64, -1, 8, 66, 1, "stone")
	for x := int32(-7); x <= 0; x++ {
		b.blocks.Fill(x, 64, 0, x, 65, 0, "water[level="+string(rune('0'+(x+7)))+"]")
	}
	b.join("Anna", 0.5, 70, 0.5)
	e, m := b.put("squid", -4, 64, 0.5)
	m.Still = true
	b.pass(100)
	near(t, "where it is", e.Body.Pos.X, -4)
}

func TestSquidInks(t *testing.T) {
	for _, v := range versions {
		for _, wet := range []bool{true, false} {
			b, p := seaLab(t, v)
			y := 56.0
			if !wet {
				y = 64
				b.blocks.Fill(-5, 63, -5, 5, 63, 5, "stone")
			}
			e, m := b.put("glow_squid", 0.5, y, 0.5)
			b.seaGo(p.Entity, 2.5, y, 0.5)
			b.pass(2)
			b.audience.near = nil
			b.Hurt(e, b.seaBlow(p.Entity), 1)
			ink, seen := last[*out.Particles](b.audience.near)
			equal(t, v+": drops of ink", count[*out.Particles](b.audience.near), map[bool]int{true: squidInk}[wet])
			equal(t, v+": ink", seen && ink.Count == 0 && ink.Spread[1] < 0 && ink.Type == b.data.ID("minecraft:particle_type", "minecraft:glow_squid_ink"), wet)
			x, slot := m.Nature.(*Squid), b.Types.Of(e.Type, "GlowSquid", "DATA_DARK_TICKS_REMAINING")
			equal(t, "dark", x.Dark, int32(glowSquidDark))
			equal(t, "shows it", e.Meta[slot], any(int32(glowSquidDark)))
			if !wet {
				continue
			}
			b.pass(3)
			saved, _ := b.Save(e).Int32("DarkTicksRemaining")
			equal(t, "saved", saved, int32(glowSquidDark-3))
			for range squidFears / 2 {
				from := e.Body.Pos
				b.pass(1)
				far := math.Sqrt(between(from, p.Body.Pos))
				if far >= squidFlight {
					break
				}
				near(t, v+": height that it swims", x.way.Y, 0)
				near(t, v+": haste from there", math.Round(math.Hypot(x.way.X, x.way.Z)*1e4)/1e4, math.Round(math.Hypot(from.X-p.Body.Pos.X, from.Z-p.Body.Pos.Z)*(3-max(far-5, 0)/5)/20*1e4)/1e4)
			}
			b.until("its light comes back", glowSquidDark, func() bool { return x.Dark == glowSquidDims/2 })
			equal(t, "shows how it comes back", e.Meta[slot], any(int32(glowSquidDims/2)))
			b.pass(glowSquidDims)
			equal(t, "dark after a while", e.Meta[slot], any(int32(0)))
		}
	}
}

// TestSquidInksBehindIt has what the official servers show: the ink leaves a squid at the end of its arms, whichever way it lies, and only
// somebody who hurts it makes it squirt.
func TestSquidInksBehindIt(t *testing.T) {
	for _, name := range []string{"squid", "glow_squid"} {
		b, p := seaLab(t, "26.4.1")
		e, m := b.put(name, 0.5, 56, 0.5)
		m.fluids.Water, m.Nature.(*Squid).led = 1, lean{yaw: 90, tilt: 90} // it swims to -x
		b.audience.near = nil
		b.Hurt(e, Source{Type: b.Damage("minecraft:hot_floor").Type}, 1)
		equal(t, "drops of a "+name+" on hot ground", count[*out.Particles](b.audience.near), 0)
		equal(t, "squirts", b.seaHears(name+".squirt"), 0)
		m.pause = 0
		b.Hurt(e, b.seaBlow(p.Entity), 1)
		equal(t, "drops of a "+name, count[*out.Particles](b.audience.near), squidInk)
		for _, x := range b.audience.near {
			ink, ok := x.(*out.Particles)
			if !ok {
				continue
			}
			near(t, "where the ink starts", math.Sqrt(between(ink.At, plus(e.Body.Pos, geom.Vec3{X: 1, Y: 0.5}))), 0)
			if far := ink.Spread[0]; far < squidInkLeast || far > squidInkLeast+squidInkMore || max(math.Abs(float64(ink.Spread[1])), math.Abs(float64(ink.Spread[2]))) > float64(far)*squidInkSide {
				t.Errorf("a drop flies along %v", ink.Spread)
			}
		}
		for _, x := range []string{"hurt", "squirt"} {
			if x := b.soundsOf("entity." + name + "." + x); len(x) != 1 || x[0].Volume != 0.4 {
				t.Errorf("sounds of a %s: %v", name, x)
			}
		}
	}
}

// TestSquidLeans has the law of the official servers: the body follows the way of the squid by a tenth in each tick.
func TestSquidLeans(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, m := b.put("squid", 0.5, 56, 0.5)
	x, want := m.Nature.(*Squid), 0.0
	b.pass(1)
	for range 200 {
		want = x.leans.tilt
		b.pass(1)
		v := e.Body.Vel
		want += (math.Atan2(math.Hypot(v.X, v.Z), v.Y)*180/math.Pi - want) * 0.1
		near(t, "tilt", x.leans.tilt, want)
	}
}

func TestSquidPlacesAndBabies(t *testing.T) {
	const n = 10000
	b := newPackLab(t, "26.4.1", &testSky{})
	for name, share := range map[string]float64{"squid": farmBabies, "glow_squid": farmBabies, "dolphin": dolphinBabies, "cod": 0} {
		got := map[Reason]int{}
		for i := range 3 * n {
			e, why := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{Y: 64}), []Reason{Naturally, Hatched, Summoned}[i%3]
			b.finish(e, b.level, why)
			if e.Logic.(*Mob).Baby() {
				got[why]++
			}
		}
		if s := float64(got[Naturally]) / n; math.Abs(s-share) > 0.012 || got[Hatched]+got[Summoned] > 0 {
			t.Errorf("%v of %d %s are babies, want %.2f of the natural ones", got, n, name, share)
		}
	}
}

// --- dolphins -----------------------------------------------------------------------------------------------------------

// dolphinFriend lets a player swim fast, as its client says.
func (b *lab) dolphinFriend(p *Player) {
	p.SetFlag(b.known.flags, flagSprinting, true)
	p.SetFlag(b.known.flags, flagSwimming, true)
}

func TestDolphinGivesGrace(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			far   float64
			boat  bool
			grace bool
		}{{8.9, false, true}, {9.1, false, false}, {5, true, false}} {
			b, p := seaLab(t, v)
			depth := 56.0
			if c.boat {
				depth = 61
			}
			e, m := b.put("dolphin", 0.5, depth, 0.5)
			b.seaGo(p.Entity, 0.5+c.far, 56, 0.5)
			if c.boat {
				b.seaGo(p.Entity, 0.5+c.far, 63.6, 0.5)
				equal(t, "sits in a boat", b.Mount(p.Entity, b.launch("oak_boat", 0.5+c.far, 63.6, 0.5)), true)
			} else {
				b.dolphinFriend(p)
			}
			id := b.effect("dolphins_grace")
			for range 2 * dolphinRenews {
				if !c.boat {
					b.dolphinFriend(p)
				}
				b.seaGo(e, 0.5, depth, 0.5)
				b.pass(1)
			}
			_, ok := p.effect(id)
			equal(t, v+": grace", ok, c.grace)
			if !c.grace {
				continue
			}
			for _, far := range []float64{14.9, 15.3} {
				m.Still = true
				b.seaGo(e, 0.5, 56, 0.5)
				b.seaGo(p.Entity, 0.5, 56, 0.5)
				m.Still = false
				b.RemoveEffect(p.Entity, id, ByOrder)
				for range 2 * dolphinRenews {
					at := e.Body.Pos
					b.seaGo(p.Entity, at.X-far, at.Y, at.Z)
					b.dolphinFriend(p)
					b.pass(1)
				}
				_, ok = p.effect(id)
				equal(t, v+": keeps it", ok, far < dolphinLeaves)
			}
		}
	}
}

func TestDolphinLosesTheInvisible(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("dolphin", 0.5, 56, 0.5)
	id := b.effect("dolphins_grace")
	graced := func() bool {
		b.RemoveEffect(p.Entity, id, ByOrder)
		for range 2 * dolphinRenews {
			at := e.Body.Pos
			b.seaGo(p.Entity, at.X+4, at.Y, at.Z)
			b.dolphinFriend(p)
			b.pass(1)
		}
		_, ok := p.effect(id)
		return ok
	}
	equal(t, "grace", graced(), true)
	b.afflict(p.Entity, "invisibility", 0, Endless)
	equal(t, "grace for one it cannot see", graced(), false)
}

func TestDolphinStrikesAFriend(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.put("dolphin", 0.5, 56, 0.5)
	near := func() {
		at := e.Body.Pos
		b.seaGo(p.Entity, at.X+1.5, at.Y, at.Z)
		b.dolphinFriend(p)
	}
	b.until("it swims with the player", 40, func() bool { near(); return m.Nature.(*Dolphin).friend == p.ID })
	b.Hurt(e, b.seaBlow(p.Entity), 1)
	b.until("the player is hurt", 100, func() bool { near(); return p.Health < 20 })
}

func TestDolphinFollowsASwimmer(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("dolphin", 0.5, 56, 0.5)
	b.seaGo(p.Entity, 8, 56, 0.5)
	b.dolphinFriend(p)
	b.until("it is with the player", 200, func() bool { b.dolphinFriend(p); return between(e.Body.Pos, p.Body.Pos) < dolphinSide*dolphinSide })
	for range 100 {
		b.dolphinFriend(p)
		if b.pass(1); between(e.Body.Pos, p.Body.Pos) < 0.25 {
			t.Fatal("it swims into the player")
		}
	}
}

func TestDolphinDriesOut(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		e, m := b.put("dolphin", 0.5, 64, 0.5)
		b.pass(dolphinMoist - 2)
		equal(t, v+": health", m.Health, float32(m.Value(b.known.maxHealth)))
		b.pass(4)
		equal(t, v+": is hurt", m.Health < float32(m.Value(b.known.maxHealth)), true)
		moist, saved := b.Save(e).Int32("Moistness")
		equal(t, "saved", saved && moist <= 0, true)
		m.Health = 10
		b.pass(60)
		if m.Health > 5 || m.Health < 3 {
			t.Errorf("%s: %v of 10 health are left after 60 ticks", v, m.Health)
		}
	}
}

func TestDolphinInTheRain(t *testing.T) {
	for _, v := range versions {
		sky := &testSky{raining: true}
		b := newPackLab(t, v, sky)
		arena, err := offheap.New[world.Class, world.Ref](16<<20, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { arena.Close() })
		states, err := world.NewStates(b.data)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.blocks.Column(geom.ChunkPos{}).Dim.Bind(arena, states); err != nil {
			t.Fatal(err)
		}
		all := b.data.Reg[biomes].Values
		all[0] = all[b.data.ID(biomes, "minecraft:plains")]
		_, m := b.put("dolphin", 0.5, 64, 0.5)
		b.join("Anna", 5.5, 64, 0.5)
		b.pass(200)
		equal(t, v+": moist in the rain", m.Nature.(*Dolphin).Moistness, int32(dolphinMoist))
		sky.raining = false
		b.pass(200)
		equal(t, v+": moist after the rain", m.Nature.(*Dolphin).Moistness, int32(dolphinMoist-200))
	}
}

// dolphinIn is one that appears in a world, with its large lungs.
func (b *lab) dolphinIn(x, y, z float64) (*entity.Entity, *Mob) {
	e := b.Spawn(b.level, b.Types.ID("minecraft:dolphin"), geom.Vec3{X: x, Y: y, Z: z}, Summoned)
	b.SetGrowth(e, 0)
	return e, e.Logic.(*Mob)
}

func TestDolphinNeedsAir(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	b.blocks.Fill(-1, 63, -1, 1, 63, 1, "stone")
	b.blocks.Fill(-2, 54, -2, 2, 62, 2, "stone")
	b.blocks.Fill(-1, 55, -1, 1, 61, 1, "water")
	e, m := b.dolphinIn(0.5, 56, 0.5)
	equal(t, "air", m.Air, int32(dolphinLungs))
	saved := b.Save(e)
	equal(t, "saved", number(saved, "Air", 0), int32(dolphinLungs))
	again, err := b.Load(saved.Clone())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "air of a loaded one", again.Logic.(*Mob).Air, int32(dolphinLungs))
	m.Air = 100
	b.pass(100 - drownsAt)
	equal(t, "drowns", m.Health < float32(m.Value(b.known.maxHealth)), true)
}

func TestDolphinComesUp(t *testing.T) {
	for _, bottom := range []int32{52, 4} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.blocks.Fill(-6, bottom-1, -6, 6, 63, 6, "stone")
		b.blocks.Fill(-5, bottom, -5, 5, 63, 5, "water")
		b.join("Anna", 0.5, 74, 0.5)
		_, m := b.dolphinIn(0.5, float64(bottom), 0.5)
		m.Air = dolphinRises - 1
		b.until("it has air", 180, func() bool { return m.Air == dolphinLungs })
	}
}

// TestDolphinUnderARoof has a closed pool 14 blocks deep. Official dolphins are at the roof within 60 ticks and wait there, in old versions in
// the corner. While they wait they sink a block in 400 ticks. 47 of 48 did not find a hole at the side.
func TestDolphinUnderARoof(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(-5, 45, -5, 5, 64, 5, "stone")
		b.blocks.Fill(-4, 50, -4, 4, 63, 4, "water")
		b.blocks.Fill(4, 64, 4, 4, 64, 4, "air")
		b.join("Anna", 0.5, 74, 0.5)
		e, m := b.dolphinIn(0.5, 50, 1.5)
		m.Air = dolphinRises - 1
		b.pass(60)
		if e.Body.Pos.Y < 63 {
			t.Errorf("%s: it is only at %v after 60 ticks", v, e.Body.Pos)
		}
		b.pass(40)
		at := e.Body.Pos
		b.pass(100)
		sinks, moves := at.Y-e.Body.Pos.Y, math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z)
		if math.Abs(sinks-0.25) > 0.02 || moves > 0.1 {
			t.Errorf("%s: it goes from %v to %v in 100 ticks", v, at, e.Body.Pos)
		}
		equal(t, v+": waits in the corner", at.X < -3.5 && at.Z < -3.5, b.data.Version.Data <= dolphinCorners)
		equal(t, v+": drowns", m.Health < float32(m.Value(b.known.maxHealth)), true)
	}
}

// TestDolphinsFollowWhoMoves has what the official servers show: dolphins leave boats alone that rest. They come to one that moves, and swim ahead
// of it to where the player looks. Since 26.1 they do the same with nautiluses.
func TestDolphinsFollowWhoMoves(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"oak_boat", "nautilus", "zombie_nautilus"} {
			b, p := seaLab(t, v)
			e, m := b.dolphinIn(-4.5, 61, 0.5)
			b.kinds[e.Type].goals = []goal{dolphinEscorts(6)}
			follows := true
			var o *entity.Entity
			if name == "oak_boat" {
				o = b.launch(name, 0.5, 63.6, 0.5)
			} else {
				o, _ = b.nautilusOf(p, name, 0.5, 61, 0.5)
				follows = b.modernMounts(o)
			}
			b.seaGo(p.Entity, 0.5, 63.6, 0.5)
			what := v + ": " + name
			equal(t, what+" has a rider", b.Mount(p.Entity, o), true)
			b.pass(40)
			equal(t, what+" that rests is followed", m.mind.goals != 0, false)
			p.Body.Rot.Yaw = 180
			came, ahead := false, 0.0
			for i := range 300 {
				way := 0.1
				if i/40%2 == 1 {
					way = -way
				}
				equal(t, what+" moves", b.ride(p, way, 0, 0), true)
				b.pass(1)
				came = came || between(e.Body.Pos, o.Body.Pos) < (dolphinPasses+1)*(dolphinPasses+1)
				if came {
					ahead = max(ahead, o.Body.Pos.Z-e.Body.Pos.Z)
				}
			}
			equal(t, what+" that moves is followed", m.mind.goals != 0, follows)
			if !follows {
				continue
			}
			equal(t, what+": it comes close", came, true)
			equal(t, what+": and swims ahead", ahead > 6, true)
			_, ok := p.effect(b.effect("dolphins_grace"))
			equal(t, what+": grace", ok, false)
			b.until("it lets go of what rests", dolphinWaits+5, func() bool { return m.mind.goals == 0 })
		}
	}
}

// TestDolphinOnLand has what the official servers show: it hops around at random as soon as it is on the ground.
func TestDolphinOnLand(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		e, _ := b.put("dolphin", 0.5, 64, 0.5)
		var hops []int
		most := 0.0
		for i := range 400 {
			was := e.Body
			if b.pass(1); was.OnGround && e.Body.Vel.Y > 0.3 {
				hops = append(hops, i)
				most = max(most, math.Abs(e.Body.Vel.X), math.Abs(e.Body.Vel.Z))
			}
		}
		equal(t, v+": hops in 400 ticks", len(hops) >= 32 && len(hops) <= 34, true)
		if most < 0.1 || most > 0.31 {
			t.Errorf("%s: it hops sideways by %.2f", v, most)
		}
	}
}

func TestDolphinJumps(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, _ := b.put("dolphin", 0.5, 62.6, 0.5)
	high := 0.0
	b.audience.near = nil
	b.until("it jumps", 6000, func() bool {
		if e.Body.Pos.Y < 63 && math.Hypot(e.Body.Pos.X, e.Body.Pos.Z) > 8 {
			b.seaGo(e, 0.5, 62.6, 0.5) // it is not to jump ashore
		}
		high = max(high, e.Body.Pos.Y)
		return high > 64.5 && len(b.soundsOf("entity.dolphin.jump")) > 0 // it also leaps, without a sound
	})
	jumps := b.soundsOf("entity.dolphin.jump")
	equal(t, "jumps with a sound", len(jumps) > 0, true)
	equal(t, "volume and pitch", [2]float32{jumps[0].Volume, jumps[0].Pitch}, [2]float32{1, 1})
	b.audience.near = nil
	b.until("it is back", 60, func() bool { return e.Body.Pos.Y < 63 })
	equal(t, "splashes", b.seaHears("dolphin.splash"), 1)
}

// TestDolphinLeaps has what the official servers show: only one that coasts leaps, along the rows of blocks, and it keeps the speed that it had.
func TestDolphinLeaps(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, m := b.put("dolphin", 0.5, 63, 0.5)
	th, leap := b.shoreThought(e), dolphinLeaps(1)
	for yaw, over := range map[float32]geom.Vec3{40: {Z: 1}, 50: {X: -1}, 170: {Z: -1}, -50: {X: 1}, 730: {Z: 1}} {
		m.fluids.Water, m.mind.way, m.mind.at = 1, nil, 0
		th.b.Rot.Yaw, th.b.Vel = yaw, geom.Vec3{X: 0.01, Y: -0.02, Z: 0.03}
		n := 0
		for !leap.begin(th) {
			if n++; n > 1000 {
				t.Fatal("it does not leap")
			}
		}
		near(t, "speed along x", th.b.Vel.X, 0.01+0.6*over.X)
		near(t, "speed upwards", th.b.Vel.Y, 0.68)
		near(t, "speed along z", th.b.Vel.Z, 0.03+0.6*over.Z)
		m.mind.way = []geom.BlockPos{{X: 5, Y: 60}}
		for range 1000 {
			if leap.begin(th) {
				t.Fatal("it leaps while it swims somewhere")
			}
		}
		e.SetFlag(b.known.mobFlags, mobAngry, true)
		for n := 0; !leap.begin(th); n++ {
			if n > 1000 {
				t.Fatal("it does not leap out of a fight")
			}
		}
		e.SetFlag(b.known.mobFlags, mobAngry, false)
	}
	for _, c := range []struct {
		up    float64
		pitch float32
		wet   float64
		on    bool
	}{{-0.18, 0, 1, true}, {-0.17, 0, 1, false}, {-0.17, 11, 1, true}, {-0.17, 0, 0, true}} {
		th.b.OnGround, th.b.Vel.Y, th.b.Rot.Pitch, m.fluids.Water = false, c.up, c.pitch, c.wet
		equal(t, fmt.Sprintf("goes on at %+v", c), leap.stay(th), c.on)
	}
}

func TestDolphinDoesNotJumpAshore(t *testing.T) {
	for what, build := range map[string]func(*lab){
		"out of its pool": func(b *lab) { b.blocks.Fill(-2, 61, -2, 2, 63, 2, "water") },
		"below a roof": func(b *lab) {
			b.blocks.Fill(-20, 50, -20, 20, 63, 20, "water")
			b.blocks.Fill(-20, 65, -20, 20, 65, 20, "stone")
		},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.blocks.Fill(-21, 49, -21, 21, 63, 21, "stone")
		build(b)
		b.join("Anna", 0.5, 70, 0.5)
		_, m := b.put("dolphin", 0.5, 62.6, 0.5)
		for range 3000 {
			if b.pass(1); m.Nature.(*Dolphin).jumping {
				t.Fatalf("it jumps %s", what)
			}
		}
	}
}

func TestDolphinInBubbles(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	b.blocks.Fill(-20, 50, -20, 20, 63, 20, "bubble_column")
	_, m := b.dolphinIn(0.5, 56, 0.5)
	b.pass(100)
	equal(t, "air", m.Air, int32(dolphinLungs))
}

// An angry dolphin goes on swimming around, and only fights in between.
func TestDolphinFightsInBetween(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	b.blocks.Fill(-9, 50, -9, 9, 69, 9, "stone")
	b.blocks.Fill(-8, 54, -8, 8, 63, 8, "water")
	e, m := b.put("dolphin", 0.5, 56, 0.5)
	b.seaGo(p.Entity, 0.5, 59, 0.5)
	b.Hurt(e, b.seaBlow(p.Entity), 1)
	fights, begun, was := 0, 0, false
	for range 3000 {
		p.Health, m.Air = 20, dolphinLungs
		b.pass(1)
		on := e.Flag(b.known.mobFlags, mobAngry)
		fights += int(switched(on))
		begun += int(switched(on && !was))
		was = on
	}
	equal(t, "is angry with", m.mind.target, p.ID)
	if fights < 60 || fights > 750 || begun < 10 || begun > 80 {
		t.Errorf("fights %d times, %d of 3000 ticks", begun, fights)
	}
}

// TestDolphinsGlanceAround has a dolphin that swims about alone.
func TestDolphinsGlanceAround(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, m := b.put("dolphin", 0.5, 62, 0.5)
	glances := 0
	for range 6000 {
		if b.pass(1); math.Hypot(e.Body.Pos.X, e.Body.Pos.Z) > 8 {
			b.seaGo(e, 0.5, 62, 0.5)
		}
		if m.mind.looking > 0 && m.mind.watch == 0 {
			glances++
		}
	}
	if glances < 50 {
		t.Errorf("it looks aside in %d ticks", glances)
	}
}

func TestDolphinPodStrikesBack(t *testing.T) {
	for _, v := range versions {
		for _, kills := range []bool{false, true} {
			b, p := seaLab(t, v)
			var pod []*Mob
			for i := range 3 {
				_, m := b.put("dolphin", float64(i)*3, 56, 0.5)
				pod = append(pod, m)
			}
			e, baby := b.put("dolphin", 0.5, 58, 3.5)
			b.SetGrowth(e, -childhood)
			b.seaGo(p.Entity, 3.5, 56, 4.5)
			amount := float32(1)
			if kills {
				amount = 100
			}
			b.Hurt(b.level.Ents.ByID(b.of("dolphin")[0].ID), b.seaBlow(p.Entity), amount)
			b.pass(6)
			angry := 0
			for _, m := range pod {
				if m.mind.target == p.ID {
					angry++
				}
			}
			equal(t, v+": how many are angry", angry, map[bool]int{false: 3, true: 0}[kills])
			equal(t, "a baby", baby.mind.target, map[bool]entity.ID{false: p.ID}[kills])
			if !kills {
				b.until("the player is hurt", 4000, func() bool { return p.Health < 20 })
			}
		}
	}
}

func TestDolphinEats(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("dolphin", 0.5, 60, 0.5)
		for _, food := range []string{"cod", "salmon", "tropical_fish", "pufferfish", "cooked_cod", "cooked_salmon"} {
			m.Nature.(*Dolphin).GotFish = false
			b.hold(p, food, 2)
			b.seaGo(p.Entity, 0.5, 60, 2)
			equal(t, v+": eats "+food, b.Interact(p, e, Touch{}), true)
			equal(t, "got a fish", m.Nature.(*Dolphin).GotFish, true)
			equal(t, "left", p.Inventory.Get(p.Held).Count, int32(1))
			equal(t, "shows it", e.Meta[b.Types.Of(e.Type, "Dolphin", "GOT_FISH")], any(true))
		}
		b.hold(p, "kelp", 2)
		b.Interact(p, e, Touch{})
		equal(t, v+": left of kelp", p.Inventory.Get(p.Held).Count, int32(2))
		b.SetGrowth(e, -childhood)
		m.Nature.(*Dolphin).GotFish = false
		b.hold(p, "cod", 2)
		b.Interact(p, e, Touch{})
		near(t, v+": a baby is older", float64(m.Growth), -0.9*childhood)
		equal(t, "a baby shows nothing", m.Nature.(*Dolphin).GotFish, false)
		if v != "1.21.11" {
			b.mark(e, "AgeableMob", "AGE_LOCKED", true)
			b.hold(p, "cod", 2)
			b.Interact(p, e, Touch{})
			equal(t, v+": left by one that stays small", p.Inventory.Get(p.Held).Count, int32(2))
		}
	}
}

func TestDolphinLeadsToATreasure(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		asked, goal := 0, &geom.BlockPos{X: 14, Y: 64, Z: 3}
		id := b.effect("dolphins_grace")
		b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, tag key.Key, done func(*geom.BlockPos)) {
			asked++
			equal(t, "structures", tag, dolphinTreasures)
			done(goal)
		}
		e, m := b.put("dolphin", -14.5, 56, 0.5)
		x, slot := m.Nature.(*Dolphin), b.Types.Of(e.Type, "Dolphin", "GOT_FISH")
		m.Lungs, m.Air = dolphinLungs, dolphinLungs
		b.pass(40)
		equal(t, v+": asks without a fish", asked, 0)
		b.hold(p, "cod", 1)
		at := e.Body.Pos
		b.seaGo(p.Entity, at.X, at.Y, at.Z)
		b.Interact(p, e, Touch{})
		equal(t, "sounds of eating", b.soundsOf("entity.dolphin.eat")[0].Volume, float32(1))
		b.audience.watchers = nil
		b.pass(4)
		equal(t, v+": shows its hearts", b.farmShown("DOLPHIN_LOOKING_FOR_TREASURE") > 0, true)
		for range 40 {
			at := e.Body.Pos
			b.seaGo(p.Entity, at.X+3, at.Y, at.Z)
			b.dolphinFriend(p)
			b.pass(1)
		}
		_, ok := p.effect(id)
		equal(t, v+": grace of one that leads", ok, false)
		b.seaGo(p.Entity, 0.5, 100, 0.5) // nobody has to come along
		most := b.until("it is there", 600, func() bool { return !x.GotFish })
		equal(t, "asks", asked, 1)
		equal(t, "shows that it is there", e.Meta[slot], any(false))
		if far := math.Hypot(e.Body.Pos.X-14.5, e.Body.Pos.Z-3.5); far > 4 || far < 3 {
			t.Errorf("%s: it forgets the fish %.1f blocks away after %d ticks", v, far, most)
		}

		goal = nil
		saved := b.Save(e).Put("GotFish", int8(1))
		b.exit(e, entity.Discarded)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(again, b.level); err != nil {
			t.Fatal(err)
		}
		b.pass(4)
		equal(t, "asks after it was loaded", asked, 2)
		equal(t, "remembers the fish when there is no treasure", again.Logic.(*Mob).Nature.(*Dolphin).GotFish, false)
	}
}

// TestDolphinInAPool has walls that keep a dolphin from its treasure, so that it forgets the fish some time.
// The bounds lie around the 1700 ticks that this code takes. How long official ones take was not measured.
func TestDolphinInAPool(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(-7, 49, -7, 7, 63, 7, "stone")
		b.blocks.Fill(-6, 50, -6, 6, 54, 6, "water")
		b.blocks.Fill(-6, 55, -6, 6, 63, 6, "air")
		b.join("Anna", 0.5, 70, 0.5)
		b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, _ key.Key, done func(*geom.BlockPos)) {
			done(&geom.BlockPos{X: 100, Z: 40})
		}
		_, m := b.dolphinIn(0.5, 52, 0.5)
		sum := 0
		for range 20 {
			m.Nature.(*Dolphin).GotFish = true
			sum += b.until("it forgets the fish", 10000, func() bool { return !m.Nature.(*Dolphin).GotFish })
		}
		if sum < 20*100 || sum > 20*4000 {
			t.Errorf("%s: it forgets the fish after %d ticks", v, sum/20)
		}
		equal(t, v+": shows its hearts again and again", b.farmShown("DOLPHIN_LOOKING_FOR_TREASURE") > 2*20, true)
	}
}

// TestDolphinWaitsForTheAnswer feeds one while the search for its treasure is still under way.
func TestDolphinWaitsForTheAnswer(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	var open []func(*geom.BlockPos)
	b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, _ key.Key, done func(*geom.BlockPos)) { open = append(open, done) }
	e, m := b.put("dolphin", 0.5, 56, 0.5)
	x := m.Nature.(*Dolphin)
	feed := func() {
		b.hold(p, "cod", 1)
		at := e.Body.Pos
		b.seaGo(p.Entity, at.X, at.Y, at.Z)
		b.Interact(p, e, Touch{})
		b.pass(4)
	}
	for range 10 {
		feed()
	}
	equal(t, "searches for ten fish", len(open), 1)
	x.GotFish = false
	open[0](&geom.BlockPos{X: 14, Y: 64, Z: 3})
	equal(t, "follows an answer that comes too late", x.treasure != nil, false)
	feed()
	equal(t, "searches after another fish", len(open), 2)
	open[1](nil)
	equal(t, "keeps the fish without a treasure", x.GotFish, false)
	feed()
	b.exit(e, entity.Discarded)
	open[2](&geom.BlockPos{X: 14, Y: 64, Z: 3})
	equal(t, "one that is gone follows an answer", x.treasure != nil, false)
}

// TestDolphinLeadsInAnger has what the official servers show: a fish does not calm it, but it bites nobody as long as it leads.
func TestDolphinLeadsInAnger(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, _ key.Key, done func(*geom.BlockPos)) {
		done(&geom.BlockPos{X: 100, Z: 0})
	}
	e, m := b.put("dolphin", -14.5, 56, 0.5)
	near := func() {
		at := e.Body.Pos
		b.seaGo(p.Entity, at.X, at.Y, at.Z+1)
	}
	near()
	b.Hurt(e, b.seaBlow(p.Entity), 1)
	b.until("it bites", 40, func() bool { near(); return p.Health < 20 })
	m.Nature.(*Dolphin).GotFish = true
	b.pass(4)
	p.Health = 20
	from := e.Body.Pos.X
	for range 60 {
		near()
		b.pass(1)
		equal(t, "is angry with whom", m.mind.target, p.ID)
	}
	equal(t, "health of the player", p.Health, float32(20))
	equal(t, "is on its way", e.Body.Pos.X > from+8, true)
	dolphinForgets(b.Entities, e, m, nil)
	b.until("it bites again", 40, func() bool { near(); return p.Health < 20 })
}

// TestDolphinLooksForWaysNowAndThen counts the ticks with a search for a way to somebody behind a wall.
func TestDolphinLooksForWaysNowAndThen(t *testing.T) {
	searches := map[bool]int{}
	for _, leads := range []bool{false, true} {
		b, p := seaLab(t, "26.4.1")
		b.blocks.Fill(-3, 50, -3, 3, 63, 3, "stone")
		b.blocks.Fill(-2, 51, -2, 2, 62, 2, "water")
		e, _ := b.put("dolphin", 0.5, 56, 0.5)
		if k := b.kinds[e.Type]; !leads {
			k.goals = slices.Delete(slices.Clone(k.goals), 2, 3)
		}
		b.Hurt(e, b.seaBlow(p.Entity), 1)
		for range 400 {
			b.seaGo(p.Entity, 6.5, 56, 0.5)
			b.pass(1)
			if b.workers[0].paths.Looked > 0 {
				searches[leads]++
			}
		}
	}
	equal(t, "searches with the goal that leads to a treasure", searches[true], searches[false])
	equal(t, "some of them", searches[false] > 0 && searches[false] < 60, true)
}

func TestDolphinFleesFromGuardians(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"guardian", "elder_guardian"} {
			b, _ := seaLab(t, v)
			e, _ := b.dolphinIn(0.5, 56, 0.5)
			g, x := b.put(name, 4.5, 56, 0.5)
			x.Still = true
			b.until("the dolphin is away", 300, func() bool { return between(e.Body.Pos, g.Body.Pos) > dolphinShuns*dolphinShuns })
		}
	}
}

func TestDolphinPlays(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		e, m := b.put("dolphin", 0.5, 56, 0.5)
		b.DropItem(b.level, geom.Vec3{X: 3.5, Y: 57, Z: 0.5}, geom.Vec3{}, b.stack("stick", 1), 0)
		b.audience.near = nil
		b.until("it has the item", 1200, func() bool { return m.Gear[MainHand].Count > 0 })
		plays := b.soundsOf("entity.dolphin.play")
		equal(t, v+": plays with a sound", len(plays) > 0 && plays[0].Volume == 1 && plays[0].Pitch == 1, true)
		equal(t, v+": stays with the item", m.remains(e), true)
		equal(t, "sounds of eating", len(b.soundsOf("entity.dolphin.eat")), 0)
		b.until("it throws it", 4, func() bool { return m.Gear[MainHand].Count == 0 })
		equal(t, v+": stays without it", m.remains(e), false)
		equal(t, "things around", len(b.dropped()), 1)
	}
}

// TestDolphinTakesNothing has what the official servers show: dolphins of a command chase items, but do not take them.
func TestDolphinTakesNothing(t *testing.T) {
	for _, v := range versions {
		for why, takes := range map[Reason]bool{Naturally: true, Hatched: true, ByPlugin: true, Summoned: false} {
			b, _ := seaLab(t, v)
			e := b.newMob(b.Types.ID("minecraft:dolphin"), geom.Vec3{X: 0.5, Y: 56, Z: 0.5})
			b.finish(e, b.level, why)
			equal(t, "it is there", b.appear(e, b.level, why), true)
			m := e.Logic.(*Mob)
			m.Growth = 0
			for range 3 {
				b.DropItem(b.level, geom.Vec3{X: 1.5, Y: 57, Z: 0.5}, geom.Vec3{}, b.stack("stick", 1), 0)
			}
			b.audience.near = nil
			took := false
			for range 600 {
				b.pass(1)
				took = took || m.Gear[MainHand].Count > 0
			}
			equal(t, fmt.Sprintf("%s: one that came by %s takes things", v, why), took, takes)
			equal(t, "plays", b.seaHears("dolphin.play") > 0, true)
			may, _ := b.Save(e).Bool(mayGather)
			equal(t, "what is saved", may, takes)
		}
	}
}

// TestDolphinLosesInterest has what the official servers show: since 26.1 a dolphin that wants to swim somewhere else leaves what it chases.
func TestDolphinLosesInterest(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		e, m := b.put("dolphin", 0.5, 56, 0.5)
		e.Extra.PutBool(mayGather, false)
		b.DropItem(b.level, geom.Vec3{X: 1.5, Y: 57, Z: 0.5}, geom.Vec3{}, b.stack("stick", 1), 0)
		b.audience.near = nil
		mean := 0.0
		for range 1500 {
			b.pass(1)
			if m.fluids.Water > 0 {
				mean += math.Hypot(e.Body.Pos.X-1.5, e.Body.Pos.Z-0.5) / 1500
			}
		}
		equal(t, fmt.Sprintf("%s: swims away, %.1f blocks on average", v, mean), mean > 5, b.data.Version.Data > dolphinEagerly)
		plays := 0
		for _, w := range b.Wishes(e) {
			if w.Name == "dolphin_play_with_items" {
				plays++
			}
		}
		equal(t, v+": goals to play with items that plugins see", plays, 1)
	}
}

func TestDolphinLeavesWhatIsAshore(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, m := b.put("dolphin", 0.5, 56, 0.5)
	b.blocks.Fill(-20, 58, -20, 20, 63, 20, "air")
	b.blocks.Fill(0, 57, 0, 0, 57, 0, "stone")
	b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 58, Z: 0.5}, geom.Vec3{}, b.stack("stick", 1), 0)
	b.kinds[e.Type].goals = []goal{dolphinPlays(5)}
	b.pass(400)
	equal(t, "goes for it", m.Nature.(*Dolphin).toy, entity.ID(0))
}

// miser is a listener that does not let anybody pick up anything.
type miser struct {
	Quiet
	asked int
}

func (x *miser) Picking(_, _ *entity.Entity, _ int32) bool { x.asked++; return false }

func TestDolphinMayNotPlay(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	x := &miser{}
	b.env.Listener = x
	e, _ := b.put("dolphin", 0.5, 56, 0.5)
	b.kinds[e.Type].goals = []goal{dolphinPlays(5)}
	b.DropItem(b.level, geom.Vec3{X: 1.5, Y: 57, Z: 0.5}, geom.Vec3{}, b.stack("stick", 1), 0)
	b.pass(5 * dolphinTires)
	if x.asked < 2 || x.asked > 5 {
		t.Errorf("it asks %d times in %d ticks", x.asked, 5*dolphinTires)
	}
}

// --- guardians ----------------------------------------------------------------------------------------------------------

func TestGuardianBeams(t *testing.T) {
	for _, v := range versions {
		for name, c := range map[string]struct {
			charge      int
			magic, bite float32
		}{"guardian": {guardianCharge, 2, 6}, "elder_guardian": {elderCharge, 4, 8}} {
			for difficulty, harder := range map[uint8]float32{easy: 0, normal: 1, hard: 1.5} {
				b, p := seaLab(t, v)
				b.rules.difficulty = difficulty
				e, m := b.put(name, 0.5, 56, 0.5)
				b.seaGo(p.Entity, 8.5, 56, 0.5)
				b.SetTarget(e, p.Entity, AimByPlugin)
				slot := b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")
				aims := func() bool { id, _ := e.Meta[slot].(int32); b.seaGo(p.Entity, 8.5, 56, 0.5); return id == int32(p.ID) }
				b.until("the beam shows", 40, aims)
				n := b.until("it hurts", 100, func() bool { b.seaGo(p.Entity, 8.5, 56, 0.5); return p.Health < 20 })
				if n < c.charge-1 || n > c.charge+1 {
					t.Errorf("%s: the beam of a %s hurts after %d ticks, want %d", v, name, n, c.charge)
				}
				want := c.bite * harder
				if harder == 0 {
					want = min(c.bite/2+1, c.bite)
				}
				equal(t, v+": damage of a "+name, 20-p.Health, want)
				equal(t, "swings of its arm", count[*out.Animation](b.audience.watchers), 0)
				b.pass(1)
				equal(t, v+": whom it hunts right after that", m.mind.target, entity.ID(0))
				b.pass(3)
				equal(t, "the beam is out", e.Meta[slot], any(int32(0)))
				equal(t, v+": swims around after that", m.Nature.(*Guardian).Moving, true)
			}
		}
	}
}

// TestGuardianReach has what the official servers show: both kinds hit as far as they see, also when somebody changes how far that is.
func TestGuardianReach(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"guardian", "elder_guardian"} {
			for _, c := range []struct {
				sight, far float64
				aims       bool
			}{{16, 15.9, true}, {16, 16.1, false}, {10, 12, false}, {32, 19, true}} {
				b, p := seaLab(t, v)
				e, m := b.put(name, 0.5, 56, 0.5)
				b.illagerSight(e, c.sight)
				b.seaGo(p.Entity, 0.5+c.far, 56, 0.5)
				m.mind.target = p.ID
				b.look(b.rooms[0])
				goal := guardianBeams(4, 1, 1)
				equal(t, fmt.Sprintf("%s: a %s that sees %v blocks far aims at somebody %v blocks away", v, name, c.sight, c.far), goal.begin(b.shoreThought(e)), c.aims)
			}
		}
	}
}

// TestGuardianDrifts has the numbers of the official server 26.4.1. Only one that swims resists the current.
func TestGuardianDrifts(t *testing.T) {
	for _, v := range versions {
		for name, want := range map[string]float64{"guardian": 0.14, "elder_guardian": 0.14, "zombie": 0.07, "cod": 0} {
			for _, along := range []geom.Vec3{{Z: 1}, {X: 1}} {
				b := newPackLab(t, v, &testSky{})
				b.blocks.Fill(-1, 64, -1, 9, 68, 9, "stone")
				for i := range int32(8) {
					x, z := i*int32(along.X), i*int32(along.Z)
					b.blocks.Fill(x, 64, z, x+4*int32(along.Z), 64, z+4*int32(along.X), fmt.Sprintf("water[level=%d]", i))
				}
				b.blocks.Fill(0, 65, 0, 7, 67, 7, "air")
				e, m := b.put(name, 2.5-along.X, 64, 2.5-along.Z)
				b.kinds[e.Type].goals, b.kinds[e.Type].hunts = nil, nil
				fastest := 0.0
				for range 40 {
					was := e.Body.Pos
					b.pass(1)
					fastest = max(fastest, (e.Body.Pos.X-was.X)*along.X+(e.Body.Pos.Z-was.Z)*along.Z)
				}
				if math.Abs(fastest-want) > 0.02 {
					t.Errorf("%s: the current along %v carries a %s with %.3f blocks per tick, want %.3f", v, along, name, fastest, want)
				}
				if name == "guardian" {
					e, m = b.put(name, 2.5, 64, 2.5)
					b.pass(1)
					th := b.shoreThought(e)
					m.fluids = th.w.space.Immerse(th.b, m.eyes)
					th.b.Vel = geom.Vec3{}
					m.mind.want = steering{to: geom.Vec3{X: 2.5 + 2*along.Z, Y: 64, Z: 2.5 + 2*along.X}, pace: 1, on: true}
					e.Age, th.b.Rot.Yaw = -int32(e.ID), yawTo(geom.Vec3{X: along.Z, Z: along.X}) // it does not sway
					guardianMoves(th, gait{pace: 1})
					near(t, v+": drift of one that swims to the side", math.Round((th.b.Vel.X*along.X+th.b.Vel.Z*along.Z)*100)/100, 0)
				}
			}
		}
	}
}

func TestGuardianMagic(t *testing.T) {
	for _, v := range versions {
		for name, magic := range map[string][2]float32{"guardian": {2, 5}, "elder_guardian": {4, 8}} {
			for i, difficulty := range []uint8{normal, hard} {
				b, p := seaLab(t, v)
				b.rules.difficulty = difficulty
				e, m := b.put(name, 0.5, 56, 0.5)
				m.SetBase(b.known.attackDamage, 0)
				guardianHurts(b.Entities, e, m, &deed{other: p.ID, n: map[string]float32{"guardian": guardianMagic, "elder_guardian": elderMagic}[name]})
				near(t, v+": magic of a "+name, float64(20-p.Health), float64(magic[i]))
			}
		}
	}
}

// The strength of a beam is no fall: a mace in the hands of a guardian smashes nobody.
func TestGuardiansDoNotSmash(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.put("guardian", 0.5, 56, 0.5)
	b.equip(e, m, MainHand, b.stack("mace", 1))
	m.SetBase(b.known.attackDamage, 3)
	b.quiet()
	guardianHurts(b.Entities, e, m, &deed{other: p.ID, n: guardianMagic})
	near(t, "a beam and a hit cost", float64(20-p.Health), 3+5)
	for _, x := range b.audience.near {
		if x, ok := x.(*out.WorldEvent); ok {
			t.Errorf("the beam shakes the ground: %+v", x)
		}
	}
}

func TestGuardianUpClose(t *testing.T) {
	for _, v := range versions {
		for name, stays := range map[string]bool{"guardian": false, "elder_guardian": true} {
			b, p := seaLab(t, v)
			e, _ := b.put(name, 0.5, 56, 0.5)
			b.seaGo(p.Entity, 8.5, 56, 0.5)
			b.SetTarget(e, p.Entity, AimByPlugin)
			slot := b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")
			b.until("the beam shows", 40, func() bool { id, _ := e.Meta[slot].(int32); return id == int32(p.ID) })
			at := e.Body.Pos
			b.seaGo(p.Entity, at.X+2, at.Y, at.Z)
			b.pass(6)
			equal(t, v+": the beam of a "+name, e.Meta[slot] != any(int32(0)), stays)
			b.pass(40)
			equal(t, v+": is away", between(e.Body.Pos, p.Body.Pos) > guardianClose*guardianClose, !stays)
		}
	}
}

func TestGuardianNeedsSight(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("guardian", 0.5, 56, 0.5)
	b.seaGo(p.Entity, 8.5, 56, 0.5)
	b.SetTarget(e, p.Entity, AimByPlugin)
	slot := b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")
	b.until("the beam shows", 40, func() bool { id, _ := e.Meta[slot].(int32); return id == int32(p.ID) })
	b.blocks.Fill(5, 50, -20, 5, 63, 20, "stone")
	b.pass(3)
	equal(t, "the beam behind a wall", e.Meta[slot], any(int32(0)))
	b.pass(guardianCharge + 20)
	equal(t, "health", p.Health, float32(20))
}

// TestGuardianChangesItsPrey lets a guardian aim at somebody else while its beam burns, which takes as long as the first time.
func TestGuardianChangesItsPrey(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	o, _ := b.join("Bela", 0.5, 56, 8.5)
	e, _ := b.put("guardian", 0.5, 56, 0.5)
	slot := b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")
	at := func() entity.ID {
		b.seaGo(p.Entity, 8.5, 56, 0.5)
		b.seaGo(o.Entity, 0.5, 56, 8.5)
		id, _ := e.Meta[slot].(int32)
		return entity.ID(id)
	}
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.until("the beam shows", 40, func() bool { return at() == p.ID })
	b.pass(guardianCharge / 2)
	b.SetTarget(e, o.Entity, AimByPlugin)
	b.until("the beam shows at the other one", 40, func() bool { return at() == o.ID })
	n := b.until("the other one is hurt", 2*guardianCharge, func() bool { at(); return o.Health < 20 })
	if n < guardianCharge-1 {
		t.Errorf("hurt after %d ticks", n)
	}
	equal(t, "health of the first one", p.Health, float32(20))
}

func TestGuardianHuntsSquid(t *testing.T) {
	for _, v := range versions {
		for name, hunted := range map[string]bool{"squid": true, "glow_squid": true, "axolotl": true, "cod": false} {
			b, _ := seaLab(t, v)
			_, m := b.put("guardian", 0.5, 56, 0.5)
			o, x := b.put(name, 5.5, 56, 0.5)
			x.Still = true
			found := false
			for range 200 {
				b.pass(1)
				found = found || m.mind.target == o.ID
			}
			equal(t, v+": hunts a "+name, found, hunted)
		}
		b, _ := seaLab(t, v)
		_, m := b.put("guardian", 0.5, 56, 0.5)
		o, x := b.put("axolotl", 5.5, 56, 0.5)
		x.Still = true
		b.mark(o, "Axolotl", "DATA_PLAYING_DEAD", true)
		b.pass(200)
		equal(t, v+": hunts one that plays dead", m.mind.target, entity.ID(0))
	}
}

func TestGuardianThorns(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("guardian", 0.5, 56, 0.5)
		arrow := b.DropItem(b.level, geom.Vec3{X: 3.5, Y: 60, Z: 0.5}, geom.Vec3{}, b.stack("arrow", 1), 0) // anything that is not the player
		x := m.Nature.(*Guardian)
		for _, c := range []struct {
			what   string
			moving bool
			src    Source
			harm   float32
		}{
			{"a blow", false, b.seaBlow(p.Entity), guardianThorns},
			{"a blow while it swims", true, b.seaBlow(p.Entity), 0},
			{"an arrow", false, Source{Type: b.Damage("minecraft:arrow").Type, By: p.Entity, Direct: arrow}, 0},
			{"thorns", false, Source{Type: b.Damage("minecraft:thorns").Type, By: p.Entity}, 0},
		} {
			x.Moving, p.Health, p.pause, m.pause, m.Health = c.moving, 20, 0, 0, 30
			b.Hurt(e, c.src, 1)
			b.pass(1)
			equal(t, v+": "+c.what+" costs", 20-p.Health, c.harm)
		}
	}
}

func TestGuardianMovesAndRests(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.put("guardian", 0.5, 56, 0.5)
	b.seaGo(p.Entity, 0.5, 74, 0.5)
	b.SetMode(p, Creative)
	x, slot := m.Nature.(*Guardian), b.Types.Of(e.Type, "Guardian", "DATA_ID_MOVING")
	b.until("it swims", 4000, func() bool { return x.Moving })
	equal(t, "shows it", e.Meta[slot], any(true))
	b.until("it rests", 400, func() bool { return !x.Moving })
	equal(t, "shows it", e.Meta[slot], any(false))
}

// TestGuardianSwimsAwayWhenHurt has what the official servers show: whatever hurts it, a guardian sets off at once, and breaks its beam off.
func TestGuardianSwimsAwayWhenHurt(t *testing.T) {
	for _, v := range versions {
		for _, what := range []string{"player_attack", "hot_floor"} {
			b, p := seaLab(t, v)
			e, m := b.put("guardian", 0.5, 56, 0.5)
			hold := func() { b.seaGo(p.Entity, 8.5, 56, 0.5) }
			hold()
			b.SetTarget(e, p.Entity, AimByPlugin)
			b.until("it aims", 40, func() bool { hold(); return m.Nature.(*Guardian).aims > 0 })
			b.Hurt(e, Source{Type: b.Damage(key.MC(what)).Type}, 1)
			equal(t, v+": whom it hunts then", m.mind.target, entity.ID(0))
			b.until("it swims", 4, func() bool { hold(); return m.Nature.(*Guardian).Moving })
			for range guardianCalms - 5 {
				if hold(); m.mind.target != 0 {
					t.Fatalf("%s: it hunts somebody right after that", v)
				}
				b.pass(1)
			}
		}
	}
}

// TestGuardianTurnsToItsPrey has what the official servers show: its body waits until the beam shows, and takes over the turn of its head then.
func TestGuardianTurnsToItsPrey(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("guardian", 0.5, 56, 0.5)
		hold := func() { b.seaGo(p.Entity, 0.5, 56, -7.5) }
		hold()
		b.SetTarget(e, p.Entity, AimByPlugin)
		x, was := m.Nature.(*Guardian), e.Body.Rot.Yaw
		b.until("it aims", 40, func() bool { hold(); return x.aims > 0 })
		for x.aims > guardianCharge {
			near(t, v+": yaw before the beam shows", float64(e.Body.Rot.Yaw), float64(was))
			hold()
			b.pass(1)
		}
		hold()
		b.pass(2)
		if off := math.Abs(float64(between180(e.Body.Rot.Yaw - 180))); off > 3 {
			t.Errorf("%s: its body is %.1f degrees off its prey", v, off)
		}
	}
}

// TestGuardianInAStream has what the official servers show: water without any more water around does not keep a guardian where it is.
func TestGuardianInAStream(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-20, 63, -20, 20, 63, 20, "stone")
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "water")
	p, _ := b.join("Anna", 0.5, 70, 0.5)
	b.SetMode(p, Creative)
	_, m := b.put("guardian", 0.5, 64, 0.5)
	b.until("it sets off", 1500, func() bool { return m.mind.at < len(m.mind.way) })
}

// TestGuardianSeesAsFarAround has what the official servers show: prey in the corners of the box around it is too far away.
func TestGuardianSeesAsFarAround(t *testing.T) {
	b, _ := seaLab(t, "26.4.1")
	e, m := b.put("guardian", -6.5, 56, -6.5)
	m.Modify(b.known.followRange, out.Modifier{Key: bonusKey, Amount: 16 - m.Value(b.known.followRange), Op: 0}, false)
	prey, _ := b.put("squid", 6.5, 56, 6.5) // 18.4 blocks away
	hold := func() { b.seaGo(e, -6.5, 56, -6.5); b.seaGo(prey, 6.5, 56, 6.5) }
	for range 600 {
		if hold(); m.mind.target != 0 {
			t.Fatal("it hunts what is out of its reach")
		}
		b.pass(1)
	}
	b.until("it hunts what is closer", 600, func() bool { hold(); b.seaGo(prey, 4, 56, 4); return m.mind.target == prey.ID })
}

func TestGuardianLikesLight(t *testing.T) {
	const lit = 48 // height from which on there is light
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-8, 40, -8, 8, 60, 8, "water")
	column := b.blocks.Column(geom.ChunkPos{})
	for i := range column.Sec {
		if err := column.SetLevels(world.Sky, i, world.Uniform(i > (lit+64)/16)); err != nil { // the first one is below the world
			t.Fatal(err)
		}
	}
	p, _ := b.join("Anna", 0.5, 62, 0.5)
	b.SetMode(p, Creative)
	e, m := b.put("guardian", 0.5, lit, 0.5)
	for range 20 {
		b.seaGo(e, 0.5, lit, 0.5)
		b.until("it swims", 2000, func() bool {
			if m.mind.at < len(m.mind.way) {
				return true
			}
			b.seaGo(e, 0.5, lit, 0.5) // it sinks
			return false
		})
		if m.mind.goal.Y < lit {
			t.Errorf("it swims into the dark at %v", m.mind.goal)
		}
	}
}

func TestElderGuardianCurses(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("elder_guardian", 0.5, 56, 0.5)
		m.Still = false
		b.kinds[e.Type].hunts, b.kinds[e.Type].goals = nil, nil
		id, client := b.effect("mining_fatigue"), p.Client.(*testClient)
		for _, c := range []struct {
			far   float64
			level int32
			ticks int32
			mode  Mode
			want  bool
		}{
			{49.9, -1, 0, Survival, true}, {50.1, -1, 0, Survival, false}, {49.9, -1, 0, Creative, false}, {49.9, 2, 1300 + elderCurses, Survival, false},
			{49.9, 2, 1000, Survival, true}, {49.9, 1, 5000, Survival, true}, {49.9, 2, Endless, Survival, false},
		} {
			b.RemoveEffect(p.Entity, id, ByOrder)
			p.Mode = c.mode
			b.seaGo(p.Entity, e.Body.Pos.X, e.Body.Pos.Y+c.far, e.Body.Pos.Z)
			if c.level >= 0 {
				b.afflict(p.Entity, "mining_fatigue", c.level, c.ticks)
			}
			client.got = nil
			elderCursesAll(b.Entities, e, m, nil)
			event, heard := last[*out.Event](client.got)
			equal(t, v+": cursed", heard && event.Code == elderAppears, c.want)
			if x, _ := p.effect(id); c.want {
				equal(t, "level", x.Level, int32(elderLevel))
				equal(t, "ticks", x.Ticks, int32(elderLasts))
			}
		}
	}
}

func TestElderGuardianSparesItsTeam(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			own, other string
			cursed     bool
		}{{"", "", true}, {"a", "", true}, {"", "a", true}, {"a", "b", true}, {"a", "a", false}} {
			b, p := seaLab(t, v)
			e, m := b.put("elder_guardian", 0.5, 56, 0.5)
			b.env.Team = func(o *entity.Entity) string {
				if o == e {
					return c.own
				}
				return c.other
			}
			elderCursesAll(b.Entities, e, m, nil)
			_, ok := p.effect(b.known.fatigue)
			equal(t, fmt.Sprintf("%s: one of team %q curses one of team %q", v, c.own, c.other), ok, c.cursed)
		}
	}
}

func TestElderGuardianCursesInTime(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, _ := b.put("elder_guardian", 0.5, 56, 0.5)
	b.kinds[e.Type].hunts, b.kinds[e.Type].goals = nil, nil
	client, n := p.Client.(*testClient), 0
	for range 2 * elderCurses {
		b.RemoveEffect(p.Entity, b.known.fatigue, ByOrder)
		client.got = nil
		b.pass(1)
		if event, ok := last[*out.Event](client.got); ok && event.Code == elderAppears {
			n++
		}
	}
	equal(t, "curses", n, 2)
}

// TestElderGuardianStays has what the official server 26.4.1 saves: elders of spawn eggs have PersistenceRequired, those of the command do not.
func TestElderGuardianStays(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		for name, elder := range map[string]bool{"guardian": false, "elder_guardian": true} {
			for _, why := range []Reason{Hatched, Dispensed, Summoned} {
				e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 56, Z: 0.5})
				b.finish(e, b.level, why)
				kept, _ := b.Save(e).Bool("PersistenceRequired")
				equal(t, fmt.Sprintf("%s: %s of %s is kept", v, name, why), kept, elder && why != Summoned)
				equal(t, "it never vanishes", e.Logic.(*Mob).remains(e), kept)
			}
		}
	}
}

// --- nautiluses ---------------------------------------------------------------------------------------------------------

// nautilusOf is a nautilus of a player, with a saddle.
func (b *lab) nautilusOf(p *Player, name string, x, y, z float64) (*entity.Entity, *Mob) {
	e, m := b.put(name, x, y, z)
	b.befriend(e, m, p)
	b.equip(e, m, Saddle, b.stack("saddle", 1))
	return e, m
}

func TestNautilusTaming(t *testing.T) {
	const n = 3000
	for _, name := range []string{"nautilus", "zombie_nautilus"} {
		b, p := seaLab(t, "26.4.1")
		e, m := b.put(name, 0.5, 60, 0.5)
		x := m.Nature.(*Nautilus)
		b.seaGo(p.Entity, 0.5, 60, 2.5)
		tamed := 0
		for i := range n {
			b.hold(p, []string{"pufferfish", "pufferfish_bucket"}[i%2], 1)
			equal(t, "eats", b.Interact(p, e, Touch{}), true)
			if x.owned() {
				equal(t, "owner", x.Owner, p.UUID)
				tamed++
			}
			x.Owner = entity.UUID{}
		}
		if share := float64(tamed) / n; math.Abs(share-1.0/nautilusTames) > 0.03 {
			t.Errorf("%.3f of the tries tame a %s", share, name)
		}
		equal(t, "what is left of a bucket", b.data.Items[p.Inventory.Get(p.Held).Item].Key, key.MC("water_bucket"))
		b.hold(p, "cod", 2)
		m.Stays = false
		b.Interact(p, e, Touch{})
		equal(t, "left of what does not tame", p.Inventory.Get(p.Held).Count, int32(2))
		equal(t, "stays", m.Stays, true)
		equal(t, "a wild one falls in love", m.Love, int32(0))
	}
}

func TestNautilusMeals(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			b, p := seaLab(t, v)
			e, m := b.nautilusOf(p, name, 0.5, 60, 0.5)
			b.seaGo(p.Entity, 0.5, 60, 2.5)
			equal(t, v+": kinds of food", len(nautilusMeals), len(b.data.Tags[itemTypes]["minecraft:nautilus_food"]))
			for _, meal := range nautilusMeals {
				b.hold(p, string(meal.name)[len("minecraft:"):], 1)
				equal(t, v+": is food", m.kind.eats(p.Inventory.Get(p.Held)), true)
				m.Health, b.audience.near = 2, nil
				equal(t, "eats", b.Interact(p, e, Touch{}), true)
				equal(t, "is heard", b.seaHears(name+".eat"), 1)
				equal(t, v+": heals by "+string(meal.name), m.Health, 2+meal.heals)
				left := p.Inventory.Get(p.Held)
				equal(t, "leaves a bucket", left.Count > 0 && b.isItem(left, "minecraft:water_bucket"), meal.water)
			}
			m.Health = float32(m.Value(b.known.maxHealth))
			b.hold(p, "cod", 2)
			b.Interact(p, e, Touch{Sneaks: true})
			equal(t, v+": "+name+" falls in love", m.Love > 0, name == "nautilus")
			equal(t, "left", p.Inventory.Get(p.Held).Count, map[string]int32{"nautilus": 1, "zombie_nautilus": 2}[name])
			if name == "nautilus" {
				b.SetGrowth(e, -childhood)
				b.hold(p, "cod", 1)
				b.Interact(p, e, Touch{})
				near(t, v+": a baby is older", float64(m.Growth), -0.9*childhood)
			}
		}
	}
}

func TestNautilusBreeds(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	for i := range 2 {
		e, _ := b.nautilusOf(p, "nautilus", float64(i)*2, 60, 0.5)
		b.hold(p, "cod", 1)
		equal(t, "in love", b.court(e, &price{p, p.Held, p.Inventory.Get(p.Held)}), true)
	}
	b.until("there is a small one", 600, func() bool { return len(b.of("nautilus")) == 3 })
	for _, e := range b.of("nautilus") {
		equal(t, "owner", e.Logic.(*Mob).Nature.(*Nautilus).Owner, p.UUID)
	}
}

// swapper is a listener that puts something else into the hand of a player who feeds a nautilus.
type swapper struct {
	Quiet
	b *lab
	p *Player
}

func (x swapper) Courting(*entity.Entity, *Player, *int32) bool {
	x.b.hold(x.p, "diamond", 1)
	return true
}

func TestNautilusItemsAfterAnEvent(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	b.env.Listener = swapper{b: b, p: p}
	e, m := b.nautilusOf(p, "nautilus", 0.5, 60, 0.5)
	b.equip(e, m, BodyArmor, b.stack("iron_nautilus_armor", 1))
	b.seaGo(p.Entity, 0.5, 60, 2.5)
	b.hold(p, "cod_bucket", 1)
	b.Interact(p, e, Touch{})
	equal(t, "what the listener gave", p.Inventory.Get(p.Held), b.stack("diamond", 1))
}

func TestNautilusAndItsEgg(t *testing.T) {
	for _, v := range versions {
		for name, small := range map[string]int{"nautilus": 1, "zombie_nautilus": 0} {
			b, p := seaLab(t, v)
			e, _ := b.nautilusOf(p, name, 0.5, 60, 0.5)
			b.seaGo(p.Entity, 0.5, 60, 2.5)
			b.hold(p, name+"_spawn_egg", 1)
			b.Interact(p, e, Touch{})
			equal(t, v+": new ones", len(b.of(name))-1, small)
			equal(t, "rides", p.Vehicle, entity.ID(0))
		}
	}
}

func TestNautilusGear(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			b, p := seaLab(t, v)
			e, m := b.put(name, 0.5, 60, 0.5)
			b.seaGo(p.Entity, 0.5, 60, 2.5)
			b.hold(p, "saddle", 1)
			b.Interact(p, e, Touch{})
			equal(t, v+": a wild one with a saddle", m.Gear[Saddle].Count, int32(0))
			b.befriend(e, m, p)
			if name == "nautilus" {
				b.SetGrowth(e, -childhood)
				b.Interact(p, e, Touch{})
				equal(t, v+": a baby with a saddle", m.Gear[Saddle].Count, int32(0))
				b.SetGrowth(e, 0)
			}
			b.pass(1)
			b.audience.near = nil
			equal(t, "puts on a saddle", b.Interact(p, e, Touch{}), true)
			equal(t, v+": sounds of a saddle in the water", len(b.soundsOf("item.nautilus_saddle_underwater_equip")), 1)
			equal(t, v+": saddle", m.Gear[Saddle].Count, int32(1))
			equal(t, "left", p.Inventory.Get(p.Held).Count, int32(0))
			b.hold(p, "iron_horse_armor", 1)
			b.Interact(p, e, Touch{Sneaks: true})
			equal(t, v+": wears the armor of a horse", m.Gear[BodyArmor].Count, int32(0))
			b.hold(p, "iron_nautilus_armor", 1)
			equal(t, "puts on armor", b.Interact(p, e, Touch{}), true)
			equal(t, v+": armor", m.Gear[BodyArmor].Count, int32(1))
			b.hold(p, "shears", 1)
			b.Mount(p.Entity, e)
			equal(t, "shears it under a rider", b.Shear(e, &Shears{By: p, Tool: p.Inventory.Get(p.Held)}), false)
			b.Dismount(p.Entity)
			b.seaGo(p.Entity, 0.5, 60, 2.5)
			equal(t, "a dispenser shears it", b.Shear(e, &Shears{}), false)
			equal(t, "takes one off", b.Interact(p, e, Touch{}), true)
			equal(t, v+": what is left", m.Gear[BodyArmor].Count+m.Gear[Saddle].Count, int32(1))
			equal(t, "takes the other off", b.Interact(p, e, Touch{}), true)
			equal(t, "what is left", [2]int32{m.Gear[BodyArmor].Count, m.Gear[Saddle].Count}, [2]int32{0, 0})
			drops := b.dropped()
			equal(t, "drops", [2]int32{drops["minecraft:iron_nautilus_armor"], drops["minecraft:saddle"]}, [2]int32{1, 1})
			b.seaGo(e, 0.5, 66, 0.5)
			b.kinds[e.Type].goals, m.Still = nil, true
			b.blocks.Put(0, 65, 0, "stone")
			b.pass(2)
			b.audience.near = nil
			b.equip(e, m, Saddle, b.stack("saddle", 1))
			equal(t, v+": sounds of a saddle on land", len(b.soundsOf("item.nautilus_saddle_equip")), 1)
		}
	}
}

func TestNautilusGearFromDispensers(t *testing.T) {
	for _, v := range versions {
		for _, owned := range []bool{false, true} {
			b := newPackLab(t, v, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 9.5)
			e, m := b.put("nautilus", 0.5, 64, 1.5)
			if owned {
				b.befriend(e, m, p)
			}
			for _, name := range []string{"saddle", "iron_nautilus_armor"} {
				_, ok := b.dispense("equip", b.stack(name, 1))
				equal(t, v+": puts on "+name, ok, owned)
			}
			equal(t, "wears", [2]int32{m.Gear[BodyArmor].Count, m.Gear[Saddle].Count}, map[bool][2]int32{false: {0, 0}, true: {1, 1}}[owned])
		}
	}
}

func TestNautilusRiding(t *testing.T) {
	for _, v := range versions {
		for name, speed := range map[string]float64{"nautilus": 0.325, "zombie_nautilus": 0.3575} {
			b, p := seaLab(t, v)
			e, m := b.nautilusOf(p, name, -15, 56, 0.5)
			b.seaGo(p.Entity, -15, 56, 2.5)
			equal(t, v+": gets on", b.Interact(p, e, Touch{}), true)
			equal(t, "rides", p.Vehicle, e.ID)
			b.pass(2)
			ahead := func(far float64) bool {
				at := e.Body.Pos
				ok := b.Drive(p, geom.Vec3{X: at.X + far, Y: at.Y, Z: at.Z}, geom.Rot{Yaw: -90}, false)
				b.pass(1)
				return ok
			}
			for range 40 {
				if !ahead(speed) {
					t.Fatalf("%s: a %s cannot swim %.3f blocks per tick", v, name, speed)
				}
			}
			far, way := 0.0, 4*speed
			for range 400 {
				if way = -way; ahead(way) {
					far += 4 * speed
				}
			}
			if most := 1.8 * speed * 400; far > most {
				t.Errorf("%s: a %s swims %.0f blocks in 400 ticks, at most %.0f are fine", v, name, far, most)
			}
			near(t, "speed", nautilusCruise*m.Value(b.known.speed), speed)
		}
	}
}

func TestNautilusDash(t *testing.T) {
	for _, v := range versions {
		for name, far := range map[string]float64{"nautilus": 12, "zombie_nautilus": 13.2} {
			b, p := seaLab(t, v)
			e, m := b.nautilusOf(p, name, -15, 56, 0.5)
			b.Mount(p.Entity, e)
			b.pass(2)
			slot := b.Types.Of(e.Type, "AbstractNautilus", "DASH")
			equal(t, v+": dashes", b.Leap(p, 100), true)
			equal(t, "shows it", e.Meta[slot], any(true))
			from, speed := e.Body.Pos.X, nautilusDashes*m.Value(b.known.speed)
			for i := range nautilusRests {
				equal(t, "dashes again", b.Leap(p, 100), false)
				at := e.Body.Pos
				if !b.Drive(p, geom.Vec3{X: at.X + speed, Y: at.Y, Z: at.Z}, geom.Rot{Yaw: -90}, false) {
					t.Fatalf("%s: tick %d of a dash is refused", v, i)
				}
				speed *= nautilusKeeps
				b.pass(1)
			}
			if got := e.Body.Pos.X - from; math.Abs(got-far) > 0.5 {
				t.Errorf("%s: a %s dashes %.1f blocks, want %.1f", v, name, got, far)
			}
			b.pass(1)
			equal(t, "shows that it rests", e.Meta[slot], any(false))
			equal(t, "dashes after a pause", b.Leap(p, 100), true)
		}
	}
}

func TestNautilusHoldsTheBreath(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, _ := b.nautilusOf(p, "nautilus", 0.5, 54, 0.5)
		p.Air = 100
		b.Mount(p.Entity, e)
		b.pass(3)
		x, ok := p.effect(b.effect("breath_of_the_nautilus"))
		equal(t, v+": has the effect", ok && x.Flags&Ambient != 0 && x.Level == 0, true)
		air := p.Air
		b.pass(500)
		equal(t, "air", p.Air, air)
		equal(t, "health", p.Health, float32(20))
		if air < 95 {
			t.Errorf("%s: %d ticks of air are left of 100", v, air)
		}
		b.Dismount(p.Entity)
		b.seaGo(p.Entity, 0.5, 54, 0.5)
		b.pass(nautilusBreath + 1)
		_, ok = p.effect(b.effect("breath_of_the_nautilus"))
		equal(t, "has the effect without it", ok, false)
		b.pass(30)
		equal(t, "loses air again", p.Air < air-20, true)
		air = p.Air
		b.Mount(p.Entity, e)
		b.pass(5)
		equal(t, "gets its air back", p.Air > air, false)
		o, _ := b.join("Bela", 0.5, 54, 0.5)
		b.Dismount(p.Entity)
		o.Air = 20
		b.Mount(o.Entity, e)
		b.pass(5)
		equal(t, "gets the air of another one", o.Air > 20, false)
	}
}

// noBreath is a listener that does not let nautiluses help.
type noBreath struct{ Quiet }

func (noBreath) Afflicting(_ *entity.Entity, _, _ Effect, x Affliction, replace bool) (bool, bool) {
	return replace, x.Why != nautilusGives
}

func TestNautilusMayNotHelp(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	b.env.Listener = noBreath{}
	e, _ := b.nautilusOf(p, "nautilus", 0.5, 54, 0.5)
	b.Mount(p.Entity, e)
	b.pass(100)
	near(t, "air", float64(p.Air), fullAir-100)
}

func TestNautilusOnLand(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{darkness: night})
		b.join("Anna", 0.5, 64, 9.5)
		_, m := b.put("nautilus", 0.5, 64, 0.5)
		_, z := b.put("zombie_nautilus", 4.5, 64, 0.5)
		o, x := b.put("nautilus", 8.5, 64, 0.5)
		b.seaGo(b.players[0].Entity, 8.5, 64, 4.5)
		b.Hurt(o, b.seaBlow(b.players[0].Entity), 1)
		b.pass(20)
		at := o.Body.Pos
		b.pass(40)
		equal(t, v+": is angry", x.mind.target, b.players[0].ID)
		equal(t, v+": where an angry one is", o.Body.Pos, at)
		b.exit(o, entity.Discarded)
		b.pass(fullAir - drownsAt - 30)
		equal(t, v+": a nautilus is hurt", m.Health < float32(m.Value(b.known.maxHealth)), true)
		equal(t, v+": a zombie nautilus is hurt", z.Health < float32(z.Value(b.known.maxHealth)), false)
		b, _ = seaLab(t, v)
		_, m = b.put("nautilus", 0.5, 56, 0.5)
		_, z = b.put("zombie_nautilus", 4.5, 56, 0.5)
		b.pass(fullAir - drownsAt + 30)
		equal(t, v+": hurt in the water", [2]bool{m.Health < float32(m.Value(b.known.maxHealth)), z.Health < float32(z.Value(b.known.maxHealth))}, [2]bool{})
	}
}

func TestNautilusInTheSun(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 9.5)
	_, bare := b.put("zombie_nautilus", 0.5, 64, 0.5)
	o, armored := b.put("zombie_nautilus", 4.5, 64, 0.5)
	b.equip(o, armored, BodyArmor, b.stack("iron_nautilus_armor", 1))
	b.pass(200)
	equal(t, "burns", bare.Fire > 0 || bare.Dead(), true)
	equal(t, "burns in armor", armored.Fire > 0, false)
	equal(t, "wear of the armor", b.env.Items.Damage(armored.Gear[BodyArmor]), 0)
}

func TestNautilusPoison(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			e, m := b.put(name, 0.5, 56, 0.5)
			b.afflict(e, "poison", 1, 200)
			b.pass(60)
			equal(t, v+": health of a poisoned "+name, m.Health, float32(m.Value(b.known.maxHealth)))
		}
	}
}

// TestNautilusHunts has a pufferfish near by that survives everything. Official nautiluses dash at it once, 2400 to 3600 ticks after they came or
// after the last time, and zombie nautiluses never.
func TestNautilusHunts(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			what, name string
			is         func(*lab, *Player, *entity.Entity, *Mob)
			far, aside float64
			hunts      bool
		}{
			{"a wild one", "nautilus", func(*lab, *Player, *entity.Entity, *Mob) {}, 5, 0, true},
			{"a wild one farther away", "nautilus", func(*lab, *Player, *entity.Entity, *Mob) {}, 11, 0, false},
			{"a wild one around the corner", "nautilus", func(*lab, *Player, *entity.Entity, *Mob) {}, 9, 5.5, false},
			{"a zombie", "zombie_nautilus", func(*lab, *Player, *entity.Entity, *Mob) {}, 5, 0, false},
			{"a baby", "nautilus", func(b *lab, _ *Player, e *entity.Entity, _ *Mob) { b.SetGrowth(e, -childhood) }, 5, 0, false},
			{"a tame one", "nautilus", func(b *lab, p *Player, e *entity.Entity, m *Mob) { b.befriend(e, m, p) }, 5, 0, false},
		} {
			b := newPackLab(t, v, &testSky{})
			b.blocks.Fill(-7, 40, -7, 7, 60, 7, "stone")
			b.blocks.Fill(-6, 50, -6, 6, 56, 6, "water")
			p, _ := b.join("Anna", 0.5, 62, 0.5)
			e, m := b.put(c.name, -5.5, 53, 0.5)
			c.is(b, p, e, m)
			fish, x := b.put("pufferfish", 0, 53, 0.5)
			x.Still, x.Health = true, 1000
			var hits []int32
			for range 7400 {
				if n := m.Nature.(*Nautilus); n.dash == 0 {
					e.Body.Pos = geom.Vec3{X: -5.5, Y: 53, Z: 0.5}
				}
				fish.Body.Pos = geom.Vec3{X: -5.5 + c.far, Y: 53, Z: 0.5 + c.aside}
				if b.pass(1); m.Nature.(*Nautilus).dash == nautilusDashed-1 {
					hits = append(hits, e.Age)
				}
			}
			if !c.hunts {
				equal(t, v+": dashes of "+c.what, len(hits), 0)
				continue
			}
			if len(hits) < 2 || len(hits) > 3 || hits[0] < 2400 || hits[0] > 3700 || hits[1]-hits[0] < 2400 || hits[1]-hits[0] > 3700 {
				t.Errorf("%s: %s dashes at the ages %v", v, c.what, hits)
			}
			equal(t, v+": the fish is hurt", x.Health < 1000, true)
		}
	}
}

func TestNautilusStrikesBack(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			b, p := seaLab(t, v)
			e, m := b.put(name, 0.5, 56, 0.5)
			b.seaGo(p.Entity, 5.5, 56, 0.5)
			b.pass(100)
			equal(t, v+": is after nobody by itself", m.mind.target, entity.ID(0))
			at := e.Body.Pos
			at.X -= math.Copysign(5, at.X)
			b.seaGo(p.Entity, at.X, at.Y, at.Z)
			b.Hurt(e, b.seaBlow(p.Entity), 1)
			b.until("the player is hurt", 200, func() bool {
				if x := m.Nature.(*Nautilus); x.dash > 0 && x.dash < nautilusDashed-1 && math.Abs(float64(between180(e.Body.Rot.Yaw-yawTo(e.Body.Vel)))) > 20 {
					t.Errorf("%s: it dashes to %v with a yaw of %v", v, e.Body.Vel, e.Body.Rot.Yaw)
				}
				b.seaGo(p.Entity, at.X, at.Y, at.Z)
				return p.Health < 20
			})
			e, m = b.nautilusOf(p, name, 0.5, 60, 0.5)
			b.Hurt(e, b.seaBlow(p.Entity), 1)
			b.pass(4)
			equal(t, v+": a tame one is after nobody", m.mind.target, entity.ID(0))
		}
	}
}

// TestNautilusHitsWhoIsInBetween lets one dash at a player. A cow is in the way or not. The numbers are those of the official servers.
func TestNautilusHitsWhoIsInBetween(t *testing.T) {
	for _, v := range versions {
		for name, fast := range map[string]float64{"nautilus": 0.61, "zombie_nautilus": 0.51} {
			for _, blocked := range []bool{true, false} {
				b, p := seaLab(t, v)
				e, m := b.put(name, 0.5, 56, 0.5)
				z := 10.5
				if blocked {
					z = 0.5
				}
				_, cow := b.put("cow", 4.5, 56, z)
				cow.Still = true
				b.kinds[e.Type].goals = b.kinds[e.Type].goals[:1] // it only fights
				b.seaGo(p.Entity, 7.5, 56, 0.5)
				b.Hurt(e, b.seaBlow(p.Entity), 1)
				b.audience.near = nil
				b.until("somebody is hurt", 200, func() bool {
					was := e.Body.Pos
					b.seaGo(p.Entity, 7.5, 56, 0.5)
					equal(t, "shows a dash that is its own", m.Nature.(*Nautilus).Dashing, false)
					if b.pass(1); p.Health == 20 && cow.Health == 10 {
						near(t, v+": blocks per tick of a "+name, math.Round(math.Sqrt(between(was, e.Body.Pos))*1000)/1000, fast)
					}
					return p.Health < 20 || cow.Health < 10
				})
				equal(t, fmt.Sprintf("%s: a %s hits the cow, not the player", v, name), [2]bool{cow.Health < 10, p.Health == 20}, [2]bool{blocked, blocked})
				equal(t, "dashes that are heard", b.seaHears(name+".dash"), 1)
			}
		}
	}
}

// TestNautilusDashes has the numbers of the official servers. The player is out of its way as soon as it dashes.
func TestNautilusDashes(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			for _, c := range []struct{ side, dash int }{{5, 21}, {14, 1}} {
				b, p := seaLab(t, v)
				e, _ := b.put(name, -14.5, 56, 0.5)
				b.kinds[e.Type].goals = b.kinds[e.Type].goals[:1] // it only fights
				b.seaGo(p.Entity, -8.5, 56, 0.5)
				b.Hurt(e, b.seaBlow(p.Entity), 1)
				b.audience.near = nil
				b.until("it dashes", 40, func() bool { return b.seaHears(name+".dash") > 0 })
				b.audience.near = nil
				b.seaGo(p.Entity, -8.5, 56, float64(c.side)+0.5)
				ticks := b.until("it dashes again", 120, func() bool { return b.seaHears(name+".dash") > 0 })
				equal(t, fmt.Sprintf("%s: ticks from one dash of a %s to the next, %d blocks beside its prey", v, name, c.side), ticks, c.dash+82)
			}
			b, p := seaLab(t, v)
			e, _ := b.put(name, 0.5, 56, 0.5)
			b.kinds[e.Type].goals = b.kinds[e.Type].goals[:1]
			b.seaGo(p.Entity, 1.5, 56, 0.5)
			b.Hurt(e, b.seaBlow(p.Entity), 1)
			b.audience.near = nil
			b.pass(80)
			equal(t, fmt.Sprintf("%s: dashes of a %s that touches its prey", v, name), b.seaHears(name+".dash"), 1)
			for far, want := range map[float64]bool{10.9: true, 11.1: false} {
				b, p := seaLab(t, v)
				e, m := b.put(name, 0.5, 56, 0.5)
				b.seaGo(p.Entity, 0.5+far, 56, 0.5)
				m.mind.target = p.ID
				b.look(b.rooms[0])
				th := b.shoreThought(e)
				b.kinds[e.Type].goals[0].run(th)
				equal(t, fmt.Sprintf("%s: a %s dashes at somebody %v blocks away", v, name, far), m.Nature.(*Nautilus).dash > 0, want)
			}
		}
	}
}

// TestNautilusHitsItsPreyFirst puts somebody else closer to it, and its rider closest.
func TestNautilusHitsItsPreyFirst(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.put("zombie_nautilus", 0.5, 56, 0.5)
	rider, x := b.put("drowned", 0.5, 57, 0.5)
	equal(t, "somebody rides it", b.Mount(rider, e), true)
	cow, y := b.put("cow", 0.8, 56, 0.5)
	m.Still, x.Still, y.Still = true, true, true
	b.seaGo(p.Entity, 1.3, 56, 0.5)
	b.pass(1)
	equal(t, "touches the closest", b.shoreThought(e).nautilusTouches(), cow)
	m.mind.target = p.ID
	equal(t, "touches its prey", b.shoreThought(e).nautilusTouches(), p.Entity)
	b.exit(cow, entity.Discarded)
	b.seaGo(p.Entity, 9.5, 56, 0.5)
	b.pass(1)
	equal(t, "touches its rider", b.shoreThought(e).nautilusTouches() != nil, false)
}

func TestNautilusNeedsSight(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.put("nautilus", 0.5, 56, 0.5)
	b.blocks.Fill(3, 50, -20, 3, 63, 20, "stone")
	b.seaGo(p.Entity, 5.5, 56, 0.5)
	b.Hurt(e, b.seaBlow(p.Entity), 1)
	for range 40 {
		b.pass(1)
		equal(t, "dashes at a wall", m.Nature.(*Nautilus).Dashing, false)
	}
	equal(t, "is angry", m.mind.target, p.ID)
}

func TestNautilusUnderAMonster(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("zombie_nautilus", 0.5, 56, 0.5)
		z, _ := b.put("zombie", 0.5, 56, 0.5)
		equal(t, v+": rides", b.Mount(z, e), true)
		b.seaGo(p.Entity, 6.5, 56, 0.5)
		b.SetTarget(z, p.Entity, AimByPlugin)
		b.until("it hunts, too", 2*nautilusAsks, func() bool { b.SetTarget(z, p.Entity, AimByPlugin); return m.mind.target == p.ID })
	}
	for _, c := range []struct {
		rider string
		tame  bool
	}{{"dolphin", false}, {"zombie", true}} {
		b, p := seaLab(t, "26.4.1")
		e, m := b.put("nautilus", 0.5, 56, 0.5)
		if c.tame {
			b.befriend(e, m, p)
		}
		z, _ := b.put(c.rider, 0.5, 56, 0.5)
		b.Mount(z, e)
		b.seaGo(p.Entity, 6.5, 56, 0.5)
		for range 2 * nautilusAsks {
			b.SetTarget(z, p.Entity, AimByPlugin)
			b.pass(1)
			equal(t, "it hunts for a "+c.rider, m.mind.target, entity.ID(0))
		}
	}
}

func TestNautilusStaysAtHome(t *testing.T) {
	for _, c := range []struct {
		far    float64
		saddle bool
		back   bool
	}{{nautilusBound - 1, true, false}, {nautilusBound + 1, true, true}, {nautilusFree - 1, false, false}, {nautilusFree + 1, false, true}} {
		b, p := seaLab(t, "26.4.1")
		e, m := b.nautilusOf(p, "nautilus", -17.5, 56, 0.5)
		if !c.saddle {
			b.rearm(e, m, Saddle, item.Stack{})
		}
		b.kinds[e.Type].goals = []goal{nautilusGoesHome(7)}
		b.pass(2)
		b.seaGo(e, c.far-17.5, 56, 0.5)
		b.pass(100)
		equal(t, fmt.Sprint("swims home from ", c.far), e.Body.Pos.X < c.far-19, c.back)
	}
}

func TestNautilusGetsAHome(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	e, m := b.nautilusOf(p, "nautilus", -17.5, 56, 0.5)
	x := m.Nature.(*Nautilus)
	x.Owner = entity.UUID{}
	b.until("it is tame", 100, func() bool {
		b.seaGo(p.Entity, -15.5, 56, 0.5)
		b.hold(p, "pufferfish", 1)
		b.Interact(p, e, Touch{})
		return x.owned()
	})
	near(t, "home of a new pet", x.home.X, e.Body.Pos.X)
	moved := func(to float64) bool {
		b.pass(2)
		b.seaGo(e, to, 56, 0.5)
		b.pass(2)
		return math.Abs(x.home.X-to) < 2
	}
	equal(t, "alone", moved(0.5), false)
	b.Mount(p.Entity, e)
	equal(t, "with its owner", moved(10.5), true)
	b.Dismount(p.Entity)
	equal(t, "alone again", moved(0.5), false)
	b.seaGo(p.Entity, 0.5, 57, 2.5)
	b.hold(p, "lead", 1)
	b.Interact(p, e, Touch{})
	equal(t, "is led", b.HolderOf(e), p.Entity)
	equal(t, "on a lead", moved(3.5), true)
}

// TestNautilusRoams has what the official servers show: it starts anew as soon as it is there, and swims with its nose ahead.
func TestNautilusRoams(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"nautilus", "zombie_nautilus"} {
			b, p := seaLab(t, v)
			e, m := b.put(name, 0.5, 56, 0.5)
			rests, along, back := 0, 0, 0
			for range 3000 {
				at := e.Body.Pos
				if b.pass(1); m.mind.at >= len(m.mind.way) {
					rests++
				}
				way := geom.Vec3{X: e.Body.Pos.X - at.X, Z: e.Body.Pos.Z - at.Z}
				if off := math.Abs(float64(between180(yawTo(way) - e.Body.Rot.Yaw))); math.Hypot(way.X, way.Z) > 0.05 && off < 60 {
					along++
				} else if math.Hypot(way.X, way.Z) > 0.05 && off > 120 {
					back++
				}
			}
			if rests > 600 || along < 1000 || back > along/5 {
				t.Errorf("%s: a %s rests for %d ticks, and swims %d ahead and %d backwards", v, name, rests, along, back)
			}
			b.seaGo(p.Entity, 0.5, 130, 0.5)
			b.pass(200)
			far, was := 0.0, e.Body.Pos
			for range 300 {
				b.pass(1)
				far, was = far+math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z), e.Body.Pos
			}
			if far < 10 {
				t.Errorf("%s: a %s swims %.1f blocks along while nobody is near", v, name, far)
			}
		}
	}
}

// TestSeaStartsInTheNearestBlock has beings close below the next block, from where official ones do not dive first.
func TestSeaStartsInTheNearestBlock(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-12, 50, -12, 12, 60, 12, "water")
	b.join("Anna", 0.5, 70, 0.5)
	for _, kind := range []string{"cod", "dolphin", "nautilus"} {
		for _, c := range []struct {
			y    float64
			want int32
		}{{53.4, 53}, {53.6, 54}} {
			e, m := b.put(kind, 0.5, c.y, 0.5)
			b.pass(1)
			th := b.shoreThought(e)
			th.b.Pos = geom.Vec3{X: 0.5, Y: c.y, Z: 0.5}
			if !th.leave(geom.Vec3{X: 8.5, Y: float64(c.want), Z: 0.5}, 1) || len(m.mind.way) < 5 {
				t.Fatalf("a %s has no way", kind)
			}
			for _, p := range m.mind.way {
				if p.Y != c.want {
					t.Errorf("a %s at %v swims past %v", kind, c.y, p)
				}
			}
			b.Vanish(e)
		}
	}
}

func TestNautilusIsSaved(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, _ := b.nautilusOf(p, "zombie_nautilus", 0.5, 56, 0.5)
		again, err := b.Load(b.Save(e).Clone())
		if err != nil {
			t.Fatal(err)
		}
		m := again.Logic.(*Mob)
		equal(t, v+": owner", m.Nature.(*Nautilus).Owner, p.UUID)
		equal(t, "saddle", m.Gear[Saddle].Count, int32(1))
		equal(t, "stays", m.Stays, true)
	}
}

// --- all of them --------------------------------------------------------------------------------------------------------

func TestSeaSounds(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		for _, c := range []struct {
			name, sounds string
			wet, small   bool
			want         string // the first of them
		}{
			{"cod", "flop hurt death", false, false, "cod.flop"}, {"salmon", "flop hurt death", false, false, "salmon.flop"},
			{"tropical_fish", "flop hurt death", false, false, "tropical_fish.flop"}, {"pufferfish", "flop blow_up blow_out hurt death", false, false, "puffer_fish.flop"},
			{"squid", "ambient hurt death squirt", true, false, "squid.ambient"}, {"glow_squid", "ambient hurt death squirt", true, false, "glow_squid.ambient"},
			{"dolphin", "ambient hurt death", true, false, "dolphin.ambient_water"}, {"dolphin", "ambient hurt death", false, false, "dolphin.ambient"},
			{"guardian", "ambient hurt death", true, false, "guardian.ambient"}, {"guardian", "ambient hurt death", false, false, "guardian.ambient_land"},
			{"elder_guardian", "hurt ambient death", true, false, "elder_guardian.hurt"}, {"elder_guardian", "hurt ambient death", false, false, "elder_guardian.hurt_land"},
			{"nautilus", "ambient hurt death eat", true, false, "nautilus.ambient"}, {"nautilus", "ambient hurt death eat", false, false, "nautilus.ambient_land"},
			{"nautilus", "ambient hurt death eat", true, true, "baby_nautilus.ambient"}, {"nautilus", "ambient hurt death eat", false, true, "baby_nautilus.ambient_land"},
			{"zombie_nautilus", "ambient hurt death eat", true, false, "zombie_nautilus.ambient"},
			{"zombie_nautilus", "ambient hurt death eat", false, false, "zombie_nautilus.ambient_land"},
		} {
			e, m := b.put(c.name, 0.5, 56, 0.5)
			if m.fluids.Water = 0; c.wet {
				m.fluids.Water = 1
			}
			if c.small {
				b.SetGrowth(e, -childhood)
			}
			for i, sound := range strings.Fields(c.sounds) {
				b.call(e, sound)
				x, ok := last[*out.Sound](b.audience.near)
				low := float32(0.8)
				if c.small {
					low = 1.3
				}
				if !ok || x.ID == registry.None || x.Pitch < low || x.Pitch > low+0.4 || x.Volume != 1 && m.kind.loud == 1 {
					t.Errorf("%s: sound %s of a %s: %+v", v, sound, c.name, x)
				} else if i == 0 {
					equal(t, v+": sound", x.Name, key.Key("minecraft:entity."+c.want))
				}
			}
		}
	}
}

func TestSeaSwimsWithSounds(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			name, sound string
			small       bool
		}{{"cod", "fish.swim", false}, {"pufferfish", "fish.swim", false}, {"dolphin", "dolphin.swim", false}, {"nautilus", "nautilus.swim", false}, {"nautilus", "baby_nautilus.swim", true}} {
			b, p := seaLab(t, v)
			b.SetMode(p, Creative)
			b.seaGo(p.Entity, 0.5, 60, 0.5)
			e, _ := b.put(c.name, 0.5, 56, 0.5)
			if c.small {
				b.SetGrowth(e, -childhood)
			}
			b.audience.near = nil
			b.until("a "+c.name+" is heard", 2000, func() bool { return b.seaHears(c.sound) > 0 })
		}
	}
}

func TestSeaOnLand(t *testing.T) {
	for _, v := range versions {
		for name, c := range map[string]struct {
			sound string
			high  float64
		}{"cod": {"cod.flop", 0.784}, "dolphin": {"", 1.261}, "pufferfish": {"puffer_fish.flop", 0.784}, "guardian": {"", 1.261}, "elder_guardian": {"", 1.261}} {
			b := newPackLab(t, v, &testSky{})
			b.join("Anna", 0.5, 64, 9.5)
			e, _ := b.put(name, 0.5, 64, 0.5)
			if c.sound == "" {
				b.kinds[e.Type].goals = nil // it looks at nobody
			}
			b.audience.near = nil
			high, yaws := 0.0, map[float32]bool{}
			for range 60 {
				b.pass(1)
				high, yaws[e.Body.Rot.Yaw] = max(high, e.Body.Pos.Y-64), true
				if len(b.kinds[e.Type].goals) == 0 {
					equal(t, "yaw of the head", e.Body.HeadYaw, e.Body.Rot.Yaw)
				}
			}
			near(t, v+": height of the hops of a "+name, math.Round(high*1000)/1000, c.high)
			equal(t, v+": only a dolphin is heard on the ground, here a "+name, len(b.soundsOf("block.grass.step")) > 0, name == "dolphin")
			if c.sound == "" {
				equal(t, "turns while it hops", len(yaws) > 2, true)
				equal(t, "flops that are heard", b.seaHears(name+".flop"), 0)
				continue
			}
			list := b.soundsOf("entity." + c.sound)
			equal(t, v+": flops of a "+name, len(list) > 2, true)
			equal(t, "volume", list[0].Volume, float32(1))
		}
	}
}

// TestSeaHopsFar has hops of beings on land: only the air slows them, from their first tick on.
func TestSeaHopsFar(t *testing.T) {
	for _, name := range []string{"cod", "dolphin", "guardian"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		e, _ := b.put(name, 0.5, 64, 0.5)
		b.pass(5)
		seen := 0
		for range 100 {
			was, ground := e.Body.Pos, e.Body.OnGround
			b.pass(1)
			went := math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
			if !ground || e.Body.OnGround || went < 0.02 {
				continue
			}
			seen++
			near(t, name+": share of its speed after the first tick of a hop", math.Round(math.Hypot(e.Body.Vel.X, e.Body.Vel.Z)/went*100)/100, 0.91)
		}
		equal(t, name+" hops", seen > 3, true)
	}
}

// The command tp says that everybody is on the ground. Measured with the official 26.4.1: only guardians hop in the air because of that.
func TestFishInTheAirDoNotHop(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for name, hops := range map[string]bool{"cod": false, "salmon": false, "tadpole": false, "dolphin": false, "guardian": true} {
		e, _ := b.put(name, 0.5, 80, 0.5)
		b.pass(1)
		e = b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 90, Z: 0.5}})
		edit(e, func(b *entity.Body) { b.Vel, b.OnGround = geom.Vec3{}, true })
		b.pass(2)
		equal(t, name+" hops", e.Body.Pos.Y > 90, hops)
		b.exit(e, entity.Discarded)
	}
}

func TestSchoolFlopsWhileItDies(t *testing.T) {
	for _, name := range []string{"cod", "pufferfish"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		e, _ := b.put(name, 0.5, 64, 0.5)
		b.pass(3)
		b.Kill(e)
		b.audience.near = nil
		b.pass(19)
		if n := len(b.soundsOf("entity." + map[string]string{"cod": "cod", "pufferfish": "puffer_fish"}[name] + ".flop")); n != 2 {
			t.Error("flops of a dead", name, n)
		}
	}
}

// TestSeaSoundsAreTheSame has the sounds that have the same pitch each time on the official servers, unlike those of a dash that a rider asks for.
func TestSeaSoundsAreTheSame(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, m := b.put("dolphin", 0.5, 56, 0.5)
		n, x := b.nautilusOf(p, "nautilus", 0.5, 56, 8.5)
		b.audience.near = nil
		for i := range 5 {
			m.kind.hit(b.Entities, e, m, p.Entity)
			x.fluids.Water = 1
			nautilusRushes(b.Entities, n, x, nil)
			for _, name := range []string{"dolphin.attack", "nautilus.dash"} {
				list := b.soundsOf("entity." + name)
				if len(list) != i+1 || list[i].ID == registry.None || list[i].Volume != 1 || list[i].Pitch != 1 {
					t.Fatalf("%s: %s is played as %+v", v, name, list)
				}
			}
		}
		b.audience.near = nil
		for range 5 {
			nautilusLeaps(b.Entities, n, x, &ridden{}, 1)
			nautilusRested(b.Entities, n, x, nil)
		}
		for _, name := range []string{"dash", "dash_ready"} {
			list := b.soundsOf("entity.nautilus." + name)
			equal(t, v+": sounds of a "+name, len(list), 5)
			equal(t, v+": the same pitch with a rider", list[0].Pitch == list[1].Pitch, false)
		}
	}
}

// TestSeaSoundsInTheWater has the formulas of the official servers for those that swim and fall into the water.
func TestSeaSoundsInTheWater(t *testing.T) {
	way := geom.Vec3{X: 0.3, Y: 0.1, Z: 0.4}
	force := math.Sqrt(0.2*0.25 + 0.01)
	for _, v := range versions {
		for mob, name := range map[string][2]string{
			"cod": {"fish.swim", "generic.splash"}, "pufferfish": {"fish.swim", "generic.splash"}, "dolphin": {"dolphin.swim", "dolphin.splash"},
			"nautilus": {"nautilus.swim", "generic.splash"}, "zombie_nautilus": {"zombie_nautilus.swim", "generic.splash"},
			"squid": {"", "generic.splash"}, "glow_squid": {"", "generic.splash"}, "guardian": {"", "hostile.splash"},
		} {
			b, p := seaLab(t, v)
			e, m := b.put(mob, 0.5, 56, 0.5)
			b.seaGo(p.Entity, 0.5, 60, 0.5)
			th := b.shoreThought(e)
			b.audience.near = nil
			for i := range 405 {
				if m.fluids.Water = 1; i == 0 {
					m.fluids.Water = 0
				}
				th.b.Vel, th.b.Pos = way, plus(e.Body.Pos, way)
				th.tramps()
				th.b.Vel = geom.Vec3{X: 3 * way.X, Y: 3 * way.Y, Z: 3 * way.Z} // only the splash asks for it
				m.kind.act(th)
			}
			b.carryOut(b.level, e.ID)
			low, high := float32(1), float32(1)
			for i, want := range []struct {
				times  int
				volume float64
			}{{121, 0.35 * force}, {1, 0.6 * force}} { // 202.5 blocks along the ground
				if name[i] == "" {
					continue
				}
				list := b.soundsOf("entity." + name[i])
				equal(t, v+": times that "+name[i]+" of a "+mob+" is heard", len(list), want.times)
				for _, x := range list {
					near(t, "volume of "+name[i], math.Round(float64(x.Volume)*1e5)/1e5, math.Round(want.volume*1e5)/1e5)
					low, high = min(low, x.Pitch), max(high, x.Pitch)
				}
			}
			if name[0] == "" {
				equal(t, v+": sounds of a "+mob, len(b.audience.near), 1)
			} else if low < 0.6 || low > 0.8 || high < 1.2 || high > 1.4 {
				t.Errorf("%s: a %s sounds at %.2f to %.2f", v, mob, low, high)
			}
		}
	}
}

// TestSeaRests looks at what they do with nobody around, and with somebody. Only nautiluses never rest: on the official server they swim
// on for 4000 ticks far from all players.
func TestSeaRests(t *testing.T) {
	for _, name := range []string{"cod", "squid", "glow_squid", "dolphin", "guardian", "nautilus"} {
		for _, seen := range []bool{false, true} {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.blocks.Fill(-21, 49, -21, 21, 63, 21, "stone")
			b.blocks.Fill(-20, 50, -20, 20, 63, 20, "water")
			if seen {
				p, _ := b.join("Anna", 0.5, 74, 0.5)
				b.SetMode(p, Creative)
			}
			e, m := b.put(name, 0.5, 56, 0.5)
			if name == "dolphin" {
				m.Lungs, m.Air = dolphinLungs, dolphinLungs
			}
			b.pass(300)
			way := 0.0
			for range 1500 {
				at := e.Body.Pos
				b.pass(1)
				way += math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z)
			}
			most := 0.5
			if name == "dolphin" {
				most = 14 // it may float up and leap
			}
			if goes := seen || name == "nautilus"; goes && way < 3 || !goes && way > most {
				t.Errorf("a %s swims %.1f blocks, seen: %v", name, way, seen)
			}
		}
	}
}

// TestSeaSwims has the laws of the official servers: all of them keep nine tenths of their speed. Fish and guardians turn at once and take
// a while to get fast, the others turn their nose bit by bit and push with full strength.
func TestSeaSwims(t *testing.T) {
	for _, v := range versions {
		for name, want := range map[string]struct {
			pace, soon, later float64
			yaw, pitch        float32 // after a tick, when the way leads back and up
		}{
			"cod": {1, 0.081, 1.646, 90, 0}, "guardian": {1, 0.838, 12.241, 90, -1}, "elder_guardian": {1, 0.503, 7.344, 90, -1},
			"dolphin": {1, 0.993, 7.472, 10, -5}, "nautilus": {nautilusLazy, 0.457, 3.440, 10, -5}, "zombie_nautilus": {nautilusLazy, 0.503, 3.784, 10, -5},
		} {
			b := newPackLab(t, v, &testSky{})
			b.blocks.Fill(-9, 49, -9, 9, 63, 40, "stone")
			b.blocks.Fill(-8, 50, -8, 8, 63, 39, "water")
			b.join("Anna", 0.5, 74, 0.5)
			e, m := b.put(name, 0.5, 56, 0.5)
			b.kinds[e.Type].goals, b.kinds[e.Type].hunts = nil, nil
			e.Body.Rot, e.Body.HeadYaw = geom.Rot{}, 0
			from := e.Body.Pos
			swims := func(ticks int, way geom.Vec3) {
				for range ticks {
					m.mind.want = steering{to: plus(e.Body.Pos, way), pace: want.pace, on: true}
					b.pass(1)
				}
			}
			swims(10, geom.Vec3{Z: 100})
			soon := e.Body.Pos.Z - from.Z
			swims(30, geom.Vec3{Z: 100})
			if later := e.Body.Pos.Z - from.Z; math.Abs(soon-want.soon) > 0.005 || math.Abs(later-want.later) > 0.05 {
				t.Errorf("%s: a %s swims %.3f and %.3f blocks in 10 and 40 ticks, want %.3f and %.3f", v, name, soon, later, want.soon, want.later)
			}
			swims(1, geom.Vec3{X: -1, Y: 5, Z: -10})
			if yaw := e.Body.Rot.Yaw; math.Abs(float64(yaw-want.yaw)) > 0.1 || want.pitch != -1 && e.Body.Rot.Pitch != want.pitch {
				t.Errorf("%s: a %s that turns around looks to %v after a tick, want %v and %v", v, name, e.Body.Rot, want.yaw, want.pitch)
			}
		}
	}
}

// TestSeaRestsAndDrifts has what a body does that swims nowhere: fish and nautiluses rise, guardians sink, dolphins stay where they are.
func TestSeaRestsAndDrifts(t *testing.T) {
	for _, v := range versions {
		for name, want := range map[string]float64{"cod": 0.2, "dolphin": 0.2, "nautilus": 1.56, "guardian": -1.51} {
			b, _ := seaLab(t, v)
			e, _ := b.put(name, 0.5, 56, 0.5)
			b.kinds[e.Type].goals, b.kinds[e.Type].hunts = nil, nil
			b.pass(40)
			near(t, fmt.Sprintf("%s: blocks that a resting %s goes up", v, name), math.Round((e.Body.Pos.Y-56)*100)/100, want)
		}
	}
}

// TestSeaTiresOfItsWay has how long the ways of fish are on the official servers: 100 ticks at most before 26.4.
func TestSeaTiresOfItsWay(t *testing.T) {
	for _, v := range versions {
		for _, name := range []string{"cod", "nautilus"} {
			b := newPackLab(t, v, &testSky{})
			b.blocks.Fill(-9, 49, -9, 9, 63, 40, "stone")
			b.blocks.Fill(-8, 50, -8, 8, 63, 39, "water")
			b.join("Anna", 0.5, 74, 0.5)
			e, m := b.put(name, 0.5, 56, 0.5)
			to, begun := geom.Vec3{X: 0.5, Y: 56, Z: 9.5}, false
			if name == "nautilus" {
				to.Z = 14.5
			}
			b.kinds[e.Type].hunts = nil
			b.kinds[e.Type].goals = []goal{{uses: walks, begin: func(t *thought) bool {
				first := !begun && t.mayLook()
				begun = begun || first
				return first && t.leave(to, map[bool]float64{true: 1, false: nautilusLazy}[name == "cod"])
			}, stay: walking, end: halts}}
			b.until("it swims", 10, func() bool { return m.mind.at < len(m.mind.way) })
			n := 1 + b.until("it rests", 400, func() bool { return m.mind.at >= len(m.mind.way) })
			there := math.Abs(e.Body.Pos.Z-to.Z) < 0.6
			if tires := name == "cod" && b.data.Version.Protocol < protocol26_4; tires == there || tires && (n < 99 || n > 101) || !tires && n < 110 {
				t.Errorf("%s: a %s swims for %d ticks, there: %v", v, name, n, there)
			}
		}
	}
}

// TestSeaCallsSoon has how many of new beings are heard in their first 60 ticks on the official server 26.4.1: 83 of 100.
func TestSeaCallsSoon(t *testing.T) {
	b, p := seaLab(t, "26.4.1")
	const all = 300
	for i := range all {
		b.put("squid", float64(i%30)-14, 56, float64(i/30))
	}
	b.seaGo(p.Entity, 0.5, 62, 5)
	b.audience.near = nil
	b.pass(60)
	if n := b.seaHears("squid.ambient"); n < all*2/3 || n > all*9/10 {
		t.Errorf("%d of %d are heard in the first 60 ticks", n, all)
	}
}

// TestSquidRounds has the round of the official servers: nothing slows a squid down at first, then it pushes, then it glides.
func TestSquidRounds(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		e, m := b.put("squid", 0.5, 56, 0.5)
		x := m.Nature.(*Squid)
		b.pass(5)
		kept, pushed, slowed := 0, 0, 0
		for range 400 {
			was, before := e.Body.Vel, e.Body.Rot.Yaw
			b.pass(1)
			switch v := e.Body.Vel; {
			case x.phase >= math.Pi:
				slowed++
				near(t, "speed while it glides", math.Round(v.X*1e6)/1e6, math.Round(halted(was).X*0.9*1e6)/1e6)
			case x.phase >= 0.75*math.Pi:
				pushed++
				equal(t, "speed after a push", v, x.way)
			default:
				kept++
				equal(t, "speed before a push", v, halted(was))
			}
			to := float32(-math.Atan2(e.Body.Vel.X, e.Body.Vel.Z) * 180 / math.Pi)
			near(t, v+": yaw", math.Round(float64(e.Body.Rot.Yaw)*100)/100, math.Round(float64(before+(to-before)*0.1)*100)/100)
		}
		equal(t, v+": all parts of a round", kept > 60 && pushed > 15 && slowed > 100, true)
	}
}

// seaReef is a world with a lake in which beings of the small data set behave like those of the sea.
func seaReef(t *testing.T) (*lab, world.Slots) {
	b, slots := newRealLab(t, 4)
	b.landscape(4)
	b.place(-41, 49, -41, 41, 63, 41, "stone")
	b.place(-40, 50, -40, 40, 63, 40, "water")
	prey, plays := []registry.ID{b.Types.ID("minecraft:sheep")}, dolphin()
	dolphinLearnsToPlay(plays, dolphinEagerly)
	for name, k := range map[string]*species{
		"cow": cods(), "pig": plays, "sheep": squid("squid"), "chicken": puffers(), "zombie": guardian(&prey), "skeleton": nautilus(&prey),
		"creeper": glowSquid(), "spider": elderGuardian(&prey), "villager": zombieNautilus(),
	} {
		b.teach(name, k)
	}
	r := rand.New(rand.NewPCG(5, 5))
	for i := range 180 {
		name := []string{"cow", "pig", "sheep", "chicken", "zombie", "skeleton", "creeper", "spider", "villager"}[i%9]
		b.put(name, r.Float64()*70-35, 51+r.Float64()*10, r.Float64()*70-35)
	}
	b.habitats = nil
	return b, slots
}

func TestSeaDoesNotAllocate(t *testing.T) {
	b, _ := seaReef(t)
	p, _ := b.join("Anna", 0.5, 56, 0.5)
	p.Invulnerable = true
	b.pass(300)
	b.dolphinFriend(p) // from here on nothing of what they plan happens
	for i := range 20 {
		b.drop("stone", 1, float64(i*3)-30, 56, 3.5)
	}
	for _, name := range []string{"zombie", "skeleton", "spider", "villager", "pig"} {
		for i, e := range b.of(name) {
			if m := e.Logic.(*Mob); i%2 == 0 {
				m.hunt(p.Entity)
			}
		}
	}
	var chunks []geom.ChunkPos
	for i := range int32(64) {
		chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
	}
	m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
	var intents []tick.Intent
	round := func() {
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
				b.commitMove(tk, b.level, in)
			}
		}
		for e := range b.level.Ents.(*entity.Index).All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.deeds = m.deeds[:0]
				if m.Air < m.MostAir() {
					m.Air = 200 // one byte, which needs no memory of its own
				}
			}
		}
	}
	for range 300 {
		round()
	}
	equal(t, "allocations", testing.AllocsPerRun(300, round), 0.0)
}

func TestSeaOnAnyNumberOfWorkers(t *testing.T) {
	const ticks = 60
	counts := []int{1, 3, 8}
	got := make([]string, len(counts))
	t.Run("group", func(t *testing.T) {
		for i, workers := range counts {
			t.Run(fmt.Sprint(workers), func(t *testing.T) {
				t.Parallel()
				b, slots := seaReef(t)
				pool := work.NewPool(workers)
				defer pool.Close()
				e := tick.New(tick.Options{
					Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
					Online: func() int { return 0 }, Log: testLog{t},
				})
				e.AddLevel(b.level)
				b.Install(e, workers)
				p, _ := b.join("Anna", 0.5, 56, 0.5)
				b.SetMode(p, Survival)
				done := 0
				e.AddEnd(system{"count", func(*tick.Tick) {
					if done++; done == ticks {
						got[i] = b.hash()
						e.Stop("done")
					}
				}})
				if err := e.Run(context.Background()); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	equal(t, "the same with 3 workers", got[1], got[0])
	equal(t, "the same with 8 workers", got[2], got[0])
}

func TestSeaRidesBubbles(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 8.5, 80, 8.5)
	b.blocks.Fill(-3, 59, -3, 3, 78, 3, "stone")
	b.blocks.Fill(-2, 60, -2, 2, 77, 2, "bubble_column[drag=false]")
	b.blocks.Fill(-2, 78, -2, 2, 78, 2, "air")
	ride := func(kind key.Key, ticks int) *entity.Entity {
		e := b.Spawn(b.level, b.Types.ID(kind), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
		b.pass(ticks)
		return e
	}
	cod := ride("minecraft:cod", 20)
	if up := cod.Body.Pos.Y - 64; math.Abs(up-8.582) > 0.01 {
		t.Error("a cod rises", up)
	}
	b.exit(cod, entity.Discarded)
	elder := ride("minecraft:elder_guardian", 16)
	if up := elder.Body.Pos.Y - 64; math.Abs(up-10.5) > 0.01 {
		t.Error("an elder rises", up)
	}
	equal(t, "splashes below the top", b.deepParticles("splash"), 0)
	b.pass(1)
	equal(t, "splashes at the top", b.deepParticles("splash"), 18)
	equal(t, "bubbles at the top", b.deepParticles("bubble"), 18)
	b.pass(23)
	if up := elder.Body.Pos.Y - 64; up < 25 {
		t.Error("an elder flies up", up)
	}
}

// Measured: the head of a dolphin or nautilus turns a tick after its body, from 26.4 on together with it.
func TestHeadsOfSwimmersComeLater(t *testing.T) {
	for _, v := range versions {
		b, _ := seaLab(t, v)
		for _, name := range []string{"dolphin", "nautilus"} {
			if b.Types.ID(key.MC(name)) == registry.None {
				continue
			}
			e, m := b.put(name, 0.5, 56, 0.5)
			b.kinds[e.Type].goals = nil
			turns := 0
			for i := range 60 {
				was := e.Body.Rot.Yaw
				m.mind.want = steering{to: plus(e.Body.Pos, geom.Vec3{X: float64(i%20 - 10), Z: 5}), pace: 1, on: true}
				b.pass(1)
				if e.Body.Rot.Yaw == was {
					continue
				}
				want := e.Body.Rot.Yaw
				if b.data.Version.Protocol < protocol26_4 {
					want = was
				}
				equal(t, v+": head of a "+name, e.Body.HeadYaw, want)
				turns++
			}
			equal(t, v+": a "+name+" turns", turns > 10, true)
			b.exit(e, entity.Discarded)
		}
	}
}
