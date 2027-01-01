package older

import (
	"encoding/json"
	"fmt"
	"math"
)

// deviation is that of Perlin noise, as the package noise has it.
const deviation = 0.2702247831245211

// noise turns {"firstOctave": n, "amplitudes": [...]}. The amplitude that the newer form needs follows from the old rule for the weight of an octave: a sixth
// through 0.1*(1+1/n), where n octaves lie from the first to the last one that is not 0, through the sum of 1, 1/2, 1/4 and so on for all octaves. Of three ways to
// count them only this one gives what the files of 26.3 have, for all 19 lists of amplitudes.
// not measured: a list that begins with 0.
func noise(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: a noise that is no object", ErrUnsupported)
	}
	o := object(m)
	octave, err := o.must("firstOctave")
	if err != nil {
		return nil, err
	}
	list, ok := o.take("amplitudes").([]any)
	if !ok {
		return nil, fmt.Errorf("%w: a noise without amplitudes", ErrUnsupported)
	}
	if err := o.left(); err != nil {
		return nil, err
	}
	begin, end := -1, 0
	var squares, sum float64
	for i, one := range list {
		n, ok := one.(json.Number)
		if !ok {
			return nil, fmt.Errorf("the amplitude %v", one)
		}
		a, err := n.Float64()
		if err != nil {
			return nil, err
		}
		if a == 0 {
			continue
		}
		if begin < 0 {
			begin = i
		}
		end = i + 1
		w := math.Ldexp(a, -i)
		squares += w * w
		sum += math.Abs(w)
	}
	if begin < 0 {
		return nil, fmt.Errorf("%w: a noise whose amplitudes are all 0", ErrUnsupported)
	}
	n := float64(end - begin)
	return map[string]any{
		"base_octave": octave, "octave_count": len(list), "amplitude_modifiers": list,
		"base_amplitude": 1.0 / 6 / (0.1 * (1 + 1/n)) * (math.Sqrt2 * deviation * 3) * math.Sqrt(squares) / sum,
	}, nil
}
