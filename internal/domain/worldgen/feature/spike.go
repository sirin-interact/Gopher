package feature

// Measured with src/measure/sto_sp1.py to sto_sp16.py of the oracle (the whole rule is in sto_splib.py): 5,440 places on flat ground, on hills of all heights, among 28
// kinds of blocks, with other blocks as the spike, at both ends of the world and in the nether, all the same block by block and in how many numbers they take.
// Of 20 other readings of a single step each misses some. not measured: predicates that ask about other places than the one that is to be taken.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["spike"] = (*Book).spike }

// spike is a tip that is widest in its middle, with a stem that goes deep into the ground.
type spike struct {
	on    predicate
	over  *Set // what gives way: air, the blocks of can_replace and those of the spike itself
	air   *Set
	block State
}

// spikeLowest is the height that no stem reaches, in every dimension.
const spikeLowest = 50

// spikeLevels are the levels of a spike from its middle upwards, by height and width.
var spikeLevels = func() (all [4][3][]spikeLevel) {
	for i := range all {
		for k := range all[i] {
			all[i][k] = makeSpikeLevels(7+i, 1+k)
		}
	}
	return all
}()

// spikeLevel is one level. Its cells come in the order in which their numbers are drawn.
type spikeLevel struct {
	cells []spikeCell
	twice bool // it is there above the middle and below it
}

type spikeCell struct {
	x, z int8
	edge bool // it is left out one time in four
}

func makeSpikeLevels(tall, wide int) []spikeLevel {
	l := make([]spikeLevel, tall)
	for i := range l {
		// A level reaches as far as the width that is left, rounded up.
		left := float64(wide) * float64(tall-i) / float64(tall)
		reach := (wide*(tall-i) + tall - 1) / tall
		l[i].twice = reach > 1
		for x := -reach; x <= reach; x++ {
			for z := -reach; z <= reach; z++ {
				u, v := float64(max(x, -x))-0.25, float64(max(z, -z))-0.25
				if x|z == 0 || u*u+v*v <= left*left {
					l[i].cells = append(l[i].cells, spikeCell{int8(x), int8(z), max(x, -x, z, -z) == reach})
				}
			}
		}
	}
	return l
}

func (b *Book) spike(o *object) (Feature, error) {
	s := &spike{on: b.predicateOf(o, "can_place_on", nil), block: b.stateOf(o, "state")}
	over := b.predicateOf(o, "can_replace", nil)
	if o.err != nil {
		return nil, o.end()
	}
	var heights *heightRange
	if s.over = b.statesWhere(over, true, &heights); s.over == nil || heights != nil {
		return nil, fmt.Errorf("spike: can_replace with this predicate: %w", ErrUnsupported)
	}
	s.air = b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
	both := func(p, q uint64) uint64 { return p | q }
	s.over = b.merge(b.merge(s.over, s.air, both), b.Only(s.block), both)
	return s, o.end()
}

func (s *spike) Place(a *Area, r random.Source, x, y, z int32) bool {
	for y > a.Bottom+2 && s.air.Has(a.Get(x, y, z)) {
		y--
	}
	if !s.on.test(a, x, y, z) {
		return false
	}
	y += r.IntN(4) // where it is widest
	tall := r.IntN(4)
	wide := (7+tall)/4 + r.IntN(2)
	if wide > 1 && r.IntN(60) == 0 {
		y += 10 + r.IntN(30)
	}
	for i, l := range spikeLevels[tall][wide-1] {
		for _, c := range l.cells {
			if c.edge && r.Float() >= 0.75 {
				continue
			}
			s.put(a, x+int32(c.x), y+int32(i), z+int32(c.z))
			if l.twice {
				s.put(a, x+int32(c.x), y-int32(i), z+int32(c.z))
			}
		}
	}
	reach := min(wide-1, 1)
	for dx := -reach; dx <= reach; dx++ {
		for dz := -reach; dz <= reach; dz++ {
			left := int32(50)
			if dx != 0 && dz != 0 {
				left = r.IntN(5)
			}
			for h := y - 1; h > spikeLowest && s.put(a, x+dx, h, z+dz); h-- {
				if left--; left <= 0 { // a gap, and then some blocks more
					h -= 1 + r.IntN(5)
					left = r.IntN(5)
				}
			}
		}
	}
	return true
}

// put puts a block where something gives way, and reports whether it did. Above and below the world it does.
func (s *spike) put(a *Area, x, y, z int32) bool {
	c := a.chunk(x, z)
	if c == nil || y < a.Bottom || y >= a.Top {
		return true
	}
	at := &c.States[(y-a.Bottom)<<8|z&15<<4|x&15]
	was := *at
	if !s.over.Has(was) {
		return false
	}
	if a.counts(was) == a.counts(s.block) && !a.Tall[was] {
		*at = s.block // as in the ground, where no map and nothing that a block holds changes
	} else {
		a.Set(x, y, z, s.block)
	}
	return true
}
