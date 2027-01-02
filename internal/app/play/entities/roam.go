package entities

import (
	"cmp"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// medium is what a being can move through in all directions.
type medium uint8

const (
	afoot  medium = iota
	swims         // only in water, helpless on land
	wades         // in water, and it walks on land
	flies         // in the air
	passes        // through everything
)

const (
	glideKeeps  = 0.8 // share of its speed that a free mover keeps in a tick
	glideTop    = 0.5 // blocks per tick, nobody steers faster than that
	surfaceSlip = 0.2 // below the surface, where fish stop to rise
	fewVisits   = 400 // places that a search in three dimensions looks at, at least
	mostVisits  = 800
	bulky       = 1.5 // blocks, wider ones steer without looking for a way
)

// free reports whether a being moves in all directions where it is.
func (t *thought) free() bool {
	switch t.m.kind.roams {
	case swims, wades:
		return t.m.fluids.Water > 0
	case flies, passes:
		return true
	}
	return false
}

// strict reports whether a being keeps to the places of its way now, and swims in its moves hook.
func (t *thought) strict() bool {
	return t.m.kind.strict && t.free() && (!t.m.kind.tamely || t.preyInWater())
}

// preyInWater reports whether the victim of a being is in water.
func (t *thought) preyInWater() bool {
	o := t.prey()
	return o != nil && t.w.soaked(o)
}

// glides reports whether a being gets to a place without its feet. Those that wade walk ashore.
func (t *thought) glides(to geom.Vec3) bool {
	if !t.free() {
		return false
	}
	return t.m.kind.roams != wades || t.w.paths.Kind(blockAt(to)) == path.Water
}

// glide is walk for those that move freely.
func (t *thought) glide(to geom.Vec3, pace float64, reach int32) bool {
	m, b, k := &t.m.mind, t.b, t.m.kind
	inset := t.inset() - 0.5
	goal := blockAt(geom.Vec3{X: to.X - inset, Y: to.Y, Z: to.Z - inset})
	m.way, m.at, m.pace, m.heels = m.way[:0], 0, pace, false
	m.origin, m.from, m.slow, m.goal, m.toll, t.looked = b.Pos, blockAt(b.Pos), 0, to, 0, true
	if !k.strict && (b.Size.Width > bulky || k.roams == passes || t.straight(to)) {
		if k.wings == nil || b.Size.Width > bulky {
			m.way = append(m.way, goal)
			return true
		} else if !k.wings.wary && t.line(goal) {
			return true
		}
		m.way = m.way[:0]
	}
	who, f, limit := t.walker(), t.w.paths, t.sight()
	who.Free, who.Slants, who.Dives, who.Surfaces = true, k.wings != nil, k.slack, k.airy
	who.Brushes = k.wings != nil && k.wings.wary
	if k.roams != flies {
		who.Costs = &path.Wet
	}
	above := 0.1
	if k.strict {
		above = 0.5
	}
	from := blockAt(geom.Vec3{X: b.Pos.X - inset, Y: b.Pos.Y + above, Z: b.Pos.Z - inset})
	if k.wings != nil {
		if f.Kind(from) == path.Water {
			from = f.Surface(from)
			from.Y++ // it cannot fly on before it is out of the water
		}
		m.way = append(m.way, from)
	}
	before := f.Looked
	var found bool
	m.way, found = f.Find(m.way, who, from, goal, reach, float32(limit), min(max(int(limit*visitsPerBlock), fewVisits), mostVisits))
	m.toll = int32(f.Looked - before)
	t.w.toll = m.toll
	return found
}

// straight reports whether nothing is between a being and a place.
func (t *thought) straight(to geom.Vec3) bool {
	from, tall := t.b.Pos, float64(t.b.Size.Height)
	from.Y += 0.1
	to.Y += 0.1
	if !t.w.space.Clear(from, to) {
		return false
	}
	from.Y += tall - 0.2
	to.Y += tall - 0.2
	return t.w.space.Clear(from, to)
}

// openSpot is place for those that move freely.
func (t *thought) openSpot(side, up int32, away *geom.Vec3) (best geom.Vec3, found bool) {
	if t.m.kind.strict {
		return t.seaSpot(side, up, away)
	}
	m, f, here := &t.m.mind, t.w.paths, blockAt(t.b.Pos)
	wants := path.Open
	if t.m.kind.roams == swims || t.m.kind.roams == wades {
		wants = path.Water
	}
	fence := t.fence(side)
	for range placeTries {
		d := geom.BlockPos{X: m.dice.spread(side), Y: m.dice.spread(up), Z: m.dice.spread(side)}
		if away != nil && float64(d.X)*(t.b.Pos.X-away.X)+float64(d.Z)*(t.b.Pos.Z-away.Z) < 0 {
			d.X, d.Z = -d.X, -d.Z
		}
		p := fence.pulls(t, geom.BlockPos{X: here.X + d.X, Y: here.Y + d.Y, Z: here.Z + d.Z})
		switch kind := f.Kind(p); {
		case t.heldFrom(p), fence.shuts(p, false), kind != wants && (wants != path.Open || kind != path.Walkable):
			continue
		case t.straight(middle(p)):
			return middle(p), true
		}
		best, found = middle(p), true
	}
	return best, found
}

// headway returns the blocks per tick that a being is expected to get on with. Legs push with their speed, and by it.
func (t *thought) headway() float64 {
	pace := t.m.mind.pace * t.m.power(&t.w.s.known).speed
	if w := t.m.kind.wings; w != nil {
		pace = t.m.mind.pace * t.m.power(&t.w.s.known).airspeed
		return pace * cmp.Or(w.push, pace) / (1 - float64(legDrag))
	}
	if t.free() {
		return pace * t.m.kind.cruise
	}
	pace = t.hurries(pace)
	legs := float32(pace) // some get on just as fast as that
	return float64(legs * min(legs, 1))
}

// hurries returns what is left of a speed where a being is.
func (t *thought) hurries(speed float64) float64 {
	if f := t.m.kind.legs; f != nil && !t.free() {
		return f(t, speed)
	}
	return speed
}

// float is stride for those that move freely.
func (t *thought) float(g gait) bool {
	m, b, k := t.m, t.b, t.m.kind
	m.Fallen, m.mind.want.hopping = 0, false
	keeps := glideKeeps
	if k.roams >= flies && m.fluids.Water <= 0 && m.fluids.Lava <= 0 {
		keeps = t.e.Keeps(keeps)
	}
	b.Vel = overlay(b.Vel, keeps, keeps, keeps)
	if k.drifts && k.moves == nil || k.roams == flies { // live has pushed the others
		m.fluids.Push(&b.Vel, t.w.room.fastLava, false)
	}
	to := m.mind.want.to
	d := geom.Vec3{X: to.X - b.Pos.X, Y: to.Y - b.Pos.Y, Z: to.Z - b.Pos.Z}
	n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	switch {
	case g.pace > 0 && n > boxMargin:
		push := min(float64(g.pace)*k.cruise, n, glideTop) * (1 - glideKeeps) / n
		b.Vel = plus(b.Vel, geom.Vec3{X: d.X * push, Y: d.Y * push, Z: d.Z * push})
	case k.flutters:
		b.Vel.Y -= m.power(&t.w.s.known).gravity
	}
	if k.roams == passes {
		at := plus(b.Pos, b.Vel)
		if _, ok := t.w.room.Blocks.Get(blockAt(at)); !ok {
			return false
		}
		b.Pos, b.OnGround = at, false
		return true
	}
	if k.roams != flies {
		b.Vel.Y = min(b.Vel.Y, m.fluids.Water-surfaceSlip)
	}
	height := b.Pos.Y
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &m.Living), Drag: float32(airDrag), Step: float32(m.power(&t.w.s.known).step), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	if k.roams == wades {
		t.hopOut(height, true)
	}
	return true
}

// dries lets those that live in the water lose their air on land. It is an airs hook.
func dries(t *thought) bool { return t.gaspsAshore(drowning) }

func (t *thought) gaspsAshore(harm key.Key) bool {
	m := t.m
	if m.fluids.Water > 0 {
		m.Air = m.MostAir()
		return true
	}
	if m.Air--; m.Air <= drownsAt {
		m.Air = 0
		t.hurt(harm, drownDamage)
	}
	return true
}

// restsLungs gives air back to those that only lose it with a will of their own, wherever they are.
func (t *thought) restsLungs(most int32) bool {
	t.m.Air = min(t.m.Air+breath, most)
	return true
}

const driedOut key.Key = "minecraft:dry_out"
