package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// seaBook reads features as in a version before 26.3.
func seaBook(t *testing.T) *Book {
	b := testBook(t)
	b.old, b.coded = true, true
	return b
}

// seaArea has a bed of sand at 50 with water above it up to a height.
func seaArea(t *testing.T, f *Facts, top int32) *Area {
	a := flatArea(f, 50)
	sand, water := parse(t, f, "minecraft:sand"), parse(t, f, "minecraft:water")
	for x := int32(-16); x < 32; x++ {
		for z := int32(-16); z < 32; z++ {
			a.Set(x, 50, z, sand)
			for y := int32(51); y <= top; y++ {
				a.Set(x, y, z, water)
			}
		}
	}
	return a
}

// seaForms are the features of the sea that were code up to 26.2.
var seaForms = []string{`{"type":"kelp"}`, `{"type":"seagrass","probability":0.5}`, `{"type":"sea_pickle","count":20}`, `{"type":"coral_tree"}`, `{"type":"coral_claw"}`, `{"type":"coral_mushroom"}`}

func TestCodedSea(t *testing.T) {
	f, book := realFacts(t), seaBook(t)
	for _, form := range seaForms {
		p, err := book.Feature(json.RawMessage(form))
		if err != nil {
			t.Errorf("%s: %v", form, err)
			continue
		}
		some, a := false, seaArea(t, f, 70)
		for seed := range int64(5) {
			some = p.Place(a, random.NewXoroshiro(seed), 8, 51, 8) || some
		}
		if !some {
			t.Errorf("%s places nothing in the sea", form)
		}
		for _, c := range a.Chunks { // nothing looks out of the water
			for _, s := range c.States[(71+64)<<8:] {
				if !f.IsAir(s) {
					t.Fatalf("%s puts %v above the sea", form, f.Data.States[s])
				}
			}
		}
		if p.Place(flatArea(f, 50), random.NewXoroshiro(1), 8, 50, 8) && !strings.Contains(form, "coral") {
			t.Errorf("%s grows on land", form)
		}
		r := random.NewXoroshiro(9)
		if n := testing.AllocsPerRun(50, func() { p.Place(a, r, 8, 51, 8) }); n != 0 {
			t.Errorf("%s takes memory %v times", form, n)
		}
	}
	if _, err := testBook(t).Feature(json.RawMessage(`{"type":"coral_tree"}`)); err == nil {
		t.Error("a coral of today without its blocks is taken")
	}
}

// TestCodedKelp looks at the length of kelp in deep and in shallow water.
func TestCodedKelp(t *testing.T) {
	f, book := realFacts(t), seaBook(t)
	p, err := book.Feature(json.RawMessage(`{"type":"kelp"}`))
	if err != nil {
		t.Fatal(err)
	}
	body := parse(t, f, "minecraft:kelp_plant")
	for top, most := range map[int32]int32{70: 11, 55: 4, 51: 1} { // in shallow water one block stays free above the tip, if there are two
		longest := int32(0)
		for seed := range int64(60) {
			a := seaArea(t, f, top)
			p.Place(a, random.NewXoroshiro(seed), 8, 51, 8)
			y := int32(51)
			for a.Get(8, y, 8) == body {
				y++
			}
			if age := f.Value(a.Get(8, y, 8), "age"); age < "20" || age > "23" {
				t.Fatalf("kelp ends with the age %q", age)
			}
			longest = max(longest, y-50)
		}
		if longest != most {
			t.Errorf("in water up to %d kelp has %d blocks at most, want %d", top, longest, most)
		}
	}
	for _, rock := range []int32{48, 53} { // a geode has taken two blocks from the floor or put three on it, and the place is where the floor was
		a := seaArea(t, f, 70)
		for y := int32(49); y < 54; y++ {
			s := parse(t, f, "minecraft:water")
			if y <= rock {
				s = parse(t, f, "minecraft:smooth_basalt")
			}
			a.Set(8, y, 8, s)
		}
		if !p.Place(a, random.NewXoroshiro(1), 8, 51, 8) || a.Get(8, rock+1, 8) != body {
			t.Errorf("on a floor at %d kelp begins with %v", rock, a.Get(8, rock+1, 8))
		}
	}
}

func TestCodedWell(t *testing.T) {
	f, book := realFacts(t), seaBook(t)
	p, err := book.Feature(json.RawMessage(`{"type":"desert_well"}`))
	if err != nil {
		t.Fatal(err)
	}
	sand, hidden := parse(t, f, "minecraft:sand"), parse(t, f, "minecraft:suspicious_sand")
	desert := func() *Area {
		a := flatArea(f, 60)
		a.Set(8, 59, 8, sand)
		return a
	}
	a := desert()
	if !p.Place(a, random.NewXoroshiro(2), 8, 60, 8) {
		t.Fatal("no well on sand")
	}
	at := a.ofBlock(hidden)
	if len(at) != 2 || at[0][1]+at[1][1] != 57+58 {
		t.Errorf("suspicious sand at %v", at)
	}
	for _, q := range at {
		c := a.Tile(q[0], q[1], q[2])
		if c == nil {
			t.Fatalf("nothing is hidden at %v", q)
		}
		want := int64(q[0])<<38 | int64(q[2])<<12 | int64(q[1])
		if seed, _ := c.Get("LootTableSeed"); seed != any(want) {
			t.Errorf("the loot at %v has the seed %v, want %d", q, seed, want)
		}
	}
	if p.Place(flatArea(f, 60), random.NewXoroshiro(2), 8, 60, 8) {
		t.Error("a well stands on stone")
	}
	hole := desert()
	hole.Set(10, 58, 7, f.Air)
	if !p.Place(hole, random.NewXoroshiro(2), 8, 60, 8) {
		t.Error("a hole of one block keeps the well away")
	}
	hole = desert()
	hole.Set(10, 58, 7, f.Air)
	hole.Set(10, 57, 7, f.Air)
	if p.Place(hole, random.NewXoroshiro(2), 8, 60, 8) {
		t.Error("a well hangs over a hole")
	}
}

// TestBiomeAboveTheWorld holds that versions with biomes of cubes look for the cube of a place that lies above the world, and others for the highest block.
func TestBiomeAboveTheWorld(t *testing.T) {
	a := flatArea(realFacts(t), 60)
	for _, c := range a.Chunks {
		c.Cubes = make([]uint16, 96<<4)
		for i := range c.Cubes {
			c.Cubes[i] = uint16(1 + i&3) // by x
		}
	}
	seen := map[uint16]bool{}
	for y := int32(320); y < 360; y++ {
		seen[a.Biome(9, y, 9)] = true
	}
	if !seen[3] || seen[1] && seen[4] {
		t.Errorf("above 9 9 are the biomes of the cubes %v", seen)
	}
	if b := a.Biome(9, 319, 9); b != 0 {
		t.Errorf("the highest block has the biome %d", b)
	}
}
