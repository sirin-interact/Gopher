package building

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Everything in this file comes from four worlds full of pieces that ask one question each (jig_proc.py, jig_proc2.py and jig_proc3.py in
// src/measure of the oracle make them, jig60.py to jig70.py try the readings). TestProcessorLabs builds them again, block by block.

// tileBlock is a block of a template on its way into the world.
type tileBlock struct {
	at    geom.BlockPos
	state uint16
	data  *nbt.Compound
	says  *jigsawCell // of a jigsaw block of the template
}

// processor changes the blocks of a template before they are put down. It reports false for a block that does not come. from is the place in
// the template, before it is turned.
type processor interface {
	process(j *job, from geom.BlockPos, b *tileBlock) bool
}

// finisher is a processor that wants to see all blocks of a template, also those outside of the chunk and of the world. It comes after all
// other processors have seen them, wherever it stands in the list.
type finisher interface {
	finish(j *job, from []geom.BlockPos, l []placed)
}

type (
	// ignore leaves out some blocks.
	ignore struct{ in *feature.Set }
	// unveil puts what jigsaw blocks say in their place.
	unveil struct{}
	// rot leaves out blocks by chance.
	rot struct {
		integrity float32
		of        *feature.Set // nil for all blocks
	}
	// protect keeps blocks that are there already.
	protect struct{ in *feature.Set }
	// gravity lets each column follow the ground.
	gravity struct {
		kind   int
		offset int32
	}
	// rules replace some blocks by others. The first one that holds for a block counts.
	rules struct {
		list []blockRule
		some *feature.Set // the states that one of them may hold for
	}
	// capped lets another processor change so many blocks at most.
	capped struct {
		least, most int32
		of          processor
	}
)

// blockRule asks about the block of the template, then about the one that is there, then about the place. It asks no further than to the first no.
type blockRule struct {
	input, place feature.Rule
	in           *feature.Set // what input may hold for
	anywhere     bool         // place holds always
	near         *distanceChance
	out          uint16
	loot         string
	empty        bool // the data of the block becomes empty
}

// distanceChance is a chance that changes with how far a block is from the middle of the first piece of the structure.
type distanceChance struct {
	axis                int
	least, most         float32
	leastDist, mostDist int32
}

// seeded returns the random numbers of a place. Each processor that needs some begins with the first one again. The generator is kept in the
// scratch of the job, so that no place makes one.
func (j *job) seeded(at geom.BlockPos) *random.Legacy {
	return j.seededWith(random.BlockSeed(at.X, at.Y, at.Z))
}

// seededWith returns the random numbers of a seed.
func (j *job) seededWith(seed int64) *random.Legacy {
	j.scratch.rng.SetSeed(seed)
	return &j.scratch.rng
}

func (p ignore) process(_ *job, _ geom.BlockPos, b *tileBlock) bool { return !p.in.Has(b.state) }

func (unveil) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	if b.says != nil && !j.keeps {
		b.state, b.data = b.says.state, nil
		return b.state != j.p.void // one of the template itself comes, though
	}
	return true
}

// A block whose number is exactly the chance stays.
func (p *rot) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	return p.of != nil && !p.of.Has(b.state) || j.seeded(b.at).Float() <= p.integrity
}

func (p protect) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	return !p.in.Has(j.a.Get(b.at.X, b.at.Y, b.at.Z))
}

// A block that was above the world where the template lies does not come, though the ground is in it: 177 of 177 in a piece at 319.
func (p gravity) process(j *job, from geom.BlockPos, b *tileBlock) bool {
	if b.at.Y < j.box.Y0 || b.at.Y > j.box.Y1 {
		return false
	}
	b.at.Y = j.a.Height(p.kind, b.at.X, b.at.Z) + p.offset + from.Y
	return true
}

func (p *rules) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	if !p.some.Has(b.state) {
		return true
	}
	r := j.seeded(b.at)
	for i := range p.list {
		k := &p.list[i]
		if !k.in.Has(b.state) || !k.input.Matches(j.a, b.state, b.at.Y, r) ||
			!k.anywhere && !k.place.Matches(j.a, j.a.Get(b.at.X, b.at.Y, b.at.Z), b.at.Y, r) || k.near != nil && !k.near.holds(b.at, j.middle, r) {
			continue
		}
		b.state = k.out
		switch {
		case k.loot != "": // the seed is what comes after the numbers of the rules
			d := nbt.NewCompound()
			if b.data != nil {
				d = b.data.Copy()
			}
			b.data = d.Put("LootTable", k.loot).Put("LootTableSeed", r.Long())
		case k.empty: // not nothing: a chest that comes so is there at once and takes its number, as one without data does not
			b.data = nbt.NewCompound()
		}
		return true
	}
	return true
}

// A number that is exactly the chance is enough here, unlike in the predicates of blocks.
func (c *distanceChance) holds(at, middle geom.BlockPos, r random.Source) bool {
	d := [3]int32{at.X - middle.X, at.Y - middle.Y, at.Z - middle.Z}[c.axis]
	d = max(d, -d)
	t := float32(d-c.leastDist) / float32(c.mostDist-c.leastDist)
	return r.Float() <= c.least+min(max(t, 0), 1)*(c.most-c.least)
}

func (p *capped) process(*job, geom.BlockPos, *tileBlock) bool { return true }

// finish goes through the blocks in an order by chance until enough of them have changed. One that the other processor would leave out stays and
// does not count.
func (p *capped) finish(j *job, from []geom.BlockPos, l []placed) {
	if len(l) == 0 {
		return
	}
	r := j.seededWith(random.BlockSeed(j.at.X, j.at.Y, j.at.Z) ^ j.p.lot)
	n := p.least
	if p.most > p.least {
		n = random.Between(r, p.least, p.most)
	}
	order := j.scratch.order[:0]
	for i := range l {
		order = append(order, i)
	}
	j.scratch.order = order
	random.Shuffle(r, order)
	for _, i := range order {
		if n <= 0 {
			return
		}
		was := &l[i]
		b := tileBlock{at: was.at, state: was.state, data: was.data}
		if p.of.process(j, from[i], &b) && (b.state != was.state || b.data != was.data) {
			was.state, was.data = b.state, b.data
			n--
		}
	}
}

// processors reads the name of a list of processors, or the list itself.
func (p *Planner) processors(raw json.RawMessage) ([]processor, error) {
	var id string
	if json.Unmarshal(raw, &id) == nil {
		if l, ok := p.lists[id]; ok {
			return l, nil
		}
		file, err := p.Files.JSON("processor_list", id)
		if err != nil {
			return nil, err
		}
		l, err := p.processors(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		p.lists[id] = l
		return l, nil
	}
	var f struct{ Processors []json.RawMessage }
	if json.Unmarshal(raw, &f.Processors) != nil {
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
	}
	var l []processor
	for _, raw := range f.Processors {
		one, err := p.processor(raw)
		if err != nil {
			return nil, err
		}
		if one != nil {
			l = append(l, one)
		}
	}
	return l, nil
}

// processor reads one. It is nil for one that does nothing.
func (p *Planner) processor(raw json.RawMessage) (processor, error) {
	var f struct {
		Type      string          `json:"processor_type"`
		Integrity float32         `json:"integrity"`
		Rottable  json.RawMessage `json:"rottable_blocks"`
		Value     string
		Rules     []ruleFile
		Delegate  json.RawMessage
		Limit     json.RawMessage
		Map       string `json:"heightmap"`
		Offset    int32
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	switch strings.TrimPrefix(f.Type, "minecraft:") {
	case "nop":
		return nil, nil
	case "block_rot":
		r := &rot{integrity: f.Integrity}
		if len(f.Rottable) > 0 {
			var err error
			if r.of, err = p.book.NamedIn(f.Rottable); err != nil {
				return nil, err
			}
		}
		return r, nil
	case "protected_blocks":
		return protect{p.book.Tag(key.Key(f.Value))}, nil
	case "gravity":
		// not measured: MOTION_BLOCKING where something else than the ground is there already, as other pieces. No file of the game asks for it.
		kind, ok := map[string]int{"WORLD_SURFACE_WG": feature.SurfaceOfGround, "OCEAN_FLOOR_WG": feature.FloorOfGround, "MOTION_BLOCKING": feature.Blocking}[f.Map]
		if !ok {
			return nil, fmt.Errorf("%w: gravity by %s", ErrUnsupported, f.Map)
		}
		return gravity{kind, f.Offset}, nil
	case "capped":
		return p.capped(f.Delegate, f.Limit)
	case "rule":
		return p.rules(f.Rules)
	}
	return nil, fmt.Errorf("%w: the processor %q", ErrUnsupported, f.Type)
}

func (p *Planner) capped(delegate, limit json.RawMessage) (processor, error) {
	of, err := p.processor(delegate)
	if of == nil || err != nil {
		return nil, err
	}
	c := &capped{of: of}
	if json.Unmarshal(limit, &c.most) == nil {
		c.least = c.most
		return c, nil
	}
	var span struct {
		Type string
		Low  int32 `json:"min_inclusive"`
		High int32 `json:"max_inclusive"`
	}
	if err := json.Unmarshal(limit, &span); err != nil || span.Type != "minecraft:uniform" {
		return nil, fmt.Errorf("%w: the limit %s", ErrUnsupported, limit)
	}
	c.least, c.most = span.Low, span.High
	return c, nil
}

// ruleFile is one rule as the files have it.
type ruleFile struct {
	Input    json.RawMessage `json:"input_predicate"`
	Place    json.RawMessage `json:"location_predicate"`
	Position json.RawMessage `json:"position_predicate"`
	Out      json.RawMessage `json:"output_state"`
	Data     json.RawMessage `json:"block_entity_modifier"`
}

func (p *Planner) rules(files []ruleFile) (processor, error) {
	l := &rules{some: p.book.Blocks(nil)}
	for _, f := range files {
		var one blockRule
		var err error
		if one.input, err = p.book.Rule(f.Input); err != nil {
			return nil, err
		}
		if one.place, err = p.book.Rule(f.Place); err != nil {
			return nil, err
		}
		if one.out, err = p.book.State(f.Out); err != nil {
			return nil, err
		}
		if len(f.Position) > 0 {
			if one.near, err = readDistance(f.Position); err != nil {
				return nil, err
			}
		}
		if len(f.Data) > 0 {
			var m struct {
				Type string
				Loot string `json:"loot_table"`
			}
			if err := json.Unmarshal(f.Data, &m); err != nil {
				return nil, err
			}
			switch m.Type {
			case "minecraft:append_loot":
				one.loot = m.Loot
			case "minecraft:clear":
				one.empty = true
			case "minecraft:passthrough":
			default:
				return nil, fmt.Errorf("%w: %s", ErrUnsupported, f.Data)
			}
		}
		one.in, one.anywhere = p.book.Within(one.input), p.book.Always(one.place)
		l.some = p.book.Either(l.some, one.in)
		l.list = append(l.list, one)
	}
	return l, nil
}

// readDistance reads where a rule holds, or nil for everywhere. What a file does not tell is the height, and nothing at the near end.
func readDistance(raw json.RawMessage) (*distanceChance, error) {
	f := struct {
		Type  string  `json:"predicate_type"`
		Axis  string  `json:"axis"`
		Least float32 `json:"min_chance"`
		Most  float32 `json:"max_chance"`
		Near  int32   `json:"min_dist"`
		Far   int32   `json:"max_dist"`
	}{Axis: "y"}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	switch f.Type {
	case "minecraft:always_true":
		return nil, nil
	case "minecraft:axis_aligned_linear_pos":
		axis := strings.Index("xyz", f.Axis)
		if axis < 0 || len(f.Axis) != 1 {
			return nil, fmt.Errorf("the axis %q", f.Axis)
		}
		return &distanceChance{axis, f.Least, f.Most, f.Near, f.Far}, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupported, raw)
}
