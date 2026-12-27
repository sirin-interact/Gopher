package codec

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type Config struct {
	Table   *Table
	Data    *registry.Data
	Packets map[string][]string                 // names by id for "play.serverbound" and "play.clientbound"
	Slot    func(world.Ref, world.Class) []byte // memory of a section slot
	Warn    func(error)                         // receives item components that had to be left out, may be nil
}

// Codec is a dialect bound to the data of one version. It is safe for concurrent use.
type Codec struct {
	data *registry.Data
	slot func(world.Ref, world.Class) []byte
	warn func(error)

	out        map[reflect.Type]boundOut
	in         []boundIn
	components []Shape // by id, zero when the component is unknown
	particles  []Shape // by id, zero when the type has no options
	metadata   [][]metaField
	toWire     map[string][]int16 // neutral constant to ordinal, -1 when the version lacks it
	fromWire   map[string][]int16
	chunk      func(*Encoder, *world.Column)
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

func New(c Config) (*Codec, error) {
	d, t := c.Data, c.Table
	if d.Version.Protocol != t.Protocol {
		return nil, fmt.Errorf("codec: the table is for protocol %d, the data for %d", t.Protocol, d.Version.Protocol)
	}
	x := &Codec{data: d, slot: c.Slot, warn: c.Warn, chunk: t.chunk, out: map[reflect.Type]boundOut{}}
	x.encoders.New = func() any { return &Encoder{codec: x} }
	x.decoders.New = func() any { return &Decoder{codec: x} }
	if x.warn == nil {
		x.warn = func(error) {}
	}
	if err := x.bindPackets(t, c.Packets); err != nil {
		return nil, err
	}
	x.bindEnums(t)
	x.components = bindShapes(d.Reg[componentTypes], t.components)
	x.particles = bindShapes(d.Reg[particleTypes], t.particles)
	return x, x.bindMetadata(t)
}

func (c *Codec) bindPackets(t *Table, names map[string][]string) error {
	clientbound := map[string]int32{}
	for id, name := range names["play.clientbound"] {
		clientbound[name] = int32(id)
	}
	for m, entry := range t.out {
		ids := make([]int32, len(entry.packets))
		for i, name := range entry.packets {
			id, ok := clientbound[name]
			if !ok {
				return fmt.Errorf("codec: version %s has no packet %s, needed for %s", c.data.Version.Name, name, m.Elem())
			}
			ids[i] = id
		}
		c.out[m] = boundOut{ids, entry.single, entry.write}
	}
	id, ok := clientbound[chunkPacket]
	if !ok {
		return fmt.Errorf("codec: version %s has no packet %s", c.data.Version.Name, chunkPacket)
	}
	c.chunkID = id
	serverbound := names["play.serverbound"]
	for name := range t.in {
		if !slices.Contains(serverbound, name) {
			return fmt.Errorf("codec: version %s has no serverbound packet %s", c.data.Version.Name, name)
		}
	}
	for _, name := range serverbound {
		c.in = append(c.in, boundIn{name, t.in[name]})
	}
	return nil
}

func (c *Codec) bindEnums(t *Table) {
	c.toWire, c.fromWire = map[string][]int16{}, map[string][]int16{}
	for name, order := range t.enums {
		if known := c.data.Enums[name]; known != nil {
			order = known
		}
		constants := neutral[name]
		to, from := make([]int16, len(constants)), make([]int16, len(order))
		for i := range from {
			from[i] = -1
		}
		for i, constant := range constants {
			to[i] = int16(slices.IndexFunc(order, func(s string) bool { return strings.EqualFold(s, constant) }))
			if to[i] >= 0 {
				from[to[i]] = int16(i)
			}
		}
		c.toWire[name], c.fromWire[name] = to, from
	}
}

func bindShapes(r *registry.Registry, shapes map[key.Key]Shape) []Shape {
	if r == nil {
		return nil
	}
	bound := make([]Shape, len(r.Keys))
	for i, k := range r.Keys {
		bound[i] = shapes[k]
	}
	return bound
}

func (c *Codec) lookup(reg key.Key, name string) (registry.ID, bool) {
	r := c.data.Reg[reg]
	if r == nil {
		return registry.None, false
	}
	id, ok := r.ByKey[key.Key(canonical(name))]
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
	c.chunk(e, column)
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
	d := c.decoders.Get().(*Decoder)
	d.Reset(packet)
	d.depth = 0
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
	return m, nil
}

func typeOf(m out.Message) reflect.Type { return reflect.TypeOf(m) }
