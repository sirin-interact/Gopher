package world

import "math/bits"

const wordsPerMap = 52 // with 12 bits for each of 256 entries

// kept lists the maps of a finished chunk in the order of Column.Heights, and placeOf has the place of each type in it.
var (
	kept    = [...]uint8{WorldSurface, OceanFloor, MotionBlocking, MotionBlockingNoLeaves}
	placeOf = [8]uint8{WorldSurface: 0, OceanFloor: 1, MotionBlocking: 2, MotionBlockingNoLeaves: 3}
)

// heightLayout tells where the entries of a packed height map are.
type heightLayout struct {
	word, shift [256]uint8
	mask        uint64
	words       int
}

func newHeightLayout(height int32) *heightLayout {
	width := bits.Len32(uint32(height))
	per := 64 / width
	l := &heightLayout{mask: 1<<width - 1, words: (256 + per - 1) / per}
	for i := range 256 {
		l.word[i], l.shift[i] = uint8(i/per), uint8(i%per*width)
	}
	return l
}

func (l *heightLayout) get(m *[wordsPerMap]uint64, i uint8) int32 {
	return int32(m[l.word[i]] >> (l.shift[i] & 63) & l.mask)
}

func (l *heightLayout) set(m *[wordsPerMap]uint64, i uint8, v int32) {
	w, shift := &m[l.word[i]], l.shift[i]&63
	*w = *w&^(l.mask<<shift) | uint64(v)<<shift
}

func flat(x, z int32) uint8 { return uint8(z&15<<4 | x&15) }

// HeightMap returns the packed map of a type that finished chunks have. Behind the words that HeightWords returns it is zero.
func (c *Column) HeightMap(kind uint8) *[wordsPerMap]uint64 { return &c.Heights[placeOf[kind&7]&3] }

// Height returns the y of the first block above everything the map counts.
func (c *Column) Height(kind uint8, x, z int32) int32 {
	return c.Dim.MinY + c.Dim.mem.heights.get(c.HeightMap(kind), flat(x, z))
}

// HeightWords returns the packed map in the form used on disk and on the wire.
func (c *Column) HeightWords(kind uint8) []uint64 {
	return c.HeightMap(kind)[:c.Dim.mem.heights.words]
}

// raiseOrLower follows one block change in the maps whose bit differs between the traits of the old and new state.
func (c *Column) raiseOrLower(x, rel, z int32, differ, now uint8) {
	l, i := c.Dim.mem.heights, flat(x, z)
	if rel+1 < min(l.get(c.HeightMap(OceanFloor), i), l.get(c.HeightMap(MotionBlockingNoLeaves), i)) {
		return // the other two maps are never lower
	}
	for ; differ != 0; differ &= differ - 1 {
		kind := bits.TrailingZeros8(differ)
		m := c.HeightMap(uint8(kind))
		top := l.get(m, i)
		if now>>kind&1 != 0 {
			if rel >= top {
				l.set(m, i, rel+1)
			}
		} else if rel == top-1 {
			l.set(m, i, c.scanDown(kind, x, rel, z))
		}
	}
}

func (c *Column) scanDown(kind int, x, rel, z int32) int32 {
	m := &c.Dim.mem
	for rel > 0 {
		s := &c.Sec[(rel-1)>>4+1]
		if s.NonAir == 0 {
			rel = (rel - 1) &^ 15
			continue
		}
		if m.states.traits[s.get(m, cell(x, rel-1, z))]>>kind&1 != 0 {
			return rel
		}
		rel--
	}
	return 0
}

// BuildHeights computes the maps of a finished chunk from its blocks.
func (c *Column) BuildHeights() {
	m := &c.Dim.mem
	sc := scratches.Get().(*scratch)
	defer scratches.Put(sc)
	c.Heights = [len(kept)][wordsPerMap]uint64{}
	var open [len(kept)][256]bool
	var left [len(kept)]int
	for k := range kept {
		left[k] = 256
		for i := range open[k] {
			open[k][i] = true
		}
	}
	for i := len(c.Sec) - 2; i >= 1 && left != [len(kept)]int{}; i-- {
		s := &c.Sec[i]
		if s.NonAir == 0 {
			continue
		}
		s.blocks(m).Unpack(sc.cells[:])
		for y := int32(15); y >= 0; y-- {
			layer := sc.cells[y<<8 : y<<8+256]
			for j, v := range layer {
				t := m.states.traits[v]
				if t&heightTypes == 0 {
					continue
				}
				for k, kind := range kept {
					if open[k][j] && t>>kind&1 != 0 {
						open[k][j] = false
						left[k]--
						m.heights.set(&c.Heights[k], uint8(j), int32(i-1)<<4+y+1)
					}
				}
			}
		}
	}
}
