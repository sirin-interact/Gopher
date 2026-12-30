package command

import (
	"fmt"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Coordinate is a number, or an offset when it was written with ~ or ^.
type Coordinate struct {
	Value    float64
	Relative bool
}

// Position is a place that may depend on where the source stands and looks.
type Position struct {
	X, Y, Z Coordinate
	Local   bool // offsets go left, up and forward
	Flat    bool // forward does not go up or down
}

// Origin is what a Position is relative to.
type Origin struct {
	Pos geom.Vec3
	Rot geom.Rot
	Eye float64 // height that local offsets start from
}

func (p Position) Resolve(o Origin) geom.Vec3 {
	if p.Local {
		return p.local(o)
	}
	return geom.Vec3{X: p.X.from(o.Pos.X), Y: p.Y.from(o.Pos.Y), Z: p.Z.from(o.Pos.Z)}
}

func (c Coordinate) from(base float64) float64 {
	if c.Relative {
		return base + c.Value
	}
	return c.Value
}

func (p Position) local(o Origin) geom.Vec3 {
	sinYaw, cosYaw := math.Sincos(float64(o.Rot.Yaw) * math.Pi / 180)
	if p.Flat {
		o.Rot.Pitch = 0
	}
	sinPitch, cosPitch := math.Sincos(float64(o.Rot.Pitch) * math.Pi / 180)
	left, up, forward := p.X.Value, p.Y.Value, p.Z.Value
	flat := forward*cosPitch + up*sinPitch
	return geom.Vec3{
		X: o.Pos.X + left*cosYaw - flat*sinYaw,
		Y: o.Pos.Y + o.Eye + up*cosPitch - forward*sinPitch,
		Z: o.Pos.Z + left*sinYaw + flat*cosYaw,
	}
}

// Block returns the block that contains the position.
func (p Position) Block(o Origin) geom.BlockPos { return BlockAt(p.Resolve(o)) }

func BlockAt(v geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: int32(math.Floor(v.X)), Y: int32(math.Floor(v.Y)), Z: int32(math.Floor(v.Z))}
}

// Rotation is a direction that may be relative to the direction of the source.
type Rotation struct{ Yaw, Pitch Coordinate }

func (r Rotation) Resolve(base geom.Rot) geom.Rot {
	return geom.Rot{Yaw: float32(r.Yaw.from(float64(base.Yaw))), Pitch: float32(r.Pitch.from(float64(base.Pitch)))}
}

type position struct {
	name   string
	axes   int
	center bool // whole numbers mean the middle of a block
	blocks bool
	turned bool // two offsets may go left and forward
}

// turnedPlaces is the protocol since when places with two coordinates may be written with ^.
const turnedPlaces = 779

// Vec3 accepts exact coordinates, Offset the same, but its whole numbers stay as they are. BlockPos accepts the coordinates of a block.
func Vec3() Type     { return position{name: "minecraft:vec3", axes: 3, center: true} }
func Offset() Type   { return position{name: "minecraft:vec3", axes: 3} }
func BlockPos() Type { return position{name: "minecraft:block_pos", axes: 3, blocks: true} }

// Vec2 accepts x and z.
func Vec2(d *registry.Data) Type {
	return position{name: "minecraft:vec2", axes: 2, center: true, turned: d.Version.Protocol >= turnedPlaces}
}

// ColumnPos accepts the x and z of a block.
func ColumnPos(d *registry.Data) Type {
	return position{name: "minecraft:column_pos", axes: 2, blocks: true, turned: d.Version.Protocol >= turnedPlaces}
}

func (p position) Spec() Spec {
	s := Spec{Type: "minecraft:block_pos"}
	if !p.blocks {
		s = Spec{Type: "minecraft:vec3"}
		if p.center {
			s.Flags = 1
		}
	}
	switch {
	case p.axes == 2 && p.blocks:
		s.Type = "minecraft:column_pos"
	case p.axes == 2:
		s.Type = "minecraft:vec2"
	}
	return s
}

func (p position) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	local := r.peek() == '^'
	if local && p.axes == 2 && !p.turned {
		return nil, r.failAt(start, "argument.pos.mixed")
	}
	var c [3]Coordinate
	for i := range p.axes {
		if i > 0 && !r.next(' ') {
			return nil, r.failAt(start, fmt.Sprintf("argument.pos%dd.incomplete", p.axes))
		}
		var failure *Error
		if local {
			c[i], failure = readOffset(r, start)
		} else {
			vertical := p.axes == 3 && i == 1
			c[i], failure = readCoordinate(r, p.blocks, p.center && !vertical)
		}
		if failure != nil {
			return nil, failure
		}
	}
	if p.axes == 2 {
		c[1], c[2] = Coordinate{Relative: true}, c[1]
	}
	return Position{X: c[0], Y: c[1], Z: c[2], Local: local, Flat: p.axes == 2}, nil
}

func readOffset(r *Reader, start int) (Coordinate, *Error) {
	if !r.more() {
		return Coordinate{}, r.fail("argument.pos.missing.double")
	}
	if !r.next('^') {
		return Coordinate{}, r.failAt(start, "argument.pos.mixed")
	}
	return offset(r)
}

func offset(r *Reader) (Coordinate, *Error) {
	c := Coordinate{Relative: true}
	if !r.more() || r.peek() == ' ' {
		return c, nil
	}
	v, failure := readNumber[float64](r)
	c.Value = v
	return c, failure
}

func readCoordinate(r *Reader, whole, center bool) (Coordinate, *Error) {
	switch {
	case r.peek() == '^':
		return Coordinate{}, r.fail("argument.pos.mixed")
	case !r.more() && whole:
		return Coordinate{}, r.fail("argument.pos.missing.int")
	case !r.more():
		return Coordinate{}, r.fail("argument.pos.missing.double")
	case r.peek() == ' ': // two spaces in a row stand for a zero
		return Coordinate{}, nil
	case r.next('~'):
		return offset(r)
	case whole:
		v, failure := readNumber[int32](r)
		return Coordinate{Value: float64(v)}, failure
	}
	start := r.pos
	v, failure := readNumber[float64](r)
	if center && !strings.Contains(r.line[start:r.pos], ".") {
		v += 0.5
	}
	return Coordinate{Value: v}, failure
}

// suggest completes what was typed with offsets of zero.
func (p position) suggest(c *Completion) {
	parts := strings.Fields(c.Input())
	typed := len(parts)
	filler := "~"
	if strings.HasPrefix(c.Input(), "^") {
		filler = "^"
	}
	for len(parts) < p.axes {
		parts = append(parts, filler)
	}
	whole := Reader{line: strings.Join(parts, " ")}
	if _, failure := p.parse(&whole, nil); failure != nil || whole.more() {
		return
	}
	for n := typed + 1; n <= p.axes; n++ {
		c.add(c.start, strings.Join(parts[:n], " "), nil)
	}
}

type rotation struct{}

func Rotations() Type { return rotation{} }

func (rotation) Spec() Spec { return Spec{Type: "minecraft:rotation"} }

func (rotation) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	yaw, failure := readCoordinate(r, false, false)
	if failure != nil {
		return nil, failure
	}
	if !r.next(' ') {
		return nil, r.failAt(start, "argument.rotation.incomplete")
	}
	pitch, failure := readCoordinate(r, false, false)
	if failure != nil {
		return nil, failure
	}
	return Rotation{Yaw: yaw, Pitch: pitch}, nil
}

func (rotation) suggest(*Completion) {}
