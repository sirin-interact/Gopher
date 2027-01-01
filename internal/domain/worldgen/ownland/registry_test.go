package ownland

import (
	"bufio"
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

//go:embed testdata/blocks.txt
var blockTable string

// The fluid states of the registry.
const (
	dry = iota
	source
	flowing
	lavaSource
	lavaFlowing
)

// The heightmaps that count something, a bit for each.
const (
	seen  = 1<<0 | 1<<1                      // everything but air
	stops = seen | 1<<2 | 1<<3 | 1<<4 | 1<<5 // what stops movement
	wets  = seen | 1<<4 | 1<<5               // fluids
	leafy = stops &^ (1 << 5)
)

// forms are what states of a form have in common. They are made up for these tests: nothing here says how the blocks of the game are.
var forms = map[string]registry.StateInfo{
	"air":     {Flags: registry.Air | registry.Replaceable},
	"full":    whole(0),
	"falling": whole(0),
	"ice":     whole(0),
	"leaves":  {Flags: registry.Solid | registry.FullCollision, Dampening: 1, Heightmaps: leafy, Collision: 1, Outline: 1, Support: 0},
	"plant":   {Heightmaps: seen, Outline: 2},
	"wet":     {Flags: registry.Liquid, Heightmaps: wets, Fluid: source, Outline: 2},
	"fluid":   {Flags: registry.Liquid | registry.Replaceable, Heightmaps: wets, Dampening: 1},
	"part":    {Flags: registry.Solid, Heightmaps: stops, Collision: 2, Outline: 2, Support: 2},
}

func whole(more registry.StateFlag) registry.StateInfo {
	return registry.StateInfo{
		Flags:     registry.Solid | registry.Occludes | registry.SolidRender | registry.FullCollision | registry.Suffocates | more,
		Dampening: 15, Heightmaps: stops, Collision: 1, Outline: 1, Occlusion: 1, Support: 1, Interact: 1, View: 1, Sturdy: 1<<18 - 1,
	}
}

// newRegistry reads the table of blocks and adds the other registries that the land asks for.
func newRegistry(biomes, structures, sets []string) (*registry.Data, error) {
	d := &registry.Data{
		Version: registry.Version{Name: "land of our own"}, BiomeSize: 4096,
		Shapes: [][]geom.AABB{nil, {{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}}, {{Min: geom.Vec3{X: 0.25, Z: 0.25}, Max: geom.Vec3{X: 0.75, Y: 0.75, Z: 0.75}}}},
		Fluids: []registry.FluidState{dry: {}, source: {Fluid: 2, Amount: 8, Source: true}, flowing: {Fluid: 1, Amount: 7}, lavaSource: {Fluid: 4, Amount: 8, Source: true}, lavaFlowing: {Fluid: 3, Amount: 7}},
		Reg:    map[key.Key]*registry.Registry{}, Tags: map[key.Key]map[key.Key][]registry.ID{},
	}
	var blocks, entities []string
	tags := map[string][]string{}
	for in := bufio.NewScanner(strings.NewReader(blockTable)); in.Scan(); {
		line, entity, _ := strings.Cut(in.Text(), "@")
		f := strings.Fields(line)
		if len(f) == 0 || f[0] == "#" {
			continue
		}
		if strings.HasPrefix(f[0], "#") {
			tags[f[0][1:]] = f[1:]
			continue
		}
		b := registry.Block{Key: key.MC(f[0]), Class: f[1], First: registry.State(len(d.States)), Entity: registry.None, Item: registry.None}
		b.Default = b.First
		if entity != "" {
			if b.Entity = registry.ID(slices.Index(entities, entity)); b.Entity < 0 {
				b.Entity, entities = registry.ID(len(entities)), append(entities, entity)
			}
		}
		form, ok := forms[f[2]]
		if !ok {
			return nil, fmt.Errorf("%s has the unknown form %q", f[0], f[2])
		}
		n := int32(1)
		for _, p := range f[3:] {
			values := []string{"false", "true"}
			name, list, found := strings.Cut(p, "=")
			if !found {
				name = "waterlogged"
			} else if from, to, isRange := strings.Cut(list, ".."); isRange {
				values = nil
				a, _ := strconv.Atoi(from)
				z, _ := strconv.Atoi(to)
				for ; a <= z; a++ {
					values = append(values, strconv.Itoa(a))
				}
			} else {
				values = strings.Split(list, ",")
			}
			b.Props = append(b.Props, registry.Property{Name: name, Values: values, Stride: n})
			n *= int32(len(values))
		}
		id := registry.ID(len(d.Blocks))
		for i := range n {
			s := form
			s.Block = id
			for _, p := range b.Props {
				v := p.Values[i/p.Stride%int32(len(p.Values))]
				switch {
				case p.Name == "waterlogged" && v == "true":
					s.Fluid, s.Heightmaps = source, s.Heightmaps|wets
				case p.Name == "level" && f[0] == "water":
					s.Fluid = source + uint16(min(i, 1))
				case p.Name == "level":
					s.Fluid = lavaSource + uint16(min(i, 1))
				}
			}
			d.States = append(d.States, s)
		}
		d.Blocks, blocks = append(d.Blocks, b), append(blocks, f[0])
	}
	add := func(name string, keys []string) {
		r := &registry.Registry{Name: key.MC(name), ByKey: map[key.Key]registry.ID{}}
		for i, k := range keys {
			if !strings.Contains(k, ":") {
				k = "minecraft:" + k
			}
			r.Keys = append(r.Keys, key.Key(k))
			r.ByKey[key.Key(k)] = registry.ID(i)
		}
		d.Reg[r.Name] = r
	}
	add("block", blocks)
	add("block_entity_type", entities)
	add("fluid", []string{"empty", "flowing_water", "water", "flowing_lava", "lava"})
	add("entity_type", []string{"cat", "elder_guardian", "spider", "villager", "witch"})
	add("worldgen/biome", biomes)
	add("worldgen/structure", structures)
	add("worldgen/structure_set", sets)
	for name, of := range tags {
		if d.Tags["minecraft:block"] == nil {
			d.Tags["minecraft:block"] = map[key.Key][]registry.ID{}
		}
		var ids []registry.ID
		for _, b := range of {
			id := d.ID("minecraft:block", key.MC(b))
			if id == registry.None {
				return nil, fmt.Errorf("the tag %s has the unknown block %s", name, b)
			}
			ids = append(ids, id)
		}
		slices.Sort(ids)
		d.Tags["minecraft:block"][key.MC(name)] = ids
	}
	d.Tags["minecraft:fluid"] = map[key.Key][]registry.ID{"minecraft:water": {1, 2}, "minecraft:lava": {3, 4}}
	d.Tags["minecraft:worldgen/biome"] = map[key.Key][]registry.ID{"minecraft:mineshaft_blocking": {d.ID("minecraft:worldgen/biome", "own:deep")}, "minecraft:required_ocean_monument_surrounding": {d.ID("minecraft:worldgen/biome", "own:sea"), d.ID("minecraft:worldgen/biome", "minecraft:frozen_ocean")}}
	d.Fluids[source].Block, d.Fluids[lavaSource].Block = d.Blocks[d.ID("minecraft:block", "minecraft:water")].First, d.Blocks[d.ID("minecraft:block", "minecraft:lava")].First
	d.Fluids[flowing].Block, d.Fluids[lavaFlowing].Block = d.Fluids[source].Block+1, d.Fluids[lavaSource].Block+1
	d.Files, d.Dir = func(string) ([]byte, bool) { return nil, false }, func(string) []string { return nil }
	d.Turns = turnsOf(d)
	return d, nil
}

// turnsOf works out what each state becomes when it is turned or mirrored, from the names of its properties.
func turnsOf(d *registry.Data) registry.Turns {
	clockwise := map[string]string{"north": "east", "east": "south", "south": "west", "west": "north", "x": "z", "z": "x"}
	leftRight := map[string]string{"north": "south", "south": "north", "left": "right", "right": "left"}
	frontBack := map[string]string{"east": "west", "west": "east", "left": "right", "right": "left"}
	turn := func(how map[string]string) []uint16 {
		all := make([]uint16, len(d.States))
		word := func(v string) string {
			parts := strings.Split(v, "_") // such as south_up, ascending_east and inner_left
			for i, p := range parts {
				if to, ok := how[p]; ok {
					parts[i] = to
				}
			}
			if len(parts) == 2 && (parts[0] == "east" || parts[0] == "west") && (parts[1] == "north" || parts[1] == "south") || parts[0] == "south" && len(parts) == 2 && parts[1] == "north" || parts[0] == "west" && len(parts) == 2 && parts[1] == "east" {
				parts[0], parts[1] = parts[1], parts[0] // rails have one name for both ways
			}
			return strings.Join(parts, "_")
		}
		for s := range all {
			b := d.BlockOf(registry.State(s))
			to := registry.State(s)
			for _, p := range b.Props {
				v, _ := b.Value(registry.State(s), p.Name)
				name := p.Name
				if n, ok := how[name]; ok && len(name) > 1 {
					name = n // what was seen from the north is seen from the east
				} else {
					v = word(v)
				}
				if n, ok := b.With(to, name, v); ok {
					to = n
				}
			}
			all[s] = uint16(to)
		}
		return all
	}
	return registry.Turns{Clockwise: turn(clockwise), LeftRight: turn(leftRight), FrontBack: turn(frontBack)}
}
