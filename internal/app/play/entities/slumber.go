package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	bedPace    = 0.5
	bedReach   = 2.0  // blocks to the middle of its pillow from which a villager lies down
	bedLost    = 1.14 // blocks from it at which one that was pushed or carried away wakes up
	bedLow     = 0.4  // height above the floor of its bed below which one that fell out wakes up
	upAgain    = 100  // ticks until one that was woken lies down again
	smellEvery = 20   // ticks between two looks of a sleeper for food
	bedAbove   = 1.1  // height above a bed without any place around it at which one gets up

	visitOdds = 150 // a villager without a bed walks to one in one of so many thoughts
	leaveOdds = 3   // one of so many strolls that begin under a roof is a long one
	visitNear = 48  // blocks
	visitEnd  = 2   // blocks along the axes from a bed at which it stops, one of them because the way leads to the top of the bed

	sleepsIn = "sleeping_pos"

	anyBed   key.Key = "minecraft:beds"
	folksBed key.Key = "minecraft:villagers_can_sleep_on_bed" // tag, from 26.3 on
)

// slumber is where a villager sleeps.
type slumber struct {
	asleep bool
	bed    geom.BlockPos
	visits bool // it is on its way to the bed of somebody else
}

// sleeping lets villagers lie in their beds at night.
func sleeping() villagerPart {
	return villagerPart{
		goals: []goal{villagerSleeps(3), villagerVisits(5)}, load: loadSlumber, save: saveSlumber, learn: learnBedding,
		act: func(t *thought, x *Villager) {
			if t.sleeps && x.slumber.asleep && (t.e.Age+int32(t.e.ID))%dutyEvery == 0 {
				if _, ok := t.w.s.bedding(t.w.room, x.slumber.bed); !ok {
					t.plan(deed{do: leavesBed})
				}
			}
		},
		wounded: func(s *Entities, e *entity.Entity, m *Mob, _ *Hit) { leavesBed(s, e, m, nil) },
	}
}

func learnBedding(s *Entities) {
	s.customs.bed = anyBed
	if _, ok := s.data.TagsOf(blocks)[folksBed]; ok {
		s.customs.bed = folksBed
	}
}

func loadSlumber(_ *Entities, x *Villager, c *nbt.Compound) {
	at, _ := c.Get(sleepsIn)
	if p, ok := at.([]int32); ok && len(p) == 3 {
		x.slumber = slumber{asleep: true, bed: geom.BlockPos{X: p[0], Y: p[1], Z: p[2]}}
	}
}

func saveSlumber(_ *Entities, x *Villager, c *nbt.Compound) {
	if x.slumber.asleep {
		c.Put(sleepsIn, []int32{x.slumber.bed.X, x.slumber.bed.Y, x.slumber.bed.Z})
	} else {
		c.Delete(sleepsIn)
	}
}

// villagerSleeps lets villagers go to their beds at night and stay there until something wakes them up.
func villagerSleeps(rank int8) goal {
	tired := func(t *thought) bool {
		x := t.villager()
		return t.needs(homeClaim) && x.mood(t.e) == NoAlarm && t.e.Age >= t.m.scared && t.m.Fire <= 0 &&
			(x.slumber.asleep || x.Mind.Woke == 0 || t.w.s.now(t.w.room.Level, t.e) >= x.Mind.Woke+upAgain)
	}
	near := func(t *thought, bed geom.BlockPos, reach float64) bool {
		at := middle(bed)
		at.Y += 0.5
		return between(at, t.b.Pos) < reach*reach
	}
	return goal{rank: rank, uses: walks | jumps | looks, begin: func(t *thought) bool {
		x := t.villager()
		if x.slumber.asleep {
			return true
		}
		home := x.Mind.Home
		if home.Dim != t.w.room.Dim.Key || !tired(t) || t.e.Vehicle != 0 {
			return false
		}
		if taken, ok := t.w.s.bedding(t.w.room, home.Pos); !ok || taken {
			return false
		}
		return near(t, home.Pos, bedReach) || (t.e.Age+int32(t.e.ID))%hideLooks == 0 && t.mayLook() && t.leave(middle(home.Pos), bedPace)
	}, stay: func(t *thought) bool {
		x := t.villager()
		if !tired(t) {
			return false
		}
		if !x.slumber.asleep {
			return t.walking() || near(t, x.Mind.Home.Pos, bedReach)
		}
		_, ok := t.w.s.bedding(t.w.room, x.slumber.bed)
		return ok && near(t, x.slumber.bed, bedLost) && t.b.Pos.Y > float64(x.slumber.bed.Y)+bedLow
	}, run: func(t *thought) {
		x := t.villager()
		if x.slumber.asleep { // food draws it out of its bed
			if (t.e.Age+int32(t.e.ID))%smellEvery == 0 && t.gathersFood(x) {
				x.larder.lured = t.fetches(x)
			}
		} else if near(t, x.Mind.Home.Pos, bedReach) {
			t.halt()
			t.plan(deed{do: liesDown, at: middle(x.Mind.Home.Pos)})
		}
	}, end: func(t *thought) {
		t.halt()
		t.plan(deed{do: leavesBed})
	}}
}

// pillow returns the head of a bed and whether somebody lies in it.
func (s *Entities) pillow(r *room, at geom.BlockPos) (state registry.State, taken, ok bool) {
	state, ok = r.Blocks.Get(at)
	b := s.data.BlockOf(state)
	part, _ := b.Value(state, "part")
	used, _ := b.Value(state, "occupied")
	ok = ok && part == "head" && s.data.Tagged(blocks, anyBed, s.data.States[state].Block)
	return state, ok && used == "true", ok
}

// bedding is pillow for a bed that villagers sleep in.
func (s *Entities) bedding(r *room, at geom.BlockPos) (taken, ok bool) {
	state, taken, ok := s.pillow(r, at)
	return taken, ok && (s.customs.bed == anyBed || s.data.Tagged(blocks, s.customs.bed, s.data.States[state].Block))
}

// homeless reports whether a villager has no bed to sleep in now.
func (t *thought) homeless(x *Villager) bool {
	return x.day.now == Rest && x.Mind.Home.Dim != t.w.room.Dim.Key
}

// villagerVisits lets a villager without a bed walk to the closest one now and then, whoever has it.
func villagerVisits(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if t.walking() || t.e.Vehicle != 0 || !t.homeless(x) {
			return false
		}
		if goesOn := x.slumber.visits && (t.e.Age+int32(t.e.ID))%hideLooks == 0; !goesOn && t.m.mind.dice.below(visitOdds) != 0 || !t.mayLook() {
			return false
		}
		w := t.w
		var bed [1]places.Place
		list := w.room.places.Closest(bed[:], blockAt(t.b.Pos), visitNear, w.s.claimed[homeClaim], false, func(p places.Place) bool {
			_, ok := w.s.bedding(w.room, p.At)
			return ok
		})
		x.slumber.visits = len(list) != 0 && between(middle(list[0].At), t.b.Pos) > bedReach*bedReach && t.nears(list[0].At, roamPace, visitEnd)
		return x.slumber.visits
	}, stay: func(t *thought) bool { return t.walking() && t.homeless(t.villager()) }, end: halts}
}

// footOf returns where the other half of a bed is.
func (s *Entities) footOf(head registry.State, at geom.BlockPos) geom.BlockPos {
	way, _ := s.data.BlockOf(head).Value(head, "facing")
	return beside(at, block.Opposite(geom.Face(slices.Index(copperGolemFaces, way))))
}

// occupy marks both halves of a bed as used or free.
func (s *Entities) occupy(r *room, at geom.BlockPos, taken string) {
	state, _, ok := s.pillow(r, at)
	if !ok {
		return
	}
	for _, p := range [...]geom.BlockPos{at, s.footOf(state, at)} {
		if state, ok = r.Blocks.Get(p); !ok {
			continue
		}
		if to, ok := s.data.BlockOf(state).With(state, "occupied", taken); !ok || to == state {
			continue
		} else if s.env.Ground != nil {
			s.env.Ground.Change(r.Level, p, to)
		} else {
			r.Blocks.Set(p, to)
		}
	}
}

func liesDown(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, bed := m.Nature.(*Villager), s.roomOf(e), blockAt(d.at)
	if taken, ok := s.bedding(r, bed); !ok || taken || x.slumber.asleep || m.Dead() { // or somebody else was faster
		return
	}
	s.occupy(r, bed, "true")
	x.slumber.asleep, x.slumber.bed, x.Mind.Slept = true, bed, s.now(r.Level, e)
	x.rest(s, e)
	at := middle(bed)
	at.Y += pillow
	edit(e, func(b *entity.Body) { b.Pos = at })
	r.ents.Moved(e)
}

// rest shows whether a villager sleeps.
func (x *Villager) rest(s *Entities, e *entity.Entity) {
	if x.slumber.asleep {
		s.poses(e, e.Logic.(*Mob), s.known.sleeping)
		e.Set(s.known.sleepsAt, &x.slumber.bed)
	} else {
		s.poses(e, e.Logic.(*Mob), s.known.standing)
		e.Set(s.known.sleepsAt, nil)
	}
}

// Sleeps reports whether a being sleeps somewhere, whatever pose a plugin gives it.
func (s *Entities) Sleeps(e *entity.Entity) bool {
	if int(s.known.sleepsAt) >= len(e.Meta) {
		return false
	}
	at, _ := e.Meta[s.known.sleepsAt].(*geom.BlockPos)
	return at != nil
}

// Rouse gets a villager out of a bed that somebody else wants. It returns false when none lies there.
func (s *Entities) Rouse(l *tick.Level, bed geom.BlockPos) (found bool) {
	r := s.rooms[l.Index]
	r.ents.InBox(entity.Grow(entity.Size{}.At(middle(bed)), bedReach, bedReach, bedReach), func(e *entity.Entity) bool {
		if m, ok := e.Logic.(*Mob); ok {
			if x, ok := m.Nature.(*Villager); ok && x.slumber.asleep && x.slumber.bed == bed {
				leavesBed(s, e, m, nil)
				found = true
			}
		}
		return !found
	})
	return found
}

// bedside are the places at which villagers get up, the best one first: blocks from the pillow to the foot, and to the side.
var bedside = [...][2]int32{{0, 1}, {1, 1}, {2, 1}, {2, 0}, {2, -1}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}, {0, 0}, {1, 0}}

// risesAt returns where a villager stands after its sleep: on the right side of its bed, unless it looks to that side.
func (s *Entities) risesAt(r *room, b *entity.Body, head, foot geom.BlockPos) geom.Vec3 {
	back, right := geom.BlockPos{X: foot.X - head.X, Z: foot.Z - head.Z}, geom.BlockPos{X: foot.Z - head.Z, Z: head.X - foot.X}
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	if cos*float64(right.Z)-sin*float64(right.X) > 0 {
		right.X, right.Z = -right.X, -right.Z
	}
	for _, x := range bedside {
		p := geom.BlockPos{X: head.X + x[0]*back.X + x[1]*right.X, Y: head.Y, Z: head.Z + x[0]*back.Z + x[1]*right.Z}
		if at, ok := s.standsLevel(r, p); ok && r.space.Free(b.Size.At(at), entity.Stance{}) {
			return at
		}
	}
	at := middle(head)
	at.Y += bedAbove
	return at
}

// standsLevel returns where one stands in a block without going down or up a whole one. It is false for a place that hurts.
func (s *Entities) standsLevel(r *room, p geom.BlockPos) (geom.Vec3, bool) {
	at, below := middle(p), beside(p, geom.Down)
	here, _ := r.Blocks.Get(p)
	under, _ := r.Blocks.Get(below)
	switch s.terrain.Kind(here) {
	case path.Lava, path.Fire, path.Snow, path.WoodenDoor, path.IronDoor, path.OpenDoor:
		return at, false
	}
	if top := s.terrain.Top(here); top > 0 && top < 1 {
		at.Y += float64(top)
		return at, true
	}
	return at, s.terrain.Top(under) == 1 && s.terrain.Kind(under) != path.Fire
}

// leavesBed wakes a villager up, who then stands beside its bed, also when somebody has carried it away.
func leavesBed(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, ok := m.Nature.(*Villager)
	if !ok || !x.slumber.asleep {
		return
	}
	r := s.roomOf(e)
	x.slumber.asleep, x.Mind.Woke = false, s.now(r.Level, e)
	state, _, ok := s.pillow(r, x.slumber.bed)
	s.occupy(r, x.slumber.bed, "false")
	x.rest(s, e)
	if !ok || m.Dead() {
		return
	}
	foot := s.footOf(state, x.slumber.bed)
	at := s.risesAt(r, &e.Body, x.slumber.bed, foot)
	d := geom.Vec3{X: middle(x.slumber.bed).X - at.X, Z: middle(x.slumber.bed).Z - at.Z}
	if blockAt(at) == foot {
		d = geom.Vec3{} // one that stands on its bed always looks the same way
	}
	edit(e, func(b *entity.Body) {
		b.Pos, b.Vel, b.Rot, b.HeadYaw = at, geom.Vec3{}, geom.Rot{Yaw: yawTo(d)}, yawTo(d)
	})
	r.ents.Moved(e)
}

// LieDown lets a being sleep at a place. Villagers need a free bed there, and players have GoToBed.
func (s *Entities) LieDown(e *entity.Entity, at geom.BlockPos) bool {
	if LivingOf(e) == nil || s.known.sleeping == 0 {
		return false
	}
	if x := villagerOf(e); x != nil {
		if x.slumber.asleep || e.Vehicle != 0 || s.Level(e) == nil {
			return false
		}
		liesDown(s, e, e.Logic.(*Mob), &deed{at: middle(at)})
		return x.slumber.asleep
	}
	s.setPose(e, s.known.sleeping)
	e.Set(s.known.sleepsAt, &at)
	return true
}

// GetUp ends LieDown.
func (s *Entities) GetUp(e *entity.Entity) bool {
	if LivingOf(e) == nil || !s.Sleeps(e) {
		return false
	}
	if x := villagerOf(e); x != nil && x.slumber.asleep {
		leavesBed(s, e, e.Logic.(*Mob), nil)
		return true
	}
	s.setPose(e, s.known.standing)
	e.Set(s.known.sleepsAt, nil)
	return true
}
