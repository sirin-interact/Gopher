package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// bambooSomePodzol is the JSON of the game, worldgen/feature/bamboo_some_podzol.json.
const bambooSomePodzol = `{"type":"minecraft:bamboo","probability":0.2}`

func bambooOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(bambooSomePodzol)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// dirtBed covers the ground within four blocks of 8 60 8 with dirt at y = 59,
// which is what a bamboo stands on and what a patch of podzol replaces.
func dirtBed(a *Area, dirt State) {
	for dx := int32(-4); dx <= 4; dx++ {
		for dz := int32(-4); dz <= 4; dz++ {
			a.Set(8+dx, 59, 8+dz, dirt)
		}
	}
}

// circle is how many places a patch of the width lies on.
func circle(wide int32) int {
	n := 0
	for dx := -wide; dx <= wide; dx++ {
		for dz := -wide; dz <= wide; dz++ {
			if dx*dx+dz*dz <= wide*wide {
				n++
			}
		}
	}
	return n
}

// A bamboo grows a stem of five to sixteen blocks over dirt, with three leaves at its top,
// and now and then a round patch of podzol on the ground. Pins what was compared with the game.
func TestBambooGrowsAStem(t *testing.T) {
	f := realFacts(t)
	dirt, podzolState := parse(t, f, "minecraft:dirt"), bambooOf(t).(*bamboo).podzol
	for seed := range int64(20) {
		a, b := flatArea(f, 60), bambooOf(t)
		dirtBed(a, dirt)
		bm := b.(*bamboo)
		if !b.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatalf("seed %d: no bamboo", seed)
		}
		// The draws of the feature, again, to know what was to come.
		w := random.NewXoroshiro(seed)
		height := w.IntN(12) + 5
		patch := w.Float() < float32(0.2)
		wide := int32(0)
		if patch {
			wide = w.IntN(4) + 1
		}
		top := int32(60) + height
		for y, want := int32(60), bm.stem; y <= top; y++ {
			if y > top-3 {
				want = bm.top[top-y]
			}
			if got := a.Get(8, y, 8); got != want {
				t.Errorf("seed %d: y = %d is %d, want %d", seed, y, got, want)
			}
		}
		for y := top + 1; y < top+4; y++ {
			if a.Get(8, y, 8) != a.Air {
				t.Errorf("seed %d: y = %d above the bamboo", seed, y)
			}
		}
		n := 0
		for x := int32(3); x < 14; x++ {
			for z := int32(3); z < 14; z++ {
				if a.Get(x, 59, z) == podzolState {
					n++
				}
			}
		}
		want := 0
		if patch {
			want = circle(wide)
		}
		if n != want {
			t.Errorf("seed %d: %d blocks of podzol, want %d", seed, n, want)
		}
	}
}

// What the JSON asks for decides whether the ground turns to podzol.
func TestBambooFields(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for _, c := range []struct {
		name     string
		changes  []string
		min, max int // of 20 bamboos: patches of podzol
	}{
		{"some podzol", nil, 1, 12},
		{"no podzol", []string{`"probability":0.2`, `"probability":0.0`}, 0, 0},
		{"all podzol", []string{`"probability":0.2`, `"probability":1.0`}, 20, 20},
	} {
		patches, b := 0, bambooOf(t, c.changes...)
		for seed := range int64(20) {
			a := flatArea(f, 60)
			dirtBed(a, dirt)
			b.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
			one := false
		cells:
			for x := int32(3); x < 14; x++ {
				for z := int32(3); z < 14; z++ {
					if a.Get(x, 59, z) == b.(*bamboo).podzol {
						one = true
						break cells
					}
				}
			}
			if one {
				patches++
			}
		}
		if patches < c.min || patches > c.max {
			t.Errorf("%s: %d patches of podzol in 20, want %d to %d", c.name, patches, c.min, c.max)
		}
	}
}

// Where the ground does not fit nothing changes at all.
func TestBambooStopsWhenTheGroundDoesNotFit(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for _, c := range []struct {
		name    string
		at      [3]int32
		bed     bool
		returns bool
	}{
		{"stone where it would stand", [3]int32{8, 59, 8}, true, false},
		{"stone ground it cannot stand on", [3]int32{8, 60, 8}, false, true}, // true, and no bamboo
	} {
		a, b := flatArea(f, 60), bambooOf(t)
		if c.bed {
			dirtBed(a, dirt)
		}
		before := keepArea(a)
		if got := b.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]); got != c.returns {
			t.Errorf("%s: %v, want %v", c.name, got, c.returns)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

// fell takes a bamboo at 8 60 8 and its podzol away again.
func fell(a *Area, dirt State) {
	for y := int32(60); a.Get(8, y, 8) != a.Air; y++ {
		a.Set(8, y, 8, a.Air)
	}
	dirtBed(a, dirt)
}

func TestBambooTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	b, a, dirt := bambooOf(t), flatArea(f, 60), parse(t, f, "minecraft:dirt")
	dirtBed(a, dirt)
	r := random.NewXoroshiro(1)
	run := func() { b.Place(a, r, 8, 60, 8); fell(a, dirt) }
	run() // warm up
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkBamboo(b *testing.B) {
	f := realFacts(b)
	bk, a, dirt := bambooOf(b), flatArea(f, 60), parse(b, f, "minecraft:dirt")
	dirtBed(a, dirt)
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		bk.Place(a, r, 8, 60, 8)
		fell(a, dirt)
	}
}
