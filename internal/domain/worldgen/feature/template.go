package feature

// Measured with src/measure/tmpl.py, well.py and well2.py of the oracle: 576 places of lopsided templates and 256 desert wells. They show
// which draw decides what, where the corner lies, which seeds the loot has and which blocks are looked at again.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["template"] = (*Book).template }

// Templates is what Files may also do: find the blocks of a structure.
type Templates interface {
	Structure(id string) ([]byte, error)
}

// template puts down one of some files with blocks, turned by chance around its middle.
type template struct {
	weighted[*[4]print]
	falls, pointed *Set
	springs        *Set   // water that does not run
	loot           string // of the blocks that hold some, or nothing
}

// print is a file turned one way, with everything counted from the place of the feature.
type print struct {
	cells []printed
	rim   [][3]int32 // the places beside them
	rows  [][3]int32 // spikes, whose form depends on what is above and below
}

// printed is a block of a file.
type printed struct {
	x, y, z int32
	state   State
	soaked  State         // what it is when it takes the place of a spring of water
	moves   bool          // it falls, or has a fluid that runs
	data    *nbt.Compound // what a block with loot holds
}

func (b *Book) template(o *object) (Feature, error) {
	files, ok := b.files.(Templates)
	if !ok {
		return nil, fmt.Errorf("template: no files with blocks are at hand")
	}
	t := &template{falls: b.Classes("SandBlock", "ColoredFallingBlock", "BrushableBlock"), pointed: b.pointed()}
	t.springs = b.springs()
	var holders *Set
	if o.has("processors") {
		holders = b.lootOnly(o, t)
	}
	for _, raw := range o.list("templates") {
		e := open(raw, "")
		in := entry[*[4]print]{weight: e.integer("weight", 1)}
		data := open(e.raw("data"), "")
		id := data.text("id")
		e.fail(data.end())
		if err := e.end(); err != nil {
			o.fail(err)
			continue
		}
		p, err := b.prints(files, id, t, holders)
		if err != nil {
			o.fail(fmt.Errorf("%s: %w", id, err))
			continue
		}
		in.data = p
		t.entries = append(t.entries, in)
		t.sum += in.weight
	}
	return t, o.end()
}

// lootOnly reads the only processor that features have: a rule that gives loot to all blocks of a kind.
func (b *Book) lootOnly(o *object, t *template) *Set {
	list := open(o.raw("processors"), "")
	all := list.list("processors")
	o.fail(list.end())
	if len(all) != 1 {
		o.fail(fmt.Errorf("template: %d processors: %w", len(all), ErrUnsupported))
		return nil
	}
	p := open(all[0], "processor_type")
	if p.kind != "rule" {
		o.fail(p.unknown("processor"))
		return nil
	}
	rules := p.list("rules")
	o.fail(p.end())
	if len(rules) != 1 {
		o.fail(fmt.Errorf("template: %d rules: %w", len(rules), ErrUnsupported))
		return nil
	}
	r := open(rules[0], "")
	to := b.stateOf(r, "output_state")
	change, where, what := open(r.raw("block_entity_modifier"), "type"), open(r.raw("location_predicate"), "predicate_type"), open(r.raw("input_predicate"), "predicate_type")
	o.fail(r.end())
	if change.kind != "append_loot" || where.kind != "always_true" || what.kind != "block_match" {
		o.fail(fmt.Errorf("template: a rule of %s, %s and %s: %w", change.kind, where.kind, what.kind, ErrUnsupported))
		return nil
	}
	t.loot = change.text("loot_table")
	from, err := b.Named(what.text("block"))
	o.fail(err)
	o.fail(change.end())
	o.fail(where.end())
	o.fail(what.end())
	if err == nil && !from.Has(to) {
		o.fail(fmt.Errorf("template: a rule that changes a block: %w", ErrUnsupported))
	}
	return from
}

// prints reads a file and turns it in all four ways.
func (b *Book) prints(files Templates, id string, t *template, holders *Set) (*[4]print, error) {
	raw, err := files.Structure(id)
	if err != nil {
		return nil, err
	}
	tag, err := structure.Unpack(raw)
	if err != nil {
		return nil, err
	}
	s, err := structure.Read(b.Data, tag)
	if err != nil {
		return nil, err
	}
	if len(s.Palettes) != 1 || len(s.Bodies) > 0 {
		return nil, fmt.Errorf("%d palettes and %d entities: %w", len(s.Palettes), len(s.Bodies), ErrUnsupported)
	}
	out := &[4]print{}
	for turn := range out {
		how, p := structure.Pose{Turn: structure.Turn(turn)}, &out[turn]
		taken := make(map[[3]int32]bool, len(s.Cells))
		for _, c := range s.Cells {
			at := c.At
			at.X -= s.Size.X / 2
			at.Z -= s.Size.Z / 2
			at = how.Block(at)
			to := State(how.State(&b.Data.Turns, s.Palettes[0][c.Kind]))
			in := printed{x: at.X, y: at.Y, z: at.Z, state: to, soaked: b.With(to, "waterlogged", "true"), moves: b.Fluid(to).Amount > 0 || t.falls.Has(to)}
			switch {
			case holders != nil && holders.Has(to):
				if in.data = c.Data.Clone(); in.data == nil {
					in.data = nbt.NewCompound()
				}
				in.data.Put("LootTable", t.loot)
			case c.Data != nil:
				return nil, fmt.Errorf("a block with data: %w", ErrUnsupported)
			}
			p.cells = append(p.cells, in)
			if t.pointed.Has(to) {
				p.rows = append(p.rows, [3]int32{at.X, at.Y, at.Z})
			}
			taken[[3]int32{at.X, at.Y, at.Z}] = true
		}
		beside := map[[3]int32]bool{}
		for _, c := range p.cells {
			for _, d := range allSides {
				if n := [3]int32{c.x + d[0], c.y + d[1], c.z + d[2]}; !taken[n] && !beside[n] {
					beside[n] = true
					p.rim = append(p.rim, n)
				}
			}
		}
	}
	return out, nil
}

func (t *template) Place(a *Area, r random.Source, x, y, z int32) bool {
	if len(t.entries) == 0 {
		return false
	}
	p := &t.entries[t.pick(r)].data[r.IntN(4)]
	r.Int() // not measured: what this number is for. It is taken, and nothing in the samples depends on it
	for i := range p.cells {
		c := &p.cells[i]
		px, py, pz := x+c.x, y+c.y, z+c.z
		s := c.state
		if c.soaked != s && t.springs.Has(a.Get(px, py, pz)) {
			s = c.soaked
		}
		if !a.Set(px, py, pz, s) {
			continue
		}
		if c.moves || s != c.state {
			a.wakeUp(px, py, pz, s)
		}
		if c.data != nil {
			seed := random.NewLegacy(random.BlockSeed(px, py, pz)).Long()
			a.PutTile(px, py, pz, c.data.Clone().Put("LootTableSeed", seed))
		}
	}
	for _, d := range p.rows {
		if t.pointed.Has(a.Get(x+d[0], y+d[1], z+d[2])) {
			a.fitSpike(x+d[0], y+d[1], z+d[2])
		}
	}
	for _, d := range p.rim {
		px, py, pz := x+d[0], y+d[1], z+d[2]
		if s := a.Get(px, py, pz); t.falls.Has(s) || a.Fluid(s).Amount > 0 {
			a.wakeUp(px, py, pz, s)
		}
	}
	return true
}

// wakeUp has a block that falls or runs looked at as soon as the chunk is part of the world. Water and lava that is no source waits only beside one: in 55 mansions of 26.4.1 all 110 blocks
// with a source beside them and none of 605 others (ost_water.py), and the lava that falls in giant portals 2 of 2 times with one and not without (tem_port38.py).
func (a *Area) wakeUp(x, y, z int32, s State) {
	if f := a.Fluid(s); f.Amount > 0 {
		if f.Source || a.fed(x, y, z, s) {
			a.Later(x, y, z, true, f.Fluid, 0)
		}
		return
	}
	a.Later(x, y, z, false, a.Block(s), 0)
}

// springs are the states with water that does not run, also those of blocks that stand in it.
func (b *Book) springs() *Set {
	water, err := b.Parse("minecraft:water")
	if err != nil {
		return b.Blocks(nil)
	}
	return b.Where(func(s *registry.StateInfo) bool {
		f := &b.Data.Fluids[s.Fluid]
		return f.Source && f.Fluid == b.Fluid(water).Fluid
	})
}
