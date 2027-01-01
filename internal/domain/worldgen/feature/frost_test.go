package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const freezing = `{"type":"freeze_top_layer"}`

func frostOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(freezing))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// cold returns ground up to 60 with a pool of water from 55 to 59 in the columns of x and z from 0 to 3 and grass from 8 to 11.
func cold(tb testing.TB, f *Facts) *Area {
	a := flatArea(f, 60)
	water, grass := parse(tb, f, "minecraft:water[level=0]"), parse(tb, f, "minecraft:grass_block[snowy=false]")
	for x := int32(0); x < 4; x++ {
		for z := int32(0); z < 4; z++ {
			for y := int32(55); y < 60; y++ {
				a.Set(x, y, z, water)
			}
		}
	}
	for x := int32(8); x < 12; x++ {
		for z := int32(8); z < 12; z++ {
			a.Set(x, 59, z, grass)
		}
	}
	a.Warm = func(uint16, int32, int32, int32) float32 { return 0 }
	return a
}

// Frost covers a cold chunk with snow where the air is open, freezes the water on top of it and makes what is under snow snowy.
func TestFrostCoversAColdChunk(t *testing.T) {
	f := realFacts(t)
	snow, ice := parse(t, f, "minecraft:snow[layers=1]"), parse(t, f, "minecraft:ice")
	water, snowy, plain := parse(t, f, "minecraft:water[level=0]"), parse(t, f, "minecraft:grass_block[snowy=true]"), parse(t, f, "minecraft:grass_block[snowy=false]")
	a := cold(t, f)
	if !frostOf(t).Place(a, random.NewXoroshiro(1), 0, 0, 0) {
		t.Fatal("nothing was done")
	}
	if n := len(a.ofBlock(snow)); n != 240 {
		t.Errorf("%d blocks of snow", n)
	}
	for _, p := range a.ofBlock(snow) {
		if p[1] != 60 || p[0] < 0 || p[0] > 15 || p[2] < 0 || p[2] > 15 {
			t.Errorf("snow at %v", p)
		}
		if p[0] < 4 && p[2] < 4 {
			t.Errorf("snow over the pool at %v", p)
		}
	}
	if n := len(a.ofBlock(ice)); n != 16 {
		t.Errorf("%d blocks of ice", n)
	}
	for _, p := range a.ofBlock(ice) {
		if p[1] != 59 || p[0] > 3 || p[2] > 3 {
			t.Errorf("ice at %v", p)
		}
	}
	if n := len(a.ofBlock(water)); n != 64 { // the four lower layers of the pool stay
		t.Errorf("%d blocks of water", n)
	}
	for _, p := range a.ofBlock(water) {
		if p[1] > 58 {
			t.Errorf("water at %v", p)
		}
	}
	if n := len(a.ofBlock(snowy)); n != 16 || len(a.ofBlock(plain)) != 0 {
		t.Errorf("%d snowy and %d plain of grass", len(a.ofBlock(snowy)), len(a.ofBlock(plain)))
	}
}

// What is on top of the ground decides, and so does the temperature of the biome.
func TestFrostOnWhatLiesOnTop(t *testing.T) {
	f := realFacts(t)
	snow, bamboo := parse(t, f, "minecraft:snow[layers=1]"), parse(t, f, "minecraft:bamboo[age=1,leaves=none,stage=0]")
	warm := func(a *Area) { a.Warm = func(uint16, int32, int32, int32) float32 { return 0.9 } }
	for _, c := range []struct {
		name  string
		warm  func(*Area)
		above func(*Area)
		wants State
		n     int // in the columns of x and z from 8 to 11
	}{
		{"air above the ground", nil, nil, snow, 16},
		{"a plant above the ground", nil, func(a *Area) { a.Set(9, 60, 9, bamboo) }, snow, 15},
		{"a cold biome", nil, nil, snow, 16},
		{"a warm biome", warm, nil, snow, 0},
	} {
		a := cold(t, f)
		for x := int32(8); x < 12; x++ {
			for z := int32(8); z < 12; z++ {
				a.Set(x, 59, z, a.Get(x, 58, z)) // the ground of these columns is stone again
			}
		}
		if c.warm != nil {
			c.warm(a)
		}
		if c.above != nil {
			c.above(a)
		}
		frostOf(t).Place(a, random.NewXoroshiro(1), 0, 0, 0)
		n := 0
		for x := int32(8); x < 12; x++ {
			for z := int32(8); z < 12; z++ {
				if a.Get(x, 60, z) == c.wants {
					n++
				}
			}
		}
		if n != c.n {
			t.Errorf("%s: %d blocks in the columns of 8 to 11", c.name, n)
		}
	}
}

// Each block has a biome of its own. That of the air above the ground counts, with the warmth at the height of what freezes or lies there.
func TestFrostAsksAtTheRightHeight(t *testing.T) {
	f := realFacts(t)
	snow, ice := parse(t, f, "minecraft:snow[layers=1]"), parse(t, f, "minecraft:ice")
	for _, c := range []struct {
		name              string
		biome, warm       int32 // the only height with a cold biome, and the height from which on it is cold
		wantIce, wantSnow int
	}{
		{"all is cold", 60, 0, 16, 240},
		{"the biome below is cold", 59, 0, 0, 0},
		{"the biome above is cold", 61, 0, 0, 0},
		{"cold from the ground on", 60, 59, 16, 240},
		{"cold from the air on", 60, 60, 0, 240},
		{"cold above", 60, 61, 0, 0},
	} {
		a := cold(t, f)
		for _, chunk := range a.Chunks {
			layer := chunk.Biomes[(c.biome-a.Bottom)<<8:][:256]
			for i := range layer {
				layer[i] = 1
			}
		}
		a.Warm = func(biome uint16, _, y, _ int32) float32 {
			if biome == 1 && y >= c.warm {
				return 0
			}
			return 1
		}
		frostOf(t).Place(a, random.NewXoroshiro(1), 0, 0, 0)
		if i, s := len(a.ofBlock(ice)), len(a.ofBlock(snow)); i != c.wantIce || s != c.wantSnow {
			t.Errorf("%s: %d blocks of ice and %d of snow, want %d and %d", c.name, i, s, c.wantIce, c.wantSnow)
		}
	}
}

// Where nothing is above the bottom and where the ground reaches to the top nothing happens at all.
func TestFrostStopsAtTheEdges(t *testing.T) {
	f := realFacts(t)
	snow := parse(t, f, "minecraft:snow[layers=1]")
	dig := func(a *Area) {
		for x := int32(12); x < 16; x++ { // nothing of the world
			for z := int32(12); z < 16; z++ {
				for y := a.Bottom; y < a.Top; y++ {
					a.Set(x, y, z, f.Air)
				}
			}
		}
		for x := int32(4); x < 8; x++ { // ground up to the top
			for z := int32(4); z < 8; z++ {
				for y := int32(60); y < a.Top; y++ {
					a.Set(x, y, z, a.Get(x, 59, z))
				}
			}
		}
	}
	a, plain := cold(t, f), cold(t, f)
	dig(a)
	dig(plain)
	frostOf(t).Place(a, random.NewXoroshiro(1), 0, 0, 0)
	for _, p := range a.ofBlock(snow) {
		if p[0] > 3 && p[0] < 8 && p[2] > 3 && p[2] < 8 || p[0] > 11 && p[2] > 11 {
			t.Errorf("snow at %v of the columns that reach the top or that are empty", p)
		}
	}
	for y := int32(60); y < a.Top; y++ {
		for x, z := int32(12), int32(12); x < 16 && z < 16; x, z = x+1, z+1 {
			if a.Get(x, y, z) != plain.Get(x, y, z) {
				t.Errorf("%d %d %d: an empty column changed", x, y, z)
			}
		}
	}
	for x := int32(4); x < 8; x++ {
		for z := int32(4); z < 8; z++ {
			for y := int32(59); y < a.Top; y++ {
				if a.Get(x, y, z) != plain.Get(x, y, z) {
					t.Errorf("%d %d %d: a column to the top changed", x, y, z)
				}
			}
		}
	}
}

// The JSON has no field of its own: whatever else is in it is a mistake.
func TestFrostHasNoFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		raw   string
		good  bool
		place bool
	}{{`{"type":"freeze_top_layer"}`, true, true}, {`{"type":"freeze_top_layer","half_height":1}`, false, false}} {
		got, err := testBook(t).Feature(json.RawMessage(c.raw))
		if (err == nil) != c.good {
			t.Errorf("%s: %v", c.raw, err)
		}
		if c.place && err == nil {
			a := cold(t, f)
			if !got.Place(a, random.NewXoroshiro(1), 0, 0, 0) {
				t.Errorf("%s: nothing", c.raw)
			}
		}
	}
}

func TestFrostTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	fr, a, one := frostOf(t), cold(t, f), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { fr.Place(a, one, 0, 0, 0) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkFrost(b *testing.B) {
	f := realFacts(b)
	fr, a, one := frostOf(b), cold(b, f), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		fr.Place(a, one, 0, 0, 0)
	}
}
