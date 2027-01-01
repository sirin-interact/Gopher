package building

// Shipwrecks, measured with src/measure/tem_ship*.py of the oracle.
//   - The start: the turn and the file of 2 143 of 2 143 starts. The biome counts at the floor of the sea, for beached ones on top of everything: 0 of
//     40 000 chunks otherwise (tem_oce22.py).
//   - The height: 249 of 249 ships and 248 of 248 beached ones in worlds of hills, the next best reading 158 and 242 (tem_ship2.py, tem_ship5.py).
//   - The palette: 497 of 497 (tem_ship3.py). Loot: 554 chests (tem_ship4.py).
//   - 1.21.11: every chunk takes a number of its own for a beached ship, so that its parts do not meet: 125 of 125 ships, and no ship of 26.1.2 (ost_ship.py).

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

func init() { layouts["shipwreck"] = readWrecks }

// wrecks are ships, or parts of them, on the floor of the sea or on a beach.
type wrecks struct {
	beached bool
	torn    bool // each chunk puts its part of a beached ship at a height of its own
	files   []*sheet
}

// keel is the place of a file around which a ship is turned, whatever its size is.
var keel = geom.BlockPos{X: 4, Z: 15}

func readWrecks(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Beached bool `json:"is_beached"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	// The ones on a beach do not lie upside down, and one of them is missing among the old ones.
	names := strings.Fields("with_mast upsidedown_full upsidedown_fronthalf upsidedown_backhalf sideways_full sideways_fronthalf sideways_backhalf rightsideup_full rightsideup_fronthalf rightsideup_backhalf")
	if f.Beached {
		names = strings.Fields("with_mast sideways_full sideways_fronthalf sideways_backhalf rightsideup_full rightsideup_fronthalf rightsideup_backhalf with_mast_degraded rightsideup_full_degraded rightsideup_fronthalf_degraded rightsideup_backhalf_degraded")
	} else {
		for _, n := range names[:10] {
			names = append(names, n+"_degraded")
		}
	}
	absent, err := p.Book.Named("air", "structure_block")
	if err != nil {
		return nil, err
	}
	w := &wrecks{beached: f.Beached, torn: p.Data.Version.Name == "1.21.11"}
	for _, n := range names {
		t, err := p.template("minecraft:shipwreck/" + n)
		if err != nil {
			return nil, err
		}
		w.files = append(w.files, p.sheet(t, absent))
	}
	return w, nil
}

func (w *wrecks) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	at := s.seaFloor()
	if w.beached {
		at.Y = s.land.Free(at.X, at.Z, false) - 1
	}
	return at, func() []Piece {
		turn := structure.Turn(s.r.IntN(4))
		k := &wreckPiece{of: w, sheet: w.files[s.r.IntN(int32(len(w.files)))], at: geom.BlockPos{X: s.x << 4, Y: ruinHeight, Z: s.z << 4}, turn: turn}
		k.box = k.how().box(k.sheet.t.Size, k.at)
		return []Piece{k}
	}, true
}

// wreckPiece is a ship.
type wreckPiece struct {
	of    *wrecks
	sheet *sheet
	at    geom.BlockPos
	turn  structure.Turn
	box   Box
	settled
}

func (p *wreckPiece) how() posture { return posture{Pose: turned(p.turn), pivot: keel} }

func (p *wreckPiece) Box() Box { return p.box }

func (p *wreckPiece) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("id", "minecraft:shipwreck").Put("BB", p.box.save()).Put("O", int32(2)).Put("GD", int32(0)).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", p.sheet.t.id).
		Put("Rot", turnNames[p.turn]).Put("isBeached", flag(p.of.beached))
	if p.of.torn {
		return c
	}
	return c.Put("height_adjusted", int8(0))
}

func (p *wreckPiece) place(j *job) {
	// The first chunk that is decorated finds the height, with a number of its own stream for a beached one, and the others follow.
	at := p.at
	if p.of.torn && p.of.beached {
		at.Y = p.rest(j)
	} else {
		at.Y = p.settled.at(func() int32 { return p.rest(j) })
	}
	j.press(p.sheet, p.how(), at, 1, nil, nil)
	j.markers(p.sheet.t, p.how(), at, func(name string, at geom.BlockPos) {
		if of, ok := strings.CutSuffix(name, "_chest"); ok {
			at.Y--
			j.loot(at, "minecraft:chests/shipwreck_"+of)
		}
	})
}

// rest returns where a ship comes to rest: at the mean height of the ground below it, as if it was not turned, or half sunk into the lowest
// place of a beach and up to two blocks deeper.
func (p *wreckPiece) rest(j *job) int32 {
	a, size := j.a, p.sheet.t.Size
	kind := feature.FloorOfGround
	if p.of.beached {
		kind = feature.SurfaceOfGround
	}
	lowest, sum := int32(math.MaxInt32), int32(0)
	for z := p.at.Z; z < p.at.Z+size.Z; z++ {
		for x := p.at.X; x < p.at.X+size.X; x++ {
			h := a.Height(kind, x, z)
			lowest, sum = min(lowest, h), sum+h
		}
	}
	if p.of.beached {
		return lowest - size.Y/2 - j.r.IntN(3)
	}
	return sum / (size.X * size.Z)
}
