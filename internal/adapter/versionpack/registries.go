package versionpack

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// requiredRegistries are referred to by other tables or by registry.Data itself.
var requiredRegistries = []key.Key{
	"minecraft:attribute", "minecraft:block", "minecraft:block_entity_type", "minecraft:data_component_type", "minecraft:entity_type",
	"minecraft:fluid", "minecraft:item", "minecraft:sound_event", "minecraft:worldgen/biome",
}

func (s *static) readRegistries() {
	t := s.table("registry")
	names, builtin, order, entries := t.strings("name"), t.bools("builtin"), integers[uint8](t, "sync_order"), t.stringLists("entries")
	s.data.Reg = make(map[key.Key]*registry.Registry, len(names))
	for i, name := range names {
		list := entries.at(i)
		r := &registry.Registry{Name: toKey(name), Keys: make([]key.Key, len(list)), ByKey: make(map[key.Key]registry.ID, len(list)), Synced: order[i] > 0}
		for id, entry := range list {
			r.Keys[id] = toKey(entry)
			r.ByKey[r.Keys[id]] = registry.ID(id)
		}
		if len(r.ByKey) != len(list) {
			s.problems.addf("registry %s has duplicate entries", r.Name)
		}
		if r.Synced {
			r.Values, r.Wire = make([]*nbt.Compound, len(list)), make([][]byte, len(list))
		}
		s.dynamic[r] = !builtin[i]
		s.data.Reg[r.Name] = r
	}
	for _, name := range requiredRegistries {
		if len(s.registry(name).Keys) == 0 && !t.absent {
			s.problems.addf("registry %s is missing or empty", name)
		}
	}

	t = s.table("registry_data")
	owners, entry, wire := t.strings("registry"), t.strings("entry"), t.byteLists("nbt")
	for i, owner := range owners {
		r := s.data.Reg[toKey(owner)]
		id := r.ID(toKey(entry[i]))
		if id == registry.None || !r.Synced {
			s.problems.addf("registry_data: %s of %s is not an entry of a synced registry", entry[i], owner)
			continue
		}
		if err := setValue(r, id, wire.at(i)); err != nil {
			s.problems.addf("registry_data: %s of %s: %w", entry[i], owner, err)
		}
	}
	for _, name := range names {
		r := s.data.Reg[toKey(name)]
		for id, w := range r.Wire {
			if w == nil && !t.absent {
				s.problems.addf("registry_data: no data for %s of %s", r.Keys[id], r.Name)
			}
		}
	}
}

func setValue(r *registry.Registry, id registry.ID, wire []byte) error {
	v, n, err := nbt.DecodeNetwork(wire)
	if err != nil {
		return err
	}
	if n != len(wire) || v == nil {
		return fmt.Errorf("%d bytes of NBT in a value of %d bytes", n, len(wire))
	}
	r.Values[id], _ = v.(*nbt.Compound)
	r.Wire[id] = wire
	return nil
}

// registry returns an empty stand-in for a missing registry.
func (s *static) registry(name key.Key) *registry.Registry {
	if r := s.data.Reg[name]; r != nil {
		return r
	}
	return &registry.Registry{Name: name}
}

func (s *static) entries(name string) int { return len(s.registry(key.MC(name)).Keys) }

// mirrors checks that the rows of t are the entries of the registry with the same name, and returns their keys.
func (s *static) mirrors(t *table) []key.Key {
	r, names := s.registry(key.MC(t.name)), t.strings("name")
	if len(names) != len(r.Keys) {
		if !t.absent && len(r.Keys) > 0 {
			s.problems.addf("table %s has %d rows, its registry has %d entries", t.name, len(names), len(r.Keys))
		}
		return make([]key.Key, len(names))
	}
	for i, n := range names {
		if toKey(n) != r.Keys[i] {
			s.problems.addf("table %s: row %d is %s, its registry has %s there", t.name, i, n, r.Keys[i])
			break
		}
	}
	return r.Keys
}

func (s *static) readNames() {
	t := s.table("enum")
	names, constants := t.strings("name"), t.stringLists("values")
	// Older extractors stored the lower-case names only.
	if _, ok := t.columns["constants"]; ok {
		constants = t.stringLists("constants")
	}
	s.data.Enums = make(map[string][]string, len(names)+2)
	for i, name := range names {
		s.data.Enums[name] = constants.at(i)
	}
	s.data.Enums["MobCategory"] = s.table("mob_category").strings("name")
	s.data.Enums["EntityDataSerializer"] = s.table("data_serializer").strings("name")
	s.readPackets()

	t = s.table("block_sound")
	sounds := s.entries("sound_event")
	volume, pitch := t.float32s("volume"), t.float32s("pitch")
	broken, step, place, hit, fall := t.optionalIDs("break", sounds), t.optionalIDs("step", sounds), t.optionalIDs("place", sounds), t.optionalIDs("hit", sounds), t.optionalIDs("fall", sounds)
	s.data.Sounds = make([]registry.BlockSound, t.rows)
	for i := range s.data.Sounds {
		s.data.Sounds[i] = registry.BlockSound{Volume: volume[i], Pitch: pitch[i], Break: broken[i], Step: step[i], Place: place[i], Hit: hit[i], Fall: fall[i]}
	}

	t = s.table("spawn_rule")
	types := t.idLists("entity_types", s.entries("entity_type"))
	s.data.Spawns = make([][]registry.ID, t.rows)
	for i := range s.data.Spawns {
		s.data.Spawns[i] = types.at(i)
	}
}

func (s *static) readPackets() {
	t := s.table("packet")
	states, directions, names, ids := t.strings("state"), t.strings("direction"), t.strings("name"), t.ids("id", t.rows)
	if len(s.problems) > 0 {
		return
	}
	packets := map[string][]string{}
	for i, name := range names {
		flow := states[i] + "." + directions[i]
		for len(packets[flow]) <= int(ids[i]) {
			packets[flow] = append(packets[flow], "")
		}
		if other := packets[flow][ids[i]]; other != "" {
			s.problems.addf("packet %d of %s is both %s and %s", ids[i], flow, other, name)
		}
		packets[flow][ids[i]] = name
	}
	for flow, names := range packets {
		for id, name := range names {
			if name == "" {
				s.problems.addf("packet %d of %s has no name", id, flow)
			}
		}
	}
	s.data.Packets = packets
}
