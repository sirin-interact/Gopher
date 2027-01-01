package entities

import (
	"math"
	"slices"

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

// chests lets a being use a chest. Both halves of a double chest are the same one. A chest whose user is gone counts as closed.
type chests interface {
	OpenChest(l *tick.Level, at geom.BlockPos, by *entity.Entity, open bool) bool // false: it cannot open, or another being uses it
	ChestTaken(l *tick.Level, at geom.BlockPos, by *entity.Entity) bool
	ChestSlots(l *tick.Level, at geom.BlockPos) int // 0: no chest
	ChestSlot(l *tick.Level, at geom.BlockPos, slot int) item.Stack
	SwapChestSlot(l *tick.Level, at geom.BlockPos, slot int, was, now item.Stack) bool // false: somebody was faster
}

const (
	copperGolemSide  = 32
	copperGolemUp    = 8
	copperGolemAbove = 1 // blocks up to which a chest may be higher than the golem
	copperGolemBelow = 2
	copperGolemArm   = 1.5 // blocks along each axis to the middle of a chest
	copperGolemStays = 60  // ticks at each chest
	copperGolemHeard = 9   // tick at a chest in which one hears it
	copperGolemMost  = 16  // items that it takes at once
	copperGolemTries = 10  // chests in a row without success
	copperGolemWays  = 10  // ways that it takes to a chest at most
	copperGolemRests = 140
	copperGolemWaits = 2 // ticks before it chooses the next chest, and before it goes there

	copperGolemArmAbove = 1.19 // the same for one that stands higher than the chest

	copperGolemQueue = 3.685 // blocks along each axis to the middle of a chest from which it waits for another one

	copperGolemNew     = 60 // ticks before a new one looks for a chest, at least
	copperGolemNewMore = 40
	copperGolemUndrawn = -1 // in place of these ticks
)

// What a copper golem is seen doing.
const (
	copperGolemIdle uint8 = iota
	copperGolemTakes
	copperGolemTakesNothing
	copperGolemPuts
	copperGolemPutsNothing
)

// copperGolemBoxes are the states of the chests that copper golems empty and fill, and the block that they turn into.
type copperGolemBoxes struct {
	copper, wooden *world.BlockSet
	statue         registry.ID
}

func (g *copperGolemBoxes) read(s *Entities) {
	g.copper = world.NewBlockSet(s.data, func(_ *registry.Block, id registry.ID) bool {
		return s.data.Tagged(blocks, "minecraft:copper_chests", id)
	})
	g.wooden = world.NewBlockSet(s.data, func(b *registry.Block, _ registry.ID) bool {
		return b.Class == "ChestBlock" || b.Class == "TrappedChestBlock"
	})
	g.statue = s.data.ID(blocks, "minecraft:oxidized_copper_golem_statue")
}

// copperGolemCarries takes items from chests of copper to those of wood.
func copperGolemCarries(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*CopperGolem)
		return x.wait == 0 && !t.copperGolemFalls() && t.copperGolemPicks(x)
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*CopperGolem)
		return x.wait == 0 && (x.busy <= 0 || x.busy >= copperGolemStays || t.copperGolemAt(x.chest))
	}, run: func(t *thought) {
		x := t.m.Nature.(*CopperGolem)
		act := func(do func(*Entities, *entity.Entity, *Mob, *deed)) { t.plan(deed{do: do, at: middle(x.chest)}) }
		if t.walking() || x.queues || x.busy > 0 && x.busy < copperGolemStays {
			t.lookAt(plus(middle(x.chest), geom.Vec3{Y: 0.5}), headTurn)
		}
		if x.busy != 0 {
			x.busy++
		}
		switch {
		case x.busy == copperGolemHeard:
			act(copperGolemSounds)
		case x.busy == copperGolemStays:
			act(copperGolemMoves)
		case x.busy == copperGolemStays+copperGolemWaits:
			t.copperGolemPicks(x)
		case x.busy != 0:
		case t.copperGolemQueues(x):
		case t.copperGolemAt(x.chest):
			t.halt()
			t.b.Vel.X, t.b.Vel.Z = 0, 0
			x.busy = 1
			act(copperGolemOpens)
		case t.walking() || t.copperGolemFalls():
		case t.copperGolemNear(x.chest, copperGolemArm):
			t.m.mind.want = steering{to: geom.Vec3{X: middle(x.chest).X, Y: t.b.Pos.Y, Z: middle(x.chest).Z}, pace: 1, on: true}
		case t.mayLook():
			if x.ways++; x.ways > copperGolemWays || !t.copperGolemGoes(x.chest) {
				t.w.s.copperGolemMisses(t.w.room, x, x.chest)
			}
		}
	}, end: func(t *thought) {
		t.halt()
		if x := t.m.Nature.(*CopperGolem); x.opened != 0 {
			t.plan(deed{do: copperGolemCloses, at: middle(x.chest)})
		}
	}}
}

// copperGolemPicks chooses the next chest. Without one the golem rests.
func (t *thought) copperGolemPicks(x *CopperGolem) bool {
	if _, ok := t.w.s.feeling.(chests); !ok {
		return false
	}
	at, ok := t.copperGolemSeeks(x.wants(t.m))
	if !ok {
		x.rests()
		return false
	}
	x.chest, x.busy, x.ways, x.queues = at, -copperGolemWaits, 0, false
	return true
}

// copperGolemQueues lets a copper golem stand still in front of a chest while another one uses it.
func (t *thought) copperGolemQueues(x *CopperGolem) bool {
	taken := t.copperGolemNear(x.chest, copperGolemQueue) && t.w.s.feeling.(chests).ChestTaken(t.w.room.Level, x.chest, t.e)
	switch {
	case taken && !x.queues:
		t.b.Vel.X, t.b.Vel.Z = 0, 0
	case taken:
		t.halt()
	case x.queues:
		x.busy = -copperGolemWaits
	}
	was := x.queues
	x.queues = taken
	return taken || was
}

func (t *thought) copperGolemFalls() bool {
	return !t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0
}

// copperGolemSeeks finds the closest chest that a copper golem has not visited.
func (t *thought) copperGolemSeeks(wants *world.BlockSet) (at geom.BlockPos, found bool) {
	side, up := int32(copperGolemSide), int32(copperGolemUp)
	if t.e.Vehicle != 0 {
		side, up = 1, copperGolemBelow
	}
	return t.w.room.closestBlock(&t.w.blocks, blockAt(t.b.Pos), side, up, wants, t.m.Nature.(*CopperGolem).visited)
}

// copperGolemAt reports whether a copper golem can use a chest from where it is. One that stands higher has to come closer.
func (t *thought) copperGolemAt(chest geom.BlockPos) bool {
	if t.b.Pos.Y >= float64(chest.Y)+0.5 {
		return t.copperGolemNear(chest, copperGolemArmAbove)
	}
	return t.copperGolemNear(chest, copperGolemArm)
}

// copperGolemNear reports whether a chest is at most so many blocks away along each axis.
func (t *thought) copperGolemNear(chest geom.BlockPos, arm float64) bool {
	up, at := chest.Y-blockAt(t.b.Pos).Y, middle(chest)
	return up <= copperGolemAbove && up >= -copperGolemBelow && math.Abs(at.X-t.b.Pos.X) <= arm && math.Abs(at.Z-t.b.Pos.Z) <= arm
}

// copperGolemGoes looks for a way to the closest side of a chest. It returns whether there is one all the way.
func (t *thought) copperGolemGoes(chest geom.BlockPos) bool {
	f, best, found := t.w.paths, geom.Vec3{}, false
	for _, side := range [...]geom.Face{geom.North, geom.South, geom.West, geom.East} {
		p := f.Ground(beside(chest, side), copperGolemBelow+1)
		if up := chest.Y - p.Y; up > copperGolemAbove || up < -copperGolemBelow || !f.Stands(p) {
			continue
		}
		if to := middle(p); !found || between(to, t.b.Pos) < between(best, t.b.Pos) {
			best, found = to, true
		}
	}
	if !found {
		return false
	}
	if !t.walk(best, 1, 0) {
		t.halt()
		return false
	}
	return true
}

// copperGolemMisses ends a visit without success. After many of them the golem rests and forgets where it was.
func (s *Entities) copperGolemMisses(r *room, x *CopperGolem, at geom.BlockPos) {
	x.busy, x.visited, x.tried = copperGolemStays, append(x.visited, at), x.tried+1
	state, _ := r.Blocks.Get(at)
	b := s.data.BlockOf(state)
	name, _ := b.Value(state, "facing")
	if front := slices.Index(copperGolemFaces, name); front >= 0 {
		side := counterClockwise(geom.Face(front))
		switch half, _ := b.Value(state, "type"); half {
		case "left":
			x.visited = append(x.visited, beside(at, block.Opposite(side)))
		case "right":
			x.visited = append(x.visited, beside(at, side))
		}
	}
	if x.tried >= copperGolemTries {
		x.rests()
	}
}

var copperGolemFaces = []string{"down", "up", "north", "south", "west", "east"}

// wants returns the states of the chests that a copper golem has to go to.
func (x *CopperGolem) wants(m *Mob) *world.BlockSet {
	if m.Gear[MainHand].Count > 0 {
		return x.boxes.wooden
	}
	return x.boxes.copper
}

func (x *CopperGolem) rests() { x.visited, x.tried, x.wait = nil, 0, copperGolemRests }

func (x *CopperGolem) looks(s *Entities, e *entity.Entity, state uint8) {
	if x.state != state {
		x.state = state
		x.show(s, e)
	}
}

// copperGolemOpens opens a chest and shows what the golem is about to do there.
func copperGolemOpens(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, at := m.Nature.(*CopperGolem), s.roomOf(e), blockAt(d.at)
	c, ok := s.feeling.(chests)
	if !ok || !s.env.Listener.Visiting(e, at) || !s.still(r, e, m) || !c.OpenChest(r.Level, at, e, true) || !s.still(r, e, m) {
		s.copperGolemMisses(r, x, at)
		return
	}
	x.opened = e.ID
	state := copperGolemTakes
	if m.Gear[MainHand].Count > 0 {
		state = copperGolemPuts
	}
	if !s.copperGolemUses(r, e, m, c, at, false) {
		state++
	}
	x.looks(s, e, state)
}

func copperGolemSounds(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*CopperGolem); x.state != copperGolemIdle {
		name := [...]key.Key{copperGolemTakes: "no_item_get", copperGolemTakesNothing: "no_item_no_get", copperGolemPuts: "item_drop", copperGolemPutsNothing: "item_no_drop"}[x.state]
		s.play(e, "minecraft:entity.copper_golem."+name, 1, 1, true)
	}
}

func copperGolemMoves(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, at := m.Nature.(*CopperGolem), s.roomOf(e), blockAt(d.at)
	if c, ok := s.feeling.(chests); ok && x.opened == e.ID && s.copperGolemUses(r, e, m, c, at, true) {
		x.visited, x.tried = nil, 0
		s.noise(e, noise.Action)
	} else {
		s.copperGolemMisses(r, x, at)
	}
	copperGolemCloses(s, e, m, d)
}

func copperGolemCloses(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*CopperGolem)
	if c, ok := s.feeling.(chests); ok && x.opened == e.ID {
		c.OpenChest(s.Level(e), blockAt(d.at), e, false)
	}
	x.opened = 0
	x.looks(s, e, copperGolemIdle)
}

// copperGolemUses empties or fills a chest a bit and returns whether that works. When it is not in earnest it only finds out.
func (s *Entities) copperGolemUses(r *room, e *entity.Entity, m *Mob, c chests, at geom.BlockPos, earnest bool) bool {
	if state, _ := r.Blocks.Get(at); !m.Nature.(*CopperGolem).wants(m).Has(state) {
		return false
	}
	slots := c.ChestSlots(r.Level, at)
	if m.Gear[MainHand].Count > 0 {
		return s.copperGolemFills(r, e, m, c, at, slots, earnest)
	}
	for slot := range slots {
		st := c.ChestSlot(r.Level, at, slot)
		if st.Count <= 0 {
			continue
		}
		if !earnest {
			return true
		}
		got := st.WithCount(min(st.Count, copperGolemMost))
		if !s.copperGolemSwaps(r, e, m, c, at, slot, st, st.WithCount(st.Count-got.Count)) {
			return false
		}
		s.equip(e, m, MainHand, got)
		return true
	}
	return false
}

// copperGolemSwaps changes a slot of a chest. It changes it back when the golem is gone or holds something else after that.
func (s *Entities) copperGolemSwaps(r *room, e *entity.Entity, m *Mob, c chests, at geom.BlockPos, slot int, was, now item.Stack) bool {
	held := m.Gear[MainHand]
	if !c.SwapChestSlot(r.Level, at, slot, was, now) {
		return false
	}
	if s.still(r, e, m) && m.Gear[MainHand] == held {
		return true
	}
	c.SwapChestSlot(r.Level, at, slot, now, was)
	return false
}

// copperGolemFills puts what a copper golem holds into a chest that is empty or has such an item already. It returns whether that is the
// right chest, in earnest whether the hand is empty then.
func (s *Entities) copperGolemFills(r *room, e *entity.Entity, m *Mob, c chests, at geom.BlockPos, slots int, earnest bool) bool {
	was := m.Gear[MainHand]
	st := was
	belongs := s.env.Listener.Sorting(e, r.Level, at, st, func() bool {
		empty, known := true, false
		for slot := range slots {
			there := c.ChestSlot(r.Level, at, slot)
			empty, known = empty && there.Count <= 0, known || there.Count > 0 && there.Item == st.Item
		}
		return empty || known
	})
	if !belongs || !s.still(r, e, m) || m.Gear[MainHand] != st {
		return false
	}
	if !earnest {
		return true
	}
	for slot := 0; slot < slots && st.Count > 0; slot++ {
		there, room := c.ChestSlot(r.Level, at, slot), s.env.Items.StackSize(st)
		if there.Count > 0 {
			if !item.Same(there, st) {
				continue
			}
			room -= there.Count
		}
		n := min(room, st.Count)
		if n <= 0 {
			continue
		}
		if !s.copperGolemSwaps(r, e, m, c, at, slot, there, st.WithCount(max(there.Count, 0)+n)) {
			break
		}
		st = st.WithCount(st.Count - n)
		m.Gear[MainHand] = st
	}
	if st != was && s.still(r, e, m) && m.Gear[MainHand] == st { // others see it once
		m.Gear[MainHand] = was
		s.rearm(e, m, MainHand, st)
	}
	return st.Count <= 0
}
