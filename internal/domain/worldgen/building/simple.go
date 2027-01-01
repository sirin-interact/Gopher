package building

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	fixed := func(l layout) func(*Planner, json.RawMessage) (layout, error) {
		return func(*Planner, json.RawMessage) (layout, error) { return l, nil }
	}
	drawn := func(t temple) func(*Planner, json.RawMessage) (layout, error) {
		return func(p *Planner, _ json.RawMessage) (layout, error) {
			shapes, err := p.draw("temples")
			if l := shapes[t.id]; len(l) > 0 {
				t.shape = l[0]
			}
			return t, err
		}
	}
	layouts["buried_treasure"] = fixed(treasure{})
	layouts["swamp_hut"] = drawn(temple{id: "minecraft:tesh", wide: 7, tall: 7, deep: 9, saves: []string{"Witch", "Cat"}})
	layouts["desert_pyramid"] = drawn(temple{id: "minecraft:tedp", wide: 21, tall: 15, deep: 21, dry: true, saves: []string{"hasPlacedChest0", "hasPlacedChest1", "hasPlacedChest2", "hasPlacedChest3"}})
	layouts["jungle_temple"] = drawn(temple{id: "minecraft:tejp", wide: 12, tall: 10, deep: 15, dry: true, saves: []string{"placedMainChest", "placedHiddenChest", "placedTrap1", "placedTrap2"}})
	layouts["nether_fossil"] = readFossil
	layouts["ocean_monument"] = readMonument
}

// center returns the place on top of the middle of the chunk, where most structures ask for their biome.
func (s *site) center(floor bool) geom.BlockPos {
	x, z := s.x<<4+8, s.z<<4+8
	return geom.BlockPos{X: x, Y: s.land.Free(x, z, floor) - 1, Z: z}
}

// lowest returns the lowest ground at the corners of a rectangle.
func (s *site) lowest(x, z, wide, deep int32) int32 {
	l := s.land
	return min(l.Free(x, z, false), l.Free(x, z+deep, false), l.Free(x+wide, z, false), l.Free(x+wide, z+deep, false)) - 1
}

func (s *site) corner(y int32) geom.BlockPos { return geom.BlockPos{X: s.x << 4, Y: y, Z: s.z << 4} }

// side draws one of the horizontal directions, clockwise from north.
func side(r random.Source) geom.Face {
	return [4]geom.Face{geom.North, geom.East, geom.South, geom.West}[r.IntN(4)]
}

// quarter is a horizontal direction as pieces save it.
func quarter(f geom.Face) int32 { return [6]int32{0, 0, 2, 0, 1, 3}[f] }

// chooser reads the files of which one is taken.
func (p *Planner) files(prefix string, names ...string) ([]*template, error) {
	var l []*template
	for _, n := range names {
		t, err := p.template(prefix + n)
		if err != nil {
			return nil, err
		}
		l = append(l, t)
	}
	return l, nil
}

func count(prefix string, n int) (l []string) {
	for i := range n {
		l = append(l, prefix+strconv.Itoa(i+1))
	}
	return l
}

// treasure is a chest in the ground of a beach.
type treasure struct{}

type treasurePiece struct{ at geom.BlockPos }

func (p treasurePiece) Box() Box { return Box{p.at.X, p.at.Y, p.at.Z, p.at.X, p.at.Y, p.at.Z} }

func (p treasurePiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:btp").Put("BB", p.Box().save()).Put("O", int32(-1)).Put("GD", int32(0))
}

func (treasure) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.center(true), func() []Piece { return []Piece{treasurePiece{geom.BlockPos{X: s.x<<4 + 9, Y: 90, Z: s.z<<4 + 9}}} }, true
}

// temple is one building of a fixed size.
type temple struct {
	id               string
	wide, tall, deep int32
	dry              bool // not where a corner would be under water
	saves            []string
	shape            *shape // or nil when its blocks are not known
}

type templePiece struct {
	of     *temple
	box    Box
	facing geom.Face
	settled
}

func (p *templePiece) Box() Box { return p.box }

// place finds the height once, from the ground where the building is met first.
func (p *templePiece) place(j *job) {
	s := p.of.shape
	if s == nil {
		return
	}
	b := p.box
	y := p.settled.at(func() int32 {
		sum, n, lowest := int32(0), int32(0), j.a.Top
		for z := b.Z0; z <= b.Z1; z++ {
			for x := b.X0; x <= b.X1; x++ {
				h := j.a.Height(feature.Blocking, x, z)
				sum, n, lowest = sum+h, n+1, min(lowest, h)
			}
		}
		if s.settle.mean {
			return int32(math.Floor(float64(sum) / float64(n)))
		}
		if s.settle.deeper > 1 {
			lowest -= j.r.IntN(s.settle.deeper)
		}
		return lowest
	})
	d := drawn{hall: &hall{id: p.of.id, box: b.move(0, y-b.Y0, 0), facing: p.facing}, shape: s, way: quarter(p.facing)}
	d.place(j)
}

func (p *templePiece) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("id", p.of.id).Put("BB", p.box.save()).Put("O", quarter(p.facing)).Put("GD", int32(0)).
		Put("Width", p.of.wide).Put("Height", p.of.tall).Put("Depth", p.of.deep).Put("HPos", int32(-1))
	for _, n := range p.of.saves {
		c.Put(n, int8(0))
	}
	return c
}

func (t temple) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	if t.dry && s.lowest(s.x<<4, s.z<<4, t.wide, t.deep) < s.SeaLevel {
		return geom.BlockPos{}, nil, false
	}
	return s.center(false), func() []Piece {
		p := &templePiece{of: &t, facing: side(s.r)}
		x, z, wide, deep := s.x<<4, s.z<<4, t.wide, t.deep
		if p.facing >= geom.West {
			wide, deep = deep, wide
		}
		p.box = Box{x, 64, z, x + wide - 1, 64 + t.tall - 1, z + deep - 1}
		return []Piece{p}
	}, true
}

type fossil struct {
	height height
	files  []*template
}

func readFossil(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct{ Height json.RawMessage }
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	h, err := readHeight(f.Height)
	if err != nil {
		return nil, err
	}
	l, err := p.files("minecraft:nether_fossils/", count("fossil_", 14)...)
	return &fossil{h, l}, err
}

func (f *fossil) find(s *site) (at geom.BlockPos, build func() []Piece, ok bool) {
	at = s.corner(0)
	at.X += s.r.IntN(16)
	at.Z += s.r.IntN(16)
	at.Y = f.height.draw(s.r, s.Bottom, s.Bottom+s.Deep)
	for ; at.Y > s.SeaLevel; at.Y-- {
		if s.land.At(at.X, at.Y, at.Z) == Air && s.land.At(at.X, at.Y-1, at.Z) == Ground {
			at.Y--
			break
		}
	}
	if at.Y <= s.SeaLevel {
		return at, nil, false
	}
	return at, func() []Piece {
		turn := structure.Turn(s.r.IntN(4))
		t := f.files[s.r.IntN(int32(len(f.files)))]
		return []Piece{&filePiece{posture: posture{Pose: structure.Pose{Turn: turn}}, kind: "minecraft:nefos", name: t.id, t: t, at: at, more: []field{{"Rot", turnNames[turn]}}}}
	}, true
}

type monument struct{ around []bool }

type monumentPiece struct {
	box    Box
	facing geom.Face
}

func (p *monumentPiece) Box() Box { return p.box }

func (p *monumentPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:omb").Put("BB", p.box.save()).Put("O", quarter(p.facing)).Put("GD", int32(0))
}

func readMonument(p *Planner, _ json.RawMessage) (layout, error) {
	of, err := p.biomes(json.RawMessage(`"#minecraft:required_ocean_monument_surrounding"`))
	return &monument{of}, err
}

func (m *monument) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	const reach = 29
	x, z := s.x<<4+9, s.z<<4+9
	for i := (x - reach) >> 2; i <= (x+reach)>>2; i++ {
		for k := (z - reach) >> 2; k <= (z+reach)>>2; k++ {
			for y := (s.SeaLevel - reach) >> 2; y <= (s.SeaLevel+reach)>>2; y++ {
				if !m.around[s.land.Biome(i, y, k)] {
					return geom.BlockPos{}, nil, false
				}
			}
		}
	}
	return s.center(true), func() []Piece {
		x, z := s.x<<4-reach, s.z<<4-reach
		return []Piece{&monumentPiece{Box{x, 39, z, x + 57, 61, z + 57}, side(s.r)}}
	}, true
}
