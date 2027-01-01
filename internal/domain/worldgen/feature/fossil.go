package feature

// Measured with src/measure/fossil.py to fossil6.py of the oracle: 576 fossils in solid rock show the numbers, 1600 below flat land and at
// the bottom of the world the depth, 573 below hills the height of the land that counts, and 2880 among holes with air, water and lava,
// with four limits, which corners decide.

import (
	"encoding/json"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["fossil"] = (*Book).fossil }

// fossil is a file of bones deep in the ground, with another file of ore laid over it. Both are partly gone.
type fossil struct {
	bones, ore []rotten // by file
	emptiest   int      // corners of the box that may be empty
	empty      *Set     // what an empty corner is
}

// rotten is a file whose blocks come by chance.
type rotten struct {
	size  geom.BlockPos
	turns [4][]relic // seen from the lowest corner of the turned box
	stays float32    // how likely a block comes
	keep  *Set       // what is not replaced
}

type relic struct {
	x, y, z int32
	state   State
}

// How far below the surface a fossil lies at least, and how many heights there are.
const (
	fossilDepth  = 15
	fossilRange  = 10
	fossilBottom = 10 // and how far it stays above the bottom of the world
)

func (b *Book) fossil(o *object) (Feature, error) {
	files, ok := b.files.(Templates)
	if !ok {
		return nil, fmt.Errorf("fossil: no files with blocks are at hand")
	}
	f := &fossil{emptiest: int(o.integer("max_empty_corners_allowed"))}
	var err error
	f.empty, err = b.Named("air", "cave_air", "void_air", "water", "lava")
	o.fail(err)
	f.bones = b.rottenFiles(o, files, "fossil_structures", "fossil_processors")
	f.ore = b.rottenFiles(o, files, "overlay_structures", "overlay_processors")
	if o.err == nil && (len(f.bones) != len(f.ore) || len(f.bones) == 0) {
		o.fail(fmt.Errorf("fossil: %d files of bones and %d of ore", len(f.bones), len(f.ore)))
	}
	return f, o.end()
}

func (b *Book) rottenFiles(o *object, files Templates, names, processors string) (l []rotten) {
	like, into := b.rot(o, processors)
	if o.err != nil {
		o.names(names)
		return nil
	}
	for _, id := range o.names(names) {
		raw, err := files.Structure(id)
		if err != nil {
			o.fail(err)
			continue
		}
		tag, err := structure.Unpack(raw)
		if err != nil {
			o.fail(err)
			continue
		}
		s, err := structure.Read(b.Data, tag)
		if err == nil && (len(s.Palettes) != 1 || len(s.Bodies) > 0 || s.HasData()) {
			err = fmt.Errorf("%s: more than blocks: %w", id, ErrUnsupported)
		}
		if err != nil {
			o.fail(err)
			continue
		}
		r := like
		r.size = s.Size
		for turn := range r.turns {
			how := structure.Pose{Turn: structure.Turn(turn)}
			low, _ := how.Box(s.Size)
			for _, c := range s.Cells {
				at, state := how.Block(c.At), State(s.Palettes[0][c.Kind])
				if to, ok := into[b.Block(state)]; ok {
					state = to
				}
				state = State(how.State(&b.Data.Turns, registry.State(state)))
				r.turns[turn] = append(r.turns[turn], relic{at.X - low.X, at.Y - low.Y, at.Z - low.Z, state})
			}
		}
		l = append(l, r)
	}
	return l
}

// rot reads the processors of a fossil: how much stays, what is not replaced, and blocks that become others.
func (b *Book) rot(o *object, field string) (r rotten, into map[registry.ID]State) {
	r, into = rotten{stays: 1, keep: b.Blocks(nil)}, map[registry.ID]State{}
	raw := o.raw(field)
	if id, ok := name(raw); ok {
		var err error
		if raw, err = b.files.JSON("processor_list", id); err != nil {
			o.fail(err)
			return r, into
		}
	}
	list := open(raw, "")
	for _, raw := range list.list("processors") {
		p := open(raw, "processor_type")
		switch p.kind {
		case "block_rot":
			r.stays = float32(p.number("integrity"))
		case "protected_blocks":
			r.keep = b.named(p, "value")
		case "rule":
			for _, raw := range p.list("rules") {
				b.becomes(p, raw, into)
			}
		default:
			o.fail(p.unknown("processor"))
			return r, into
		}
		o.fail(p.end())
	}
	o.fail(list.end())
	return r, into
}

// becomes reads a rule that always turns one block into another.
func (b *Book) becomes(o *object, raw json.RawMessage, into map[registry.ID]State) {
	r := open(raw, "")
	to := b.stateOf(r, "output_state")
	where, what := open(r.raw("location_predicate"), "predicate_type"), open(r.raw("input_predicate"), "predicate_type")
	o.fail(r.end())
	if where.kind != "always_true" || what.kind != "block_match" {
		o.fail(fmt.Errorf("a rule of %s and %s: %w", where.kind, what.kind, ErrUnsupported))
		return
	}
	from, err := b.Parse(what.text("block"))
	o.fail(err)
	o.fail(where.end())
	o.fail(what.end())
	into[b.Block(from)] = to
}

func (f *fossil) Place(a *Area, r random.Source, x, y, z int32) bool {
	turn := r.IntN(4)
	file := r.IntN(int32(len(f.bones)))
	bones := &f.bones[file]
	wide, deep := bones.size.X, bones.size.Z
	if turn&1 != 0 {
		wide, deep = deep, wide
	}
	x, z = x-wide/2, z-deep/2
	land := y // or the lowest ground above the fossil
	for px := x; px < x+wide; px++ {
		for pz := z; pz < z+deep; pz++ {
			land = min(land, a.Height(FloorOfGround, px, pz))
		}
	}
	y = max(land-fossilDepth-r.IntN(fossilRange), a.Bottom+fossilBottom)
	empty := 0
	for i := range int32(8) {
		if f.empty.Has(a.Get(x+(i&1)*(wide-1), y+(i>>1&1)*(bones.size.Y-1), z+(i>>2)*(deep-1))) {
			empty++
		}
	}
	if empty > f.emptiest {
		return false
	}
	bones.lay(a, r, int(turn), x, y, z)
	f.ore[file].lay(a, r, int(turn), x, y, z)
	return true
}

func (t *rotten) lay(a *Area, r random.Source, turn int, x, y, z int32) {
	r.Int() // not measured: what this number is for. Templates take it as well
	l := a.grown.step[:0]
	for i := range t.turns[turn] {
		c := &t.turns[turn][i]
		if r.Float() < t.stays && !t.keep.Has(a.Get(x+c.x, y+c.y, z+c.z)) {
			a.Set(x+c.x, y+c.y, z+c.z, c.state)
			l = append(l, [3]int32{x + c.x, y + c.y, z + c.z})
		}
	}
	for _, p := range l { // fluids beside it are looked at again
		for _, d := range allSides {
			px, py, pz := p[0]+d[0], p[1]+d[1], p[2]+d[2]
			if s := a.Get(px, py, pz); a.Fluid(s).Amount > 0 {
				a.wakeUp(px, py, pz, s)
			}
		}
	}
	a.grown.step = l
}
