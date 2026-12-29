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

// pick is a block that was chosen for a random tick.
type pick struct {
	level int16
	kind  pickKind
	chunk geom.ChunkPos
	at    pos
	state state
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
		if l == nil {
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
	picks := b.picks[w]
	for _, at := range chunks {
		c := l.world.Column(at)
		if c == nil || c.Status != world.Full || !l.active(c) {
			continue
		}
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
				p := pos{X: at.X<<4 | int32(cell&15), Y: l.Dim.MinY + (i-1)<<4 + int32(cell>>8), Z: at.Z<<4 | int32(cell>>4&15)}
				if flags&registry.TicksRandomly != 0 {
					if k := &b.kinds[b.table.Block(s)]; k.random != nil && (k.idle == nil || !k.idle(l, p, s)) {
						picks = append(picks, pick{key.Dim, pickBlock, at, p, s})
					}
				}
				if flags&registry.FluidTicksRandomly != 0 {
					picks = append(picks, pick{key.Dim, pickFluid, at, p, s})
				}
			}
		}
		if l.stormy() && source.Uint64()%uint64(l.settings.Thunder) == 0 {
			n := source.Uint64()
			x, z := int32(n&15), int32(n>>4&15)
			p := pos{X: at.X<<4 | x, Y: c.Height(world.MotionBlocking, x, z), Z: at.Z<<4 | z}
			picks = append(picks, pick{level: key.Dim, kind: pickThunder, chunk: at, at: p})
		}
		for range l.speed {
			if n := source.Uint64(); n>>32%weatherOneIn == 0 {
				x, z := int32(n&15), int32(n>>4&15)
				p := pos{X: at.X<<4 | x, Y: c.Height(world.MotionBlocking, x, z), Z: at.Z<<4 | z}
				picks = append(picks, pick{level: key.Dim, kind: pickWeather, chunk: at, at: p})
			}
		}
	}
	b.picks[w] = picks
	return dst
}

// runRandomTicks does what the workers found, in an order that does not depend on them.
func (b *Blocks) runRandomTicks(*tick.Tick) {
	b.picked = b.picked[:0]
	for w := range b.picks {
		b.picked = append(b.picked, b.picks[w]...)
		b.picks[w] = b.picks[w][:0]
	}
	slices.SortStableFunc(b.picked, func(x, y pick) int {
		return cmp.Or(cmp.Compare(x.level, y.level), cmp.Compare(x.chunk.Z, y.chunk.Z), cmp.Compare(x.chunk.X, y.chunk.X))
	})
	for _, p := range b.picked {
		l := b.levels[p.level]
		if p.kind == pickWeather {
			l.weather(p.at)
			continue
		}
		if p.kind == pickThunder {
			l.thunder(p.at)
			continue
		}
		s := l.get(p.at)
		if s != p.state {
			continue
		}
		if p.kind == pickFluid {
			randomLava(l, p.at, s)
		} else {
			l.ripen(p.at, s)
		}
	}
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
			if ok && !b.active(l.Level, e.at.Chunk()) {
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
		l.events = l.events[:later]
	})
}

// ticker is a block entity that does something every tick.
type ticker struct {
	at     pos
	entity *world.BlockEntity
	gone   bool
}

func (b *Blocks) runBlockEntities(*tick.Tick) {
	b.each(func(l *level) {
		for i := 0; i < len(l.tickers); i++ {
			t := l.tickers[i]
			s, ok := l.world.Get(t.at)
			if t.gone = t.gone || !ok || l.entity(t.at) != t.entity; t.gone || !b.active(l.Level, t.at.Chunk()) {
				continue
			}
			if k := l.kind(s); k.run != nil && k.entityType == t.entity.Type {
				k.run(l, t.at, s, t.entity)
				t.gone = l.entity(t.at) != t.entity
			}
		}
		l.tickers = slices.DeleteFunc(l.tickers, func(t *ticker) bool { return t.gone })
	})
}

func sortIDs(ids []entity.ID) { slices.Sort(ids) }
