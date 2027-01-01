package building

import (
	"math/bits"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func monumentOf(tb testing.TB, p *Planner, seed int64, facing geom.Face) *monumentPiece {
	tb.Helper()
	h, err := drawMonument(p.Book)
	if err != nil {
		tb.Fatal(err)
	}
	return &monumentPiece{Box{-29, 39, -29, 28, 61, 28}, facing, h, h.plan(random.NewLegacy(seed))}
}

// Whatever is closed, each cell can be reached, and nobody closes more than two sides of his own or has sides that others see otherwise.
func TestMonumentMaze(t *testing.T) {
	p := drawnPlanner(t)
	for seed := range int64(200) {
		m := monumentOf(t, p, seed, geom.South).plan
		seen, walk := uint64(1)<<entranceCell, []int8{entranceCell}
		for len(walk) > 0 {
			c := walk[0]
			walk = walk[1:]
			for side, n := range cellBeside[c] {
				if m.maze.open[c]>>side&1 == 0 {
					continue
				}
				if n < 0 || m.maze.open[n]>>(side^1)&1 == 0 {
					t.Fatalf("seed %d: the side %d of the cell %d is open from here only", seed, side, c)
				}
				if seen>>n&1 == 0 {
					seen |= 1 << n
					walk = append(walk, n)
				}
			}
		}
		if seen != 1<<monumentCells-1 {
			t.Errorf("seed %d: only %d cells can be reached", seed, bits.OnesCount64(seen))
		}
	}
}

// Every cell has one room, and the cells of a room lie together as its kind says.
func TestMonumentRooms(t *testing.T) {
	p := drawnPlanner(t)
	var kinds [monumentRooms]int
	for seed := range int64(300) {
		m := monumentOf(t, p, seed, geom.South)
		taken := uint64(0)
		for i, r := range m.plan.list[:m.plan.rooms] {
			kinds[r.kind]++
			n := len(m.house.rooms[r.kind].cells)
			for _, c := range r.cells[:n] {
				if taken>>c&1 != 0 {
					t.Fatalf("seed %d: the cell %d has two rooms", seed, c)
				}
				taken |= 1 << c
			}
			first, last := cellPlaces[r.cells[0]], cellPlaces[r.cells[n-1]]
			size := [3]int8{last.x - first.x + 1, last.level - first.level + 1, last.z - first.z + 1}
			want := map[uint8][3]int8{goldRoom: {2, 2, 2}, tallWideRoom: {2, 2, 1}, tallDeepRoom: {1, 2, 2}, deepRoom: {1, 1, 2}, wideRoom: {2, 1, 1}, tallRoom: {1, 2, 1}}[r.kind]
			if n == 1 {
				want = [3]int8{1, 1, 1}
			}
			if size != want {
				t.Errorf("seed %d: room %d of the kind %s is %v cells large, want %v", seed, i, monumentRoomNames[r.kind], size, want)
			}
			if r.kind == spongeRoom && m.plan.maze.open[r.cells[0]] != 1<<sideDown {
				t.Errorf("seed %d: a room with sponges is open at %06b", seed, m.plan.maze.open[r.cells[0]])
			}
		}
		if taken != 1<<monumentCells-1 {
			t.Errorf("seed %d: %d cells have a room", seed, bits.OnesCount64(taken))
		}
	}
	for k, n := range kinds {
		if n == 0 {
			t.Errorf("no room of the kind %s in 300 monuments", monumentRoomNames[k])
		}
	}
}

// Nothing of the drawing may be left open, and the gold is where the numbers put it.
func TestMonumentMarks(t *testing.T) {
	p := drawnPlanner(t)
	for seed := range int64(100) {
		m := monumentOf(t, p, seed, geom.South)
		gold := 0
		for y := range int32(monumentTall) {
			for z := range int32(monumentWide) {
				for x := range int32(monumentWide) {
					switch m.mark(x, y, z) {
					case markOther, markSponge:
						t.Fatalf("seed %d: nothing says what is at %d %d %d", seed, x, y, z)
					case markGold:
						gold++
						if at := 16 + 8*int32(m.plan.gold); x != at && x != at+1 || y != 4 && y != 5 || z != 45 && z != 46 {
							t.Errorf("seed %d: gold at %d %d %d", seed, x, y, z)
						}
					}
				}
			}
		}
		if gold != 8 {
			t.Errorf("seed %d: %d blocks of gold", seed, gold)
		}
	}
}

// seaArea returns nine chunks of stone up to below a height, with something over it up to 62.
func seaArea(tb testing.TB, f *feature.Facts, ground int32, over string) *feature.Area {
	tb.Helper()
	a := flatArea(f, ground)
	s, err := f.Parse("minecraft:" + over)
	if err != nil {
		tb.Fatal(err)
	}
	for x := int32(-16); x < 32; x++ {
		for z := int32(-16); z < 32; z++ {
			for y := ground; y < 63; y++ {
				a.Set(x, y, z, s)
			}
		}
	}
	return a
}

func (p *monumentPiece) placeMiddle(pl *Planner, a *feature.Area, seed int64) {
	w := random.NewWorldGen(random.NewXoroshiro(seed))
	p.place(&job{p: pl, a: a, r: w, box: Box{a.X << 4, a.Bottom + 1, a.Z << 4, a.X<<4 + 15, a.Top - 1, a.Z<<4 + 15}})
}

// The chunk in the middle has the same blocks whatever lies there at first, but ice stays where the house wants nothing but water. What becomes water wants to flow.
func TestMonumentTakesTheGround(t *testing.T) {
	f, p := realFacts(t), drawnPlanner(t)
	at := func(a *feature.Area, x, y, z int32) uint16 { return a.Get(x, y, z) }
	state := func(name string) uint16 {
		s, err := f.Parse("minecraft:" + name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	water, ice, air := state("water"), state("packed_ice"), state("air")
	for way := geom.North; way <= geom.East; way++ {
		m := monumentOf(t, p, int64(way), way)
		sea, rock, cold, dry := seaArea(t, f, 30, "water"), seaArea(t, f, 30, "stone"), seaArea(t, f, 30, "packed_ice"), seaArea(t, f, 30, "air")
		for _, a := range []*feature.Area{sea, rock, cold, dry} {
			m.placeMiddle(p, a, 9)
		}
		solid, left := 0, 0
		for y := int32(39); y < 63; y++ {
			for x := int32(0); x < 16; x++ {
				for z := int32(0); z < 16; z++ {
					want := at(sea, x, y, z)
					if at(rock, x, y, z) != want || at(dry, x, y, z) != want {
						t.Fatalf("way %d, %d %d %d: %d in water, %d in rock, %d in air", way, x, y, z, want, at(rock, x, y, z), at(dry, x, y, z))
					}
					switch got := at(cold, x, y, z); {
					case want != water && got == want:
						solid++
					case got == ice:
						left++
					case want != water || got != water:
						t.Fatalf("way %d, %d %d %d: %d in ice, want %d", way, x, y, z, got, want)
					}
				}
			}
		}
		if solid == 0 || left == 0 {
			t.Errorf("way %d: %d solid blocks and %d of ice", way, solid, left)
		}
		for name, a := range map[string]*feature.Area{"rock": rock, "air": dry} {
			ticks := map[[3]int32]bool{}
			for _, k := range a.Chunks[4].Ticks {
				if !k.Fluid || k.Delay != 0 {
					t.Fatal("something else than water is looked at again")
				}
				ticks[[3]int32{k.X, k.Y, k.Z}] = true
			}
			if want := 16 * 16 * (63 - 39); len(ticks) != want {
				t.Errorf("way %d: %d places in %s want to flow, want %d", way, len(ticks), name, want)
			}
		}
		if at(rock, 0, 38, 0) == water || at(sea, 0, 64, 0) != air {
			t.Error("the monument reaches too far")
		}
	}
}

func BenchmarkMonumentPlan(b *testing.B) {
	m := monumentOf(b, drawnPlanner(b), 1, geom.South)
	r := random.NewLegacy(1)
	b.ReportAllocs()
	for b.Loop() {
		m.house.plan(r)
	}
}

func BenchmarkMonumentChunk(b *testing.B) {
	f, p := realFacts(b), drawnPlanner(b)
	m, a := monumentOf(b, p, 1, geom.South), seaArea(b, f, 30, "water")
	w := random.NewWorldGen(random.NewXoroshiro(1))
	j := &job{p: p, a: a, r: w, box: Box{a.X << 4, a.Bottom + 1, a.Z << 4, a.X<<4 + 15, a.Top - 1, a.Z<<4 + 15}}
	b.ReportAllocs()
	for b.Loop() {
		m.place(j)
		a.Chunks[4].Ticks, a.Chunks[4].Beings = a.Chunks[4].Ticks[:0], a.Chunks[4].Beings[:0]
	}
}
