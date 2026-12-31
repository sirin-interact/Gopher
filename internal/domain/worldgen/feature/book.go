package feature

import (
	"encoding/json"
	"fmt"
	"strings"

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
var kinds map[string]func(b *Book, o *object) (Feature, error)

// Book reads features of data packs and keeps those that it has read.
type Book struct {
	*Facts
	files    Files
	features map[string]Feature
	placed   map[string]*Placed
	reading  map[string]bool // to notice a feature that contains itself
}

// NewBook starts with no feature.
func NewBook(f *Facts, files Files) *Book {
	return &Book{Facts: f, files: files, features: map[string]Feature{}, placed: map[string]*Placed{}, reading: map[string]bool{}}
}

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
	p := &Placed{Feature: f}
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
	ID    string // of the file, or nothing
	steps []step
}

// step turns one place into any number of places, one after the other: what comes later happens for a place before the next is found.
type step interface {
	each(p *visit, r random.Source, x, y, z int32, next func(x, y, z int32))
}

// visit is one time that a placed feature is put into an area.
type visit struct {
	*Area
	top *Placed // which biomes must have, as they list it
}

// Place finds the places and puts the feature there. It reports whether that worked at any of them.
func (p *Placed) Place(a *Area, r random.Source, x, y, z int32) bool {
	return p.place(&visit{Area: a}, r, x, y, z)
}

// PlaceFor is Place for a feature that a biome lists. It leaves out places in other biomes.
func (p *Placed) PlaceFor(a *Area, r random.Source, x, y, z int32) bool {
	return p.place(&visit{Area: a, top: p}, r, x, y, z)
}

func (p *Placed) place(v *visit, r random.Source, x, y, z int32) (done bool) {
	var from func(i int, x, y, z int32)
	from = func(i int, x, y, z int32) {
		if i == len(p.steps) {
			done = p.Feature.Place(v.Area, r, x, y, z) || done
			return
		}
		p.steps[i].each(v, r, x, y, z, func(x, y, z int32) { from(i+1, x, y, z) })
	}
	from(0, x, y, z)
	return done
}

// step reads one step of a placement.
func (b *Book) step(raw json.RawMessage) (step, error) {
	o := open(raw, "type")
	return nil, o.unknown("placement")
}
