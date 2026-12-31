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

// tileBlock is a block of a template on its way into the world.
type tileBlock struct {
	at    geom.BlockPos
	state uint16
	data  *nbt.Compound
}

// processor changes the blocks of a template before they are put down. It reports false for a block that does not come.
type processor interface {
	process(j *job, from geom.BlockPos, b *tileBlock) bool
}

// finisher is a processor that wants to see all blocks at the end.
type finisher interface {
	finish(j *job, from []geom.BlockPos, l []tileBlock)
}

type (
	// ignore leaves out some blocks.
	ignore struct{ in *feature.Set }
	// replaceJigsaws puts what jigsaw blocks say in their place.
	replaceJigsaws struct{ book *feature.Book }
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
	// rules replace some blocks by others.
	rules []blockRule
	// capped lets another processor change so many blocks at most.
	capped struct {
		most, least int32
		of          processor
	}
)

type blockRule struct {
	input, place feature.Rule
	near         *distanceChance
	out          uint16
	loot         string
	empty        bool // the data of the block goes
}

// distanceChance is a chance that changes with how far a block is from the middle of the structure.
type distanceChance struct {
	axis                int
	least, most         float32
	leastDist, mostDist int32
}

func (p ignore) process(_ *job, _ geom.BlockPos, b *tileBlock) bool { return !p.in.Has(b.state) }

func (p replaceJigsaws) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	if !j.p.jigsaws.Has(b.state) {
		return true
	}
	name := "minecraft:air"
	if b.data != nil {
		if n, ok := b.data.String("final_state"); ok {
			name = n
		}
	}
	s, err := p.book.Parse(name)
	if err != nil {
		return true
	}
	b.state, b.data = s, nil
	return s != j.p.void
}

// seeded returns the random numbers of a place.
func seeded(at geom.BlockPos) *random.Legacy {
	return random.NewLegacy(random.BlockSeed(at.X, at.Y, at.Z))
}

func (p *rot) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	return p.of != nil && !p.of.Has(b.state) || seeded(b.at).Float() <= p.integrity
}

func (p protect) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	return !p.in.Has(j.a.Get(b.at.X, b.at.Y, b.at.Z))
}

func (p gravity) process(j *job, from geom.BlockPos, b *tileBlock) bool {
	b.at.Y = j.a.Height(p.kind, b.at.X, b.at.Z) + p.offset + from.Y
	return true
}

func (p rules) process(j *job, from geom.BlockPos, b *tileBlock) bool {
	r := seeded(b.at)
	there := j.a.Get(b.at.X, b.at.Y, b.at.Z)
	for i := range p {
		k := &p[i]
		if !k.input.Matches(j.a, b.state, b.at.Y, r) || !k.place.Matches(j.a, there, b.at.Y, r) || k.near != nil && !k.near.holds(b.at, j.middle, r) {
			continue
		}
		b.state = k.out
		switch {
		case k.loot != "":
			d := nbt.NewCompound()
			if b.data != nil {
				d = b.data.Copy()
			}
			b.data = d.Put("LootTable", k.loot).Put("LootTableSeed", r.Long())
		case k.empty:
			b.data = nil
		}
		return true
	}
	return true
}

func (c *distanceChance) holds(at, middle geom.BlockPos, r random.Source) bool {
	d := [3]int32{at.X - middle.X, at.Y - middle.Y, at.Z - middle.Z}[c.axis]
	d = max(d, -d)
	t := float32(d-c.leastDist) / float32(c.mostDist-c.leastDist)
	chance := c.least + float32(min(max(t, 0), 1)*(c.most-c.least))
	return r.Float() <= chance
}

func (p *capped) process(*job, geom.BlockPos, *tileBlock) bool { return true }

func (p *capped) finish(j *job, from []geom.BlockPos, l []tileBlock) {
	if len(l) == 0 || p.most == 0 {
		return
	}
	r := random.NewLegacy(j.a.Seed).ForkPositional().At(j.at.X, j.at.Y, j.at.Z)
	n := p.least
	if p.most > p.least {
		n = random.Between(r, p.least, p.most)
	}
	if n = min(n, int32(len(l))); n < 1 {
		return
	}
	order := make([]int, len(l))
	for i := range order {
		order[i] = i
	}
	random.Shuffle(r, order)
	for _, i := range order {
		b := l[i]
		if p.of.process(j, from[i], &b) && b != l[i] {
			l[i] = b
			if n--; n == 0 {
				return
			}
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
		l = append(l, one)
	}
	return l, nil
}

func (p *Planner) processor(raw json.RawMessage) (processor, error) {
	var f struct {
		Type      string          `json:"processor_type"`
		Integrity float32         `json:"integrity"`
		Rottable  json.RawMessage `json:"rottable_blocks"`
		Value     string
		Blocks    json.RawMessage
		Rules     []struct {
			Input    json.RawMessage `json:"input_predicate"`
			Place    json.RawMessage `json:"location_predicate"`
			Position json.RawMessage `json:"position_predicate"`
			Out      json.RawMessage `json:"output_state"`
			Data     json.RawMessage `json:"block_entity_modifier"`
		}
		Delegate json.RawMessage
		Limit    json.RawMessage
		Map      string `json:"heightmap"`
		Offset   int32
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	switch strings.TrimPrefix(f.Type, "minecraft:") {
	case "nop":
		return ignore{p.book.Blocks(nil)}, nil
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
		if f.Map != "WORLD_SURFACE_WG" {
			return nil, fmt.Errorf("%w: gravity by %s", ErrUnsupported, f.Map)
		}
		return gravity{feature.SurfaceOfGround, f.Offset}, nil
	case "jigsaw_replacement":
		return replaceJigsaws{p.book}, nil
	case "capped":
		of, err := p.processor(f.Delegate)
		if err != nil {
			return nil, err
		}
		c := &capped{of: of}
		if json.Unmarshal(f.Limit, &c.most) == nil {
			c.least = c.most
			return c, nil
		}
		var span struct {
			Type string
			Low  int32 `json:"min_inclusive"`
			High int32 `json:"max_inclusive"`
		}
		if err := json.Unmarshal(f.Limit, &span); err != nil || span.Type != "minecraft:uniform" {
			return nil, fmt.Errorf("%w: the limit %s", ErrUnsupported, f.Limit)
		}
		c.least, c.most = span.Low, span.High
		return c, nil
	case "rule":
		var l rules
		for _, r := range f.Rules {
			var one blockRule
			var err error
			if one.input, err = p.book.Rule(r.Input); err != nil {
				return nil, err
			}
			if one.place, err = p.book.Rule(r.Place); err != nil {
				return nil, err
			}
			if one.out, err = p.book.State(r.Out); err != nil {
				return nil, err
			}
			if len(r.Position) > 0 {
				if one.near, err = readDistance(r.Position); err != nil {
					return nil, err
				}
			}
			if len(r.Data) > 0 {
				var m struct {
					Type string
					Loot string `json:"loot_table"`
				}
				if err := json.Unmarshal(r.Data, &m); err != nil {
					return nil, err
				}
				switch m.Type {
				case "minecraft:append_loot":
					one.loot = m.Loot
				case "minecraft:clear":
					one.empty = true
				case "minecraft:passthrough":
				default:
					return nil, fmt.Errorf("%w: %s", ErrUnsupported, r.Data)
				}
			}
			l = append(l, one)
		}
		return l, nil
	}
	return nil, fmt.Errorf("%w: the processor %q", ErrUnsupported, f.Type)
}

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
		return &distanceChance{strings.Index("xyz", f.Axis), f.Least, f.Most, f.Near, f.Far}, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupported, raw)
}
