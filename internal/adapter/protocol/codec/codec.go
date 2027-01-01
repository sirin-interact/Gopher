package codec

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type Config struct {
	Table   *Table
	Data    *registry.Data
	Packets map[string][]string // names by id for "play.serverbound" and "play.clientbound"
	Views   Views               // nothing for the memory of package world
	Whole   []string            // components with other items that everybody gets in full, however large they are
	Warn    func(error)         // receives item components that had to be left out, on any goroutine; may be nil
}

// Codec writes and reads the packets of one version. It is safe for concurrent use.
type Codec struct {
	data  *registry.Data
	views Views
	warn  func(error)

	items, types *registry.Registry // those of items and their components, which every slot needs
	stackSize    registry.ID

	// Events and statistics carry untyped numbers. Resolve their meanings once.
	fallingBlock           registry.ID
	destroy, particlesOnly registry.LevelEvent
	counted                []*registry.Registry

	out        map[reflect.Type]boundOut
	in         []boundIn
	components []Shape // by id, zero when the component is unknown
	particles  []Shape // by id, zero when the type has no options
	metadata   [][]metaField
	bags       []registry.ID      // components with other items that others get without details when they are large
	toWire     map[string][]int16 // neutral constant to ordinal, -1 when the version lacks it
	fromWire   map[string][]int16
	chunk      chunkLayout
	chunkID    int32

	encoders, decoders sync.Pool
}

type boundOut struct {
	ids    []int32
	single bool
	write  func(*Encoder, out.Message)
}

type boundIn struct {
	name string
	read func(*Decoder) in.Message
}

var _ port.Codec = (*Codec)(nil)

const chunkPacket = "level_chunk_with_light"

// New fails when the table lacks a layout of the version, or the pack a name that the table needs. The error lists all of them.
func New(c Config) (*Codec, error) {
	d, t := c.Data, c.Table
	x := &Codec{data: d, views: c.Views, warn: c.Warn, items: d.Reg[items], types: d.Reg[componentTypes], chunk: chunkLayoutOf(d), out: map[reflect.Type]boundOut{}}
	x.stackSize = d.ID(componentTypes, "minecraft:max_stack_size")
	x.fallingBlock = registry.None
	if len(d.DisplayStates) != 0 {
		x.fallingBlock = d.ID(entityTypes, "minecraft:falling_block")
		x.destroy = d.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"]
		x.particlesOnly = d.LevelEvents["PARTICLES_DESTROY_BLOCK"]
	}
	if len(d.DisplayStates) != 0 || x.items != nil && len(x.items.Display) != 0 {
		if kinds := d.Reg["minecraft:stat_type"]; kinds != nil {
			x.counted = make([]*registry.Registry, len(kinds.Keys))
			for i, kind := range kinds.Keys {
				x.counted[i] = d.Reg[scoreboard.Counted(kind)]
			}
		}
	}
	x.encoders.New = func() any { return &Encoder{codec: x} }
	x.decoders.New = func() any { return &Decoder{codec: x} }
	if x.warn == nil {
		x.warn = func(error) {}
	}
	if x.views.Blocks == nil {
		x.views = Views{
			Blocks: func(c *world.Column, i int) Cells { return Cells(c.Blocks(i)) },
			Biomes: func(c *world.Column, i int) Cells { return Cells(c.Biomes(i)) },
			Sky:    func(c *world.Column, i int) *[lightSize]byte { return (*[lightSize]byte)(c.Levels(world.Sky, i)) },
			Glow:   func(c *world.Column, i int) *[lightSize]byte { return (*[lightSize]byte)(c.Levels(world.Glow, i)) },
		}
	}
	problems := slices.Concat(x.bindOut(t, c.Packets["play.clientbound"]), x.bindIn(t, c.Packets["play.serverbound"]), x.bindEnums(), x.bindMetadata(t))
	x.components = bindShapes(d, componentTypes, t.components, &problems)
	x.particles = bindShapes(d, particleTypes, t.particles, &problems)
	for _, name := range [...]string{"minecraft:container", "minecraft:charged_projectiles", "minecraft:bundle_contents"} {
		if id := d.ID(componentTypes, key.Key(name)); id != registry.None && !slices.ContainsFunc(c.Whole, func(own string) bool { return item.Canonical(own) == name }) {
			x.bags = append(x.bags, id)
		}
	}
	if len(problems) > 0 {
		slices.SortFunc(problems, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
		return nil, fmt.Errorf("codec: version %s: %w", d.Version.Name, errors.Join(problems...))
	}
	return x, nil
}

func (c *Codec) bindOut(t *Table, names []string) (problems []error) {
	id := func(name, message string) int32 {
		at := slices.Index(names, name)
		if at < 0 {
			problems = append(problems, fmt.Errorf("no packet %s, needed for %s", name, message))
		}
		return int32(at)
	}
	encoders, missing := t.out.at(c.data.Version.Protocol)
	for m := range missing {
		problems = append(problems, fmt.Errorf("no layout of %s", m.Elem()))
	}
	for m, entry := range encoders {
		if entry.write == nil {
			continue
		}
		ids := make([]int32, len(entry.packets))
		for i, name := range entry.packets {
			ids[i] = id(name, m.Elem().String())
		}
		c.out[m] = boundOut{ids, entry.single, entry.write}
	}
	c.chunkID = id(chunkPacket, "chunks")
	return problems
}

func (c *Codec) bindIn(t *Table, names []string) (problems []error) {
	decoders, missing := t.in.at(c.data.Version.Protocol)
	for _, name := range names {
		if missing[name] {
			problems = append(problems, fmt.Errorf("no layout of the serverbound packet %s", name))
		}
		c.in = append(c.in, boundIn{name, decoders[name]})
	}
	for name, read := range decoders {
		if read != nil && !slices.Contains(names, name) {
			problems = append(problems, fmt.Errorf("no serverbound packet %s", name))
		}
	}
	return problems
}

func bindShapes(d *registry.Data, reg key.Key, shapes history[key.Key, Shape], problems *[]error) []Shape {
	r := d.Reg[reg]
	if r == nil {
		*problems = append(*problems, fmt.Errorf("no registry %s", reg))
		return nil
	}
	layouts, missing := shapes.at(d.Version.Protocol)
	bound := make([]Shape, len(r.Keys))
	for i, k := range r.Keys {
		if missing[k] {
			*problems = append(*problems, fmt.Errorf("no layout of %s in %s", k, reg))
		}
		bound[i] = layouts[k]
	}
	return bound
}

func (c *Codec) lookup(reg key.Key, name string) (registry.ID, bool) {
	r := c.data.Reg[reg]
	if r == nil {
		return registry.None, false
	}
	id, ok := r.ByKey[key.Named(name)]
	return id, ok
}

func (c *Codec) Version() registry.Version { return c.data.Version }

// Append adds m to dst: nothing when the version lacks it, a batch for wire.Packets when it takes several packets.
func (c *Codec) Append(dst []byte, m out.Message) ([]byte, error) {
	e := c.encoder(dst)
	e.message(m)
	return c.finish(e, dst, m)
}

func (c *Codec) AppendChunk(dst []byte, column *world.Column) ([]byte, error) {
	e := c.encoder(dst)
	e.VarInt(c.chunkID)
	e.chunk(column)
	return c.finish(e, dst, column)
}

func (c *Codec) encoder(dst []byte) *Encoder {
	e := c.encoders.Get().(*Encoder)
	e.B, e.err, e.batch, e.bundle = dst, nil, false, false
	return e
}

func (c *Codec) finish(e *Encoder, dst []byte, what any) ([]byte, error) {
	e.closePart()
	b, err := e.B, e.err
	e.B = nil
	c.encoders.Put(e)
	if err != nil {
		return dst, fmt.Errorf("codec: encode %T: %w", what, err)
	}
	return b, nil
}

// Decode reads one serverbound packet, id included. The message is a value from package in and does not refer to packet.
func (c *Codec) Decode(packet []byte) (in.Message, error) {
	return c.DecodeInto(packet, nil)
}

// DecodeInto is Decode with an optional destination for frequent movement packets.
// A successful move returns dst itself. Copy its value before reusing dst.
func (c *Codec) DecodeInto(packet []byte, dst *in.Move) (in.Message, error) {
	d := c.decoders.Get().(*Decoder)
	d.Reset(packet)
	d.depth, d.memory = 0, 0
	defer func() {
		d.Reset(nil)
		c.decoders.Put(d)
	}()
	id := d.VarInt()
	if err := d.Err(); err != nil {
		return nil, fmt.Errorf("codec: packet id: %w", err)
	}
	if id < 0 || int(id) >= len(c.in) {
		return nil, fmt.Errorf("codec: unknown packet %d", id)
	}
	p := &c.in[id]
	if p.read == nil {
		return in.Ignored{Name: p.name}, nil
	}
	m := p.read(d)
	if err := d.Close(); err != nil {
		return nil, fmt.Errorf("codec: decode %s: %w", p.name, err)
	}
	if m == &d.move {
		// Publish only after checking the whole packet, and never expose the pooled decoder.
		if dst == nil {
			return d.move, nil
		}
		*dst = d.move
		return dst, nil
	}
	return m, nil
}
