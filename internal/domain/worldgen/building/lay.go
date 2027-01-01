package building

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// job is a structure that is put into a chunk. It is made once per chunk, and the scratch of a piece stays in it for all its pieces.
type job struct {
	p      *Planner
	a      *feature.Area
	r      random.Source
	box    Box           // of the chunk
	middle geom.BlockPos // of the structure, at its lowest block
	at     geom.BlockPos // of the template that is laid
	scratch
	ink   ink  // of the sheets that are pressed
	keeps bool // jigsaw blocks stay
}

// scratch is what laying a template needs and uses again, so that nothing is made for each piece. A scratch belongs to one chunk: two
// goroutines that make chunks never share one.
type scratch struct {
	rng      random.Legacy    // of the numbers of a place, seeded again for each of them
	block    tileBlock        // of the block that the processors see now, filled again for each of them
	laid     Box              // of the template that is laid, seen from where it begins
	bits     []uint64         // one bit per place of it, for those that came and are in the chunk
	pieces   []placed         // of the blocks that came, in the order of the cells of the template
	from     []geom.BlockPos  // of the cells of those, for the finishers
	thirst   []geom.BlockPos  // of the blocks that may take water
	wet      []geom.BlockPos  // of the sources of the template
	order    []int            // to choose places by chance
	how      posture          // of the template that is laid
	palette  []registry.State // of it
	procs    []processor      // of it
	finished []finisher       // of it, taken out
	whole    bool             // whether one of them looks at everything
	dry      bool             // what holds water stays dry
	loose    bool             // blocks fit themselves to their neighbours afterwards
}

// reset prepares the scratch for a template: the bits hold one bit for each place of it, in the order in which the places of the template
// lie, and are left clear. They are made once per template, and the other slices are cut to nothing and used again.
func (s *scratch) reset(t *template, how posture, at geom.BlockPos) {
	s.laid = how.box(t.Size, at)
	if n := (s.laid.size() + 63) / 64; len(s.bits) < n {
		s.bits = make([]uint64, n)
	} else {
		s.bits = s.bits[:n]
		clear(s.bits)
	}
	s.thirst, s.wet, s.order, s.pieces, s.from = s.thirst[:0], s.wet[:0], s.order[:0], s.pieces[:0], s.from[:0]
	s.block = tileBlock{}
}

// begin says how the template that comes now is laid and what its blocks go through. The finishers are taken out of the processors once,
// here, so that no place has to ask.
func (s *scratch) begin(how posture, palette []registry.State, procs []processor, dry, loose bool) {
	s.how, s.palette, s.procs, s.dry, s.loose = how, palette, procs, dry, loose
	s.whole, s.finished = false, s.finished[:0]
	for _, p := range procs {
		if f, ok := p.(finisher); ok {
			s.whole = true
			s.finished = append(s.finished, f)
		}
	}
}

// placed is a block that came, with the place it takes, the state it takes and what it holds.
type placed struct {
	at    geom.BlockPos
	state uint16
	data  *nbt.Compound
}

func (j *job) set(x, y, z int32, s uint16) {
	if j.box.has(x, y, z) {
		j.a.Set(x, y, z, s)
	}
}

// kinds of blocks of a template, in the order in which they come.
const (
	fullBlocks = iota
	otherBlocks
	dataBlocks
)

// arrange sorts the blocks of a file as the game does: full blocks, others, and those with data, each by height, x and z.
func arrange(t *structure.Structure, d *registry.Data) {
	kind := func(c *structure.Cell) int {
		switch s := &d.States[t.Palettes[0][c.Kind]]; {
		case c.Data != nil:
			return dataBlocks
		case s.Flags&registry.FullCollision != 0:
			return fullBlocks
		}
		return otherBlocks
	}
	slices.SortStableFunc(t.Cells, func(a, b structure.Cell) int {
		if k := kind(&a) - kind(&b); k != 0 {
			return k
		}
		if a.At.Y != b.At.Y {
			return int(a.At.Y - b.At.Y)
		}
		if a.At.X != b.At.X {
			return int(a.At.X - b.At.X)
		}
		return int(a.At.Z - b.At.Z)
	})
}

// lay puts a template down as far as it is in the chunk. how says how the template is put: which way it is turned and where it begins.
func (j *job) lay(t *template, how posture, at geom.BlockPos, procs []processor, dry, loose bool) {
	if t.cells.len() == 0 {
		return
	}
	j.at = at
	j.scratch.reset(t, how, at)
	palette := t.Palettes[0]
	if n := len(t.Palettes); n > 1 {
		palette = t.Palettes[j.seeded(at).IntN(int32(n))]
	}
	j.scratch.begin(how, palette, procs, dry, loose)
	j.take(t)
	for _, f := range j.scratch.finished {
		f.finish(j, j.scratch.from, j.scratch.pieces)
	}
	j.putDown(t)
	if j.scratch.loose {
		j.fit()
		j.settleJigsaws(t, how, at)
	}
	for i := range t.Bodies {
		j.body(&t.Bodies[i], how, at)
	}
}

// take asks the processors about each block of the template and keeps those that come, in the order of the cells.
func (j *job) take(t *template) {
	s, at := &j.scratch, j.at
	palette, jigsaws := s.palette, t.jigsaws
	kinds, data := t.cells.kinds, t.cells.data
	first := len(kinds) - len(data) // that holds something
	// Where a block comes to lie: the corner of the file, and what one step along its x and its z adds to that.
	corner, alongX, alongZ := s.how.block(geom.BlockPos{}), s.how.block(geom.BlockPos{X: 1}), s.how.block(geom.BlockPos{Z: 1})
	xx, xz, zx, zz := alongX.X-corner.X, alongX.Z-corner.Z, alongZ.X-corner.X, alongZ.Z-corner.Z
	corner = geom.BlockPos{X: corner.X + at.X, Y: corner.Y + at.Y, Z: corner.Z + at.Z}
	for i, place := range t.cells.places[:len(kinds)] {
		in := unpacked(place)
		var says *jigsawCell
		if len(jigsaws) > 0 && int(jigsaws[0].cell) == i {
			says, jigsaws = &jigsaws[0], jigsaws[1:]
		}
		// The block that the processors see is in the scratch and filled again for each cell, since a processor may keep it.
		b := &s.block
		b.at = geom.BlockPos{X: corner.X + in.X*xx + in.Z*zx, Y: corner.Y + in.Y, Z: corner.Z + in.X*xz + in.Z*zz}
		if b.state, b.data, b.says = uint16(palette[kinds[i]]), nil, says; i >= first {
			b.data = data[i-first]
		}
		// Blocks outside of the chunk go away at once where no processor looks at them.
		if !s.whole && !j.box.side(b.at.X, b.at.Z) {
			continue
		}
		came := true
		for _, p := range s.procs {
			if !p.process(j, in, b) {
				came = false
				break
			}
		}
		if !came {
			continue
		}
		if at := s.laid.index(b.at.X, b.at.Y, b.at.Z); at >= 0 && j.box.has(b.at.X, b.at.Y, b.at.Z) {
			s.bits[at>>6] |= 1 << uint(at&63)
		}
		s.pieces = append(s.pieces, placed{b.at, b.state, b.data})
		if s.whole {
			s.from = append(s.from, in)
		}
	}
}

// putDown puts the blocks that came and lets the water run from them.
func (j *job) putDown(t *template) {
	s, a, box, p := &j.scratch, j.a, j.box, j.p
	for i := range s.pieces {
		b := &s.pieces[i]
		at := b.at
		if !box.has(at.X, at.Y, at.Z) {
			continue
		}
		state := p.turned(b.state, s.how)
		before := a.Fluid(a.Get(at.X, at.Y, at.Z))
		if !a.Set(at.X, at.Y, at.Z, state) {
			continue
		}
		if b.data != nil && a.Tall[state] {
			// What a block holds goes by the block that came, and not by the one of the template: a barrel that a rule made of a chest is one (jig64.py).
			data := b.data.Copy().Put("id", string(p.Data.Reg["minecraft:block_entity_type"].Key(p.Data.Blocks[a.Block(state)].Entity)))
			if p.containers.Has(state) {
				if seed := j.r.Long(); data.Has("LootTable") { // others take their number too, but nobody keeps it
					data.Put("LootTableSeed", seed)
				}
			}
			a.PutTile(at.X, at.Y, at.Z, data)
		}
		if s.dry {
			continue
		}
		if a.Fluid(state).Source {
			s.wet = append(s.wet, at)
		} else if p.mayWet[state] {
			if before.Source && j.isWater(before) {
				j.drench(at, state, before)
			} else if !before.Source {
				s.thirst = append(s.thirst, at)
			}
		}
	}
	j.soak()
}

// turned returns what a state becomes when the structure is put the way a posture says: mirrored, then turned.
func (p *Planner) turned(s uint16, how posture) uint16 {
	t := &p.Data.Turns
	switch how.Mirror {
	case structure.LeftRight:
		s = uint16(t.MirrorZ(registry.State(s)))
	case structure.FrontBack:
		s = uint16(t.MirrorX(registry.State(s)))
	}
	for range how.Turn {
		s = uint16(t.Turn(registry.State(s)))
	}
	return s
}

func (j *job) isWater(f *registry.FluidState) bool {
	return j.a.Table.Liquid(f.Block) == block.Water
}

// drench puts water into a block. The water is looked at once the chunk is part of the world, which it is not in blocks that came with water of their own:
// so it was with all 939 blocks that took water and none of 4,556 that had it (jig68.py).
func (j *job) drench(at geom.BlockPos, state uint16, f *registry.FluidState) {
	j.a.Set(at.X, at.Y, at.Z, j.p.wettable[state])
	j.a.Later(at.X, at.Y, at.Z, true, f.Fluid, 0)
}

// soak lets water run from its sources into blocks of the template beside them. The blocks that are still thirsty stay in the scratch and
// are looked at again, so that nothing is made for each of them.
func (j *job) soak() {
	s := &j.scratch
	for again := true; again && len(s.thirst) > 0; {
		again = false
		left := s.thirst[:0]
		for _, at := range s.thirst {
			f := j.a.Fluid(j.a.Get(at.X, at.Y, at.Z))
			for _, side := range [5]geom.Face{geom.Up, geom.North, geom.East, geom.South, geom.West} {
				if f.Source {
					break
				}
				n := block.Next(at, side)
				if g := j.a.Fluid(j.a.Get(n.X, n.Y, n.Z)); g.Source && !slices.Contains(s.wet, n) {
					f = g
				}
			}
			if f.Source && j.isWater(f) {
				j.drench(at, j.a.Get(at.X, at.Y, at.Z), f)
				again = true
			} else {
				left = append(left, at)
			}
		}
		s.thirst = left
	}
}

// body puts an entity of a template into the chunk.
func (j *job) body(b *structure.Body, how posture, at geom.BlockPos) {
	cell := geom.BlockPos{X: int32(math.Floor(b.At.X)), Y: int32(math.Floor(b.At.Y)), Z: int32(math.Floor(b.At.Z))}
	place := how.block(cell)
	if !j.box.has(place.X+at.X, place.Y+at.Y, place.Z+at.Z) {
		return
	}
	in := how.Point(geom.Vec3{X: b.At.X - float64(how.pivot.X), Y: b.At.Y, Z: b.At.Z - float64(how.pivot.Z)})
	x, y, z := in.X+float64(how.pivot.X+at.X), in.Y+float64(at.Y), in.Z+float64(how.pivot.Z+at.Z)
	data := b.Data.Copy()
	data.Delete("UUID")
	data.Put("Pos", nbt.NewList(nbt.Double, x, y, z))
	if l, ok := data.List("Rotation"); ok && l.Len() == 2 {
		yaw, _ := nbt.AsFloat64(l.Items[0])
		pitch, _ := nbt.AsFloat64(l.Items[1])
		look := how.Look(geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)})
		data.Put("Rotation", nbt.NewList(nbt.Float, look.Yaw, look.Pitch))
	}
	j.a.PutBody(x, z, data)
}

// fit lets blocks look at their neighbours, such as fences and stairs at the edge of a template, and those around the template at it, and wakes those that want it, as settle does for a
// sheet. The bits say where a block of the template came and is in the chunk, so the neighbours of those are the only ones that see an edge.
func (j *job) fit() {
	s, a, restless := &j.scratch, j.a, j.p.restless
	b := s.laid
	wide := b.X1 - b.X0 + 1
	floor := wide * (b.Z1 - b.Z0 + 1)
	// By side, how far the place there is from a place in the bits of the template.
	step := [6]int32{geom.Down: -floor, geom.Up: floor, geom.North: -wide, geom.South: wide, geom.West: -1, geom.East: 1}
	for i := range s.pieces {
		at := s.pieces[i].at
		bit := b.index(at.X, at.Y, at.Z)
		if bit < 0 || s.bits[bit>>6]>>(bit&63)&1 == 0 {
			continue
		}
		edge := [6]bool{geom.Down: at.Y == b.Y0, geom.Up: at.Y == b.Y1, geom.North: at.Z == b.Z0, geom.South: at.Z == b.Z1, geom.West: at.X == b.X0, geom.East: at.X == b.X1}
		for side := geom.Down; side <= geom.East; side++ {
			if n := bit + step[side]; !edge[side] && s.bits[n>>6]>>(n&63)&1 != 0 {
				continue
			}
			n := block.Next(at, side)
			if restless.Stirs(a.Get(at.X, at.Y, at.Z)) {
				a.Nudge(at.X, at.Y, at.Z, side, restless)
			}
			if restless.Stirs(a.Get(n.X, n.Y, n.Z)) {
				a.Nudge(n.X, n.Y, n.Z, block.Opposite(side), restless)
			}
		}
	}
	for i := range s.pieces {
		if at := s.pieces[i].at; s.in(at) && restless.Stirs(a.Get(at.X, at.Y, at.Z)) {
			a.Fit(at.X, at.Y, at.Z)
			a.Wake(at.X, at.Y, at.Z, restless)
		}
	}
}

// in reports whether a block of the template came there and is in the chunk.
func (s *scratch) in(at geom.BlockPos) bool {
	bit := s.laid.index(at.X, at.Y, at.Z)
	return bit >= 0 && s.bits[bit>>6]>>(bit&63)&1 != 0
}

// jigsawCell is a jigsaw block of a template with the state that it puts in its own place.
type jigsawCell struct {
	cell  int32  // in the cells of the template
	state uint16 // that it says in its place, or air
}

// settleJigsaws puts what jigsaw blocks say in the place of those that are left.
func (j *job) settleJigsaws(t *template, how posture, at geom.BlockPos) {
	if j.keeps {
		return
	}
	for i := range t.jigsaws {
		k := &t.jigsaws[i]
		place := how.block(t.cells.place(int(k.cell)))
		place.X, place.Y, place.Z = place.X+at.X, place.Y+at.Y, place.Z+at.Z
		if !j.box.has(place.X, place.Y, place.Z) {
			continue
		}
		j.a.Set(place.X, place.Y, place.Z, k.state)
	}
}
