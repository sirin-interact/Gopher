package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestSpidersBringSkeletons(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		const births = 6000
		for name, share := range map[string]float64{"spider": 0.01, "cave_spider": 0} {
			ridden := 0
			for i := range births {
				b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: float64(i%10)*3 - 15, Y: 64, Z: float64(i/10%10)*3 - 15}, []Reason{Naturally, FromCage, Hatched}[i%3])
				if i%100 < 99 {
					continue
				}
				b.pass(1)
				for _, e := range b.of(name) {
					if len(e.Riders) > 0 {
						rider := b.level.Ents.ByID(e.Riders[0])
						equal(t, "rider of a "+name, b.data.Entities[rider.Type].Key, key.Key("minecraft:skeleton"))
						equal(t, "its bow", rider.Logic.(*Mob).Gear[MainHand].Item, b.data.ID(itemTypes, bow))
						ridden++
					}
				}
				for _, kind := range []string{name, "skeleton"} {
					for _, e := range b.of(kind) {
						b.exit(e, entity.Discarded)
					}
				}
			}
			farmShare(t, "share of type "+name+" with a rider", ridden, births, share)
		}
	})
}

// TestSummonedSpiders bring the same along as those that appear by themselves.
func TestSummonedSpiders(t *testing.T) {
	inEveryPack(t, testSky{day: 24000 * 8 * 100, darkness: night}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		const births = 4000
		ridden, charmed := 0, 0
		for range births {
			e := b.newMob(b.Types.ID("minecraft:spider"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.Vary(e, b.level, Summoned)
			if ok, err := b.Introduce(e, b.level, Summoned); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if len(e.Riders) > 0 {
				ridden++
				b.exit(b.level.Ents.ByID(e.Riders[0]), entity.Discarded)
			}
			charmed += len(e.Logic.(*Mob).Effects())
			b.exit(e, entity.Discarded)
		}
		farmShare(t, "summoned spiders with a rider", ridden, births, spiderRiders)
		farmShare(t, "summoned spiders with an effect", charmed, births, spiderCharms*float64(b.Harshness(b.level, geom.BlockPos{Y: 64})))
	})
}

func TestSpidersOfHardWorlds(t *testing.T) {
	inEveryPack(t, testSky{day: 24000 * 8 * 100, darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		birth := func(name string, difficulty uint8, lot float64) []Effect {
			b.rules.difficulty = difficulty
			e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.finishOneOf(e, b.level, Naturally, lot)
			equal(t, "a "+name+" appears", b.appear(e, b.level, Naturally), true)
			defer b.exit(e, entity.Discarded)
			return e.Logic.(*Mob).Effects()
		}
		b.rules.difficulty = hard
		most := spiderCharms * float64(b.Harshness(b.level, geom.BlockPos{Y: 64}))
		for _, x := range []struct {
			lot  float64
			want string
		}{{0.01, "speed"}, {0.39, "speed"}, {0.41, "strength"}, {0.59, "strength"}, {0.61, "regeneration"}, {0.79, "regeneration"}, {0.81, "invisibility"}, {0.99, "invisibility"}} {
			got := birth("spider", hard, x.lot*most)
			if want := (Effect{ID: b.data.ID(effectTypes, key.MC(x.want)), Ticks: Endless, Flags: Visible | Icon}); len(got) != 1 || got[0] != want {
				t.Errorf("effects %v, not %v", got, want)
			}
		}
		equal(t, "effects of others", len(birth("spider", hard, 1.01*most)), 0)
		equal(t, "effects of cave spiders", len(birth("cave_spider", hard, 0)), 0)
		some := 0
		for range 2000 {
			some += len(birth("spider", hard, alone))
		}
		farmShare(t, "spiders with an effect that come alone", some, 2000, most)
		equal(t, "effects in a normal world", len(birth("spider", hard-1, 0)), 0)

		asked := 0
		b.env.Listener = &undeadWitness{b: b, does: func(e *entity.Entity) {
			asked++
			equal(t, "a spider with an effect is in the world", b.level.Ents.ByID(e.ID) == e, true)
			equal(t, "level that it knows", e.Dim, b.level.Dim.Key)
			b.exit(e, entity.Discarded)
		}}
		b.rules.difficulty = hard
		for range 1000 {
			e := b.Spawn(b.level, b.Types.ID("minecraft:spider"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
			if asked > 0 {
				equal(t, "it says that none came", e == nil, true)
				break
			}
			b.exit(e, entity.Discarded)
		}
		equal(t, "questions until somebody takes one away", asked, 1)
	})
}

// TestGroupsShareTheirLot looks at what appears around one place at once.
func TestGroupsShareTheirLot(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:spider", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.join("Anna", 0.5, 64, 0.5)
	x := spawning{b.Entities}
	groups, all := map[float64]geom.BlockPos{}, 0
	for n := range uint64(400) {
		tk := &tick.Tick{Number: n}
		for _, k := range x.Regions(tk, nil) {
			for _, in := range x.Compute(tk, 0, k, []geom.ChunkPos{{X: k.X << 2, Z: k.Z << 2}}, nil) {
				all++
				if at, ok := groups[in.Amount]; ok && max(abs(at.X-in.Pos.X), abs(at.Z-in.Pos.Z)) > 4*spawnSide {
					t.Errorf("one at %v and one at %v belong together", at, in.Pos)
				}
				groups[in.Amount] = in.Pos
			}
		}
	}
	if all-len(groups) < 10 {
		t.Errorf("%d in %d groups", all, len(groups))
	}
}

// TestSpidersOfAGroupShareTheirEffect gives all groups a lot that means speed.
func TestSpidersOfAGroupShareTheirEffect(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:spider", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{day: 24000 * 8 * 100, darkness: night})
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.join("Anna", 0.5, 64, 0.5)
	b.rules.difficulty = hard
	x := spawning{b.Entities}
	for n := range uint64(400) {
		tk := &tick.Tick{Number: n}
		for _, k := range x.Regions(tk, nil) {
			for _, in := range x.Compute(tk, 0, k, []geom.ChunkPos{{X: k.X << 2, Z: k.Z << 2}}, nil) {
				in.Amount = 0.01
				b.commitSpawn(tk, b.level, &in)
			}
		}
	}
	list := b.of("spider")
	equal(t, "at least 20 spiders", len(list) >= 20, true)
	for _, e := range list {
		equal(t, "speed", e.Logic.(*Mob).Effect(b.effect("speed")), 1)
	}
}

// TestSpidersClimbOnWithoutAWay lets one stroll to the other side of a wall.
func TestSpidersClimbOnWithoutAWay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.soil(20)
		b.blocks.Fill(3, 64, -20, 3, 66, 20, "stone")
		for name, over := range map[string]bool{"spider": true, "cave_spider": true, "zombie": false} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.kind = m.kind.like(m.kind.voice)
			m.kind.goals, m.kind.hunts = nil, nil
			b.pass(3)
			equal(t, name+" has a way", b.Send(e, geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, 1, 0), true)
			b.pass(120)
			equal(t, name+" is on the other side", e.Body.Pos.X > 4, over)
			b.exit(e, entity.Discarded)
		}
	})
}
