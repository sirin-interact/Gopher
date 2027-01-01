package noise

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const (
	deviation = 0.2702247831245211 // of Perlin noise
	second    = 1.0181268882175227 // how much finer the second half of a Normal is, so that the lattices do not meet
)

// Params says how the octaves of a Normal are weighed.
type Params struct {
	BaseAmplitude float64
	BaseOctave    int
	Modifiers     []float64 // one for each octave, the lowest frequency first
}

// ParseParams reads the file of a noise in a data pack.
func ParseParams(data []byte) (Params, error) {
	from := struct {
		Amplitude *float64  `json:"base_amplitude"`
		Octave    *int      `json:"base_octave"`
		Count     *int      `json:"octave_count"`
		Modifiers []float64 `json:"amplitude_modifiers"`
	}{}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&from); err != nil {
		return Params{}, err
	}
	if from.Octave == nil {
		return Params{}, errors.New("a noise without base_octave")
	}
	p, count := Params{BaseAmplitude: 1, BaseOctave: *from.Octave, Modifiers: from.Modifiers}, 1
	if from.Amplitude != nil {
		p.BaseAmplitude = *from.Amplitude
	}
	if from.Count != nil {
		count = *from.Count
	}
	if count < 1 || count > 64 {
		return Params{}, fmt.Errorf("a noise with %d octaves", count)
	}
	if p.Modifiers == nil {
		for range count {
			p.Modifiers = append(p.Modifiers, 1)
		}
	}
	if len(p.Modifiers) != count {
		return Params{}, fmt.Errorf("a noise with %d octaves and %d modifiers", count, len(p.Modifiers))
	}
	return p, nil
}

type layer struct {
	noise     *Perlin
	frequency float64
	amplitude float32
}

// Normal adds up two stacks of octaves, which makes its values about normally distributed.
type Normal struct {
	layers  []layer
	weights []float64 // the amplitudes of the layers before they were rounded
}

// NewNormal draws the octaves by their names.
func NewNormal(r random.Source, p Params) *Normal {
	var squares, sum, all float64
	for i, m := range p.Modifiers {
		weight := math.Ldexp(1, -i)
		squares += float64(m * weight * m * weight)
		sum += math.Abs(m * weight)
		all += weight
	}
	factor := p.BaseAmplitude / (math.Sqrt2 * deviation * 3) / math.Sqrt(squares) / all * sum
	a, b := r.ForkPositional(), r.ForkPositional()
	n := &Normal{}
	for i, m := range p.Modifiers {
		if m == 0 {
			continue
		}
		name := "octave_" + strconv.Itoa(p.BaseOctave+i)
		frequency, weight := math.Ldexp(1, p.BaseOctave+i), factor*m*math.Ldexp(1, -i)
		amplitude := float32(weight)
		n.weights = append(n.weights, weight, weight)
		n.layers = append(n.layers, layer{NewPerlin(a.FromHashOf(name)), frequency, amplitude}, layer{NewPerlin(b.FromHashOf(name)), frequency * second, amplitude})
	}
	return n
}

// NewNetherClimate draws the octaves one after the other from the same source, as the oldest worlds did. Only two noises of the nether are still made so.
func NewNetherClimate(r random.Source, p Params) *Normal {
	const skipped = 262 // numbers that an octave takes which is not there
	first, last, all := -1, 0, 0.0
	for i, m := range p.Modifiers {
		all += math.Ldexp(1, -i)
		if m != 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	factor := float32(1.0 / 6 / (0.1 * (1 + 1/float64(last-first+1))))
	n := &Normal{}
	for half := range 2 {
		made := make([]*Perlin, len(p.Modifiers))
		for i := -p.BaseOctave; i >= 0; i-- {
			switch wanted := i < len(made) && p.Modifiers[i] != 0; {
			case wanted:
				made[i] = NewPerlin(r)
			case i == -p.BaseOctave:
				NewPerlin(r)
			default:
				r.Consume(skipped)
			}
		}
		for i, m := range p.Modifiers {
			if made[i] == nil {
				continue
			}
			frequency := math.Ldexp(1, p.BaseOctave+i)
			if half == 1 {
				frequency *= second
			}
			n.layers = append(n.layers, layer{made[i], frequency, float32(float32(m*math.Ldexp(1, -i)/all) * factor)})
			n.weights = append(n.weights, m*math.Ldexp(1, -i)/all/6/(0.1*(1+1/float64(last-first+1))))
		}
	}
	return n
}

// most is more than Perlin noise can get at any place, and smearedMost the same for noise that sees the height in steps: each corner of a cell adds at most its weight times two of its
// three distances along the axes. src/measure/e_bound.py of the oracle has found no larger sums than 1.04 and 1.54, and none above 1.11 and 1.63 can hide between the places it tried.
const (
	most        = 1.125
	smearedMost = 1.75
)

// Most returns a number that no value of the noise is farther from zero than.
func (n *Normal) Most() float32 {
	sum := float32(0)
	for i := range n.layers {
		sum += max(n.layers[i].amplitude, -n.layers[i].amplitude) * most
	}
	return sum
}

// Get returns the noise at a place.
func (n *Normal) Get(x, y, z float64) float32 {
	var sum float32
	for i := range n.layers {
		l := &n.layers[i]
		sum += float32(l.amplitude * l.noise.Get(x*l.frequency, y*l.frequency, z*l.frequency))
	}
	return sum
}
