package blocks

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	usualThunder = 100000 // ticks of a chunk in a thunderstorm between two flashes

	rodReach    = 128 // blocks from which a lightning rod draws lightning
	columnSide  = 3.0 // and so far besides its place it hits somebody
	leastWalks  = 3   // through the copper around the place
	moreWalks   = 3
	longestWalk = 8
	copperTries = 10

	oldestCopper = 4 // ages
)

// stormy reports whether lightning can strike in a level.
func (l *level) stormy() bool {
	sky := l.b.env.Sky
	return l.settings.Thunder > 0 && l.Dim.SkyLight && sky.Thundering(l.Level) && sky.Raining(l.Level)
}

// thunder looks for what lightning hits that comes down at a column: the closest lightning rod, somebody under the sky,
// or the ground.
func (l *level) thunder(top pos) {
	at, rod := l.nearestRod(top)
	if rod {
		at = block.Next(at, geom.Up)
	} else {
		at = l.standsOut(top)
	}
	if l.rainsOn(at) {
		l.b.env.Beings.Thunder(l.Level, at, rod)
	}
}

func (l *level) standsOut(top pos) pos {
	m := block.Middle(top)
	column := geom.AABB{
		Min: geom.Vec3{X: m.X - 0.5 - columnSide, Y: float64(top.Y) - columnSide, Z: m.Z - 0.5 - columnSide},
		Max: geom.Vec3{X: m.X + 0.5 + columnSide, Y: float64(l.Dim.MinY+l.Dim.Height()) + columnSide, Z: m.Z + 0.5 + columnSide},
	}
	var found []being
	l.Ents.InBox(column, func(e being) bool {
		if e.Removed == entity.Alive && l.b.env.Beings.Describe(e).Living && l.seesSky(block.At(e.Body.Pos)) {
			found = append(found, e)
		}
		return true
	})
	if len(found) == 0 {
		return top
	}
	return block.At(found[l.b.rand.IntN(len(found))].Body.Pos)
}

// nearestRod finds the lightning rod closest to a place that has nothing above it.
func (l *level) nearestRod(near pos) (best pos, found bool) {
	rods := l.b.tags.Rods
	first, last := pos{X: near.X - rodReach, Z: near.Z - rodReach}.Chunk(), pos{X: near.X + rodReach, Z: near.Z + rodReach}.Chunk()
	least := math.Inf(1)
	for z := first.Z; z <= last.Z; z++ {
		for x := first.X; x <= last.X; x++ {
			c := l.world.Column(geom.ChunkPos{X: x, Z: z})
			if c == nil || c.Status != world.Full {
				continue
			}
			for i := 1; i <= int(l.Dim.Sections); i++ {
				if !l.mayHoldAny(c, i, rods) {
					continue
				}
				for cell := range world.Volume {
					if !l.b.table.In(c.StateAt(i, cell), rods) {
						continue
					}
					p := pos{X: x<<4 | int32(cell&15), Y: l.Dim.MinY + int32(i-1)<<4 + int32(cell>>8), Z: z<<4 | int32(cell>>4&15)}
					if far := gap(p, near); far < least && far <= rodReach*rodReach && c.Height(world.WorldSurface, p.X, p.Z) == p.Y+1 {
						best, least, found = p, far, true
					}
				}
			}
		}
	}
	return best, found
}

func gap(a, b pos) float64 {
	x, y, z := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return x*x + y*y + z*z
}

// mayHoldAny looks into the palette of a section, which is much shorter than the section.
func (l *level) mayHoldAny(c *world.Column, section int, of block.Set) bool {
	packed := c.Blocks(section)
	if packed.Bits == 0 {
		return l.b.table.In(state(packed.Single), of)
	}
	for _, s := range packed.Palette {
		if l.b.table.In(state(s), of) {
			return true
		}
	}
	return packed.Palette == nil
}

// Scorch lights the fires of lightning, at a place and as many more around it.
func (b *Blocks) Scorch(l *tick.Level, at geom.BlockPos, more int, bolt *entity.Entity) (fires int) {
	lvl := b.of(l)
	if !lvl.fireSpreads(at) {
		return 0
	}
	light := func(at pos) {
		if lvl.ignite(at, ByLightning, bolt) {
			fires++
		}
	}
	light(at)
	for range more {
		light(block.Add(at, b.rand.Int32N(3)-1, b.rand.Int32N(3)-1, b.rand.Int32N(3)-1))
	}
	return fires
}

// ignite lights a fire at a place that is empty. It reports whether that worked.
func (l *level) ignite(at pos, why Spark, by *entity.Entity) bool {
	s, fire := l.get(at), l.fireAt(at)
	if l.loaded(at) && l.b.table.Any(s, registry.Air) && l.kind(fire).stands(l, at, fire) && l.b.env.Listener.Igniting(l.place(at, s), why, by, at) && l.get(at) == s {
		return l.set(at, fire, notify)
	}
	return false
}

// Discharge lets lightning hit a block.
func (b *Blocks) Discharge(l *tick.Level, at geom.BlockPos, bolt *entity.Entity) {
	lvl := b.of(l)
	lvl.noiseAt(noise.Lightning, at, bolt, 0)
	s := lvl.get(at)
	if b.table.In(s, b.tags.Rods) {
		b.StrikeRod(lvl.place(at, s))
		s = lvl.get(at)
	}
	if !b.table.In(s, b.tags.Rods) && !b.isCopper(s) {
		return
	}
	for range oldestCopper { // and not until it is new, because a listener may put the old block back every time
		if !lvl.rejuvenate(at, s) {
			break
		}
		s = lvl.get(at)
	}
	for range leastWalks + b.rand.IntN(moreWalks) {
		p := at
		for range 1 + b.rand.IntN(longestWalk) {
			next, ok := lvl.copperBeside(p)
			if !ok {
				break
			}
			p = next
			if lvl.rejuvenate(p, lvl.get(p)) {
				lvl.happen(p, "PARTICLES_ELECTRIC_SPARK", -1, 0)
			}
		}
	}
}

// isCopper is about copper that ages, or would without its wax.
func (b *Blocks) isCopper(s state) bool {
	return b.agedness[b.table.Block(s)] != 0 || b.waxed[b.table.Block(s)]
}

func (l *level) copperBeside(p pos) (pos, bool) {
	r := l.b.rand
	for range copperTries {
		at := block.Add(p, r.Int32N(3)-1, r.Int32N(3)-1, r.Int32N(3)-1)
		if l.b.agedness[l.b.table.Block(l.get(at))] != 0 {
			return at, true
		}
	}
	return p, false
}

// rejuvenate takes one layer of oxide off a block.
func (l *level) rejuvenate(p pos, s state) bool {
	id := l.b.younger[l.b.table.Block(s)]
	return id != registry.None && l.set(p, l.b.table.Copy(s, l.b.table.Default(id)), notify)
}
