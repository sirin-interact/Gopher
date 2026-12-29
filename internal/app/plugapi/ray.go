package plugapi

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const longestRay = 1024.0 // blocks

// Places of the FluidCollisionMode enum of the Bukkit API.
const (
	fluidNever uint8 = iota
	fluidSources
	fluidAlways
)

// ray is a straight way from a point. Along it, t counts blocks.
type ray struct {
	from, dir [3]float64
	best      float64 // t of the closest hit so far
	hit       Hit
	found     bool
}

func axes(v geom.Vec3) [3]float64 { return [3]float64{v.X, v.Y, v.Z} }

// WorldRayTrace returns the first thing in the way: a block, a fluid or an entity that is not around the start. With passable
// it goes through blocks that one can walk through. Random offsets of plants are left out. The ray ends at chunks that are not
// loaded.
func (o ops) WorldRayTrace(from Loc, dir geom.Vec3, dist float64, fluid uint8, passable, ents bool) (*Hit, error) {
	l, start, _, err := o.api.place(from)
	if err != nil {
		return nil, err
	}
	n := math.Sqrt(dir.X*dir.X + dir.Y*dir.Y + dir.Z*dir.Z)
	if !(n > 0) || math.IsInf(n, 0) || !(dist >= 0) || fluid > fluidAlways {
		return nil, ErrArgument
	}
	r := ray{from: axes(start), dir: [3]float64{dir.X / n, dir.Y / n, dir.Z / n}, best: min(dist, longestRay)}
	o.api.throughBlocks(&r, l, fluid, passable)
	if ents {
		r.throughEntities(l)
	}
	if !r.found {
		return nil, nil
	}
	return &r.hit, nil
}

func (r *ray) at(t float64) geom.Vec3 {
	return geom.Vec3{X: r.from[0] + t*r.dir[0], Y: r.from[1] + t*r.dir[1], Z: r.from[2] + t*r.dir[2]}
}

// throughBlocks visits the blocks along the ray one after the other until something is hit.
func (a *API) throughBlocks(r *ray, l *tick.Level, fluid uint8, passable bool) {
	var cell, step [3]int32
	var next, each [3]float64 // t of the next side, and between two sides
	for i := range cell {
		cell[i] = floored(r.from[i])
		switch {
		case r.dir[i] > 0:
			step[i], each[i] = 1, 1/r.dir[i]
			next[i] = (float64(cell[i]) + 1 - r.from[i]) * each[i]
		case r.dir[i] < 0:
			step[i], each[i] = -1, -1/r.dir[i]
			next[i] = (r.from[i] - float64(cell[i])) * each[i]
		default:
			next[i] = math.Inf(1)
		}
	}
	if r.within(a, l, geom.BlockPos{X: cell[0], Y: cell[1], Z: cell[2]}, passable) {
		return
	}
	for t := 0.0; t <= r.best; {
		p := geom.BlockPos{X: cell[0], Y: cell[1], Z: cell[2]}
		s, ok := l.Blocks.Get(p)
		if !ok {
			return
		}
		if info := &a.data.States[s]; info.Flags&registry.Air == 0 && a.hitsBlock(r, info, p, fluid, passable) {
			return
		}
		i := 0
		for k := 1; k < 3; k++ {
			if next[k] < next[i] {
				i = k
			}
		}
		t = next[i]
		cell[i] += step[i]
		next[i] += each[i]
	}
}

// within hits the block that the ray begins in. Like in the game the place is a bit ahead, on the side that it came from.
func (r *ray) within(a *API, l *tick.Level, p geom.BlockPos, passable bool) bool {
	const ahead = 0.001 // of the ray
	s, _ := l.Blocks.Get(p)
	shape := a.data.Shapes[a.data.States[s].Outline]
	if passable {
		shape = a.data.Shapes[a.data.States[s].Collision]
	}
	at := r.at(r.best * ahead)
	for _, b := range shape {
		if b = moved(b, p); at.X >= b.Min.X && at.X < b.Max.X && at.Y >= b.Min.Y && at.Y < b.Max.Y && at.Z >= b.Min.Z && at.Z < b.Max.Z {
			side := 0
			for i := range r.dir {
				if math.Abs(r.dir[i]) > math.Abs(r.dir[side]) {
					side = i
				}
			}
			r.best, r.found, r.hit = r.best*ahead, true, Hit{P: p, ID: nobody, At: at, Face: facing(side, r.dir[side] < 0)}
			return true
		}
	}
	return false
}

func (a *API) hitsBlock(r *ray, info *registry.StateInfo, p geom.BlockPos, fluid uint8, passable bool) bool {
	shape := a.data.Shapes[info.Outline]
	if passable {
		shape = a.data.Shapes[info.Collision]
	}
	hit := false
	for _, b := range shape {
		hit = r.hits(moved(b, p), Hit{P: p, ID: nobody}) || hit
	}
	if f := &a.data.Fluids[info.Fluid]; f.Amount > 0 && (fluid == fluidAlways || fluid == fluidSources && f.Source) {
		hit = r.hits(moved(geom.AABB{Max: geom.Vec3{X: 1, Y: float64(f.Height), Z: 1}}, p), Hit{P: p, ID: nobody}) || hit
	}
	return hit
}

func moved(b geom.AABB, p geom.BlockPos) geom.AABB {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	return geom.AABB{Min: geom.Vec3{X: b.Min.X + x, Y: b.Min.Y + y, Z: b.Min.Z + z}, Max: geom.Vec3{X: b.Max.X + x, Y: b.Max.Y + y, Z: b.Max.Z + z}}
}

func (r *ray) throughEntities(l *tick.Level) {
	a, b := r.from, axes(r.at(r.best))
	box := geom.AABB{
		Min: geom.Vec3{X: min(a[0], b[0]), Y: min(a[1], b[1]), Z: min(a[2], b[2])},
		Max: geom.Vec3{X: max(a[0], b[0]), Y: max(a[1], b[1]), Z: max(a[2], b[2])},
	}
	const thin = 1e-6 // so that a ray along an axis has a volume
	var closest *entity.Entity
	l.Ents.InBox(entity.Grow(box, thin, thin, thin), func(e *entity.Entity) bool {
		if r.hits(e.Body.Box(), Hit{P: noBlock}) {
			closest = e
		}
		return true
	})
	if closest != nil {
		r.hit.ID = idOf(closest)
	}
}

// hits remembers what is hit when the ray enters a box before everything else. A box around the start does not count.
func (r *ray) hits(b geom.AABB, what Hit) bool {
	enter, leave, side := math.Inf(-1), math.Inf(1), 0
	low, high := axes(b.Min), axes(b.Max)
	for i := range low {
		if r.dir[i] == 0 {
			if r.from[i] <= low[i] || r.from[i] >= high[i] {
				return false
			}
			continue
		}
		in, out := (low[i]-r.from[i])/r.dir[i], (high[i]-r.from[i])/r.dir[i]
		if in > out {
			in, out = out, in
		}
		if in > enter {
			enter, side = in, i
		}
		leave = min(leave, out)
	}
	if enter < 0 || enter > leave || enter > r.best || r.found && enter == r.best {
		return false
	}
	r.best, r.found, r.hit = enter, true, what
	r.hit.At, r.hit.Face = r.at(enter), facing(side, r.dir[side] < 0)
	return true
}

// facing returns the side of a box that a ray along an axis meets.
func facing(axis int, backwards bool) uint8 {
	low := [...]geom.Face{geom.West, geom.Down, geom.North}[axis]
	if backwards {
		low = [...]geom.Face{geom.East, geom.Up, geom.South}[axis]
	}
	return uint8(low)
}
