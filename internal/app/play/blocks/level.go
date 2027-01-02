package blocks

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// level is one dimension with everything needed to change blocks in it.
type level struct {
	*tick.Level
	b     *Blocks
	world *world.World
	space *entity.Space // for the entities blocks move
	ends  entity.Border

	settings Settings
	paces    []float32 // share of the random ticks that a block gets, by block; nil when all get theirs
	fruit    float32   // the same for the berries of cave vines

	updates   updates
	nets      []*net // for the next changes of redstone wires
	knots     knots
	way       face         // in which the power flows that the wire at work gets
	events    []blockEvent // waiting for the block event stage
	announced map[blockEvent]struct{}
	balked    []pos                   // pistons that a listener has stopped in this tick
	mover     *movingData             // the block on its way that pushes somebody now
	haul      face                    // where to
	hauled    map[entity.ID]geom.Vec3 // how far pistons have pushed somebody in the tick hauledAt
	hauledAt  int64
	bodies    []*entity.Entity
	tickers   []*ticker
	turns     turns
	planned   register
	sleepers  sleepers
	burnouts  map[pos]*burnout
	ears      map[geom.ChunkPos][]*ear // blocks that listen, by chunk
	audience  audience
	stirred   []*ear // that something is on its way to
	calm      []*ear // buffer
	seething  []*catalyst
	cooled    int64 // when burnouts was cleaned
	flow      flow
	liquids   [block.Lava + 1]nature
	views     views
	crater    crater
	riders    []being // buffer
	own       []Port  // buffers of the hopper at work
	beside    []Port
	lying     []being
	tried     bool             // the hopper at work had something to move
	idle      bool             // it had not, and nothing will change that by itself
	nextTurn  int64            // earliest tick at which another kind of block needs to run again
	visitor   bool             // somebody is where a sleeping hopper looks
	lids      map[pos]enderLid // of the ender chests that are open
	boxes     []lid            // of the shulker boxes that are not shut
	rung      map[pos]int64    // when bells rang
	resting   map[pos]int64    // until when gateways lead nobody away
	portals   world.BlockIndex

	pens map[pos]entity.UUID // who may write on a sign now

	// Kept because making them anew every tick would cost memory.
	ticks     func(*world.Column) bool
	tickBlock func(world.ScheduledTick)
	tickFluid func(world.ScheduledTick)
	findLying func(being) bool

	findVisitor func(being) bool

	clock func(key.Key) int64

	mute  bool         // redstone wire gives no power while another wire is measured
	leans signalTraits // of all whose power was not in their state since somebody has set this to 0
	fits  bool         // a block is being fitted to its neighbours
	blind bool         // and one of them is not loaded

	speed      int32     // random ticks per section, for the present tick
	kindles    bool      // the same for the fire of lava
	infiniburn block.Set // fire on these never ends
}

// change says what happens besides the change itself.
type change uint16

const (
	notify   change = 1 << iota // neighbours react to the change
	rigid                       // neighbours keep their shape
	moved                       // by a piston
	unplaced                    // the new block does not do what it does when it is placed
	sealed                      // a block entity vanishes with its content
	offWire                     // redstone wire keeps its shape
	byWire                      // a flow of power caused it, which has reached all wires already
)

// deepest is how far a change of shapes travels.
const deepest = 512

// learn reads on what fire never ends in the dimension.
func (l *level) learn() {
	l.infiniburn = l.b.group("infiniburn_overworld")
	kinds := l.b.data.Reg["minecraft:dimension_type"]
	if kinds == nil || l.Dim.Type < 0 || int(l.Dim.Type) >= len(kinds.Keys) {
		return
	}
	doc, err := l.b.settings("dimension_type", kinds.Keys[l.Dim.Type])
	if err != nil {
		l.b.env.Log.Warnf("%s burns as the overworld does: %v", l.Dim.Key, err)
		return
	}
	if name, ok := strings.CutPrefix(doc.Infiniburn, "#"); ok {
		if set, ok := l.b.table.Tag(key.Key(name)); ok {
			l.infiniburn = set
		}
	}
}

// get returns the state at p. Places that are not loaded look like air.
func (l *level) get(p pos) state {
	s, ok := l.world.Get(p)
	if !ok && l.fits {
		l.blind = true
	}
	return s
}

func (l *level) loaded(p pos) bool { return l.world.Column(p.Chunk()) != nil }

func (l *level) kind(s state) *kind { return &l.b.kinds[l.b.table.Block(s)] }

func (l *level) air(p pos) bool { return l.b.table.Any(l.get(p), registry.Air) }

func (l *level) inside(p pos) bool {
	return p.Y >= l.Dim.MinY && p.Y < l.Dim.MinY+l.Dim.Height()
}

// findEnds takes down where the level ends in this tick. Block entities rest beyond it, everything else goes on there.
func (l *level) findEnds() {
	if e := &l.ends; l.b.env.Edges != nil {
		e.West, e.North, e.East, e.South = l.b.env.Edges(l.Level)
	}
}

// within visits the beings in a box like InBox of the store. Where there is a crowd, as on the hoppers of a farm, it does not
// look at all of it. It is only for what the tick goroutine does while no worker reads the store.
func (l *level) within(box geom.AABB, visit func(being) bool) {
	if x := l.space.Beings; x != nil {
		x.Within(box, visit)
		return
	}
	l.Ents.InBox(box, visit)
}

func (l *level) place(p pos, s state) Place { return Place{Level: l.Level, Pos: p, State: s} }

func (l *level) rule(name key.Key) int32 { return l.b.env.Rules.Rule(l.Level, name) }

func (l *level) flag(name key.Key) bool { return l.rule(name) != 0 }

func (l *level) chance(share float32) bool { return l.b.rand.Float32() < share }

func (l *level) oneIn(n int) bool { return l.b.rand.IntN(n) == 0 }

func (l *level) set(p pos, s state, how change) bool { return l.put(p, s, how, deepest, nil) }

// setWith is set for a block that comes with data. bring writes them before anybody hears of the block, who could break it.
func (l *level) setWith(p pos, s state, how change, bring func()) bool {
	return l.put(p, s, how, deepest, bring)
}

// swap is set for a block that a listener may have replaced meanwhile. Then it stays as it is now.
func (l *level) swap(p pos, was, s state, how change) bool {
	return l.get(p) == was && l.set(p, s, how)
}

// put changes one block with everything that belongs to it. depth limits how far shapes change. bring may be nil.
func (l *level) put(p pos, s state, how change, depth int, bring func()) bool {
	old, ok := l.world.Set(p, s)
	if !ok || old == s {
		return false
	}
	if l.planned.len != 0 {
		l.wrote(p)
	}
	l.wakeAt(p)
	t := l.b.table
	before, after := l.kind(old), l.kind(s)
	if loses(before, after) {
		e := l.takeEntity(p) // at once, because others may put another container here as soon as they hear of this
		if before.is(chest) {
			l.splitLid(p, old)
		}
		if e != nil {
			if before.emptied != nil && how&sealed == 0 {
				before.emptied(l, p, old, e)
			}
			l.discard(e, true)
		}
	}
	if (before != after || after.is(rail)) && how&(notify|moved) != 0 && before.removed != nil {
		before.removed(l, p, old, how&moved != 0)
	}
	if after.placed != nil && how&unplaced == 0 && l.kind(l.get(p)) == after {
		after.placed(l, p, s, old, how&moved != 0)
	}
	if after.entity != nil && l.kind(l.get(p)) == after {
		if l.ensureEntity(p, s); bring != nil {
			bring()
		}
	}
	if now := l.get(p); now != s {
		if how&notify != 0 && (t.Any(old, registry.AnalogOutput) || t.Any(s, registry.AnalogOutput)) {
			l.measured(p, after.id) // who changed the block again knows nothing of the old one
		}
		if l.kind(now).entity != nil { // that of the old one was in its place
			l.ensureEntity(p, now)
		}
		return true
	}
	if l.noises() {
		l.tellChange(p, old, s, before, after)
	}
	quiet := (how&notify != 0 || how&rigid == 0) && l.quiet(p)
	if how&notify != 0 {
		if !quiet {
			l.around(p, before.id, noFace)
		}
		if t.Any(old, registry.AnalogOutput) || t.Any(s, registry.AnalogOutput) {
			l.measured(p, after.id)
			quiet = false // a comparator may have changed what is around
		}
	}
	if how&rigid == 0 && depth > 0 {
		how &^= notify
		if before.diagonal != nil {
			before.diagonal(l, p, old, how, depth-1)
			quiet = false
		}
		if !quiet {
			l.reshapeAround(p, s, how, depth-1)
		}
		if after.diagonal != nil {
			after.diagonal(l, p, s, how, depth-1)
		}
	}
	return true
}

// loses reports whether the block entity goes when one block replaces another.
func loses(before, after *kind) bool {
	return before != after && before.entity != nil && !(after.is(keepsEntity) && before.entityType == after.entityType)
}

// become puts what a shape update made of the block at p.
func (l *level) become(p pos, old, s state, how change, depth int) {
	switch {
	case s == old:
	case l.b.table.Any(s, registry.Air):
		l.wreck(p, true, nil, depth)
	default:
		l.put(p, s, how, depth, nil)
	}
}

// remains is what stays at the place of a block that goes away.
func (l *level) remains(s state) state { return l.b.table.Fluid(s).Block }

// destroy breaks a block with its particles, and drops what it leaves.
func (l *level) destroy(p pos, drops bool) bool { return l.wreck(p, drops, nil, deepest) }

func (l *level) wreck(p pos, drops bool, by *entity.Entity, depth int) bool {
	return l.wreckWith(p, drops, item.Stack{}, by, depth)
}

// showsAll is the first protocol, that of 26.4, in which clients are told of fire that breaks and of blocks that a fluid carries off,
// which sculk feels as well.
const showsAll = 779

func (l *level) wreckWith(p pos, drops bool, tool item.Stack, by *entity.Entity, depth int) bool {
	broken := Broken{Pos: p, State: l.get(p), Tool: tool, By: by}
	if l.b.table.Any(broken.State, registry.Air) {
		return false
	}
	w := Wreck{To: l.remains(broken.State), Pieces: broken.State, Drops: drops, Shown: !l.kind(broken.State).is(fire) || l.b.data.Version.Protocol >= showsAll}
	if !l.b.env.Listener.Wrecking(l.place(p, broken.State), &w) || l.get(p) != broken.State {
		return false
	}
	broken.Entity = l.entity(p)
	var loot []item.Stack
	if w.Drops {
		loot = l.loot(&broken)
	}
	if !l.put(p, w.To, notify, depth, nil) {
		return false
	}
	if w.Shown {
		l.b.showBreak(l, p, w.Pieces, 0)
	}
	l.noiseAt(noise.BlockDestroy, p, by, broken.State)
	l.scatter(p, loot)
	if w.Experience > 0 {
		l.b.env.Beings.Award(l.Level, block.Middle(p), w.Experience)
	}
	l.answer(p, broken.State, broken.Entity)
	if k := l.kind(broken.State); w.Drops && k.wrecked != nil {
		k.wrecked(l, p, broken.State, &broken)
	}
	return true
}

// loot returns what a block leaves behind. It has to be asked before the block goes, because loot tables look at the
// other half and the content of a block.
func (l *level) loot(broken *Broken) []item.Stack {
	b := l.b
	if b.env.Spoils == nil || !l.flag("minecraft:block_drops") {
		return nil
	}
	return b.env.Spoils.Drops(l.Level, b.takeDrops(), broken)
}

// spoil puts something else in the place of a broken block and drops what that leaves. Nobody hears of the items while the block is still there, or
// he could break it once more.
func (l *level) spoil(broken *Broken, to state, how change) {
	loot := l.loot(broken)
	l.set(broken.Pos, to, how)
	l.scatter(broken.Pos, loot)
}

// oust is spoil for a block that a piston or a fluid breaks.
func (l *level) oust(broken *Broken, by pos, to state, how change) {
	loot, points, inside := l.loot(broken), int32(0), contentOf(broken.Entity)
	l.b.env.Listener.Ousting(l.place(broken.Pos, broken.State), by, &loot, &points)
	now := l.get(broken.Pos)
	switch {
	case now != broken.State && !l.air(broken.Pos): // the listener has put something else there, which stays
		return
	case now != broken.State || l.entity(broken.Pos) != broken.Entity: // or has broken it already
		loot, points = nil, 0
	case !slices.EqualFunc(inside, contentOf(broken.Entity), item.Equal): // or has taken something out that its item would bring back
		loot = l.loot(broken)
	}
	l.set(broken.Pos, to, how)
	l.scatter(broken.Pos, loot)
	if points > 0 {
		l.b.env.Beings.Award(l.Level, block.Middle(broken.Pos), points)
	}
}

// takeDrops hands out the buffer for drops. Drops may cause others, which then get a buffer of their own.
func (b *Blocks) takeDrops() []item.Stack {
	drops := b.drops
	b.drops = nil
	return drops[:0]
}

func (b *Blocks) returnDrops(drops []item.Stack) {
	if drops != nil {
		clear(drops)
		b.drops = drops
	}
}

// scatter drops the stacks and takes the buffer back.
func (l *level) scatter(p pos, drops []item.Stack) {
	for _, s := range drops {
		if !empty(s) && !l.b.barren {
			l.b.env.Beings.Pop(l.Level, p, s)
		}
	}
	l.b.returnDrops(drops)
}

// toss drops something that was kept in a block. No game rule keeps that from falling out.
func (l *level) toss(p pos, s item.Stack) {
	if l.b.barren {
		return
	}
	r := l.b.rand
	at := block.Middle(p)
	at.X, at.Y, at.Z = at.X+r.Float64()*0.5-0.25, at.Y+r.Float64()*0.5-0.375, at.Z+r.Float64()*0.5-0.25
	l.b.env.Beings.Throw(l.Level, at, geom.Vec3{X: r.Float64()*0.1 - 0.05, Y: 0.2, Z: r.Float64()*0.1 - 0.05}, s)
}

const (
	shedSpread       = 0.1149 // most speed that chance adds to a piece
	shedLeast        = 10     // items of a piece
	shedMost         = 30
	throwAside       = 0.1 // most speed to a side
	throwUp          = 0.2
	shedWide, shedUp = 0.75, 0.75 // of a block, where pieces begin
)

// shed drops a stack that a container held: from one place, in pieces that fly apart.
func (l *level) shed(p pos, s item.Stack) {
	if l.b.barren {
		return
	}
	r := l.b.rand
	at := block.Middle(p)
	at.X, at.Y, at.Z = at.X+(r.Float64()-0.5)*shedWide, float64(p.Y)+r.Float64()*shedUp, at.Z+(r.Float64()-0.5)*shedWide
	off := func() float64 { return (r.Float64() - r.Float64()) * shedSpread }
	for left := s.Count; left > 0; {
		n := min(left, shedLeast+r.Int32N(shedMost-shedLeast+1))
		l.b.env.Beings.Throw(l.Level, at, geom.Vec3{X: off(), Y: throwUp + off(), Z: off()}, s.WithCount(n))
		left -= n
	}
}

// throw drops a stack from a place in one piece.
func (l *level) throw(at geom.Vec3, s item.Stack) {
	if l.b.barren {
		return
	}
	r := l.b.rand
	aside := func() float64 { return (2*r.Float64() - 1) * throwAside }
	l.b.env.Beings.Throw(l.Level, at, geom.Vec3{X: aside(), Y: throwUp, Z: aside()}, s)
}

// remove takes a block away without a trace of it, except for a fluid inside.
func (l *level) remove(p pos, how change) bool { return l.set(p, l.remains(l.get(p)), how) }

// schedule makes the block at p tick later.
func (l *level) schedule(p pos, s state, delay int32) { l.scheduleAs(p, s, delay, 0) }

func (l *level) scheduleAs(p pos, s state, delay int32, priority int8) {
	l.world.BlockTicks.Schedule(p, l.b.table.Block(s), delay, priority)
}

func (l *level) waits(p pos, s state) bool {
	return l.world.BlockTicks.Waiting(p, l.b.table.Block(s))
}

// light returns the light at p, 0 to 15, with less light from the sky at night.
func (l *level) light(p pos) uint8 {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return 0
	}
	sky := c.LightAt(world.Sky, p.X, p.Y, p.Z)
	sky -= min(sky, l.b.env.Sky.Darkness(l.Level))
	return max(sky, c.LightAt(world.Glow, p.X, p.Y, p.Z))
}

// rawLight ignores the time of day.
func (l *level) rawLight(p pos) uint8 {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return 0
	}
	return max(c.LightAt(world.Sky, p.X, p.Y, p.Z), c.LightAt(world.Glow, p.X, p.Y, p.Z))
}

func (l *level) lamp(p pos) uint8 {
	if c := l.world.Column(p.Chunk()); c != nil {
		return c.LightAt(world.Glow, p.X, p.Y, p.Z)
	}
	return 0
}

func (l *level) seesSky(p pos) bool {
	c := l.world.Column(p.Chunk())
	return c != nil && l.Dim.SkyLight && c.LightAt(world.Sky, p.X, p.Y, p.Z) == 15
}

// rainsOn reports whether rain falls on a place.
func (l *level) rainsOn(p pos) bool {
	c := l.world.Column(p.Chunk())
	if c == nil || !l.b.env.Sky.Raining(l.Level) || !l.seesSky(p) || c.Height(world.MotionBlocking, p.X, p.Z) > p.Y {
		return false
	}
	rain, warmth := l.b.known.climate(c.Biome(p.X, p.Y, p.Z))
	return rain && warmth-chill(p.Y) >= freezing
}

// freezes reports whether a place is cold enough for snow and ice.
func (l *level) freezes(p pos) bool {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return false
	}
	rain, warmth := l.b.known.climate(c.Biome(p.X, p.Y, p.Z))
	return rain && warmth-chill(p.Y) < freezing
}

const (
	freezing = 0.15
	hillside = 80 // it gets colder from here on
)

func chill(y int32) float32 { return max(0, float32(y-hillside)*0.05/40) }

// free reports whether no being stands in the way of a new block. Of scaffolding nobody does.
func (l *level) free(p pos, s state) bool {
	if l.kind(s).is(scaffold) {
		return true
	}
	open := true
	for _, w := range l.b.table.Walls(s) {
		l.Ents.InBox(block.Placed(w, p), func(e *entity.Entity) bool {
			open = !l.b.env.Beings.Describe(e).InTheWay
			return open
		})
		if !open {
			return false
		}
	}
	return true
}

// entity returns the block entity at p, or nil.
func (l *level) entity(p pos) *world.BlockEntity {
	if c := l.world.Column(p.Chunk()); c != nil {
		return c.Entity(p)
	}
	return nil
}

// has reports whether a being is still in this level. A listener may have sent it elsewhere.
func (l *level) has(e being) bool { return e.Removed == entity.Alive && e.Dim == l.Dim.Key }

// hosts is has for a player, who also has to live.
func (l *level) hosts(p Player) bool { return !p.Gone() && p.Level() == l.Level }

// visit does something with the beings in a box that want chooses. Listeners may take some of them away before it is their turn, and begin
// another visit.
func (l *level) visit(box geom.AABB, want func(being) bool, do func(being)) {
	list := l.riders[:0]
	l.riders = nil
	l.Ents.InBox(box, func(e being) bool {
		if want(e) {
			list = append(list, e)
		}
		return true
	})
	for _, e := range list {
		if l.has(e) {
			do(e)
		}
	}
	clear(list)
	l.riders = list
}
