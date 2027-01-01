package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// signal is what redstone has to know about a state. The power of nearly all blocks depends on nothing else.
type signal struct {
	weak, strong uint32 // the power toward each side, four bits for each
	// frame is the first state of the block that holds and leads wires like this one. For a wire, states with the same frame differ in nothing but
	// their power.
	frame state
	about signalTraits
}

type signalTraits uint8

const (
	conducts signalTraits = 1 << iota // passes on strong power
	threads                           // a wire. Whether it gives its power to a side depends on where it should go
	keeps                             // a comparator, whose power is in its block entity
	restless                          // something else whose power is there

	uncertain = threads | keeps | restless // weak and strong only tell at which sides there may be power
)

const everySide = 0x111111

// atSide returns the power at a side.
func atSide(power uint32, side face) int { return int(power >> (4 * side) & fullPower) }

func (b *Blocks) learnSignals() {
	b.signals = make([]signal, len(b.data.States))
	alone, t := &level{b: b}, b.table
	give := func(power func(*level, pos, state, face) int, s state) (n uint32) {
		if power != nil {
			for side := geom.Down; side <= geom.East; side++ {
				n |= uint32(power(alone, pos{}, s, side)) << (4 * side)
			}
		}
		return n
	}
	for i := range b.data.Blocks {
		first, k := b.data.Blocks[i].First, &b.kinds[i]
		for s := first; s < first+b.data.Blocks[i].Count(); s++ {
			x := &b.signals[s]
			if t.Any(s, registry.Conducts) {
				x.about |= conducts
			}
			switch {
			case k.is(wire):
				x.about |= threads
				x.weak = everySide * uint32(t.Get(s, block.Power))
				x.strong, x.frame = x.weak, t.With(s, block.Power, 0)
				continue
			case k.is(comparator):
				x.about |= keeps
				if t.Is(s, block.Powered) {
					x.weak = fullPower << (4 * block.Opposite(t.Facing(s)))
					x.strong = x.weak
				}
			case k.stores:
				x.about |= restless
				x.weak, x.strong = everySide*fullPower, everySide*fullPower
			default:
				x.weak, x.strong = give(k.power, s), give(k.strong, s)
			}
			for x.frame = first; x.frame < s && !b.alike(x.frame, s); {
				x.frame++
			}
		}
	}
}

// alike reports whether two states of a block are the same for wires but for their power.
func (b *Blocks) alike(x, y state) bool {
	p, q := b.table.Info(x), b.table.Info(y)
	return p.Flags == q.Flags && p.Sturdy == q.Sturdy && p.Fluid == q.Fluid && b.table.Facing(x) == b.table.Facing(y)
}

// ask returns the power of a block that depends on more than its state.
func (l *level) ask(p pos, s state, side face, strong bool) int {
	if l.reading && l.b.signals[s].about&(keeps|restless) != 0 {
		l.blind = true // the output depends on mutable block entity data
		return 0
	}
	k := l.kind(s)
	give := k.power
	if strong {
		give = k.strong
	}
	if give == nil {
		return 0
	}
	l.leans |= l.b.signals[s].about
	return give(l, p, s, side)
}

// weak returns the power the block at p gives to its neighbour at a side, passing on what a solid block receives.
func (l *level) weak(p pos, side face) int {
	s := l.get(p)
	x := &l.b.signals[s]
	n := atSide(x.weak, side)
	if n > 0 && x.about&uncertain != 0 {
		n = l.ask(p, s, side, false)
	}
	if n < fullPower && x.about&conducts != 0 {
		n = max(n, l.charge(p))
	}
	return n
}

// strong returns the power that also gets through a solid block at the side.
func (l *level) strong(p pos, side face) int {
	s := l.get(p)
	x := &l.b.signals[s]
	n := atSide(x.strong, side)
	if n > 0 && x.about&uncertain != 0 {
		n = l.ask(p, s, side, true)
	}
	return n
}
