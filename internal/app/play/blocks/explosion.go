package blocks

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Explosion says how something explodes.
type Explosion struct {
	At     geom.Vec3
	Power  float32
	Fire   bool
	Spares bool // blocks stay whole
	Decay  bool // some of the drops are lost
	Source *entity.Entity
	By     *entity.Entity // who is to blame
	Block  registry.State // the block that exploded, air without one
	Gust   float32        // it only pushes, with this force, 0 for a real explosion
}

// Explode lets something explode. It reports false when a listener forbade it.
func (b *Blocks) Explode(l *tick.Level, x Explosion) bool {
	return b.of(l).explode(&explosion{
		at: x.At, power: x.Power, fire: x.Fire, spares: x.Spares, decay: x.Decay, source: x.Source, by: x.By, block: x.Block, gust: x.Gust,
	})
}

type explosion struct {
	at         geom.Vec3
	power      float32
	fire       bool
	spares     bool
	decay      bool
	source, by being
	block      state
	gust       float32
	broken     []pos
	seen       []uint64 // places the rays reached, one bit each
	corner     pos
	side       int32 // of the cube of places in seen
	yield      float32
}

const (
	raySide   = 16 // rays start on the surface of a cube with this many points at each edge
	rayStep   = 0.3
	rayLoss   = 0.225
	strongest = 100
)

func (l *level) explode(x *explosion) bool {
	if !(x.power > 0) {
		return false
	}
	x.power = min(x.power, strongest)
	if x.by == nil && x.source != nil && l.b.env.Beings.Describe(x.source).Living {
		x.by = x.source
	}
	x.yield = 1
	if x.decay {
		x.yield = min(1/x.power, 1)
	}
	if !x.spares {
		l.findBroken(x)
	}
	// A listener protects blocks, not beings. Those are hurt before it is asked.
	pushed := l.hurtNear(x)
	if x.gust > 0 {
		l.showBlast(x, pushed)
		return true
	}
	blast := &Blast{Level: l.Level, At: x.at, Source: x.source, Block: x.block, Blocks: x.broken, Yield: x.yield, Spares: x.spares, Decays: x.decay}
	if !l.b.env.Listener.Exploding(blast) {
		return false
	}
	x.broken, x.yield = blast.Blocks, blast.Yield
	l.breakBlown(x)
	if x.fire {
		for _, p := range x.broken {
			if l.oneIn(3) && l.air(p) && l.b.table.Any(l.get(block.Next(p, geom.Down)), registry.SolidRender) {
				l.set(p, l.fireAt(p), notify)
			}
		}
	}
	l.showBlast(x, pushed)
	return true
}

// findBroken sends rays in all directions. Each block takes away some of their force.
func (l *level) findBroken(x *explosion) {
	r := l.b.rand
	const last = raySide - 1
	reach := int32(x.power*1.3/rayLoss*rayStep) + 2
	x.corner, x.side = block.Add(block.At(x.at), -reach, -reach, -reach), 2*reach+1
	words := int(x.side*x.side*x.side+63) / 64
	if cap(l.b.reached) < words {
		l.b.reached = make([]uint64, words)
	}
	x.seen = l.b.reached[:words]
	clear(x.seen)
	for i := range raySide {
		for j := range raySide {
			for k := range raySide {
				if i != 0 && i != last && j != 0 && j != last && k != 0 && k != last {
					continue
				}
				dx, dy, dz := float64(i)/last*2-1, float64(j)/last*2-1, float64(k)/last*2-1
				n := math.Sqrt(dx*dx + dy*dy + dz*dz)
				step := geom.Vec3{X: dx / n * rayStep, Y: dy / n * rayStep, Z: dz / n * rayStep}
				at := x.at
				for force := x.power * (0.7 + r.Float32()*0.6); force > 0; force -= rayLoss {
					p := block.At(at)
					s, ok := l.world.Get(p)
					if !ok || !l.inside(p) {
						break
					}
					if !l.b.table.Any(s, registry.Air) {
						force -= (l.toughness(s) + 0.3) * 0.3
					}
					if force > 0 && !l.b.table.Any(s, registry.Air) && x.reach(p) {
						x.broken = append(x.broken, p)
					}
					at = geom.Vec3{X: at.X + step.X, Y: at.Y + step.Y, Z: at.Z + step.Z}
				}
			}
		}
	}
}

// reach marks a place and reports whether it is new.
func (x *explosion) reach(p pos) bool {
	i := uint32((p.X-x.corner.X)*x.side+p.Y-x.corner.Y)*uint32(x.side) + uint32(p.Z-x.corner.Z)
	word, bit := &x.seen[i>>6], uint64(1)<<(i&63)
	if *word&bit != 0 {
		return false
	}
	*word |= bit
	return true
}

const fluidToughness = 100

func (l *level) toughness(s state) float32 {
	n := l.b.data.Blocks[l.b.table.Block(s)].Resistance
	if l.b.table.Fluid(s).Amount > 0 {
		n = max(n, fluidToughness)
	}
	return n
}

// hurtNear hurts and pushes everything that is close enough. It returns the push of every being.
func (l *level) hurtNear(x *explosion) map[entity.ID]geom.Vec3 {
	reach := float64(x.power) * 2
	box := geom.AABB{
		Min: geom.Vec3{X: math.Floor(x.at.X - reach - 1), Y: math.Floor(x.at.Y - reach - 1), Z: math.Floor(x.at.Z - reach - 1)},
		Max: geom.Vec3{X: math.Floor(x.at.X + reach + 1), Y: math.Floor(x.at.Y + reach + 1), Z: math.Floor(x.at.Z + reach + 1)},
	}
	var near []being
	l.Ents.InBox(box, func(e being) bool {
		if e != x.source {
			near = append(near, e)
		}
		return true
	})
	pushed := map[entity.ID]geom.Vec3{}
	for _, e := range near {
		who := l.b.env.Beings.Describe(e)
		if e.Removed != entity.Alive || who.BlastOff {
			continue
		}
		at := e.Body.Pos
		share := math.Sqrt(squared(at.X-x.at.X, at.Y-x.at.Y, at.Z-x.at.Z)) / reach
		if share > 1 {
			continue
		}
		dx, dy, dz := at.X-x.at.X, float64(who.Eyes)+at.Y-x.at.Y, at.Z-x.at.Z
		if _, tnt := e.Logic.(*Primed); tnt {
			dy = at.Y - x.at.Y
		}
		n := math.Sqrt(squared(dx, dy, dz))
		if n == 0 {
			continue
		}
		force := (1 - share) * l.exposure(x.at, e.Body.Box())
		damage := float32((force*force+force)/2*7*reach + 1)
		source := key.Key("minecraft:explosion")
		if x.by != nil {
			source = "minecraft:player_explosion"
		} else if x.block != block.Air {
			source = "minecraft:bad_respawn_point"
		}
		if x.gust > 0 {
			force *= float64(x.gust)
		} else if l.b.env.Beings.Hurt(e, source, damage, x.by, x.source); e.Removed != entity.Alive {
			continue
		}
		if who.Living && l.settings.NoKnockback {
			continue
		}
		push := geom.Vec3{X: dx / n * force, Y: dy / n * force, Z: dz / n * force}
		push = scale(push, 1-who.Firm)
		l.setSpeed(e, geom.Vec3{X: e.Body.Vel.X + push.X, Y: e.Body.Vel.Y + push.Y, Z: e.Body.Vel.Z + push.Z})
		pushed[e.ID] = push
	}
	return pushed
}

func squared(x, y, z float64) float64 { return x*x + y*y + z*z }

// exposure returns how much of a being the blast can see.
func (l *level) exposure(from geom.Vec3, b geom.AABB) float64 {
	dx, dy, dz := 1/((b.Max.X-b.Min.X)*2+1), 1/((b.Max.Y-b.Min.Y)*2+1), 1/((b.Max.Z-b.Min.Z)*2+1)
	if !(dx > 0 && dy > 0 && dz > 0) {
		return 0
	}
	ox, oz := (1-math.Floor(1/dx)*dx)/2, (1-math.Floor(1/dz)*dz)/2
	seen, all := 0, 0
	for i := 0.0; i <= 1; i += dx {
		for j := 0.0; j <= 1; j += dy {
			for k := 0.0; k <= 1; k += dz {
				at := geom.Vec3{X: b.Min.X + (b.Max.X-b.Min.X)*i + ox, Y: b.Min.Y + (b.Max.Y-b.Min.Y)*j, Z: b.Min.Z + (b.Max.Z-b.Min.Z)*k + oz}
				if !l.blocked(at, from) {
					seen++
				}
				all++
			}
		}
	}
	return float64(seen) / float64(all)
}

// blocked reports whether something solid lies between two points.
func (l *level) blocked(from, to geom.Vec3) (hit bool) {
	block.Walk(from, to, func(p pos) bool {
		for _, w := range l.b.table.Walls(l.get(p)) {
			if _, _, in := block.Clip(block.Placed(w, p), from, to); in {
				hit = true
				return false
			}
		}
		return true
	})
	return hit
}

// heap is what several broken blocks leave together.
type heap struct {
	at    pos
	stack item.Stack
}

const mostInHeap = 16

// pile adds a stack to the heaps. A big explosion would fill the world with items if every block left its own.
func (l *level) pile(heaps []heap, p pos, s item.Stack) []heap {
	most := min(mostInHeap, l.b.env.Items.StackSize(s))
	for i := range heaps {
		h := &heaps[i].stack
		if n := min(most-h.Count, s.Count); n > 0 && item.Same(*h, s) {
			h.Count, s.Count = h.Count+n, s.Count-n
		}
	}
	if !empty(s) {
		heaps = append(heaps, heap{p, s})
	}
	return heaps
}

// breakBlown destroys the blocks in random order, so that no side loses more drops than the others.
func (l *level) breakBlown(x *explosion) {
	var heaps []heap
	order := append([]pos(nil), x.broken...)
	l.b.rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	for _, p := range order {
		s := l.get(p)
		if l.b.table.Any(s, registry.Air) {
			continue
		}
		k := l.kind(s)
		if k.is(explosive) {
			from := Nowhere
			if x.source == nil {
				from = block.At(x.at)
			}
			if !l.lights(p, s, FuseByBlast, x.source, from) {
				continue
			}
		} else {
			broken := Broken{Pos: p, State: s, Entity: l.entity(p), By: x.by}
			if x.yield < 1 {
				broken.Blast = 1 / max(x.yield, 0.001)
			}
			if x.yield > 0 {
				loot := l.loot(&broken)
				for _, st := range loot {
					heaps = l.pile(heaps, p, st)
				}
				l.b.returnDrops(loot)
			}
		}
		l.set(p, block.Air, notify)
		if k.blown != nil {
			k.blown(l, p, s)
		}
	}
	for _, h := range heaps {
		l.b.env.Beings.Pop(l.Level, h.at, h.stack)
	}
}

func (l *level) showBlast(x *explosion, pushed map[entity.ID]geom.Vec3) {
	l.noise(noise.Explode, x.at, x.source, 0)
	m := &l.b.messages.blast
	m.At, m.Radius, m.Blocks = x.at, x.power, int32(len(x.broken))
	name := l.b.small
	if x.power >= 2 && !x.spares {
		name = l.b.large
	}
	m.Particle, m.Sound = name, l.b.sounds.Explode
	if x.gust > 0 {
		m.Particle, m.Sound = l.b.breath, l.b.sounds.WindBurst
		if x.power >= 2 {
			m.Particle = l.b.storm
		}
	}
	l.b.env.Beings.Blasted(l.Level, m, pushed)
}
