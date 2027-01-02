package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Inside tells the blocks an entity is in about it. The entity package calls it after a move.
func (b *Blocks) Inside(l *tick.Level, e *entity.Entity) {
	lvl, at := b.of(l), e.Body.Pos
	there := func() bool { return lvl.has(e) && e.Body.Pos == at }
	from, to := block.Reached(e.Body.Box())
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				p := pos{X: x, Y: y, Z: z}
				s := lvl.get(p)
				if k := lvl.kind(s); k.inside != nil && there() {
					if b.hot&Insides != 0 && (!b.env.Listener.Crossing(e, lvl.place(p, s)) || !there() || lvl.get(p) != s) {
						continue
					}
					was := b.deed
					b.deed = deed{by: e, at: p}
					k.inside(lvl, p, s, e)
					b.deed = was
				}
			}
		}
	}
}

// Through tells the strings on a straight way that an entity has gone along it within one tick, so that it may be somewhere else now.
func (b *Blocks) Through(l *tick.Level, e *entity.Entity, from, to geom.Vec3) {
	lvl, at := b.of(l), e.Body.Pos
	for p := range block.Along(e.Body.Size.At(from), geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}) {
		if !lvl.has(e) || e.Body.Pos != at {
			return
		}
		was := b.deed
		b.deed = deed{by: e, at: p}
		lvl.pluck(p, e, from, to)
		b.deed = was
	}
}

// Stirs reports whether Inside tells any block of an entity with a box. Several goroutines may ask at once.
func (b *Blocks) Stirs(l *tick.Level, box geom.AABB) bool {
	lvl := b.of(l)
	from, to := block.Reached(box)
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				if s, _ := lvl.world.Get(pos{X: x, Y: y, Z: z}); lvl.kind(s).inside != nil {
					return true
				}
			}
		}
	}
	return false
}

// Feels reports whether Step tells the block at a place of an entity. Several goroutines may ask at once.
func (b *Blocks) Feels(l *tick.Level, at geom.BlockPos) bool {
	lvl := b.of(l)
	s, _ := lvl.world.Get(at)
	return lvl.kind(s).stepOn != nil
}

// How much of its way a body gets on in a cobweb and in powder snow.
var (
	webGrip  = geom.Vec3{X: 0.25, Y: float64(float32(0.05)), Z: 0.25}
	snowGrip = geom.Vec3{X: float64(float32(0.9)), Y: 1.5, Z: float64(float32(0.9))}
)

// feel lets the blocks around a falling block or lit TNT do to it what they do. It returns what holds it.
func (l *level) feel(e being) (grip geom.Vec3) {
	const skin = 1e-5
	at, box, gated := e.Body.Pos, e.Body.Box(), false
	from, to := block.At(box.Min), block.At(geom.Vec3{X: box.Max.X - skin, Y: box.Max.Y - skin, Z: box.Max.Z - skin})
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				p := pos{X: x, Y: y, Z: z}
				s := l.get(p)
				switch k := l.kind(s); {
				case s == block.Air:
				case k.is(portal):
					if !gated {
						gated = true
						k.inside(l, p, s, e)
					}
				case k.is(bubbles):
					l.buoy(e, p, s)
				case k.is(powderSnow):
					grip = snowGrip
				case l.b.table.In(s, l.b.webs):
					grip = webGrip
				case k.inside != nil:
					k.inside(l, p, s, e)
				}
				if e.Removed != entity.Alive || e.Body.Pos != at {
					return grip
				}
			}
		}
	}
	return grip
}

// buoy moves a body up or down in a bubble column, faster at its upper end.
func (l *level) buoy(e being, p pos, s state) {
	v, top := e.Body.Vel, l.air(block.Next(p, geom.Up))
	switch down := l.b.table.Is(s, block.Drag); {
	case down && top:
		v.Y = max(-0.9, v.Y-0.03)
	case down:
		v.Y = max(-0.3, v.Y-0.03)
	case top:
		v.Y = min(1.8, v.Y+0.1)
	default:
		v.Y = min(0.7, v.Y+0.06)
	}
	l.setSpeed(e, v)
}

// Reacts tells whether a block wants to hear of what is inside of it, stands on it, or falls on it.
func (b *Blocks) Reacts(id registry.ID) (inside, under, hit bool) {
	k := &b.kinds[id]
	return k.inside != nil, k.stepOn != nil, k.landed != nil
}

// Step tells the block below an entity that it walks on it.
func (b *Blocks) Step(l *tick.Level, at geom.BlockPos, e *entity.Entity) {
	lvl := b.of(l)
	s := lvl.get(at)
	if k := lvl.kind(s); k.stepOn != nil {
		k.stepOn(lvl, at, s, e)
	}
}

// Land tells a block that an entity fell on it from a height.
func (b *Blocks) Land(l *tick.Level, at geom.BlockPos, e *entity.Entity, fallen float64) {
	lvl := b.of(l)
	s := lvl.get(at)
	if k := lvl.kind(s); k.landed != nil {
		k.landed(lvl, at, s, e, fallen)
	}
}

// Strike tells a block that a projectile hit it.
func (b *Blocks) Strike(l *tick.Level, at geom.BlockPos, side geom.Face, where geom.Vec3, by *entity.Entity) {
	lvl := b.of(l)
	s := lvl.get(at)
	lvl.noise(noise.Land, where, by, s)
	if k := lvl.kind(s); k.struck != nil {
		defer b.acting(by, at)()
		k.struck(lvl, at, s, by, side, where)
	}
}

// Form lets a being turn a block into another one. sculk hears the event with a name, which may be empty.
func (b *Blocks) Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, event key.Key) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	if !b.env.Listener.Forming(lvl.place(at, s), to, by) || lvl.get(at) != s {
		return false
	}
	defer b.acting(by, at)()
	if !lvl.set(at, to, notify) {
		return false
	}
	if what, ok := noise.Named(event); ok {
		lvl.noiseAt(what, at, by, to)
	}
	return true
}

// Douse puts out the fire, candle or campfire at a place.
func (b *Blocks) Douse(l *tick.Level, at geom.BlockPos, by *entity.Entity) {
	lvl := b.of(l)
	s := lvl.get(at)
	burns := b.data.Tagged("minecraft:block", "minecraft:fire", b.table.Block(s))
	if !burns && (!lvl.kind(s).is(burnable) || !b.table.Is(s, block.Lit)) {
		return
	}
	next := block.Air
	if !burns {
		next = b.table.Put(s, block.Lit, false)
	}
	if !b.env.Listener.Touching(by, lvl.place(at, s), next) || lvl.get(at) != s {
		return
	}
	defer b.acting(by, at)()
	if burns {
		lvl.destroy(at, false)
		return
	}
	lvl.set(at, lvl.doused(at, s), notify)
}

// Kindle lets a fireball or an end crystal light a fire at a place that is empty.
func (b *Blocks) Kindle(l *tick.Level, at geom.BlockPos, by *entity.Entity) {
	why := ByFireball
	if b.data.Entities[by.Type].Class == "EndCrystal" {
		why = ByCrystal
	}
	b.of(l).ignite(at, why, by)
}

var plateArea = geom.AABB{Min: geom.Vec3{X: 0.0625, Z: 0.0625}, Max: geom.Vec3{X: 0.9375, Y: 0.25, Z: 0.9375}}

// loadOn counts what presses a plate or a string in an area of its block. Not everything is heavy enough for every plate. When listeners are asked,
// whoever they refuse does not count. Unless all count, the first one is enough, and nobody asks about the others.
func (l *level) loadOn(p pos, s state, area geom.AABB, everything, all, asks bool) int {
	n := 0
	var on []being
	l.within(block.Placed(area, p), func(e being) bool {
		if who := l.b.env.Beings.Describe(e); who.Weighs && (everything || who.Living) {
			on = append(on, e)
		}
		return true
	})
	for _, e := range on {
		if asks && !(l.has(e) && l.mayTread(p, s, e)) {
			continue
		}
		if n++; !all {
			break
		}
	}
	return n
}

// footing is somebody on a plate, a string or a leaf.
type footing struct {
	who entity.ID
	at  pos
}

// mayTread asks whether somebody may press a block, but about nobody again in the tick in which a listener has refused.
func (l *level) mayTread(p pos, s state, e being) bool {
	if l.refused(p, e) {
		return false
	}
	if l.b.env.Listener.Triggering(e, l.place(p, s)) {
		return true
	}
	if l.b.spurned == nil {
		l.b.spurned = map[footing]struct{}{}
	}
	l.b.spurned[footing{e.ID, p}] = struct{}{}
	return false
}

func (l *level) refused(p pos, e being) bool {
	_, no := l.b.spurned[footing{e.ID, p}]
	return no
}

// EndTick lets listeners be asked again about those whom they have refused in this tick.
func (b *Blocks) EndTick() { clear(b.spurned) }

func (l *level) arrowIn(p pos, s state) bool {
	hit := false
	for _, b := range l.b.table.Outline(s, p) {
		l.Ents.InBox(block.Placed(b, p), func(e being) bool {
			hit = l.isArrow(e)
			return !hit
		})
	}
	return hit
}

func (l *level) isArrow(e being) bool { return e != nil && l.b.arrows[e.Type] }

// onRail is where a minecart presses a rail at the origin.
var onRail = geom.AABB{Min: geom.Vec3{X: 0.2, Z: 0.2}, Max: geom.Vec3{X: 0.8, Y: 0.8, Z: 0.8}}

func (l *level) cartsOn(p pos) bool {
	found := false
	l.within(block.Placed(onRail, p), func(e being) bool {
		found = l.b.carts[e.Type]
		return !found
	})
	return found
}
