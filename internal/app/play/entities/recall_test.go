package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// remembered is a memory of a place as the official server saves it.
func remembered(at Spot) *nbt.Compound {
	return nbt.NewCompound().Put("value", nbt.NewCompound().Put("dimension", string(at.Dim)).Put("pos", []int32{at.Pos.X, at.Pos.Y, at.Pos.Z}))
}

// villagerWith loads a villager with memories.
func (b *lab) villagerWith(x, z float64, memories *nbt.Compound) (*entity.Entity, *Villager) {
	b.t.Helper()
	e := b.load(b.t.(*testing.T), "villager", geom.Vec3{X: x, Y: 64, Z: z}, "Brain", nbt.NewCompound().Put("memories", memories))
	return e, villagerOf(e)
}

// taken returns how many have a ticket for a place.
func (b *lab) taken(at geom.BlockPos) uint8 {
	b.t.Helper()
	b.followPlaces()
	p, ok := b.Places(b.level).At(at)
	if !ok {
		b.t.Fatalf("no place at %v", at)
	}
	return p.Taken
}

func TestVillagersRemember(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		other := Spot{"test:gone", geom.BlockPos{X: -5, Y: 6, Z: 7}}
		memories := nbt.NewCompound().
			Put("minecraft:home", remembered(b.here(20, 64, 0))).Put("minecraft:meeting_point", remembered(b.here(0, 64, 0))).
			Put("minecraft:job_site", remembered(b.here(3, 64, 0))).Put("minecraft:potential_job_site", remembered(other)).
			Put("minecraft:last_slept", nbt.NewCompound().Put("value", int64(1<<40))).Put("minecraft:last_woken", nbt.NewCompound().Put("value", int64(7))).
			Put("minecraft:golem_detected_recently", nbt.NewCompound().PutBool("value", true).Put("ttl", int64(431))).
			Put("test:unknown", nbt.NewCompound().Put("value", int32(3)).Put("ttl", int64(9)))
		if b.data.Version.Data <= toldOfWork {
			memories.Put("minecraft:last_worked_at_poi", nbt.NewCompound().Put("value", int64(12)))
		}
		e, x := b.villagerWith(0.5, 2.5, memories.Clone())
		equal(t, "places", [...]Spot{x.Mind.Home, x.Mind.Bell, x.Mind.Site, x.Mind.Hope}, [...]Spot{b.here(20, 64, 0), b.here(0, 64, 0), b.here(3, 64, 0), other})
		equal(t, "times", [...]int64{x.Mind.Slept, x.Mind.Woke, int64(x.Mind.Golem)}, [...]int64{1 << 40, 7, 431})
		if got := first(first(b.Save(e).Compound("Brain")).Compound("memories")); !nbt.Equal(got, memories) {
			t.Errorf("saved %s\nnot %s", nbt.Format(got), nbt.Format(memories))
		}

		x.Mind = recall{Worked: 5}
		got, want := first(first(b.Save(e).Compound("Brain")).Compound("memories")), nbt.NewCompound().Put("test:unknown", first(memories.Compound("test:unknown")))
		if b.data.Version.Data <= toldOfWork {
			want.Put("minecraft:last_worked_at_poi", nbt.NewCompound().Put("value", int64(5)))
		}
		if !nbt.Equal(got, want) {
			t.Errorf("one that has forgotten everything is saved as %s", nbt.Format(got))
		}
	})
}

// TestTicketsOfVillagers ends the life of a villager in every way and looks whether others may have its places.
func TestTicketsOfVillagers(t *testing.T) {
	bed, bell, site, hope := geom.BlockPos{X: 20, Y: 64}, geom.BlockPos{Y: 64}, geom.BlockPos{X: 3, Y: 64}, geom.BlockPos{X: 5, Y: 64}
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		home := b.level
		b.landOf("minecraft:the_nether", 1, 2)
		nether := b.level
		b.level = home
		b.villageBed(bed.X, bed.Y, bed.Z)
		b.villageBed(24, 64, 0)
		b.place(site.X, site.Y, site.Z, site.X, site.Y, site.Z, "loom")
		b.place(hope.X, hope.Y, hope.Z, hope.X, hope.Y, hope.Z, "composter")
		b.followPlaces()
		tickets := func() [4]uint8 { return [...]uint8{b.taken(bed), b.taken(bell), b.taken(site), b.taken(hope)} }
		settled := func() (*entity.Entity, *Mob, *Villager) {
			e, m, x := b.villager(0.5, 2.5)
			for c, at := range [...]geom.BlockPos{bed, bell, site, hope} {
				equal(t, claimNames[c]+" is taken", b.takes(e, x, claim(c), at), true)
			}
			return e, m, x
		}
		all, none := [4]uint8{1, 1, 1, 1}, [4]uint8{}
		for what, c := range map[string]struct {
			leave func(e *entity.Entity, m *Mob, x *Villager)
			want  [4]uint8
		}{
			"nothing happens": {func(*entity.Entity, *Mob, *Villager) { b.pass(2 * claimEvery) }, all},
			"it dies":         {func(e *entity.Entity, _ *Mob, _ *Villager) { b.Kill(e) }, none},
			"it is discarded": {func(e *entity.Entity, _ *Mob, _ *Villager) { b.exit(e, entity.Discarded) }, none},
			"it is unloaded":  {func(e *entity.Entity, _ *Mob, _ *Villager) { b.exit(e, entity.Unloaded) }, all},
			"it turns into a witch": {func(e *entity.Entity, m *Mob, _ *Villager) {
				equal(t, "turns", b.turnInto(e, m, b.Types.ID("minecraft:witch"), StruckByLightning) != nil, true)
			}, none},
			"it turns into a zombie": {func(e *entity.Entity, m *Mob, _ *Villager) {
				to := b.turnInto(e, m, b.Types.ID("minecraft:zombie_villager"), Turned)
				equal(t, "memories of the dead", first(first(b.Save(to).Compound("Brain")).Compound("memories")).Len(), 0)
			}, none},
			"it goes to another dimension": {func(e *entity.Entity, _ *Mob, _ *Villager) {
				if to := b.Move(e, Place{Level: nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}); ClaimsOf(to)[homeClaim] != b.here(bed.X, bed.Y, bed.Z) {
					t.Error("it forgets its bed on the way")
				}
			}, all},
			"it dies there": {func(e *entity.Entity, _ *Mob, _ *Villager) {
				b.Kill(b.Move(e, Place{Level: nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}))
			}, none},
			"it finds other places": {func(e *entity.Entity, _ *Mob, x *Villager) {
				b.takes(e, x, homeClaim, geom.BlockPos{X: 24, Y: 64})
				equal(t, "another bed", b.taken(geom.BlockPos{X: 24, Y: 64}), 1)
				equal(t, "the bell again", b.takes(e, x, bellClaim, bell), true)
				equal(t, "a bell to sleep in", b.takes(e, x, homeClaim, bell), false)
				b.drops(x, siteClaim)
				equal(t, "begins to work where it wants to", b.takes(e, x, siteClaim, hope) && x.Mind.Hope == Spot{}, true)
			}, [4]uint8{0, 1, 0, 1}},
			"a command changes its memories": {func(e *entity.Entity, _ *Mob, _ *Villager) {
				memories := nbt.NewCompound().Put("minecraft:home", remembered(b.here(24, 64, 0))).Put("minecraft:meeting_point", remembered(b.here(0, 64, 0)))
				if err := b.Rewrite(e, b.Save(e).Put("Brain", nbt.NewCompound().Put("memories", memories))); err != nil {
					t.Fatal(err)
				}
				equal(t, "another bed", b.taken(geom.BlockPos{X: 24, Y: 64}), 1)
			}, [4]uint8{0, 1, 0, 0}},
			"a command changes something else": {func(e *entity.Entity, _ *Mob, _ *Villager) {
				if err := b.Rewrite(e, b.Save(e).Put("Glowing", int8(1))); err != nil {
					t.Fatal(err)
				}
			}, all},
		} {
			e, m, x := settled()
			c.leave(e, m, x)
			equal(t, "tickets when "+what, tickets(), c.want)

			for _, l := range []*entity.Entity{e, nether.Ents.ByUUID(e.UUID)} {
				if alive(l) {
					b.exit(l, entity.Discarded)
				}
			}
			for _, name := range []string{"witch", "zombie_villager"} {
				for _, o := range b.of(name) {
					b.exit(o, entity.Discarded)
				}
			}
			for c, at := range [...]geom.BlockPos{bed, bell, site, hope} {
				if b.taken(at) > 0 { // of the one that was unloaded
					b.Places(b.level).Release(at, b.claimed[c])
				}
			}
			equal(t, "tickets in the end", tickets(), none)
		}
	})
}

// TestSharedPlacesByCommand gives a villager a bed that somebody else has.
func TestSharedPlacesByCommand(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(6, 64, 4)
		e, _, x := b.villager(0.5, 2.5)
		b.followPlaces()
		equal(t, "a bed", b.takes(e, x, homeClaim, geom.BlockPos{X: 6, Y: 64, Z: 4}), true)
		o, _, _ := b.villager(2.5, 2.5)
		memories := nbt.NewCompound().Put("minecraft:home", remembered(b.here(6, 64, 4)))
		if err := b.Rewrite(o, b.Save(o).Put("Brain", nbt.NewCompound().Put("memories", memories))); err != nil {
			t.Fatal(err)
		}
		equal(t, "homes", [...]Spot{ClaimsOf(e)[homeClaim], ClaimsOf(o)[homeClaim]}, [...]Spot{b.here(6, 64, 4), b.here(6, 64, 4)})
		equal(t, "tickets", b.taken(geom.BlockPos{X: 6, Y: 64, Z: 4}), 1)
	})
}

// TestPlacesOfSummonedVillagers has one who remembers a bell from the beginning and has no will of its own to go there.
func TestPlacesOfSummonedVillagers(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:villager").PutBool("NoAI", true).Put("Pos", doubles(geom.Vec3{X: 2.5, Y: 64, Z: 2.5})).
			Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound().Put("minecraft:meeting_point", remembered(b.here(0, 64, 0))))))
		if err != nil {
			t.Fatal(err)
		}
		ok, err := b.Introduce(e, b.level, Summoned)
		equal(t, "it is there", ok && err == nil, true)
		equal(t, "tickets", b.taken(geom.BlockPos{Y: 64}), 1)
		equal(t, "a village", b.Places(b.level).Village(geom.BlockPos{X: 2, Y: 64, Z: 2}, 1), true)
		b.Kill(e)
		equal(t, "tickets of nobody", b.taken(geom.BlockPos{Y: 64}), 0)
	})
}

// forgets makes a level forget which villagers have confirmed their places, as after a start.
func (b *lab) forgets() {
	for _, r := range b.byName {
		clear(r.met)
	}
}

// reload saves the middle chunk, takes it out of the level and brings it back, with some of its villagers. If it is changed meanwhile, the
// server starts anew.
func (b *lab) reload(change func(c *world.Column), keep func(i int) bool) {
	b.t.Helper()
	c := b.level.Blocks.Column(geom.ChunkPos{})
	saved := b.SaveChunk(b.level, c.Pos)
	b.UnloadChunk(b.level, c.Pos)
	if change != nil {
		change(c)
		b.forgets()
	}
	b.LandArrives(b.level, c)
	b.enters(saved, keep)
}

// enters brings saved villagers back.
func (b *lab) enters(saved []*nbt.Compound, keep func(i int) bool) {
	b.t.Helper()
	for i, s := range saved {
		if !keep(i) {
			continue
		}
		e, err := b.Load(s)
		if err == nil {
			err = b.Enter(e, b.level)
		}
		if err != nil {
			b.t.Fatal(err)
		}
	}
}

func TestTicketsAreSaved(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(6, 64, 4)
		e, _, x := b.villager(0.5, 2.5)
		b.followPlaces()
		bed := geom.BlockPos{X: 6, Y: 64, Z: 4}
		b.takes(e, x, homeClaim, bed)
		for range 2 {
			b.reload(nil, func(int) bool { return true })
			equal(t, "with its owner", b.taken(bed), 1)
		}
		b.reload(nil, func(int) bool { return false })
		equal(t, "without its owner", b.taken(bed), 1)
	})
}

// TestVillagersOfOldWorlds has files from before tickets were kept: what is remembered counts, and nothing else.
func TestVillagersOfOldWorlds(t *testing.T) {
	bed, other := geom.BlockPos{X: 6, Y: 64, Z: 4}, geom.BlockPos{X: 9, Y: 64, Z: 4}
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(bed.X, bed.Y, bed.Z)
		b.villageBed(other.X, other.Y, other.Z)
		e, _, x := b.villager(0.5, 2.5)
		o, _, y := b.villager(2.5, 2.5)
		b.followPlaces()
		b.takes(e, x, homeClaim, bed)
		b.takes(o, y, homeClaim, other)
		lies := func(c *world.Column) { // others have changed the world since the tickets were written
			taken, _ := c.Extra.Compound(world.InterestKey)
			c.Extra.Put(world.InterestKey, taken.PutBool("Exact", false))
		}
		b.reload(lies, func(i int) bool { return i == 0 })
		equal(t, "tickets", [...]uint8{b.taken(bed) + b.taken(other)}, [...]uint8{1})
		left := b.of("villager")[0]
		equal(t, "the one who remembers has it", b.taken(ClaimsOf(left)[homeClaim].Pos), 1)

		b.reload(func(c *world.Column) { c.Extra.Delete(world.InterestKey) }, func(int) bool { return true })
		if len(b.of("villager")) != 1 {
			t.Fatalf("%d villagers", len(b.of("villager")))
		}
		equal(t, "tickets without any file", b.taken(ClaimsOf(b.of("villager")[0])[homeClaim].Pos), 1)
	})
}

// TestBedsStayTakenBesideDoubts has an old file with the ticket of somebody who is dead, which nobody ever confirms.
func TestBedsStayTakenBesideDoubts(t *testing.T) {
	bed, lost := geom.BlockPos{X: 6, Y: 64, Z: 4}, geom.BlockPos{X: 9, Y: 64, Z: 4}
	all := func(int) bool { return true }
	for name, x := range map[string]float64{"its owner beside it": 0.5, "its owner in another chunk": -20.5} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.feeling = nil
				b.villageBed(bed.X, bed.Y, bed.Z)
				b.villageBed(lost.X, lost.Y, lost.Z)
				e, m, v := b.villager(x, 2.5)
				m.Still = true
				b.followPlaces()
				b.takes(e, v, homeClaim, bed)
				b.Places(b.level).Take(lost, b.claimed[homeClaim])

				var others []*nbt.Compound
				away := blockAt(e.Body.Pos).Chunk()
				if away != (geom.ChunkPos{}) {
					others = b.SaveChunk(b.level, away)
					b.UnloadChunk(b.level, away)
				}
				b.reload(func(c *world.Column) {
					taken, _ := c.Extra.Compound(world.InterestKey)
					c.Extra.Put(world.InterestKey, taken.PutBool("Exact", false))
				}, all)
				b.enters(others, all)
				check := func(when string) {
					t.Helper()
					equal(t, "tickets of the bed "+when, b.taken(bed), 1)
					equal(t, "of that of nobody "+when, b.taken(lost), 0)
				}
				check("after the start")
				for range 2 {
					b.reload(nil, all)
					check("when the chunk was away")
				}

				c := b.level.Blocks.Column(geom.ChunkPos{})
				here := b.SaveChunk(b.level, c.Pos)
				b.UnloadChunk(b.level, c.Pos)
				if away != c.Pos {
					others = b.SaveChunk(b.level, away)
					b.UnloadChunk(b.level, away)
				}
				b.RemoveLevel(b.level)
				b.AddLevel(b.level)
				b.LandArrives(b.level, c)
				b.enters(here, all)
				if away != c.Pos {
					b.enters(others, all)
				}
				check("when the level was away")
				o, _, w := b.villager(2.5, 2.5)
				equal(t, "somebody else gets the bed", b.takes(o, w, homeClaim, bed), false)
				equal(t, "and the free one", b.takes(o, w, homeClaim, lost), true)
			})
		})
	}
}

// TestVillagersCountOnce has one who comes and goes while the chunk of its bell stays, of which no file says who has it.
func TestVillagersCountOnce(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		bell, away := geom.BlockPos{Y: 64}, geom.ChunkPos{X: -2}
		e, m, x := b.villager(-20.5, 2.5)
		m.Still, x.Mind.Bell = true, b.here(0, 64, 0)
		saved := b.SaveChunk(b.level, away)
		b.UnloadChunk(b.level, away)
		b.forgets()
		for range 3 {
			b.enters(saved, func(int) bool { return true })
			equal(t, "tickets", b.taken(bell), 1)
			saved = b.SaveChunk(b.level, away)
			b.UnloadChunk(b.level, away)
		}
		b.enters(saved, func(int) bool { return true })
		b.Kill(b.level.Ents.ByUUID(e.UUID))
		equal(t, "tickets of nobody", b.taken(bell), 0)
		equal(t, "villagers it knows", len(b.roomOf(e).met), 0)
	})
}

// TestPlacesFarAway frees a bed in a chunk that nobody has loaded.
func TestPlacesFarAway(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		var held []geom.ChunkPos
		let := 0
		b.env.Hold = func(_ *tick.Level, at geom.ChunkPos, radius, active int) func() {
			equal(t, "chunks", [2]int{radius, active}, [2]int{0, -1})
			held = append(held, at)
			return func() { let++ }
		}
		ticks := func() {
			for range 3 {
				b.clock += owedEvery - b.clock%owedEvery
				b.tickOwed(nil)
			}
		}
		b.villageBed(6, 64, 4)
		e, m, x := b.villager(-20.5, 2.5)
		m.Still = true
		b.followPlaces()
		bed := geom.BlockPos{X: 6, Y: 64, Z: 4}
		b.takes(e, x, homeClaim, bed)
		c, w := b.level.Blocks.Column(geom.ChunkPos{}), b.level.Blocks.(*world.World)
		b.SaveChunk(b.level, c.Pos)
		b.UnloadChunk(b.level, c.Pos)
		saved := c.Extra.Clone()
		w.Remove(geom.ChunkPos{})
		ticks()
		equal(t, "loaded for nothing", len(held), 0)
		b.Kill(e)
		ticks()
		equal(t, "loaded", len(held) == 1 && held[0] == geom.ChunkPos{}, true)
		equal(t, "let go too soon", let, 0)

		c = b.level.Dim.NewColumn(geom.ChunkPos{})
		if c.Extra = saved; w.Add(c) != nil {
			t.Fatal("no room for the chunk")
		}
		b.villageBed(6, 64, 4)
		b.LandArrives(b.level, c)
		equal(t, "tickets", b.taken(bed), 0)
		ticks()
		equal(t, "loaded and let go", [2]int{len(held), let}, [2]int{1, 1})
	})
}
