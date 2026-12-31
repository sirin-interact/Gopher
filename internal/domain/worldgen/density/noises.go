package density

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// noiseVal is a noise of a data pack, sampled at a place of the world. The shifts
// are functions of their own, of the block.
type noiseVal struct {
	n                      *noise.Normal
	xz, y                  float64 // the scales of a noise stay as long as they are written
	shiftX, shiftY, shiftZ node
}

// shift returns the shift of one place as the noise sees it.
func (v *noiseVal) shift(s node, x, y, z int32) float64 {
	if s == nil { // a shift that is not there is nothing
		return 0
	}
	return float64(s.at(x, y, z))
}

func (v *noiseVal) at(x, y, z int32) float32 {
	return v.n.Get(float64(x)*v.xz+v.shift(v.shiftX, x, y, z),
		float64(y)*v.y+v.shift(v.shiftY, x, y, z),
		float64(z)*v.xz+v.shift(v.shiftZ, x, y, z))
}

// noiseNode reads {"type": "noise"}.
func (b *Builder) noiseNode(f fields, s *parseState) (node, error) {
	id, err := idOf(f, "noise")
	if err != nil {
		return nil, err
	}
	xz, err := number(f, "xz_scale")
	if err != nil {
		return nil, err
	}
	y, err := number(f, "y_scale")
	if err != nil {
		return nil, err
	}
	shiftX, err := b.subOpt(f, "shift_x", s)
	if err != nil {
		return nil, err
	}
	shiftY, err := b.subOpt(f, "shift_y", s)
	if err != nil {
		return nil, err
	}
	shiftZ, err := b.subOpt(f, "shift_z", s)
	if err != nil {
		return nil, err
	}
	if err := known(f, "noise", "xz_scale", "y_scale", "shift_x", "shift_y", "shift_z"); err != nil {
		return nil, err
	}

	n, err := b.Noise(id)
	if err != nil {
		return nil, err
	}
	return &noiseVal{n: n, xz: xz, y: y, shiftX: shiftX, shiftY: shiftY, shiftZ: shiftZ}, nil
}

// idOf returns a field that names a file.
func idOf(f fields, name string) (string, error) {
	id, err := text(f, name)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return id, nil
}

// shift is a noise taken at a quarter of a block, four times as strong.
type shift struct {
	n   *noise.Normal
	byZ bool // the x and the z of the shift are the other way about
}

func (s *shift) at(x, y, z int32) float32 {
	if s.byZ { // the second and the third place are the x and the z
		return float32(s.n.Get(float64(z)*0.25, float64(x)*0.25, 0) * 4)
	}
	return float32(s.n.Get(float64(x)*0.25, 0, float64(z)*0.25) * 4)
}

// shiftNode reads {"type": "shift_a"} or {"type": "shift_b"}.
func (b *Builder) shiftNode(name string, f fields, s *parseState) (node, error) {
	id, err := idOf(f, "noise")
	if err != nil {
		return nil, err
	}
	if err := known(f, "noise"); err != nil {
		return nil, err
	}
	n, err := b.Noise(id)
	if err != nil {
		return nil, err
	}
	return &shift{n: n, byZ: name == "shift_b"}, nil
}

// blendedVal is the oldest noise of the terrain.
type blendedVal struct{ n *noise.Blended }

func (v *blendedVal) at(x, y, z int32) float32 {
	return v.n.Get(float64(x), float64(y), float64(z))
}

// blendedNode reads {"type": "old_blended_noise"}. Every function gets a new one.
func (b *Builder) blendedNode(f fields, s *parseState) (node, error) {
	xz, err := number(f, "xz_scale")
	if err != nil {
		return nil, err
	}
	y, err := number(f, "y_scale")
	if err != nil {
		return nil, err
	}
	xzFactor, err := number(f, "xz_factor")
	if err != nil {
		return nil, err
	}
	yFactor, err := number(f, "y_factor")
	if err != nil {
		return nil, err
	}
	smear, err := number(f, "smear_scale_multiplier")
	if err != nil {
		return nil, err
	}
	if err := known(f, "xz_scale", "y_scale", "xz_factor", "y_factor", "smear_scale_multiplier"); err != nil {
		return nil, err
	}

	return &blendedVal{n: noise.NewBlended(b.terrain(), noise.BlendedParams{
		XZScale: xz, YScale: y, XZFactor: xzFactor, YFactor: yFactor, Smear: smear})}, nil
}
