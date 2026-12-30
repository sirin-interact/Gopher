package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	bedPace  = 0.5
	bedReach = 2.0  // blocks to the middle of its pillow from which a villager lies down
	bedLost  = 1.14 // blocks from it at which one that was pushed or carried away wakes up
	bedLow   = 0.4  // height above the floor of its bed below which one that fell out wakes up
	upAgain  = 100  // ticks until one that was woken lies down again
	upLate   = 1200 // ticks in which a villager gets into its bed, or it looks for another one
	bedAbove = 1.1  // height above a bed without any place around it at which one gets up

	sleepsIn = "sleeping_pos"
)

// slumber is when and where a villager sleeps. The times are those of the game, 0 for never.
type slumber struct {
	asleep       bool
	bed          geom.BlockPos
	slept, woken int64
	waits        int32 // ticks in this night without getting into its bed
}

func (x *slumber) load(c *nbt.Compound) {
	at, _ := c.Get(sleepsIn)
	if p, ok := at.([]int32); ok && len(p) == 3 {
		x.asleep, x.bed = true, geom.BlockPos{X: p[0], Y: p[1], Z: p[2]}
	}
	x.slept, _ = farmMemory(c, "minecraft:last_slept").Int64("value")
	x.woken, _ = farmMemory(c, "minecraft:last_woken").Int64("value")
}

func (x *slumber) save(c *nbt.Compound) {
	if x.asleep {
		c.Put(sleepsIn, []int32{x.bed.X, x.bed.Y, x.bed.Z})
	} else {
		c.Delete(sleepsIn)
	}
	remembersTime(c, "minecraft:last_slept", x.slept)
	remembersTime(c, "minecraft:last_woken", x.woken)
}

func remembersTime(c *nbt.Compound, name string, at int64) {
	var v *nbt.Compound
	if at != 0 {
		v = nbt.NewCompound().Put("value", at)
	}
	farmRemembers(c, name, v)
}

// villagerSleeps lets villagers go to their beds at night and stay there until something wakes them up.
func villagerSleeps(rank int8) goal {
	tired := func(t *thought) bool {
		x := t.villager()
		return t.w.s.resting(t.w.room.Level) && x.mood(t.e) == NoAlarm && t.e.Age >= t.m.scared && t.m.Fire <= 0 &&
			(x.asleep || x.woken == 0 || t.w.s.now(t.w.room.Level, t.e) >= x.woken+upAgain)
	}
	near := func(t *thought, bed geom.BlockPos, reach float64) bool {
		at := middle(bed)
		at.Y += 0.5
		return between(at, t.b.Pos) < reach*reach
	}
	return goal{rank: rank, uses: walks | jumps | looks, begin: func(t *thought) bool {
		x := t.villager()
		if x.asleep {
			return true
		}
		home := x.claims[claimHome]
		if home.Dim != t.w.room.Dim.Key || !tired(t) || t.e.Vehicle != 0 {
			return false
		}
		if _, taken, ok := t.w.s.pillow(t.w.room, home.Pos); !ok || taken {
			return false
		}
		return near(t, home.Pos, bedReach) || (t.e.Age+int32(t.e.ID))%hideLooks == 0 && t.mayLook() && t.leave(middle(home.Pos), bedPace)
	}, stay: func(t *thought) bool {
		x := t.villager()
		if !tired(t) {
			return false
		}
		if !x.asleep {
			return t.walking() || near(t, x.claims[claimHome].Pos, bedReach)
		}
		_, _, ok := t.w.s.pillow(t.w.room, x.bed)
		return ok && near(t, x.bed, bedLost) && t.b.Pos.Y > float64(x.bed.Y)+bedLow
	}, run: func(t *thought) {
		if x := t.villager(); !x.asleep && near(t, x.claims[claimHome].Pos, bedReach) {
			t.halt()
			t.plan(deed{do: liesDown, at: middle(x.claims[claimHome].Pos)})
		}
	}, end: func(t *thought) {
		t.halt()
		t.plan(deed{do: leavesBed})
	}}
}

// late reports whether a villager has tried for too long to get into its bed. It is asked in every look for something to claim.
func (x *Villager) late(t *thought) bool {
	switch {
	case t.sleeps:
		return false
	case x.asleep || x.claims[claimHome].Dim == "" || x.customer != 0 || x.mood(t.e) != NoAlarm || !t.w.s.resting(t.w.room.Level):
		x.waits = 0
		return false
	}
	x.waits += claimEvery
	return x.waits > upLate
}

// pillow returns the head of a bed and whether somebody lies in it.
func (s *Entities) pillow(r *room, at geom.BlockPos) (state registry.State, taken, ok bool) {
	state, ok = r.Blocks.Get(at)
	b := s.data.BlockOf(state)
	part, _ := b.Value(state, "part")
	used, _ := b.Value(state, "occupied")
	ok = ok && part == "head" && s.data.Tagged(blocks, "minecraft:beds", s.data.States[state].Block)
	return state, ok && used == "true", ok
}

// footOf returns where the other half of a bed is.
func (s *Entities) footOf(head registry.State, at geom.BlockPos) geom.BlockPos {
	way, _ := s.data.BlockOf(head).Value(head, "facing")
	return beside(at, opposite(geom.Face(slices.Index(copperGolemFaces, way))))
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
	if _, taken, ok := s.pillow(r, bed); !ok || taken || x.asleep || m.Dead() { // or somebody else was faster
		return
	}
	s.occupy(r, bed, "true")
	x.asleep, x.bed, x.slept = true, bed, s.now(r.Level, e)
	x.rest(s, e)
	at := middle(bed)
	at.Y += pillow
	edit(e, func(b *entity.Body) { b.Pos = at })
	r.ents.Moved(e)
}

// rest shows whether a villager sleeps.
func (x *Villager) rest(s *Entities, e *entity.Entity) {
	pose := s.known.standing
	if x.asleep {
		pose = s.known.sleeping
		e.Set(s.known.sleepsAt, &x.bed)
	} else {
		e.Set(s.known.sleepsAt, nil)
	}
	s.poses(e, e.Logic.(*Mob), pose)
}

// Rouse gets a villager out of a bed that somebody else wants. It returns false when none lies there.
func (s *Entities) Rouse(l *tick.Level, bed geom.BlockPos) (found bool) {
	r := s.rooms[l.Index]
	r.ents.InBox(entity.Grow(entity.Size{}.At(middle(bed)), bedReach, bedReach, bedReach), func(e *entity.Entity) bool {
		if m, ok := e.Logic.(*Mob); ok {
			if x, ok := m.Nature.(*Villager); ok && x.asleep && x.bed == bed {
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
	if !ok || !x.asleep {
		return
	}
	r := s.roomOf(e)
	x.asleep, x.woken = false, s.now(r.Level, e)
	state, _, ok := s.pillow(r, x.bed)
	s.occupy(r, x.bed, "false")
	x.rest(s, e)
	if !ok || m.Dead() {
		return
	}
	foot := s.footOf(state, x.bed)
	at := s.risesAt(r, &e.Body, x.bed, foot)
	d := geom.Vec3{X: middle(x.bed).X - at.X, Z: middle(x.bed).Z - at.Z}
	if blockAt(at) == foot {
		d = geom.Vec3{} // one that stands on its bed always looks the same way
	}
	edit(e, func(b *entity.Body) {
		b.Pos, b.Vel, b.Rot, b.HeadYaw = at, geom.Vec3{}, geom.Rot{Yaw: yawTo(d)}, yawTo(d)
	})
	r.ents.Moved(e)
}
