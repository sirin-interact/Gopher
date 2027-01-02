package places

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const bed = "white_bed[part=head]"

func TestBedIsOnePlace(t *testing.T) {
	l := newLand(t, small(), 1)
	l.set(at(1, 64, 1), "white_bed[facing=west,part=foot]")
	l.set(at(0, 64, 1), "white_bed[facing=west,part=head]")
	l.Follow()
	same(t, "places", spots(l.Near(nil, at(1, 64, 1), 5, l.all(), false)), []geom.BlockPos{at(0, 64, 1)})
}

func TestTicketsFollowTheBlock(t *testing.T) {
	l := newLand(t, small(), 1)
	p, q := at(3, 64, 3), at(4, 64, 3)
	l.put(p, "cauldron")
	l.put(q, bed)
	jobs, home := l.kinds("minecraft:leatherworker"), l.kinds("minecraft:home")
	equal(t, "takes", l.Take(p, jobs) && l.Take(q, home), true)
	for _, name := range []string{"water_cauldron[level=1]", "water_cauldron[level=3]", "lava_cauldron", "cauldron"} {
		l.put(p, name)
		l.Follow()
		equal(t, "tickets of "+name, l.taken(p), 1)
	}
	l.put(q, "white_bed[part=head,occupied=true]")
	equal(t, "tickets of an occupied bed", l.taken(q), 1)
	l.put(p, "loom")
	equal(t, "tickets of the loom", l.taken(p), 0)
	equal(t, "takes the loom as a cauldron", l.Take(p, jobs), false)
	equal(t, "village", l.Village(p, 0), true)
	l.put(q, "stone")
	equal(t, "tickets of stone", l.taken(q), -1)
	equal(t, "village", l.Village(p, 0), false)
}

func TestFollowTwice(t *testing.T) {
	l := newLand(t, small(), 1)
	for x := range int32(8) {
		l.set(at(x, 64, 0), "loom")
		l.set(at(x, 70, 0), "bell")
	}
	l.Follow()
	shepherd := l.kinds("minecraft:shepherd")
	l.Take(at(2, 64, 0), shepherd)
	l.Take(at(5, 64, 0), shepherd)
	l.set(at(5, 64, 0), "stone")
	l.set(at(0, 65, 0), "loom")
	for range 3 {
		l.Follow()
		equal(t, "looms", l.Count(at(0, 64, 0), 20, shepherd, false), 8)
		equal(t, "taken", l.Count(at(0, 64, 0), 20, l.all(), true), 1)
	}
	l.world.ClearChanges()
	l.Follow()
	equal(t, "looms after publishing", l.Count(at(0, 64, 0), 20, shepherd, false), 8)
	equal(t, "taken after publishing", l.taken(at(2, 64, 0)), 1)
}

func TestCornersOfSections(t *testing.T) {
	l := newLand(t, small(), 1)
	corners := []geom.BlockPos{at(0, 64, 0), at(15, 79, 15), at(0, 80, 0), at(15, 95, 15), at(0, bottom, 0), at(15, bottom+24*16-1, 15)}
	for _, p := range corners {
		l.put(p, "composter")
		equal(t, "takes", l.Take(p, l.all()), true)
	}
	for _, p := range corners {
		l.put(p, "composter[level=3]")
		equal(t, "tickets", l.taken(p), 1)
	}
	equal(t, "places", l.Count(at(0, 64, 0), 400, l.all(), false), len(corners))
	l.put(corners[1], "stone")
	equal(t, "tickets of stone", l.taken(corners[1]), -1)
	equal(t, "taken", l.Count(at(0, 64, 0), 400, l.all(), true), len(corners)-1)
}

func TestPistonMovesWork(t *testing.T) {
	l := newLand(t, small(), 1)
	p, q := at(-1, 64, 0), at(0, 64, 0) // in two chunks
	l.put(p, "smithing_table")
	tools := l.kinds("minecraft:toolsmith")
	l.Take(p, tools)
	l.set(p, "air")
	l.set(q, "moving_piston")
	l.Follow()
	equal(t, "places on the way", l.Count(q, 9, l.all(), false), 0)
	l.put(q, "smithing_table")
	equal(t, "tickets where it was", l.taken(p), -1)
	equal(t, "tickets where it is", l.taken(q), 0)
	equal(t, "takes it again", l.Take(q, tools), true)
}

func TestTake(t *testing.T) {
	l := newLand(t, small(), 1)
	p, q, hive := at(3, 64, 3), at(3, 65, 3), at(3, 66, 3)
	l.put(p, bed)
	l.put(q, "bell")
	l.put(hive, "beehive")
	c := l.world.Column(p.Chunk())
	home, bell := l.kinds("minecraft:home"), l.kinds("minecraft:meeting")
	equal(t, "takes a bed as a bell", l.Take(p, bell), false)
	c.Dirty = false
	equal(t, "takes the bed", l.Take(p, home), true)
	equal(t, "has to be saved", c.Dirty, true)
	c.Dirty = false
	equal(t, "takes a full bed", l.Take(p, home), false)
	equal(t, "takes a hive", l.Take(hive, l.all()), false)
	equal(t, "takes air", l.Take(at(9, 64, 9), l.all()), false)
	equal(t, "takes what is not loaded", l.Take(at(99, 64, 99), l.all()), false)
	equal(t, "has to be saved", c.Dirty, false)
	for range 32 {
		equal(t, "takes the bell", l.Take(q, bell), true)
	}
	equal(t, "takes the bell as the 33rd", l.Take(q, bell), false)
	l.Release(p, bell)
	equal(t, "tickets of the bed", l.taken(p), 1)
	l.Release(p, home)
	l.Release(p, home)
	equal(t, "tickets of the bed", l.taken(p), 0)
	equal(t, "takes the bed", l.Take(p, home), true)

	// Nobody has followed these yet.
	l.set(p, "stone")
	l.set(q, bed)
	l.set(hive, "bell")
	equal(t, "takes a bed that is gone", l.Take(p, home), false)
	equal(t, "takes the bell that is gone", l.Take(q, bell), false)
	equal(t, "takes the bed in its place", l.Take(q, home), true)
	equal(t, "takes the bell in place of the hive", l.Take(hive, bell), true)
	l.Follow()
	equal(t, "tickets", [3]int{l.taken(p), l.taken(q), l.taken(hive)}, [3]int{-1, 1, 1})
}

func TestNear(t *testing.T) {
	l := newLand(t, small(), 4)
	from := at(-2, 64, 5)
	far, farther := at(46, 64, 5), at(-51, 64, 5)
	l.put(far, "bell")
	l.put(farther, "bell")
	l.put(at(-2, 16, 5), "bell")
	l.put(at(-2, 113, 5), "bell")
	bell := l.kinds("minecraft:meeting")
	same(t, "48 blocks", spots(l.Near(nil, from, 48, bell, true)), []geom.BlockPos{at(-2, 16, 5), far})
	same(t, "49 blocks", spots(l.Near(nil, from, 49, bell, true)), []geom.BlockPos{at(-2, 16, 5), far, farther, at(-2, 113, 5)})
	equal(t, "48 blocks", l.Count(from, 48, bell, false), 2)

	around := []geom.BlockPos{at(-2, 61, 5), at(-2, 64, 2), at(-5, 64, 5), at(1, 64, 5), at(-2, 64, 8), at(-2, 67, 5)}
	for _, i := range []int{4, 1, 5, 0, 3, 2} {
		l.set(around[i], bed)
	}
	l.set(at(-1, 64, 5), "loom")
	l.Follow()
	home := l.kinds("minecraft:home")
	same(t, "equally far", spots(l.Near(nil, from, 48, home, true)), around)
	l.Take(around[2], home)
	same(t, "free", spots(l.Near(nil, from, 48, home, true)), slices.Delete(slices.Clone(around), 2, 3))
	same(t, "all", spots(l.Near(nil, from, 48, home, false)), around)
	equal(t, "taken", l.Count(from, 48, home, true), 1)
	kept := []Place{{At: at(9, 9, 9)}}
	l.put(at(-49, 64, 5), "loom") // at the borders of their chunks
	l.put(at(48, 64, 5), "loom")
	loom := l.kinds("minecraft:shepherd")
	same(t, "at the end of a chunk", spots(l.Near(nil, from, 47, loom, true)), []geom.BlockPos{at(-1, 64, 5), at(-49, 64, 5)})
	same(t, "at the start of a chunk", spots(l.Near(nil, from, 50, loom, true)), []geom.BlockPos{at(-1, 64, 5), at(-49, 64, 5), at(48, 64, 5)})
	same(t, "appended", spots(l.Near(kept, from, 2, l.all(), true)), []geom.BlockPos{at(9, 9, 9), at(-1, 64, 5)})
}

func TestMiddle(t *testing.T) {
	l := newLand(t, small(), 4)
	if _, ok := l.Middle(at(0, 64, 0), 64); ok {
		t.Error("nothing has a middle")
	}
	for _, p := range []geom.BlockPos{at(-5, 64, -5), at(-2, 67, 0), at(20, 64, 0)} {
		l.put(p, bed)
	}
	l.Take(at(-5, 64, -5), l.all())
	l.Take(at(-2, 67, 0), l.all())
	p, ok := l.Middle(at(0, 64, 0), 64)
	equal(t, "middle", p, at(-4, 65, -3))
	equal(t, "has one", ok, true)
}

func TestVillage(t *testing.T) {
	for _, crowded := range []bool{false, true} { // many villages make it look in another way
		l := newLand(t, small(), 5)
		p := at(-1, 64, 15) // the last block of its section to three sides
		l.put(p, bed)
		l.set(at(0, 64, 15), "beehive")
		equal(t, "village around a free bed", l.Village(p, 3), false)
		equal(t, "takes", l.Take(p, l.all()), true)
		if crowded {
			for x := int32(-5); x < -1; x++ {
				for y := int32(12); y < 20; y++ {
					for z := int32(-5); z < 5; z++ {
						far := at(x<<4, y<<4, z<<4)
						l.set(far, "loom")
						l.Take(far, l.all())
					}
				}
			}
		}
		for _, c := range []struct {
			at   geom.BlockPos
			want int32
		}{
			{p, 0}, {at(-16, 79, 0), 0}, {at(0, 64, 15), 1}, {at(15, 64, 15), 1}, {at(16, 64, 15), 2}, {at(47, 64, 0), 3}, {at(48, 64, 0), 4},
			{at(-1, 63, 15), 1}, {at(-1, 47, 15), 2}, {at(-1, 31, 15), 3}, {at(-1, 15, 15), 4}, {at(-1, 80, 16), 1}, {at(-1, 64, 63), 3}, {at(-1, 64, 64), 4},
			{at(-1, 64, -1), 1}, {at(-1, 64, -33), 3},
			{at(20, 40, 60), 3}, {at(1000, 64, 0), 7},
		} {
			equal(t, "steps", l.Steps(c.at, 6), c.want)
			for reach := range int32(4) {
				equal(t, "village", l.Village(c.at, reach), c.want <= reach)
			}
		}
		l.Release(p, l.all())
		equal(t, "village around a free bed", l.Village(p, 1), false)
	}
}

func TestOwedTickets(t *testing.T) {
	l := newLand(t, small(), 2)
	p, q, r := at(20, 64, 3), at(20, 65, 3), at(-20, 64, 3)
	l.put(p, bed)
	l.put(q, "bell")
	l.put(r, bed)
	home, bell := l.kinds("minecraft:home"), l.kinds("minecraft:meeting")
	for _, x := range []geom.BlockPos{p, q, q, q, r} {
		equal(t, "takes", l.Take(x, l.all()), true)
	}
	back, other := l.away(p.Chunk()), l.away(r.Chunk())
	equal(t, "village without its chunk", l.Village(p, 1), false)
	equal(t, "owed", len(l.Owed()), 0)
	l.Release(q, bell)
	l.Release(q, bell)
	l.Release(p, bell) // it is a bed
	l.Confirm(r, home)
	if owed := l.Owed(); !slices.Equal(owed, []geom.ChunkPos{p.Chunk()}) {
		t.Errorf("owed: %v", owed)
	}
	l.Release(r, home)
	if owed := l.Owed(); !slices.Equal(owed, []geom.ChunkPos{r.Chunk(), p.Chunk()}) {
		t.Errorf("owed: %v", owed)
	}
	c := back()
	equal(t, "has to be saved", c.Dirty, true)
	other()
	equal(t, "owed", len(l.Owed()), 0)
	equal(t, "tickets", [3]int{l.taken(p), l.taken(q), l.taken(r)}, [3]int{1, 1, 0})
	back = l.away(p.Chunk())
	equal(t, "to be saved again", back().Dirty, false)
	equal(t, "tickets", l.taken(q), 1)
}

func record(p geom.BlockPos, kind string, free int32) *nbt.Compound {
	return nbt.NewCompound().Put(keyPos, []int32{p.X, p.Y, p.Z}).Put(keyType, kind).Put(keyFree, free)
}

// arrives loads the chunk at the middle with a bed, a bell and records.
func arrives(t *testing.T, sure bool, records ...any) (*land, *world.Column) {
	l := newLand(t, small(), 1)
	l.set(at(1, 64, 1), bed)
	l.set(at(1, 65, 1), "bell")
	l.Follow()
	l.world.ClearChanges()
	l.world.Column(geom.ChunkPos{}).Extra = nbt.NewCompound()
	back := l.away(geom.ChunkPos{})
	c := l.world.Column(geom.ChunkPos{})
	if c != nil {
		t.Fatal("the chunk is still there")
	}
	c = back()
	c.Extra = nbt.NewCompound().Put(world.InterestKey, nbt.NewCompound().PutBool(keyExact, sure).Put(keyRecords, nbt.NewList(nbt.CompoundKind, records...)))
	l.Arrive(c)
	c.Dirty = false
	return l, c
}

func TestTicketsOfFiles(t *testing.T) {
	bedAt, bellAt := at(1, 64, 1), at(1, 65, 1)
	l, c := arrives(t, true,
		record(bellAt, "minecraft:meeting", 29), record(bedAt, "minecraft:meeting", 0), record(at(2, 64, 1), "minecraft:home", 0),
		record(at(1, 64, 1<<20), "minecraft:home", 0), record(bedAt, "minecraft:unknown", 0), nbt.NewCompound(), nbt.NewCompound().Put(keyPos, "here"),
	)
	equal(t, "tickets", [2]int{l.taken(bedAt), l.taken(bellAt)}, [2]int{0, 3})
	equal(t, "the bell is confirmed", l.Confirm(bellAt, l.all()), true)
	equal(t, "to be saved", c.Dirty, false)
	equal(t, "the bed that nobody has is confirmed", l.Confirm(bedAt, l.all()), true)
	equal(t, "tickets", [2]int{l.taken(bedAt), l.taken(bellAt)}, [2]int{1, 3})
	equal(t, "to be saved", c.Dirty, true)
	l.Pack(c)
	want := nbt.NewCompound().PutBool(keyExact, true).Put(keyRecords, nbt.NewList(nbt.CompoundKind, record(bedAt, "minecraft:home", 0), record(bellAt, "minecraft:meeting", 29)))
	got, _ := c.Extra.Compound(world.InterestKey)
	if !nbt.Equal(got, want) {
		t.Errorf("saved %s, want %s", nbt.Format(got), nbt.Format(want))
	}

	l.set(bedAt, "air")
	l.set(bellAt, "air")
	l.Follow()
	l.Pack(c)
	got, _ = c.Extra.Compound(world.InterestKey)
	if want := nbt.NewCompound().PutBool(keyExact, true).Put(keyRecords, nbt.NewList(nbt.CompoundKind)); !nbt.Equal(got, want) {
		t.Errorf("saved %s, want %s", nbt.Format(got), nbt.Format(want))
	}

	other := l.world.Column(geom.ChunkPos{X: -1})
	l.Pack(other)
	equal(t, "a chunk without places has tickets", other.Extra.Has(world.InterestKey), false)

	l, _ = arrives(t, true, record(bellAt, "minecraft:meeting", -5), record(bedAt, "minecraft:home", 9))
	equal(t, "tickets", [2]int{l.taken(bedAt), l.taken(bellAt)}, [2]int{0, 32})
}

func TestDoubts(t *testing.T) {
	bedAt, bellAt := at(1, 64, 1), at(1, 65, 1)
	records := []any{record(bedAt, "minecraft:home", 0), record(bellAt, "minecraft:meeting", 30)}
	see := func(l *land, what string, p geom.BlockPos, taken, doubt uint8) {
		t.Helper()
		x, _ := l.At(p)
		equal(t, what, [2]uint8{x.Taken, x.Doubt}, [2]uint8{taken, doubt})
	}
	isExact := func(l *land, c *world.Column) (exact bool, records int) {
		l.Pack(c)
		saved, _ := c.Extra.Compound(world.InterestKey)
		list, _ := saved.List(keyRecords)
		exact, _ = saved.Bool(keyExact)
		return exact, list.Len()
	}

	l, c := arrives(t, false, records...)
	see(l, "bed", bedAt, 0, 1)
	see(l, "bell", bellAt, 0, 2)
	equal(t, "village of doubts", l.Village(bedAt, 1), false)
	equal(t, "free", len(l.Near(nil, bedAt, 5, l.all(), true)), 2)
	exact, n := isExact(l, c)
	equal(t, "exact with doubts", exact, false)
	equal(t, "doubts that are saved", n, 2)

	l.Confirm(bedAt, l.all())
	see(l, "bed after one", bedAt, 1, 0)
	equal(t, "has to be saved", c.Dirty, true)
	equal(t, "village", l.Village(bedAt, 1), true)
	equal(t, "a second one gets it", l.Confirm(bedAt, l.all()), false)
	see(l, "bed after two", bedAt, 1, 0)
	exact, _ = isExact(l, c)
	equal(t, "exact with doubts about the bell", exact, false)
	for i, want := range [][2]uint8{{1, 1}, {2, 0}, {3, 0}} {
		l.Confirm(bellAt, l.all())
		x, _ := l.At(bellAt)
		equal(t, "bell after "+string(rune('1'+i)), [2]uint8{x.Taken, x.Doubt}, want)
	}
	exact, n = isExact(l, c)
	equal(t, "exact without doubts", exact, true)
	equal(t, "tickets that are saved", n, 2)

	// Somebody else was faster.
	l, _ = arrives(t, false, records...)
	equal(t, "takes", l.Take(bedAt, l.all()), true)
	see(l, "bed", bedAt, 1, 1)
	l.Confirm(bedAt, l.all())
	see(l, "bed after both", bedAt, 1, 0)

	// They come before the chunk.
	l, _ = arrives(t, false, records...)
	back := l.away(geom.ChunkPos{})
	l.Confirm(bedAt, l.all())
	l.Confirm(bellAt, l.all())
	l.Release(bellAt, l.all())
	back()
	see(l, "bed", bedAt, 1, 0)
	see(l, "bell", bellAt, 0, 1)
	l.Release(bellAt, l.all())
	see(l, "bell given back in doubt", bellAt, 0, 0)
}

func TestTagsChange(t *testing.T) {
	d := small()
	l := newLand(t, d, 1)
	p, q := at(1, 64, 1), at(1, 65, 1)
	l.put(p, bed)
	l.put(q, "loom")
	home, shepherd := l.book.names.ID("minecraft:home"), l.book.names.ID("minecraft:shepherd")
	l.Take(q, l.all())
	renew := func(village, beds []registry.ID) {
		d.Renew(&registry.Fresh{Tags: map[key.Key]map[key.Key][]registry.ID{interests: {villages: village}, "minecraft:block": {restful: beds}}})
		l.book.Renew(d)
		l.Follow()
	}
	white := d.ID("minecraft:block", "minecraft:white_bed")
	renew([]registry.ID{home}, nil)
	equal(t, "free beds while the version has no tag for them", len(l.Near(nil, p, 5, 1<<home, true)), 1)
	d.Tags["minecraft:block"] = map[key.Key][]registry.ID{restful: {white}}
	renew([]registry.ID{home}, []registry.ID{white})
	equal(t, "the loom makes a village", l.Village(p, 1), false)
	equal(t, "tag", l.kinds("#minecraft:village"), l.kinds("minecraft:home"))
	equal(t, "free beds", len(l.Near(nil, p, 5, 1<<home, true)), 1)
	renew([]registry.ID{home, shepherd}, nil)
	equal(t, "the loom makes a village", l.Village(p, 1), true)
	equal(t, "free beds", len(l.Near(nil, p, 5, 1<<home, true)), 0)
	equal(t, "beds", len(l.Near(nil, p, 5, 1<<home, false)), 1)
	equal(t, "takes a bed for nobody", l.Take(p, l.all()), false)
}

// TestLikeALookAtAllBlocks compares the store with a simple one after changes by chance.
func TestLikeALookAtAllBlocks(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	l := newLand(t, small(), 2)
	names := []string{bed, "bell", "loom", "composter", "beehive", "cauldron", "water_cauldron[level=2]", "stone", "air", "air"}
	tickets := map[geom.BlockPos]int{}
	kinds := map[geom.BlockPos]registry.ID{}
	gone := map[geom.ChunkPos]func() *world.Column{}
	anywhere := func() geom.BlockPos { return at(r.Int32N(64)-32, 60+r.Int32N(10), (r.Int32N(4)-2)*16+r.Int32N(3)) }
	for step := range 6000 {
		p := anywhere()
		away := gone[p.Chunk()]
		switch n := r.IntN(100); {
		case n < 50 && away == nil:
			name := names[r.IntN(len(names))]
			l.set(p, name)
			s, _ := l.world.Get(p)
			if kind := l.book.Kind(s); kind != kinds[p] || tickets[p] == 0 {
				delete(tickets, p)
				kinds[p] = kind
			}
			l.Follow() // or a block that is back in time keeps its tickets
		case n < 80:
			_, known := kinds[p]
			want := away == nil && known && tickets[p] < int(l.book.Seats(kinds[p]))
			if l.Take(p, l.all()) != want {
				t.Fatalf("step %d: takes %v: %v", step, p, !want)
			}
			if want {
				tickets[p]++
			}
		case n < 95:
			l.Release(p, l.all())
			tickets[p] = max(tickets[p]-1, 0)
		case n < 97 && away == nil:
			gone[p.Chunk()] = l.away(p.Chunk())
		case away != nil:
			away()
			delete(gone, p.Chunk())
		case n < 98:
			l.world.ClearChanges()
		}
		if step%50 != 0 {
			continue
		}
		homes, all := map[section]int32{}, 0
		for p, kind := range kinds {
			if kind == registry.None || gone[p.Chunk()] != nil {
				continue
			}
			all++
			if got := l.taken(p); got != tickets[p] {
				t.Fatalf("step %d: %d tickets of %v, want %d", step, got, p, tickets[p])
			}
			if tickets[p] > 0 && l.village.Has(kind) {
				homes[sectionOf(p)]++
			}
		}
		equal(t, "places", l.Count(at(0, 64, 0), 60, l.all(), false), all)
		equal(t, "sections", len(l.homes), len(homes))
		for s, n := range homes {
			equal(t, "taken in a section", l.homes[s], n)
		}
	}
}

// TestChunksWithoutRecords has land for which no file says what is taken, only the villagers do.
func TestChunksWithoutRecords(t *testing.T) {
	bedAt, bellAt := at(1, 64, 1), at(1, 65, 1)
	l, c := arrives(t, true)
	c.Extra = nil
	l.Arrive(c)
	equal(t, "tickets", [2]int{l.taken(bedAt), l.taken(bellAt)}, [2]int{0, 0})
	for range 2 {
		l.Confirm(bedAt, l.all())
		l.Confirm(bellAt, l.all())
	}
	equal(t, "tickets of two", [2]int{l.taken(bedAt), l.taken(bellAt)}, [2]int{1, 2})
	l.Pack(c)
	want := nbt.NewCompound().PutBool(keyExact, true).Put(keyRecords, nbt.NewList(nbt.CompoundKind, record(bedAt, "minecraft:home", 0), record(bellAt, "minecraft:meeting", 30)))
	if got, _ := c.Extra.Compound(world.InterestKey); !nbt.Equal(got, want) {
		t.Errorf("saved %s, want %s", nbt.Format(got), nbt.Format(want))
	}
	l.Arrive(c)
	l.Confirm(bellAt, l.all())
	equal(t, "tickets of a file", l.taken(bellAt), 2)
}

// TestConfirmedTicketsStay lets a chunk with one place in doubt go and come back.
func TestConfirmedTicketsStay(t *testing.T) {
	bedAt, bellAt, lost := at(1, 64, 1), at(1, 65, 1), at(5, 64, 5)
	l, _ := arrives(t, false, record(bedAt, "minecraft:home", 0), record(bellAt, "minecraft:meeting", 29))
	l.put(lost, "composter")
	l.Take(lost, l.all())
	l.Confirm(bedAt, l.all())
	l.Confirm(bellAt, l.all())
	see := func(what string, taken, doubt [3]uint8) {
		t.Helper()
		var is, un [3]uint8
		for i, p := range []geom.BlockPos{bedAt, bellAt, lost} {
			x, _ := l.At(p)
			is[i], un[i] = x.Taken, x.Doubt
		}
		equal(t, "tickets "+what, is, taken)
		equal(t, "doubts "+what, un, doubt)
	}
	see("in the beginning", [3]uint8{1, 1, 1}, [3]uint8{0, 2, 0})
	for range 2 {
		back := l.away(geom.ChunkPos{})
		equal(t, "chunks to load", len(l.Owed()), 0)
		equal(t, "a village that is away", l.Village(bedAt, 1), false)
		back()
		see("later", [3]uint8{1, 1, 1}, [3]uint8{0, 2, 0})
	}
	back := l.away(geom.ChunkPos{})
	l.Release(bedAt, l.kinds("minecraft:home"))
	back()
	see("when an owner has died meanwhile", [3]uint8{0, 1, 1}, [3]uint8{0, 2, 0})
	l.Confirm(bellAt, l.all())
	l.Confirm(bellAt, l.all())
	l.away(geom.ChunkPos{})()
	see("without doubts", [3]uint8{0, 3, 1}, [3]uint8{})
}
