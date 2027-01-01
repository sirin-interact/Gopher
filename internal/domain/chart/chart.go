// Package chart holds the maps that players carry: their picture, the land they show and what is marked on them.
package chart

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	Side    = 128 // pixels
	Coarse  = 4   // the largest scale
	Shades  = 4   // of every colour
	mostSet = 256 // banners and frames on one map
)

// Pixels are the colours of a map, row by row. A colour is four times its number in the game plus the shade.
type Pixels [Side * Side]byte

// Map is one map with everything that its file holds.
type Map struct {
	ID                          int32
	Dim                         key.Key
	X, Z                        int32 // the block in the middle
	Scale                       uint8 // a pixel is 1<<Scale blocks wide
	Tracking, Unlimited, Locked bool
	Pixels                      Pixels
	Banners                     []Banner
	Frames                      []Frame

	Quest *Quest // of maps that lead somewhere, nil for all others

	Edition uint64  // grows with everything that its file does not know yet
	Fresh   Changes // of the picture, for those who look at it
	extra   *nbt.Compound
}

// Banner is one that somebody has marked.
type Banner struct {
	At    geom.BlockPos
	Color string // of its cloth
	Name  any    // a text, or nil

	turn  uint8 // of its mark
	filed bool  // comes from a file, which moves the mark by half a block
}

// Frame is an item frame with the map in it.
type Frame struct {
	At     geom.BlockPos
	Turn   int32 // degrees
	Entity int32
}

// Quest is what a map leads to. Looking for it takes a while, so somebody may have the map before it is done.
type Quest struct {
	From        geom.BlockPos
	Destination string // a tag of structures
	Decoration  string
	Radius      int32
	Fresh, Done bool
	Goal        *nbt.Compound // the marks that belong to the item, nil when nothing was found
}

// Reach ends the quest of a map with what was found.
func (m *Map) Reach(x, z, middleX, middleZ int32, pixels []byte) {
	m.X, m.Z = middleX, middleZ
	copy(m.Pixels[:], pixels)
	m.Quest.Done = true
	m.Quest.Goal = nbt.NewCompound().Put("+", nbt.NewCompound().Put("type", m.Quest.Decoration).Put("x", float64(x)).Put("z", float64(z)).Put("rotation", float32(180)))
	m.Edition++
}

// New returns the empty map of the tile of a dimension that has a place in it.
func New(id int32, dim key.Key, x, z float64, scale uint8) *Map {
	m := &Map{ID: id, Dim: dim, Scale: min(scale, Coarse), Tracking: true}
	m.X, m.Z = middle(x, m.Scale), middle(z, m.Scale)
	return m
}

// middle finds the middle of a tile. The tiles of all scales begin at -64.
func middle(v float64, scale uint8) int32 {
	size := float64(int32(Side) << scale)
	return int32(math.Floor((v+Side/2)/size)*size + size/2 - Side/2)
}

// Copy returns a locked copy that never changes any more.
func (m *Map) Copy(id int32) *Map {
	c := &Map{ID: id, Dim: m.Dim, X: m.X, Z: m.Z, Scale: m.Scale, Tracking: m.Tracking, Unlimited: m.Unlimited, Locked: true, Pixels: m.Pixels,
		Banners: slices.Clone(m.Banners), Frames: slices.Clone(m.Frames)}
	return c
}

// Zoomed returns an empty map that shows twice as much in each direction.
func (m *Map) Zoomed(id int32) *Map {
	c := New(id, m.Dim, float64(m.X), float64(m.Z), m.Scale+1)
	c.Tracking, c.Unlimited = m.Tracking, m.Unlimited
	return c
}

// Paint sets one pixel. It returns false when it had the colour already.
func (m *Map) Paint(x, y int, color byte) bool {
	at := &m.Pixels[y*Side+x]
	if *at == color {
		return false
	}
	*at = color
	m.Fresh.Add(x, y)
	m.Edition++
	return true
}

// Touched says that something besides the picture has changed.
func (m *Map) Touched() { m.Edition++ }

// SetBanner marks a banner, or takes the mark away when the same one is there. It returns false when there is no place left.
func (m *Map) SetBanner(b Banner, now uint64) bool {
	b.turn = m.pointed(upright, now)
	if x, y := m.spot(float64(b.At.X)+0.5, float64(b.At.Z)+0.5); !inside(x, y) {
		return false
	}
	at := slices.IndexFunc(m.Banners, func(o Banner) bool { return o.At == b.At })
	switch {
	case at >= 0 && m.Banners[at].Color == b.Color && nbt.Equal(m.Banners[at].Name, b.Name):
		m.Banners = slices.Delete(m.Banners, at, at+1)
	case at >= 0:
		m.Banners[at] = b
	case len(m.Banners)+len(m.Frames) >= mostSet:
		return false
	default:
		m.Banners = append(m.Banners, b)
	}
	m.Edition++
	return true
}

// DropBanners takes away the marks of banners that are gone.
func (m *Map) DropBanners(gone func(Banner) bool) bool {
	had := len(m.Banners)
	m.Banners = slices.DeleteFunc(m.Banners, gone)
	if len(m.Banners) == had {
		return false
	}
	m.Edition++
	return true
}

// Marks reports whether the item frame at a place is on the map.
func (m *Map) Marks(at geom.BlockPos) bool {
	return slices.ContainsFunc(m.Frames, func(o Frame) bool { return o.At == at })
}

// SetFrame marks the item frame that the map is in. It returns false when nothing changes.
func (m *Map) SetFrame(f Frame) bool {
	at := slices.IndexFunc(m.Frames, func(o Frame) bool { return o.At == f.At })
	switch {
	case at >= 0 && m.Frames[at].Turn == f.Turn: // the entity has another number after every start
		m.Frames[at].Entity = f.Entity
		return false
	case at >= 0:
		m.Frames[at] = f
	case len(m.Banners)+len(m.Frames) >= mostSet:
		return false
	default:
		m.Frames = append(m.Frames, f)
	}
	m.Edition++
	return true
}

// DropFrame takes away the mark of an item frame.
func (m *Map) DropFrame(at geom.BlockPos) bool {
	had := len(m.Frames)
	m.Frames = slices.DeleteFunc(m.Frames, func(o Frame) bool { return o.At == at })
	if len(m.Frames) == had {
		return false
	}
	m.Edition++
	return true
}
