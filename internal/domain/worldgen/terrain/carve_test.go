package terrain

import (
	"math/bits"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// chunkAt returns the chunk at cx, cz of a list, or nil.
func chunkAt(list []*oracle.Chunk, cx, cz int32) *oracle.Chunk {
	for _, c := range list {
		if c.X == cx && c.Z == cz {
			return c
		}
	}
	return nil
}

func TestCarve(t *testing.T) {
	w, palette := open(t, "overworld")
	var carvers []*Carver
	for _, id := range []string{"minecraft:cave", "minecraft:cave_extra_underground", "minecraft:canyon"} {
		c, err := w.Carver(id)
		if err != nil {
			t.Fatal(err)
		}
		carvers = append(carvers, c)
	}
	all := func(int32, int32) []*Carver { return carvers }
	var stone uint16
	for i, name := range palette.Names {
		if name == "minecraft:stone" {
			stone = uint16(i)
		}
	}
	d := w.newDigger()
	var total, missing, marked, eligible, kept, low int
	for _, k := range []string{"a", "b", "c", "d"} {
		dir := "out/" + version + "/t/t"
		bare := oracle.Chunks(t, dir+"1-"+k+".bin")
		caves := oracle.Chunks(t, dir+"3-"+k+".bin")
		for _, one := range bare {
			full := chunkAt(caves, one.X, one.Z)
			if full == nil {
				t.Fatalf("t3%s has no chunk at %d %d", k, one.X, one.Z)
			}
			m := d.dig(one.X, one.Z, all)
			for i := range one.States {
				if m.has(i) {
					marked++
					if y := w.Bottom + int32(i>>8); y < -63 {
						low++
					}
					if one.States[i] == stone {
						eligible++
						if full.States[i] == stone {
							kept++
						}
					}
				}
				if one.States[i] != full.States[i] {
					total++
					if !m.has(i) {
						missing++
						if missing < 10 {
							t.Errorf("the block %d %d %d changes and is not in the mask", one.X*16+int32(i&15), w.Bottom+int32(i>>8), one.Z*16+int32(i>>4&15))
						}
					}
				}
			}
		}
	}
	if missing > 0 {
		t.Errorf("%d of the blocks that change are not in the mask", missing)
	}
	if low > 0 {
		t.Errorf("%d of the blocks in the mask are below y = -63", low)
	}
	if kept*100 > 10*eligible { // the water keeps walls around itself
		t.Errorf("%d of the %d masked stones above y = -56 keep a wall, more than 10 of 100", kept, eligible)
	}
	if total <= 20000 {
		t.Errorf("%d blocks of all files together differ, which is too few", total)
	}
	t.Logf("%d blocks differ, %d in the mask, %d of them stone kept by the aquifer of %d eligible", total, marked, kept, eligible)
}

func TestDigAgain(t *testing.T) {
	w, _ := open(t, "overworld")
	var carvers []*Carver
	for _, id := range []string{"minecraft:cave", "minecraft:cave_extra_underground", "minecraft:canyon"} {
		c, err := w.Carver(id)
		if err != nil {
			t.Fatal(err)
		}
		carvers = append(carvers, c)
	}
	all := func(int32, int32) []*Carver { return carvers }
	d := w.newDigger()
	for i := range 3 {
		d.dig(int32(i)*16, 0, all)
	}
	if got := testing.AllocsPerRun(5, func() { d.dig(4096, 6144, all) }); got > 400 { // one small source for each tunnel
		t.Errorf("dig made %v allocations the second time", got)
	}
}

// rawFiles is a Files of one file made in a test.
type rawFiles map[string][]byte

func (f rawFiles) JSON(kind, id string) ([]byte, error) { return f[kind+"/"+id], nil }

func TestCarverUnknown(t *testing.T) {
	w, _ := open(t, "overworld")
	odd := *w
	odd.files = rawFiles{"carver/minecraft:sparkler": []byte(`{"type": "minecraft:sparkler", "probability": 0.1}`)}
	if _, err := odd.Carver("minecraft:sparkler"); err == nil {
		t.Error("a carver of an unknown type is not an error")
	}
}

// TestDigRemembers compares a digger that has met the chunks around before, and knows which of them have something of each cave, with a new one
// for every chunk, which follows all caves until they cannot come back.
func TestDigRemembers(t *testing.T) {
	for name, list := range map[string][]string{"nether": {"nether_cave"}, "overworld": {"cave", "cave_extra_underground", "canyon"}} {
		w, _ := open(t, name)
		var carvers []*Carver
		for _, id := range list {
			c, err := w.Carver("minecraft:" + id)
			if err != nil {
				t.Fatal(err)
			}
			carvers = append(carvers, c)
		}
		all := func(x, z int32) []*Carver { return carvers[:int(x&1)*(len(carvers)-1)+1] } // not the same everywhere
		old := w.newDigger()
		old.bores = old.bores[:200] // so that some are forgotten while they are needed again
		dug, known := 0, 0
		for i := range int32(150) {
			x, z := 500+i%15, -40+i/15
			got, want := old.dig(x, z, all), w.newDigger().dig(x, z, all)
			for k, word := range want.bits {
				if got.bits[k] != word {
					t.Fatalf("%s: chunk %d %d is another one", name, x, z)
				}
				dug += bits.OnesCount64(word)
			}
		}
		for i := range old.begins {
			if old.begins[i].asked == askedOften {
				known++
			}
		}
		if dug < 10000 || known < 50 || old.made < len(old.bores) {
			t.Errorf("%s: %d blocks, %d chunks asked for often, %d bores", name, dug, known, old.made)
		}
	}
}
