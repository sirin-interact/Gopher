package blocks

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type operation uint8

const (
	leafState operation = iota + 1
	torchInput
	lampInput
	repeaterInput
	comparatorInput
	scaffoldSupport
	fluidPath
	cropChance
	farmWater
	pistonStroke
	pistonReturn
	beaconLayersAt
	conduitSize
	vibrationStep
	machineHeat
	cagePlayer
	hopperVisitors
)

// Horizontal read bounds include indirect reads: a signal can pass through
// a solid block to a wire whose shape in turn depends on its neighbours.
var operations = [...]struct {
	reach     int32
	listeners Frequent
}{
	leafState:       {1, Updates},
	torchInput:      {3, Updates | Currents},
	lampInput:       {3, Updates | Currents},
	repeaterInput:   {3, Updates | Currents},
	comparatorInput: {3, Updates | Currents},
	scaffoldSupport: {1, Updates},
	fluidPath:       {farthestHole + 1, Updates | Levels | Flows},
	cropChance:      {1, Updates | Growths},
	farmWater:       {waterReach, Updates | Growths},
	pistonStroke:    {pushLimit + 2, Updates | Currents | Pistons},
	pistonReturn:    {3, Updates | Currents | Pistons},
	beaconLayersAt:  {beaconLayers, Beacons},
	conduitSize:     {2, 0},
	vibrationStep:   {0, Noises | Hearings},
	machineHeat:     {0, Works | Transfers | Searches | Offers},
	cagePlayer:      {0, 0}, // only the frozen player list, no neighbouring blocks
	hopperVisitors:  {visitorReach, Transfers | Searches | Offers},
}

type calculation struct {
	at               pos
	state            state
	op               operation
	yes              bool
	mask             uint16
	area, next, link int32
	value            int32 // scalar result or index of a path, piston stroke or vibration
}

func (b *Blocks) prepareBlocks() {
	b.each(func(l *level) {
		l.world.BlockTicks.Preview(l.settings.BlockTicks, l.ticks, func(t world.ScheduledTick) {
			if uint(t.Target) >= uint(len(b.kinds)) {
				return
			}
			if op := b.kinds[t.Target].scheduled; op != 0 {
				if j := b.plan.add(l, t.Pos, 0, op); j != nil {
					// Let the worker fetch the actual state.
					j.value = int32(t.Target)
				}
			}
		})
	})
}

func (b *Blocks) prepareFluids() {
	if b.hot&operations[fluidPath].listeners != 0 {
		return
	}
	b.each(func(l *level) {
		var water, lava nature
		l.world.FluidTicks.Preview(l.settings.FluidTicks, l.ticks, func(t world.ScheduledTick) {
			s := l.get(t.Pos)
			if f := b.table.Fluid(s); f.Fluid != t.Target || f.Amount == 0 {
				return
			}
			if j := b.plan.add(l, t.Pos, s, fluidPath); j != nil {
				liquid := b.table.Liquid(s)
				n := &water
				if liquid == block.Lava {
					n = &lava
				}
				if n.delay == 0 {
					*n = l.nature(liquid) // rules and clocks belong to the tick goroutine
				}
				j.value = int32(len(b.plan.paths))
				b.plan.paths = append(b.plan.paths, route{nature: *n})
			}
		})
	})
}

func (b *Blocks) preparePicks() {
	for w := range b.picks {
		mine := &b.picks[w]
		for _, c := range mine.chunks {
			l := b.levels[c.level]
			if l == nil {
				continue
			}
			for _, p := range mine.list[c.from:c.to] {
				if p.kind == pickBlock {
					if op := l.kind(p.state).picked; op != 0 {
						b.plan.add(l, p.at, p.state, op)
					}
				}
			}
		}
	}
}

func (b *Blocks) prepareEvents() {
	if b.hot&operations[pistonStroke].listeners != 0 {
		return
	}
	b.each(func(l *level) {
		for _, e := range l.events {
			if !b.kinds[e.id].is(pistonBase) {
				continue
			}
			s := l.get(e.at)
			if b.table.Block(s) != e.id {
				continue
			}
			if e.a == pistonExtends {
				if j := b.plan.add(l, e.at, s, pistonStroke); j != nil {
					j.value = int32(len(b.plan.strokes))
					b.plan.strokes = append(b.plan.strokes, stroke{})
				}
			} else {
				b.plan.add(l, e.at, s, pistonReturn)
			}
		}
	})
}

func (a *turns) mayPlan(t *ticker) {
	switch d := t.entity.Data.(type) {
	case *beacon, *conduit, *spawner:
	case *Storage:
		if _, ok := d.Machine.(heated); !ok {
			return
		}
	default:
		return
	}
	for len(a.plannable) <= t.slot/64 {
		a.plannable = append(a.plannable, 0)
	}
	a.plannable[t.slot/64] |= 1 << (t.slot % 64)
}

func (b *Blocks) prepareTurns() {
	b.each(func(l *level) {
		if l.settings.StillEntities {
			return
		}
		a := &l.turns
		if len(a.visits.sections) > 0 && b.hot&operations[hopperVisitors].listeners == 0 && l.space.Beings.Len() > 0 {
			for s := range a.visits.sections {
				if j := b.plan.add(l, middleOfSection(s), 0, hopperVisitors); j != nil {
					j.value = int32(len(b.plan.found))
					if n := len(b.plan.found); n < cap(b.plan.found) {
						b.plan.found = b.plan.found[:n+1]
					} else {
						b.plan.found = append(b.plan.found, encounters{})
					}
				}
			}
		}
		if len(a.plannable) == 0 {
			return
		}
		for i, word := range a.plannable {
			for m := word & a.active[i]; m != 0; m &= m - 1 {
				l.prepareTurn(a.order[i*64+bits.TrailingZeros64(m)])
			}
		}
		for _, t := range a.wheel[l.world.Time&(sureEvery-1)] {
			if i := t.slot / 64; i < len(a.plannable) && a.plannable[i]&(1<<(t.slot%64)) != 0 {
				l.prepareTurn(t)
			}
		}
	})
}

func (l *level) prepareTurn(t *ticker) {
	var op operation
	switch d := t.entity.Data.(type) {
	case *spawner:
		every := int64(l.settings.CageEvery)
		turn := l.world.Time + int64(t.at.X) + int64(t.at.Z)
		if every <= 0 || turn%every != 0 || d.looked && every == 1 && turn%cageLooks != 0 || d.Empty() {
			return
		}
		if _, ok := l.b.env.Beings.(locator); ok && l.ends.Holds(t.at) && l.active(t.column) {
			if j := l.b.plan.add(l, t.at, t.column.StateAt(int(t.section), int(t.cell)), cagePlayer); j != nil {
				j.value = d.Players
			}
		}
		return
	case *Storage:
		m, ok := d.Machine.(heated)
		if !ok || l.b.hot&operations[machineHeat].listeners != 0 || !l.ends.Holds(t.at) || !l.active(t.column) {
			return
		}
		p := &l.b.plan
		n := len(p.heat)
		p.heat = append(p.heat, container.Heat{})
		if m.SampleHeat(&p.heat[n]) {
			if j := p.add(l, t.at, t.column.StateAt(int(t.section), int(t.cell)), machineHeat); j != nil {
				j.value = int32(n)
				return
			}
		}
		p.heat[n] = container.Heat{}
		p.heat = p.heat[:n]
		return
	case *beacon:
		if l.world.Time%beaconEvery == 0 {
			op = beaconLayersAt
		}
	case *conduit:
		if (l.world.Time+int64(t.at.X)+int64(t.at.Z))%conduitEvery == 0 {
			op = conduitSize
		}
	}
	if op != 0 && l.ends.Holds(t.at) && l.active(t.column) {
		l.b.plan.add(l, t.at, t.column.StateAt(int(t.section), int(t.cell)), op)
	}
}

func (b *Blocks) prepareVibrations() {
	if b.hot&operations[vibrationStep].listeners != 0 {
		return
	}
	b.each(func(l *level) {
		for _, e := range l.stirred {
			if d, ok := e.entity.Data.(*sculk); ok && l.ends.Holds(e.at) && b.active(l.Level, e.at.Chunk()) {
				if j := b.plan.add(l, e.at, 0, vibrationStep); j != nil {
					j.value = int32(len(b.plan.trips))
					b.plan.trips = append(b.plan.trips, travel{heard: d.heard, comes: d.comes, left: d.left, now: l.world.Time})
				}
			}
		}
	})
}

func (j *calculation) compute(l *level) {
	l.blind = false
	switch j.op {
	case leafState, torchInput, lampInput, repeaterInput, comparatorInput, scaffoldSupport:
		j.state = l.get(j.at)
		if int32(l.b.table.Block(j.state)) != j.value {
			j.op = 0
			return
		}
	}
	p, s := j.at, j.state
	switch j.op {
	case leafState:
		j.value = int32(l.b.table.With(s, block.Distance, l.leafDistance(p)))
	case torchInput:
		j.yes = l.torchFed(p, s)
	case lampInput:
		j.yes = l.powered(p)
	case repeaterInput:
		if l.locked(p, s) {
			j.value = -1
		} else {
			j.value = int32(l.inputOf(p, s))
		}
	case comparatorInput:
		x := l.compare(p, s)
		j.yes, j.value = x.on, int32(x.result)
	case scaffoldSupport:
		j.value = int32(l.scaffoldDistance(p))
	case fluidPath:
		l.b.plan.paths[j.value].calculate(l, p, s)
	case cropChance:
		j.value = int32(25/l.fertility(p, s)) + 1
	case farmWater:
		j.yes = l.watered(p)
	case pistonStroke:
		facing := l.b.table.Facing(s)
		if j.yes = l.pistonFed(p, facing); j.yes && !l.blind {
			m := &l.b.plan.strokes[j.value]
			m.push, m.breaks, m.ok = l.pushed(p, facing, true)
		}
	case pistonReturn:
		j.yes = l.pistonFed(p, l.b.table.Facing(s))
	case beaconLayersAt:
		if l.beamed(p) {
			j.value = l.pyramid(p)
		}
	case conduitSize:
		j.value = l.conduitFrame(p)
	case vibrationStep:
		l.b.plan.trips[j.value].advance(l.b, p)
	case machineHeat:
		l.b.plan.heat[j.value].Compute()
	case cagePlayer:
		j.value = int32(l.b.env.Beings.(locator).FindPlayerNear(l.Level, block.Middle(p), float64(j.value)))
	case hopperVisitors:
		l.b.plan.found[j.value].find(l.b.plan.areas[j.area].l, p)
	}
	if l.blind {
		j.op = 0
	}
}
