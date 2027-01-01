package blocks

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Entries keep their registration order even when they sleep. A set bit
// means a real turn or a check that must be made every tick (for example
// a hopper watching for a passing cart). The rest are on the wheel.
type turns struct {
	order     []*ticker
	retired   []*ticker
	active    []uint64
	plannable []uint64 // block types with a calculation for workers
	wheel     [sureEvery][]*ticker
	cursor    int // one past the current turn, zero outside the loop
	last      int64
	phase     uint8
	searching bool
	visits    visits
	cooling   map[*world.Column]*hopperClock
	spare     []*hopperClock
	running   bool
}

type ticker struct {
	at            pos
	entity        blockEntity
	column        *world.Column
	section, cell uint16
	slot          int
	phase         uint8 // stagger the periodic checks independently of compaction
	bucket        uint8 // wheel index plus one, zero when active
	index         int   // in the bucket
	gone          bool
	clock         *hopperClock
	nap
}

// Short-lived block entities such as moving pistons can reuse a ticker.
// A callback may replace the very ticker that is still on the stack, or
// one that workers have listed for a visitor check. Wait for both to end.
func (a *turns) take() *ticker {
	if n := len(a.retired); n != 0 && !a.running && !a.visits.watching {
		t := a.retired[n-1]
		a.retired[n-1] = nil
		a.retired = a.retired[:n-1]
		return t
	}
	return new(ticker)
}

func (l *level) startTicker(e blockEntity) {
	if l.tickers[e] != nil || !l.inside(e.Pos) {
		return
	}
	if l.tickers == nil {
		l.tickers = make(map[blockEntity]*ticker)
	}
	a := &l.turns
	p, y := e.Pos, e.Pos.Y-l.Dim.MinY
	t := a.take()
	t.at, t.entity, t.column = p, e, l.world.Column(p.Chunk())
	t.section, t.cell = uint16(y>>4+1), uint16(y&15<<8|p.Z&15<<4|p.X&15)
	t.slot, t.phase, t.gone = len(a.order), a.phase, false
	a.phase = (a.phase + 1) % sureEvery
	l.tickers[e] = t
	a.order = append(a.order, t)
	if t.slot%64 == 0 {
		a.active = append(a.active, 0)
	}
	a.active[t.slot/64] |= 1 << (t.slot % 64)
	a.mayPlan(t)
}

// stopTicker runs even when the chunk is unloaded inside a plugin call
// made by this very ticker. Nothing may access its sections afterwards.
func (l *level) stopTicker(e blockEntity) {
	if t := l.tickers[e]; t != nil {
		delete(l.tickers, e)
		l.sleepers.remove(t)
		a := &l.turns
		if t.bucket != 0 {
			a.unpark(t)
		}
		a.active[t.slot/64] &^= 1 << (t.slot % 64)
		if i := t.slot / 64; i < len(a.plannable) {
			a.plannable[i] &^= 1 << (t.slot % 64)
		}
		a.order[t.slot] = nil
		*t = ticker{gone: true}
		// Keep at most a layer of one chunk after a large unload.
		if len(a.retired) < 16*16 {
			a.retired = append(a.retired, t)
		}
	}
}

// compact is only needed after substantial churn. No turn is in progress.
func (a *turns) compact() {
	clear(a.active)
	a.plannable = a.plannable[:0]
	n := 0
	for _, t := range a.order {
		if t != nil {
			a.order[n], t.slot = t, n
			a.mayPlan(t)
			if t.bucket == 0 {
				a.active[n/64] |= 1 << (n % 64)
			}
			n++
		}
	}
	clear(a.order[n:])
	a.order, a.active = a.order[:n], a.active[:(n+63)/64]
}

// park schedules the earlier of the block's own check and its periodic
// safety check. No alarm can be more than one revolution away.
func (a *turns) park(t *ticker, now int64) {
	at := now + sureEvery - ((now + int64(t.phase)) & (sureEvery - 1))
	switch {
	case t.store == nil:
		if t.resume <= now {
			return
		}
		at = min(at, t.resume)
	case a.searching:
		return
	case t.period != 0:
		if t.store.cooldown <= 1 {
			return
		}
		a.countDown(t)
		at = min(at, now+int64(t.store.cooldown))
	default:
		if t.views != 0 && !a.visits.add(t) {
			return
		}
	}
	i := uint8(at & (sureEvery - 1))
	t.bucket, t.index = i+1, len(a.wheel[i])
	a.wheel[i] = append(a.wheel[i], t)
	a.active[t.slot/64] &^= 1 << (t.slot % 64)
}

func (a *turns) resume(t *ticker) {
	if t.clock != nil {
		a.stopCounting(t)
	} else if t.views != 0 {
		a.visits.remove(t)
	}
	t.bucket = 0
	a.active[t.slot/64] |= 1 << (t.slot % 64)
}

func (a *turns) unpark(t *ticker) {
	list := a.wheel[t.bucket-1]
	last := len(list) - 1
	list[t.index] = list[last]
	list[t.index].index = t.index
	list[last] = nil
	a.wheel[t.bucket-1] = list[:last]
	a.resume(t)
}

func (a *turns) due(i int) {
	list := a.wheel[i]
	for _, t := range list {
		a.resume(t)
	}
	clear(list)
	a.wheel[i] = list[:0]
}

func (l *level) beginTurns() {
	a := &l.turns
	if len(a.order) > 2*len(l.tickers)+64 {
		a.compact()
	}
	now, searching := l.world.Time, l.b.hot&Searches != 0
	if now != a.last+1 || searching && !a.searching {
		// Recheck the deadlines when time jumps in either direction.
		// A new search listener can supply a container to any hopper.
		for i := range a.wheel {
			a.due(i)
		}
	} else {
		a.due(int(now & (sureEvery - 1)))
	}
	a.searching = searching
	a.running = true
	for col, c := range a.cooling {
		if c.active = l.active(col); c.active {
			c.turns++
			c.previous, c.last = c.last, now
		}
	}
	l.lookForVisitors()
}

// next reads the live bits after every turn: an earlier hopper can wake a
// later one in this tick, but cannot give an earlier one a second turn.
func (a *turns) next() *ticker {
	for i := a.cursor / 64; i < len(a.active); i++ {
		if word := a.active[i] & (^uint64(0) << (a.cursor % 64)); word != 0 {
			slot := i*64 + bits.TrailingZeros64(word)
			a.cursor = slot + 1
			return a.order[slot]
		}
		a.cursor = (i + 1) * 64
	}
	return nil
}
