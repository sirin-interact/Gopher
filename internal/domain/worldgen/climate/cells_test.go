package climate

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
)

// TestEquallyNear looks at cells that lie between two biomes, which only the order of the searches decides. The depth falls with the height, and one height is as far from
// the biome above as from the one below.
func TestEquallyNear(t *testing.T) {
	const bottom, height, above, below = -16, 64, 7, 9
	b := density.NewBuilder(density.Config{})
	ramp, err := b.Function([]byte(`{"type":"gradient","axis":"y","from_coordinate":-16,"to_coordinate":48,"from_value":1,"to_value":0}`))
	if err != nil {
		t.Fatal(err)
	}
	zero, err := b.Function([]byte(`0.0`))
	if err != nil {
		t.Fatal(err)
	}
	for between := int32(1); between < 15; between++ { // the height of the cells in question, in cells from the lowest
		t.Run(fmt.Sprint(between), func(t *testing.T) {
			v := quantize(ramp.At(0, bottom+between<<2, 0))
			points := []Point{{}, {}}
			for i := range points {
				for k := range 6 {
					points[i].Min[k], points[i].Max[k] = -1, 1
				}
			}
			points[0].Min[depth], points[0].Max[depth] = -1, v-49 // the biome above ends 50 before, as the last number of a span does not belong to it
			points[1].Min[depth], points[1].Max[depth] = v+50, 20000
			p := NewPoints([6]*density.Function{zero, zero, zero, zero, ramp, zero}, points, []uint16{above, below})
			out := make([]uint16, Size(height))
			for range 2 { // the second time from what is kept
				var c density.Context
				p.Cells(&c, 5, -3, bottom, height, out)
				for x := range int32(wide) {
					for z := range int32(wide) {
						for y := range int32(height / 4) {
							want := uint16(above)
							switch {
							case y < between:
								want = below
							case y > between: // the biome above
							case y&3 > 0 || (x-Around)&3 == 0:
								want = below // the cell before is in the layer below, at the end of a section if need be
							} // else it is the highest of the section beside
							if got := out[Index(x, y, z, height)]; got != want {
								t.Fatalf("the cell %d %d %d has the biome %d, want %d", x, y, z, got, want)
							}
						}
					}
				}
			}
			if n := testing.AllocsPerRun(20, func() {
				var c density.Context
				p.Cells(&c, 5, -3, bottom, height, out)
			}); n != 0 {
				t.Errorf("cells that are kept take %v allocations", n)
			}
		})
	}
}
