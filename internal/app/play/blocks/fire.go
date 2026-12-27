package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *Blocks) odds(s state) (ignite, burn int) {
	if b.table.Is(s, block.Waterlogged) {
		return 0, 0
	}
	info := &b.data.Blocks[b.table.Block(s)]
	return int(info.IgniteOdds), int(info.BurnOdds)
}

func (b *Blocks) burns(s state) bool {
	ignite, _ := b.odds(s)
	return ignite > 0
}

// fireAt returns the fire that would burn at a place.
func (l *level) fireAt(p pos) state {
	t, k := l.b.table, &l.b.known
	under := l.get(block.Next(p, geom.Down))
	if t.In(under, l.b.tags.SoulBase) && k.soulFire != block.Air {
		return k.soulFire
	}
	s := k.fire
	if t.Sturdy(under, geom.Up, block.Full) || l.b.burns(under) {
		return s
	}
	for side := geom.Up; side <= geom.East; side++ {
		s = t.Put(s, block.SideProperty(side), l.b.burns(l.get(block.Next(p, side))))
	}
	return s
}

func shapeFire(l *level, p pos, s state, _ face, _ state) state {
	return l.b.table.With(l.fireAt(p), block.Age, l.b.table.Get(s, block.Age))
}

func placedFire(l *level, p pos, s, old state, _ bool) {
	if l.kind(old) == l.kind(s) {
		return
	}
	if !l.kind(old).is(fire) && l.lightPortal(p) {
		return
	}
	if !l.kind(s).stands(l, p, s) {
		l.remove(p, notify)
		return
	}
	if l.kind(s).tick != nil {
		l.schedule(p, s, l.fireDelay())
	}
}

func (l *level) fireDelay() int32 { return 30 + l.b.rand.Int32N(10) }

// fireSpreads follows the game rule: everywhere, nowhere, or only near players.
func (l *level) fireSpreads(p pos) bool {
	switch radius := l.rule("minecraft:fire_spread_radius_around_player"); {
	case radius < 0:
		return true
	case radius == 0:
		return false
	default:
		return l.b.env.Beings.PlayerNear(l.Level, block.Middle(p), float64(radius))
	}
}

func tickFire(l *level, p pos, s state) {
	l.schedule(p, s, l.fireDelay())
	if !l.fireSpreads(p) {
		return
	}
	t, r := l.b.table, l.b.rand
	if !l.kind(s).stands(l, p, s) {
		l.remove(p, notify)
		if l.get(p) == s {
			return
		}
	}
	under := l.get(block.Next(p, geom.Down))
	eternal := t.In(under, l.infiniburn)
	age := t.Get(s, block.Age)
	if !eternal && l.rainsNear(p) && r.Float32() < 0.2+float32(age)*0.03 {
		l.fadeFire(p, s)
		return
	}
	if older := min(15, age+r.IntN(3)/2); older != age {
		s = t.With(s, block.Age, older)
		l.set(p, s, rigid)
	}
	if !eternal {
		if !l.feedsFire(p) {
			if !t.Sturdy(under, geom.Up, block.Full) || age > 3 {
				l.fadeFire(p, s)
			}
			return
		}
		if age == 15 && l.oneIn(4) && !l.b.burns(under) {
			l.fadeFire(p, s)
			return
		}
	}
	humid := 0
	if l.humid(p) {
		humid = -50
	}
	for side := geom.Down; side <= geom.East; side++ {
		odds := 300
		if !block.Horizontal(side) {
			odds = 250
		}
		l.burn(block.Next(p, side), p, odds+humid, age)
	}
	l.spreadFire(p, s, age, humid != 0)
}

func (l *level) fadeFire(p pos, s state) {
	l.turn(p, s, block.Air, Fades, p)
}

// spreadFire looks for new places to burn, up to four blocks above.
func (l *level) spreadFire(p pos, s state, age int, humid bool) {
	t, r := l.b.table, l.b.rand
	for x := int32(-1); x <= 1; x++ {
		for z := int32(-1); z <= 1; z++ {
			for y := int32(-1); y <= 4; y++ {
				if x == 0 && y == 0 && z == 0 {
					continue
				}
				at := block.Add(p, x, y, z)
				if !l.air(at) || !l.loaded(at) {
					continue
				}
				fuel := 0
				for side := geom.Down; side <= geom.East; side++ {
					ignite, _ := l.b.odds(l.get(block.Next(at, side)))
					fuel = max(fuel, ignite)
				}
				if fuel == 0 {
					continue
				}
				against := 100
				if y > 1 {
					against += int(y-1) * 100
				}
				odds := (fuel + 40 + int(l.b.env.Rules.Difficulty(l.Level))*7) / (age + 30)
				if humid {
					odds /= 2
				}
				if odds <= 0 || r.IntN(against) > odds || l.rainsNear(at) {
					continue
				}
				next := t.With(l.fireAt(at), block.Age, min(15, age+r.IntN(5)/4))
				old := l.get(at)
				if l.b.env.Listener.Igniting(l.place(at, old), BySpread, nil, p) && l.get(at) == old {
					l.turn(at, old, next, Spreads, p)
				}
			}
		}
	}
}

// burn lets the fire at from eat a block, or move into its place.
func (l *level) burn(p, from pos, odds, age int) {
	t, r := l.b.table, l.b.rand
	s := l.get(p)
	_, burn := l.b.odds(s)
	if burn == 0 || r.IntN(odds) >= burn {
		return
	}
	if !l.b.env.Listener.Burning(l.place(p, s), from) || l.get(p) != s {
		return
	}
	if r.IntN(age+10) < 5 && !l.rainsOn(p) {
		l.set(p, t.With(l.fireAt(p), block.Age, min(15, age+r.IntN(5)/4)), notify)
	} else {
		l.set(p, block.Air, notify)
	}
	if l.kind(s).is(explosive) {
		l.prime(p, nil, primeFuse)
	}
}

func (l *level) rainsNear(p pos) bool {
	if l.rainsOn(p) {
		return true
	}
	for _, side := range block.Sides {
		if l.rainsOn(block.Next(p, side)) {
			return true
		}
	}
	return false
}

func (l *level) humid(p pos) bool {
	c := l.world.Column(p.Chunk())
	return c != nil && l.b.known.wet(c.Biome(p.X, p.Y, p.Z))
}

func insideFire(l *level, _ pos, s state, e being) {
	l.b.env.Beings.Ignite(e, 160)
	l.b.env.Beings.Hurt(e, "minecraft:in_fire", max(l.kind(s).number, 1), nil)
}

// --- portals --------------------------------------------------------------------------------------------------------

const (
	narrowestPortal, widestPortal = 2, 21
	lowestPortal, highestPortal   = 3, 21
)

// portalFrame is an opening inside of a frame.
type portalFrame struct {
	corner        pos
	along         face // from the corner to the other side
	width, height int32
	filled        int // places that are a portal already
}

func (l *level) framed(p pos) bool { return l.b.is(l.get(p), l.b.known.obsidian) }

func (l *level) fillable(s state) bool {
	return l.b.table.Any(s, registry.Air) || l.kind(s).is(fire|portal)
}

// findFrame looks for the frame around a place, with the opening running along an axis.
func (l *level) findFrame(p pos, along face) (portalFrame, bool) {
	f := portalFrame{along: along}
	lowest := max(p.Y-highestPortal, l.Dim.MinY)
	for p.Y > lowest && l.fillable(l.get(block.Next(p, geom.Down))) {
		p.Y--
	}
	back := block.Opposite(along)
	// reach counts the open places from p on, as long as they stand on the frame.
	reach := func(way face) int32 {
		for i := int32(0); i <= widestPortal; i++ {
			at := block.Far(p, way, i)
			if !l.fillable(l.get(at)) {
				if l.framed(at) {
					return i
				}
				return 0
			}
			if !l.framed(block.Next(at, geom.Down)) {
				return 0
			}
		}
		return 0
	}
	left := reach(back)
	if left == 0 {
		return f, false
	}
	f.corner = block.Far(p, back, left-1)
	p = f.corner
	if f.width = reach(along); f.width < narrowestPortal || f.width > widestPortal {
		return f, false
	}
	for ; f.height < highestPortal; f.height++ {
		row := block.Add(f.corner, 0, f.height, 0)
		if !l.framed(block.Next(row, back)) || !l.framed(block.Far(row, along, f.width)) || !l.openRow(row, &f) {
			break
		}
	}
	if f.height < lowestPortal {
		return f, false
	}
	for i := range f.width {
		if !l.framed(block.Far(block.Add(f.corner, 0, f.height, 0), along, i)) {
			return f, false
		}
	}
	return f, true
}

func (l *level) openRow(row pos, f *portalFrame) bool {
	portals := 0
	for i := range f.width {
		s := l.get(block.Far(row, f.along, i))
		if !l.fillable(s) {
			return false
		}
		if l.kind(s).is(portal) {
			portals++
		}
	}
	f.filled += portals
	return true
}

func (l *level) hasPortals() bool {
	return l.Dim.Key == "minecraft:overworld" || l.Dim.Key == "minecraft:the_nether"
}

// portalFits reports whether fire at a place would light an empty frame.
func (l *level) portalFits(p pos, first face) bool {
	if !l.hasPortals() {
		return false
	}
	_, ok := l.emptyFrame(p, first)
	return ok
}

func (l *level) emptyFrame(p pos, first face) (portalFrame, bool) {
	axis := first
	if first == geom.North || first == geom.South {
		axis = geom.South
	} else {
		axis = geom.East
	}
	for _, along := range [2]face{axis, geom.East + geom.South - axis} {
		if f, ok := l.findFrame(p, along); ok && f.filled == 0 {
			return f, true
		}
	}
	return portalFrame{}, false
}

// lightPortal fills the frame around a place.
func (l *level) lightPortal(p pos) bool {
	if !l.hasPortals() || l.b.known.portal == block.Air {
		return false
	}
	f, ok := l.emptyFrame(p, geom.East)
	if !ok {
		return false
	}
	s := l.b.table.With(l.b.known.portal, block.Axis, block.AxisOf(f.along))
	changes := make([]Change, 0, f.width*f.height)
	for y := range f.height {
		for i := range f.width {
			changes = append(changes, Change{block.Far(block.Add(f.corner, 0, y, 0), f.along, i), s})
		}
	}
	if !l.b.env.Listener.Growing(l.place(p, s), &changes, nil) {
		return false
	}
	for _, c := range changes {
		l.set(c.Pos, c.State, rigid)
	}
	return true
}

// shapePortal breaks a portal whose frame is not whole any more.
func shapePortal(l *level, p pos, s state, side face, beside state) state {
	axis := l.b.table.Get(s, block.Axis)
	if block.Horizontal(side) && block.AxisOf(side) != axis || l.kind(beside) == l.kind(s) {
		return s
	}
	along := geom.East
	if axis == block.AxisZ {
		along = geom.South
	}
	if f, ok := l.findFrame(p, along); ok && int32(f.filled) == f.width*f.height {
		return s
	}
	return block.Air
}
