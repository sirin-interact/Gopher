package feature

import (
	"encoding/json"
	"hash/fnv"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func icebergOf(tb testing.TB, state string) *iceberg {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(`{"type":"iceberg","state":"minecraft:` + state + `"}`))
	if err != nil {
		tb.Fatal(err)
	}
	return f.(*iceberg)
}

// filled returns an area of one block from top to bottom up to below a height, with air above.
func filled(f *Facts, s State, below int32) *Area {
	a := flatArea(f, below)
	stone, _ := f.Parse("minecraft:stone")
	for _, c := range a.Chunks {
		for i, old := range c.States {
			if old == stone {
				c.States[i] = s
			}
		}
		f.measure(c, a.Bottom, 1<<SurfaceOfGround|1<<FloorOfGround|living)
	}
	return a
}

// span is a box around blocks, seen from the middle of an iceberg at the level of the sea.
type span struct{ west, east, north, south, low, high int32 }

func (b *span) add(x, y, z int32) {
	*b = span{min(b.west, x), max(b.east, x), min(b.north, z), max(b.south, z), min(b.low, y), max(b.high, y)}
}

// In open water icebergs keep to their size, snow lies above the sea only, and no block stands there without others around it.
func TestIcebergFloats(t *testing.T) {
	f := realFacts(t)
	berg, water := icebergOf(t, "packed_ice"), parse(t, f, "minecraft:water[level=0]")
	var all span
	var snowy, high, holes int
	for seed := range int64(300) {
		a := filled(f, water, 63)
		if !berg.Place(a, random.NewXoroshiro(seed), 8, 20, 8) {
			t.Fatal("no iceberg")
		}
		var snow, air bool
		tall := int32(0)
		for x := int32(-10); x < 27; x++ {
			for z := int32(-10); z < 27; z++ {
				for y := int32(30); y < 130; y++ {
					s := a.Get(x, y, z)
					switch {
					case s == water && y < 63 || s == f.Air && y >= 63:
						continue
					case s == berg.ice:
					case s == berg.snow:
						if snow = true; y < 63 {
							t.Errorf("seed %d: snow in the water", seed)
						}
					default:
						t.Fatalf("seed %d: %v at %d", seed, f.Data.States[s].Block, y)
					}
					all.add(x-8, y-63, z-8)
					if tall = max(tall, y-62); y < 63 {
						continue
					}
					if below := a.Get(x, y-1, z); below == f.Air {
						air = true // only above a hole
					}
				}
			}
		}
		if snow {
			snowy++
		}
		if tall > 18 {
			high++
		}
		if air {
			holes++
		}
	}
	if all.west < -11 || all.east > 10 || all.north < -11 || all.south > 10 || all.low < -17 || all.high > 41 {
		t.Errorf("blocks at %+v", all)
	}
	if snowy < 60 || snowy > 120 || high < 10 || high > 40 || holes < 30 || holes > 150 {
		t.Errorf("of 300 icebergs %d have snow, %d are high, %d have a hole", snowy, high, holes)
	}
}

// Above the sea an iceberg needs water or ice below it: on dry ground only the part below the level of the sea comes.
func TestIcebergOnDryGround(t *testing.T) {
	f := realFacts(t)
	berg := icebergOf(t, "blue_ice")
	for seed := range int64(40) {
		a := filled(f, f.Air, 63)
		berg.Place(a, random.NewXoroshiro(seed), 8, 63, 8)
		for _, s := range []State{berg.ice, berg.snow} {
			for _, p := range a.ofBlock(s) {
				if p[1] >= 63 {
					t.Fatalf("seed %d: ice at %v", seed, p)
				}
			}
		}
	}
}

// Air, water, ice and snow give way, all else stays.
func TestIcebergYields(t *testing.T) {
	f := realFacts(t)
	berg := icebergOf(t, "blue_ice")
	for name, yields := range map[string]bool{
		"ice": true, "snow_block": true, "water[level=0]": true, "stone": false, "powder_snow": false, "sand": false, "lava[level=0]": false,
	} {
		n := 0
		for seed := range int64(10) {
			a := filled(f, parse(t, f, "minecraft:"+name), 120)
			berg.Place(a, random.NewXoroshiro(seed), 8, 63, 8)
			n += len(a.ofBlock(berg.ice))
		}
		if n > 0 != yields {
			t.Errorf("%s: %d blocks of ice", name, n)
		}
	}
}

// What it does not replace takes no random numbers for its block: an iceberg in packed ice makes its hole there as it would do in stone that is packed ice.
func TestIcebergInPackedIce(t *testing.T) {
	f := realFacts(t)
	berg, packed := icebergOf(t, "blue_ice"), parse(t, f, "minecraft:packed_ice")
	holes := 0
	for seed := range int64(60) {
		a := filled(f, packed, 120)
		berg.Place(a, random.NewXoroshiro(seed), 8, 63, 8)
		if len(a.ofBlock(berg.ice)) != 0 {
			t.Fatalf("seed %d: it replaced packed ice", seed)
		}
		if n := len(a.ofBlock(berg.water)); n > 0 {
			holes++
			for _, p := range a.ofBlock(berg.water) {
				if p[1] >= 63 {
					t.Fatalf("seed %d: water at %v", seed, p)
				}
			}
		}
	}
	if holes < 15 || holes > 45 {
		t.Errorf("%d of 60 have a hole", holes)
	}
}

// The blocks of some icebergs, as they came out of the code that gave the same as the game in all samples.
func TestIcebergStays(t *testing.T) {
	f := realFacts(t)
	h := fnv.New64a()
	for seed := range int64(64) {
		a := filled(f, parse(t, f, "minecraft:water[level=0]"), 63)
		r := random.NewWorldGen(random.NewXoroshiro(seed))
		icebergOf(t, "packed_ice").Place(a, r, 8, 63, 8)
		for _, s := range []string{"packed_ice", "snow_block"} {
			for _, p := range a.ofBlock(parse(t, f, "minecraft:"+s)) {
				h.Write([]byte{byte(p[0]), byte(p[1]), byte(p[2]), s[0]})
			}
		}
		n := r.Int()
		h.Write([]byte{byte(n), byte(n >> 8)})
	}
	if got := h.Sum64(); got != 0x2bad9d5baaeb3edf {
		t.Errorf("%#x", got)
	}
}

// Columns far from the middle only take their random numbers. They have to be as many as the slow way takes.
func TestIcebergSkips(t *testing.T) {
	for seed := range int64(600) {
		r := random.NewWorldGen(random.NewXoroshiro(seed))
		b := berg{tall: 3 + r.IntN(40), deep: 3 + r.IntN(16), wide: r.IntN(13) - 1}
		var above, below drawn
		b.drawnAbove(&above)
		b.drawnBelow(&below)
		for dx := int32(-bergHalf); dx < bergHalf; dx++ {
			for side, d := range []*drawn{&above, &below} {
				fast, slow := random.NewWorldGen(random.NewXoroshiro(seed^77)), random.NewWorldGen(random.NewXoroshiro(seed^77))
				b.r = fast
				b.skip(d, dx, side == 0)
				b.r = slow
				for y := range b.tall {
					if side == 0 && dx < b.radiusAbove(y) || side == 1 && y > 0 && y < b.deep && dx < b.radiusBelow(y, b.deep, slow.Float()) {
						slow.Float()
					}
				}
				for y := max(b.tall, 1); side == 1 && y < b.deep; y++ {
					if dx < b.radiusBelow(y, b.deep, slow.Float()) {
						slow.Float()
					}
				}
				if fast.Int() != slow.Int() {
					t.Fatalf("seed %d: another count of numbers at x %d, side %d, for %d and %d layers", seed, dx, side, b.tall, b.deep)
				}
			}
		}
	}
}

func TestIcebergTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	berg, a, r := icebergOf(t, "packed_ice"), filled(f, parse(t, f, "minecraft:water[level=0]"), 63), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { berg.Place(a, r, 8, 63, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkIceberg(b *testing.B) {
	f := realFacts(b)
	water, _ := f.Parse("minecraft:water[level=0]")
	berg, a := icebergOf(b, "packed_ice"), filled(f, water, 63)
	clean := filled(f, water, 63)
	r := random.NewWorldGen(random.NewXoroshiro(1))
	from, to := (45+64)<<8, (105+64)<<8 // the layers that it can change
	b.ReportAllocs()
	for b.Loop() {
		berg.Place(a, r, 8, 63, 8)
		b.StopTimer()
		for i, c := range a.Chunks {
			copy(c.States[from:to], clean.Chunks[i].States[from:])
			c.Heights = clean.Chunks[i].Heights
		}
		b.StartTimer()
	}
}
