package chunks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ErrBeyondLayers means that a flat world has more than its layers, which only the game itself can make.
var ErrBeyondLayers = errors.New("lakes and features such as trees and ores need Minecraft's own generator")

const (
	maxLayers = 4064 // the greatest height a dimension may have

	platformHeight = 3 // above the lowest block
	platformCentre = 8 // x and z
	platformRadius = 16
)

// Flat generates the same layers everywhere, or a void when they are all air.
type Flat struct {
	layers     []registry.State // from the bottom up, without the air on top
	biome      registry.ID
	platform   bool // the start platform of the void biome
	stone      registry.State
	cobble     registry.State
	structures bool
}

var _ port.Generator = (*Flat)(nil)

// Biome is the one that all of the land has.
func (f *Flat) Biome() registry.ID { return f.biome }

// flatSettings has the names of generator-settings and of the generator in the saved world.
type flatSettings struct {
	Layers     []flatLayer `json:"layers"`
	Biome      string      `json:"biome"`
	Lakes      bool        `json:"lakes"`
	Features   bool        `json:"features"`
	Structures any         `json:"structure_overrides"`
}

type flatLayer struct {
	Block  string `json:"block"`
	Height int    `json:"height"`
}

// classic is what Minecraft uses without settings.
var classic = flatSettings{
	Layers:     []flatLayer{{"minecraft:bedrock", 1}, {"minecraft:dirt", 2}, {"minecraft:grass_block", 1}},
	Biome:      "minecraft:plains",
	Structures: []any{"minecraft:strongholds", "minecraft:villages"},
}

// ParseFlat reads generator-settings of server.properties. Empty settings give bedrock, dirt and grass.
func ParseFlat(d *registry.Data, settings string) (*Flat, error) {
	set, err := parseFlat(settings)
	if err != nil {
		return nil, err
	}
	return newFlat(d, set)
}

func parseFlat(settings string) (set flatSettings, err error) {
	if strings.TrimSpace(settings) != "" {
		if err := json.Unmarshal([]byte(settings), &set); err != nil {
			return set, fmt.Errorf("generator-settings: %w", err)
		}
	}
	if set.Layers == nil && set.Biome == "" && set.Structures == nil && !set.Lakes && !set.Features {
		set = classic
	}
	return set, nil
}

// FlatSettings turns generator-settings into the form of a saved world.
func FlatSettings(settings string) (*nbt.Compound, error) {
	set, err := parseFlat(settings)
	if err != nil {
		return nil, err
	}
	layers := nbt.NewList(nbt.CompoundKind)
	for _, l := range set.Layers {
		layers.Append(nbt.NewCompound().Put("block", string(key.Named(l.Block))).Put("height", int32(l.Height)))
	}
	biome := "minecraft:plains"
	if set.Biome != "" {
		biome = string(key.Named(set.Biome))
	}
	made := nbt.NewCompound().Put("biome", biome).PutBool("features", set.Features).PutBool("lakes", set.Lakes).Put("layers", layers)
	switch v := set.Structures.(type) { // without any names the game places what fits the biome
	case string: // a single one, or a tag
		made.Put("structure_overrides", v)
	case []any:
		structures := nbt.NewList(nbt.String)
		for _, one := range v {
			if name, ok := one.(string); ok {
				structures.Append(string(key.Named(name)))
			}
		}
		made.Put("structure_overrides", structures)
	}
	return made, nil
}

// ReadFlat reads the settings of a flat generator from a saved world.
func ReadFlat(d *registry.Data, saved *nbt.Compound) (*Flat, error) {
	var set flatSettings
	set.Biome, _ = saved.String("biome")
	set.Lakes, _ = saved.Bool("lakes")
	set.Features, _ = saved.Bool("features")
	if v, ok := saved.Get("structure_overrides"); ok {
		set.Structures = v
		if list, ok := v.(*nbt.List); ok {
			set.Structures = list.Items
		}
	}
	if layers, ok := saved.List("layers"); ok {
		set.Layers = make([]flatLayer, 0, layers.Len())
		for _, item := range layers.Items {
			layer, _ := item.(*nbt.Compound)
			block, _ := layer.String("block")
			height, _ := layer.Int32("height")
			set.Layers = append(set.Layers, flatLayer{block, int(height)})
		}
	}
	return newFlat(d, set)
}

// NewVoid generates nothing but the platform around the origin that Minecraft puts into a void world.
func NewVoid(d *registry.Data) (*Flat, error) {
	return newFlat(d, flatSettings{
		Layers:     []flatLayer{{"minecraft:air", 1}},
		Biome:      "minecraft:the_void",
		Features:   true,
		Structures: []any{},
	})
}

func newFlat(d *registry.Data, set flatSettings) (*Flat, error) {
	if set.Layers == nil {
		return nil, errors.New("the flat world has no layers")
	}
	f := &Flat{}
	solid, total := 0, 0
	for i, l := range set.Layers {
		id := d.ID("minecraft:block", key.Named(l.Block))
		if id == registry.None {
			return nil, fmt.Errorf("layer %d of the flat world is made of unknown block %q", i+1, l.Block)
		}
		if l.Height < 0 || l.Height > maxLayers-total {
			return nil, fmt.Errorf("the layers of the flat world are higher than %d blocks", maxLayers)
		}
		total += l.Height
		state := d.Blocks[id].Default
		for range l.Height {
			f.layers = append(f.layers, state)
		}
		if state != 0 && l.Height > 0 {
			solid = total
		}
	}
	f.layers = f.layers[:solid]
	biome := key.Named(set.Biome)
	if set.Biome == "" {
		biome = "minecraft:plains"
	}
	if f.biome = d.ID("minecraft:worldgen/biome", biome); f.biome == registry.None {
		return nil, fmt.Errorf("the flat world has unknown biome %q", set.Biome)
	}
	void := biome == "minecraft:the_void"
	if set.Lakes || set.Features && !void && solid > 0 {
		return nil, fmt.Errorf("biome %s: %w", biome, ErrBeyondLayers)
	}
	if set.Features && void {
		stone, cobble := d.ID("minecraft:block", "minecraft:stone"), d.ID("minecraft:block", "minecraft:cobblestone")
		if stone == registry.None || cobble == registry.None {
			return nil, errors.New("the blocks of the start platform are unknown")
		}
		f.platform, f.stone, f.cobble = true, d.Blocks[stone].Default, d.Blocks[cobble].Default
	}
	list, isList := set.Structures.([]any)
	f.structures = len(list) > 0 || !isList && (set.Structures != nil || !void) // nothing of the game fits the void
	return f, nil
}

// Structures reports whether Minecraft would also place structures such as villages in this world. Flat never does.
func (f *Flat) Structures() bool { return f.structures }

// Generate implements port.Generator.
func (f *Flat) Generate(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c := d.NewColumn(p)
	for i := 1; i <= int(d.Sections); i++ {
		c.Sec[i].Biome = uint16(f.biome)
		var cells [world.Volume]uint16
		if !f.fill(&cells, p, (i-1)*16) {
			continue
		}
		if err := c.Fill(i, &cells); err != nil {
			c.Release()
			return nil, nil, err
		}
	}
	c.BuildHeights()
	return c, nil, nil
}

// fill writes the 16 layers from bottom on and reports whether there is anything but air.
func (f *Flat) fill(cells *[world.Volume]uint16, p geom.ChunkPos, bottom int) (any bool) {
	for y := range 16 {
		layer := cells[y<<8 : y<<8+256]
		if at := bottom + y; at < len(f.layers) && f.layers[at] != 0 {
			for i := range layer {
				layer[i] = uint16(f.layers[at])
			}
			any = true
		}
		if f.platform && bottom+y == platformHeight && within(p, geom.ChunkPos{}, 1) {
			f.pave(layer, p)
			any = true
		}
	}
	return any
}

func (f *Flat) pave(layer []uint16, p geom.ChunkPos) {
	for i := range layer {
		dx, dz := int(p.X)<<4+i&15-platformCentre, int(p.Z)<<4+i>>4-platformCentre
		switch {
		case dx == 0 && dz == 0:
			layer[i] = uint16(f.cobble)
		case max(dx, -dx, dz, -dz) <= platformRadius:
			layer[i] = uint16(f.stone)
		}
	}
}
