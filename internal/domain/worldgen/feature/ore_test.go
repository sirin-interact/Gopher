package feature

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// oreOf reads an ore feature of a size and one target for stone.
func oreOf(tb testing.TB, bk *Book, size int32) Feature {
	tb.Helper()
	f, err := bk.Feature(json.RawMessage(`{"type":"ore","size":` + strconv.Itoa(int(size)) +
		`,"discard_chance_on_air_exposure":0.1,"targets":[{"target":{"predicate_type":"block_match","block":"minecraft:stone"},"state":"minecraft:coal_ore"}]}`))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// roughArea returns an area of stone with dirt in it, open caves and water above the ground, so that blocks beside air are common.
func roughArea(f *Facts) *Area {
	a := flatArea(f, 64)
	stone, _ := f.Parse("minecraft:stone")
	dirt, _ := f.Parse("minecraft:dirt")
	water, _ := f.Parse("minecraft:water")
	seed := uint64(99)
	next := func() uint64 { seed = seed*6364136223846793005 + 1442695040888963407; return seed >> 33 }
	for _, c := range a.Chunks {
		for y := int32(-64); y < 100; y++ {
			for w := range 16 {
				for k := range 16 {
					at := (y+64)<<8 | int32(w)<<4 | int32(k)
					c.States[at] = stone
					if y > 50+int32(next()%20) {
						c.States[at] = f.Air // a cave that is open to the air
					} else if next()%23 == 0 {
						c.States[at] = dirt
					}
				}
			}
		}
		for w := range 16 { // water above the ground of the whole area
			for k := range 16 {
				c.States[(63+64)<<8|w<<4|k] = water
			}
		}
		f.Measure(c, -64)
		a.wake(c)
	}
	return a
}

// copyArea makes another area of the ground of one.
func copyArea(base *Area) *Area {
	var chunks [9]*Chunk
	for i, c := range base.Chunks {
		chunks[i] = &Chunk{X: c.X, Z: c.Z, States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes), Heights: c.Heights, Tiles: slices.Clone(c.Tiles)}
	}
	return NewArea(base.Facts, base.Seed, base.Bottom, base.Top, base.SeaLevel, chunks)
}

// TestOreAgainstSlow places 500 blobs twice, once the quick way and once block by block, and compares them.
func TestOreAgainstSlow(t *testing.T) {
	f := realFacts(t)
	bk := NewBook(f, dataFiles{})
	target := func(kind string) json.RawMessage {
		switch kind {
		case "tag":
			return json.RawMessage(`{"predicate_type":"tag_match","tag":"minecraft:stone_ore_replaceables"}`)
		case "random_block_match":
			return json.RawMessage(`{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.5}`)
		}
		return json.RawMessage(`{"predicate_type":"` + kind + `","block":"minecraft:stone"}`)
	}
	raw := func(size int32, discard float64, kind, state string) json.RawMessage {
		return json.RawMessage(`{"type":"ore","size":` + strconv.Itoa(int(size)) + `,"discard_chance_on_air_exposure":` + strconv.FormatFloat(discard, 'f', -1, 64) +
			`,"targets":[{"target":` + string(target(kind)) + `,"state":"` + state + `"}]}`)
	}
	for _, spec := range []struct {
		size    int32
		discard float64
		target  string
	}{
		{9, 0, "block_match"}, {17, 0, "block_match"}, {33, 0.1, "block_match"}, {64, 0.9, "block_match"}, {4, 1, "tag"}, {17, 0.5, "random_block_match"},
	} {
		feat, err := bk.Feature(raw(spec.size, spec.discard, spec.target, "minecraft:coal_ore"))
		if err != nil {
			t.Fatal(err)
		}
		quiet := *feat.(*ore) // one of its own, or both would be the slow one
		ore := &quiet
		ore.table = nil // the slow way knows no table
		base := roughArea(f)
		for i := range 500 {
			seed := uint64(i)*2654435761 + 7
			x, z := int32(seed%40)-20, int32(seed/7%40)-20
			y := int32(seed>>5%200) - 70
			fast, slow := copyArea(base), copyArea(base)
			if got := feat.Place(fast, random.NewXoroshiro(int64(seed)), x, y, z); got != ore.Place(slow, random.NewXoroshiro(int64(seed)), x, y, z) {
				t.Fatalf("%+v at %d %d %d: %v and %v", spec, x, y, z, got, ore)
			}
			for k := range 9 {
				if !slices.Equal(fast.Chunks[k].States, slow.Chunks[k].States) {
					t.Fatalf("%+v at %d %d %d: chunk %d differs", spec, x, y, z, k)
				}
				if fast.Chunks[k].Heights != slow.Chunks[k].Heights {
					t.Fatalf("%+v at %d %d %d: chunk %d has other heights", spec, x, y, z, k)
				}
				if len(fast.Chunks[k].Tiles) != len(slow.Chunks[k].Tiles) {
					t.Fatalf("%+v at %d %d %d: chunk %d holds %d and %d things", spec, x, y, z, k, len(fast.Chunks[k].Tiles), len(slow.Chunks[k].Tiles))
				}
			}
		}
	}
}

// TestHiddenBalls looks at every block of rows of balls and wants none that lies in a ball which is left out, but in none of the others. It also counts how many are left out.
func TestHiddenBalls(t *testing.T) {
	r := random.NewXoroshiro(3)
	gone, all := 0, 0
	for _, size := range []int{1, 2, 3, 9, 17, 33, 63, 64} {
		for round := range 300 {
			far := float64(round%3) * 15_000_000 // where doubles are coarse
			turn, reach := r.Double()*math.Pi, float64(size)/8
			dx, dz, dy := math.Sin(turn)*reach, math.Cos(turn)*reach, float64(r.IntN(3)-r.IntN(3))
			balls := make([]ball, size)
			for k := range balls {
				at := float64(float32(k) / float32(size))
				balls[k] = ball{far + dx - 2*dx*at, 20 + dy*at, -far + dz - 2*dz*at, ((math.Sin(math.Pi*at)+1)*r.Double()*float64(size)/16 + 1) / 2}
			}
			in := hidden(balls, math.Sqrt(4*dx*dx+4*dz*dz+dy*dy)/float64(size))
			all += size
			for k, c := range balls {
				if in>>k&1 == 0 {
					continue
				}
				gone++
				for x := math.Floor(c.x - c.r); x <= c.x+c.r; x++ {
					for y := math.Floor(c.y - c.r); y <= c.y+c.r; y++ {
						for z := math.Floor(c.z - c.r); z <= c.z+c.r; z++ {
							holds := func(o ball) bool {
								u, v, w := (x+0.5-o.x)/o.r, (y+0.5-o.y)/o.r, (z+0.5-o.z)/o.r
								return u*u+v*v+w*w < 1
							}
							if !holds(c) {
								continue
							}
							found := false
							for i, o := range balls {
								found = found || in>>i&1 == 0 && holds(o)
							}
							if !found {
								t.Fatalf("size %d: a block of ball %d is in no other", size, k)
							}
						}
					}
				}
			}
		}
	}
	if gone < all/2 {
		t.Errorf("only %d of %d balls are left out", gone, all)
	}
}

// TestOreAllocs has every size of a feature place without an allocation.
func TestOreAllocs(t *testing.T) {
	f := realFacts(t)
	bk, a := realBook(t), roughArea(f)
	w := random.NewXoroshiro(5)
	for _, size := range []int32{4, 9, 17, 33, 64} {
		for _, y := range []int32{64, -64, 300} {
			for _, discard := range []float64{0, 0.2, 1} {
				feat, err := bk.Feature(json.RawMessage(`{"type":"ore","size":` + strconv.Itoa(int(size)) +
					`,"discard_chance_on_air_exposure":` + strconv.FormatFloat(discard, 'f', -1, 64) +
					`,"targets":[{"target":{"predicate_type":"block_match","block":"minecraft:stone"},"state":"minecraft:coal_ore"}]}`))
				if err != nil {
					t.Fatal(err)
				}
				for _, feat.(*ore).old = range []bool{false, true} {
					feat.Place(a, w, 8, y, 8) // to warm the scratch of the Area up
					if n := testing.AllocsPerRun(200, func() { feat.Place(a, w, 8, y, 8) }); n != 0 {
						t.Errorf("size %d at %d with %v, %v: %v allocations per place", size, y, discard, feat.(*ore).old, n)
					}
				}
			}
		}
	}
}

// BenchmarkOre measures one blob of every size in the ground, and a size 33 far above it.
func BenchmarkOre(b *testing.B) {
	bk, f, air := realBook(b), flatArea(realFacts(b), 64), flatArea(realFacts(b), 64)
	w := random.NewXoroshiro(5)
	for _, size := range []int32{4, 9, 17, 33, 64} {
		size := size
		b.Run(strconv.Itoa(int(size)), func(b *testing.B) {
			feature := oreOf(b, bk, size)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				feature.Place(f, w, 8, 64, 8)
			}
		})
	}
	b.Run("33-air", func(b *testing.B) {
		feature := oreOf(b, bk, 33)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			feature.Place(air, w, 8, 300, 8)
		}
	})
}

// TestOreByBall puts veins into solid rock, where the order of the blocks does not matter, in the way of the versions before 26.4 and in that of today.
func TestOreByBall(t *testing.T) {
	f, book := realFacts(t), realBook(t)
	for _, size := range []string{"3", "8", "17", "33", "64"} {
		feat, err := book.Feature(json.RawMessage(`{"type":"ore","size":` + size + `,"discard_chance_on_air_exposure":0.5,"targets":[{"target":{"predicate_type":"block_match","block":"minecraft:stone"},"state":"minecraft:coal_ore"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		old := *feat.(*ore)
		old.old = true
		for seed := range int64(40) {
			a, b := flatArea(f, 200), flatArea(f, 200)
			feat.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
			old.Place(b, random.NewXoroshiro(seed), 8, 60, 8)
			for i := range a.Chunks {
				if !slices.Equal(a.Chunks[i].States, b.Chunks[i].States) {
					t.Fatalf("a vein of the size %s with the seed %d is another one in chunk %d", size, seed, i)
				}
			}
		}
	}
}
