package feature

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const hay = `{"type":"block_pile","state_provider":{"type":"rotated","state":{"id":"minecraft:hay_block","properties":{"axis":"y"}}}}`

func pileOf(tb testing.TB, raw string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(raw))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// Four piles that the game left on a flat ground (world lab_jigpileh of the oracle), with the seed of their numbers. Each layer is written from
// the north to the south, and a letter is the axis of the hay.
func TestPilesOfTheGame(t *testing.T) {
	f := realFacts(t)
	letter := map[State]string{f.Air: "."}
	for _, axis := range []string{"x", "y", "z"} {
		letter[parse(t, f, "minecraft:hay_block[axis="+axis+"]")] = axis
	}
	p := pileOf(t, hay)
	for _, c := range []struct {
		seed   int64
		layers [2]string
	}{
		{91234, [2]string{".y...../..y..../..x.z../..xx.../..yx.z./....y../.......", "......./......./..z.x../...y.../..yx.../....x../......."}},
		{4628630362816626610, [2]string{"......./......./z..z.../..yz.../..xx..x/...x.z./.......", "......./......./...x.../...y.../..y..../......./......."}},
		{-9189483348076385086, [2]string{"......./..x..../..z.y../....yz./..y..../...z.../.......", "......./......./..y..../....yx./......./...z.../......."}},
		{67777377556690594, [2]string{"......./..zzy../..x.z../.y.yz../..zzz../....x../.......", "......./......./..z.z../......./..zzy../......./......."}},
	} {
		a, r := flatArea(f, 70), random.NewWorldGen(random.NewXoroshiro(0))
		r.SetSeed(c.seed)
		p.Place(a, r, 8, 70, 8)
		for y, want := range c.layers {
			var rows []string
			for z := int32(-3); z <= 3; z++ {
				row := ""
				for x := int32(-3); x <= 3; x++ {
					row += letter[a.Get(8+x, 70+int32(y), 8+z)]
				}
				rows = append(rows, row)
			}
			if got := strings.Join(rows, "/"); got != want {
				t.Errorf("seed %d, layer %d is\n%s, want\n%s", c.seed, y, got, want)
			}
		}
	}
}

// A pile lies on what has a whole upper side, and on a path only here and there. It replaces nothing but air.
func TestPileNeedsGround(t *testing.T) {
	f := realFacts(t)
	p := pileOf(t, `{"type":"block_pile","state_provider":"minecraft:melon"}`)
	melon := parse(t, f, "minecraft:melon")
	count := func(ground, there string) int {
		n := 0
		for seed := range int64(20) {
			a := flatArea(f, 69)
			for x := int32(0); x < 16; x++ {
				for z := int32(0); z < 16; z++ {
					a.Set(x, 69, z, parse(t, f, "minecraft:"+ground))
					if there != "" {
						a.Set(x, 70, z, parse(t, f, "minecraft:"+there))
					}
				}
			}
			p.Place(a, random.NewXoroshiro(seed), 8, 70, 8)
			n += len(a.ofBlock(melon))
		}
		return n
	}
	whole := count("stone", "")
	if whole < 150 {
		t.Fatalf("20 piles on stone have %d blocks", whole)
	}
	for _, good := range []string{"glass", "ice", "soul_sand", "honey_block", "mud", "snow[layers=8]", "sand"} {
		if n := count(good, ""); n != whole {
			t.Errorf("%d blocks on %s, want %d as on stone", n, good, whole)
		}
	}
	for _, bad := range []string{"oak_leaves", "oak_slab[type=bottom]", "snow[layers=1]", "cactus", "water[level=0]", "short_grass"} {
		if n := count(bad, ""); n != 0 {
			t.Errorf("%d blocks on %s", n, bad)
		}
	}
	if n := count("dirt_path", ""); n < whole/5 || n > whole*3/5 {
		t.Errorf("%d blocks on paths, and %d on stone", n, whole)
	}
	if n := count("stone", "water[level=0]"); n != 0 {
		t.Errorf("%d blocks in the place of water", n)
	}
}

func TestPileRefusesWhatWasNotMeasured(t *testing.T) {
	_, err := testBook(t).Feature(json.RawMessage(`{"type":"block_pile","state_provider":{"type":"rotated","state":{"id":"minecraft:furnace"}}}`))
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("a furnace that is turned at random: %v", err)
	}
}

func TestPileTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	p, a, r := pileOf(t, hay), flatArea(f, 70), random.NewXoroshiro(3)
	p.Place(a, r, 8, 70, 8)
	if n := testing.AllocsPerRun(50, func() { p.Place(a, r, 8, 70, 8) }); n != 0 {
		t.Errorf("a pile takes %v pieces of memory", n)
	}
}

func BenchmarkPile(b *testing.B) {
	f := realFacts(b)
	p, a, r := pileOf(b, hay), flatArea(f, 70), random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		p.Place(a, r, 8, 70, 8)
	}
}
