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

// active saves the workers a look at the list of all chunks.
func (l *level) active(c *world.Column) bool {
	if l.b.env.Regions != nil {
		return c.Awake
	}
	return l.b.active(l.Level, c.Pos)
}

func (l *level) works(c *world.Column) bool { return l.b.works(l.Level, c.Pos) }

func (l *level) runBlock(t world.ScheduledTick) {
	p := t.Pos
	s := l.get(p)
	k := l.kind(s)
	if k.id != t.Target {
		return
	}
	if k.slow && !k.is(scaffold) && !k.stands(l, p, s) {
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
	list    []pick
	chunks  []picked
	columns []*world.Column // of the region at work
}

// pick is a block that was chosen for a random tick.
type pick struct {
	kind  pickKind
	to    stride // what it acts on, for some kinds
	at    pos
	state state
}

// stride is a place at most two blocks beside another one, from three below it to two above it.
type stride uint8

func strideTo(x, y, z int32) stride { return stride((y+3)*25 + (z+2)*5 + x + 2) }

func (s stride) from(p pos) pos {
	n := int32(s)
	return block.Add(p, n%5-2, n/25-3, n/5%5-2)
}

// lot takes one of some values out of a number drawn by lot.
func lot(n *uint64, of uint64) int32 {
	v := *n % of
	*n /= of
	return int32(v)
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
	pickBlock  pickKind = iota
	pickSpread          // grass
	pickFire            // lava
	pickWeather
	pickThunder
)

type randomTicks struct{ b *Blocks }

func (randomTicks) Name() string { return "random ticks" }

func (r randomTicks) Regions(_ *tick.Tick, dst []tick.RegionKey) []tick.RegionKey {
	for _, l := range r.b.levels {
		if l == nil || l.settings.Still || l.world.Fixed {
			continue
		}
		if l.speed = min(max(l.rule("minecraft:random_tick_speed"), 0), mostRandom); l.speed == 0 && !l.stormy() {
			continue
		}
		l.kindles = l.rule("minecraft:fire_spread_radius_around_player") != 0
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
	// The chunks come first, so that the memory can bring many of them at once.
	mine.columns = mine.columns[:0]
	for _, at := range chunks {
		if c := l.world.Column(at); c != nil && c.Status == world.Full && l.active(c) {
			mine.columns = append(mine.columns, c)
		}
	}
	for _, c := range mine.columns {
		at := c.Pos
		first := len(picks)
		var source rand.PCG
		source.Seed(b.env.Seed^t.Number*0x9E3779B97F4A7C15, uint64(uint32(at.X))<<32|uint64(uint32(at.Z))^uint64(key.Dim)<<48)
		for i, layers := range c.Ticking() {
			if layers == 0 {
				continue
			}
			for range l.speed {
				n := source.Uint64()
				if layers>>(n>>60)&1 == 0 {
					continue
				}
				cell := int(n >> 52)
				s := c.StateAt(i, cell)
				flags := b.data.States[s].Flags
				if flags&(registry.TicksRandomly|registry.FluidTicksRandomly) == 0 {
					continue
				}
				p := c.Spot(i, cell)
				if flags&registry.TicksRandomly != 0 {
					switch k := &b.kinds[b.table.Block(s)]; {
					case k.random == nil:
					case k.scout != nil && (l.paces == nil || l.paces[k.id] == 1):
						picks = k.scout(l, p, s, n, picks)
					case k.idle == nil || !k.idle(l, p, s):
						picks = append(picks, pick{kind: pickBlock, at: p, state: s})
					}
				}
				if flags&registry.FluidTicksRandomly != 0 && l.kindles {
					picks = l.scoutLava(p, s, n, picks)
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
	switch p.kind {
	case pickSpread:
		l.spreadGrass(p.at, s, p.to.from(p.at))
	case pickFire:
		l.scorch(p.at, p.to.from(p.at))
	default:
		l.ripen(p.at, s)
	}
}

// fairWeather tells that weather changes nothing at the top of a column. Workers call it while the world does not change.
func (l *level) fairWeather(top pos) bool {
	rain, under := l.b.env.Sky.Raining(l.Level), block.Next(top, geom.Down)
	if rain && l.b.isPot(l.get(under)) {
		return false
	}
	if l.settings.NoFrost || !l.freezes(top) {
		return true
	}
	if rain {
		if _, deeper := l.snowed(top); deeper {
			return false
		}
	}
	return !l.icesOver(under, l.get(under))
}

// weather freezes water and lets snow pile up on the highest block of a column.
func (l *level) weather(top pos) {
	rain, snows := l.b.env.Sky.Raining(l.Level), l.freezes(top)
	under := block.Next(top, geom.Down)
	if rain && (snows || l.rainsOn(top)) {
		l.fillFromSky(under, snows)
	}
	if !snows || l.settings.NoFrost {
		return
	}
	if s := l.get(under); l.icesOver(under, s) {
		l.turn(under, s, l.b.known.ice, Forms, under)
	}
	if !rain {
		return
	}
	if next, deeper := l.snowed(top); deeper {
		l.turn(top, l.get(top), next, Forms, top)
	}
}

// icesOver reports whether the block at p is water that freezes in the cold.
func (l *level) icesOver(p pos, s state) bool {
	return l.b.is(s, l.b.known.water) && l.b.table.Fluid(s).Source && l.lamp(p) < 10 && l.besideShore(p)
}

// snowed returns what more snow makes of a place, if it can.
func (l *level) snowed(p pos) (next state, deeper bool) {
	t, snow := l.b.table, l.b.known.snow
	if snow == block.Air || !l.inside(p) || l.lamp(p) >= 10 {
		return snow, false
	}
	limit, s := int(l.rule("minecraft:max_snow_accumulation_height")), l.get(p)
	if l.kind(s).is(snowLayer) {
		n := t.Get(s, block.Layers)
		if n >= min(limit, 8) {
			return s, false
		}
		return t.With(s, block.Layers, n+1), true
	}
	return snow, limit > 0 && t.Any(s, registry.Air) && snowLies(l, p, snow)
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
			if ok && (!b.works(l.Level, e.at.Chunk()) || slices.Contains(l.balked, e.at)) {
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

func (b *Blocks) runBlockEntities(*tick.Tick) {
	if g := b.env.Goods; g != nil && g.Recipes() != b.recipes {
		b.recipes = g.Recipes()
		b.each((*level).wakeAll)
	}
	b.each((*level).stretchLids)
	b.each((*level).takePens)
	b.each((*level).runTickers)
}

func sortIDs(ids []entity.ID) { slices.Sort(ids) }
