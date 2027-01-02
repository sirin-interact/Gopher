package blocks

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A survey is the read-only part of a turn. Workers own disjoint
// components. The tick goroutine still takes the real turns in order,
// including all random draws, events, queue operations and block changes.
// A preceding turn can invalidate a result, even in another dimension.
type survey struct {
	at      register // region X, dimension, region Z
	regions []region
	jobs    []job
	parts   []component
	flows   []flow // private search buffers by batch
	strokes []stroke
}

// The 16 chunks of a tick region are vertices. Each job joins the chunks
// it reads. Every vertex of a component keeps the same membership mask.
type region struct {
	l       *level
	columns [16]*world.Column
	revs    [16]uint32 // expected revisions after our own writes
	written [16]uint64 // touched heights modulo 64, one mask per column
	joins   [16]uint16
	heads   [16]int32 // one-based job numbers
	used    uint16
}

type component struct {
	region int32
	chunks uint16
}

type job struct {
	at     pos
	region int32
	next   int32
	reads  uint16
	state  state
	kind   query
	value  int32
	spots  uint64 // possible spread of fire or preferred directions of sculk
	route  route
	water  pos // one water block within reach of farmland
}

// surveyed uses the engine's normal worker budget and barrier. As with
// tick.Resting, a frozen tick skips both parts.
type surveyed struct {
	system
	b      *Blocks
	gather func(*Blocks)
}

func perLevel(f func(*level)) func(*Blocks) { return func(b *Blocks) { b.each(f) } }

func (s surveyed) Items(t *tick.Tick) int {
	a := &s.b.survey
	if t.Still || len(a.flows) < 2 {
		return 0
	}
	s.gather(s.b)
	if len(a.jobs) >= 16 {
		a.split()
	}
	if len(a.parts) < 2 {
		a.clear()
	}
	return a.batches()
}

// Limit the number of simultaneous searches. A small pond spread over
// many columns should not wake the entire pool. Interleave components
// so that neighbouring heavy regions need not wait on the same worker.
const maxSearches = 8

func (a *survey) batches() int {
	return min(len(a.parts), len(a.flows), maxSearches, max(2, len(a.jobs)/64))
}

func (s surveyed) Ahead(_ *tick.Tick, _, item int) {
	a := &s.b.survey
	flow := &a.flows[item]
	n := a.batches()
	for k := item; k < len(a.parts); k += n {
		part := a.parts[k]
		r := &a.regions[part.region]
		for mask := part.chunks; mask != 0; mask &= mask - 1 {
			for i := r.heads[bits.TrailingZeros16(mask)]; i != 0; {
				j := &a.jobs[i-1]
				j.compute(r.l, flow)
				i = j.next
			}
		}
	}
}

func (s surveyed) Run(t *tick.Tick) {
	if !t.Still {
		s.system.Run(t)
		s.b.survey.clear()
	}
}

func (a *survey) clear() {
	if len(a.regions) == 0 {
		return
	}
	for i := range a.regions {
		if l := a.regions[i].l; l.planned.len != 0 {
			l.planned.clear()
		}
	}
	clear(a.regions)
	clear(a.strokes)
	a.strokes = a.strokes[:0]
	a.at.clear()
	a.regions, a.jobs, a.parts = a.regions[:0], a.jobs[:0], a.parts[:0]
}

func (a *survey) split() {
	for i := range a.regions {
		r := &a.regions[i]
		for rest := r.used; rest != 0; {
			mask := r.joins[bits.TrailingZeros16(rest)]
			a.parts = append(a.parts, component{int32(i), mask})
			rest &^= mask
		}
	}
}

const regionSide = 1 << tick.RegionShift

func (l *level) regionKey(at geom.ChunkPos) pos {
	return pos{X: at.X >> tick.RegionShift, Y: int32(l.Index), Z: at.Z >> tick.RegionShift}
}

func regionSlot(x, z int32) int32 {
	return (z&(regionSide-1))*regionSide + x&(regionSide-1)
}

// askRegion leaves a turn on the tick goroutine if any read could cross a
// region edge or touch an unloaded chunk. Vertical reads stay in a column.
func (l *level) askRegion(p pos, s state, what query, radius int32) {
	first := geom.ChunkPos{X: (p.X - radius) >> 4, Z: (p.Z - radius) >> 4}
	last := geom.ChunkPos{X: (p.X + radius) >> 4, Z: (p.Z + radius) >> 4}
	key := l.regionKey(first)
	if key.X != last.X>>tick.RegionShift || key.Z != last.Z>>tick.RegionShift || l.fits {
		return
	}
	a := &l.b.survey
	// Scheduled ticks are previewed a column at a time. Reuse the
	// preceding job's component for more reads confined to that column.
	if first == last && len(a.jobs) != 0 {
		prev := &a.jobs[len(a.jobs)-1]
		if prev.reads&(prev.reads-1) == 0 && prev.at.Chunk() == first && a.regions[prev.region].l == l {
			a.queue(prev.region, prev.reads, p, s, what)
			return
		}
	}
	i := a.at.find(key)
	if i < 0 {
		i = int32(len(a.regions))
		a.at.add(key, i)
		a.regions = append(a.regions, region{l: l})
	}
	r := &a.regions[i]
	if first == last {
		slot := regionSlot(first.X, first.Z)
		bit := uint16(1) << slot
		if r.used&bit != 0 {
			a.queue(i, bit, p, s, what)
			return
		}
	}
	var reads, joined uint16
	for z := first.Z; z <= last.Z; z++ {
		for x := first.X; x <= last.X; x++ {
			slot := regionSlot(x, z)
			if r.columns[slot] == nil {
				c := l.world.Column(geom.ChunkPos{X: x, Z: z})
				if c == nil || c.Status != world.Full {
					return
				}
				r.columns[slot], r.revs[slot] = c, c.Rev
			}
			reads |= 1 << slot
			joined |= r.joins[slot]
		}
	}
	if !a.queue(i, reads, p, s, what) {
		return
	}
	for mask := joined | reads; mask != 0; mask &= mask - 1 {
		r.joins[bits.TrailingZeros16(mask)] = joined | reads
	}
	r.used |= reads
}

func (a *survey) queue(i int32, reads uint16, p pos, s state, what query) bool {
	r := &a.regions[i]
	if !r.l.planned.add(p, int32(len(a.jobs))) {
		return false
	}
	slot := bits.TrailingZeros16(reads)
	a.jobs = append(a.jobs, job{at: p, region: i, next: r.heads[slot], reads: reads, state: s, kind: what})
	r.heads[slot] = int32(len(a.jobs))
	return true
}

func (l *level) surveyed(p pos, s state, what query) *job {
	j := l.plannedAt(p)
	if j == nil || j.kind != what || j.state != s {
		return nil
	}
	return j
}

func (l *level) plannedAt(p pos) *job {
	i := l.planned.find(p)
	if i < 0 {
		return nil
	}
	j := &l.b.survey.jobs[i]
	if !l.valid(j) {
		return nil
	}
	return j
}

// A successful change through put advances the column revision once.
// Count only these changes. A direct write, for instance by a listener,
// leaves the revision ahead of our count and invalidates the entire column.
func (l *level) wrote(p pos) {
	a := &l.b.survey
	at := p.Chunk()
	i := a.at.find(l.regionKey(at))
	if i < 0 {
		return
	}
	r := &a.regions[i]
	k := regionSlot(at.X, at.Z)
	r.revs[k]++
	r.written[k] |= 1 << (p.Y & 63)
}

func (j *job) overlaps(written uint64) bool {
	switch j.kind {
	case checkFluid:
		// What falls asks for the ground of the place where it lands.
		return written&bits.RotateLeft64(15, int(j.at.Y)-2) != 0
	case checkScaffold, checkCoral, checkCrop, checkWater:
		// These read at most one block above or below. Heights 64
		// apart can alias, which only leads to another check.
		return written&bits.RotateLeft64(7, int(j.at.Y)-1) != 0
	}
	return true
}

func (l *level) valid(j *job) bool {
	r := &l.b.survey.regions[j.region]
	for mask := j.reads; mask != 0; mask &= mask - 1 {
		k := bits.TrailingZeros16(mask)
		if c := r.columns[k]; c.Dim == nil || c.Rev != r.revs[k] || c.Status != world.Full {
			return false
		}
		if r.written[k] != 0 && j.overlaps(r.written[k]) {
			return false
		}
	}
	return true
}
