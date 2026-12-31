package building

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const emptyPool = "minecraft:empty"

// pool is a list of pieces of which one comes to a joint.
type pool struct {
	id       string
	all      []*element // each as often as its weight says
	fallback *pool
	tallest  int32 // of the pieces, without a turn
}

// element is an entry of a pool.
type element struct {
	kind     string // empty, single, legacy, list or feature
	template *template
	parts    []*element // of a list
	rigid    bool       // it stays in one piece, and does not follow the ground
	saved    *nbt.Compound
	raw      elementFile
	procs    []processor
	feature  *feature.Placed
}

type elementFile struct {
	Type       string            `json:"element_type"`
	Location   string            `json:"location"`
	Processors json.RawMessage   `json:"processors"`
	Projection string            `json:"projection"`
	Liquids    string            `json:"override_liquid_settings"`
	Elements   []json.RawMessage `json:"elements"`
	Feature    json.RawMessage   `json:"feature"`
}

// joint is a jigsaw block of a template.
type joint struct {
	at                 geom.BlockPos
	front, top         geom.Face
	name, target, pool string
	rolls              bool  // it fits any way up
	first, soon        int32 // of the joints with a higher number the pieces are chosen, and go on, earlier
}

// pool reads one with everything that it leads to. An unknown one is nil.
func (p *Planner) pool(id string) (*pool, error) {
	if v, ok := p.pools[id]; ok {
		return v, nil
	}
	raw, err := p.Files.JSON("template_pool", id)
	if err != nil {
		if id == emptyPool {
			v := &pool{id: id}
			v.fallback = v
			p.pools[id] = v
			return v, nil
		}
		p.pools[id] = nil
		return nil, nil // the game goes on without it as well
	}
	var f struct {
		Fallback string
		Elements []struct {
			Element json.RawMessage
			Weight  int
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	v := &pool{id: id}
	p.pools[id] = v
	for _, e := range f.Elements {
		one, err := p.element(e.Element)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		for range e.Weight {
			v.all = append(v.all, one)
		}
		if one.kind != "empty" {
			v.tallest = max(v.tallest, one.box(0, geom.BlockPos{}).tall())
		}
	}
	if v.fallback, err = p.pool(f.Fallback); err != nil {
		return nil, err
	}
	if v.fallback == nil {
		return nil, fmt.Errorf("%s: there is no pool %s", id, f.Fallback)
	}
	for _, e := range v.all {
		if err := p.follow(e); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// follow reads the pools that the joints of an element name.
func (p *Planner) follow(e *element) error {
	if e.kind == "empty" {
		return nil
	}
	for _, j := range e.joints(0) {
		if _, err := p.pool(j.pool); err != nil {
			return err
		}
	}
	return nil
}

func (p *Planner) element(raw json.RawMessage) (*element, error) {
	e := &element{}
	if err := json.Unmarshal(raw, &e.raw); err != nil {
		return nil, err
	}
	e.rigid = e.raw.Projection == "rigid"
	e.kind = strings.TrimSuffix(strings.TrimPrefix(e.raw.Type, "minecraft:"), "_pool_element")
	e.saved = nbt.NewCompound()
	switch e.kind {
	case "empty":
		e.saved.Put("element_type", e.raw.Type)
		return e, nil
	case "single", "legacy_single":
		t, err := p.template(e.raw.Location)
		if err != nil {
			return nil, err
		}
		e.template = t
		var id string
		if json.Unmarshal(e.raw.Processors, &id) == nil {
			e.saved.Put("processors", id)
		} else {
			e.saved.Put("processors", nbt.NewCompound().Put("processors", nbt.NewList(nbt.End)))
		}
		e.saved.Put("location", e.raw.Location)
		own, err := p.processors(e.raw.Processors)
		if err != nil {
			return nil, err
		}
		if e.kind == "single" {
			e.procs = append(e.procs, p.noMarkers)
		}
		e.procs = append(append(e.procs, replaceJigsaws{p.book}), own...)
		if !e.rigid {
			e.procs = append(e.procs, gravity{feature.SurfaceOfGround, -1})
		}
		if e.kind != "single" {
			e.procs = append(e.procs, p.noAir)
		}
		if e.raw.Liquids != "" {
			e.saved.Put("override_liquid_settings", e.raw.Liquids)
		}
	case "list":
		l := nbt.NewList(nbt.CompoundKind)
		for _, one := range e.raw.Elements {
			part, err := p.element(one)
			if err != nil {
				return nil, err
			}
			part.rigid = e.rigid
			part.saved.Put("element_type", part.raw.Type).Put("projection", e.raw.Projection)
			e.parts = append(e.parts, part)
			l.Items = append(l.Items, part.saved)
		}
		if len(e.parts) == 0 {
			return nil, fmt.Errorf("a list without elements")
		}
		e.saved.Put("elements", l)
	case "feature":
		var id string
		if json.Unmarshal(e.raw.Feature, &id) != nil {
			return nil, fmt.Errorf("%w: a feature without a name in a pool", ErrUnsupported)
		}
		e.saved.Put("feature", id)
		var err error
		if e.feature, err = p.book.Placed(e.raw.Feature); err != nil && !errors.Is(err, feature.ErrUnsupported) {
			return nil, err
		}
		if e.feature == nil {
			e.feature = &feature.Placed{Feature: nowhere{}}
		}
	default:
		return nil, fmt.Errorf("%w: a %q in a pool", ErrUnsupported, e.raw.Type)
	}
	return e, nil
}

// save returns the element as chunks have it.
func (e *element) save() *nbt.Compound {
	return e.saved.Copy().Put("element_type", e.raw.Type).Put("projection", e.raw.Projection)
}

func (e *element) box(turn structure.Turn, at geom.BlockPos) Box {
	switch e.kind {
	case "feature":
		return Box{at.X, at.Y, at.Z, at.X, at.Y, at.Z}
	case "list":
		var b Box
		first := true
		for _, p := range e.parts {
			if p.kind == "empty" {
				continue
			}
			if first {
				b, first = p.box(turn, at), false
			} else {
				b = b.with(p.box(turn, at))
			}
		}
		return b
	}
	return e.template.box(turn, at)
}

// ofFeature is the joint of a feature: it stands on another one, whatever name that asks for.
var ofFeature = []joint{{front: geom.Down, top: geom.South, target: emptyPool, pool: emptyPool, rolls: true}}

// joints returns the joints of the element after a turn, as seen from its corner.
func (e *element) joints(turn structure.Turn) []joint {
	switch e.kind {
	case "feature":
		return ofFeature
	case "list":
		return e.parts[0].joints(turn)
	}
	return e.template.joints[turn]
}

// shuffled returns the joints in the order in which they get their pieces.
func (e *element) shuffled(r random.Source, turn structure.Turn, l []joint) []joint {
	l = append(l[:0], e.joints(turn)...)
	random.Shuffle(r, l)
	slices.SortStableFunc(l, func(a, b joint) int { return int(b.first) - int(a.first) })
	return l
}

// findJoints lists the jigsaw blocks in the order of the game: blocks with data by height, then x, then z.
func (t *template) findJoints(d *registry.Data) error {
	id := d.ID("minecraft:block", "minecraft:jigsaw")
	var l []joint
	for _, c := range t.Cells {
		s := t.Palettes[0][c.Kind]
		if d.States[s].Block != id || c.Data == nil {
			continue
		}
		way, _ := d.BlockOf(s).Value(s, "orientation")
		front, top, _ := strings.Cut(way, "_")
		j := joint{at: c.At, front: faces[front], top: faces[top]}
		for name, to := range map[string]*string{"name": &j.name, "target": &j.target, "pool": &j.pool} {
			if *to, _ = c.Data.String(name); *to == "" {
				*to = emptyPool
			}
		}
		j.first, _ = c.Data.Int32("selection_priority")
		j.soon, _ = c.Data.Int32("placement_priority")
		switch how, _ := c.Data.String("joint"); how {
		case "rollable":
			j.rolls = true
		case "aligned":
		default:
			j.rolls = j.front <= geom.Up
		}
		l = append(l, j)
	}
	slices.SortStableFunc(l, func(a, b joint) int {
		if a.at.Y != b.at.Y {
			return int(a.at.Y - b.at.Y)
		}
		if a.at.X != b.at.X {
			return int(a.at.X - b.at.X)
		}
		return int(a.at.Z - b.at.Z)
	})
	for turn := range t.joints {
		pose := structure.Pose{Turn: structure.Turn(turn)}
		for _, j := range l {
			j.at, j.front, j.top = pose.Block(j.at), pose.Face(j.front), pose.Face(j.top)
			t.joints[turn] = append(t.joints[turn], j)
		}
	}
	return nil
}

var faces = map[string]geom.Face{"down": geom.Down, "up": geom.Up, "north": geom.North, "south": geom.South, "west": geom.West, "east": geom.East}

// fits reports whether another joint can be put to this one.
func (j *joint) fits(o *joint) bool {
	return j.front == o.front^1 && (j.rolls || j.top == o.top) && (o.name == "" || j.target == o.name)
}
