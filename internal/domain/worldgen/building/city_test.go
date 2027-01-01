package building

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// plain is land of the same height everywhere.
type plain struct{ free int32 }

func (l plain) Biome(x, y, z int32) uint16 { return 0 }
func (l plain) Squares() func(x, z, wide int32, out []uint16) {
	return func(_, _, _ int32, out []uint16) { clear(out) }
}
func (l plain) Free(x, z int32, floor bool) int32 { return l.free }
func (l plain) Cold(x, y, z int32) bool           { return false }
func (l plain) At(x, y, z int32) Matter {
	if y < l.free {
		return Ground
	}
	return Air
}

// cityPlanner returns a planner that can read the files of cities, and the layout of them.
func cityPlanner(tb testing.TB) (*Planner, layout) {
	tb.Helper()
	p := drawnPlanner(tb)
	p.templates, p.Files = map[string]*template{}, packFiles{p}
	l, err := layouts["end_city"](p, nil)
	if err != nil {
		tb.Fatal(err)
	}
	return p, l
}

// cityAt returns the pieces of the city of a chunk, or nothing where the ground is too low.
func cityAt(p *Planner, l layout, land Land, seed int64, x, z int32) []Piece {
	r := random.NewWorldGen(random.NewLegacy(0))
	r.SetLargeFeatureSeed(seed, x, z)
	_, build, ok := l.find(&site{Planner: p, land: land, r: r, x: x, z: z})
	if !ok {
		return nil
	}
	return build()
}

// TestCity grows a city that the game has at the chunk 344 382 of the seed 103, with a ship and a house. The places count from the corner of the chunk.
func TestCity(t *testing.T) {
	p, l := cityPlanner(t)
	var got []string
	for _, k := range cityAt(p, l, plain{62}, 103, 344, 382) {
		c := k.(*cityPiece)
		got = append(got, fmt.Sprint(cityFiles[c.file].name, " ", c.turn, " ", c.at.X-344*16, " ", c.at.Y, " ", c.at.Z-382*16))
	}
	want := strings.Split(strings.TrimSpace(`
base_floor 3 7 61 7
second_floor_1 3 6 61 8
third_floor_1 3 5 65 9
third_roof 3 4 73 10
tower_base 3 8 70 6
tower_piece 3 8 77 6
tower_piece 3 8 81 6
tower_piece 3 8 85 6
tower_piece 3 8 89 6
bridge_end 3 8 80 5
bridge_piece 3 4 80 5
bridge_steep_stairs 3 0 80 5
bridge_piece 3 -4 84 5
bridge_steep_stairs 3 -8 84 5
bridge_piece 3 -12 88 5
ship 3 -78 88 6
bridge_end 1 -12 88 1
bridge_end 0 9 80 0
bridge_piece 0 9 80 -4
bridge_gentle_stairs 0 9 80 -12
base_floor 0 6 85 -23
base_roof 0 5 89 -24
bridge_end 2 13 84 -12
tower_top 3 7 93 7`), "\n")
	if g, w := strings.Join(got, "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("got\n%s\nwant\n%s", g, w)
	}
}

// TestCityHeight asks for the lowest ground of a city.
func TestCityHeight(t *testing.T) {
	p, l := cityPlanner(t)
	for free, want := range map[int32]bool{0: false, 60: false, 61: true, 80: true} {
		k := cityAt(p, l, plain{free}, 1, 0, 0)
		if got := len(k) > 0; got != want {
			t.Errorf("ground below %d: a city is there: %v, want %v", free, got, want)
		}
		if len(k) > 0 && k[0].Box().Y0 != free-1 {
			t.Errorf("ground below %d: the city begins at %d", free, k[0].Box().Y0)
		}
	}
}

// TestCityHasOneShip also looks whether the pieces of every city share one number, as they belong to the first tower in the end.
func TestCityHasOneShip(t *testing.T) {
	p, l := cityPlanner(t)
	with := 0
	for x := range int32(300) {
		ships := 0
		k := cityAt(p, l, plain{70}, 5, x, 0)
		for i, one := range k {
			c := one.(*cityPiece)
			if c.file == ship {
				ships++
			}
			if last := k[len(k)-1].(*cityPiece).group; i > 3 && c.group != last || i < 4 && c.group != 0 {
				t.Fatalf("chunk %d: piece %d of %d has the number %d", x, i, len(k), c.group)
			}
		}
		if ships > 1 {
			t.Errorf("chunk %d: %d ships", x, ships)
		}
		with += ships
	}
	if with == 0 || with == 300 {
		t.Errorf("%d of 300 cities have a ship", with)
	}
}

func BenchmarkCityPlan(b *testing.B) {
	p, l := cityPlanner(b)
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		n += len(cityAt(p, l, plain{70}, 101, 1, int32(n&255)))
	}
}

// BenchmarkCityChunk puts down the pieces of a city that lie in one chunk.
func BenchmarkCityChunk(b *testing.B) {
	p, l := cityPlanner(b)
	a := flatArea(p.book.Facts, 62)
	j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
	k := cityAt(p, l, plain{62}, 101, 0, 0)
	b.Logf("%d pieces", len(k))
	b.ReportAllocs()
	for b.Loop() {
		for _, one := range k {
			if one.Box().meets(j.box) {
				one.(placer).place(j)
			}
		}
		c := a.Chunks[4]
		c.Loose, c.Ticks, c.Tiles, c.Beings = c.Loose[:0], c.Ticks[:0], c.Tiles[:0], c.Beings[:0]
	}
}
