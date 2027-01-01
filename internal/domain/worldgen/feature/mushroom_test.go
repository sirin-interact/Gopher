package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// hugeRedMushroom is the JSON of the game, worldgen/feature/huge_red_mushroom.json.
const hugeRedMushroom = `{"type":"minecraft:huge_red_mushroom","can_place_on":{"type":"minecraft:matching_block_tag","tag":"minecraft:huge_red_mushroom_can_place_on"},
	"cap_provider":{"id":"minecraft:red_mushroom_block","properties":{"down":"false","east":"true","north":"true","south":"true","up":"true","west":"true"}},
	"stem_provider":{"id":"minecraft:mushroom_stem","properties":{"down":"false","east":"true","north":"true","south":"true","up":"false","west":"true"}}}`

func mushroomOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(hugeRedMushroom)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// brownOf is the brown one of the game, worldgen/feature/huge_brown_mushroom.json, made from the same JSON.
func brownOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	brown := strings.NewReplacer(`"type":"minecraft:huge_red_mushroom",`, `"type":"minecraft:huge_brown_mushroom","foliage_radius":3,`,
		`"minecraft:red_mushroom_block"`, `"minecraft:brown_mushroom_block"`).Replace(hugeRedMushroom)
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(brown)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// onDirt leaves one block of dirt below 8 60 8, which the ground tag holds.
func onDirt(a *Area, dirt State) { a.Set(8, 59, 8, dirt) }

// differing counts the blocks an area no longer has as it was.
func differing(a *Area, c keptArea) int {
	n := 0
	for i, ch := range a.Chunks {
		for k := range ch.States {
			if ch.States[k] != c.states[i][k] {
				n++
			}
		}
	}
	return n
}

// A huge red mushroom is a stem of four to twelve blocks with a cap on it, and nothing else changes.
// Pins what was compared with the game.
func TestHugeRedMushroomGrowsAStemAndACap(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for seed := range int64(20) {
		a, m := flatArea(f, 60), mushroomOf(t).(*mushroom)
		onDirt(a, dirt)
		if len(m.cap) != 45 { // 9 on top of the stem and three rings of 12 around it
			t.Fatalf("%d cap blocks, want 45", len(m.cap))
		}
		before := keepArea(a)
		if !m.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatalf("seed %d: no mushroom", seed)
		}
		// The height, drawn as the feature draws it.
		w := random.NewXoroshiro(seed)
		h := int32(4) + w.IntN(3)
		if w.IntN(12) == 0 {
			h *= 2
		}
		for y := int32(60); y < 60+h; y++ {
			if got := a.Get(8, y, 8); got != m.stem {
				t.Errorf("seed %d: y = %d is %d, want the stem", seed, y, got)
			}
		}
		for _, c := range m.cap {
			p := [3]int32{8 + c.dx, 60 + h - c.down, 8 + c.dz}
			if got := a.Get(p[0], p[1], p[2]); got != c.state {
				t.Errorf("seed %d: the cap at %v is %d, want %d", seed, p, got, c.state)
			}
			if c.dx < -3 || c.dx > 3 || c.dz < -3 || c.dz > 3 || c.down < 0 || c.down > 3 {
				t.Errorf("seed %d: the cap block %v is out of reach", seed, c)
			}
		}
		if n := differing(a, before); n != int(h)+len(m.cap) {
			t.Errorf("seed %d: %d blocks changed, want %d", seed, n, int(h)+len(m.cap))
		}
	}
}

// The brown one has a flat cap of one layer, seven by seven without the corners.
func TestHugeBrownMushroomGrowsAFlatCap(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for seed := range int64(20) {
		a, m := flatArea(f, 60), brownOf(t).(*mushroom)
		onDirt(a, dirt)
		before := keepArea(a)
		if !m.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatalf("seed %d: no mushroom", seed)
		}
		w := random.NewXoroshiro(seed)
		h := int32(4) + w.IntN(3)
		if w.IntN(12) == 0 {
			h *= 2
		}
		if len(m.cap) != 45 {
			t.Fatalf("%d cap blocks, want 45", len(m.cap))
		}
		for _, c := range m.cap {
			if c.down != 0 || c.dx < -3 || c.dx > 3 || c.dz < -3 || c.dz > 3 || (c.dx*c.dx == 9 && c.dz*c.dz == 9) {
				t.Fatalf("the cap block %v is not one of the flat one", c)
			}
			if got := a.Get(8+c.dx, 60+h, 8+c.dz); got != c.state {
				t.Errorf("seed %d: the cap at %d %d is %d, want %d", seed, c.dx, c.dz, got, c.state)
			}
		}
		for y := int32(60); y < 60+h; y++ {
			if got := a.Get(8, y, 8); got != m.stem {
				t.Errorf("seed %d: y = %d is %d, want the stem", seed, y, got)
			}
		}
		if n := differing(a, before); n != int(h)+len(m.cap) {
			t.Errorf("seed %d: %d blocks changed, want %d", seed, n, int(h)+len(m.cap))
		}
	}
}

// What the JSON asks for decides what is put and whether there is a mushroom at all.
func TestHugeMushroomFields(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for _, c := range []struct {
		name     string
		changes  []string
		brown    bool
		wants    string // the block of the cap
		places   bool
		min, max int // of 20 mushrooms: blocks of the cap
	}{
		{"the red one", nil, false, "red_mushroom_block", true, 20 * 45, 20 * 45},
		{"the brown one", nil, true, "brown_mushroom_block", true, 20 * 45, 20 * 45},
		{"a cap of brown blocks on the red one", []string{`"minecraft:red_mushroom_block"`, `"minecraft:brown_mushroom_block"`}, false, "brown_mushroom_block", true, 20 * 45, 20 * 45},
		{"a stem of gold", []string{`"stem_provider":{"id":"minecraft:mushroom_stem","properties":{"down":"false","east":"true","north":"true","south":"true","up":"false","west":"true"}}`, `"stem_provider":{"id":"minecraft:gold_block"}`}, false, "red_mushroom_block", true, 20 * 45, 20 * 45},
		{"ground of a tag it is not in", []string{`"tag":"minecraft:huge_red_mushroom_can_place_on"`, `"tag":"minecraft:replaceable"`}, false, "red_mushroom_block", false, 0, 0},
	} {
		m := mushroomOf(t, c.changes...)
		if c.brown {
			m = brownOf(t, c.changes...)
		}
		capID := f.Block(m.(*mushroom).cap[0].state)
		n, placed := 0, 0
		for seed := range int64(20) {
			a := flatArea(f, 60)
			onDirt(a, dirt)
			if got := m.Place(a, random.NewXoroshiro(seed), 8, 60, 8); got == c.places {
				placed++
			}
			for _, ch := range a.Chunks {
				for _, s := range ch.States {
					if f.Block(s) == capID {
						n++
					}
				}
			}
			if n > c.max { // stop early, the rest can only add
				break
			}
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d blocks of the cap in 20, want %d to %d", c.name, n, c.min, c.max)
		}
		if placed != 20 {
			t.Errorf("%s: %d of 20 placed as %v", c.name, placed, c.places)
		}
	}
}

// What the JSON does not allow is read as an error.
func TestHugeMushroomReadsFoliageRadius(t *testing.T) {
	for _, c := range []struct {
		name    string
		changes []string
		brown   bool
		wants   bool // an error
	}{
		{"the red one", nil, false, false},
		{"the red one with a radius of three", []string{`"type":"minecraft:huge_red_mushroom",`, `"type":"minecraft:huge_red_mushroom","foliage_radius":3,`}, false, true},
		{"the brown one with a radius of two", []string{`"foliage_radius":3,`, `"foliage_radius":2,`}, true, true},
		{"the brown one without a radius", []string{`"foliage_radius":3,`, ``}, true, false},
	} {
		raw := hugeRedMushroom
		if c.brown {
			raw = strings.NewReplacer(`"type":"minecraft:huge_red_mushroom",`, `"type":"minecraft:huge_brown_mushroom","foliage_radius":3,`,
				`"minecraft:red_mushroom_block"`, `"minecraft:brown_mushroom_block"`).Replace(raw)
		}
		raw = strings.NewReplacer(c.changes...).Replace(raw)
		_, err := testBook(t).Feature(json.RawMessage(raw))
		if (err != nil) != c.wants {
			t.Errorf("%s: %v, want an error: %v", c.name, err, c.wants)
		}
	}
}

// Where the ground does not fit nothing changes at all.
func TestHugeMushroomStopsWhenTheGroundDoesNotFit(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	red, brown := mushroomOf(t), brownOf(t)
	for _, c := range []struct {
		name string
		at   [3]int32
		feat Feature
		dig  func(*Area)
	}{
		{"stone where the ground must be", [3]int32{8, 60, 8}, red, nil},
		{"near the top of the world", [3]int32{8, 318, 8}, red, func(a *Area) { onDirt(a, dirt) }},
		{"the flat cap has no room", [3]int32{8, 60, 8}, brown, func(a *Area) {
			onDirt(a, dirt)
			a.Set(11, 64, 8, parse(t, f, "minecraft:stone"))
		}},
		{"the stem has no room above", [3]int32{8, 60, 8}, red, func(a *Area) {
			onDirt(a, dirt)
			a.Set(8, 62, 8, parse(t, f, "minecraft:stone"))
		}},
	} {
		a := flatArea(f, 60)
		if c.dig != nil {
			c.dig(a)
		}
		before := keepArea(a)
		if c.feat.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]) {
			t.Errorf("%s: a mushroom", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestHugeMushroomTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	m, a, dirt := mushroomOf(t), flatArea(f, 60), parse(t, f, "minecraft:dirt")
	onDirt(a, dirt)
	// The room the mushroom takes: nine by nine from y = 60 to y = 72, which is all it may reach.
	saved := make([]State, 0, 9*9*13)
	for y := int32(60); y <= 72; y++ {
		for x := int32(5); x <= 11; x++ {
			for z := int32(5); z <= 11; z++ {
				saved = append(saved, a.Get(x, y, z))
			}
		}
	}
	r := random.NewXoroshiro(1)
	restore := func() {
		i := 0
		for y := int32(60); y <= 72; y++ {
			for x := int32(5); x <= 11; x++ {
				for z := int32(5); z <= 11; z++ {
					a.Set(x, y, z, saved[i])
					i++
				}
			}
		}
	}
	run := func() { m.Place(a, r, 8, 60, 8); restore() }
	run() // warm up
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkHugeMushroom(b *testing.B) {
	f := realFacts(b)
	m, a, dirt := mushroomOf(b), flatArea(f, 60), parse(b, f, "minecraft:dirt")
	onDirt(a, dirt)
	saved := make([]State, 0, 9*9*13)
	for y := int32(60); y <= 72; y++ {
		for x := int32(5); x <= 11; x++ {
			for z := int32(5); z <= 11; z++ {
				saved = append(saved, a.Get(x, y, z))
			}
		}
	}
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		m.Place(a, r, 8, 60, 8)
		i := 0
		for y := int32(60); y <= 72; y++ {
			for x := int32(5); x <= 11; x++ {
				for z := int32(5); z <= 11; z++ {
					a.Set(x, y, z, saved[i])
					i++
				}
			}
		}
	}
}
