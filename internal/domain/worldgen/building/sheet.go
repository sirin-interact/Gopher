package building

// Measured with src/measure/tem_oce8.py to tem_oce25.py and tem_every2.py of the oracle, in worlds full of ruins whose files were changed: which
// blocks come, in which order, what they become in water and lava, and which of them are looked at again.

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// sheet is a file with blocks in which everything is decided that does not depend on the place. It does not change once it is made.
type sheet struct {
	t     *template
	cells []inked        // those that are put down, in the order of the game
	looks [][8][]inkedAs // by palette, by the way it is turned (and 4 more when it is mirrored), and by kind of the cell
}

// inked is a block of a sheet.
type inked struct {
	x, y, z int16
	kind    uint16
	data    *nbt.Compound // what it holds, or nil
}

// inkedAs is what a kind of block becomes.
type inkedAs struct {
	state uint16
	wet   uint16 // in water, or the state itself when water changes nothing
	flows bool   // it brings water of its own
}

// sheet prepares a file. The blocks of a set stay away: what was there before is left as it is.
func (p *Planner) sheet(t *template, without *feature.Set) *sheet {
	s := &sheet{t: t}
	if len(t.Palettes) == 0 {
		return s
	}
	settled := map[int32]uint16{} // what jigsaw blocks leave in their place, as kinds after those of the file
	var more []registry.State
	for i := range t.jigsaws {
		settled[t.jigsaws[i].cell] = uint16(len(t.Palettes[0]) + len(more))
		more = append(more, registry.State(t.jigsaws[i].state))
	}
	for i := range t.Cells {
		c := &t.Cells[i]
		one := inked{int16(c.At.X), int16(c.At.Y), int16(c.At.Z), uint16(c.Kind), c.Data}
		if k, ok := settled[int32(i)]; ok {
			one.kind, one.data = k, nil
		} else if without.Has(uint16(t.Palettes[0][c.Kind])) {
			continue
		}
		s.cells = append(s.cells, one)
	}
	s.looks = make([][8][]inkedAs, len(t.Palettes))
	for n, kinds := range t.Palettes {
		kinds = slices.Concat(kinds, more)
		for way := range s.looks[n] {
			how := structure.Pose{Turn: structure.Turn(way & 3)}
			if way > 3 {
				how.Mirror = structure.FrontBack
			}
			l := make([]inkedAs, len(kinds))
			for i, k := range kinds {
				l[i] = p.inkedAs(uint16(how.State(&p.Data.Turns, k)))
			}
			s.looks[n][way] = l
		}
	}
	return s
}

// keepDry has the blocks of a sheet take up no water.
func (s *sheet) keepDry() {
	for n := range s.looks {
		for way := range s.looks[n] {
			for i := range s.looks[n][way] {
				s.looks[n][way][i].wet = s.looks[n][way][i].state
			}
		}
	}
}

func (p *Planner) inkedAs(state uint16) inkedAs {
	as := inkedAs{state: state, wet: state, flows: p.book.Fluid(state).Amount > 0}
	if p.mayWet[state] {
		as.wet = p.wettable[state]
	}
	return as
}

// look returns what the blocks become at a place: a file with many palettes has one of them there.
func (s *sheet) look(how posture, at geom.BlockPos) []inkedAs {
	way := int(how.Turn)
	if how.Mirror != structure.Unmirrored {
		way += 4
	}
	n := 0
	if len(s.looks) > 1 { // the first number of the place: 497 of 497 ships (tem_ship3.py)
		r := random.Legacy{}
		r.SetSeed(random.BlockSeed(at.X, at.Y, at.Z))
		n = int(r.IntN(int32(len(s.looks))))
	}
	return s.looks[n][way]
}

// some is how a few of the blocks of a sheet become others, which hold something.
type some struct {
	from *feature.Set
	to   uint16
	most int
	loot string
}

// fallen is a cell of a sheet that came, at its place in the world.
type fallen struct {
	x, y, z int32
	as      inkedAs
	data    *nbt.Compound // of the file
	holds   bool          // it is one of some
}

// ink is what pressing a sheet needs and uses again for the next one.
type ink struct {
	came  []fallen
	order []int32
	dry   []int32         // the numbers of those that wait for water
	own   []geom.BlockPos // the places with water of the sheet
	rng   random.Legacy
	years years // of the portal that is put down
}

// changer makes something else of the blocks of a sheet, each at its place, or leaves one out.
type changer interface {
	change(x, y, z int32, kind uint16, as inkedAs) (inkedAs, bool)
}

// press puts a sheet down as far as it lies in the chunk. Each block comes with a chance that is the same for every sheet that has one at
// this place. more and other may be nil.
func (j *job) press(s *sheet, how posture, at geom.BlockPos, chance float32, more *some, other changer) {
	if len(s.cells) == 0 {
		return
	}
	k := &j.ink
	k.came = k.came[:0]
	looks := s.look(how, at)
	corner := how.block(geom.BlockPos{})
	corner.X, corner.Z = corner.X+at.X, corner.Z+at.Z
	flip := int32(1)
	if how.Mirror != structure.Unmirrored {
		flip = -1
	}
	for i := range s.cells {
		c := &s.cells[i]
		x, y, z := int32(c.x)*flip, at.Y+int32(c.y), int32(c.z)
		switch how.Turn {
		case structure.Clockwise:
			x, z = -z, x
		case structure.Half:
			x, z = -x, -z
		case structure.Counterclockwise:
			x, z = z, -x
		}
		x, z = x+corner.X, z+corner.Z
		// Those of other chunks count when some are chosen, as every chunk chooses the same ones.
		if more == nil && !j.box.has(x, y, z) {
			continue
		}
		if chance < 1 {
			if k.rng.SetSeed(random.BlockSeed(x, y, z)); k.rng.Float() > chance {
				continue
			}
		}
		as := looks[c.kind]
		if other != nil {
			var ok bool
			if as, ok = other.change(x, y, z, c.kind, as); !ok {
				continue
			}
		}
		k.came = append(k.came, fallen{x: x, y: y, z: z, as: as, data: c.data})
	}
	if more != nil {
		j.choose(at, more)
	}
	j.scratch.reset(s.t, how, at)
	j.put(more)
	j.soakUp()
	j.settle()
}

// choose takes some of the blocks that came. The stream is that of the place of the sheet, so that the chunks agree.
func (j *job) choose(at geom.BlockPos, more *some) {
	k := &j.ink
	k.order = k.order[:0]
	for i := range k.came {
		k.order = append(k.order, int32(i))
	}
	k.rng.SetSeed(random.BlockSeed(at.X, at.Y, at.Z) ^ j.p.lot)
	random.Shuffle(&k.rng, k.order)
	left := more.most
	for _, i := range k.order {
		if left == 0 {
			break
		}
		if c := &k.came[i]; more.from.Has(c.as.state) {
			c.holds = true
			left--
		}
	}
}

// put sets the blocks that came and are in the chunk.
func (j *job) put(more *some) {
	k, a := &j.ink, j.a
	k.dry, k.own = k.dry[:0], k.own[:0]
	for i := range k.came {
		c := &k.came[i]
		if !j.box.has(c.x, c.y, c.z) {
			continue
		}
		if c.holds {
			a.Set(c.x, c.y, c.z, more.to)
			j.fill(geom.BlockPos{X: c.x, Y: c.y, Z: c.z}, more.loot, j.lootAt(c.x, c.y, c.z))
		} else {
			state := c.as.state
			if c.as.flows {
				k.own = append(k.own, geom.BlockPos{X: c.x, Y: c.y, Z: c.z})
			} else if c.as.wet != state {
				if f := a.Fluid(a.Get(c.x, c.y, c.z)); !f.Source {
					k.dry = append(k.dry, int32(i))
				} else if j.isWater(f) { // in lava it stays dry for good
					state = c.as.wet
				}
			}
			a.Set(c.x, c.y, c.z, state)
			if c.data != nil && a.Tall[state] {
				data := c.data.Copy()
				if j.p.containers.Has(state) {
					data.Put("LootTableSeed", j.r.Long()) // of the stream of the chunk, also when a marker fills it once more
				}
				a.PutTile(c.x, c.y, c.z, data)
			}
		}
		bit := j.scratch.laid.index(c.x, c.y, c.z)
		j.scratch.bits[bit>>6] |= 1 << (bit & 63)
	}
}

// lootAt returns the seed of the loot of a block that the file did not fill.
func (j *job) lootAt(x, y, z int32) int64 {
	j.ink.rng.SetSeed(random.BlockSeed(x, y, z))
	return j.ink.rng.Long()
}

// soakUp lets the water of the land into the blocks beside it, from one to the next. The first source that a block finds decides: water fills
// it and lava keeps it dry for good. What the file brings of its own does not count.
func (j *job) soakUp() {
	k, a := &j.ink, j.a
	for again := true; again && len(k.dry) > 0; {
		again = false
		left := k.dry[:0]
		for _, i := range k.dry {
			c := &k.came[i]
			var f *registry.FluidState
			for _, side := range [5]geom.Face{geom.Up, geom.North, geom.East, geom.South, geom.West} {
				n := block.Next(geom.BlockPos{X: c.x, Y: c.y, Z: c.z}, side)
				if g := a.Fluid(a.Get(n.X, n.Y, n.Z)); g.Source && !slices.Contains(k.own, n) {
					f = g
					break
				}
			}
			switch {
			case f == nil:
				left = append(left, i)
			case j.isWater(f):
				a.Set(c.x, c.y, c.z, c.as.wet)
				again = true
			}
		}
		k.dry = left
	}
}

// settle lets the blocks and what lies beside them look at each other, and wakes those that want it.
func (j *job) settle() {
	k, a, restless, b := &j.ink, j.a, j.p.restless, j.scratch.laid
	wide := b.X1 - b.X0 + 1
	floor := wide * (b.Z1 - b.Z0 + 1)
	// By side, how far the place there is from a place in the bits of the sheet, and the place behind the last one that way.
	step := [6]int32{geom.Down: -floor, geom.Up: floor, geom.North: -wide, geom.South: wide, geom.West: -1, geom.East: 1}
	here := func(i int32) bool { return j.scratch.bits[i>>6]>>(i&63)&1 != 0 }
	for i := range k.came {
		c := &k.came[i]
		at := b.index(c.x, c.y, c.z)
		if at < 0 || !here(at) {
			continue
		}
		edge := [6]bool{geom.Down: c.y == b.Y0, geom.Up: c.y == b.Y1, geom.North: c.z == b.Z0, geom.South: c.z == b.Z1, geom.West: c.x == b.X0, geom.East: c.x == b.X1}
		own := c.holds || restless.Stirs(c.as.state) || c.as.wet != c.as.state
		for side := geom.Down; side <= geom.East; side++ {
			if !edge[side] && here(at+step[side]) {
				continue
			}
			if own {
				a.Nudge(c.x, c.y, c.z, side, restless)
			}
			n := block.Next(geom.BlockPos{X: c.x, Y: c.y, Z: c.z}, side)
			if restless.Stirs(a.Get(n.X, n.Y, n.Z)) {
				a.Nudge(n.X, n.Y, n.Z, block.Opposite(side), restless)
			}
		}
		if !own {
			c.y = quiet
		}
	}
	for i := range k.came {
		if c := &k.came[i]; c.y != quiet && j.scratch.in(geom.BlockPos{X: c.x, Y: c.y, Z: c.z}) {
			a.Fit(c.x, c.y, c.z)
			a.Wake(c.x, c.y, c.z, restless)
		}
	}
}

// quiet stands for the height of a block that nothing has to be asked about any more.
const quiet = -1 << 31
