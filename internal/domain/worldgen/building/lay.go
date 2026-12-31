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

// job is a structure that is put into a chunk.
type job struct {
	p      *Planner
	a      *feature.Area
	r      random.Source
	box    Box           // of the chunk
	middle geom.BlockPos // of the structure, at its lowest block
	at     geom.BlockPos // of the template that is laid
}

func (j *job) set(x, y, z int32, s uint16) {
	if j.box.has(x, y, z) {
		j.a.Set(x, y, z, s)
	}
}

// order says how a template is laid.
type order struct {
	at    geom.BlockPos
	how   posture
	procs []processor
	dry   bool // what holds water stays dry
	loose bool // blocks fit themselves to their neighbours afterwards
}

// kinds of blocks of a template, in the order in which they come.
const (
	fullBlocks = iota
	otherBlocks
	dataBlocks
)

// arrange sorts the blocks of a template as the game does: full blocks, others, and those with data, each by height, x and z.
func (t *template) arrange(d *registry.Data) {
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

// lay puts a template down as far as it is in the chunk.
func (j *job) lay(t *template, o *order) {
	if len(t.Cells) == 0 {
		return
	}
	d := j.p.Data
	j.at = o.at
	palette := t.Palettes[0]
	if n := len(t.Palettes); n > 1 {
		palette = t.Palettes[seeded(o.at).IntN(int32(n))]
	}
	whole := false // whether a processor has to see also what is not in the chunk
	for _, p := range o.procs {
		_, last := p.(finisher)
		whole = whole || last
	}
	var from []geom.BlockPos
	var l []tileBlock
cells:
	for i := range t.Cells {
		c := &t.Cells[i]
		at := o.how.block(c.At)
		b := tileBlock{geom.BlockPos{X: at.X + o.at.X, Y: at.Y + o.at.Y, Z: at.Z + o.at.Z}, uint16(palette[c.Kind]), c.Data}
		if !whole && (b.at.X < j.box.X0 || b.at.X > j.box.X1 || b.at.Z < j.box.Z0 || b.at.Z > j.box.Z1) {
			continue
		}
		for _, p := range o.procs {
			if !p.process(j, c.At, &b) {
				continue cells
			}
		}
		from, l = append(from, c.At), append(l, b)
	}
	for _, p := range o.procs {
		if f, ok := p.(finisher); ok {
			f.finish(j, from, l)
		}
	}
	var thirsty, wet []geom.BlockPos // what stood in running water, and the sources of the template
	tab := j.a.Table
	for i := range l {
		b := &l[i]
		if !j.box.has(b.at.X, b.at.Y, b.at.Z) {
			continue
		}
		before := j.a.Fluid(j.a.Get(b.at.X, b.at.Y, b.at.Z))
		s := o.how.State(&d.Turns, registry.State(b.state))
		if !j.a.Set(b.at.X, b.at.Y, b.at.Z, uint16(s)) {
			continue
		}
		if b.data != nil && j.a.Tall[s] {
			data := b.data.Copy()
			if j.p.containers.Has(uint16(s)) {
				data.Put("LootTableSeed", j.r.Long())
			}
			j.a.PutTile(b.at.X, b.at.Y, b.at.Z, data)
		}
		if o.dry {
			continue
		}
		if j.a.Fluid(uint16(s)).Source {
			wet = append(wet, b.at)
		} else if tab.Has(s, block.Waterlogged) && !(tab.Has(s, block.Type) && tab.Get(s, block.Type) == block.SlabDouble) {
			if before.Source && j.isWater(before) {
				j.a.Set(b.at.X, b.at.Y, b.at.Z, uint16(tab.Put(s, block.Waterlogged, true)))
			} else if !before.Source {
				thirsty = append(thirsty, b.at)
			}
		}
	}
	j.soak(thirsty, wet)
	if o.loose {
		j.fit(l)
		j.settleJigsaws(t, o)
	}
	for i := range t.Bodies {
		j.body(&t.Bodies[i], o)
	}
}

func (j *job) isWater(f *registry.FluidState) bool {
	return j.a.Table.Liquid(f.Block) == block.Water
}

// soak lets water run from its sources into blocks of the template beside them.
func (j *job) soak(thirsty, wet []geom.BlockPos) {
	for again := true; again && len(thirsty) > 0; {
		again = false
		left := thirsty[:0]
		for _, at := range thirsty {
			f := j.a.Fluid(j.a.Get(at.X, at.Y, at.Z))
			for _, side := range [5]geom.Face{geom.Up, geom.North, geom.East, geom.South, geom.West} {
				if f.Source {
					break
				}
				n := block.Next(at, side)
				if g := j.a.Fluid(j.a.Get(n.X, n.Y, n.Z)); g.Source && !slices.Contains(wet, n) {
					f = g
				}
			}
			if f.Source && j.isWater(f) {
				s := registry.State(j.a.Get(at.X, at.Y, at.Z))
				j.a.Set(at.X, at.Y, at.Z, uint16(j.a.Table.Put(s, block.Waterlogged, true)))
				again = true
			} else {
				left = append(left, at)
			}
		}
		thirsty = left
	}
}

// body puts an entity of a template into the chunk.
func (j *job) body(b *structure.Body, o *order) {
	cell := geom.BlockPos{X: int32(math.Floor(b.At.X)), Y: int32(math.Floor(b.At.Y)), Z: int32(math.Floor(b.At.Z))}
	at := o.how.block(cell)
	if !j.box.has(at.X+o.at.X, at.Y+o.at.Y, at.Z+o.at.Z) {
		return
	}
	in := o.how.Point(geom.Vec3{X: b.At.X - float64(o.how.pivot.X), Y: b.At.Y, Z: b.At.Z - float64(o.how.pivot.Z)})
	x, y, z := in.X+float64(o.how.pivot.X+o.at.X), in.Y+float64(o.at.Y), in.Z+float64(o.how.pivot.Z+o.at.Z)
	data := b.Data.Copy()
	data.Delete("UUID")
	data.Put("Pos", nbt.NewList(nbt.Double, x, y, z))
	if l, ok := data.List("Rotation"); ok && l.Len() == 2 {
		yaw, _ := nbt.AsFloat64(l.Items[0])
		pitch, _ := nbt.AsFloat64(l.Items[1])
		look := o.how.Look(geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)})
		data.Put("Rotation", nbt.NewList(nbt.Float, look.Yaw, look.Pitch))
	}
	j.a.PutBody(x, z, data)
}

// fit lets blocks look at their neighbours, such as fences and stairs at the edge of a template, and those around the template at it.
func (j *job) fit(l []tileBlock) {
	in := map[geom.BlockPos]bool{}
	for i := range l {
		if at := l[i].at; j.box.has(at.X, at.Y, at.Z) {
			in[at] = true
		}
	}
	for i := range l {
		at := l[i].at
		if !in[at] {
			continue
		}
		for side := geom.Down; side <= geom.East; side++ {
			n := block.Next(at, side)
			if in[n] {
				continue
			}
			s := j.a.Get(at.X, at.Y, at.Z)
			if k := j.a.FitSide(s, at.X, at.Y, at.Z, side); k != s {
				j.a.Set(at.X, at.Y, at.Z, k)
			}
			s = j.a.Get(n.X, n.Y, n.Z)
			if k := j.a.FitSide(s, n.X, n.Y, n.Z, block.Opposite(side)); k != s {
				j.a.Set(n.X, n.Y, n.Z, k)
			}
		}
	}
	for i := range l {
		if at := l[i].at; in[at] {
			j.a.Fit(at.X, at.Y, at.Z)
		}
	}
}

// settleJigsaws puts what jigsaw blocks say in the place of those that are left.
func (j *job) settleJigsaws(t *template, o *order) {
	for i := range t.Cells {
		c := &t.Cells[i]
		if c.Data == nil || !j.p.jigsaws.Has(uint16(t.Palettes[0][c.Kind])) {
			continue
		}
		at := o.how.block(c.At)
		at.X, at.Y, at.Z = at.X+o.at.X, at.Y+o.at.Y, at.Z+o.at.Z
		if !j.box.has(at.X, at.Y, at.Z) {
			continue
		}
		s := j.a.Air
		if name, ok := c.Data.String("final_state"); ok {
			if k, err := j.p.book.Parse(name); err == nil {
				s = k
			}
		}
		j.a.Set(at.X, at.Y, at.Z, s)
	}
}
