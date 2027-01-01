package climate

import (
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Apart finds biomes as the versions before 26.4 do. There every chunk looks up its own cells only, one section of 16 blocks after the other from below, in each by x, then y, then z,
// and takes those around it from its neighbours. That decides between equally near biomes. TestParting has the chunks in which other orders find others: of 660 such cells of 26.3 and
// 591 of 26.2 this one has none wrong, and the next best 69 and 64.
type Apart struct {
	*Points

	kept [apartWide * apartWide]atomic.Pointer[apartCells] // neighbours ask for the same ones
}

const apartWide = 64 // chunks in each direction

// apartCells are the biomes of one chunk, by x, z and y.
type apartCells struct {
	cx, cz int32
	biomes []uint16
}

// Cells writes the biomes of a chunk and of the two cells around it, by Index.
func (p *Apart) Cells(c *density.Context, cx, cz, bottom, height int32, out []uint16) {
	tall := height >> 2
	for i := int32(-1); i <= 1; i++ {
		for k := int32(-1); k <= 1; k++ {
			of := p.chunk(c, cx+i, cz+k, bottom, tall)
			for x := max(i*4, -Around); x < min(i*4+4, 4+Around); x++ {
				for z := max(k*4, -Around); z < min(k*4+4, 4+Around); z++ {
					copy(out[Index(x+Around, 0, z+Around, height):][:tall], of[((x&3)<<2|z&3)*tall:])
				}
			}
		}
	}
}

func (p *Apart) chunk(c *density.Context, cx, cz, bottom, tall int32) []uint16 {
	at := &p.kept[cx&(apartWide-1)*apartWide+cz&(apartWide-1)]
	if k := at.Load(); k != nil && k.cx == cx && k.cz == cz {
		return k.biomes
	}
	k := &apartCells{cx, cz, make([]uint16, 16*tall)}
	p.look(c, noise.Volume{X: cx << 4, Y: bottom, Z: cz << 4, SX: 4, SY: tall, SZ: 4, DX: 4, DY: 4, DZ: 4}, 4, k.biomes)
	at.Store(k)
	return k.biomes
}
