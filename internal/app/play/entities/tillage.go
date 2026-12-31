package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	fieldLooks  = 10 // ticks between two looks for something to do
	fieldReach  = 4  // blocks to a field, sideways
	fieldUp     = 2
	fieldPace   = 0.5
	handLength  = 1.0  // blocks sideways to what a farmer works on
	handComes   = 0.5  // blocks up to which it goes on walking
	fieldEvery  = 22   // ticks from one place to the next
	fieldWaits  = 30   // ticks that a farmer waits for seeds after a harvest
	fieldWalks  = 100  // ticks that it may take to a place
	fieldAtOnce = 3    // places in a row
	fieldLeaves = 0.45 // how likely it stops after each of them
	fieldRests  = 40   // ticks until it looks for a field again, and up to so many more
	fieldMore   = 260
	mealEvery   = 40 // ticks between two bone meals
	mealsAtOnce = 2
	mealRests   = 160
	mealMore    = 640

	seedsAtOnce = 20 // that go into a composter
	seedsKept   = 10 // of each kind
	breadWanted = 36
	loafWheat   = 3
	loavesAtOne = 3

	plantable key.Key = "minecraft:villager_plantable_seeds"
	plantBy   key.Key = "minecraft:item.crop.plant"
)

// Gardens is what farmers do with blocks. While the blocks cannot do it, they neither compost nor use bone meal.
type Gardens interface {
	Fertilize(l *tick.Level, at geom.BlockPos) bool
	Composter(l *tick.Level, at geom.BlockPos) (ready, ok bool)
	Compost(l *tick.Level, at geom.BlockPos, waste []item.Stack, by *entity.Entity) int
	EmptyComposter(l *tick.Level, at geom.BlockPos) bool
}

// folkBlocks holds the states that villagers look for, each list sorted.
type folkBlocks struct {
	soil, ripe, growing []registry.State
	plots               []registry.State // soil and ripe
	beds                []registry.State // heads that children jump on
}

// tillage is what a farmer does with its field.
type tillage struct {
	on     bool
	feeds  bool          // it uses bone meal, instead of harvesting and planting
	reaped bool          // it has harvested at the spot, or was not allowed to
	spot   geom.BlockPos // above the soil
	wait   int32         // ticks until it works on
	idles  int32         // ticks that it has not found anything to do at the spot
	done   int32         // places of this visit
	rest   int32         // ticks until it looks for a field again
	starve int32         // ticks until it uses bone meal again
}

func farming() villagerPart {
	return villagerPart{
		goals: []goal{onDuty(Work, villagerFarms(4))}, learn: learnFields, act: farmRests, toils: composts,
		renews: func(x, was *Villager) { x.field.rest, x.field.starve = was.field.rest, was.field.starve },
	}
}

func learnFields(s *Entities) {
	v := &s.village
	crops := map[key.Key]bool{"minecraft:wheat": true, "minecraft:carrots": true, "minecraft:potatoes": true, "minecraft:beetroots": true}
	v.soil = s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Class == "FarmlandBlock" })
	v.ripe, v.growing = nil, nil
	for _, state := range s.statesOf(func(b *registry.Block, _ registry.ID) bool { return crops[b.Key] }) {
		b := s.data.BlockOf(state)
		if state == b.First+b.Count()-1 { // the age is all that they have
			v.ripe = append(v.ripe, state)
		} else {
			v.growing = append(v.growing, state)
		}
	}
	v.plots = slices.Concat(v.soil, v.ripe)
	slices.Sort(v.plots)
}

func farmRests(t *thought, x *Villager) {
	x.field.rest, x.field.starve = max(x.field.rest-1, 0), max(x.field.starve-1, 0)
}

// seedIn returns the slot of the first thing in a bag that villagers plant, and the crop that comes from it.
func (s *Entities) seedIn(bag Hold) (slot int, crop registry.State, ok bool) {
	for i := 0; bag != nil && i < bag.Len(); i++ {
		if st := bag.Get(i); st.Count > 0 && s.data.Tagged(itemTypes, plantable, st.Item) {
			if b := s.data.Items[st.Item].Block; b != registry.None {
				return i, s.data.Blocks[b].Default, true
			}
		}
	}
	return 0, 0, false
}

func (s *Entities) slotOf(bag Hold, name key.Key) int {
	for i := 0; bag != nil && i < bag.Len(); i++ {
		if s.isItem(bag.Get(i), name) {
			return i
		}
	}
	return -1
}

// plot finds something to do on a field, each place as likely as the others.
func (t *thought) plot(side, up int32, feeds bool) (at geom.BlockPos, found bool) {
	v, n, most := &t.w.s.village, int32(0), 2*side*side+(up+1)*(up+1)+1
	wants := v.plots
	_, _, seeds := t.w.s.seedIn(t.m.bag)
	if feeds {
		wants = v.growing
	}
	t.around(blockAt(t.b.Pos), side, up+1, most, wants, func(p geom.BlockPos, _ int32) int32 {
		if state, _ := t.w.room.Blocks.Get(p); isOne(v.soil, state) {
			p.Y++
			if above, _ := t.w.room.Blocks.Get(p); !seeds || above != 0 {
				return most
			}
		}
		if dy := p.Y - blockAt(t.b.Pos).Y; dy < -up || dy > up {
			return most
		}
		if n++; t.m.mind.dice.below(n) == 0 {
			at, found = p, true
		}
		return most
	})
	return at, found
}

// villagerFarms lets farmers harvest, plant and use bone meal.
func villagerFarms(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, s := t.villager(), t.w.s
		f := &x.field
		if (t.e.Age+int32(t.e.ID))%fieldLooks != 0 || !s.farms(x) || x.customer != 0 || t.panicking() || x.mood(t.e) != NoAlarm || f.rest > 0 && f.starve > 0 || t.m.Baby() || t.opened() == nil || !s.rule(t.w.room.Level, "minecraft:mob_griefing") {
			return false
		}
		f.feeds = f.starve <= 0 && s.slotOf(t.m.bag, "minecraft:bone_meal") >= 0
		if _, ok := s.feeling.(Gardens); !ok {
			f.feeds = false
		}
		at, ok := geom.BlockPos{}, false
		if f.feeds {
			at, ok = t.plot(fieldReach, fieldUp, true)
		}
		if !ok && f.rest <= 0 {
			f.feeds = false
			at, ok = t.plot(fieldReach, fieldUp, false)
		}
		if !ok || !t.mayLook() {
			return false
		}
		f.on, f.done, f.wait, f.idles = true, 0, 0, 0
		t.goesTo(f, at)
		return true
	}, stay: func(t *thought) bool {
		x := t.villager()
		return x.field.on && x.customer == 0 && !t.panicking() && x.mood(t.e) == NoAlarm
	}, run: func(t *thought) { t.tends(&t.villager().field) }, end: func(t *thought) {
		f := &t.villager().field
		if f.feeds {
			f.starve = mealRests + t.m.mind.dice.below(mealMore)
		} else {
			f.rest = fieldRests + t.m.mind.dice.below(fieldMore)
		}
		f.on = false
		t.halt()
	}}
}

func (t *thought) goesTo(f *tillage, at geom.BlockPos) {
	f.spot, f.idles, f.reaped = at, 0, false
	if !t.reachesPlot(at) {
		t.walk(middle(at), fieldPace, 0)
	}
}

// reachesPlot reports whether a farmer can work at a place from where it stands.
func (t *thought) reachesPlot(at geom.BlockPos) bool {
	c := middle(at)
	return sideways(t.b.Pos, c) < handLength && math.Abs(t.b.Pos.Y-c.Y) <= fieldUp
}

// sideways returns how many blocks two places are apart sideways, in the direction in which they are farther.
func sideways(a, b geom.Vec3) float64 { return max(math.Abs(a.X-b.X), math.Abs(a.Z-b.Z)) }

// tends does one tick of the work on a field.
func (t *thought) tends(f *tillage) {
	s, v := t.w.s, &t.w.s.village
	t.lookAt(middle(f.spot), headTurn)
	if f.wait > 0 {
		f.wait--
		return
	}
	if f.idles++; f.idles > fieldWalks || !t.reachesPlot(f.spot) || t.walking() && sideways(t.b.Pos, middle(f.spot)) > handComes {
		if f.idles > fieldWalks || !t.walking() && !t.reachesPlot(f.spot) {
			f.on = false
		}
		return
	}
	state, _ := t.w.room.Blocks.Get(f.spot)
	most := int32(fieldAtOnce)
	switch _, _, seeds := s.seedIn(t.m.bag); {
	case f.feeds && isOne(v.growing, state):
		t.plan(deed{do: farmerFeeds, at: middle(f.spot)})
		f.wait, most = mealEvery-1, mealsAtOnce
		if f.done++; f.done < most {
			f.idles = 0
			return
		}
	case !f.feeds && isOne(v.ripe, state) && f.reaped: // somebody objects
		f.wait = fieldEvery - 1
		f.done++
	case !f.feeds && isOne(v.ripe, state):
		t.plan(deed{do: farmerReaps, at: middle(f.spot), n: float32(state)})
		f.idles, f.reaped = 0, true
		return // it plants there next
	case !f.feeds && state == 0 && seeds:
		t.plan(deed{do: farmerPlants, at: middle(f.spot)})
		f.wait = fieldEvery - 1
		f.done++
	case !f.feeds && state == 0 && f.idles <= fieldWaits:
		return // the seeds of its harvest lie there still
	}
	next, ok := t.plot(1, 1, f.feeds)
	if f.on = ok && f.done < most && (f.feeds || t.m.mind.dice.share() >= fieldLeaves); f.on {
		t.goesTo(f, next)
	}
}

func (s *Entities) tills(e *entity.Entity) bool {
	return s.rule(s.Level(e), "minecraft:mob_griefing")
}

func farmerReaps(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if s.tills(e) {
		at := blockAt(d.at)
		if state, ok := s.roomOf(e).Blocks.Get(at); ok && float32(state) == d.n {
			s.ravagerTears(e, at)
		}
	}
}

func farmerPlants(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	bag, r, at := s.Bag(e), s.roomOf(e), blockAt(d.at)
	slot, crop, ok := s.seedIn(bag)
	state, _ := r.Blocks.Get(at)
	below, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
	if !ok || !s.tills(e) || state != 0 || !isOne(s.village.soil, below) || !s.change(e, at, crop) {
		return
	}
	bag.Take(slot, 1)
	s.sound(r.Level, geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}, plantBy, sourceBlocks, 1, 1)
}

func farmerFeeds(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	bag := s.Bag(e)
	slot := s.slotOf(bag, "minecraft:bone_meal")
	if g, ok := s.feeling.(Gardens); ok && slot >= 0 && s.tills(e) && g.Fertilize(s.Level(e), blockAt(d.at)) {
		bag.Take(slot, 1)
	}
}

// --- composting ---------------------------------------------------------------------------------------------------------

// composts lets a farmer bake bread, empty its composter and fill it with seeds that it does not need.
func composts(s *Entities, e *entity.Entity, x *Villager) {
	g, ok := s.feeling.(Gardens)
	bag, l := s.Bag(e), s.Level(e)
	if !ok || !s.farms(x) || bag == nil || x.Mind.Site.Dim != l.Dim.Key {
		return
	}
	at := x.Mind.Site.Pos
	ready, there := g.Composter(l, at)
	if !there {
		return
	}
	if ready {
		if !s.env.Listener.Changing(e, at, s.data.Blocks[s.data.ID(blocks, "minecraft:composter")].Default) || !alive(e) || !g.EmptyComposter(l, at) {
			return
		}
	}
	s.bakes(e, bag)
	seeds, slots := s.spareSeeds(bag)
	for i := range g.Compost(l, at, seeds, e) {
		if item.Same(bag.Get(slots[i]), seeds[i]) {
			bag.Take(slots[i], 1)
		}
	}
}

// bakes makes bread of the wheat in a bag.
func (s *Entities) bakes(e *entity.Entity, bag Hold) {
	bread, wheat := s.one("minecraft:bread"), s.one("minecraft:wheat")
	if s.amount(bag, bread) > breadWanted {
		return
	}
	loaves := min(s.amount(bag, wheat)/loafWheat, loavesAtOne)
	if loaves <= 0 {
		return
	}
	for i, left := 0, loaves*loafWheat; i < bag.Len() && left > 0; i++ {
		if item.Same(bag.Get(i), wheat) {
			left -= bag.Take(i, left).Count
		}
	}
	if left := packs(bag, bread.WithCount(loaves)); left.Count > 0 {
		s.shed(e, s.Level(e), s.mouth(e), s.scattered(), left)
	}
}

func (s *Entities) amount(bag Hold, what item.Stack) (n int32) {
	for i := range bag.Len() {
		if st := bag.Get(i); item.Same(st, what) {
			n += st.Count
		}
	}
	return n
}

// spareSeeds returns the seeds that a farmer can do without, one by one from the last slot on, and the slots that they are in.
func (s *Entities) spareSeeds(bag Hold) (list []item.Stack, slots []int) {
	seeds := [...]item.Stack{s.one("minecraft:wheat_seeds"), s.one("minecraft:beetroot_seeds")}
	spare := [...]int32{s.amount(bag, seeds[0]) - seedsKept, s.amount(bag, seeds[1]) - seedsKept}
	for i := bag.Len() - 1; i >= 0; i-- {
		st := bag.Get(i)
		for k := range seeds {
			if !item.Same(st, seeds[k]) {
				continue
			}
			for n := st.Count; n > 0 && spare[k] > 0 && len(list) < seedsAtOnce; n-- {
				list, slots = append(list, seeds[k]), append(slots, i)
				spare[k]--
			}
		}
	}
	return list, slots
}
