package building

// Measured with src/measure/pale_pyr1.py to pale_pyr18.py of the oracle, pale/seek and pale/roof: what stands in the room below the sand was found
// with 1133 pyramids of one seed and foretells every cell and every loot seed of 151 others of 30 seeds. Where a pyramid may begin: 700 chunks at
// the border of those that have one. Not measured: a sea at another height than 63.

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["desert_pyramid"] = readPyramid }

// pyramid is a temple in the desert. Beside its chests it has a room full of sand, some of which hides something.
type pyramid struct {
	temple
	sand, stone, hides uint16
}

type pyramidPiece struct {
	templePiece
	of *pyramid
}

func readPyramid(p *Planner, _ json.RawMessage) (layout, error) {
	l := &pyramid{temple: temple{id: "minecraft:tedp", wide: 21, tall: 15, deep: 21, saves: []string{"hasPlacedChest0", "hasPlacedChest1", "hasPlacedChest2", "hasPlacedChest3"}}}
	shapes, err := p.draw("temples")
	if err != nil {
		return nil, err
	}
	if s := shapes[l.id]; len(s) > 0 {
		l.shape = s[0]
	}
	for name, to := range map[string]*uint16{"sand": &l.sand, "sandstone": &l.stone, "suspicious_sand": &l.hides} {
		if *to, err = p.book.Parse("minecraft:" + name); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// find refuses chunks where the ground at any corner of the building lies below the sea.
func (l *pyramid) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	if s.lowest(s.x<<4, s.z<<4, l.wide, l.deep) < s.SeaLevel {
		return geom.BlockPos{}, nil, false
	}
	return s.center(false), func() []Piece {
		x, z := s.x<<4, s.z<<4
		p := &pyramidPiece{templePiece{of: &l.temple, facing: side(s.r)}, l}
		p.box = Box{x, 64, z, x + l.wide - 1, 64 + l.tall - 1, z + l.deep - 1}
		return []Piece{p}
	}, true
}

// Places of the room, as the building sees them from its near left corner. The roof of the room lies in the lowest layer of the building.
const (
	stairsX, stairsZ = 15, 17 // the first of two blocks beside the stairs, one layer below the roof
	roofX, roofZ     = 14, 11 // the corner of the roof
	roofWide         = 5
	roomDeep         = 3  // layers of sand below the roof
	hidden           = 83 // blocks of sand in them
	fewest, more     = 5, 3
)

const buried = "minecraft:archaeology/desert_pyramid"

// place draws for the room in each chunk that the building touches, also for blocks that lie in another one: first a coin for the two blocks
// beside the stairs, one of which is sand, and then a number for each block of the roof. Both come from the numbers that the chunk shares.
func (p *pyramidPiece) place(j *job) {
	b, ok := p.stand(j)
	if !ok {
		return
	}
	r := j.a.Shared()
	coin := r.Bool()
	for i := range int32(2) {
		s := p.of.stone
		if coin == (i == 0) {
			s = p.of.sand
		}
		x, z := p.spot(stairsX+i, stairsZ)
		j.set(x, b.Y0-1, z, s)
	}
	for dx := range int32(roofWide) {
		for dz := range int32(roofWide) {
			s := p.of.sand
			if r.Float() < 0.33 {
				s = p.of.stone
			}
			x, z := p.spot(roofX+dx, roofZ+dz)
			j.set(x, b.Y0, z, s)
		}
	}
	p.hide(j, b)
}

// spot returns where a place of the building is in the world.
func (p *pyramidPiece) spot(x, z int32) (int32, int32) {
	x, z = spot(int(quarter(p.facing)), p.of.wide, p.of.deep, x, z)
	return p.box.X0 + x, p.box.Z0 + z
}

// hide turns some sand of the room into sand that holds something. Which one depends on nothing but the seed of the world and the place of the
// building: the numbers of its middle shuffle the sand of the room and say how many of the first ones it is, and those of the corner of the roof
// choose one block there.
func (p *pyramidPiece) hide(j *job, b Box) {
	var l [hidden]geom.BlockPos
	n := 0
	mx, mz := p.spot(roofX+roofWide/2, roofZ+roofWide/2)
	for y := b.Y0 - roomDeep; y < b.Y0; y++ {
		for dz := int32(-3); dz <= 3; dz++ {
			for dx := int32(-3); dx <= 3; dx++ {
				square := dx*dx < 9 && dz*dz < 9
				niche := y < b.Y0-1 && dx*dz == 0 // one in the middle of each wall, but not in the highest layer
				if square || niche {
					l[n] = geom.BlockPos{X: mx + dx, Y: y, Z: mz + dz}
					n++
				}
			}
		}
	}
	r := j.belongs(geom.BlockPos{X: b.X0 + p.of.wide/2, Y: b.Y0 + p.of.tall/2, Z: b.Z0 + p.of.deep/2})
	random.Shuffle(r, l[:])
	for _, at := range l[:fewest+r.IntN(more)] {
		p.bury(j, at)
	}
	x, z := p.spot(roofX, roofZ)
	r = j.belongs(geom.BlockPos{X: x, Y: b.Y0, Z: z})
	dx := r.IntN(roofWide)
	x, z = p.spot(roofX+dx, roofZ+r.IntN(roofWide))
	p.bury(j, geom.BlockPos{X: x, Y: b.Y0, Z: z})
}

func (p *pyramidPiece) bury(j *job, at geom.BlockPos) {
	if j.box.has(at.X, at.Y, at.Z) {
		j.a.Set(at.X, at.Y, at.Z, p.of.hides)
		j.fill(at, buried, packed(at))
	}
}

// packed is the number that a place has in saved chunks and in the protocol.
func packed(at geom.BlockPos) int64 {
	return int64(at.X)<<38 | int64(at.Z&0x3FFFFFF)<<12 | int64(at.Y&0xFFF)
}

// belongs returns the random numbers that a place has in this world.
func (j *job) belongs(at geom.BlockPos) *random.Legacy {
	r := j.seededWith(j.a.Seed)
	return j.seededWith(random.BlockSeed(at.X, at.Y, at.Z) ^ r.Long())
}
