package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// takeOne uses up one item of the hand. It is false when somebody has changed the hand since the click.
func (s *Entities) takeOne(c *click) bool {
	if c.p.gone() || c.p.Inventory.Get(c.slot) != c.st || c.st.Count <= 0 {
		return false
	}
	if !c.p.Abilities.Instabuild {
		c.p.Inventory.Set(c.slot, shrunk(c.st))
	}
	return true
}

func (c *click) price() *price { return &price{c.p, c.slot, c.st} }

// givesBack puts what is left of a meal in the place of what a player has just used up.
func (s *Entities) givesBack(c *click, left item.Stack) {
	if left.Count <= 0 || c.p.gone() {
		return
	}
	if c.p.Abilities.Instabuild {
		c.p.lacks(left)
		return
	}
	if c.p.Inventory.Get(c.slot).Count <= 0 {
		c.p.Inventory.Set(c.slot, left)
	} else if over := c.p.Inventory.Give(left, c.p.Held); over.Count > 0 {
		s.Throw(c.p, over)
	}
}

// ownEgg reports whether a player holds the spawn egg of the being.
func (s *Entities) ownEgg(c *click) bool {
	return c.st.Count > 0 && s.data.Hatches(c.st.Item) == c.e.Type
}

const (
	lookForItems = 10 // ticks between two looks
	itemReach    = 1.0
)

// gathers makes a being pick up items that it touches. what is asked on a worker.
func (t *thought) gathers(what func(t *thought, st item.Stack) bool) {
	if (t.e.Age+int32(t.e.ID))%lookForItems != 0 || t.m.Dead() {
		return
	}
	t.takesUp(gathersOne, what)
}

// takesUp plans a deed for the first item at the feet of a being that it wants, in every tick.
func (t *thought) takesUp(do func(*Entities, *entity.Entity, *Mob, *deed), wants func(t *thought, st item.Stack) bool) {
	t.w.items(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity, it *Item) bool {
		if !it.forMobs(o) || !wants(t, it.Stack) {
			return true
		}
		t.plan(deed{do: do, other: o.ID})
		return false
	})
}

// items calls visit with the items that lie in a box until it returns false. It takes next to no time where there are none.
func (w *worker) items(box geom.AABB, visit func(o *entity.Entity, it *Item) bool) {
	w.room.ents.AroundOf(&w.s.known.things, box, func(o *entity.Entity) bool {
		it, ok := o.Logic.(*Item)
		return !ok || visit(o, it)
	})
}

// gathersOne puts one item into the main hand. What was there falls down.
func gathersOne(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		if it, ok := o.Logic.(*Item); ok {
			if got := s.grab(e, m, o, it, 1); got.Count > 0 {
				s.equip(e, m, MainHand, got)
			}
		}
	}
}

// grab takes up to count items off the ground where mobs may do that, for a being that does so of its own will.
func (s *Entities) grab(e *entity.Entity, m *Mob, o *entity.Entity, it *Item, count int32) item.Stack {
	if m.Still || !s.rule(s.Level(e), "minecraft:mob_griefing") {
		return item.Stack{}
	}
	return s.snatch(e, m, o, it, count)
}

// snatch is grab whatever mobs may do. It returns none when somebody objects or was faster. The items fall down again when somebody takes the being
// away as soon as they are off the ground.
func (s *Entities) snatch(e *entity.Entity, m *Mob, o *entity.Entity, it *Item, count int32) item.Stack {
	r, st := s.roomOf(e), it.Stack
	if !it.forMobs(o) {
		return item.Stack{}
	}
	count = min(count, st.Count)
	if !s.env.Listener.Picking(e, o, st.Count-count) || !s.still(r, e, m) || !s.in(r, o) || o.Logic != it || it.Stack != st {
		return item.Stack{}
	}
	s.taken(o, e, count)
	if st.Count > count {
		s.setStack(o, it, st.WithCount(st.Count-count))
	} else {
		s.setStack(o, it, item.Stack{})
		s.exitAs(o, entity.Killed, Taken)
	}
	if st = st.WithCount(count); !s.still(r, e, m) {
		s.shed(e, r.Level, o.Body.Pos, s.scattered(), st)
		return item.Stack{}
	}
	return st
}

// equip gives a being a piece of gear that it drops again in any case. What it wore falls down, or breaks if it came with it.
func (s *Entities) equip(e *entity.Entity, m *Mob, slot uint8, st item.Stack) {
	was, l := m.Gear[slot], s.Level(e)
	falls := s.rand.Float32() < DropChance(e, slot)
	SetDropChance(e, slot, alwaysDropped) // before dress, which may be the end of it
	m.Stays = true
	s.rearm(e, m, slot, st)
	if was.Count > 0 && falls {
		s.shed(e, l, e.Body.Pos, s.hopping(), was)
	}
}

// with returns a stack with a component more, which not every version has.
func (s *Entities) with(st item.Stack, name key.Key, saved any) item.Stack {
	id := s.data.ID(components, name)
	if id == registry.None {
		return st
	}
	return s.env.Items.With(st, id, saved)
}
