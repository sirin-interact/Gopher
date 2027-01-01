package feature

// Measured with src/measure/e_isle1.py, e_isle2.py and e_misc2.py of the oracle: 484 small islands in the air and 256 among 30 kinds of blocks, which
// they replace. At both ends of the world what is outside is left out.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["end_island"] = (*Book).smallIsland }

// A small island is a pile of round layers, each smaller than the one above it. There are eleven sizes of them, which are numbered from 2 to 12: the
// widest is 13 blocks wide. An island begins with 8, 10 or 12, and each next layer is one or three numbers smaller.
const (
	islandLeast = 2
	islandMost  = 12
)

// inIslandLayer reports whether the layer of a size has the block that is so far from its middle.
func inIslandLayer(size, dx, dz int32) bool {
	return max(dx, -dx, dz, -dz) <= (size+1)/2 && 4*(dx*dx+dz*dz) <= (size+2)*(size+2)
}

type smallIsland struct {
	stone   State
	columns []islandColumn
}

// islandColumn is a column of an island: the layers of this size and above have it.
type islandColumn struct{ dx, dz, least int32 }

func (b *Book) smallIsland(o *object) (Feature, error) {
	f := &smallIsland{stone: o.parse(b, "minecraft:end_stone")}
	const reach = (islandMost + 1) / 2
	for dz := int32(-reach); dz <= reach; dz++ {
		for dx := int32(-reach); dx <= reach; dx++ {
			for size := int32(islandLeast); size <= islandMost; size++ {
				if inIslandLayer(size, dx, dz) {
					f.columns = append(f.columns, islandColumn{dx, dz, size})
					break
				}
			}
		}
	}
	return f, o.end()
}

func (f *smallIsland) Place(a *Area, r random.Source, x, y, z int32) bool {
	var deep [islandMost + 1]int32 // how many layers are of a size or above
	for size := r.IntN(3)*2 + 8; size >= islandLeast; size -= r.IntN(2)*2 + 1 {
		for i := int32(islandLeast); i <= size; i++ {
			deep[i]++
		}
	}
	for _, c := range f.columns {
		a.Stack(x+c.dx, z+c.dz, y+1-deep[c.least], y+1, f.stone)
	}
	return true
}
