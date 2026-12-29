package blocks

import (
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// laidPerTick is how many blocks of structures come into the world in one tick, as many as one command may fill.
const laidPerTick = 1 << 15

// laying is a structure on its way into the world.
type laying struct {
	l       *tick.Level
	what    *structure.Structure
	how     structure.Order
	palette []state
	rand    *rand.Rand
	next    int // in the present phase
	phase   uint8
	changes []Change // with the states from before
	done    func()
}

// Lay puts a structure down as far as this tick has time for it, and the rest in the next ones. Later ones wait for earlier ones.
// done runs at the end, maybe before Lay returns.
func (b *Blocks) Lay(l *tick.Level, what *structure.Structure, how structure.Order, done func()) {
	seed := uint64(how.Seed)
	if seed == 0 {
		seed = b.rand.Uint64()
	}
	j := &laying{l: l, what: what, how: how, rand: rand.New(rand.NewPCG(seed, seed)), done: done}
	if n := len(what.Palettes); n > 0 {
		j.palette = slices.Clone(what.Palettes[j.rand.IntN(n)])
		for i, s := range j.palette {
			j.palette[i] = how.Pose.State(&b.data.Turns, s)
		}
	}
	b.lays = append(b.lays, j)
	if len(b.lays) == 1 {
		b.goOnLaying()
	}
}

// runLays gives the structures another tick.
func (b *Blocks) runLays(*tick.Tick) {
	b.laid = 0
	b.goOnLaying()
}

func (b *Blocks) goOnLaying() {
	if b.busyLaying {
		return // done has laid another one, whose turn comes
	}
	b.busyLaying = true
	defer func() { b.busyLaying = false }()
	for len(b.lays) > 0 && b.laid < laidPerTick {
		j := b.lays[0]
		if lvl := b.levels[j.l.Index]; lvl != nil && lvl.Level == j.l && !b.advanceLaying(lvl, j) {
			return
		}
		b.lays = slices.Delete(b.lays, 0, 1)
		j.done()
	}
}

// advanceLaying reports whether the structure stands.
func (b *Blocks) advanceLaying(l *level, j *laying) bool {
	for ; j.phase < 3; j.phase, j.next = j.phase+1, 0 {
		size := len(j.changes)
		if j.phase == 0 {
			size = len(j.what.Cells)
		}
		for ; j.next < size; j.next++ {
			if b.laid++; b.laid > laidPerTick {
				return false
			}
			switch j.phase {
			case 0:
				j.put(l, &j.what.Cells[j.next])
			case 1:
				if p := j.changes[j.next].Pos; l.loaded(p) {
					l.set(p, l.settle(p, l.get(p)), rigid|unplaced|sealed)
				}
			default:
				if c := j.changes[j.next]; l.loaded(c.Pos) {
					if now := l.get(c.Pos); now != c.State {
						l.announceChange(c.Pos, c.State, now)
					}
				}
			}
		}
		if j.how.Strict {
			return true
		}
	}
	return true
}

func (j *laying) put(l *level, c *structure.Cell) {
	if j.how.Integrity < 1 && j.rand.Float32() > j.how.Integrity {
		return
	}
	s := j.palette[c.Kind]
	if l.b.data.BlockOf(s).Class == "StructureVoidBlock" {
		return
	}
	at := j.how.Pose.Block(c.At)
	at.X, at.Y, at.Z = at.X+j.how.At.X, at.Y+j.how.At.Y, at.Z+j.how.At.Z
	old, ok := l.world.Get(at)
	if !ok {
		return
	}
	t := l.b.table
	if t.Liquid(old) == block.Water && t.Fluid(old).Source && t.Has(s, block.Waterlogged) {
		s = t.Put(s, block.Waterlogged, true)
	}
	if old != s {
		l.dropEntity(at)
		l.set(at, s, rigid|unplaced|sealed)
	}
	if now := l.get(at); c.Data != nil && l.kind(now) == l.kind(s) {
		data := c.Data.Clone()
		for _, name := range [...]string{"id", "x", "y", "z"} {
			data.Delete(name)
		}
		if data.Has("LootTable") {
			data.Put("LootTableSeed", j.rand.Int64())
		}
		l.b.SetEntityData(l.Level, at, data)
	}
	if old != s {
		j.changes = append(j.changes, Change{at, old})
	}
}

// Copy returns the blocks of a box of loaded chunks. Structure voids are left out.
func (b *Blocks) Copy(l *tick.Level, low, size geom.BlockPos) *structure.Structure {
	lvl := b.of(l)
	s := &structure.Structure{Size: size, Palettes: [][]registry.State{nil}}
	numbers := map[state]int32{}
	for y := range size.Y {
		for z := range size.Z {
			for x := range size.X {
				at := pos{X: low.X + x, Y: low.Y + y, Z: low.Z + z}
				now, ok := lvl.world.Get(at)
				if !ok || b.data.BlockOf(now).Class == "StructureVoidBlock" {
					continue
				}
				kind, known := numbers[now]
				if !known {
					kind = int32(len(numbers))
					numbers[now] = kind
					s.Palettes[0] = append(s.Palettes[0], now)
				}
				cell := structure.Cell{At: pos{X: x, Y: y, Z: z}, Kind: kind}
				if entity := b.data.BlockOf(now).Entity; entity != registry.None {
					if cell.Data = b.EntityData(l, at); cell.Data != nil {
						cell.Data.Put("id", string(b.data.Reg["minecraft:block_entity_type"].Key(entity)))
					}
				}
				s.Cells = append(s.Cells, cell)
			}
		}
	}
	return s
}

// Corners returns the structure blocks of a name that mark corners, up to a number of blocks away from a place.
func (b *Blocks) Corners(l *tick.Level, around geom.BlockPos, reach int32, name string) (found []geom.BlockPos) {
	lvl := b.of(l)
	for x := (around.X - reach) >> 4; x <= (around.X+reach)>>4; x++ {
		for z := (around.Z - reach) >> 4; z <= (around.Z+reach)>>4; z++ {
			c := lvl.world.Column(geom.ChunkPos{X: x, Z: z})
			if c == nil {
				continue
			}
			for _, e := range c.Entities {
				near := max(e.Pos.X-around.X, around.X-e.Pos.X, e.Pos.Z-around.Z, around.Z-e.Pos.Z) <= reach
				if !near || b.data.BlockOf(lvl.get(e.Pos)).Class != "StructureBlock" || e.Extra == nil {
					continue
				}
				mode, _ := e.Extra.String("mode")
				if called, _ := e.Extra.String("name"); mode == "CORNER" && called == name {
					found = append(found, e.Pos)
				}
			}
		}
	}
	return found
}

// updateStructure works a structure block when it gets power.
func updateStructure(l *level, p pos, _ state, _ registry.ID, _ bool) {
	e := l.entity(p)
	if e == nil || l.b.env.Structures == nil {
		return
	}
	on := l.powered(p)
	if was, _ := e.Extra.Bool("powered"); was == on {
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.PutBool("powered", on)
	if l.touched(p); on {
		l.b.env.Structures(l.Level, p)
	}
}
