package anvil

import (
	"bytes"
	"fmt"
	"math/bits"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const compoundTag = byte(nbt.CompoundKind)

// Data versions in which the files changed.
const (
	shortStates   = 5006 // a palette holds the name alone for the default state
	lowerStatus   = 5116
	biomePerBlock = 5116
	paperLightOld = 4671
	paperLightNew = 5023
)

// dialect is everything in which the chunk files of the versions differ.
type dialect struct {
	data      *registry.Data
	version   int32
	short     bool
	id, props string // keys of a block state
	status    string
	// paperLight is the value of starlight.light_version that marks good light, 0 when it is not known.
	paperLight int64

	blocks, fluids, blockEntities, biomes *registry.Registry
	plains                                uint16

	missed sync.Map // names of blocks and biomes that nobody knows
	log    log.Logger
}

func newDialect(d *registry.Data) (*dialect, error) {
	c := &dialect{data: d, version: d.Version.Data, id: "Name", props: "Properties", status: "Status"}
	if c.version >= shortStates {
		c.short, c.id, c.props = true, "id", "properties"
	}
	if c.version >= lowerStatus {
		c.status = "status"
	}
	switch {
	case c.version == paperLightOld:
		c.paperLight = 10
	case c.version >= paperLightNew:
		c.paperLight = 11
	}
	for name, to := range map[key.Key]**registry.Registry{
		"minecraft:block":             &c.blocks,
		"minecraft:fluid":             &c.fluids,
		"minecraft:block_entity_type": &c.blockEntities,
		"minecraft:worldgen/biome":    &c.biomes,
	} {
		if *to = d.Reg[name]; *to == nil {
			return nil, fmt.Errorf("the version data has no registry %s", name)
		}
	}
	if (d.BiomeSize == world.Volume) != (c.version >= biomePerBlock) {
		return nil, fmt.Errorf("%d biomes per section do not fit data version %d", d.BiomeSize, c.version)
	}
	c.plains = uint16(max(c.biomes.ID("minecraft:plains"), 0))
	return c, nil
}

// bitsFor is the width of an entry on disk. Nothing but the palette tells it to a reader.
func bitsFor(palette, atLeast int) int {
	if palette == 1 {
		return 0
	}
	return max(atLeast, bits.Len(uint(palette-1)))
}

const blockBits = 4 // the smallest width for blocks

func wordsFor(cells, width int) int {
	if width == 0 {
		return 0
	}
	per := 64 / width
	return (cells + per - 1) / per
}

// alone reports whether the state is saved as nothing but the name of its block.
func (c *dialect) alone(s registry.State) bool { return c.short && s == c.data.BlockOf(s).Default }

// appendState writes a state as an entry of a list, whose other entries may force this one into a compound.
func (c *dialect) appendState(dst []byte, s registry.State, list nbt.Kind) []byte {
	b := c.data.BlockOf(s)
	if c.alone(s) {
		if list == nbt.String {
			return nbt.AppendString(dst, string(b.Key))
		}
		dst = nbt.AppendHeader(dst, nbt.String, "")
		return append(nbt.AppendString(dst, string(b.Key)), byte(nbt.End))
	}
	dst = nbt.AppendHeader(dst, nbt.String, c.id)
	dst = nbt.AppendString(dst, string(b.Key))
	if len(b.Props) > 0 {
		dst = nbt.AppendHeader(dst, nbt.CompoundKind, c.props)
		for i := range b.Props {
			dst = nbt.AppendHeader(dst, nbt.String, b.Props[i].Name)
			dst = nbt.AppendString(dst, b.Props[i].Values[b.Index(s, i)])
		}
		dst = append(dst, byte(nbt.End))
	}
	return append(dst, byte(nbt.End))
}

// readState reads what appendState writes and, like vanilla, takes the default for properties that are missing or unknown. A foreign state, of a
// block that does not exist, is air.
func (c *dialect) readState(r *nbt.Reader, list nbt.Kind) (s registry.State, foreign bool, err error) {
	if list == nbt.String {
		s, foreign = c.defaultState(r.StringBytes())
		return s, foreign, nil
	}
	if list != nbt.CompoundKind {
		return 0, false, damaged("block states of kind %v", list)
	}
	var name []byte
	var props nbt.Raw
	for {
		kind, k := r.NextKey()
		switch {
		case kind == nbt.End:
			if s, foreign = c.defaultState(name); foreign || props.Data == nil {
				return s, foreign, nil
			}
			return c.withProperties(s, props), false, nil
		case kind == nbt.String && (string(k) == c.id || len(k) == 0):
			name = r.StringBytes()
		case kind == nbt.CompoundKind && string(k) == c.props:
			props = r.Raw(kind)
		default:
			r.Skip(kind)
		}
	}
}

// find returns the id of a name, whose namespace may be missing.
func find(r *registry.Registry, name []byte) registry.ID {
	if id, ok := r.ByKey[key.Key(name)]; ok {
		return id
	}
	if bytes.IndexByte(name, ':') < 0 {
		return r.ID(key.MC(string(name)))
	}
	return registry.None
}

func (c *dialect) defaultState(name []byte) (s registry.State, foreign bool) {
	id := find(c.blocks, name)
	if id == registry.None {
		c.miss("There is no block %q on this server. It looks like air, and stays in the file until something changes in the same 16 x 16 x 16 blocks", name)
		return 0, true
	}
	return c.data.Blocks[id].Default, false
}

// miss tells the owner about each name once.
func (c *dialect) miss(what string, name []byte) {
	if _, known := c.missed.LoadOrStore(string(name), true); !known {
		c.log.Warnf(what, name)
	}
}

func (c *dialect) withProperties(s registry.State, props nbt.Raw) registry.State {
	b := c.data.BlockOf(s)
	var r nbt.Reader
	r.Reset(props.Data)
	for {
		kind, name := r.NextKey()
		if kind == nbt.End {
			return s
		}
		if kind != nbt.String {
			r.Skip(kind)
			continue
		}
		value := r.StringBytes()
		for i := range b.Props {
			if b.Props[i].Name != string(name) {
				continue
			}
			for v, text := range b.Props[i].Values {
				if text == string(value) {
					s = b.WithIndex(s, i, v)
				}
			}
		}
	}
}
