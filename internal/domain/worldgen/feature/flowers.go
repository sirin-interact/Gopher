package feature

// Measured with src/measure/pale_flower1.py to pale_flower8.py of the oracle: 148,000 blocks of the even field, 5760 of the sparse one with their
// numbers and 292,000 of the patched one at known places of an empty world, all the same, also 28 million blocks away.
// Not measured: that the last share is 0.9999 and not another one up to 0.99995, for which a list of 20000 entries is too short.

import (
	"encoding/json"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

type (
	// field is a noise that is the same in every world, as it has a seed of its own.
	field struct {
		n     *noise.Normal
		scale float32
	}
	// evenField chooses from a list by the noise alone, so that the same flowers grow together.
	evenField struct {
		field
		of []State
	}
	// patchedField chooses from a few entries of the list only, and a slow noise says which ones these are around a place.
	patchedField struct {
		evenField
		slow        field
		least, most int32
	}
	// sparseField has some flowers only where the noise is low, and elsewhere mostly the usual one.
	sparseField struct {
		field
		below, chance float32
		low, high     []State
		usual         State
	}
)

func (b *Book) flowers(o *object) (provider, error) {
	seed := int64(o.integer("seed"))
	f := fieldOf(o, seed, "noise", "scale")
	switch o.kind {
	case "noise":
		p := &evenField{f, b.states(o, "states")}
		return p, o.end()
	case "dual_noise":
		p := &patchedField{evenField: evenField{f, b.states(o, "states")}, slow: fieldOf(o, seed, "slow_noise", "slow_scale")}
		var l []int32
		if err := json.Unmarshal(o.raw("variety"), &l); err != nil || len(l) != 2 || l[0] < 1 || l[1] < l[0] {
			o.fail(o.unknown("other forms of variety"))
		} else {
			p.least, p.most = l[0], l[1]
		}
		return p, o.end()
	}
	p := &sparseField{field: f, below: float32(o.number("threshold")), chance: float32(o.number("high_chance")), low: b.states(o, "low_states"), high: b.states(o, "high_states")}
	var err error
	p.usual, err = b.state(o.raw("default_state"))
	o.fail(err)
	return p, o.end()
}

func fieldOf(o *object, seed int64, name, scale string) (f field) {
	p, err := noise.ParseParams(o.raw(name))
	o.fail(err)
	f.scale = float32(o.number(scale))
	if o.err == nil {
		f.n = noise.NewNormal(random.NewLegacy(seed), p)
	}
	return f
}

func (b *Book) states(o *object, name string) (l []State) {
	for _, raw := range o.list(name) {
		s, err := b.state(raw)
		o.fail(err)
		l = append(l, s)
	}
	if len(l) == 0 {
		o.fail(fmt.Errorf("%s: no %s", o.kind, name))
	}
	return l
}

// get reads the noise. The place is scaled in doubles.
func (f *field) get(x, y, z int32) float32 {
	s := float64(f.scale)
	return f.n.Get(float64(x)*s, float64(y)*s, float64(z)*s)
}

// rough reads the noise at a place that is scaled in floats, as it is for slow noises. Only 240 of 170430 blocks near the middle of the world show it,
// but all of 29853 that lie 28 million blocks away need it (pale_flower7.py, pale_flower8.py).
func (f *field) rough(x, y, z int32) float32 {
	return f.n.Get(float64(float32(x)*f.scale), float64(float32(y)*f.scale), float64(float32(z)*f.scale))
}

// fieldEnd is where the noise from -1 to 1, seen as a share from 0 to 1, is cut off. Only a list of more than 10000 entries shows that it is less than 1.
const fieldEnd = 0.9999

// listed divides the noise from -1 to 1 evenly among n entries.
func listed(v float32, n int) int { return int(clamp32((v+1)/2, 0, fieldEnd) * float32(n)) }

func (p *evenField) at(_ *Area, _ random.Source, x, y, z int32) (State, bool) {
	return p.of[listed(p.get(x, y, z), len(p.of))], true
}

// The slow noise is read at the place for the first kind, this far away for the second, twice as far for the third, and so on.
const kindX, kindZ = 54545, 34234

// at reads only the kind that the noise asks for.
func (p *patchedField) at(_ *Area, _ random.Source, x, y, z int32) (State, bool) {
	v := p.slow.rough(x, y, z)
	n := p.least + int32(clamp32((v+1)/2, 0, 1)*float32(p.most-p.least+1))
	if k := int32(listed(p.get(x, y, z), int(n))); k > 0 {
		v = p.slow.rough(x+k*kindX, y, z+k*kindZ)
	}
	return p.of[listed(v, len(p.of))], true
}

func (p *sparseField) at(_ *Area, r random.Source, x, y, z int32) (State, bool) {
	if p.get(x, y, z) < p.below {
		return p.low[r.IntN(int32(len(p.low)))], true
	}
	if r.Float() < p.chance {
		return p.high[r.IntN(int32(len(p.high)))], true
	}
	return p.usual, true
}
