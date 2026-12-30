package entities

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	biomes     = "minecraft:worldgen/biome"
	structures = "minecraft:worldgen/structure"
)

// variant is one look of a species and where it is at home.
type variant struct {
	name     key.Key
	priority int
	biomes   []registry.ID // sorted, nil for all of them
	within   []registry.ID // structures, in the same way
	moon     []float64     // how much of the moon has to be visible at least and at most, nil for any
}

// breed holds what a new animal of a type can look like.
type breed struct {
	looks  []variant
	voices []key.Key
}

// heritable are the parts of the saved form that children have from a parent.
var heritable = [...]string{"variant", "sound_variant"}

// readBreeds reads the variants of the animals that have some.
func (s *Entities) readBreeds() error {
	s.breeds = map[registry.ID]*breed{}
	for i := range s.data.Entities {
		info := &s.data.Entities[i]
		if !info.Is("Mob") {
			continue
		}
		name := strings.TrimPrefix(string(info.Key), "minecraft:")
		b := &breed{}
		if r := s.data.Reg[key.Key("minecraft:"+name+"_variant")]; r != nil {
			for _, k := range r.Keys {
				v, err := s.readVariant(name, k)
				if err != nil {
					return err
				}
				b.looks = append(b.looks, v...)
			}
		}
		if r := s.data.Reg[key.Key("minecraft:"+name+"_sound_variant")]; r != nil {
			b.voices = r.Keys
		}
		if len(b.looks)+len(b.voices) > 0 {
			s.breeds[registry.ID(i)] = b
		}
	}
	return nil
}

func (s *Entities) readVariant(species string, name key.Key) ([]variant, error) {
	space, path, _ := strings.Cut(string(name), ":")
	file := "data/" + space + "/" + species + "_variant/" + path + ".json"
	b, ok := s.data.File(file)
	if !ok {
		return nil, nil
	}
	var about struct {
		Conditions []struct {
			Priority  int
			Condition struct {
				Type       string
				Biomes     json.RawMessage
				Structures json.RawMessage
				Range      json.RawMessage
			}
		} `json:"spawn_conditions"`
	}
	if err := json.Unmarshal(b, &about); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var list []variant
	for _, c := range about.Conditions {
		v := variant{name: name, priority: c.Priority}
		switch canonical(c.Condition.Type) {
		case "":
		case "minecraft:biome":
			v.biomes = s.namedIn(biomes, c.Condition.Biomes)
		case "minecraft:structure":
			v.within = s.namedIn(structures, c.Condition.Structures)
		case "minecraft:moon_brightness":
			v.moon = rangeIn(c.Condition.Range)
		default:
			continue
		}
		list = append(list, v)
	}
	return list, nil
}

// rangeIn reads a share: one number, or the least and the most, of which either may be missing.
func rangeIn(raw json.RawMessage) []float64 {
	var exact float64
	if json.Unmarshal(raw, &exact) == nil {
		return []float64{exact, exact}
	}
	limits := struct{ Min, Max float64 }{Max: 1}
	if json.Unmarshal(raw, &limits) != nil {
		return []float64{1, 0} // nothing fits
	}
	return []float64{limits.Min, limits.Max}
}

// namedIn reads a tag, a name or a list of names of a registry. The result is never nil.
func (s *Entities) namedIn(reg key.Key, raw json.RawMessage) []registry.ID {
	var one string
	var names []string
	if json.Unmarshal(raw, &one) == nil {
		names = []string{one}
	} else if json.Unmarshal(raw, &names) != nil {
		return []registry.ID{}
	}
	list := []registry.ID{}
	for _, n := range names {
		if tag, ok := strings.CutPrefix(n, "#"); ok {
			list = append(list, s.data.TagsOf(reg)[canonical(tag)]...)
		} else if id := s.data.ID(reg, canonical(n)); id != registry.None {
			list = append(list, id)
		}
	}
	slices.Sort(list)
	return list
}

// pickBreed gives a new animal a look that belongs to the biome and the place, and a voice.
func (s *Entities) pickBreed(kind, biome registry.ID, l *tick.Level, at geom.BlockPos, into *nbt.Compound) {
	b := s.breeds[kind]
	if b == nil {
		return
	}
	best, count := key.Key(""), int32(0)
	top := 0
	for _, v := range b.looks {
		if count > 0 && v.priority < top || v.biomes != nil && !contains(v.biomes, biome) || v.within != nil && !s.within(l, at, v.within) {
			continue
		}
		if v.moon != nil && (s.rooms[l.Index].moon < v.moon[0] || s.rooms[l.Index].moon > v.moon[1]) {
			continue
		}
		if v.priority > top {
			count = 0
		}
		top = v.priority
		if count++; s.rand.Int32N(count) == 0 {
			best = v.name
		}
	}
	if best != "" {
		into.Put("variant", string(best))
	}
	if n := len(b.voices); n > 0 {
		into.Put("sound_variant", string(b.voices[s.rand.IntN(n)]))
	}
}
