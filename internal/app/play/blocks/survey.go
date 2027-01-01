package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type query uint8

const (
	noQuery query = iota
	checkLeaves
	checkScaffold
	checkCoral
	checkFire
	checkFluid
	checkCrop
	checkWater
	checkBeacon
	checkConduit
	checkPiston
	checkSculk
)

func (l *level) surveyCharges() {
	if l.b.hot&(Hearings|Noises|Updates) != 0 {
		return
	}
	for _, d := range l.seething {
		if !l.atWork(d) || !l.b.active(l.Level, d.at.Chunk()) || !l.ends.Holds(d.at) {
			continue
		}
		for _, c := range d.charges {
			if c.wait == 0 {
				l.askRegion(c.at, l.get(c.at), checkSculk, 2)
			}
		}
	}
}

func (l *level) surveyPistons() {
	if l.b.hot&(Currents|Updates) != 0 {
		return
	}
	a := &l.b.survey
	for _, e := range l.events {
		if e.a != pistonExtends {
			continue
		}
		s := l.get(e.at)
		if k := l.kind(s); k.id != e.id || !k.is(pistonBase) {
			continue
		}
		n := len(a.jobs)
		// At most pushLimit blocks move. Include the first obstruction
		// beyond the line and the side reads of sticky blocks.
		l.askRegion(e.at, s, checkPiston, pushLimit+2)
		if len(a.jobs) != n {
			a.jobs[n].value = int32(len(a.strokes))
			a.strokes = append(a.strokes, stroke{})
		}
	}
}

func conduitPhase(n int64) int64 {
	if n %= conduitEvery; n < 0 {
		n += conduitEvery
	}
	return n
}

func (l *level) surveyEntities() {
	if l.settings.StillEntities || l.b.hot&(Works|Updates) != 0 {
		return
	}
	scan := func(slots []int, what query, radius int32) {
		for _, i := range slots {
			p := l.tickers[i].at
			if l.ends.Holds(p) && l.b.active(l.Level, p.Chunk()) {
				l.askRegion(p, l.get(p), what, radius)
			}
		}
	}
	if l.world.Time%beaconEvery == 0 {
		scan(l.turns.beacons, checkBeacon, beaconLayers)
	}
	if a := l.turns.conduits; a != nil {
		scan(a[conduitPhase(l.world.Time)], checkConduit, 2)
	}
}

func (b *Blocks) surveyPlants() {
	if b.hot&Updates != 0 {
		return
	}
	n := 0
	for i := range b.picks {
		n += len(b.picks[i].list)
	}
	if n < 32 {
		return
	}
	for _, mine := range b.picks {
		for _, c := range mine.chunks {
			l := b.levels[c.level]
			if l == nil {
				continue
			}
			for _, p := range mine.list[c.from:c.to] {
				if p.kind != pickBlock {
					continue
				}
				switch l.kind(p.state).fieldRead {
				case checkCrop:
					l.askRegion(p.at, p.state, checkCrop, 1)
				case checkWater:
					if l.settings.WetFarm == 1 && l.settings.DryFarm == 1 {
						l.askRegion(p.at, p.state, checkWater, waterReach)
					}
				}
			}
		}
	}
}

func (l *level) surveyBlocks() {
	// Checking six neighbours is cheap. Only batch substantial runs.
	if l.b.hot&Updates != 0 || min(l.world.BlockTicks.Len(), l.settings.BlockTicks) < 1024 {
		return
	}
	var fireChecked, spread bool
	l.world.BlockTicks.Preview(l.settings.BlockTicks, l.ticks, func(_ *world.Column, t world.ScheduledTick) {
		p := t.Pos
		if uint(t.Target) >= uint(len(l.b.kinds)) {
			return
		}
		k := &l.b.kinds[t.Target]
		if k.tickRead == noQuery || k.tick == nil {
			return
		}
		radius := int32(1)
		if k.tickRead == checkFire {
			if !fireChecked {
				fireChecked, spread = true, l.rule("minecraft:fire_spread_radius_around_player") < 0
			}
			if !spread {
				return
			}
			radius = 2
		}
		l.askRegion(p, k.base, k.tickRead, radius)
	})
}

func (l *level) surveyFluids() {
	if l.b.hot&(Levels|Updates) != 0 || min(l.world.FluidTicks.Len(), l.settings.FluidTicks) < 16 {
		return
	}
	l.liquids = [block.Lava + 1]nature{}
	l.world.FluidTicks.Preview(l.settings.FluidTicks, l.ticks, func(c *world.Column, t world.ScheduledTick) {
		p := t.Pos
		s := c.Get(p.X, p.Y, p.Z)
		if f := l.b.table.Fluid(s); f.Fluid != t.Target || f.Amount == 0 {
			return
		}
		kind := l.b.table.Liquid(s)
		if kind == block.Dry {
			return
		}
		if l.liquids[kind].liquid == block.Dry {
			l.liquids[kind] = l.nature(kind)
		}
		l.askRegion(p, s, checkFluid, int32(l.liquids[kind].search)+1)
	})
}

// compute reads only world state and the rules captured on the tick
// goroutine. No listener, random source or shared scratch space here.
func (j *job) compute(l *level, f *flow) {
	switch j.kind {
	case checkLeaves, checkScaffold, checkCoral, checkFire:
		// The queue names a block, not its state. Read the latter on
		// the worker, after the region has been assigned.
		s := l.get(j.at)
		if l.kind(s) != l.kind(j.state) {
			j.kind = noQuery
			return
		}
		j.state = s
	}
	switch j.kind {
	case checkFire:
		for i, d := range &fireSpots {
			if _, fuel := l.fireFuel(block.Add(j.at, d.X, d.Y, d.Z)); fuel != 0 {
				j.spots |= 1 << i
			}
		}
	case checkSculk:
		for i := range 27 {
			if _, open, hungry := l.sculkStep(j.at, i); open {
				j.value |= 1 << i
				if hungry {
					j.spots |= 1 << i
				}
			}
		}
	case checkPiston:
		r := &l.b.survey.strokes[j.value]
		r.push, r.breaks, r.ok = l.pushed(j.at, l.b.table.Facing(j.state), true)
	case checkBeacon:
		if l.beamed(j.at) {
			j.value = l.pyramid(j.at)
		}
	case checkConduit:
		j.value = l.conduitFrame(j.at)
	case checkCrop:
		j.value = int32(25/l.fertility(j.at, j.state)) + 1
	case checkWater:
		if at, ok := l.waterFor(j.at); ok {
			j.water, j.value = at, 1
		}
	case checkLeaves:
		j.value = int32(l.b.table.With(j.state, block.Distance, l.leafDistance(j.at)))
	case checkScaffold:
		j.value = int32(l.scaffoldDistance(j.at))
	case checkCoral:
		if !l.wetCoral(j.at, j.state) {
			j.value = 1
		}
	case checkFluid:
		n := &l.liquids[l.b.table.Liquid(j.state)]
		next := j.state
		if !l.b.table.Fluid(next).Source && l.kind(next).is(liquid) {
			next = l.levelAt(j.at, next, n)
		}
		j.value = int32(next)
		if next == j.state {
			j.route = f.route(l, j.at, next, n)
		}
	}
}
