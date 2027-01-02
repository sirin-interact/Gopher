// Package ambience knows the environment attributes: what a dimension type, a biome, timelines and the weather say about a place.
package ambience

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	dimensions key.Key = "minecraft:dimension_type"
	biomes     key.Key = "minecraft:worldgen/biome"
	timelines  key.Key = "minecraft:timeline"

	Days key.Key = "minecraft:overworld" // clock of timelines that name none
)

// Scene is where and when somebody asks.
type Scene struct {
	Dimension     registry.ID         // its type
	Biome         registry.ID         // registry.None where the place does not matter
	Clock         func(key.Key) int64 // nil where the time does not matter
	Rain, Thunder float64             // how far they have come, from 0 to 1. Thunder counts only as far as it rains
}

// Reader has all attributes of a version with its datapacks, as they are at the start. It does not change, so many may ask it at once.
type Reader struct {
	data  *registry.Data
	known map[key.Key]*Attribute
}

// Attribute is all that is said about one attribute.
type Attribute struct {
	trait
	lands, biomes []change  // by id
	lines         [][]track // by dimension type, in their order
}

// surroundings are the parts of the files that say something about attributes.
type surroundings struct {
	Attributes map[key.Key]json.RawMessage
	Timelines  json.RawMessage // a name or a tag, or a list of names
	Clock      key.Key         // since 26.1
	Period     int64           `json:"period_ticks"`
	Tracks     map[key.Key]json.RawMessage
}

// New reads the files. What is missing or broken there says nothing.
func New(data *registry.Data) *Reader {
	r := &Reader{data: data, known: map[key.Key]*Attribute{}}
	for name, t := range usual(data.Version.Protocol) {
		r.known[name] = &Attribute{trait: t}
	}
	if data.Files == nil {
		return r
	}
	lines := map[key.Key]map[key.Key]track{}
	each(data, dimensions, func(id, count int, name key.Key) {
		x := r.read("dimension_type", name)
		for name, said := range x.Attributes {
			a := r.attribute(name)
			a.lands = grown(a.lands, count)
			a.lands[id] = a.readChange(said)
		}
		for _, line := range r.timelines(x.Timelines) {
			tracks, ok := lines[line]
			if !ok {
				tracks = r.tracks(line)
				lines[line] = tracks
			}
			for name, t := range tracks {
				a := r.attribute(name)
				a.lines = grown(a.lines, count)
				a.lines[id] = append(a.lines[id], t)
			}
		}
	})
	each(data, biomes, func(id, count int, name key.Key) {
		for name, said := range r.read("worldgen/biome", name).Attributes {
			a := r.attribute(name)
			a.biomes = grown(a.biomes, count)
			a.biomes[id] = a.readChange(said)
		}
	})
	return r
}

func each(data *registry.Data, name key.Key, do func(id, count int, name key.Key)) {
	if g := data.Reg[name]; g != nil {
		for i, k := range g.Keys {
			do(i, len(g.Keys), k)
		}
	}
}

func grown[T any](list []T, count int) []T {
	if list == nil {
		return make([]T, count)
	}
	return list
}

func (r *Reader) read(folder string, name key.Key) (x surroundings) {
	b, _ := r.data.File(registry.PathOf(folder, name, ".json"))
	_ = json.Unmarshal(b, &x)
	return x
}

func (r *Reader) tracks(line key.Key) map[key.Key]track {
	x, all := r.read("timeline", line), map[key.Key]track{}
	for name, said := range x.Tracks {
		if t, ok := r.attribute(name).readTrack(said); ok {
			t.clock, t.period = cmp.Or(x.Clock, Days), x.Period
			all[key.Named(string(name))] = t
		}
	}
	return all
}

func (r *Reader) timelines(said json.RawMessage) (list []key.Key) {
	var one string
	if json.Unmarshal(said, &list) == nil || json.Unmarshal(said, &one) != nil {
		for i, name := range list {
			list[i] = key.Named(string(name))
		}
		return list
	}
	tag, isTag := strings.CutPrefix(one, "#")
	if !isTag {
		return []key.Key{key.Named(string(key.Key(one)))}
	}
	for _, id := range r.data.TagsOf(timelines)[key.Named(string(key.Key(tag)))] {
		list = append(list, r.data.Reg[timelines].Key(id))
	}
	return list
}

func (r *Reader) attribute(name key.Key) *Attribute {
	name = key.Named(string(name))
	a := r.known[name]
	if a == nil {
		a = &Attribute{}
		r.known[name] = a
	}
	return a
}

// Attribute returns the attribute of a name. One that the version does not know has no value anywhere.
func (r *Reader) Attribute(name key.Key) *Attribute {
	if a := r.known[key.Named(string(name))]; a != nil {
		return a
	}
	return &Attribute{}
}

// Everywhere reports whether an attribute has the same value in all biomes of a dimension.
func (a *Attribute) Everywhere() bool { return len(a.biomes) == 0 }

// Beyond reports whether a dimension type or its timelines say something about an attribute, and not only biomes.
func (a *Attribute) Beyond(dimension registry.ID) bool {
	in := func(n int) bool { return dimension >= 0 && int(dimension) < n }
	return in(len(a.lands)) && a.lands[dimension].said || in(len(a.lines)) && len(a.lines[dimension]) > 0
}

// Hour numbers the keyframes that hold. An attribute without anything in between has the same values at times with the same number.
func (a *Attribute) Hour(at *Scene) (n int) {
	if at.Clock == nil || at.Dimension < 0 || int(at.Dimension) >= len(a.lines) {
		return 0
	}
	for i := range a.lines[at.Dimension] {
		t := &a.lines[at.Dimension][i]
		_, frame := t.reached(at.Clock(t.clock))
		n = n*(len(t.frames)+1) + frame + 1
	}
	return n
}

// Is reports whether an attribute is on.
func (a *Attribute) Is(at *Scene) bool { return a.at(at).on }

// Number returns the value of an attribute that is a number, or 0.
func (a *Attribute) Number(at *Scene) float64 { return a.at(at).number }

// Value returns a bool, a float64, or what the files have for everything else. It is nil when nobody knows.
func (a *Attribute) Value(at *Scene) any { return a.at(at).plain() }

func (a *Attribute) at(at *Scene) value {
	v := a.value
	if at.Dimension >= 0 && int(at.Dimension) < len(a.lands) {
		v = a.lands[at.Dimension].on(v)
	}
	if at.Biome >= 0 && int(at.Biome) < len(a.biomes) {
		v = a.biomes[at.Biome].on(v)
	}
	if at.Clock != nil && at.Dimension >= 0 && int(at.Dimension) < len(a.lines) {
		for i := range a.lines[at.Dimension] {
			t := &a.lines[at.Dimension][i]
			v = t.on(v, at.Clock(t.clock))
		}
	}
	if a.weather != nil && at.Rain > 0 {
		v = a.weather(v, at.Rain, at.Rain*at.Thunder)
	}
	if v.kind == numeric && a.most > a.least {
		v.number = min(max(v.number, a.least), a.most)
	}
	return v
}
