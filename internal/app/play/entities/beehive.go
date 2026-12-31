package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// hives lets bees go home. While the blocks do not know it, bees stay outside.
type hives interface {
	EnterHive(l *tick.Level, at geom.BlockPos, bee *nbt.Compound, stays int32) bool // false: full, burnt or gone
}

// FromHive is the reason of a bee that leaves a hive.
const FromHive Reason = "BEEHIVE"

const (
	beeRange  = 22.0 // blocks around its hive in which it stays
	beeWorks  = 2400 // ticks that it is in a hive with its nectar
	beeSearch = 10   // blocks

	beeSleeps  = 600  // ticks in a hive without nectar
	beeTired   = 3600 // ticks without nectar after which it goes home
	beeDoor    = 2.0  // blocks from which it gets into a hive
	beeResting = 200  // ticks between two searches for a hive
	beeLost    = 2400 // ticks on its way home before it looks for another one
	beeRefused = 400  // ticks until it tries again when somebody did not want it to go in
	beeShuns   = 3    // hives without room or a way that it remembers
	beeStep    = 0.55 // blocks from the middle of its hive to the back of one that leaves it
)

// beeHomesick reports whether a bee wants to be in a hive.
func (t *thought) beeHomesick(x *Bee, lore *beeLore) bool {
	if x.Barred > 0 || x.gathers || x.Stung || t.m.mind.target != 0 || !x.Nectar && x.Fed <= beeTired && !t.beeRests() {
		return false
	}
	_, ok := t.w.s.feeling.(hives)
	return ok
}

// shun makes a bee look for another hive than its own.
func (x *Bee) shun() {
	if len(x.shuns) == beeShuns {
		x.shuns = x.shuns[:0]
	}
	x.shuns, x.Lives = append(x.shuns, x.Hive), false
}

// arrived reports whether a place is close enough to the center of its hive.
func (x *Bee) arrived(at geom.Vec3) bool {
	return between(plus(middle(x.Hive), geom.Vec3{Y: 0.5}), at) < beeDoor*beeDoor
}

func beeEnters(rank int8, lore *beeLore) goal {
	return goal{name: "bee_enter_hive", rank: rank, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if x.Lives && x.arrived(t.b.Pos) && t.beeHomesick(x, lore) {
			t.plan(deed{do: beeGoesIn})
		}
		return false
	}}
}

// beeGoesIn hands a bee over to its hive.
func beeGoesIn(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, l := m.Nature.(*Bee), s.Level(e)
	home, ok := s.feeling.(hives)
	if !ok || e.Vehicle != 0 || len(e.Riders) > 0 || s.roomOf(e).leadOf(e) != nil {
		return
	}
	if r := s.roomOf(e); !s.env.Listener.Hiding(e, x.Hive) || !s.still(r, e, m) {
		x.Barred = beeRefused
		return
	}
	stays := int32(beeSleeps)
	if x.Nectar {
		stays = beeWorks
	}
	if !home.EnterHive(l, x.Hive, s.Save(e), stays) {
		x.shun()
		return
	}
	s.sound(l, geom.Vec3{X: float64(x.Hive.X), Y: float64(x.Hive.Y), Z: float64(x.Hive.Z)}, "minecraft:block.beehive.enter", sourceBlocks, 1, 1)
	if alive(e) {
		s.exitAs(e, entity.Discarded, GoneInside)
	}
}

// beeSettles looks for a hive.
func beeSettles(rank int8, lore *beeLore) goal {
	return goal{name: "bee_locate_hive", rank: rank, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if x.Lives || x.search > 0 || !t.beeHomesick(x, lore) {
			return false
		}
		if x.Hive, x.Lives = t.seekBut(beeSearch, beeSearch, lore.hives, x.shuns); !x.Lives {
			x.search, x.shuns = beeResting, x.shuns[:0]
		}
		return false
	}}
}

func beeReturns(rank int8, pace float64, lore *beeLore) goal {
	wants := func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		return x.Lives && !x.arrived(t.b.Pos) && t.beeHomesick(x, lore)
	}
	return goal{name: "bee_go_to_hive", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		x.travels, x.near, t.m.mind.retry = 0, false, 0
		return wants(t)
	}, stay: wants, run: func(t *thought) {
		x := t.m.Nature.(*Bee)
		if x.travels += 2; x.travels > beeLost {
			x.shun()
			return
		}
		// It looks for a way again when it is in front of the hive.
		near := steps(blockAt(plus(t.b.Pos, geom.Vec3{Y: 0.5})), x.Hive) <= beeNears
		if t.m.mind.retry--; !t.walking() && (t.m.mind.retry <= 0 || near && !x.near) && t.mayLook() {
			reach := int32(1)
			if x.near = near; !near {
				reach = beeNears
			}
			t.m.mind.retry = beeChecks / 2
			t.walk(middle(x.Hive), pace, reach)
		}
	}, end: halts}
}

// LeaveHive lets a bee out in front of its hive, or right there when the front is the hive itself. It is false while something solid is in front.
func (s *Entities) LeaveHive(l *tick.Level, front geom.BlockPos, bee *nbt.Compound, angryAt *entity.Entity) bool {
	home, lives := skySpot(bee, "hive_pos")
	// Even a carpet keeps it in, over which it would get. A shut in bee tries it in every tick, so this comes before it is read.
	if state, ok := l.Blocks.Get(front); (!lives || front != home) && (!ok || len(s.data.Shapes[s.data.States[state].Collision]) > 0) {
		return false
	}
	at := middle(front)
	e := s.skyReturns(l, at, bee)
	if e == nil {
		return false
	}
	x, door := beeOf(e), at
	if x != nil && x.Lives && between(at, middle(x.Hive)) <= 1 {
		far := beeStep + float64(e.Body.Size.Width)/2
		door = plus(middle(x.Hive), geom.Vec3{Y: 0.5})
		e.Body.Pos = plus(door, geom.Vec3{X: float64(front.X-x.Hive.X) * far, Y: -float64(e.Body.Size.Height) / 2, Z: float64(front.Z-x.Hive.Z) * far})
	}
	if x != nil {
		e.Switch(s.known.noGravity, true)
		x.show(s, e)
	}
	if !s.appear(e, l, FromHive) {
		return !alive(e) // it has come out, but somebody took it away at once
	}
	s.sound(l, door, "minecraft:block.beehive.exit", sourceBlocks, 1, 1)
	if x != nil && angryAt != nil {
		if s.beeProvoked(e, angryAt); x.At == angryAt.UUID {
			s.SetTarget(e, angryAt, AtAttacker) // at once, or it goes home again at night
		}
	}
	return true
}
