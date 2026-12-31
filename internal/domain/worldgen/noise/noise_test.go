// The tests here need no oracle.
package noise

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestParseParams reads the params of a noise, with the defaults the game has
// when a file says less.
func TestParseParams(t *testing.T) {
	p, err := ParseParams([]byte(`{"base_octave": -8}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseAmplitude != 1 || p.BaseOctave != -8 || len(p.Modifiers) != 1 || p.Modifiers[0] != 1 {
		t.Errorf(`{"base_octave": -8} = %+v`, p)
	}

	p, err = ParseParams([]byte(`{"base_amplitude": 2.5, "base_octave": -10, "octave_count": 3, "amplitude_modifiers": [1, 2, 0.5]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseAmplitude != 2.5 || p.BaseOctave != -10 || len(p.Modifiers) != 3 || p.Modifiers[2] != 0.5 {
		t.Errorf("a whole noise = %+v", p)
	}

	for _, bad := range []string{
		`{}`, // no base_octave
		`{"base_octave": 2, "octave_count": 0}`,
		`{"base_octave": 2, "amplitude_modifiers": [1, 2]}`,
		`{"base_octave": 2, "amplitude_modifiers": []}`,
		`{"base_octave": 2, "first_is_base_octave": true}`,
	} {
		if p, err := ParseParams([]byte(bad)); err == nil {
			t.Errorf("%s = %+v, want an error", bad, p)
		}
	}
}

// TestPerlinWrapsFarCoordinates says that a place and the same place shifted by
// whole periods give the same noise.
func TestPerlinWrapsFarCoordinates(t *testing.T) {
	n := NewPerlin(random.NewXoroshiro(1234))
	for _, p := range [][3]float64{{0, 0, 0}, {1.5, -12.25, 300}, {1e6, 1e6, -1e6}} {
		want := n.Get(p[0], p[1], p[2])
		for _, shift := range []float64{1 << 25, -1 << 25, 3 << 25} {
			if got := n.Get(p[0]+shift, p[1]+shift, p[2]+shift); got != want {
				t.Errorf("Get(%v shifted by %v) = %v, want %v", p, shift, got, want)
			}
		}
	}
}
