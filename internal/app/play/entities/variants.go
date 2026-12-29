package entities

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const biomes = "minecraft:worldgen/biome"

// variant is one look of a species and where it is at home.
type variant struct {
	name     key.Key
	priority int
	biomes   []registry.ID // sorted, nil for all of them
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
		if s.kinds[i] == nil {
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
				Type   string
				Biomes json.RawMessage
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
			v.biomes = s.biomesIn(c.Condition.Biomes)
		default:
			continue
		}
		list = append(list, v)
	}
	return list, nil
}

// biomesIn reads a tag, a name or a list of names. The result is never nil.
func (s *Entities) biomesIn(raw json.RawMessage) []registry.ID {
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
			list = append(list, s.data.TagsOf(biomes)[canonical(tag)]...)
		} else if id := s.data.ID(biomes, canonical(n)); id != registry.None {
			list = append(list, id)
		}
	}
	slices.Sort(list)
	return list
}

// pickBreed gives a new animal a look that belongs to the biome, and a voice.
func (s *Entities) pickBreed(kind, biome registry.ID, into *nbt.Compound) {
	b := s.breeds[kind]
	if b == nil {
		return
	}
	best, count := key.Key(""), int32(0)
	top := 0
	for _, v := range b.looks {
		if v.biomes != nil && !contains(v.biomes, biome) || count > 0 && v.priority < top {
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
