package codec

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Table holds every layout under the first protocol that uses it. A version gets the newest one that is not newer than itself.
// Protocol 774 is 1.21.11, 775 is 26.1, 776 is 26.2, 777 is 26.3 and 779 is 26.4.1.
type Table struct {
	out        history[reflect.Type, outEntry]
	in         history[string, func(*Decoder) in.Message]
	components history[key.Key, Shape]
	particles  history[key.Key, Shape]
	metadata   history[string, func(*Encoder, any)]
}

type outEntry struct {
	packets []string
	single  bool
	write   func(*Encoder, out.Message)
}

type history[K comparable, V any] map[K][]edition[V]

type edition[V any] struct {
	since  int32
	layout V
}

func (h history[K, V]) add(since int32, k K, layout V) {
	at, found := slices.BinarySearchFunc(h[k], since, func(e edition[V], since int32) int { return int(e.since - since) })
	if found {
		panic(fmt.Sprintf("codec: two layouts of %v since protocol %d", k, since))
	}
	h[k] = slices.Insert(h[k], at, edition[V]{since, layout})
}

// at returns the layouts of one protocol, and what has only newer ones.
func (h history[K, V]) at(protocol int32) (layouts map[K]V, missing map[K]bool) {
	layouts, missing = map[K]V{}, map[K]bool{}
	for k, editions := range h {
		missing[k] = true
		for _, e := range editions {
			if e.since <= protocol {
				layouts[k] = e.layout
				delete(missing, k)
			}
		}
	}
	return layouts, missing
}

// NewTable returns the layouts of 26.4.1. Older versions are refused as long as one of theirs is missing.
func NewTable() *Table {
	t := &Table{history[reflect.Type, outEntry]{}, history[string, func(*Decoder) in.Message]{},
		history[key.Key, Shape]{}, history[key.Key, Shape]{}, history[string, func(*Encoder, any)]{}}
	addComponents(t)
	addParticles(t)
	addMetadata(t)
	addWorld(t)
	addEntities(t)
	addContainers(t)
	addPlayer(t)
	addInterface(t)
	addServerbound(t)
	return t
}

// Out registers the encoder of a message that is always this one packet.
func Out[M any, P interface {
	*M
	out.Message
}](t *Table, since int32, write func(*Encoder, P), packet string) {
	t.out.add(since, reflect.TypeFor[P](), outEntry{[]string{packet}, true, func(e *Encoder, m out.Message) { write(e, m.(P)) }})
}

// OutOf registers the encoder of a message that chooses its packets itself, see Encoder.Packet and Encoder.Batch.
func OutOf[M any, P interface {
	*M
	out.Message
}](t *Table, since int32, write func(*Encoder, P), packets ...string) {
	t.out.add(since, reflect.TypeFor[P](), outEntry{packets, false, func(e *Encoder, m out.Message) { write(e, m.(P)) }})
}

// Omit makes a message encode to nothing.
func (t *Table) Omit(since int32, m out.Message) { t.out.add(since, reflect.TypeOf(m), outEntry{}) }

// In registers the decoder of one packet, nil when the packet no longer exists. Packets without a decoder become in.Ignored.
func (t *Table) In(since int32, packet string, read func(*Decoder) in.Message) {
	t.in.add(since, packet, read)
}

// Component registers the value of an item component. Types without an entry stay opaque.
func (t *Table) Component(since int32, name string, s Shape) {
	t.components.add(since, key.MC(name), s)
}

// Particle registers the options of a particle type. Types without an entry have none.
func (t *Table) Particle(since int32, name string, options Shape) {
	t.particles.add(since, key.MC(name), options)
}

// Metadata registers an entity data serializer for values of type V.
func Metadata[V any](t *Table, since int32, serializer string, write func(*Encoder, V)) {
	t.metadata.add(since, serializer, func(e *Encoder, v any) {
		x, ok := v.(V)
		if !ok {
			e.Fail(fmt.Errorf("%s takes %s, not %T", serializer, reflect.TypeFor[V](), v))
			return
		}
		write(e, x)
	})
}
