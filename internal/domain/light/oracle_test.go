package light

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// oracle computes light by repeating the definition until nothing changes, without anything the engine uses.
type oracle struct {
	data   *registry.Data
	w      *world.World
	closed map[[3]int]bool
}

func newOracle(d *registry.Data, w *world.World) *oracle {
	return &oracle{data: d, w: w, closed: map[[3]int]bool{}}
}

// covers reports whether the point u,v of face f lies in the shape of s.
func (o *oracle) covers(s registry.State, f geom.Face, u, v float64) bool {
	info := &o.data.States[s]
	if info.Flags&registry.ShapesLight == 0 || info.Flags&registry.Occludes == 0 {
		return false
	}
	for _, b := range o.data.Shapes[info.Occlusion] {
		lo, hi := [3]float64{b.Min.X, b.Min.Y, b.Min.Z}, [3]float64{b.Max.X, b.Max.Y, b.Max.Z}
		var p [3]float64
		switch f {
		case geom.Down:
			p = [3]float64{u, 0, v}
		case geom.Up:
			p = [3]float64{u, 1, v}
		case geom.North:
			p = [3]float64{u, v, 0}
		case geom.South:
			p = [3]float64{u, v, 1}
		case geom.West:
			p = [3]float64{0, u, v}
		case geom.East:
			p = [3]float64{1, u, v}
		}
		if p[0] >= lo[0] && p[0] <= hi[0] && p[1] >= lo[1] && p[1] <= hi[1] && p[2] >= lo[2] && p[2] <= hi[2] {
			return true
		}
	}
	return false
}

func (o *oracle) blocked(a, b registry.State, f geom.Face) bool {
	if (o.data.States[a].Flags|o.data.States[b].Flags)&registry.ShapesLight == 0 {
		return false
	}
	key := [3]int{int(a), int(b), int(f)}
	if v, ok := o.closed[key]; ok {
		return v
	}
	all := true
	for u := 1.0 / 32; u < 1 && all; u += 1.0 / 16 {
		for v := 1.0 / 32; v < 1 && all; v += 1.0 / 16 {
			all = o.covers(a, f, u, v) || o.covers(b, f^1, u, v)
		}
	}
	o.closed[key] = all
	return all
}

type grid struct {
	o          *oracle
	x0, z0, y0 int32
	w, d, h    int32
	loaded     []bool
	state      []registry.State
	level      []uint8
}

// solve returns the light of every loaded column of w.
func (o *oracle) solve(kind world.Light) *grid {
	g := &grid{o: o, x0: 1 << 30, z0: 1 << 30, y0: o.w.Dim.MinY - 16, h: o.w.Dim.Height() + 32}
	x1, z1 := int32(-1<<30), int32(-1<<30)
	for c := range o.w.All() {
		g.x0, g.z0 = min(g.x0, c.Pos.X<<4), min(g.z0, c.Pos.Z<<4)
		x1, z1 = max(x1, c.Pos.X<<4+16), max(z1, c.Pos.Z<<4+16)
	}
	g.w, g.d = x1-g.x0, z1-g.z0
	n := g.w * g.d * g.h
	g.loaded, g.state, g.level = make([]bool, n), make([]registry.State, n), make([]uint8, n)
	source := make([]uint8, n)
	var work []int32
	for c := range o.w.All() {
		for x := range int32(16) {
			for z := range int32(16) {
				open, above := kind == world.Sky, registry.State(0)
				for y := g.h - 1; y >= 0; y-- {
					i := g.at(c.Pos.X<<4+x-g.x0, y, c.Pos.Z<<4+z-g.z0)
					s := c.Get(x, y+g.y0, z)
					g.loaded[i], g.state[i] = true, s
					if kind == world.Glow {
						source[i] = o.data.States[s].Light
					} else {
						open = open && o.data.States[s].Dampening == 0 && !o.blocked(above, s, geom.Down)
						if open {
							source[i] = 15
						}
						above = s
					}
					if source[i] > 0 {
						g.level[i] = source[i]
						work = append(work, i)
					}
				}
			}
		}
	}
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		x, y, z := i%g.w, i/(g.w*g.d), i/g.w%g.d
		for f, d := range [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
			nx, ny, nz := x+d[0], y+d[1], z+d[2]
			if nx < 0 || ny < 0 || nz < 0 || nx >= g.w || ny >= g.h || nz >= g.d {
				continue
			}
			n := g.at(nx, ny, nz)
			loss := max(o.data.States[g.state[n]].Dampening, 1)
			if !g.loaded[n] || g.level[i] <= loss || g.level[i]-loss <= g.level[n] || o.blocked(g.state[i], g.state[n], geom.Face(f)) {
				continue
			}
			g.level[n] = g.level[i] - loss
			work = append(work, n)
		}
	}
	return g
}

func (g *grid) at(x, y, z int32) int32 { return (y*g.d+z)*g.w + x }

// check compares every loaded column with the oracle.
func (o *oracle) check(t *testing.T, what string) {
	t.Helper()
	for _, kind := range []world.Light{world.Glow, world.Sky} {
		if kind == world.Sky && !o.w.Dim.SkyLight {
			continue
		}
		g := o.solve(kind)
		bad := 0
		for c := range o.w.All() {
			for y := range g.h {
				for n := range int32(256) {
					x, z := n&15, n>>4
					want := g.level[g.at(c.Pos.X<<4+x-g.x0, y, c.Pos.Z<<4+z-g.z0)]
					if got := c.LightAt(kind, x, y+g.y0, z); got != want {
						if bad++; bad < 6 {
							t.Errorf("%s: light %d at %d,%d,%d (state %d) is %d, want %d", what, kind, c.Pos.X<<4+x, y+g.y0, c.Pos.Z<<4+z, c.Get(x, y+g.y0, z), got, want)
						}
					}
				}
			}
		}
		if bad > 0 {
			t.Fatalf("%s: %d levels of kind %d are wrong", what, bad, kind)
		}
	}
}
