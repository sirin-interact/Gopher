package chart

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	edge   = 63  // pixels from the middle up to which a place is on the map
	beyond = 320 // up to which somebody is shown at the edge
	turns  = 16

	upright = 180 // degrees at which marks of banners are drawn
)

const (
	nether     key.Key = "minecraft:the_nether"
	spinsEvery         = 10 // ticks for which pointers in the Nether keep their direction
)

const markTypes key.Key = "minecraft:map_decoration_type"

// Mark is a sign on a map. X and Y are half pixels from the middle.
type Mark struct {
	Type registry.ID
	X, Y int8
	Turn uint8 // sixteenths of a circle
	Name any   // a text, or nil
}

// Signs are the types of marks that a version has.
type Signs struct {
	reg                     *registry.Registry
	player, off, far, frame registry.ID
}

func NewSigns(d *registry.Data) *Signs {
	return &Signs{reg: d.Reg[markTypes], player: d.ID(markTypes, "minecraft:player"), off: d.ID(markTypes, "minecraft:player_off_map"),
		far: d.ID(markTypes, "minecraft:player_off_limits"), frame: d.ID(markTypes, "minecraft:frame")}
}

// ID returns a type by its name, or None.
func (s *Signs) ID(name key.Key) registry.ID { return s.reg.ID(name) }

func (m *Map) spot(x, z float64) (float64, float64) {
	size := float64(int32(1) << m.Scale)
	return (x - float64(m.X)) / size, (z - float64(m.Z)) / size
}

func inside(x, y float64) bool { return math.Abs(x) <= edge && math.Abs(y) <= edge }

func halves(v float64) int8 {
	switch {
	case v <= -edge:
		return math.MinInt8
	case v >= edge:
		return math.MaxInt8
	}
	return int8(v*2 + 0.5)
}

// pointed returns the direction of players and frames. In the Nether that is anywhere, and the same for all of them.
func (m *Map) pointed(yaw float64, now uint64) uint8 {
	if m.Dim != nether {
		return turned(yaw)
	}
	v := (now/spinsEvery + 1) * 0x9E3779B97F4A7C15
	return uint8((v ^ v>>29) * 0xBF58476D1CE4E5B9 >> 60)
}

// turned rounds an angle in degrees.
func turned(yaw float64) uint8 {
	half := 360.0 / turns / 2
	if yaw < 0 {
		half = -half
	}
	return uint8(int((yaw+half)*turns/360) & (turns - 1))
}

// Place returns a mark at a place of the world. It reports false when the place is not on the map, except on one that shows everything.
func (m *Map) Place(kind registry.ID, x, z, yaw float64, name any) (Mark, bool) {
	px, py := m.spot(x, z)
	if kind == registry.None || !inside(px, py) && !m.Unlimited {
		return Mark{}, false
	}
	return Mark{Type: kind, X: halves(px), Y: halves(py), Turn: turned(yaw), Name: name}, true
}

// Walker returns the mark of somebody who carries the map. Whoever is not too far away stands at its edge.
func (m *Map) Walker(s *Signs, at geom.Vec3, yaw float32, now uint64) (Mark, bool) {
	x, y := m.spot(at.X, at.Z)
	kind := s.player
	switch {
	case inside(x, y):
	case math.Abs(x) < beyond && math.Abs(y) < beyond:
		kind = s.off
	case m.Unlimited:
		kind = s.far
	default:
		return Mark{}, false
	}
	return Mark{Type: kind, X: halves(x), Y: halves(y), Turn: m.pointed(float64(yaw), now)}, kind != registry.None
}

// Fixed appends the marks of banners and frames.
func (m *Map) Fixed(s *Signs, dst []Mark, now uint64) []Mark {
	for _, b := range m.Banners {
		half := 0.5
		if b.filed {
			half = 0
		}
		if x, ok := m.Place(s.ID(key.Key("minecraft:banner_"+b.Color)), float64(b.At.X)+half, float64(b.At.Z)+half, upright, b.Name); ok {
			x.Turn = b.turn
			dst = append(dst, x)
		}
	}
	if !m.Tracking {
		return dst
	}
	for _, f := range m.Frames {
		if x, ok := m.Place(s.frame, float64(f.At.X), float64(f.At.Z), float64(f.Turn), nil); ok {
			x.Turn = m.pointed(float64(f.Turn), now)
			dst = append(dst, x)
		}
	}
	return dst
}
