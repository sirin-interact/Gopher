package world

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	hard  = stone  // stands for bedrock
	plain = leaves // and for what takes its place
)

func TestLevelBedrock(t *testing.T) {
	w, _ := testWorld(t, 16)
	r := seeded(5, 0)
	for _, c := range []struct {
		name  string
		roof  int32 // the layer of it, 0 for none
		floor bool
	}{{"overworld", 0, true}, {"nether", 127, true}, {"a roof at the start of a section", 130, true}, {"the end", 0, false}} {
		made := w.Dim.NewColumn(geom.ChunkPos{})
		var cells [16][Volume]uint16
		want := map[geom.BlockPos]registry.State{}
		put := func(x, y, z int32, s registry.State) { cells[y>>4][y&15<<8|z<<4|x] = uint16(s) }
		for x := range int32(16) {
			for z := range int32(16) {
				for y := range max(c.roof+1, 40) {
					rough := min(y, max(c.roof-y, 0))
					if c.roof == 0 {
						rough = y
					}
					s, after := registry.State(cobweb), registry.State(cobweb)
					switch {
					case !c.floor:
						if y == 20 { // somebody's own
							s, after = hard, hard
						}
					case rough == 0:
						s, after = hard, hard
					case rough < 5 && r.IntN(5) >= int(rough):
						s, after = hard, plain
					}
					put(x, y, z, s)
					want[geom.BlockPos{X: x, Y: w.Dim.MinY + y, Z: z}] = after
				}
			}
		}
		for i := range cells {
			must(t, made.Fill(i+1, &cells[i]))
		}
		must(t, made.LevelBedrock(hard, plain))
		wrong := 0
		for x := range int32(16) {
			for z := range int32(16) {
				for y := w.Dim.MinY; y < w.Dim.MinY+256; y++ {
					if made.Get(x, y, z) != want[geom.BlockPos{X: x, Y: y, Z: z}] {
						wrong++
					}
				}
			}
		}
		if wrong > 0 {
			t.Errorf("%s: %d blocks are wrong", c.name, wrong)
		}
		made.Release()
	}
}
