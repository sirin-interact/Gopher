package command

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const particleTypes = "minecraft:particle_type"

// Particle is a kind of particle with its options, nil when none were written.
type Particle struct {
	ID      registry.ID
	Options *nbt.Compound
}

type particle struct{ data *registry.Data }

// Particles accepts a particle such as flame or dust{color:[1.0,0.0,0.0],scale:1.0}. The value is a Particle.
func Particles(d *registry.Data) Type { return particle{d} }

func (particle) Spec() Spec { return Spec{Type: "minecraft:particle"} }

func (p particle) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	k, failure := readKey(r)
	if failure != nil {
		return nil, failure
	}
	x := Particle{ID: lookup(p.data, particleTypes, k)}
	if x.ID == registry.None {
		return nil, r.failAt(start, "particle.notFound", k)
	}
	if r.more() && r.peek() == '{' {
		if x.Options, failure = readCompound(r); failure != nil {
			return nil, failure
		}
	}
	return x, nil
}

func (p particle) suggest(c *Completion) { c.Keys(entries(p.data, particleTypes)) }

// EntriesOf suggests the entries of a registry for an argument that also accepts other keys.
func EntriesOf(d *registry.Data, name key.Key) func(*Completion) {
	return func(c *Completion) { c.Keys(entries(d, name)) }
}

// ReadSelector reads a name, a UUID or a selector as an argument for entities would.
func ReadSelector(d *registry.Data, s string, src Source) (*Selector, bool) {
	r := &Reader{line: s}
	v, failure := Entities(d).parse(r, src)
	who, ok := v.(*Selector)
	return who, ok && failure == nil && !r.more()
}
