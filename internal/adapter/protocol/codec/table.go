// Package codec turns neutral messages into play packets and play packets into neutral messages.
package codec

import (
	"fmt"
	"maps"
	"reflect"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Table is one dialect. An older one is made by cloning the next newer one and replacing what differs.
type Table struct {
	Protocol int32

	out        map[reflect.Type]outEntry
	in         map[string]func(*Decoder) in.Message
	components map[key.Key]Shape
	particles  map[key.Key]Shape
	metadata   map[string]func(*Encoder, any)
	enums      map[string][]string
	chunk      func(*Encoder, *world.Column)
}

type outEntry struct {
	packets []string
	single  bool
	write   func(*Encoder, out.Message)
}

func (t *Table) Clone() *Table {
	c := *t
	c.out = maps.Clone(t.out)
	c.in = maps.Clone(t.in)
	c.components = maps.Clone(t.components)
	c.particles = maps.Clone(t.particles)
	c.metadata = maps.Clone(t.metadata)
	c.enums = maps.Clone(t.enums)
	return &c
}

// Out registers the encoder of a message that is always this one packet.
func Out[M any, P interface {
	*M
	out.Message
}](t *Table, write func(*Encoder, P), packet string) {
	t.out[reflect.TypeFor[P]()] = outEntry{[]string{packet}, true, func(e *Encoder, m out.Message) { write(e, m.(P)) }}
}

// OutOf registers the encoder of a message that chooses its packets itself, see Encoder.Packet and Encoder.Batch.
func OutOf[M any, P interface {
	*M
	out.Message
}](t *Table, write func(*Encoder, P), packets ...string) {
	t.out[reflect.TypeFor[P]()] = outEntry{packets, false, func(e *Encoder, m out.Message) { write(e, m.(P)) }}
}

// Omit makes a message encode to nothing.
func (t *Table) Omit(m out.Message) { delete(t.out, reflect.TypeOf(m)) }

// In registers the decoder of one packet. Packets without a decoder become in.Ignored.
func (t *Table) In(packet string, read func(*Decoder) in.Message) { t.in[packet] = read }

func (t *Table) Component(name string, s Shape) { t.components[key.MC(name)] = s }

// Particle registers the options of a particle type. Types without an entry have none.
func (t *Table) Particle(name string, options Shape) { t.particles[key.MC(name)] = options }

// Metadata registers an entity data serializer for values of type V.
func Metadata[V any](t *Table, serializer string, write func(*Encoder, V)) {
	t.metadata[serializer] = func(e *Encoder, v any) {
		x, ok := v.(V)
		if !ok {
			e.Fail(fmt.Errorf("%s takes %s, not %T", serializer, reflect.TypeFor[V](), v))
			return
		}
		write(e, x)
	}
}

// Enum lists the constants of an enum that is sent by ordinal. The order in the version pack has precedence.
func (t *Table) Enum(name string, constants ...string) { t.enums[name] = constants }

// Chunk replaces the chunk encoder.
func (t *Table) Chunk(write func(*Encoder, *world.Column)) { t.chunk = write }
