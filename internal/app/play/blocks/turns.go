package blocks

import (
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ticker keeps its place even while asleep. The column owns the entity
// until a change of revision or Release (which clears Dim).
type ticker struct {
	at      pos
	gone    bool
	entity  *world.BlockEntity
	slot    int
	col     *world.Column
	rev     uint32
	section uint16
	cell    uint16
	block   state
	nap
}

// Each bit is a place in tickers. Reading the active bits again after
// each turn includes later blocks woken or added by that turn. Blocks
// already passed cannot run twice.
type turns struct {
	chunk    geom.ChunkPos // whether it works was asked last
	works    bool
	asked    bool // since the last real turn, in which anything can change
	groups   []tickerGroup
	beacons  []int // slots, always in ticker order
	conduits *[conduitEvery][]int
	last     int64
	cursor   int
	looking  int
	crowded  int // turns until bodies are counted again
}

type tickerGroup struct {
	active   uint64
	hoppers  uint64
	looking  uint64
	visitors uint64
	wheel    *[sureEvery]uint64
}

func (a *turns) add(t *ticker) {
	if t.slot%64 == 0 {
		a.groups = append(a.groups, tickerGroup{})
	}
	a.track(t)
}

func (a *turns) track(t *ticker) {
	a.wake(t.slot)
	switch t.entity.Data.(type) {
	case *beacon:
		a.beacons = append(a.beacons, t.slot)
	case *conduit:
		if a.conduits == nil {
			a.conduits = new([conduitEvery][]int)
		}
		i := conduitPhase(-int64(t.at.X) - int64(t.at.Z))
		a.conduits[i] = append(a.conduits[i], t.slot)
	}
}

func (a *turns) wake(i int) {
	g := &a.groups[i/64]
	bit := uint64(1) << (i % 64)
	if g.looking&bit != 0 {
		g.looking &^= bit
		a.looking--
	}
	g.active |= bit
}

func (a *turns) wait(t *ticker, now int64) {
	g := &a.groups[t.slot/64]
	bit := uint64(1) << (t.slot % 64)
	if t.store != nil {
		g.hoppers |= bit
		// A visitor can arrive without changing a block. Persisted
		// cooldowns must also advance on every active turn.
		if t.period != 0 {
			return
		}
		if t.views != 0 && g.looking&bit == 0 {
			g.looking |= bit
			a.looking++
		}
	} else if t.resume <= now {
		return
	} else if uint64(t.resume-now) < sureEvery {
		// Longer waits get another chance at the regular safety check.
		if g.wheel == nil {
			g.wheel = new([sureEvery]uint64)
		}
		g.wheel[uint64(t.resume)%sureEvery] |= bit
	}
	g.active &^= bit
}

// Look up the beds touched by each body near a hopper instead of
// searching for bodies at every bed. Both blocks of the suction box and
// the destination of a push are beds. The regular overlap test still
// decides whether a visitor is really in reach.
func (l *level) visitors(x *entity.Index) bool {
	a, z := &l.turns, &l.sleepers
	if a.looking < 64 || x.Reach() > 16 {
		return false
	}
	if a.crowded > 0 {
		a.crowded--
		return false
	}
	for i := range a.groups {
		a.groups[i].visitors = 0
	}
	a.crowded = sureEvery // unless the budget lasts
	budget := 4 * int64(a.looking)
	for at := range x.Chunks() {
		if budget--; budget < 0 {
			return false
		}
		if z.lands[land(at.X, at.Z)] == 0 {
			continue
		}
		for _, e := range x.InChunk(at) {
			b := e.Body.Box()
			lo, hi := b.Min.Block(), b.Max.Block()
			if lo.Chunk() == hi.Chunk() && lo.Y>>4 == hi.Y>>4 && !z.near(lo) {
				continue
			}
			dx, dy, dz := int64(hi.X)-int64(lo.X), int64(hi.Y)-int64(lo.Y), int64(hi.Z)-int64(lo.Z)
			if uint64(dx) > 16 || uint64(dy) > 16 || uint64(dz) > 16 {
				return false
			}
			if budget -= (dx + 1) * (dy + 1) * (dz + 1); budget < 0 {
				return false
			}
			for x := range int32(dx + 1) {
				for y := range int32(dy + 1) {
					for z := range int32(dz + 1) {
						p := pos{X: lo.X + x, Y: lo.Y + y, Z: lo.Z + z}
						if l.sleepers.near(p) {
							for _, t := range l.sleepers.at[p] {
								a.groups[t.slot/64].visitors |= 1 << (t.slot % 64)
							}
						}
					}
				}
			}
		}
	}
	a.crowded = 0
	return true
}

func (l *level) runTickers() {
	if l.settings.StillEntities || len(l.tickers) == 0 {
		return
	}
	now, a := l.world.Time, &l.turns
	a.asked = false
	jump := now != a.last+1
	x := l.space.Beings
	if x == nil {
		x, _ = l.Ents.(*entity.Index)
	}
	sparse := x != nil && !jump && l.b.hot&Searches == 0 && l.visitors(x)
	var version uint64
	again := false
	if sparse {
		version = x.PositionVersion()
	}
	// Exactly one compulsory check per word, staggered by the original
	// slot. A change of clock can cross or undo any number of deadlines.
	sure := uint64(1) << (-uint64(now) % sureEvery)
	firstGone := -1
	for base := 0; base < len(l.tickers); base += 64 {
		g := &a.groups[base/64]
		due := sure
		if g.wheel != nil {
			i := uint64(now) % sureEvery
			due |= g.wheel[i]
			g.wheel[i] = 0
		}
		if l.b.hot&Searches != 0 {
			due |= g.hoppers
		}
		if jump {
			due = ^uint64(0)
			if g.wheel != nil {
				clear(g.wheel[:])
			}
		}
		for left := ^uint64(0); left != 0; {
			// Appending a ticker may have moved groups.
			g = &a.groups[base/64]
			looking := g.looking
			if sparse {
				looking &= g.visitors
			}
			j := bits.TrailingZeros64((g.active | looking | due) & left)
			i := base + j
			if j == 64 || i >= len(l.tickers) {
				break
			}
			left = ^uint64(0) << (j + 1)
			t := l.tickers[i]
			a.cursor = i
			if t.asleep {
				if t.store != nil && l.b.hot&Searches != 0 {
					l.rouse(t)
				} else if l.sleeps(t, i) {
					if jump || g.active&(1<<j) != 0 && t.period == 0 {
						a.wait(t, now)
					}
					continue
				}
				if t.store != nil && t.period == 0 && !t.missed {
					t.passed, t.missed = a.last, true
				}
				a.wake(i)
			}
			l.runTicker(t)
			if sparse && x.PositionVersion() != version {
				// An earlier block may have dropped an item.
				sparse = !again && l.visitors(x)
				again, version = true, x.PositionVersion()
			}
			if t.gone && firstGone < 0 {
				firstGone = base
			}
		}
	}
	a.cursor, a.last = 0, now
	if firstGone >= 0 {
		l.compactTickers(firstGone)
	}
}

// Only slots starting with the first affected word can have moved.
func (l *level) compactTickers(base int) {
	left := slices.DeleteFunc(l.tickers[base:], func(t *ticker) bool {
		if t.gone {
			l.sleepers.remove(t)
		}
		return t.gone
	})
	l.tickers = l.tickers[:base+len(left)]
	a := &l.turns
	keep := func(slots []int) []int {
		i, _ := slices.BinarySearch(slots, base)
		return slots[:i]
	}
	a.beacons = keep(a.beacons)
	if a.conduits != nil {
		for i, slots := range a.conduits {
			a.conduits[i] = keep(slots)
		}
	}
	for i := base / 64; i < len(a.groups); i++ {
		g := &a.groups[i]
		a.looking -= bits.OnesCount64(g.looking)
		g.active, g.hoppers, g.looking = 0, 0, 0
		if g.wheel != nil {
			clear(g.wheel[:])
		}
	}
	a.groups = a.groups[:(len(l.tickers)+63)/64]
	for i := base; i < len(l.tickers); i++ {
		t := l.tickers[i]
		t.slot = i
		a.track(t)
		if t.asleep && !t.missed {
			a.wait(t, a.last)
		}
	}
}

func (t *ticker) column(l *level) *world.Column {
	c := t.col
	if c == nil || c.Dim == nil {
		c = l.world.Column(t.at.Chunk())
		t.col = c
		if c == nil {
			return nil
		}
		y := t.at.Y - c.Dim.MinY
		if y < 0 || y>>4 >= c.Dim.Sections {
			return nil
		}
		t.section = uint16(y>>4) + 1
		t.cell = uint16((y&15)<<8 | (t.at.Z&15)<<4 | t.at.X&15)
	} else if c.Rev == t.rev {
		return c
	}
	if c.Entity(t.at) != t.entity {
		return nil
	}
	t.rev, t.block = c.Rev, c.StateAt(int(t.section), int(t.cell))
	return c
}

func (l *level) runTicker(t *ticker) {
	l.turns.asked = false
	c := t.column(l)
	if t.gone = c == nil; t.gone || !l.ends.Holds(t.at) || !l.works(c) {
		return
	}
	s := t.block
	if k := l.kind(s); k.run != nil && k.entityType == t.entity.Type {
		t.asleep, l.idle, l.nextTurn = false, false, l.world.Time
		// A listener can replace the entity or unload its entire column.
		rev, edits := c.Rev, l.world.Edits()
		k.run(l, t.at, s, t.entity)
		changed := edits != l.world.Edits() || rev != c.Rev
		if changed && l.entity(t.at) != t.entity {
			t.gone = true
		} else if l.idle {
			l.lie(t)
		} else if !changed && l.nextTurn > l.world.Time {
			l.rest(t)
		}
		if t.asleep {
			l.turns.wait(t, l.world.Time)
		}
	}
}
