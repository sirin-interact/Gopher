package blocks

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// --- brittle ice ----------------------------------------------------------------------------------------------------

const (
	crackEvery = 24   // ticks
	mostBroken = 1024 // blocks of ice that one crack may take along
)

// treadArea is where the feet are of whoever stands on a block, or on a carpet upon it.
var treadArea = geom.AABB{Min: geom.Vec3{Y: 1}, Max: geom.Vec3{X: 1, Y: 1.25, Z: 1}}

// heavy reports whether ice cracks below somebody.
func (l *level) heavy(e being) bool {
	b := l.b
	if !e.Body.OnGround || e.Vehicle != 0 || !b.env.Beings.Describe(e).Living || b.data.Tagged("minecraft:entity_type", "minecraft:does_not_break_brittle_ice", e.Type) {
		return false
	}
	return l.griefs(e)
}

// griefs reports whether a being may change blocks.
func (l *level) griefs(e being) bool {
	return e.Type == l.b.known.player || l.flag("minecraft:mob_griefing")
}

func steppedBrittle(l *level, p pos, s state, e being) {
	if !l.waits(p, s) && l.heavy(e) {
		l.crack(p, s, e)
	}
}

func tickBrittle(l *level, p pos, s state) {
	var who being
	l.Ents.InBox(block.Placed(treadArea, p), func(e being) bool {
		if l.heavy(e) {
			who = e
		}
		return who == nil
	})
	if who != nil {
		l.crack(p, s, who)
	}
}

// crack brings ice one step closer to its end. It has to be stood on for a while until the next one.
func (l *level) crack(p pos, s state, by being) {
	next := l.riper(s, 1)
	if next == s {
		next = block.Air
	}
	if l.b.env.Listener.Touching(by, l.place(p, s), next) && l.get(p) == s {
		l.sound(p, l.b.sounds.IceCrack, 1, 1, 0)
		if next == block.Air {
			l.shatter(p)
		} else {
			l.set(p, next, notify)
		}
	}
	if now := l.get(p); l.kind(now) == l.kind(s) {
		l.schedule(p, now, crackEvery)
	}
}

// shatter breaks ice. What is beside it cracks, and breaks too when it was about to.
func (l *level) shatter(p pos) {
	ice := l.kind(l.get(p))
	broken := []pos{p}
	for i := 0; i < len(broken) && i < mostBroken; i++ {
		if l.kind(l.get(broken[i])) != ice {
			continue
		}
		l.destroy(broken[i], false)
		for side := geom.Down; side <= geom.East; side++ {
			at := block.Next(broken[i], side)
			if s := l.get(at); l.kind(s) != ice {
				continue
			} else if next := l.riper(s, 1); next != s {
				l.set(at, next, notify)
			} else {
				broken = append(broken, at)
			}
		}
	}
}

// freezesBeside turns water beside blue ice into brittle ice, in versions that have it.
func (l *level) freezesBeside(p pos, s state) bool {
	k := &l.b.known
	if k.brittleIce == block.Air {
		return false
	}
	for _, side := range block.Sides {
		if l.b.is(l.get(block.Next(p, side)), k.blueIce) {
			l.turn(p, s, k.brittleIce, Forms, p)
			return true
		}
	}
	return false
}

// --- icicles and spikes of sulfur -----------------------------------------------------------------------------------

const (
	spikeGrows    = 0.011377778 // chance per random tick
	longestIcicle = 5
	longestSulfur = 3
	thaws         = 5 // light of lamps from which on icicles melt
)

// spikeThuds are the effects of spikes that fall to the ground.
var spikeThuds = map[string]string{
	"PointedDripstoneBlock": "SOUND_POINTED_DRIPSTONE_LAND", "SulfurSpikeBlock": "SOUND_SULFUR_SPIKE_LAND", "IcicleBlock": "SOUND_ICICLE_LAND",
}

// rootOf returns how many spikes hang above a place, and what the first one hangs at.
func (l *level) rootOf(p pos, s state) (above int32, root state) {
	above = l.column(p, s, geom.Up, deepest)
	return above, l.get(block.Far(p, geom.Up, above+1))
}

// hangingTip reports whether a random tick may let a spike grow. It has to hang below its own rock, and be dry.
func (l *level) hangingTip(p pos, s state, most int32) (room, ok bool) {
	t := l.b.table
	if face(t.Get(s, block.Vertical)) != geom.Down || t.Get(s, block.Thickness) != block.SpikeTip || t.Is(s, block.Waterlogged) {
		return false, false
	}
	above, root := l.rootOf(p, s)
	return above+1 < most, l.b.is(root, l.kind(s).root)
}

func randomIcicle(l *level, p pos, s state) {
	if l.meltsIcicle(p, s) {
		if l.b.env.Listener.Becoming(l.place(p, s), block.Air, Fades, p) && l.get(p) == s {
			l.dropSpike(p, s)
		}
		return
	}
	if room, ok := l.hangingTip(p, s, longestIcicle); ok && room && l.chance(spikeGrows) {
		l.lengthen(p, geom.Down, s)
	}
}

// meltsIcicle spares the part that is fixed at a block.
func (l *level) meltsIcicle(p pos, s state) bool {
	t := l.b.table
	if behind := l.get(block.Next(p, block.Opposite(face(t.Get(s, block.Vertical))))); l.kind(behind) != l.kind(s) {
		return false
	}
	return l.hot(p) || l.lamp(p) >= thaws || t.In(l.get(block.Far(p, geom.Down, 1)), l.b.tags.MeltsIcicles) || t.In(l.get(block.Far(p, geom.Down, 2)), l.b.tags.MeltsIcicles)
}

func shapeIcicle(l *level, p pos, s state, side face, beside state) state {
	return l.fixed(p, shapeSpike(l, p, s, side, beside))
}

func placeIcicle(l *level, c *placing, s state) (state, bool) {
	s, ok := placeSpike(l, c, s)
	return l.fixed(c.at, s), ok
}

// fixed notes whether an icicle is held by another block than an icicle.
func (l *level) fixed(p pos, s state) state {
	behind := l.get(block.Next(p, block.Opposite(face(l.b.table.Get(s, block.Vertical)))))
	return l.b.table.Put(s, block.Attached, l.kind(behind) != l.kind(s))
}

func randomSulfurSpike(l *level, p pos, s state) {
	if room, ok := l.hangingTip(p, s, longestSulfur); ok && room && l.chance(spikeGrows) {
		l.growSpike(p, s, longestSulfur)
	}
}

const tridentPierces = 0.6 // blocks per tick

// struckSpike breaks a spike that a fast trident hits.
func struckSpike(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if by == nil || by.Type != l.b.known.trident || !l.flag("minecraft:projectiles_can_break_blocks") || !l.b.env.Beings.Smashes(by) {
		return
	}
	v := by.Body.Vel
	if v.X*v.X+v.Y*v.Y+v.Z*v.Z > tridentPierces*tridentPierces && l.b.env.Listener.Touching(by, l.place(p, s), block.Air) && l.get(p) == s {
		l.destroy(p, true)
	}
}

// --- potent sulfur --------------------------------------------------------------------------------------------------

const (
	deepestVent = 4  // blocks of water that gas gets through
	ventLooks   = 10 // ticks between two looks at the water above
	gasEvery    = 20
	gasReach    = 3
	gasLasts    = 80
	geyserLifts = 5 // blocks for each block of water
	geyserSpeed = 1.
	geyserGain  = 0.2
)

// vent is the data of potent sulfur. Left counts the ticks until a geyser starts or stops.
type vent struct{ left int32 }

func newVent(*level, pos, state) entityData { return &vent{} }

func (v *vent) Save(into *nbt.Compound) {
	into.Put("countdown", (v.left+ticksPerSecond-1)/ticksPerSecond)
}

const ticksPerSecond = 20

func readVent(_ *Blocks, saved *nbt.Compound) entityData {
	n, _ := saved.Int32("countdown")
	return &vent{min(max(n, 0), 3600) * ticksPerSecond}
}

// waterAbove counts the sources of water above a block. open tells that air is upon them.
func (l *level) waterAbove(p pos) (n int32, open bool) {
	t := l.b.table
	for n = 0; n <= deepestVent; n++ {
		s := l.get(block.Far(p, geom.Up, n+1))
		if t.Liquid(s) != block.Water {
			return n, t.Any(s, registry.Air)
		}
		if !t.Fluid(s).Source || len(t.Walls(s)) > 0 {
			return n, false
		}
	}
	return n, false
}

// ventState returns what potent sulfur does between the blocks above and below it.
func ventState(l *level, p pos, s state) state {
	t := l.b.table
	if t.Liquid(l.get(block.Next(p, geom.Up))) != block.Water {
		return t.With(s, block.Vent, block.VentDry)
	}
	n, open := l.waterAbove(p)
	below := l.get(block.Next(p, geom.Down))
	switch {
	case n == 0 || !open:
	case t.In(below, l.b.tags.FeedsGeyser) && (t.Fluid(below).Amount == 0 || t.Fluid(below).Source):
		return t.With(s, block.Vent, block.VentContinuous)
	case t.In(below, l.b.tags.StirsGeyser):
		if t.Get(s, block.Vent) == block.VentErupting {
			return s
		}
		return t.With(s, block.Vent, block.VentDormant)
	}
	return t.With(s, block.Vent, block.VentWet)
}

func placeVent(l *level, c *placing, s state) (state, bool) { return ventState(l, c.at, s), true }

func shapeVent(l *level, p pos, s state, side face, _ state) state {
	if block.Horizontal(side) {
		return s
	}
	return ventState(l, p, s)
}

// geyserTimes returns for how long the geyser at a place rests and works, in ticks. Every place has its own rhythm.
func geyserTimes(p pos, depth int32) (rest, work int32) {
	r := rand.New(rand.NewPCG(uint64(uint32(p.X))<<32|uint64(uint32(p.Z)), uint64(uint32(p.Y))))
	return (10*(depth-1) + 15 + r.Int32N(16)) * ticksPerSecond, (depth-1)*ticksPerSecond + ticksPerSecond + r.Int32N(ticksPerSecond+1)
}

func runVent(l *level, p pos, s state, e *world.BlockEntity) {
	v, ok := e.Data.(*vent)
	if !ok {
		return
	}
	t := l.b.table
	now := l.world.Time + int64(p.X) + int64(p.Z)
	if now%ventLooks == 0 {
		if next := ventState(l, p, s); next != s {
			l.set(p, next, notify)
			s = next
		}
	}
	kind := t.Get(s, block.Vent)
	if kind == block.VentDry {
		v.left = 0
		return
	}
	if kind == block.VentWet && now%gasEvery != 0 {
		return
	}
	depth, open := l.waterAbove(p)
	if depth == 0 || !open {
		return
	}
	switch kind {
	case block.VentDormant, block.VentErupting:
		rest, work := geyserTimes(p, depth)
		if v.left--; v.left == 0 {
			next := block.VentErupting
			if v.left = work; kind == block.VentErupting {
				next, v.left = block.VentDormant, rest
			} else {
				l.sound(block.Far(p, geom.Up, depth), l.b.sounds.GeyserErupts, 1, 1, 0)
			}
			s, kind = t.With(s, block.Vent, next), next
			l.set(p, s, notify)
		} else if v.left < 0 {
			v.left = rest
		}
	default:
		v.left = 0
	}
	if kind == block.VentErupting || kind == block.VentContinuous {
		l.lift(p, depth)
	}
	if now%gasEvery == 0 {
		l.poison(block.Far(p, geom.Up, depth))
	}
}

// lift throws up everything above a geyser, as far as no block is in its way.
func (l *level) lift(p pos, depth int32) {
	height := depth + depth*geyserLifts
	for up := depth + 1; up <= height; up++ {
		if len(l.b.table.Walls(l.get(block.Far(p, geom.Up, up)))) > 0 {
			height = up - 1
		}
	}
	l.riders = l.riders[:0]
	l.Ents.InBox(block.Placed(geom.AABB{Min: geom.Vec3{Y: 1}, Max: geom.Vec3{X: 1, Y: float64(1 + height), Z: 1}}, p), func(e being) bool {
		if e.Vehicle == 0 && !l.b.data.Tagged("minecraft:entity_type", "minecraft:not_affected_by_geysers", e.Type) {
			l.riders = append(l.riders, e)
		}
		return true
	})
	for _, e := range l.riders {
		v := e.Body.Vel
		if v.Y >= geyserSpeed {
			continue
		}
		gain := min(geyserGain, geyserSpeed-v.Y)
		if l.b.hot&Geysers != 0 {
			from := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y + depth + 1), Z: float64(p.Z) + 0.5}
			if l.b.env.Listener.Lifted(l.place(p, l.get(p)), e, from, gain); e.Removed != entity.Alive {
				continue
			}
			v = e.Body.Vel
		}
		v.Y += gain
		l.b.env.Beings.Push(e, v)
	}
	clear(l.riders)
}

// poison makes everybody sick who swims in open water around the place where gas comes out.
func (l *level) poison(surface pos) {
	t := l.b.table
	area := geom.AABB{Min: geom.Vec3{X: -gasReach, Z: -gasReach}, Max: geom.Vec3{X: 1 + gasReach, Y: 1, Z: 1 + gasReach}}
	l.riders = l.riders[:0]
	l.Ents.InBox(block.Placed(area, surface), func(e being) bool {
		at := block.At(e.Body.Pos)
		at.Y = surface.Y
		if s := l.get(at); t.Liquid(s) == block.Water && t.Fluid(s).Source && l.air(block.Next(at, geom.Up)) && l.b.env.Beings.Describe(e).Living {
			l.riders = append(l.riders, e)
		}
		return true
	})
	for _, e := range l.riders {
		l.b.env.Beings.Afflict(e, "minecraft:nausea", 0, gasLasts, true, "UNKNOWN")
	}
	clear(l.riders)
}

// stateNumber reads a state that a document names by its number.
func (b *Blocks) stateNumber(v any) state {
	if n := number(v, 0); n > 0 && int(n) < len(b.data.States) {
		return state(n)
	}
	return b.stateOf(v, block.Air)
}

func (b *Blocks) entityNamed(name key.Key) registry.ID {
	return b.data.ID("minecraft:entity_type", name)
}
