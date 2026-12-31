package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	mealNeeds  = 12 // points that a child costs each of its parents
	mealGives  = 24 // points in its bag from which on a villager gives food away
	pileKeeps  = 24 // items of a stack that it never gives away
	fetchReach = 4.0
	fetchEvery = 4
	fetchPace  = 0.5
	handsReach = 5.0 // blocks to whom it gives something
	handsFor   = 100 // ticks after the begin of a talk

	savedMeal = "FoodLevel"
	farmer    = "minecraft:farmer"
)

// larder is what a villager has eaten, and what it does with food now.
type larder struct {
	eaten int32     // points
	wants entity.ID // what lies around that it goes to
	guest entity.ID // the villager that it talks to
	hands int32     // ticks for which it still gives something to that one
}

// meals are the points of food in versions whose items do not say it themselves.
var meals = map[key.Key]int32{"minecraft:bread": 4, "minecraft:carrot": 1, "minecraft:potato": 1, "minecraft:beetroot": 1}

// farmerGoods are what only farmers have a use for.
var farmerGoods = [...]key.Key{"minecraft:wheat", "minecraft:wheat_seeds", "minecraft:beetroot_seeds", "minecraft:bone_meal"}

// carrying lets villagers pick up food and seeds, and share them.
func carrying() villagerPart {
	return villagerPart{
		goals: []goal{villagerFetches(4)}, act: keepsHouse,
		load: func(_ *Entities, x *Villager, c *nbt.Compound) { x.larder.eaten = number(c, savedMeal, 0) },
		save: func(_ *Entities, x *Villager, c *nbt.Compound) { c.Put(savedMeal, int8(x.larder.eaten)) },
		renews: func(x, was *Villager) {
			x.larder.wants, x.larder.guest, x.larder.hands = was.larder.wants, was.larder.guest, was.larder.hands
		},
		born: func(_ *Entities, e *entity.Entity, _ *Villager, b *birth) {
			e.Extra.PutBool(mayGather, b.why != Summoned)
		},
		talks: sharesWith,
	}
}

// meal returns how many points one item of a stack is worth to villagers.
func (s *Entities) meal(st item.Stack) int32 {
	if st.Count <= 0 {
		return 0
	}
	if s.partTypes[mealPart] >= 0 {
		return number(s.compoundPart(st, mealPart), "nutrition", 0)
	}
	return meals[s.data.Items[st.Item].Key]
}

// provisions adds up the food in a bag.
func (s *Entities) provisions(bag Hold) (points int32) {
	for i := range bag.Len() {
		if st := bag.Get(i); st.Count > 0 {
			points += st.Count * s.meal(st)
		}
	}
	return points
}

func (s *Entities) farms(x *Villager) bool { return s.data.Reg[professions].Key(x.Job) == farmer }

// farmerWants reports whether something is of use only for farmers.
func (s *Entities) farmerWants(st item.Stack) bool {
	for _, name := range farmerGoods {
		if s.isItem(st, name) {
			return true
		}
	}
	return false
}

// gleans reports whether a villager picks things up. Those of older worlds do not know it.
func gleans(e *entity.Entity) bool {
	may, said := e.Extra.Bool(mayGather)
	if !said {
		why, _ := e.Extra.String(savedReason)
		return why != string(Summoned)
	}
	return may
}

// stores returns how much of a stack a villager would put into its bag.
func (s *Entities) stores(x *Villager, bag Hold, st item.Stack) (room int32) {
	if !s.data.Tagged(itemTypes, "minecraft:villager_picks_up", st.Item) && s.meal(st) <= 0 && !(s.farms(x) && s.farmerWants(st)) {
		return 0
	}
	if bag == nil {
		return st.Count
	}
	most := s.env.Items.StackSize(st)
	for i := range bag.Len() {
		if has := bag.Get(i); has.Count <= 0 {
			room += most
		} else if item.Same(has, st) {
			room += max(most-has.Count, 0)
		}
	}
	return min(room, st.Count)
}

// gathersFood reports whether a villager looks for things on the ground now.
func (t *thought) gathersFood(x *Villager) bool {
	return !x.slumber.asleep && gleans(t.e) && !t.m.Dead() && t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing")
}

func (t *thought) findsFood(x *Villager, o *entity.Entity) bool {
	it, ok := entityLogic[*Item](o)
	return ok && alive(o) && it.forMobs(o) && t.w.s.stores(x, t.m.bag, it.Stack) > 0
}

// villagerFetches takes villagers to food that lies around.
func villagerFetches(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if (t.e.Age+int32(t.e.ID))%fetchEvery != 0 || x.customer != 0 || t.panicking() || x.mood(t.e) != NoAlarm || !t.gathersFood(x) {
			return false
		}
		var best *entity.Entity
		most := math.Inf(1)
		t.w.room.ents.Around(entity.Grow(t.b.Box(), fetchReach, fetchReach, fetchReach), func(o *entity.Entity) bool {
			if d := between(o.Body.Pos, t.b.Pos); d < most && t.findsFood(x, o) {
				best, most = o, d
			}
			return true
		})
		if best == nil || !t.mayLook() {
			return false
		}
		x.larder.wants = best.ID
		return t.leave(best.Body.Pos, fetchPace)
	}, stay: func(t *thought) bool {
		x := t.villager()
		return t.walking() && t.gathersFood(x) && t.findsFood(x, t.w.room.ents.ByID(x.larder.wants))
	}, end: halts}
}

// keepsHouse picks up what a villager touches, and gives something to whom it talks to.
func keepsHouse(t *thought, x *Villager) {
	if t.gathersFood(x) {
		t.w.room.ents.Around(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity) bool {
			if !t.findsFood(x, o) {
				return true
			}
			t.plan(deed{do: stocksUp, other: o.ID})
			return false
		})
	}
	if x.larder.hands > 0 {
		o, m := t.mob(x.larder.guest)
		if x.larder.hands--; m == nil || x.slumber.asleep || t.panicking() || between(o.Body.Pos, t.b.Pos) > handsReach*handsReach {
			x.larder.hands = 0
			return
		}
		t.plan(deed{do: handsOver, other: o.ID})
	}
}

// stocksUp puts something from the ground into the bag of a villager, as much as fits.
func stocksUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	it, ok := entityLogic[*Item](o)
	bag := s.Bag(e)
	x := m.Nature.(*Villager)
	if !ok || !alive(o) || bag == nil {
		return
	}
	room := s.stores(x, bag, it.Stack)
	if room <= 0 {
		return
	}
	if got := packs(bag, s.grab(e, m, o, it, room)); got.Count > 0 { // somebody has filled the bag meanwhile
		s.shed(e, s.Level(e), s.mouth(e), s.scattered(), got)
	}
}

// packs puts a stack into a bag, first to others of its kind. It returns what does not fit.
func packs(bag Hold, st item.Stack) item.Stack {
	for _, empty := range [...]bool{false, true} {
		for i := range bag.Len() {
			if st.Count > 0 && (bag.Get(i).Count <= 0) == empty {
				st = bag.Put(i, st)
			}
		}
	}
	return st
}

// --- sharing ------------------------------------------------------------------------------------------------------------

func sharesWith(s *Entities, e, o *entity.Entity) {
	for _, pair := range [...][2]*entity.Entity{{e, o}, {o, e}} {
		if x := villagerOf(pair[0]); x != nil {
			x.larder.guest, x.larder.hands = pair[1].ID, handsFor
		}
	}
}

// sparesFor returns the slot of the food that a villager can spare for another one, and how much of it. Others than farmers give only to the
// hungry. It is the first stack that is large enough: half of more than half a stack, or all but 24.
func (s *Entities) sparesFor(e, o *entity.Entity, x *Villager) (slot int, count int32) {
	bag, other := s.Bag(e), s.Bag(o)
	if bag == nil || other == nil || s.provisions(bag) < mealGives || !s.farms(x) && s.provisions(other) >= mealNeeds {
		return 0, 0
	}
	for i := range bag.Len() {
		st := bag.Get(i)
		if s.meal(st) <= 0 {
			continue
		}
		if st.Count > s.env.Items.StackSize(st)/2 {
			return i, st.Count / 2
		} else if st.Count > pileKeeps {
			return i, st.Count - pileKeeps
		}
	}
	return 0, 0
}

// handsOver throws some of what a villager has to another one.
func handsOver(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || villagerOf(o) == nil {
		return
	}
	if slot, count := s.sparesFor(e, o, m.Nature.(*Villager)); count > 0 {
		s.tosses(e, o, s.Bag(e).Take(slot, count))
	}
}
