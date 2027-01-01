package feature

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// paleTree is a part of a tree that stands in an area, for the decorators to work on.
func paleTree(a *Area, log, leaf State, logs, leaves [][3]int32) {
	g := &a.grown
	g.clear()
	for _, p := range logs {
		a.Set(p[0], p[1], p[2], log)
		g.logs = append(g.logs, p)
	}
	for _, p := range leaves {
		a.Set(p[0], p[1], p[2], leaf)
		g.leaves = append(g.leaves, p)
	}
}

// beam is a row of blocks along x.
func beam(x, y, z, n int32) (l [][3]int32) {
	for i := range n {
		l = append(l, [3]int32{x + i, y, z})
	}
	return l
}

func TestPaleMossHangs(t *testing.T) {
	f := realFacts(t)
	log, leaf, stone := parse(t, f, "minecraft:pale_oak_log"), parse(t, f, "minecraft:pale_oak_leaves"), parse(t, f, "minecraft:stone")
	d := &paleMoss{logs: 1, leaves: 0, more: parse(t, f, "minecraft:pale_hanging_moss[tip=false]"), end: parse(t, f, "minecraft:pale_hanging_moss[tip=true]")}
	lengths := map[int32]int{}
	a := flatArea(f, 60)
	for seed := range int64(300) {
		paleTree(a, log, leaf, beam(4, 90, 8, 3), beam(4, 91, 8, 3))
		a.Set(5, 86, 8, stone) // below the second log is room for three blocks of moss
		a.Set(6, 89, 8, stone) // and below the third for none
		d.dress(nil, a, random.NewXoroshiro(seed))
		for i := range int32(3) {
			n := int32(0)
			for ; f.Block(a.Get(4+i, 89-n, 8)) == f.Block(d.end); n++ {
				if last := a.Get(4+i, 88-n, 8); (a.Get(4+i, 89-n, 8) == d.end) != (f.Block(last) != f.Block(d.end)) {
					t.Fatalf("seed %d: the tip is not where the moss ends", seed)
				}
				a.Set(4+i, 89-n, 8, f.Air)
			}
			switch {
			case i == 0 && n == 0, i == 1 && (n == 0 || n > 3), i == 2 && n != 0:
				t.Fatalf("seed %d: %d blocks of moss below log %d", seed, n, i)
			case i == 0:
				lengths[n]++
			}
		}
	}
	if lengths[1] < 120 || lengths[1] > 180 || lengths[2] < 50 || lengths[2] > 100 {
		t.Errorf("lengths %v, want half of the one before each time", lengths)
	}
}

// TestPaleMossFoot looks where the ground begins: on one of the lowest logs, each as often as the others.
func TestPaleMossFoot(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	ground, err := testBook(t).Feature(json.RawMessage(`{"type":"simple_block","to_place":"gold_block"}`))
	if err != nil {
		t.Fatal(err)
	}
	d := &paleMoss{spreads: 0.5, ground: ground, more: f.Air, end: f.Air}
	feet := map[[3]int32]int{}
	a := flatArea(f, 60)
	for seed := range int64(600) {
		paleTree(a, parse(t, f, "minecraft:oak_log"), f.Air, append(beam(4, 80, 8, 3), beam(4, 79, 8, 2)...), nil)
		d.dress(nil, a, random.NewXoroshiro(seed))
		for _, p := range [][3]int32{{4, 80, 8}, {5, 80, 8}, {6, 80, 8}, {4, 81, 8}} {
			if a.Get(p[0], p[1], p[2]) == gold {
				feet[p]++
				a.Set(p[0], p[1], p[2], f.Air)
			}
		}
	}
	one, two := feet[[3]int32{4, 80, 8}], feet[[3]int32{5, 80, 8}]
	if len(feet) != 2 || one < 110 || two < 110 || one+two < 260 || one+two > 340 {
		t.Errorf("the ground begins at %v", feet)
	}
}

func TestHeartIsHidden(t *testing.T) {
	f := realFacts(t)
	log, heartState := parse(t, f, "minecraft:pale_oak_log"), parse(t, f, "minecraft:creaking_heart[natural=true,creaking_heart_state=dormant]")
	d := &heart{1, heartState, f.Tag("minecraft:logs")}
	a := flatArea(f, 60)
	var cube [][3]int32
	for y := range int32(3) {
		for z := range int32(3) {
			cube = append(cube, beam(4, 80+y, 8+z, 4)...) // two logs inside
		}
	}
	found := map[int32]int{}
	for seed := range int64(200) {
		paleTree(a, log, f.Air, cube, nil)
		d.dress(nil, a, random.NewXoroshiro(seed))
		hearts := a.ofBlock(heartState)
		if len(hearts) != 1 || hearts[0][1] != 81 || hearts[0][2] != 9 {
			t.Fatalf("seed %d: hearts at %v", seed, hearts)
		}
		found[hearts[0][0]]++
	}
	if len(found) != 2 || found[5] < 70 || found[6] < 70 {
		t.Errorf("hearts by x: %v", found)
	}
	paleTree(a, log, f.Air, cube, nil)
	a.Set(5, 81, 8, f.Air)
	a.Set(6, 82, 9, parse(t, f, "minecraft:stone"))
	d.dress(nil, a, random.NewXoroshiro(1))
	if l := a.ofBlock(heartState); len(l) != 0 {
		t.Errorf("a heart without logs on all sides at %v", l)
	}
}

// TestHeartWakes checks that a heart is looked at later when something that is not of its tree stands beside it.
func TestHeartWakes(t *testing.T) {
	f := realFacts(t)
	heartState := parse(t, f, "minecraft:creaking_heart")
	for _, side := range allSides {
		for _, own := range []bool{true, false} {
			a := flatArea(f, 60)
			var logs [][3]int32
			for _, s := range allSides {
				if s != side || own {
					logs = append(logs, [3]int32{8 + s[0], 80 + s[1], 8 + s[2]})
				}
			}
			paleTree(a, parse(t, f, "minecraft:oak_log"), f.Air, logs, nil)
			a.adorn(8, 80, 8, heartState)
			a.grown.mark()
			a.countLeaves()
			a.settle()
			wakes := slices.ContainsFunc(a.Chunks[4].Ticks, func(k Tick) bool { return k.Kind == registry.ID(f.Block(heartState)) })
			if wakes == own {
				t.Errorf("side %v, a log of its own there %v: the heart wakes %v", side, own, wakes)
			}
		}
	}
}

func TestHangingKeepsApart(t *testing.T) {
	f := realFacts(t)
	gold, leaf := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:oak_leaves[persistent=true]")
	for _, c := range []struct{ apart, apartY, room int32 }{{0, 0, 1}, {1, 0, 2}, {2, 0, 1}, {1, 1, 3}} {
		d := &hanging{sideways{single(gold), 0.8, [][3]int32{{0, -1, 0}}}, c.apart, c.apartY, c.room}
		most := 0
		for seed := range int64(60) {
			a := flatArea(f, 60)
			paleTree(a, leaf, leaf, nil, append(beam(3, 80, 8, 9), beam(3, 77, 8, 4)...)) // two blocks of air between the rows
			d.dress(nil, a, random.NewXoroshiro(seed))
			l := a.ofBlock(gold)
			most = max(most, len(l))
			for i, p := range l {
				if p[1] == 79 && p[0] < 7 && c.room > 2 {
					t.Fatalf("%+v: a thing at %v without room", c, p)
				}
				for _, q := range l[:i] {
					if within(p[0]-q[0], c.apart) && within(p[1]-q[1], c.apartY) {
						t.Fatalf("%+v: things at %v and %v", c, p, q)
					}
				}
			}
		}
		if want := map[int32]int{0: 9, 1: 5, 2: 3}[c.apart]; most < want {
			t.Errorf("%+v: never more than %d things", c, most)
		}
	}
}

// TestLitterHeight lays litter around a trunk with soil of its own below it, and around one on moss, which has none: there it lies a block higher.
func TestLitterHeight(t *testing.T) {
	f := realFacts(t)
	log, stone, gold := parse(t, f, "minecraft:oak_log"), parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:gold_block")
	d := &litter{single(gold), 2, 0, 200, f.Blocks(nil)}
	for from, want := range map[int32]int32{59: 60, 60: 61} {
		a := flatArea(f, 60)
		for dx := int32(1); dx <= 2; dx++ { // a step of one block on one side
			for dz := int32(-2); dz <= 2; dz++ {
				a.Set(8+dx, 60, 8+dz, stone)
			}
		}
		var logs [][3]int32
		for y := from; y < 64; y++ {
			logs = append(logs, [3]int32{8, y, 8})
		}
		paleTree(a, log, f.Air, logs, nil)
		d.dress(nil, a, random.NewXoroshiro(4))
		l := a.ofBlock(gold)
		if len(l) < 8 {
			t.Errorf("only %d pieces of litter", len(l))
		}
		for _, p := range l {
			if p[1] != want {
				t.Errorf("the lowest log at %d: litter at %v", from, p)
			}
		}
	}
}

// TestShelvesAboveSoil grows mushrooms on a trunk. They come to the four blocks above its lowest log, which may be soil.
func TestShelvesAboveSoil(t *testing.T) {
	f := realFacts(t)
	log, dirt := parse(t, f, "minecraft:poplar_log"), parse(t, f, "minecraft:dirt")
	book := testBook(t)
	d := book.decorator(json.RawMessage(`{"type":"shelf_mushroom","probability":1.0}`), open(json.RawMessage(`{"type":"tree"}`), "type")).(*shelves)
	heights := map[int32]bool{}
	for seed := range int64(200) {
		a := flatArea(f, 60)
		paleTree(a, log, f.Air, [][3]int32{{8, 60, 8}, {8, 61, 8}, {8, 62, 8}, {8, 63, 8}, {8, 64, 8}, {8, 65, 8}}, nil)
		a.grown.trunk = append(a.grown.trunk[:0], a.grown.logs...)
		if seed%2 == 0 { // the same trunk with its first block as soil
			a.Set(8, 60, 8, dirt)
			a.grown.trunk = a.grown.trunk[1:]
		}
		d.dress(nil, a, random.NewXoroshiro(seed))
		for y := int32(58); y < 68; y++ {
			for _, c := range compass {
				if d.all.Has(a.Get(8+c[0], y, 8+c[1])) {
					heights[y] = true
				}
			}
		}
	}
	if len(heights) != 4 || !heights[61] || !heights[64] {
		t.Errorf("mushrooms at the heights %v, want 61 to 64", heights)
	}
}

func BenchmarkPaleOak(b *testing.B) {
	t, err := realBook(b).Feature(json.RawMessage(`"minecraft:pale_oak_creaking"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 64)
	r := random.NewXoroshiro(1)
	fresh := slices.Clone(a.Chunks[4].States)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if i%16 == 0 {
			b.StopTimer()
			copy(a.Chunks[4].States, fresh)
			for _, c := range a.Chunks {
				c.Ticks = c.Ticks[:0]
			}
			b.StartTimer()
		}
		t.Place(a, r, 8, 64, 8)
	}
}
