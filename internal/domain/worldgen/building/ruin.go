package building

// Ocean ruins, measured with src/measure/tem_oce*.py of the oracle.
//   - The start (tem_oce1.py to tem_oce4.py): 2 781 of 2 781 starts of six seeds are the same to the last piece. The biome counts one below the
//     free height of the sea floor in the middle of the chunk: 0 of 40 000 chunks otherwise (tem_oce22.py), and a chance that is hit exactly
//     is a yes (tem_ties2.py).
//   - The height (tem_oce6.py, tem_ocelib.py): in worlds of hills 208 695 changed blocks of small and large, warm and cold ruins, 0 otherwise. One
//     column more or less that has to be deep gives a thousand errors. What a ruin sinks through was asked for every block (tem_every.py).
//   - Special sand (tem_oce12.py, tem_oce14.py, tem_oce15.py), loot and mobs (tem_oce10.py, tem_oce23.py).

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

func init() { layouts["ocean_ruin"] = readRuins }

// ruins are the buildings below the sea: one alone, or a large one with others around it.
type ruins struct {
	climate      string // as it is saved
	large, crowd float32
	small, big   []ruinKind
	treasure     some // the sand or gravel that hides something
}

// ruinKind is one building: the files that are put over each other.
type ruinKind []ruinLayer

// ruinLayer is a file with the chance that each of its blocks comes.
type ruinLayer struct {
	sheet  *sheet
	chance float32
}

// span is a number of values that follow each other.
type span struct{ first, many int32 }

// around are the places where a small ruin may stand beside a large one, counted from the lowest corner of that, in x and in z.
var around = [8][2]span{
	{{-15, 8}, {17, 7}}, {{-15, 8}, {1, 7}}, {{-15, 8}, {-12, 5}}, {{1, 7}, {17, 7}},
	{{1, 7}, {-12, 3}}, {{17, 7}, {19, 6}}, {{17, 7}, {1, 7}}, {{17, 7}, {-12, 5}},
}

const (
	ruinHeight = 90 // at which every ruin begins. It finds its own in each chunk
	deepBelow  = 3  // so far below its place a column has to be for a ruin to sink
)

func readRuins(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Climate string  `json:"biome_temp"`
		Cluster float32 `json:"cluster_probability"`
		Large   float32 `json:"large_probability"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	u := &ruins{large: f.Large, crowd: f.Cluster}
	var layers []string
	var bigNumbers [4]int
	var from string
	switch f.Climate {
	case "warm":
		u.climate, layers, bigNumbers, from = "WARM", []string{"warm"}, [4]int{4, 5, 6, 7}, "sand"
	case "cold":
		u.climate, layers, bigNumbers, from = "COLD", []string{"brick", "cracked", "mossy"}, [4]int{1, 2, 3, 8}, "gravel"
	default:
		return nil, fmt.Errorf("%w: a ruin for %q", ErrUnsupported, f.Climate)
	}
	var err error
	if u.treasure.from, err = p.Book.Named(from); err != nil {
		return nil, err
	}
	if u.treasure.to, err = p.Book.Parse("minecraft:suspicious_" + from); err != nil {
		return nil, err
	}
	u.treasure.most, u.treasure.loot = 5, "minecraft:archaeology/ocean_ruin_"+f.Climate
	absent, err := p.Book.Named("air", "structure_block")
	if err != nil {
		return nil, err
	}
	read := func(prefix string, number int, first float32) (ruinKind, error) {
		var k ruinKind
		for i, l := range layers {
			t, err := p.template("minecraft:underwater_ruin/" + prefix + l + "_" + strconv.Itoa(number))
			if err != nil {
				return nil, err
			}
			k = append(k, ruinLayer{p.sheet(t, absent), [3]float32{first, 0.7, 0.5}[i]})
		}
		return k, nil
	}
	for n := 1; n <= 8; n++ {
		k, err := read("", n, 0.8)
		if err != nil {
			return nil, err
		}
		u.small = append(u.small, k)
	}
	for _, n := range bigNumbers {
		k, err := read("big_", n, 0.9)
		if err != nil {
			return nil, err
		}
		u.big = append(u.big, k)
	}
	return u, nil
}

func (u *ruins) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.seaFloor(), func() []Piece {
		r := s.r
		var l []Piece
		add := func(kinds []ruinKind, at geom.BlockPos, turn structure.Turn, large bool) {
			for _, k := range kinds[r.IntN(int32(len(kinds)))] {
				l = append(l, &ruinPiece{of: u, ruinLayer: k, at: at, turn: turn, large: large, box: k.sheet.t.box(turn, at)})
			}
		}
		at, turn := geom.BlockPos{X: s.x << 4, Y: ruinHeight, Z: s.z << 4}, structure.Turn(r.IntN(4))
		if r.Float() > u.large {
			add(u.small, at, turn, false)
			return l
		}
		add(u.big, at, turn, true)
		if r.Float() > u.crowd {
			return l
		}
		first := l[0].Box()
		var free []geom.BlockPos
		for _, p := range around {
			x := first.X0 + p[0].first + r.IntN(p[0].many)
			free = append(free, geom.BlockPos{X: x, Y: ruinHeight, Z: first.Z0 + p[1].first + r.IntN(p[1].many)})
		}
		for range 4 + r.IntN(5) {
			i := r.IntN(int32(len(free)))
			at := free[i]
			free = append(free[:i], free[i+1:]...)
			turn := structure.Turn(r.IntN(4))
			// One that would stand in the large ruin is left out, but it may stand in another small one.
			if (posture{Pose: turned(turn)}).box(geom.BlockPos{X: 6, Y: 7, Z: 7}, at).meets(first) {
				continue
			}
			add(u.small, at, turn, false)
		}
		return l
	}, true
}

// seaFloor returns the highest block of the ground in the middle of the chunk.
func (s *site) seaFloor() geom.BlockPos {
	x, z := s.x<<4+8, s.z<<4+8
	return geom.BlockPos{X: x, Y: s.land.Free(x, z, true) - 1, Z: z}
}

// ruinPiece is one file of a ruin.
type ruinPiece struct {
	ruinLayer
	of    *ruins
	at    geom.BlockPos
	turn  structure.Turn
	large bool
	box   Box
}

func (p *ruinPiece) Box() Box { return p.box }

func (p *ruinPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:orp").Put("BB", p.box.save()).Put("O", int32(2)).Put("GD", int32(0)).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", p.sheet.t.id).
		Put("Rot", turnNames[p.turn]).Put("Integrity", p.chance).Put("BiomeType", p.of.climate).Put("IsLarge", flag(p.large))
}

func (p *ruinPiece) place(j *job) {
	// Each chunk looks for the height again, so a ruin may lie deeper in a chunk that comes later.
	at := geom.BlockPos{X: p.at.X, Y: p.rest(j), Z: p.at.Z}
	j.press(p.sheet, posture{Pose: turned(p.turn)}, at, p.chance, &p.of.treasure, nil)
	j.markers(p.sheet.t, posture{Pose: turned(p.turn)}, at, func(name string, at geom.BlockPos) {
		a := j.a
		switch name {
		case "chest":
			was := a.Tile(at.X, at.Y, at.Z)
			wet := j.isWater(a.Fluid(a.Get(at.X, at.Y, at.Z)))
			a.Set(at.X, at.Y, at.Z, uint16(a.Table.Put(registry.State(j.p.known.chest), block.Waterlogged, wet)))
			if was != nil {
				if id, _ := was.String("id"); id != "minecraft:chest" {
					// It came onto sand that hides something, from the file below it: the old content stays, and nothing is drawn.
					a.PutTile(at.X, at.Y, at.Z, was)
					return
				}
			}
			table := "minecraft:chests/underwater_ruin_small"
			if p.large {
				table = "minecraft:chests/underwater_ruin_big"
			}
			j.fill(at, table, j.r.Long())
		case "drowned":
			// not measured: that one in fifty rides, and what it holds
			j.being("drowned", at, true)
			s := j.p.known.water
			if at.Y > j.p.SeaLevel {
				s = a.Air
			}
			a.Set(at.X, at.Y, at.Z, s)
		}
	})
}

// rest returns where a ruin comes to rest: on the ground at its own corner, or on the deepest ground below it when a whole side and more of it
// would hang over something deep.
func (p *ruinPiece) rest(j *job) int32 {
	a, b := j.a, p.box
	top := a.Height(feature.FloorOfGround, p.at.X, p.at.Z)
	deepest, deep := top, int32(0)
	for z := b.Z0; z <= b.Z1; z++ {
		for x := b.X0; x <= b.X1; x++ {
			y := top
			for y > a.Bottom+2 && j.p.sinks.Has(a.Get(x, y-1, z)) { // where nothing holds it stops short of the bottom (tem_oce27.py)
				y--
			}
			deepest = min(deepest, y)
			if top-y >= deepBelow {
				deep++
			}
		}
	}
	if deep >= b.X1-b.X0-1 {
		return deepest
	}
	return top
}
