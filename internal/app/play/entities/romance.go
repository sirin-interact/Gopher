package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	courtEvery = 20 // ticks between two looks for a partner
	courtReach = 8.0
	courtPace  = 0.5
	courtFor   = 275 // ticks, and up to so many more
	courtMore  = 50
	courtHeart = 20  // one of so many ticks shows hearts
	courtNear  = 5.0 // squared, blocks between the two while hearts rise
	courtLoses = 16.0
	courtSays  = 80 // one of so many ticks is that in which the other one shows its love
	bedsAsked  = 8  // free beds that they look at for a child

	sleepsOn key.Key = "minecraft:villagers_can_sleep_on_bed"
)

// romance is with whom a villager wants to have a child.
type romance struct {
	with entity.ID
	left int32           // ticks until the child is born
	asks bool            // it is the one of the two that looks for a bed
	said bool            // it has shown that it is in love
	shut []geom.BlockPos // beds that nobody gets to
}

// courting lets two villagers who have enough to eat have a child.
func courting() villagerPart {
	return villagerPart{goals: []goal{villagerCourts(3)}, act: courts, renews: func(x, was *Villager) { x.court = was.court }}
}

// willing reports whether a villager can have a child now, apart from what it has eaten.
func (x *Villager) willing(e *entity.Entity, m *Mob) bool {
	return m.Growth == 0 && !m.Dead() && !m.Still && x.day.now == Idle && !x.slumber.asleep && x.customer == 0 && x.mood(e) == NoAlarm
}

// fed reports whether a villager has eaten enough for a child, or carries so much. Its bag has to be known.
func (s *Entities) fed(m *Mob, x *Villager) bool {
	return x.larder.eaten >= mealNeeds || m.bag != nil && x.larder.eaten+s.provisions(m.bag) >= mealNeeds
}

// courts looks for a partner, and counts the ticks until the child is born.
func courts(t *thought, x *Villager) {
	c := &x.court
	if c.with != 0 {
		o, m := t.mob(c.with)
		if o == nil || !x.willing(t.e, t.m) || t.panicking() || between(o.Body.Pos, t.b.Pos) > courtLoses*courtLoses {
			t.plan(deed{do: partsWays})
			return
		}
		if y, ok := m.Nature.(*Villager); !ok || y.court.with != t.e.ID {
			t.plan(deed{do: partsWays})
			return
		}
		if c.asks && between(o.Body.Pos, t.b.Pos) <= courtNear && t.m.mind.dice.below(courtHeart) == 0 {
			t.plan(deed{do: showsHearts, other: o.ID})
		}
		if !c.said && t.m.mind.dice.below(courtSays) == 0 {
			t.plan(deed{do: saysLove, other: o.ID})
		}
		if c.left--; c.asks && c.left <= 0 {
			if at, found, sure := t.cradle(x); sure {
				t.plan(deed{do: bearsChild, at: middle(at), n: float32(switched(found))})
			}
		}
		return
	}
	if (t.e.Age+int32(t.e.ID))%courtEvery != 0 || !x.willing(t.e, t.m) || t.opened() == nil || !t.w.s.fed(t.m, x) || t.panicking() {
		return
	}
	o := t.closest(courtReach, courtReach, func(o *entity.Entity, m *Mob) bool {
		y, ok := m.Nature.(*Villager)
		return ok && y.court.with == 0 && m.Growth == 0 && !m.Still && t.dutyOf(y) == Idle &&
			between(o.Body.Pos, t.b.Pos) <= courtReach*courtReach && t.w.s.fed(m, y) && t.sees(o)
	})
	if o != nil {
		t.plan(deed{do: proposes, other: o.ID})
	}
}

// villagerCourts keeps two villagers together until they have a child.
func villagerCourts(rank int8) goal {
	courts := func(t *thought) bool { return t.villager().court.with != 0 }
	return goal{rank: rank, uses: walks | looks, begin: courts, stay: courts, run: func(t *thought) {
		o, _ := t.mob(t.villager().court.with)
		if o == nil {
			return
		}
		t.lookAtEntity(o, headTurn)
		if between(o.Body.Pos, t.b.Pos) > courtNear {
			t.chase(o, courtPace, 1)
		} else {
			t.halt()
		}
	}, end: halts}
}

func proposes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	n, ok := entityLogic[*Mob](o)
	if !ok || !alive(o) {
		return
	}
	x, y := m.Nature.(*Villager), villagerOf(o)
	if y == nil || x.court.with != 0 || y.court.with != 0 || !x.willing(e, m) || !y.willing(o, n) || !s.fed(m, x) || !s.fed(n, y) {
		return
	}
	left := courtFor + s.rand.Int32N(courtMore+1)
	x.court, y.court = romance{with: o.ID, left: left, asks: true}, romance{with: e.ID, left: left}
	saysLove(s, e, m, &deed{other: o.ID})
}

// saysLove shows the hearts of animals in love around two of them. Each does so once.
func saysLove(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	m.Nature.(*Villager).court.said = true
	s.bothShow(e, d.other, "IN_LOVE_HEARTS")
}

func showsHearts(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.bothShow(e, d.other, "LOVE_HEARTS")
}

func (s *Entities) bothShow(e *entity.Entity, other entity.ID, event string) {
	s.emit(e, event)
	if o := s.roomOf(e).ents.ByID(other); alive(o) {
		s.emit(o, event)
	}
}

func partsWays(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Villager)
	if o := s.roomOf(e).ents.ByID(x.court.with); o != nil {
		if y := villagerOf(o); y != nil && y.court.with == e.ID {
			y.court = romance{}
		}
	}
	x.court = romance{}
}

// cradle looks for a bed for a child. sure is false while the villager may not look for a way.
func (t *thought) cradle(x *Villager) (at geom.BlockPos, found, sure bool) {
	w, f := t.w, t.w.paths
	w.places = w.room.places.Near(w.places[:0], blockAt(t.b.Pos), claimReach, w.s.claimed[homeClaim], true)
	for i := range w.places {
		at = w.places[i].At
		if slices.Contains(x.court.shut, at) || !w.s.cradles(w.room, at) {
			continue
		}
		if len(x.court.shut) >= bedsAsked {
			break
		}
		if !t.mayLook() {
			return at, false, false
		}
		if _, ok := f.Find(nil, t.walker(), f.Surface(blockAt(t.b.Pos)), at, 1, claimReach, claimReach*visitsPerBlock); ok {
			return at, true, true
		}
		x.court.shut = append(x.court.shut, at)
	}
	return at, false, true
}

// cradles reports whether a child can have a bed: nobody lies in it, and there is room to jump on it.
func (s *Entities) cradles(r *room, at geom.BlockPos) bool {
	state, taken, ok := s.pillow(r, at)
	if _, told := s.data.TagsOf(blocks)[sleepsOn]; !ok || taken || told && !s.data.Tagged(blocks, sleepsOn, s.data.States[state].Block) {
		return false
	}
	for up := int32(1); up <= 2; up++ {
		if above, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y + up, Z: at.Z}); s.terrain.Top(above) > 0 {
			return false
		}
	}
	return true
}

// eats lets a villager take a meal for a child out of its bag.
func (s *Entities) eats(e *entity.Entity, x *Villager) {
	bag := s.Bag(e)
	for i := 0; bag != nil && i < bag.Len(); i++ {
		for points := s.meal(bag.Get(i)); points > 0 && x.larder.eaten < mealNeeds && bag.Take(i, 1).Count > 0; {
			x.larder.eaten += points
		}
	}
	x.larder.eaten = max(x.larder.eaten-mealNeeds, 0)
}

// bearsChild ends a courtship. n is 0 when there is no bed for a child, which costs the food all the same.
func bearsChild(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, bed := m.Nature.(*Villager), s.roomOf(e), blockAt(d.at)
	o := r.ents.ByID(x.court.with)
	n, ok := entityLogic[*Mob](o)
	if !ok || !alive(o) || !x.willing(e, m) {
		partsWays(s, e, m, d)
		return
	}
	y := villagerOf(o)
	if y == nil || y.court.with != e.ID || !y.willing(o, n) || !s.fed(m, x) || !s.fed(n, y) {
		partsWays(s, e, m, d)
		return
	}
	if d.n > 0 && !r.places.Take(bed, s.claimed[homeClaim]) {
		return // somebody was faster, so it looks again
	}
	s.eats(e, x)
	s.eats(o, y)
	partsWays(s, e, m, d)
	if d.n <= 0 {
		s.bothShow(e, o.ID, "VILLAGER_ANGRY")
		return
	}
	child := s.newMob(e.Type, e.Body.Pos)
	s.finish(child, r.Level, Bred)
	s.SetGrowth(child, -childhood)
	villagerOf(child).Mind.Home = Spot{r.Dim.Key, bed}
	if !s.bringsUp(r, child, e, o) {
		s.drops(villagerOf(child), homeClaim)
	}
}

// bringsUp puts the child of two villagers into the world, which has a bed already, unless somebody objects.
func (s *Entities) bringsUp(r *room, child, e, o *entity.Entity) bool {
	x, points := villagerOf(child), int32(0)
	switch s.rand.IntN(4) {
	case 0:
		x.Type = villagerOf(e).Type
	case 1:
		x.Type = villagerOf(o).Type
	}
	s.present(child, child.Logic.(*Mob))
	child.Dim = e.Dim
	if !s.env.Listener.Breeding(child, e, o, nil, item.Stack{}, &points) || !alive(child) {
		return false
	}
	for _, p := range [...]*entity.Entity{e, o} {
		if m, ok := p.Logic.(*Mob); ok && alive(p) {
			m.Growth = recovery
		}
	}
	if !s.appear(child, r.Level, Bred) {
		return false
	}
	s.emit(child, "LOVE_HEARTS")
	return true
}
