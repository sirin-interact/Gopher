package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the formulas of the three fields; the shift of the second kind was found by search.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"encoding/json"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

type (
	// flowerField chooses among blocks by a noise, so that the same ones grow together.
	flowerField struct {
		n     *noise.Normal
		scale float32
		of    []State
	}
	// mixedField chooses among one to three kinds, which a slow noise picks for the region.
	mixedField struct {
		flowerField
		slow        *noise.Normal
		slowScale   float32
		least, most int32
	}
	// rareField has some blocks only where a noise is low, and elsewhere mostly the usual one.
	rareField struct {
		n                    *noise.Normal
		scale, below, chance float32
		low, high            []State
		usual                State
	}
)

func (b *Book) flowers(o *object) (provider, error) {
	seed := int64(o.integer("seed"))
	n, scale := noiseOf(o, "noise", seed), float32(o.number("scale"))
	if o.kind == "dual_noise" {
		p := &mixedField{flowerField: flowerField{n, scale, b.states(o, "states")}, slow: noiseOf(o, "slow_noise", seed), slowScale: float32(o.number("slow_scale"))}
		var l []int32
		if err := json.Unmarshal(o.raw("variety"), &l); err != nil || len(l) != 2 || l[1] > int32(len(mixedRoom{})) {
			o.fail(o.unknown("other forms of variety"))
		} else {
			p.least, p.most = l[0], l[1]
		}
		return p, o.end()
	}
	if o.kind == "noise" {
		p := &flowerField{n, scale, b.states(o, "states")}
		return p, o.end()
	}
	p := &rareField{n: n, scale: scale, below: float32(o.number("threshold")), chance: float32(o.number("high_chance")), low: b.states(o, "low_states"), high: b.states(o, "high_states")}
	var err error
	p.usual, err = b.state(o.raw("default_state"))
	o.fail(err)
	return p, o.end()
}

// noiseOf makes a noise that depends on a seed of its own and not on that of the world.
func noiseOf(o *object, name string, seed int64) *noise.Normal {
	p, err := noise.ParseParams(o.raw(name))
	o.fail(err)
	if o.err != nil {
		return nil
	}
	return noise.NewNormal(random.NewLegacy(seed), p)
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

func (p *flowerField) at(_ *Area, _ random.Source, x, y, z int32) (State, bool) {
	s := float64(p.scale)
	return pick(p.of, p.n.Get(float64(x)*s, float64(y)*s, float64(z)*s)), true
}

// pick takes one of a list by a noise, of which -1 is the first and 1 the last.
func pick(l []State, v float32) State {
	return l[int(clamp32((1+v)/2, 0, 0.9999)*float32(len(l)))]
}

// mixedRoom holds the kinds of one place.
type mixedRoom [8]State

// Where the slow noise is read for the second kind, and twice as far away for the third. Found by trying every place within 150000 blocks:
// this one alone explains all of 8764 flowers, and the next best 87 % of them.
const mixedX, mixedZ = 54545, 34234

func (p *mixedField) at(_ *Area, _ random.Source, x, y, z int32) (State, bool) {
	slow, fast := float64(p.slowScale), float64(p.scale)
	get := func(x, z int32) float32 { return p.slow.Get(float64(x)*slow, float64(y)*slow, float64(z)*slow) }
	v := get(x, z)
	n := p.least + int32(clamp32((v+1)/2, 0, 1)*float32(p.most+1-p.least))
	var kinds mixedRoom
	n = min(n, int32(len(kinds)))
	kinds[0] = pick(p.of, v)
	for i := int32(1); i < n; i++ {
		kinds[i] = pick(p.of, get(x+i*mixedX, z+i*mixedZ))
	}
	return pick(kinds[:n], p.n.Get(float64(x)*fast, float64(y)*fast, float64(z)*fast)), true
}

func (p *rareField) at(_ *Area, r random.Source, x, y, z int32) (State, bool) {
	s := float64(p.scale)
	if p.n.Get(float64(x)*s, float64(y)*s, float64(z)*s) < p.below {
		return p.low[r.IntN(int32(len(p.low)))], true
	}
	if r.Float() < p.chance {
		return p.high[r.IntN(int32(len(p.high)))], true
	}
	return p.usual, true
}
