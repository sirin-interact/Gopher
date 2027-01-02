package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func (b *Blocks) burns(s state) bool { return b.rates[s].ignite > 0 }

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
	if !l.kind(old).is(fire) && (l.lightPortal(p) || l.get(p) != s) {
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

func (l *level) fireDelay() int32 { return l.settings.FireDelay + l.b.rand.Int32N(10) }

// fireSpreads follows the game rule: everywhere, nowhere, or only near players.
func (l *level) fireSpreads(p pos) bool {
	switch radius := l.rule("minecraft:fire_spread_radius_around_player"); {
	case radius < 0:
		return true
	case radius == 0:
		return false
	default:
		return l.b.env.Beings.PlayerNear(l.Level, block.Middle(p), float64(radius), false)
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
		return // the old fire must not age or spread after its removal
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
		fresh := l.world.Column(p.Chunk()).Changed(p) // clients do not know of it yet
		if l.set(p, s, rigid) && !fresh && l.get(p) == s {
			l.b.env.Audience.Hush(l.Level, p)
		}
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

// Fire visits these offsets in order, from one block below to four above.
var fireSpots = func() (spots [3*3*6 - 1]pos) {
	i := 0
	for x := int32(-1); x <= 1; x++ {
		for z := int32(-1); z <= 1; z++ {
			for y := int32(-1); y <= 4; y++ {
				if x != 0 || y != 0 || z != 0 {
					spots[i] = pos{X: x, Y: y, Z: z}
					i++
				}
			}
		}
	}
	return spots
}()

// A fuel block can feed several of the 53 spots. Look at each possible
// source just once. The turn still checks that a spot is air, finds the
// highest odds and visits the spots in their original order.
var fireSources = func() []fireSource {
	var list []fireSource
	for i, at := range &fireSpots {
		for side := geom.Down; side <= geom.East; side++ {
			p := block.Next(at, side)
			k := 0
			for k < len(list) && list[k].at != p {
				k++
			}
			if k == len(list) {
				list = append(list, fireSource{at: p})
			}
			list[k].spots |= 1 << i
		}
	}
	return list
}()

type fireSource struct {
	at    pos
	spots uint64
}

func (l *level) fireCandidates(p pos) (spots uint64) {
	for _, src := range fireSources {
		d := src.at
		if l.b.burns(l.get(block.Add(p, d.X, d.Y, d.Z))) {
			spots |= src.spots
		}
	}
	return spots
}

func (l *level) fireFuel(at pos) (state, int) {
	old, loaded := l.world.Get(at)
	if !loaded || !l.b.rates[old].air {
		return old, 0
	}
	fuel := 0
	for side := geom.Down; side <= geom.East; side++ {
		ignite := l.b.rates[l.get(block.Next(at, side))].ignite
		fuel = max(fuel, int(ignite))
	}
	return old, fuel
}

func (l *level) spreadFire(p pos, s state, age int, humid bool) {
	t, r := l.b.table, l.b.rand
	var spots uint64
	if j := l.surveyed(p, s, checkFire); j != nil {
		spots = j.spots
	} else {
		spots = l.fireCandidates(p)
	}
	if spots == 0 {
		return
	}
	for i, d := range &fireSpots {
		if spots>>i&1 == 0 {
			continue
		}
		at := block.Add(p, d.X, d.Y, d.Z)
		old, fuel := l.fireFuel(at)
		if fuel == 0 {
			continue
		}
		against := 100
		if d.Y > 1 {
			against += int(d.Y-1) * 100
		}
		odds := (fuel + 40 + int(l.b.env.Rules.Difficulty(l.Level))*7) / (age + 30)
		if humid {
			odds /= 2
		}
		if odds <= 0 || r.IntN(against) > odds || l.rainsNear(at) {
			continue
		}
		next := t.With(l.fireAt(at), block.Age, min(15, age+r.IntN(5)/4))
		// The listener can add fuel at any later spot, even if it cancels.
		spots = ^uint64(0)
		if l.b.env.Listener.Igniting(l.place(at, old), BySpread, nil, p) && l.get(at) == old {
			l.turn(at, old, next, Spreads, p)
		}
	}
}

// burn lets the fire at from eat a block, or move into its place.
func (l *level) burn(p, from pos, odds, age int) {
	t, r := l.b.table, l.b.rand
	s := l.get(p)
	burn := int(l.b.rates[s].burn)
	if burn == 0 || r.IntN(odds) >= burn {
		return
	}
	if !l.b.env.Listener.Burning(l.place(p, s), from) || l.get(p) != s {
		return
	}
	if l.kind(s).is(explosive) && !l.lights(p, s, FuseByFire, nil, from) {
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
	if !l.b.env.Sky.Raining(l.Level) {
		return false
	}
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

func (l *level) humid(p pos) bool { return l.grants(l.b.says.burnsOut, p) }
