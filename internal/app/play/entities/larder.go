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
	wheatKeeps = 32 // wheat of which a farmer gives nothing away
	fetchReach = 4.0
	fetchEvery = 4
	fetchPace  = 0.5
	handsFor   = 60 // ticks for which a villager gives something to one that stands beside it
	handsOdds  = 2  // one of so many looks for such a one

	savedMeal = "FoodLevel"
	farmer    = "minecraft:farmer"
)

// larder is what a villager has eaten, and what it does with food now.
type larder struct {
	eaten int32     // points
	wants entity.ID // what lies around that it goes to
	lured bool      // it has smelled that in its bed
	guest entity.ID // the villager beside it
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
			x.larder.wants, x.larder.guest, x.larder.hands, x.larder.lured = was.larder.wants, was.larder.guest, was.larder.hands, was.larder.lured
		},
		born: func(_ *Entities, e *entity.Entity, _ *Villager, b *birth) {
			e.Extra.PutBool(mayGather, b.why != Summoned)
		},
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

// gleans reports whether a being picks things up. Those of older worlds do not know it.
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

// gathersFood reports whether a villager looks for things on the ground now. It does without mob_griefing too, and then takes nothing.
func (t *thought) gathersFood(x *Villager) bool {
	return gleans(t.e) && !t.m.Dead()
}

func (t *thought) findsFood(x *Villager, o *entity.Entity) bool {
	it, ok := entityLogic[*Item](o)
	return ok && alive(o) && it.forMobs(o) && t.w.s.stores(x, t.m.bag, it.Stack) > 0
}

// fetches sends a villager to the closest food that lies around, if there is any.
func (t *thought) fetches(x *Villager) bool {
	var best *entity.Entity
	most := math.Inf(1)
	t.w.room.ents.AroundOf(&t.w.s.known.things, entity.Grow(t.b.Box(), fetchReach, fetchReach, fetchReach), func(o *entity.Entity) bool {
		if d := between(o.Body.Pos, t.b.Pos); d < most && t.findsFood(x, o) {
			best, most = o, d
		}
		return true
	})
	if best == nil || !t.mayLook() {
		return false
	}
	x.larder.wants = best.ID
	return t.goesFor(best)
}

// goesFor sends a villager to the very block where something lies. From the one beside that it does not always reach it.
func (t *thought) goesFor(o *entity.Entity) bool {
	t.walk(o.Body.Pos, fetchPace, 0)
	return t.looked && t.walking()
}

// villagerFetches takes villagers to food that lies around.
func villagerFetches(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if x.larder.lured && !x.slumber.asleep { // and goes on for that, however far the other side of its bed is
			o := t.w.room.ents.ByID(x.larder.wants)
			if x.larder.lured = t.gathersFood(x) && t.findsFood(x, o); x.larder.lured && t.b.OnGround && t.mayLook() {
				x.larder.lured = false
				return t.goesFor(o)
			}
		}
		if (t.e.Age+int32(t.e.ID))%fetchEvery != 0 || x.customer != 0 || t.panicking() || x.mood(t.e) != NoAlarm || !t.gathersFood(x) {
			return false
		}
		return t.fetches(x)
	}, stay: func(t *thought) bool {
		x := t.villager()
		return t.walking() && t.gathersFood(x) && t.findsFood(x, t.w.room.ents.ByID(x.larder.wants))
	}, end: halts}
}

// keepsHouse picks up what a villager touches, and gives something to whom it talks to.
func keepsHouse(t *thought, x *Villager) {
	if t.w.room.griefs {
		t.takesUp(stocksUp, func(t *thought, st item.Stack) bool { return t.gathersFood(x) && t.w.s.stores(x, t.m.bag, st) > 0 })
	}
	if o := t.company(x); o != nil {
		t.plan(deed{do: handsOver, other: o.ID})
	}
}

// company returns to whom a villager with enough of something gives of it now: the one that it spends its time with, or one that stands beside it.
func (t *thought) company(x *Villager) *entity.Entity {
	if t.m.bag != nil && !hoards(t.m.bag) || !x.sociable(t.e) || t.panicking() {
		x.larder.hands = 0
		return nil
	}
	o := t.talker()
	if o == nil && x.larder.hands == 0 && (t.e.Age+int32(t.e.ID))%talkEvery == 0 && roll(t.e, 6)*handsOdds < 1 {
		if o = t.gossiper(math.Sqrt(talkNear)); o != nil {
			x.larder.guest, x.larder.hands = o.ID, handsFor
		}
	}
	if x.larder.hands > 0 {
		if x.larder.hands--; o == nil {
			o, _ = t.mob(x.larder.guest)
		}
	}
	if o == nil || between(o.Body.Pos, t.b.Pos) > talkNear || !hoards(t.opened()) || !t.sees(o) {
		return nil
	}
	return o
}

// hoards reports whether a stack in a bag is large enough to give of it.
func hoards(bag Hold) bool {
	for i := 0; bag != nil && i < bag.Len(); i++ {
		if bag.Get(i).Count > pileKeeps {
			return true
		}
	}
	return false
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

// sparesFor returns the slot of the food that a villager can spare for another one, and how much of it. Others than farmers give only to the
// hungry.
func (s *Entities) sparesFor(e, o *entity.Entity, x *Villager) (slot int, count int32) {
	bag, other := s.Bag(e), s.Bag(o)
	if bag == nil || other == nil || s.provisions(bag) < mealGives || !s.farms(x) && s.provisions(other) >= mealNeeds {
		return 0, 0
	}
	return s.pileOf(bag, func(st item.Stack) bool { return s.meal(st) > 0 })
}

// pileOf returns the first stack of some goods that is large enough to give of it, and how much that is: half of more than half a stack, or all
// but 24.
func (s *Entities) pileOf(bag Hold, goods func(st item.Stack) bool) (slot int, count int32) {
	for i := range bag.Len() {
		st := bag.Get(i)
		switch {
		case st.Count <= 0 || !goods(st):
		case st.Count > s.env.Items.StackSize(st)/2:
			return i, st.Count / 2
		case st.Count > pileKeeps:
			return i, st.Count - pileKeeps
		}
	}
	return 0, 0
}

// handsOver throws some of what a villager has to another one: food, the wheat of farmers, and what only farmers have a use for.
func handsOver(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Villager)
	gives := func(what func(o *entity.Entity, y *Villager) (slot int, count int32)) {
		o := s.roomOf(e).ents.ByID(d.other)
		if !alive(e) || !alive(o) { // others may have removed one of them since this was planned, or when something was thrown
			return
		}
		if y := villagerOf(o); y != nil {
			if slot, count := what(o, y); count > 0 {
				s.tosses(e, o, s.Bag(e).Take(slot, count))
			}
		}
	}
	gives(func(o *entity.Entity, _ *Villager) (int, int32) { return s.sparesFor(e, o, x) })
	wheat := s.one("minecraft:wheat")
	gives(func(_ *entity.Entity, y *Villager) (int, int32) {
		bag := s.Bag(e)
		switch {
		case bag == nil:
			return 0, 0
		case !s.farms(x) && s.farms(y):
			return s.pileOf(bag, s.farmerWants)
		case s.farms(x) && s.amount(bag, wheat) > wheatKeeps:
			return s.pileOf(bag, func(st item.Stack) bool { return st.Item == wheat.Item })
		}
		return 0, 0
	})
}
