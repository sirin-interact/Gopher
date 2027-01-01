package feature

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Files finds the JSON of data packs. The kind is a folder below worldgen, the id has a namespace.
type Files interface {
	JSON(kind, id string) ([]byte, error)
}

// Feature is anything that can be put into the world at a place. It does not change once it is read, so that many goroutines may use it.
type Feature interface {
	// Place reports whether the feature is there now. It may have changed something even if not.
	Place(a *Area, r random.Source, x, y, z int32) bool
}

// kinds has a reader for each type of feature.
var kinds = map[string]func(b *Book, o *object) (Feature, error){}

// Book reads features of data packs and keeps those that it has read.
type Book struct {
	*Facts
	files    Files
	features map[string]Feature
	placed   map[string]*Placed
	reading  map[string]bool // to notice a feature that contains itself
	angles   angle.Way       // how the version of the files finds the sine of an angle
	old      bool            // the files are of a version before 26.4
	coded    bool            // the files are of a version before 26.3, when more was code
}

// NewBook starts with no feature.
func NewBook(f *Facts, files Files) *Book {
	b := &Book{Facts: f, files: files, features: map[string]Feature{}, placed: map[string]*Placed{}, reading: map[string]bool{}}
	if a, ok := files.(interface{ Angles() angle.Way }); ok {
		b.angles, b.old = a.Angles(), true
	}
	if d, ok := files.(interface{ Doubles() bool }); ok {
		b.coded = d.Doubles()
	}
	return b
}

// Coded reports whether the files are of a version before 26.3. Much of what later files say was code then, and some of it did other things.
func (b *Book) Coded() bool { return b.coded }

// name returns the id in a JSON string, with its namespace, and whether it is one.
func name(raw json.RawMessage) (string, bool) {
	var id string
	if json.Unmarshal(raw, &id) != nil {
		return "", false
	}
	if !strings.Contains(id, ":") {
		id = "minecraft:" + id
	}
	return id, true
}

// refer reads a file once and keeps what was made of it.
func refer[T any](b *Book, kind, id string, known map[string]T, read func(json.RawMessage) (T, error)) (T, error) {
	if v, ok := known[id]; ok {
		return v, nil
	}
	var none T
	key := kind + " " + id
	if b.reading[key] {
		return none, fmt.Errorf("the %s %s contains itself", kind, id)
	}
	b.reading[key] = true
	defer delete(b.reading, key)
	raw, err := b.files.JSON(kind, id)
	if err != nil {
		return none, err
	}
	v, err := read(raw)
	if err != nil {
		return none, fmt.Errorf("%s: %w", id, err)
	}
	known[id] = v
	return v, nil
}

// Feature reads a feature: the name of a file or the thing itself.
func (b *Book) Feature(raw json.RawMessage) (Feature, error) {
	if id, ok := name(raw); ok {
		return refer(b, "feature", id, b.features, b.Feature)
	}
	o := open(raw, "type")
	read, ok := kinds[o.kind]
	if !ok {
		return nil, o.unknown("feature")
	}
	f, err := read(b, o)
	if err != nil {
		return nil, err
	}
	return f, o.end()
}

// Placed reads a feature with its places: the name of a file or the thing itself.
func (b *Book) Placed(raw json.RawMessage) (*Placed, error) {
	if id, ok := name(raw); ok {
		p, err := refer(b, "placed_feature", id, b.placed, b.Placed)
		if err == nil {
			p.ID = id
		}
		return p, err
	}
	o := open(raw, "")
	inner, places := o.raw("feature"), o.list("placement")
	if err := o.end(); err != nil {
		return nil, err
	}
	f, err := b.Feature(inner)
	if err != nil {
		return nil, err
	}
	p := &Placed{Feature: f, planned: -1}
	for _, raw := range places {
		s, err := b.step(raw)
		if err != nil {
			return nil, err
		}
		p.steps = append(p.steps, s)
	}
	return p, nil
}

// Placed is a feature with the steps that find its places.
type Placed struct {
	Feature
	ID      string // of the file, or nothing
	planned int    // the number a plan gave it, or -1
	steps   []step
}

// step turns one place into any number of places. It calls v.next(i, r, x, y, z) for each: what comes later happens for a place before the
// next is found.
type step interface {
	each(v *visit, i int, r random.Source, x, y, z int32)
}

// visit is one time that a placed feature is put into an area.
type visit struct {
	*Area
	placed *Placed
	top    *Placed // which biomes must have, as they list it
	done   bool
}

// next goes on with a place, at the step i or with the feature after the last one.
func (v *visit) next(i int, r random.Source, x, y, z int32) {
	if i < len(v.placed.steps) {
		v.placed.steps[i].each(v, i+1, r, x, y, z)
	} else if v.placed.Feature.Place(v.Area, r, x, y, z) {
		v.done = true
	}
}

// Place finds the places and puts the feature there. It reports whether that worked at any of them.
func (p *Placed) Place(a *Area, r random.Source, x, y, z int32) bool {
	return p.place(a, nil, r, x, y, z)
}

// PlaceFor is Place for a feature that a biome lists. It leaves out places in other biomes.
func (p *Placed) PlaceFor(a *Area, r random.Source, x, y, z int32) bool {
	return p.place(a, p, r, x, y, z)
}

func (p *Placed) place(a *Area, top *Placed, r random.Source, x, y, z int32) bool {
	var v *visit
	if k := len(a.visits); k > 0 {
		v, a.visits = a.visits[k-1], a.visits[:k-1]
	} else {
		v = &visit{}
	}
	*v = visit{Area: a, placed: p, top: top}
	v.next(0, r, x, y, z)
	a.visits = append(a.visits, v)
	return v.done
}
