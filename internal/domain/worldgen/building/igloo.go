package building

// Igloos, measured with src/measure/tem_igl*.py of the oracle.
//   - The start: 321 of 321 starts. Number 0 is the turn, a double below one half a cellar, a number below 8 how deep it is.
//   - The height: 225 of 225 in a world of hills, the next best place beside the door 83.
//   - The trapdoor, the marker and what water does: 225 of 225 (tem_igl3.py).

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

func init() { layouts["igloo"] = readIgloos }

// igloos are huts of snow, some with a cellar.
type igloos struct{ top, ladder, cellar iglooPart }

// iglooPart is one of the files: where it lies as seen from the corner of the chunk, and around what it is turned.
type iglooPart struct {
	sheet    *sheet
	at, turn geom.BlockPos
}

// The upper file lies one below the surface at the door, and the trapdoor leads down.
var (
	iglooDoor = geom.BlockPos{X: 3}
	trapdoor  = geom.BlockPos{X: 3, Z: 5}
)

func readIgloos(p *Planner, _ json.RawMessage) (layout, error) {
	g := &igloos{
		top:    iglooPart{turn: geom.BlockPos{X: 3, Z: 5}},
		ladder: iglooPart{at: geom.BlockPos{X: 2, Y: -3, Z: 4}, turn: geom.BlockPos{X: 1, Z: 1}},
		cellar: iglooPart{at: geom.BlockPos{Y: -6, Z: -2}, turn: geom.BlockPos{X: 3, Z: 7}},
	}
	absent, err := p.Book.Named("structure_block")
	if err != nil {
		return nil, err
	}
	for name, part := range map[string]*iglooPart{"top": &g.top, "middle": &g.ladder, "bottom": &g.cellar} {
		t, err := p.template("minecraft:igloo/" + name)
		if err != nil {
			return nil, err
		}
		part.sheet = p.sheet(t, absent)
		part.sheet.keepDry()
	}
	return g, nil
}

func (g *igloos) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.ground(), func() []Piece {
		turn := turned(structure.Turn(s.r.IntN(4)))
		corner := geom.BlockPos{X: s.x << 4, Y: ruinHeight, Z: s.z << 4}
		iglooDoor := posture{Pose: turn, pivot: g.top.turn}.block(iglooDoor)
		iglooDoor.X, iglooDoor.Z = iglooDoor.X+corner.X, iglooDoor.Z+corner.Z
		piece := func(p *iglooPart, down int32) Piece {
			k := &iglooPiece{sheet: p.sheet, how: posture{Pose: turn, pivot: p.turn}, iglooDoor: iglooDoor, top: p == &g.top}
			k.at = geom.BlockPos{X: corner.X + p.at.X, Y: corner.Y + p.at.Y - down, Z: corner.Z + p.at.Z}
			k.box = k.how.box(p.sheet.t.Size, k.at)
			return k
		}
		var l []Piece
		if s.r.Double() < 0.5 {
			n := 3 + s.r.IntN(8)
			l = append(l, piece(&g.cellar, 3*n))
			for i := range n {
				l = append(l, piece(&g.ladder, 3*i))
			}
		}
		return append(l, piece(&g.top, 0))
	}, true
}

// ground returns the highest block in the middle of the chunk.
func (s *site) ground() geom.BlockPos {
	x, z := s.x<<4+8, s.z<<4+8
	return geom.BlockPos{X: x, Y: s.land.Free(x, z, false) - 1, Z: z}
}

// iglooPiece is one file of an igloo.
type iglooPiece struct {
	sheet     *sheet
	how       posture
	at        geom.BlockPos
	iglooDoor geom.BlockPos // the column that says how high the igloo lies
	top       bool
	box       Box
}

func (p *iglooPiece) Box() Box { return p.box }

func (p *iglooPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:iglu").Put("BB", p.box.save()).Put("O", int32(2)).Put("GD", int32(0)).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", p.sheet.t.id).Put("Rot", turnNames[p.how.Turn])
}

func (p *iglooPiece) place(j *job) {
	at := p.at
	at.Y += j.a.Height(feature.SurfaceOfGround, p.iglooDoor.X, p.iglooDoor.Z) - 1 - ruinHeight
	j.press(p.sheet, p.how, at, 1, nil, nil)
	t := p.sheet.t
	j.markers(t, p.how, at, func(name string, at geom.BlockPos) {
		if name == "chest" {
			j.a.Set(at.X, at.Y, at.Z, j.a.Air)
			at.Y--
			j.loot(at, "minecraft:chests/igloo_chest")
		}
	})
	if p.top {
		// Where nothing leads down the trapdoor is snow like the floor around it. Every chunk of the piece looks at it, also one that it does not
		// lie in, which may be before there is a ladder (igsea: 31 of 31 against 79 of 79 that lie in one chunk).
		d := p.how.block(trapdoor)
		d.X, d.Y, d.Z = d.X+at.X, d.Y+at.Y, d.Z+at.Z
		if below := j.a.Get(d.X, d.Y-1, d.Z); !j.a.IsAir(below) && j.a.Block(below) != j.a.Block(j.p.known.ladder) {
			j.a.Set(d.X, d.Y, d.Z, j.p.known.snowBlock)
		}
	}
	for i := range t.Bodies {
		j.body(&t.Bodies[i], p.how, at)
	}
}
