package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Explosion says how something explodes.
type Explosion struct {
	At     geom.Vec3
	Power  float32
	Fire   bool
	Spares bool // blocks stay whole
	Decay  bool // some of the drops are lost
	Source *entity.Entity
	By     *entity.Entity // who is to blame
	Block  registry.State // the block that exploded, air without one
	Gust   float32        // it pushes with this force, or pulls with one below 0, and does no harm; 0 for a real explosion
	Hurts  bool           // the source too

	Works        bool          // it does not break blocks but works them, such as buttons and doors
	Walls        []registry.ID // only these let nothing through; nil for the usual ones
	Harm         key.Key       // damage type of a gust that hurts; empty for one that does not
	Small, Large *out.Look     // nil for the usual ones
	Sound        *out.Tone     // nil for the usual one

	Resists func(s registry.State, usual float32) float32 // replaces how firm a block is, nil for the usual
}

// Explode lets something explode. It reports false when a listener forbade it.
func (b *Blocks) Explode(l *tick.Level, x Explosion) bool {
	return b.of(l).explode(&explosion{
		at: x.At, power: x.Power, fire: x.Fire, spares: x.Spares, decay: x.Decay, source: x.Source, by: x.By, block: x.Block, gust: x.Gust, hurts: x.Hurts,
		works: x.Works, walls: x.Walls, harm: x.Harm, looks: [2]*out.Look{x.Small, x.Large}, sound: x.Sound, resists: x.Resists,
	})
}

type explosion struct {
	at         geom.Vec3
	power      float32
	fire       bool
	spares     bool
	decay      bool
	source, by being
	hurts      bool // the source too
	block      state
	gust       float32
	works      bool
	walls      []registry.ID
	harm       key.Key
	looks      [2]*out.Look
	sound      *out.Tone
	broken     []pos
	empty      []pos    // places in the air that the rays get to, for the fire
	reached    int32    // places that the rays get to, with those in the air
	seen       []uint64 // places the rays reached, one bit each
	corner     pos
	side       int32 // of the cube of places in seen
	yield      float32

	resists func(state, float32) float32
}

const (
	raySide   = 16 // rays start on the surface of a cube with this many points at each edge
	rayStep   = 0.3
	rayLoss   = 0.225
	strongest = 100
)

func (l *level) explode(x *explosion) bool {
	if !(x.power > 0) {
		return false
	}
	x.power = min(x.power, strongest)
	if x.by == nil && x.source != nil && l.b.env.Beings.Describe(x.source).Living {
		x.by = x.source
	}
	x.yield = 1
	if x.decay && !x.works {
		x.yield = min(1/x.power, 1)
	}
	l.findBroken(x)
	// A listener protects blocks, not beings. Those are hurt before it is asked.
	pushed := l.hurtNear(x)
	if x.spares && !x.works { // nothing breaks, so no listener is asked
		if x.fire {
			l.leaveFire(x, x.empty)
		}
		l.showBlast(x, pushed)
		return true
	}
	blast := &Blast{Level: l.Level, At: x.at, Source: x.source, Block: x.block, Blocks: x.broken, Yield: x.yield, How: x.how()}
	if !l.b.env.Listener.Exploding(blast) {
		return false
	}
	if x.broken, x.yield = blast.Blocks, blast.Yield; x.works {
		l.workBlown(x)
	} else {
		l.breakBlown(x)
	}
	if x.fire {
		l.leaveFire(x, x.broken)
		l.leaveFire(x, x.empty)
	}
	l.showBlast(x, pushed)
	return true
}

// leaveFire lights one in three of the free places on firm ground.
func (l *level) leaveFire(x *explosion, places []pos) {
	for _, p := range places {
		s := l.get(p)
		if l.oneIn(3) && l.air(p) && l.b.table.Any(l.get(block.Next(p, geom.Down)), registry.SolidRender) &&
			l.b.env.Listener.Igniting(l.place(p, s), ByExplosion, x.source, block.At(x.at)) && l.get(p) == s {
			l.set(p, l.fireAt(p), notify)
		}
	}
}

// findBroken sends rays in all directions. Each block takes away some of their force.
func (l *level) findBroken(x *explosion) {
	r := l.b.rand
	const last = raySide - 1
	reach := int32(x.power*1.3/rayLoss*rayStep) + 2
	x.corner, x.side = block.Add(block.At(x.at), -reach, -reach, -reach), 2*reach+1
	words := int(x.side*x.side*x.side+63) / 64
	if cap(l.b.reached) < words {
		l.b.reached = make([]uint64, words)
	}
	x.seen = l.b.reached[:words]
	clear(x.seen)
	spared := l.spared(x)
	for i := range raySide {
		for j := range raySide {
			for k := range raySide {
				if i != 0 && i != last && j != 0 && j != last && k != 0 && k != last {
					continue
				}
				dx, dy, dz := float64(i)/last*2-1, float64(j)/last*2-1, float64(k)/last*2-1
				n := math.Sqrt(dx*dx + dy*dy + dz*dz)
				step := geom.Vec3{X: dx / n * rayStep, Y: dy / n * rayStep, Z: dz / n * rayStep}
				at, last := x.at, Nowhere
				var air, holds bool
				var firm float32
				for force := x.power * (0.7 + r.Float32()*0.6); force > 0; force -= rayLoss {
					p := block.At(at)
					enters := p != last // about every other step stays in the block of the one before
					if enters {
						s, ok := l.world.Get(p)
						if !ok || !l.inside(p) {
							break
						}
						last, air, holds = p, l.b.table.Any(s, registry.Air), false
						if x.walls != nil {
							if slices.Contains(x.walls, l.b.table.Block(s)) {
								force = 0
							}
						} else if holds = !air; holds {
							if firm = l.toughness(s); x.resists != nil {
								firm = x.resists(s, firm)
							}
							if spared != nil && spared(p) {
								firm = 0
							}
						}
					}
					if holds {
						force -= (firm + 0.3) * 0.3
					}
					if enters && force > 0 && x.reach(p) {
						if x.reached++; !air {
							x.broken = append(x.broken, p)
							l.behead(x, p)
						} else if x.fire {
							x.empty = append(x.empty, p)
						}
					}
					at = geom.Vec3{X: at.X + step.X, Y: at.Y + step.Y, Z: at.Z + step.Z}
				}
			}
		}
	}
	if spared != nil {
		x.broken = slices.DeleteFunc(x.broken, spared)
	}
}

// spared returns which blocks an explosion leaves, or nil: lit minecarts with TNT leave rails and what those lie on, TNT that came
// through a portal leaves Nether portals.
func (l *level) spared(x *explosion) func(pos) bool {
	if x.source == nil {
		return nil
	}
	switch e := x.source.Logic.(type) {
	case *Primed:
		if e.passed {
			return func(p pos) bool { return l.b.data.BlockOf(l.get(p)).Class == "NetherPortalBlock" }
		}
	case interface{ SparesRails() bool }:
		if e.SparesRails() {
			return func(p pos) bool {
				return l.kind(l.get(p)).is(rail) || l.kind(l.get(block.Next(p, geom.Up))).is(rail)
			}
		}
	}
	return nil
}

// behead takes along the piston whose head is on its way through a place.
func (l *level) behead(x *explosion, p pos) {
	if base, ok := l.beheaded(p); ok && x.near(base) && x.reach(base) {
		x.broken = append(x.broken, base)
	}
}

func (l *level) beheaded(p pos) (base pos, ok bool) {
	m := l.movingAt(p)
	if l.settings.HeadlessPistons || m == nil || !m.source || !m.extending {
		return base, false
	}
	base = block.Next(p, block.Opposite(m.facing))
	s := l.get(base)
	return base, l.kind(s).is(pistonBase) && l.extended(s) && l.b.table.Facing(s) == m.facing
}

// near tells whether a place is in the cube around the explosion.
func (x *explosion) near(p pos) bool {
	inside := func(v, low int32) bool { return v >= low && v < low+x.side }
	return inside(p.X, x.corner.X) && inside(p.Y, x.corner.Y) && inside(p.Z, x.corner.Z)
}

// reach marks a place and reports whether it is new.
func (x *explosion) reach(p pos) bool {
	i := uint32((p.X-x.corner.X)*x.side+p.Y-x.corner.Y)*uint32(x.side) + uint32(p.Z-x.corner.Z)
	word, bit := &x.seen[i>>6], uint64(1)<<(i&63)
	if *word&bit != 0 {
		return false
	}
	*word |= bit
	return true
}

const fluidToughness = 100

func (l *level) toughness(s state) float32 {
	n := l.b.data.Blocks[l.b.table.Block(s)].Resistance
	if l.b.table.Fluid(s).Amount > 0 {
		n = max(n, fluidToughness)
	}
	return n
}

// hurtNear hurts and pushes everything that is close enough. It returns the push of every being.
func (l *level) hurtNear(x *explosion) map[entity.ID]geom.Vec3 {
	reach := float64(x.power) * 2
	box := geom.AABB{
		Min: geom.Vec3{X: math.Floor(x.at.X - reach - 1), Y: math.Floor(x.at.Y - reach - 1), Z: math.Floor(x.at.Z - reach - 1)},
		Max: geom.Vec3{X: math.Floor(x.at.X + reach + 1), Y: math.Floor(x.at.Y + reach + 1), Z: math.Floor(x.at.Z + reach + 1)},
	}
	var near []being
	wet := x.source != nil && l.b.data.Entities[x.source.Type].Class != "EndCrystal" && l.space.Immerse(&x.source.Body, 0).Water > 0
	l.Ents.InBox(box, func(e being) bool {
		if e != x.source || x.hurts {
			near = append(near, e)
		}
		return true
	})
	pushed := map[entity.ID]geom.Vec3{}
	var last geom.AABB
	seen := -1.0 // how much of last the blast can see, below 0 when blocks may have changed since
	for _, e := range near {
		if !l.has(e) { // the one before was not the only one that a listener has taken away
			continue
		}
		who := l.b.env.Beings.Describe(e)
		if who.BlastOff || wet && who.Hangs {
			continue
		}
		if m, ok := e.Logic.(limbed); ok && m.Limbs() != nil {
			if x.gust == 0 || x.harm != "" {
				l.blowLimbs(x, e, m)
				seen = -1
			}
			continue
		}
		at := e.Body.Pos
		share := math.Sqrt(squared(at.X-x.at.X, at.Y-x.at.Y, at.Z-x.at.Z)) / reach
		if share > 1 {
			continue
		}
		dx, dy, dz := at.X-x.at.X, float64(who.Eyes)+at.Y-x.at.Y, at.Z-x.at.Z
		if _, tnt := e.Logic.(*Primed); tnt {
			dy = at.Y - x.at.Y
		}
		n := math.Sqrt(squared(dx, dy, dz))
		if n == 0 {
			continue
		}
		if own := e.Body.Box(); seen < 0 || own != last { // cannons pile up TNT in one place
			last, seen = own, l.exposure(x.at, own)
		}
		force := (1 - share) * seen
		if x.gust == 0 || x.harm != "" {
			pushes := l.blow(x, e, force)
			if !unfeeling(e) {
				seen = -1
			}
			if !pushes || !l.has(e) {
				continue
			}
		}
		if x.gust != 0 {
			force *= float64(x.gust)
		}
		if who.Flies || who.Living && l.settings.NoKnockback {
			continue
		}
		push := geom.Vec3{X: dx / n * force, Y: dy / n * force, Z: dz / n * force}
		push = push.Times(1 - who.Firm)
		l.setSpeed(e, geom.Vec3{X: e.Body.Vel.X + push.X, Y: e.Body.Vel.Y + push.Y, Z: e.Body.Vel.Z + push.Z})
		pushed[e.ID] = push
	}
	return pushed
}

// unfeeling reports whether nothing comes of a hit on an entity, not even a question to a listener.
func unfeeling(e being) bool {
	switch e.Logic.(type) {
	case *Primed, *Falling:
		return true
	}
	return false
}

// blow hurts a being with the force that reaches it. It reports whether that may push it, too.
func (l *level) blow(x *explosion, e being, force float64) bool {
	source, reach := key.Key("minecraft:explosion"), float64(x.power)*2
	var from *geom.Vec3
	if x.by != nil {
		source = "minecraft:player_explosion"
	} else if x.block != block.Air {
		source, from = "minecraft:bad_respawn_point", &x.at
	}
	if x.harm != "" {
		source = x.harm
	}
	return l.b.env.Beings.Blow(e, source, float32((force*force+force)/2*7*reach+1), x.by, x.source, from)
}

// limbed is the logic of a being that is hurt in its parts, which are nil for the usual.
type limbed interface {
	Limbs() []geom.AABB
	HurtLimb(i int, hurt func())
}

// blowLimbs hurts all parts that are close enough. After the first one only what is more adds up.
func (l *level) blowLimbs(x *explosion, e being, m limbed) {
	for i, b := range m.Limbs() {
		share := math.Sqrt(squared((b.Min.X+b.Max.X)/2-x.at.X, b.Min.Y-x.at.Y, (b.Min.Z+b.Max.Z)/2-x.at.Z)) / (float64(x.power) * 2)
		if share <= 1 {
			m.HurtLimb(i, func() { l.blow(x, e, (1-share)*l.exposure(x.at, b)) })
		}
	}
}

func (x *explosion) how() BlastKind {
	switch {
	case x.works:
		return WorksBlocks
	case x.spares:
		return KeepsBlocks
	case x.decay:
		return LosesDrops
	}
	return BreaksBlocks
}

// workBlown presses the buttons, opens the doors and blows out the candles that a gust reaches.
func (l *level) workBlown(x *explosion) {
	order := append([]pos(nil), x.broken...)
	l.b.rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	for _, p := range order {
		s := l.get(p)
		if k := l.kind(s); k.gusted != nil {
			done := l.b.acting(x.by, p)
			k.gusted(l, p, s)
			done()
		}
	}
}

func gustedDoor(l *level, p pos, s state) {
	t := l.b.table
	if t.Is(s, block.Powered) || !l.kind(s).wood.byHand && !l.kind(s).is(gate) || l.kind(s).is(door) && t.Get(s, block.Half) != block.Lower {
		return
	}
	open := !t.Is(s, block.Open)
	l.set(p, t.Put(s, block.Open, open), notify)
	l.soak(p, s)
	l.doorSound(p, s, open, nil)
}

func gustedButton(l *level, p pos, s state) {
	if !l.b.table.Is(s, block.Powered) {
		l.press(p, s)
	}
}

func gustedLever(l *level, p pos, s state) { useLever(l, p, s, nil) }

func gustedBell(l *level, p pos, s state) { ringBell(l, p, s, l.b.table.Facing(s), l.b.deed.by) }

func gustedCandle(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Lit) {
		l.set(p, l.doused(p, s), notify)
	}
}

func squared(x, y, z float64) float64 { return x*x + y*y + z*z }

// vantage is a box as an explosion sees it from a place.
type vantage struct {
	from geom.Vec3
	box  geom.AABB
}

// views remembers how much explosions see of boxes, until a block changes. The charges of a cannon lie at the same
// place and go off one after the other, and each of them looks at all the others.
type views struct {
	edits uint64
	seen  map[vantage]float64
}

const mostViews = 1 << 12

// exposure returns how much of a being the blast can see.
func (l *level) exposure(from geom.Vec3, b geom.AABB) float64 {
	v := &l.views
	if edits := l.world.Edits(); edits != v.edits || len(v.seen) >= mostViews || v.seen == nil {
		if v.edits = edits; v.seen == nil {
			v.seen = map[vantage]float64{}
		} else if len(v.seen) > 0 {
			clear(v.seen)
		}
	}
	at := vantage{from, b}
	share, ok := v.seen[at]
	if !ok {
		share = l.uncovered(from, b)
		v.seen[at] = share
	}
	return share
}

// uncovered works out how much of a box can be seen from a place.
func (l *level) uncovered(from geom.Vec3, b geom.AABB) float64 {
	dx, dy, dz := 1/((b.Max.X-b.Min.X)*2+1), 1/((b.Max.Y-b.Min.Y)*2+1), 1/((b.Max.Z-b.Min.Z)*2+1)
	if !(dx > 0 && dy > 0 && dz > 0) {
		return 0
	}
	ox, oz := (1-math.Floor(1/dx)*dx)/2, (1-math.Floor(1/dz)*dz)/2
	seen, all := 0, 0
	for i := 0.0; i <= 1; i += dx {
		for j := 0.0; j <= 1; j += dy {
			for k := 0.0; k <= 1; k += dz {
				at := geom.Vec3{X: b.Min.X + (b.Max.X-b.Min.X)*i + ox, Y: b.Min.Y + (b.Max.Y-b.Min.Y)*j, Z: b.Min.Z + (b.Max.Z-b.Min.Z)*k + oz}
				if !l.blocked(at, from) {
					seen++
				}
				all++
			}
		}
	}
	return float64(seen) / float64(all)
}

// blocked reports whether something solid lies between two points.
func (l *level) blocked(from, to geom.Vec3) (hit bool) {
	block.Walk(from, to, func(p pos) bool {
		for _, w := range l.b.table.Walls(l.get(p)) {
			if _, _, in := block.Clip(block.Placed(w, p), from, to); in {
				hit = true
				return false
			}
		}
		return true
	})
	return hit
}

// heap is what several broken blocks leave together.
type heap struct {
	at    pos
	stack item.Stack
}

const mostInHeap = 16

// pile adds a stack to the heaps. A big explosion would fill the world with items if every block left its own.
func (l *level) pile(heaps []heap, p pos, s item.Stack) []heap {
	most := min(mostInHeap, l.b.env.Items.StackSize(s))
	for i := range heaps {
		h := &heaps[i].stack
		if n := min(most-h.Count, s.Count); n > 0 && item.Same(*h, s) {
			h.Count, s.Count = h.Count+n, s.Count-n
			if s.Count == 0 {
				return heaps
			}
		}
	}
	if !empty(s) {
		heaps = append(heaps, heap{p, s})
	}
	return heaps
}

// breakBlown destroys the blocks in random order, so that no side loses more drops than the others.
func (l *level) breakBlown(x *explosion) {
	var heaps []heap
	order := append([]pos(nil), x.broken...)
	l.b.rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	owner := x.by
	if x.source == nil || l.b.data.Entities[x.source.Type].Class == "EndCrystal" { // whoever hits a crystal is to blame for wounds only
		owner = nil
	}
	earns := owner != nil && owner.Type == l.b.known.player && l.b.env.Spoils != nil && l.flag("minecraft:block_drops")
	for _, p := range order {
		s := l.get(p)
		if l.b.table.Any(s, registry.Air) {
			continue
		}
		k := l.kind(s)
		broken := Broken{Pos: p, State: s, Entity: l.entity(p), By: x.by}
		if k.is(explosive) {
			from := Nowhere
			if x.source == nil {
				from = block.At(x.at)
			}
			if !l.lights(p, s, FuseByBlast, x.source, from) {
				continue
			}
			broken.By = owner
		} else {
			if x.yield < 1 {
				broken.Blast = 1 / max(x.yield, 0.001)
			}
			if x.yield > 0 {
				loot := l.loot(&broken)
				for _, st := range loot {
					heaps = l.pile(heaps, p, st)
				}
				l.b.returnDrops(loot)
			}
			l.bereave(&broken)
			l.answer(p, s, broken.Entity)
		}
		if !l.swap(p, s, block.Air, notify) {
			continue
		}
		if k.blown != nil {
			k.blown(l, p, s, &broken)
		}
		if earns && l.b.data.BlockOf(s).Class != "CreakingHeartBlock" { // a heart has nothing unless a player digs it
			if points := l.experience(s, item.Stack{}); points > 0 {
				l.b.env.Beings.Award(l.Level, block.Middle(p), points)
			}
		}
	}
	for _, h := range heaps {
		l.b.env.Beings.Pop(l.Level, h.at, h.stack)
	}
}

func (l *level) showBlast(x *explosion, pushed map[entity.ID]geom.Vec3) {
	l.noise(noise.Explode, x.at, x.source, 0)
	m := &l.b.messages.blast
	m.At, m.Radius, m.Blocks = x.at, x.power, x.reached
	name, own := l.b.small, x.looks[0]
	if x.power >= 2 && (!x.spares || x.works) {
		name, own = l.b.large, x.looks[1]
	}
	m.Particle, m.Sound, m.Debris = name, l.b.sounds.Explode, x.gust == 0
	if x.gust != 0 {
		m.Particle, m.Sound = l.b.breath, l.b.sounds.WindBurst
		if x.power >= 2 {
			m.Particle = l.b.storm
		}
	}
	m.Options, m.Pieces, m.Tone = nil, nil, x.sound
	if own != nil {
		m.Particle, m.Options, m.Pieces = own.Type, own.Options, own.Pieces
		if own.Alone {
			m.Blocks = 0
		}
	}
	l.b.env.Beings.Blasted(l.Level, m, x.source, pushed)
}
