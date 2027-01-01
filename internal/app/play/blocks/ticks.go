package blocks

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func (b *Blocks) runBlockTicks(*tick.Tick) {
	b.each(func(l *level) {
		l.world.BlockTicks.Run(l.settings.BlockTicks, l.ticks, l.tickBlock)
	})
}

func (l *level) active(c *world.Column) bool { return l.b.active(l.Level, c.Pos) }

func (l *level) runBlock(t world.ScheduledTick) {
	p := t.Pos
	s := l.get(p)
	k := l.kind(s)
	if k.id != t.Target {
		return
	}
	if k.slow && !k.stands(l, p, s) {
		l.destroy(p, true)
		return
	}
	if k.tick != nil {
		k.tick(l, p, s)
	}
}

func (b *Blocks) runFluidTicks(*tick.Tick) {
	b.each(func(l *level) { l.world.FluidTicks.Run(l.settings.FluidTicks, l.ticks, l.tickFluid) })
}

// --- random ticks ---------------------------------------------------------------------------------------------------

// picks is what one worker has chosen for random ticks.
type picks struct {
	list   []pick
	chunks []picked
}

// pick is a block that was chosen for a random tick.
type pick struct {
	kind  pickKind
	at    pos
	state state
}

// picked is where the picks of a chunk are, so that only the chunks have to be put in order.
type picked struct {
	level    int16
	chunk    geom.ChunkPos
	worker   int
	from, to int // in the list of the worker
}

type pickKind uint8

const (
	pickBlock pickKind = iota
	pickFluid
	pickWeather
	pickThunder
)

type randomTicks struct{ b *Blocks }

func (randomTicks) Name() string { return "random ticks" }

func (r randomTicks) Regions(_ *tick.Tick, dst []tick.RegionKey) []tick.RegionKey {
	for _, l := range r.b.levels {
		if l == nil || l.settings.Still {
			continue
		}
		if l.speed = min(max(l.rule("minecraft:random_tick_speed"), 0), mostRandom); l.speed == 0 && !l.stormy() {
			continue
		}
		if r.b.env.Regions != nil {
			dst = r.b.env.Regions(l.Level, dst)
			continue
		}
		for c := range l.world.All() {
			k := tick.RegionKey{Dim: l.Index, X: c.Pos.X >> tick.RegionShift, Z: c.Pos.Z >> tick.RegionShift}
			if n := len(dst); (n == 0 || dst[n-1] != k) && c.Status == world.Full && l.active(c) {
				dst = append(dst, k)
			}
		}
	}
	return dst
}

const (
	mostRandom   = 4096
	weatherOneIn = 48
)

// Compute chooses the blocks of some chunks. What each chunk gets depends on the tick and the chunk only, not on the worker.
func (r randomTicks) Compute(t *tick.Tick, w int, key tick.RegionKey, chunks []geom.ChunkPos, dst []tick.Intent) []tick.Intent {
	b := r.b
	l := b.levels[key.Dim]
	mine := &b.picks[w]
	picks := mine.list
	for _, at := range chunks {
		c := l.world.Column(at)
		if c == nil || c.Status != world.Full || !l.active(c) {
			continue
		}
		first := len(picks)
		var source rand.PCG
		source.Seed(b.env.Seed^t.Number*0x9E3779B97F4A7C15, uint64(uint32(at.X))<<32|uint64(uint32(at.Z))^uint64(key.Dim)<<48)
		for i := int32(1); i <= l.Dim.Sections; i++ {
			if sec := &c.Sec[i]; sec.Ticking == 0 && sec.WithFluid == 0 {
				continue
			}
			for range l.speed {
				cell := int(source.Uint64() >> 52)
				s := c.StateAt(int(i), cell)
				flags := b.data.States[s].Flags
				if flags&(registry.TicksRandomly|registry.FluidTicksRandomly) == 0 {
					continue
				}
				p := c.Spot(int(i), cell)
				if flags&registry.TicksRandomly != 0 {
					if k := &b.kinds[b.table.Block(s)]; k.random != nil && (k.idle == nil || !k.idle(l, p, s)) {
						picks = append(picks, pick{pickBlock, p, s})
					}
				}
				if flags&registry.FluidTicksRandomly != 0 {
					picks = append(picks, pick{pickFluid, p, s})
				}
			}
		}
		if l.stormy() && source.Uint64()%uint64(l.settings.Thunder) == 0 {
			n := source.Uint64()
			x, z := int32(n&15), int32(n>>4&15)
			p := pos{X: at.X<<4 | x, Y: c.Height(world.MotionBlocking, x, z), Z: at.Z<<4 | z}
			picks = append(picks, pick{kind: pickThunder, at: p})
		}
		for range l.speed {
			if n := source.Uint64(); n>>32%weatherOneIn == 0 {
				x, z := int32(n&15), int32(n>>4&15)
				p := pos{X: at.X<<4 | x, Y: c.Height(world.MotionBlocking, x, z), Z: at.Z<<4 | z}
				if !l.fairWeather(p) {
					picks = append(picks, pick{kind: pickWeather, at: p})
				}
			}
		}
		if len(picks) > first {
			mine.chunks = append(mine.chunks, picked{key.Dim, at, w, first, len(picks)})
		}
	}
	mine.list = picks
	return dst
}

// runRandomTicks does what the workers found, in an order that does not depend on them.
func (b *Blocks) runRandomTicks(*tick.Tick) {
	b.picked = b.picked[:0]
	for w := range b.picks {
		b.picked = append(b.picked, b.picks[w].chunks...)
		b.picks[w].chunks = b.picks[w].chunks[:0]
	}
	slices.SortFunc(b.picked, func(x, y picked) int {
		return cmp.Or(cmp.Compare(x.level, y.level), cmp.Compare(x.chunk.Z, y.chunk.Z), cmp.Compare(x.chunk.X, y.chunk.X))
	})
	for _, c := range b.picked {
		l := b.levels[c.level]
		for _, p := range b.picks[c.worker].list[c.from:c.to] {
			l.runPick(p)
		}
	}
	for w := range b.picks {
		b.picks[w].list = b.picks[w].list[:0]
	}
}

func (l *level) runPick(p pick) {
	switch p.kind {
	case pickWeather:
		l.weather(p.at)
		return
	case pickThunder:
		l.thunder(p.at)
		return
	}
	s := l.get(p.at)
	if s != p.state {
		return
	}
	if p.kind == pickFluid {
		randomLava(l, p.at, s)
	} else {
		l.ripen(p.at, s)
	}
}

// fairWeather tells that weather changes nothing at the top of a column. Workers call it while the world does not change.
func (l *level) fairWeather(top pos) bool {
	return !l.b.env.Sky.Raining(l.Level) && (l.settings.NoFrost || !l.freezes(top))
}

// weather freezes water and lets snow pile up on the highest block of a column.
func (l *level) weather(top pos) {
	t, k := l.b.table, &l.b.known
	under := block.Next(top, geom.Down)
	snows := l.freezes(top)
	if l.b.env.Sky.Raining(l.Level) && (snows || l.rainsOn(top)) {
		l.fillFromSky(under, snows)
	}
	if !snows || l.settings.NoFrost {
		return
	}
	if s := l.get(under); l.b.is(s, k.water) && t.Fluid(s).Source && l.lamp(under) < 10 && l.besideShore(under) {
		l.turn(under, s, k.ice, Forms, under)
	}
	if !l.b.env.Sky.Raining(l.Level) || k.snow == block.Air || !l.inside(top) || l.lamp(top) >= 10 {
		return
	}
	limit := int(l.rule("minecraft:max_snow_accumulation_height"))
	s := l.get(top)
	switch {
	case limit <= 0:
	case l.kind(s).is(snowLayer):
		if n := t.Get(s, block.Layers); n < min(limit, 8) {
			l.turn(top, s, t.With(s, block.Layers, n+1), Forms, top)
		}
	case t.Any(s, registry.Air) && snowLies(l, top, k.snow):
		l.turn(top, s, k.snow, Forms, top)
	}
}

// besideShore reports whether water has something else than water beside it. Open water freezes from its edge.
func (l *level) besideShore(p pos) bool {
	for _, side := range block.Sides {
		if l.b.table.Liquid(l.get(block.Next(p, side))) != block.Water {
			return true
		}
	}
	return false
}

// --- block events and block entities --------------------------------------------------------------------------------

func (b *Blocks) runBlockEvents(*tick.Tick) {
	b.each(func(l *level) {
		later := 0
		for i := 0; i < len(l.events); i++ {
			e := l.events[i]
			s, ok := l.world.Get(e.at)
			// Who is told of a piston may give it reason to try again as often as it does.
			if ok && (!b.active(l.Level, e.at.Chunk()) || slices.Contains(l.balked, e.at)) {
				l.events[later] = e
				later++
				continue
			}
			delete(l.announced, e)
			if !ok || b.table.Block(s) != e.id {
				continue
			}
			unseen := l.world.Column(e.at.Chunk()).Changed(e.at)
			if k := l.kind(s); k.event != nil && k.event(l, e.at, s, e.a, e.b) {
				l.show(e, s, unseen)
			}
		}
		l.events, l.balked = l.events[:later], l.balked[:0]
	})
}

// ticker is a block entity that does something every tick.
type ticker struct {
	at     pos
	gone   bool
	entity *world.BlockEntity
	nap
}

func (b *Blocks) runBlockEntities(*tick.Tick) {
	if g := b.env.Goods; g != nil && g.Recipes() != b.recipes {
		b.recipes = g.Recipes()
		b.each((*level).wakeAll)
	}
	b.each(func(l *level) {
		if l.settings.StillEntities {
			return
		}
		gone := false
		for i := 0; i < len(l.tickers); i++ {
			t := l.tickers[i]
			if t.asleep {
				if t.store != nil && b.hot&Searches != 0 {
					l.rouse(t) // a listener may find something for the hopper
				} else if l.sleeps(t, i) {
					continue
				}
			}
			c := l.world.Column(t.at.Chunk())
			if t.gone = c == nil || c.Entity(t.at) != t.entity; t.gone || !l.ends.Holds(t.at) || !l.active(c) {
				gone = gone || t.gone
				continue
			}
			s := c.Get(t.at.X, t.at.Y, t.at.Z)
			if k := l.kind(s); k.run != nil && k.entityType == t.entity.Type {
				t.asleep, l.idle, l.nextTurn = false, false, l.world.Time
				// Adding or removing a block entity touches its column. A listener
				// can also unload the entire column while the block is working.
				rev, edits := c.Rev, l.world.Edits()
				k.run(l, t.at, s, t.entity)
				changed := edits != l.world.Edits() || rev != c.Rev
				if changed && l.entity(t.at) != t.entity {
					t.gone, gone = true, true
				} else if l.idle {
					l.lie(t)
				} else if !changed && l.nextTurn > l.world.Time {
					l.rest(t)
				}
			}
		}
		if gone {
			l.tickers = slices.DeleteFunc(l.tickers, func(t *ticker) bool {
				if t.gone {
					l.sleepers.remove(t)
				}
				return t.gone
			})
		}
	})
}

func sortIDs(ids []entity.ID) { slices.Sort(ids) }
