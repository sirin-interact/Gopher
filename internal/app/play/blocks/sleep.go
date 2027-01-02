package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// A block that has no work waits for a change at its position or its next
// scheduled check. Hoppers also watch the places they can move items to and
// from. All keep their places in the list so they wake in the same order.

const (
	mostBeds  = 5  // itself, and a large chest above and in front
	sureEvery = 64 // turns after which a sleeper has a real one, in case nobody has told it of a change
	wards     = 1 << 10
)

// nap is what a ticker needs to sleep.
type nap struct {
	asleep  bool
	stirred bool     // something may have changed since beds and views were found
	missed  bool     // it slept on through a real turn, as in a chunk at rest. Then passed is the last skipped turn
	views   view     // where a being or an item gives it something to do
	period  int32    // turns from one look to the next, 0 when every turn is one
	passed  int64    // last skipped hopper turn, or the start of a timed wait
	resume  int64    // next scheduled check for blocks other than hoppers
	store   *Storage // only hoppers need their cooldown advanced while they sleep
	front   pos
	beds    []pos // the places that wake it
}

type view uint8

const (
	overhead view = 1 << iota
	inFront
)

// sleepers finds those who look at a place.
type sleepers struct {
	at    map[pos][]*ticker
	wards []uint32 // beds by section, many sections share one. It spares most changes a look into the map
	lands []uint32 // and those in and next to a chunk
}

func ward(p pos) uint32 {
	return (uint32(p.X>>4)*0x9E3779B1 ^ uint32(p.Y>>4)*0xC2B2AE35 ^ uint32(p.Z>>4)*0x85EBCA6B) >> 22 % wards
}

func land(x, z int32) uint32 { return (uint32(x)*0x9E3779B1 ^ uint32(z)*0x85EBCA6B) >> 22 % wards }

func (z *sleepers) count(p pos, by uint32) {
	z.wards[ward(p)] += by
	for dx := range int32(3) {
		for dz := range int32(3) {
			z.lands[land(p.X>>4+dx-1, p.Z>>4+dz-1)] += by
		}
	}
}

func (z *sleepers) near(p pos) bool { return z.wards != nil && z.wards[ward(p)] > 0 }

func (z *sleepers) add(t *ticker) {
	if z.wards == nil {
		z.at, z.wards, z.lands = map[pos][]*ticker{}, make([]uint32, wards), make([]uint32, wards)
	}
	for _, p := range t.beds {
		z.at[p] = append(z.at[p], t)
		z.count(p, 1)
	}
}

func (z *sleepers) remove(t *ticker) {
	for _, p := range t.beds {
		list := z.at[p]
		if i := slices.Index(list, t); len(list) > 1 {
			z.at[p] = slices.Delete(list, i, i+1)
		} else {
			delete(z.at, p)
		}
		z.count(p, ^uint32(0))
	}
	t.beds = nil
}

// wakeAt wakes those who look at a place. Everything that changes a block or what is in it calls it.
func (l *level) wakeAt(p pos) {
	if l.sleepers.near(p) {
		for _, t := range l.sleepers.at[p] {
			l.rouse(t)
		}
	}
}

func (l *level) wakeAll() {
	for _, t := range l.tickers {
		l.rouse(t)
	}
}

func (l *level) rouse(t *ticker) {
	t.stirred = true
	if !t.asleep {
		return
	}
	// A hopper woken by an earlier ticker has not yet had this turn.
	// A later ticker must see the skipped turn, just as in a full walk.
	if t.store != nil && t.period == 0 && !t.missed {
		t.passed = l.turns.last
		if t.slot < l.turns.cursor {
			t.passed = l.world.Time
		}
	}
	l.turns.wake(t.slot)
	t.asleep = false
	if d := t.store; d != nil && t.passed > d.ticked && l.b.works(l.Level, t.at.Chunk()) {
		d.ticked = t.passed // as if it had been awake
	}
}

// waitForChange is for blocks whose own state or contents must change
// before a tick can do anything.
func (l *level) waitForChange() { l.nextTurn = math.MaxInt64 }

// waitForCheck keeps the phase of checks such as the search around a spawner.
func (l *level) waitForCheck(period, offset int64) {
	now := l.world.Time
	if period > 1 {
		phase := (now + offset) % period
		if phase < 0 {
			phase += period
		}
		l.nextTurn = now + (period - phase)
	}
}

func (l *level) rest(t *ticker) {
	if t.beds == nil {
		t.beds = []pos{t.at}
		l.sleepers.add(t)
	}
	t.asleep, t.passed, t.resume = true, l.world.Time, l.nextTurn
}

// sleeps lets a turn pass, and reports false when the ticker needs a real one. i is its place among the tickers.
func (l *level) sleeps(t *ticker, i int) bool {
	now := l.world.Time
	if (now+int64(i))%sureEvery == 0 {
		t.stirred = true
		return false
	}
	if t.store == nil {
		return now >= t.passed && now < t.resume
	}
	if t.period == 0 {
		if t.views != 0 && l.visited(t) {
			return false
		}
		t.passed, t.missed = now, false
		return true
	}
	if !l.stillWorks(t.at.Chunk()) {
		return true
	}
	d := t.store
	d.ticked = now
	if d.cooldown--; d.cooldown > 0 {
		return true
	}
	if t.views != 0 && l.visited(t) {
		return false
	}
	d.cooldown = t.period
	return true
}

// stillWorks is works for one sleeper after another. Most of them are in the chunk of the one before.
func (l *level) stillWorks(at geom.ChunkPos) bool {
	a := &l.turns
	if !a.asked || a.chunk != at {
		a.chunk, a.works, a.asked = at, l.b.works(l.Level, at), true
	}
	return a.works
}

// visited reports whether anybody is where a hopper finds items and vehicles.
func (l *level) visited(t *ticker) bool {
	l.visitor = false
	if t.views&overhead != 0 {
		l.within(block.Placed(suction, t.at), l.findVisitor)
	}
	if !l.visitor && t.views&inFront != 0 {
		l.within(block.Placed(fullBlock, t.front), l.findVisitor)
	}
	return l.visitor
}

func (l *level) meet(being) bool {
	l.visitor = true
	return false
}

// lie puts a hopper to sleep whose turn has just shown that there is nothing to do.
func (l *level) lie(t *ticker) {
	d, ok := t.entity.Data.(*Storage)
	if !ok {
		return
	}
	if t.stirred || t.beds == nil || t.store != d {
		var room [mostBeds]pos
		beds, views, ok := l.bedsOf(room[:0], t, d)
		if !ok {
			return
		}
		if !slices.Equal(beds, t.beds) {
			l.sleepers.remove(t)
			t.beds = slices.Clone(beds)
			l.sleepers.add(t)
		}
		t.store, t.views, t.stirred = d, views, false
	}
	t.asleep, t.missed, t.period = true, false, d.cooldown
}

// bedsOf returns the places on which it depends whether a hopper has something to do. It fails when that can change without a notice.
func (l *level) bedsOf(beds []pos, t *ticker, d *Storage) (_ []pos, views view, ok bool) {
	s := l.get(t.at)
	beds = append(beds, t.at)
	if !l.b.table.Is(s, block.Enabled) {
		return beds, 0, true
	}
	if !isEmpty(d.Inventory) {
		t.front = block.Next(t.at, l.b.table.Facing(s))
		at, holds, ok := l.bedsAt(beds, t.front)
		if !ok {
			return nil, 0, false
		}
		if beds = at; !holds && !(l.settings.HopperShortens && l.b.table.Any(l.get(t.front), registry.Conducts)) {
			views |= inFront
		}
	}
	if !isFull(l, d.Inventory) {
		at, holds, ok := l.bedsAt(beds, block.Next(t.at, geom.Up))
		if !ok {
			return nil, 0, false
		}
		if beds = at; !holds {
			views |= overhead
		}
	}
	return beds, views, true
}

// bedsAt adds the places that decide what a hopper finds at p. holds tells that there is a container, so that nobody looks for vehicles. It
// fails for blocks that work by themselves.
func (l *level) bedsAt(beds []pos, p pos) (_ []pos, holds, ok bool) {
	s := l.get(p)
	k := l.kind(s)
	beds = append(beds, p)
	if k.is(chest) && l.b.table.Get(s, block.Type) != block.ChestSingle {
		beds = append(beds, block.Next(p, l.joinedAt(s)))
	}
	first, _, _ := l.halves(p, s)
	d := l.peek(first)
	switch {
	case k.is(composter) || d != nil && d.Machine != nil:
		return nil, false, false
	case d == nil:
		return beds, false, true
	}
	return beds, true, true
}
