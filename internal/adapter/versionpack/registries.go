package versionpack

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Orders that the core relies on: heightmap types, the bits of StateInfo.Sturdy and the values of StateInfo.Push.
var fixedOrders = map[string][]string{
	"Direction":       {"down", "up", "north", "south", "west", "east"},
	"SupportType":     {"full", "center", "rigid"},
	"PushReaction":    {"push_pull", "push", "popped", "immoveable", "ignore_entity"},
	"Heightmap$Types": {"WORLD_SURFACE_WG", "WORLD_SURFACE", "OCEAN_FLOOR_WG", "OCEAN_FLOOR", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES"},
}

// requiredRegistries are referred to by other tables or by registry.Data itself.
var requiredRegistries = []key.Key{
	"minecraft:attribute", "minecraft:block", "minecraft:block_entity_type", "minecraft:data_component_type", "minecraft:entity_type",
	"minecraft:fluid", "minecraft:item", "minecraft:potion", "minecraft:sound_event", "minecraft:worldgen/biome",
}

func (s *static) readRegistries() {
	t := s.table("registry")
	names, builtin, order, entries := t.strings("name"), t.bools("builtin"), integers[uint8](t, "sync_order"), t.stringLists("entries")
	s.data.Reg = make(map[key.Key]*registry.Registry, len(names))
	for i, name := range names {
		s.addRegistry(name, entries.at(i), !builtin[i], order[i] > 0)
	}
	for _, name := range requiredRegistries {
		if len(s.registry(name).Keys) == 0 && !t.absent {
			s.problems.addf("registry %s is missing or empty", name)
		}
	}

	t = s.table("registry_data")
	owners, entry, wire := t.strings("registry"), t.strings("entry"), t.byteLists("nbt")
	for i, owner := range owners {
		r := s.data.Reg[key.Full(owner)]
		id := r.ID(key.Full(entry[i]))
		if id == registry.None || !r.Synced {
			s.problems.addf("registry_data: %s of %s is not an entry of a synced registry", entry[i], owner)
			continue
		}
		if err := setValue(r, id, wire.at(i)); err != nil {
			s.problems.addf("registry_data: %s of %s: %w", entry[i], owner, err)
		}
	}
	for _, name := range names {
		r := s.data.Reg[key.Full(name)]
		for id, w := range r.Wire {
			if w == nil && !t.absent {
				s.problems.addf("registry_data: no data for %s of %s", r.Keys[id], r.Name)
			}
		}
	}
}

func (s *static) addRegistry(name string, entries []string, dynamic, synced bool) {
	r := &registry.Registry{Name: key.Full(name), Keys: make([]key.Key, len(entries)), ByKey: make(map[key.Key]registry.ID, len(entries)), Synced: synced}
	for id, entry := range entries {
		r.Keys[id] = key.Full(entry)
		r.ByKey[r.Keys[id]] = registry.ID(id)
	}
	if len(r.ByKey) != len(entries) {
		s.problems.addf("registry %s has duplicate entries", r.Name)
	}
	if dynamic || synced {
		r.Values = make([]*nbt.Compound, len(entries))
	}
	if synced {
		r.Wire = make([][]byte, len(entries))
	}
	s.dynamic[r] = dynamic
	s.data.Reg[r.Name] = r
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
		if key.Full(n) != r.Keys[i] {
			s.problems.addf("table %s: row %d is %s, its registry has %s there", t.name, i, n, r.Keys[i])
			break
		}
	}
	return r.Keys
}

func (s *static) readNames() {
	t := s.table("enum")
	names, values := t.strings("name"), t.stringLists("values")
	var constants lists[string]
	if _, ok := t.columns["constants"]; ok {
		constants = t.stringLists("constants")
	} else {
		// Older extractors stored only the names of data files, which differ in case.
		constants = lists[string]{values.starts, make([]string, len(values.items))}
		for i, name := range values.items {
			constants.items[i] = strings.ToUpper(name)
		}
	}
	s.data.Enums = make(map[string][]string, len(names)+2)
	orders := maps.Clone(fixedOrders)
	for i, name := range names {
		if want, ok := orders[name]; ok && slices.Equal(values.at(i), want) {
			delete(orders, name)
		}
		s.data.Enums[name] = constants.at(i)
	}
	for _, name := range slices.Sorted(maps.Keys(orders)) {
		if !t.absent {
			s.problems.addf("enum %s is missing or has another order than %q", name, orders[name])
		}
	}
	// Its constants can have another order than StateInfo.Push.
	delete(s.data.Enums, "PushReaction")
	s.data.Enums["MobCategory"] = s.table("mob_category").strings("name")
	s.data.Enums["EntityDataSerializer"] = s.table("data_serializer").strings("name")
	s.readConstants()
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
	types := t.sortedIDLists("entity_types", s.entries("entity_type"))
	s.data.Spawns = make([][]registry.ID, t.rows)
	for i := range s.data.Spawns {
		s.data.Spawns[i] = types.at(i)
	}
}

func (s *static) readConstants() {
	t := s.table("constant")
	classes, names, numbers := t.strings("class"), t.strings("name"), integers[int32](t, "value")
	limits := map[string]int32{"LevelEvent": math.MaxInt32, "EntityEvent": math.MaxInt8, "ClientboundAnimatePacket": math.MaxUint8}
	found := map[string]bool{}
	levels, entities, animations := map[string]registry.LevelEvent{}, map[string]registry.EntityEvent{}, []string{}
	for i, class := range classes {
		name, number := names[i], numbers[i]
		limit, wanted := limits[class]
		if !wanted {
			continue
		}
		found[class] = true
		if number < 0 || number > limit {
			s.problems.addf("constant: %s.%s is %d, want 0 to %d", class, name, number, limit)
			continue
		}
		switch class {
		case "LevelEvent":
			levels[name] = registry.LevelEvent{Number: number}
		case "EntityEvent":
			entities[name] = registry.EntityEvent{Number: int8(number)}
		default:
			for len(animations) <= int(number) {
				animations = append(animations, "")
			}
			if other := animations[number]; other != "" {
				s.problems.addf("constant: %d of %s is both %s and %s", number, class, other, name)
			}
			animations[number] = name
		}
	}
	for _, class := range slices.Sorted(maps.Keys(limits)) {
		if !found[class] && !t.absent {
			s.problems.addf("constant: no numbers of %s", class)
		}
	}
	s.data.LevelEvents, s.data.EntityEvents, s.data.Enums["ClientboundAnimatePacket"] = levels, entities, animations
}

func (s *static) readPackets() {
	t := s.table("packet")
	states, directions, names, ids := t.strings("state"), t.strings("direction"), t.strings("name"), t.ids("id", t.rows)
	if len(s.problems) > 0 {
		return
	}
	counts, packets := map[string]int{}, map[string][]string{}
	for i, state := range states {
		counts[state+"."+directions[i]]++
	}
	for flow, n := range counts {
		packets[flow] = make([]string, n)
	}
	for i, name := range names {
		flow := states[i] + "." + directions[i]
		if int(ids[i]) >= counts[flow] {
			s.problems.addf("packet %d of %s is beyond its %d packets", ids[i], flow, counts[flow])
			continue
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
