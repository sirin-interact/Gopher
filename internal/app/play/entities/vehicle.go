package entities

import (
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Hull is what boats and minecarts have in common.
type Hull struct {
	Damage float32 // it breaks above 40
	Item   key.Key // it leaves when it breaks

	drift
	rocking int32       // ticks since the last hit
	side    int32       // it leans to
	was     entity.Body // before its last move
	takes   bool        // it has a seat for whom it meets
	meets   bool        // something is within its reach
	stood   entity.Body // before its turn in the tick acted
	acted   uint64      // one more than the clock at its last turn
	owed    geom.Vec3   // way that it still has to go, because it was pushed after its move. Others read it during moves
	paid    geom.Vec3   // the part of it that is in its next place
	others  []*entity.Entity
	shoved  int  // times in this tick, by itself and by others
	alone   bool // it is moved by a player, so that nobody else moves at the same time
	work    func(*tick.Tick)
	cargo   *cargo // nil for one that carries nothing
	noticed bool   // a block wants to hear of it
	treads  bool   // so does the one that it stands on
	bumps   bumps
	tread   tread
	ahead   []entity.ID // who was in the way of its last move, for those who listen
	lets    []entity.ID // those of them that a plugin lets it pass
}

// vessel is something to sit in.
type vessel interface {
	hull() *Hull
	// seats returns how many can ride at once.
	seats() int
}

func (h *Hull) hull() *Hull { return h }

const (
	hullHolds    = 40
	hullHit      = 10 // damage points for each one of a hit
	rocksFor     = 10
	shipReach    = float64(float32(0.2))
	vesselPush   = 0.05
	cartKeeps    = 0.2    // share of its speed that a minecart keeps beside the mean of both
	cartFacing   = 0.8    // least cosine of the angle to a cart that counts
	smallSpider  = 0.7    // as large as a spider
	spiderSinks  = 0.3125 // blocks by which a spider sits lower on what is not wider
	standReach   = 0.447  // blocks between a minecart and an armor stand that lean on each other
	leanShare    = 0.25   // of the push of a cart that goes to the being
	furnaceKeeps = 0.95
	exitUp       = 1
	afootFor     = 59 // ticks after getting off in which no vessel takes somebody along
	pickUpSpeed  = 0.01
	mostShoving  = 24 // others that push a vessel in a tick, or crowds of them cost more than a tick has
)

const dolphinsPause = 776 // protocol of the first version in which dolphins, too, wait before a vessel takes them along again

func (h *Hull) bind(s *Entities, l *tick.Level, id entity.ID) {
	h.work = func(*tick.Tick) { s.labour(l, id) }
}

// calm lets the traces of a hit fade.
func (h *Hull) calm() {
	if h.rocking > 0 {
		h.rocking--
	}
	if h.Damage > 0 {
		h.Damage--
	}
}

func (h *Hull) show(s *Entities, e *entity.Entity) {
	e.SetInt(s.known.rocking, h.rocking)
	e.SetInt(s.known.leaning, h.side)
	e.SetFloat(s.known.cracks, h.Damage)
}

// meet notes whether a vessel has to do with something within its reach. What comes of it follows in jostle, when all have moved.
func (h *Hull) meet(w *worker, e *entity.Entity, b *entity.Body, takes bool) {
	h.takes, h.meets, h.shoved = takes, false, 0
	reach := entity.Grow(b.Box(), shipReach, -0.01, shipReach)
	w.room.ents.Around(entity.Grow(reach, cartPace, 0, cartPace), func(o *entity.Entity) bool {
		if !counts(o) || w.room.together(e, o) {
			return true
		}
		if isVessel(o) { // it moves in this tick, too
			box, v := moveBox(o.Body.Box(), o.Logic.(vessel).hull().owed), soon(o)
			h.meets = entity.Overlap(reach, box) || entity.Overlap(reach, moveBox(box, v))
		} else {
			h.meets = entity.Overlap(reach, o.Body.Box()) && w.s.dealOf(w.room, e, b, o, &o.Body) != leaves
		}
		return !h.meets
	})
}

// deal is what a vessel does with something within its reach.
type deal uint8

const (
	leaves deal = iota // it alone
	nears              // another minecart beside it. Only plugins hear of that
	shoves             // it away, and itself from it
	shares             // its speed with another minecart
	leans              // on a minecart, which gives way
	pushed             // by somebody who has just got off, and does not push back
	boards             // it takes it along
)

// counts reports whether vessels have to do with something at all.
func counts(o *entity.Entity) bool {
	_, stands := o.Logic.(*Stand)
	return stands || pushes(o) || dying(o) || isVessel(o) || isShulker(o)
}

// dealOf decides it for the bodies that both have when it is the turn of the first one.
func (s *Entities) dealOf(r *room, e *entity.Entity, b *entity.Body, o *entity.Entity, at *entity.Body) deal {
	if !counts(o) {
		return leaves
	}
	_, stands := o.Logic.(*Stand)
	x, rolls := e.Logic.(*Cart)
	if dying(o) && !rolls {
		return leaves
	}
	if !stands && !dying(o) && s.boards(e, o) && (!rolls || flatSquare(b.Vel) > pickUpSpeed) {
		switch l := LivingOf(o); {
		case l == nil || s.listened >= l.afoot:
			return boards
		case !entity.Overlap(b.Box(), at.Box()):
			return leaves
		case rolls:
			return leans
		}
		return pushed
	}
	if r.set.FreeVessels && r.set.OnlyPlayersPush && !isPlayer(o) {
		return leaves
	}
	if !rolls {
		_, floats := o.Logic.(*Boat)
		if stands || isShulker(o) || !floats && at.Pos.Y > b.Pos.Y {
			return leaves
		}
		return shoves
	}
	if other, ok := o.Logic.(*Cart); ok {
		if other.faces(b.Pos, at) {
			return shares
		}
		return nears
	}
	if stands {
		if d := plus(at.Pos, overlay(b.Pos, -1, -1, -1)); x.Seat && d.X*d.X+d.Y*d.Y+d.Z*d.Z < standReach*standReach {
			return leans
		}
		return leaves
	}
	if !isVessel(o) && entity.Overlap(b.Box(), at.Box()) {
		return leans
	}
	if x.Seat && !isShulker(o) && flatSquare(b.Vel) > pickUpSpeed {
		return shoves
	}
	return leaves
}

// boards reports whether a vessel takes something along that it meets.
func (s *Entities) boards(e, o *entity.Entity) bool {
	v := e.Logic.(vessel)
	if !v.hull().takes || len(e.Riders) >= v.seats() || o.Vehicle != 0 || isPlayer(o) {
		return false
	}
	_, rolls := e.Logic.(*Cart)
	if _, ok := o.Logic.(*Boat); ok {
		return rolls
	}
	m := bodyOf(o)
	return m != nil && len(o.Riders) == 0 && (rolls || o.Body.Size.Width < e.Body.Size.Width) && s.seats(e, o, m)
}

// faces reports whether a place is in front of a minecart or behind it, and not beside it, as on the next track.
func (x *Cart) faces(at geom.Vec3, b *entity.Body) bool {
	dx, dz := at.X-b.Pos.X, at.Z-b.Pos.Z
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	return math.Abs(dx*cos+dz*sin) >= cartFacing*math.Hypot(dx, dz)
}

// bodyBefore returns the body of o in the turn of e: vessels take their turns in the order in which they came into the world, so
// one that is younger has not moved yet. One that a plugin holds has no turn.
func (s *Entities) bodyBefore(e, o *entity.Entity) entity.Body {
	v, ok := o.Logic.(vessel)
	if !ok || !s.hasActed(v.hull()) {
		return o.Body
	}
	if o.ID > e.ID {
		return v.hull().stood
	}
	b := o.Next
	b.Pos = plus(b.Pos, v.hull().due())
	return b
}

// hasActed reports whether a vessel had its turn in this tick.
func (s *Entities) hasActed(h *Hull) bool { return h.acted == s.clock+1 }

// due returns the way that a vessel still has to go once it has its next place.
func (h *Hull) due() geom.Vec3 { return plus(h.owed, overlay(h.paid, -1, 0, -1)) }

// jostle lets a vessel take along what it has met, or push it. Those with riders give way only as minecarts that something leans on,
// and players do it themselves.
func (s *Entities) jostle(r *room, e *entity.Entity, h *Hull) {
	mine := s.bodyBefore(e, e)
	reach := entity.Grow(mine.Box(), shipReach, -0.01, shipReach)
	h.others = h.others[:0]
	r.ents.Around(entity.Grow(reach, cartPace, 0, cartPace), func(o *entity.Entity) bool {
		if !counts(o) || r.together(e, o) {
			return true
		}
		if at := s.bodyBefore(e, o); entity.Overlap(reach, at.Box()) {
			h.others = append(h.others, o)
		}
		return len(h.others) < mostShoving
	})
	defer clear(h.others)
	for _, o := range h.others {
		if !alive(e) || s.roomOf(e) != r || !alive(o) || s.roomOf(o) != r || h.shoved >= 2*mostShoving {
			continue
		}
		if v, ok := o.Logic.(vessel); ok {
			if v.hull().shoved >= 2*mostShoving {
				continue
			}
			v.hull().shoved++
		}
		h.shoved++
		at := s.bodyBefore(e, o)
		if !entity.Overlap(reach, at.Box()) {
			continue
		}
		mine.Vel = e.Body.Vel
		does := s.dealOf(r, e, &mine, o, &at)
		if does == leaves || does != shares && does != nears && !s.shoves(e, o) {
			continue // but minecarts push each other
		}
		pushes := 1.0
		if does == shoves && !isVessel(o) && entity.Overlap(mine.Box(), at.Box()) {
			pushes = 2 // the other one pushes, too
		}
		if s.hears&EntityBumps != 0 {
			if pushes = s.allowed(e, o, does, pushes); pushes == 0 || !alive(e) || !alive(o) {
				continue
			}
		}
		switch does {
		case boards:
			s.Mount(o, e)
		case shoves, pushed:
			push := overlay(apart(mine.Pos, at.Pos, vesselPush), pushes, 0, pushes)
			s.yields(e, o, push, false)
			s.yields(o, e, overlay(push, -1, 0, -1), o.ID > e.ID)
		case leans:
			push := asunder(mine.Pos, at.Pos)
			s.quicken(e, o, push, false)
			s.yields(o, e, overlay(push, -leanShare, 0, -leanShare), false)
		case shares:
			one, other := trade(&mine, &at, e.Logic.(*Cart).burner, o.Logic.(*Cart).burner)
			s.quicken(e, o, one, false)
			s.quicken(o, e, other, o.ID > e.ID)
		}
	}
}

// allowed asks about each push of a vessel and what it meets, and returns how many of them plugins let happen.
func (s *Entities) allowed(e, o *entity.Entity, does deal, pushes float64) float64 {
	_, rolls := e.Logic.(*Cart)
	switch {
	case does == boards && !rolls:
		return 1 // nobody hears of it, as on Paper
	case does == shares || does == nears:
		if !s.mayMeet(e, o, false) || !s.mayMeet(o, e, false) {
			return 0
		}
		return 1
	}
	left := 0.0
	for range int(pushes) {
		if s.mayMeet(e, o, does == boards) {
			left++
		}
	}
	return left
}

// mayMeet asks those who listen whether a vessel takes somebody along or pushes them.
func (s *Entities) mayMeet(e, o *entity.Entity, takes bool) bool {
	if !alive(e) || !alive(o) {
		return false
	}
	pushes := !takes
	s.env.Listener.Meeting(e, o, &takes, &pushes)
	return takes || pushes
}

// looksAhead notes for those who listen whom a minecart has in its way.
func (x *Cart) looksAhead(w *worker, e *entity.Entity, b *entity.Body, way geom.Vec3) {
	x.ahead = x.ahead[:0]
	if lets := x.lets; w.s.hears&EntityBumps != 0 && (way.X != 0 || way.Z != 0) {
		x.lets = nil
		area := block.Stretch(b.Box(), way.X, way.Y, way.Z)
		w.room.ents.Around(area, func(o *entity.Entity) bool {
			if box, stops := w.room.stops(e, o); stops && entity.Overlap(area, box) {
				x.ahead = append(x.ahead, o.ID)
			}
			return len(x.ahead) < mostShoving
		})
		x.lets = lets
	}
	x.lets = slices.DeleteFunc(x.lets, func(id entity.ID) bool { return !slices.Contains(x.ahead, id) })
}

// asksWay asks about those whom a minecart has in its way. From the next tick on it passes those that plugins take out of it.
func (s *Entities) asksWay(r *room, e *entity.Entity, x *Cart) {
	speed, passes := e.Body.Vel, false
	for _, id := range slices.Clone(x.ahead) {
		o := r.ents.ByID(id)
		if !alive(e) || s.roomOf(e) != r {
			return
		}
		if !alive(o) || r.together(e, o) {
			continue
		}
		stops, at := s.mayMeet(e, o, false), slices.Index(x.lets, id)
		switch {
		case !stops && at < 0:
			x.lets, passes = append(x.lets, id), true
		case stops && at >= 0:
			x.lets = slices.Delete(x.lets, at, at+1)
		}
	}
	if passes && alive(e) && e.Body.Vel == speed {
		x.bumps.hit = false
		edit(e, func(b *entity.Body) { b.Vel.X, b.Vel.Z = x.was.Vel.X, x.was.Vel.Z })
	}
}

// yields adds a push by o to the speed of something that can be pushed. Early says that it is still to move in this tick.
func (s *Entities) yields(e, o *entity.Entity, push geom.Vec3, early bool) {
	if m, ok := e.Logic.(*Mob); ok && (m.Still || m.apart() || s.Rooted(e)) || isPlayer(e) || len(e.Riders) > 0 || e.Vehicle != 0 {
		return
	}
	s.quicken(e, o, push, early)
}

// quicken changes the speed of something. A minecart that is still to move gets further at once, or two of them would stay so close
// that they push each other more often than in the game.
func (s *Entities) quicken(e, o *entity.Entity, by geom.Vec3, early bool) {
	if by == (geom.Vec3{}) || e.Still || !alive(e) || !alive(o) || !s.clash(e, o) {
		return
	}
	if x, ok := e.Logic.(*Cart); ok && early && x.railed && s.hasActed(&x.Hull) {
		before, keeps := x.paced(e, x.stood.Vel), freeDrag
		x.stood.Vel = plus(x.stood.Vel, by)
		x.owed = plus(x.owed, plus(x.paced(e, x.stood.Vel), overlay(before, -1, 0, -1)))
		if len(e.Riders) > 0 {
			keeps = loadDrag
		}
		by = overlay(by, keeps, 0, keeps)
	}
	edit(e, func(b *entity.Body) { b.Vel = plus(b.Vel, by) })
}

// asunder returns the push that a minecart at a gets from something at b.
func asunder(a, b geom.Vec3) geom.Vec3 {
	x, z := a.X-b.X, a.Z-b.Z
	n := math.Hypot(x, z)
	if n < leastApart {
		return geom.Vec3{}
	}
	f := vesselPush / n / max(n, 1)
	return geom.Vec3{X: x * f, Z: z * f}
}

// trade returns how the speeds of two minecarts change that meet. One with a furnace pushes others without being held up.
func trade(a, b *entity.Body, burns, other bool) (one, two geom.Vec3) {
	push := asunder(a.Pos, b.Pos)
	if push == (geom.Vec3{}) {
		return push, push
	}
	blend := func(v, from geom.Vec3) geom.Vec3 {
		return geom.Vec3{X: v.X*(cartKeeps-1) + from.X, Z: v.Z*(cartKeeps-1) + from.Z}
	}
	back := overlay(push, -1, 0, -1)
	switch {
	case burns && !other:
		return overlay(a.Vel, furnaceKeeps-1, 0, furnaceKeeps-1), plus(blend(b.Vel, a.Vel), back)
	case other && !burns:
		return plus(blend(a.Vel, b.Vel), push), overlay(b.Vel, furnaceKeeps-1, 0, furnaceKeeps-1)
	}
	mean := geom.Vec3{X: (a.Vel.X + b.Vel.X) / 2, Z: (a.Vel.Z + b.Vel.Z) / 2}
	return plus(blend(a.Vel, mean), push), plus(blend(b.Vel, mean), back)
}

// seats reports whether a vessel takes a mob along that it meets.
func (s *Entities) seats(vessel, o *entity.Entity, m *Mob) bool {
	if m.kind == nil || m.kind.loner || m.kind.lifeless && s.immovable(o) {
		return false
	}
	if _, ok := vessel.Logic.(*Cart); ok {
		return !m.kind.shuns
	}
	return !s.data.Tagged(entityTypes, "minecraft:cannot_be_pushed_onto_boats", o.Type)
}

// brush lets the blocks that a vessel was in since it was at from do what they do, which happens twice in each tick. It appends the
// damage, and what comes of a fire that goes out.
func (h *Hull) brush(w *worker, e *entity.Entity, from, speed geom.Vec3, dst []tick.Intent) []tick.Intent {
	f := w.feelFrom(e, &h.drift, from, speed)
	h.noticed = h.noticed || f.noticed
	burned := h.fire > 0
	dst = w.sear(e, &h.drift, &f, dst)
	if h.grip = f.grip; f.held || f.wet || f.slides && !e.Next.OnGround {
		h.fallen = 0
	}
	if h.fire > 0 && (f.wet || f.snowed || w.s.soaked(w.room, &e.Next)) {
		if h.fire = 0; burned {
			s := w.s
			dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.putOut(e, from) }})
		}
	}
	return dst
}

// putOut lets everybody hear that a vessel has stopped burning. All snow that it was in melts.
func (s *Entities) putOut(e *entity.Entity, from geom.Vec3) {
	if !alive(e) || s.roomOf(e) == nil {
		return
	}
	s.play(e, "minecraft:entity.generic.extinguish_fire", 0.7, 1.6+(s.rand.Float32()-s.rand.Float32())*0.4, true)
	for p := range Crossed(e.Body.Size, from, e.Body.Pos) {
		if state, _ := s.roomOf(e).Blocks.Get(p); s.touches[s.data.States[state].Block].kind == snow {
			s.melts(e, p)
		}
	}
}

// keep writes what all vessels save.
func (h *Hull) keep(c *nbt.Compound) {
	note(c, "Fire", short(h.fire), h.fire == 0)
	note(c, "fall_distance", h.fallen, h.fallen == 0)
	h.cargo.save(c)
}

// fell counts how far a vessel falls.
func (h *Hull) fell(e *entity.Entity) {
	h.fallen += max(e.Body.Pos.Y-e.Next.Pos.Y, 0)
	if e.Next.OnGround {
		h.fallen = 0
	}
}

func isVessel(e *entity.Entity) bool {
	_, ok := e.Logic.(vessel)
	return ok
}

// stops returns the box of something that is in the way of by like a block, and whether it is. Everybody stops at boats and shulkers,
// and vessels also at each other and at all beings that can be pushed. Those who travel together do not mind each other.
func (r *room) stops(by, o *entity.Entity) (geom.AABB, bool) {
	box := o.Body.Box()
	if by == nil || !isVessel(by) {
		return box, (by == nil || !r.together(by, o)) && isFirm(o)
	}
	ship := isVessel(o)
	if slices.Contains(by.Logic.(vessel).hull().lets, o.ID) || r.together(by, o) || !ship && !isFirm(o) && (!pushes(o) || parted(by, o)) {
		return box, false
	}
	// All move at once here, but older vessels first in the game: they are where they will be. Others may make room.
	if by.Logic.(vessel).hull().alone {
		return box, true
	}
	then, early := box, false
	if ship {
		box = moveBox(box, o.Logic.(vessel).hull().owed)
		_, rolls := by.Logic.(*Cart)
		then, early = box, rolls && o.ID > by.ID
	}
	v := o.Body.Vel
	if leaves := v.X*(o.Body.Pos.X-by.Body.Pos.X)+v.Z*(o.Body.Pos.Z-by.Body.Pos.Z) > 0; !early && (leaves || ship && o.ID < by.ID) {
		then = moveBox(box, soon(o))
	}
	if entity.Overlap(then, by.Body.Box()) {
		then = box
	}
	return then, true
}

// isFirm reports whether nobody gets through it.
func isFirm(o *entity.Entity) bool {
	switch x := o.Logic.(type) {
	case *Boat:
		return true
	case *Mob:
		_, ok := x.Nature.(*Shulker)
		return ok && !x.Dead()
	}
	return false
}

func (r *room) together(a, b *entity.Entity) bool {
	return a == b || (a.Vehicle != 0 || b.Vehicle != 0) && r.lowest(a) == r.lowest(b)
}

// soon returns about how far something gets in this tick.
func soon(o *entity.Entity) geom.Vec3 {
	v := o.Body.Vel
	if o.Still {
		return geom.Vec3{}
	}
	if len(o.Riders) > 0 {
		v = overlay(v, loadShare, 0, loadShare)
	}
	return geom.Vec3{X: limitedTo(v.X, cartPace), Z: limitedTo(v.Z, cartPace)}
}

func moveBox(b geom.AABB, d geom.Vec3) geom.AABB {
	return geom.AABB{Min: plus(b.Min, d), Max: plus(b.Max, d)}
}

// lowest returns the vehicle below everybody who travels with e.
func (r *room) lowest(e *entity.Entity) *entity.Entity {
	for range deepestStack {
		v := r.ents.ByID(e.Vehicle)
		if v == nil {
			break
		}
		e = v
	}
	return e
}

// labour does what a vehicle wants to do to others.
func (s *Entities) labour(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	if v, ok := e.Logic.(vessel); ok && v.hull().noticed {
		if x, ok := v.(*Cart); ok && x.glide != nil && len(x.path) > 1 {
			s.passes(l, e, x)
		}
		if s.isInside(l, id); !alive(e) {
			return
		}
	}
	if v, ok := e.Logic.(vessel); ok && v.hull().treads {
		if s.standsOn(l, id); !alive(e) {
			return
		}
	}
	if x, ok := e.Logic.(*Cart); ok && !s.runCart(l, e, x) {
		return
	}
	if x, ok := e.Logic.(*Cart); ok && x.glide != nil && x.taking != 0 {
		if o := l.Ents.ByID(x.taking); alive(o) && !isPlayer(o) && o.Vehicle == 0 {
			s.Mount(o, e)
		}
	}
	if x, ok := e.Logic.(*Cart); ok && len(x.ahead) > 0 {
		if s.asksWay(s.rooms[l.Index], e, x); !alive(e) || s.roomOf(e) != s.rooms[l.Index] {
			return
		}
	}
	if v, ok := e.Logic.(vessel); ok && v.hull().meets && e.Vehicle == 0 {
		s.jostle(s.rooms[l.Index], e, v.hull())
	}
}

// --- riding -------------------------------------------------------------------------------------------------------------

// Mount lets a being ride on something. It returns false when there is no room, or somebody objects.
func (s *Entities) Mount(rider, vehicle *entity.Entity) bool {
	return s.climbOn(rider, vehicle, s.hasSeat)
}

// Ride is Mount however many ride already.
func (s *Entities) Ride(rider, vehicle *entity.Entity) bool {
	return s.climbOn(rider, vehicle, s.rideable)
}

func (s *Entities) climbOn(rider, vehicle *entity.Entity, may func(rider, vehicle *entity.Entity) bool) bool {
	if !may(rider, vehicle) || !s.env.Listener.Boarding(rider, vehicle) || !may(rider, vehicle) {
		return false
	}
	if rider.Vehicle != 0 && (!s.Dismount(rider) || !may(rider, vehicle)) {
		return false
	}
	if s.slips(rider); !may(rider, vehicle) {
		return false
	}
	s.unseat(s.roomOf(rider), rider) // from where a listener may have put it
	s.mount(rider, vehicle)
	if m, ok := vehicle.Logic.(*Mob); ok && isSteed(m) && !isPlayer(rider) {
		edit(rider, func(b *entity.Body) { b.Rot, b.HeadYaw = vehicle.Body.Rot, vehicle.Body.Rot.Yaw })
		faces(rider)
	}
	s.sit(s.roomOf(vehicle), vehicle)
	s.noise(rider, noise.Mount)
	return true
}

// Seat is Ride without asking anybody.
func (s *Entities) Seat(rider, vehicle *entity.Entity) bool {
	if !s.rideable(rider, vehicle) {
		return false
	}
	r := s.roomOf(vehicle)
	s.unseat(r, rider)
	if t := r.leadOf(rider); t != nil && t.holder != nil {
		s.untie(r, rider, true)
	}
	s.mount(rider, vehicle)
	s.sit(r, vehicle)
	return true
}

// Board is Seat after asking.
func (s *Entities) Board(rider, vehicle *entity.Entity) bool {
	return s.rideable(rider, vehicle) && s.env.Listener.Boarding(rider, vehicle) && s.Seat(rider, vehicle)
}

// Unseat takes a being off what it rides without asking anybody. It stays where it is.
func (s *Entities) Unseat(rider *entity.Entity) {
	r := s.roomOf(rider)
	if rider.Vehicle == 0 || r == nil {
		return
	}
	s.unseat(r, rider)
	if p, ok := rider.Logic.(*Player); ok {
		p.put = true
	}
}

func (s *Entities) hasSeat(rider, vehicle *entity.Entity) bool {
	if !s.rideable(rider, vehicle) {
		return false
	}
	if v, ok := vehicle.Logic.(vessel); ok {
		return len(vehicle.Riders) < v.seats() && !s.drowned(vehicle)
	}
	return len(vehicle.Riders) < seatsOn(vehicle)
}

// noSeats are the classes that nothing rides on.
var noSeats = []string{"FishingHook", "LeashFenceKnotEntity", "LightningBolt", "Marker"}

func (s *Entities) seatless(e *entity.Entity) bool {
	return slices.Contains(noSeats, s.Types.Info(e.Type).Class)
}

// rideable reports whether one being could ride on another if there were room.
func (s *Entities) rideable(rider, vehicle *entity.Entity) bool {
	if !alive(rider) || !alive(vehicle) || rider == vehicle || rider.Vehicle == vehicle.ID || s.seatless(vehicle) || s.leaves(rider) || s.leaves(vehicle) {
		return false
	}
	r := s.roomOf(vehicle)
	return r != nil && r.ents.ByID(vehicle.ID) == vehicle && r.ents.ByID(rider.ID) == rider && !s.carriedBy(vehicle, rider)
}

func (s *Entities) mount(rider, vehicle *entity.Entity) {
	r := s.roomOf(vehicle)
	if !slices.Contains(r.ridden, vehicle.ID) {
		r.ridden = append(r.ridden, vehicle.ID)
	}
	at := len(vehicle.Riders)
	if isPlayer(rider) && at > 0 && !isPlayerEntity(r.ents.ByID(vehicle.Riders[0])) {
		at = 0 // the one in front steers
	}
	rider.Vehicle, vehicle.Riders = vehicle.ID, slices.Insert(slices.Clone(vehicle.Riders), at, rider.ID)
	if l := LivingOf(rider); l != nil {
		l.Fallen = 0
	}
	if p, ok := rider.Logic.(*Player); ok {
		if p.put = false; p.sleeps { // its client follows the vehicle now, on which it sits also while it sleeps
			s.takesPose(r, p)
		}
	}
}

// carriedBy reports whether e rides on by, directly or not.
func (s *Entities) carriedBy(e, by *entity.Entity) bool {
	r := s.roomOf(e)
	for range deepestStack {
		if e = r.ents.ByID(e.Vehicle); e == nil {
			return false
		}
		if e == by {
			return true
		}
	}
	return true
}

// Dismount lets a being get off what it rides. It returns false when somebody objects.
func (s *Entities) Dismount(rider *entity.Entity) bool {
	r := s.roomOf(rider)
	if rider.Vehicle == 0 || r == nil {
		return true
	}
	vehicle := r.ents.ByID(rider.Vehicle)
	if vehicle == nil {
		rider.Vehicle = 0
		return true
	}
	if !s.getsOff(r, rider, vehicle) {
		return false
	}
	p, player := rider.Logic.(*Player)
	if !s.in(r, rider) || rider.Vehicle != 0 || !alive(vehicle) { // whoever heard of it has done that
		if player && rider.Vehicle == 0 {
			p.put = true
		}
		return rider.Vehicle == 0
	}
	at := s.exitOf(r, rider, vehicle)
	if player {
		if s.setsDown(p, at, rider.Body.Rot, OffVehicle); !alive(rider) {
			return true
		}
	} else {
		edit(rider, func(b *entity.Body) { b.Pos, b.Vel = at, geom.Vec3{} })
		r.ents.Moved(rider)
	}
	s.noise(rider, noise.Dismount)
	if _, ok := vehicle.Logic.(*Cushion); ok && alive(vehicle) {
		s.play(vehicle, "minecraft:entity.cushion.get_up", 1, 1, true)
	}
	return true
}

// getsOff takes a rider off unless somebody objects. It sits no more while listeners hear of it.
func (s *Entities) getsOff(r *room, rider, vehicle *entity.Entity) bool {
	seats, l := vehicle.Riders, LivingOf(rider)
	var afoot uint64
	if l != nil {
		afoot = l.afoot
	}
	s.unseat(r, rider)
	if s.env.Listener.Leaving(rider, vehicle) {
		return true
	}
	if s.in(r, rider) && rider.Vehicle == 0 && s.rideable(rider, vehicle) {
		at := min(slices.Index(seats, rider.ID), len(vehicle.Riders))
		rider.Vehicle, vehicle.Riders = vehicle.ID, slices.Insert(slices.Clone(vehicle.Riders), at, rider.ID)
		if l != nil {
			l.afoot = afoot
		}
	}
	return false
}

func (s *Entities) unseat(r *room, rider *entity.Entity) {
	if vehicle := r.ents.ByID(rider.Vehicle); vehicle != nil {
		vehicle.Riders = slices.DeleteFunc(slices.Clone(vehicle.Riders), func(id entity.ID) bool { return id == rider.ID })
		if l := LivingOf(rider); l != nil && (s.data.Version.Protocol >= dolphinsPause || s.Types.Info(rider.Type).Class != "Dolphin") {
			l.afoot = s.listened + afootFor
		}
	}
	rider.Vehicle = 0
}

// letGo separates an entity that leaves from its vehicle and its riders without asking anybody.
func (s *Entities) letGo(r *room, e *entity.Entity) {
	s.unseat(r, e)
	for _, id := range e.Riders {
		if rider := r.ents.ByID(id); rider != nil && rider.Vehicle == e.ID {
			s.setsFree(r, rider, e, false)
		}
	}
	e.Riders = nil
}

// setsFree frees a rider of something that leaves. tells is for listeners, who cannot keep both together.
func (s *Entities) setsFree(r *room, rider, e *entity.Entity, tells bool) {
	stays := tells && !s.getsOff(r, rider, e)
	if !s.in(r, rider) || rider.Vehicle != 0 && rider.Vehicle != e.ID {
		return
	}
	s.unseat(r, rider)
	p, player := rider.Logic.(*Player)
	at := rider.Body.Pos
	if low := at.Y < e.Body.Pos.Y; low && !stays && (alive(e) || !tells) { // the seat was lower than the feet of the vehicle
		if at.Y = e.Body.Pos.Y; player && tells {
			s.setsDown(p, at, rider.Body.Rot, OffVehicle)
			return
		}
		edit(rider, func(b *entity.Body) { b.Pos = at })
		r.ents.Moved(rider)
	}
	if player {
		p.put = true
	}
}

// Free is letGo for somebody who stays or is only about to leave. Listeners hear of it.
func (s *Entities) Free(e *entity.Entity) {
	r := s.roomOf(e)
	if r == nil {
		return
	}
	if v := r.ents.ByID(e.Vehicle); v != nil {
		if s.getsOff(r, e, v); !s.in(r, e) {
			return // it has come to sit somewhere else
		}
		s.unseat(r, e)
	}
	for _, id := range e.Riders {
		if rider := r.ents.ByID(id); rider != nil && rider.Vehicle == e.ID {
			s.setsFree(r, rider, e, true)
		}
	}
}

// Departs takes somebody off its vehicle who goes somewhere else at once. It returns false when somebody objects.
func (s *Entities) Departs(e *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || e.Vehicle == 0 {
		return true
	}
	v := r.ents.ByID(e.Vehicle)
	return v == nil || s.getsOff(r, e, v)
}

// LooksFreely reports whether the next Placed is about a client that may go on looking and moving as it does.
func (p *Player) LooksFreely() bool { return p.eyesFree }

// Strays reports whether the next call of Placed will be true.
func (p *Player) Strays() bool { return p.put }

// Placed reports once whether the server has put a player somewhere else without a teleport, such as next to a boat it
// left. Its client has to be told.
func (p *Player) Placed() bool {
	put := p.put
	p.put, p.eyesFree = false, false
	return put
}

// exitOf finds a place beside a vehicle where somebody who gets off can stand.
func (s *Entities) exitOf(r *room, rider, vehicle *entity.Entity) geom.Vec3 {
	v, size := &vehicle.Body, rider.Body.Size
	top := geom.Vec3{X: v.Pos.X, Y: v.Pos.Y + float64(v.Size.Height), Z: v.Pos.Z}
	if m, ok := vehicle.Logic.(*Mob); ok && m.kind != nil && m.kind.rides != nil && m.kind.rides.flies {
		return top
	}
	if m, ok := vehicle.Logic.(*Mob); ok && isSteed(m) {
		return s.steedExit(r, rider, vehicle)
	}
	if _, ok := vehicle.Logic.(*Boat); ok {
		if at, ok := s.ashore(r, rider, v); ok {
			return at
		}
		return top
	}
	info := s.Types.Info(vehicle.Type)
	if x, ok := vehicle.Logic.(*Cart); ok {
		yaw := float64(v.Rot.Yaw)
		if x.glide == nil { // those of the experiment look along the track
			yaw += 90
			if x.turned {
				yaw += 180 // the side does not depend on how it came to its yaw
			}
		}
		for _, up := range [...]float64{0, exitUp, -exitUp} { // a step up or down is only for when no block is level with it
			if at, ok := s.beside(r, size, v, yaw, up, true); ok {
				return at
			}
		}
	} else if info.Is("Strider") {
		if at, ok := s.ahead(r, rider, v); ok {
			return at
		}
	} else if info.Is("Animal") {
		if at, ok := s.beside(r, size, v, float64(v.Rot.Yaw), 0, false); ok {
			return at
		}
	}
	return top
}

// beside finds the block next to a vehicle into which somebody gets off, also one under water or in lava: first to its left and to its right,
// then at the corners, and at last behind it and in front of it. Lids says that one gets in between those of open trapdoors.
func (s *Entities) beside(r *room, size entity.Size, v *entity.Body, yaw, up float64, lids bool) (geom.Vec3, bool) {
	yaw = math.Ceil(yaw/90-0.5) * 90
	for _, turn := range [...]float64{90, -90, 135, -135, 45, -45, 180, 0} {
		sin, cos := math.Sincos((yaw + turn) * math.Pi / 180)
		at := geom.Vec3{X: v.Pos.X - math.Round(sin), Y: math.Floor(v.Pos.Y+0.5) + up, Z: v.Pos.Z + math.Round(cos)}
		if at, ok := s.spotIn(r, size, at, lids); ok {
			return at, true
		}
	}
	return geom.Vec3{}, false
}

// ahead finds the block in front of somebody who gets off a strider, or else one to the left or to the right of that, but none with lava.
func (s *Entities) ahead(r *room, rider *entity.Entity, v *entity.Body) (geom.Vec3, bool) {
	for _, turn := range [...]float64{0, -45, 45} {
		sin, cos := math.Sincos((float64(rider.Body.Rot.Yaw) + turn) * math.Pi / 180)
		reach := float64(v.Size.Width+rider.Body.Size.Width) / 2 / max(math.Abs(sin), math.Abs(cos))
		for _, up := range [...]float64{exitUp, 0, -exitUp} {
			at, ok := s.spotIn(r, rider.Body.Size, geom.Vec3{X: v.Pos.X - sin*reach, Y: math.Floor(v.Pos.Y+0.5) + up, Z: v.Pos.Z + cos*reach}, false)
			if !ok {
				continue
			}
			state, _ := r.Blocks.Get(blockAt(at))
			if _, lava := r.space.Fluids(state, blockAt(at)); lava <= 0 {
				return at, true
			}
		}
	}
	return geom.Vec3{}, false
}

// spotIn returns where somebody of a size stands in the block at a place, and whether there is room for it.
func (s *Entities) spotIn(r *room, size entity.Size, at geom.Vec3, lids bool) (geom.Vec3, bool) {
	floor, up := at.Y, func(p geom.BlockPos) bool {
		state, _ := r.Blocks.Get(p)
		return lids && s.touches[s.data.States[state].Block].lid && s.property(state, "open") == "true"
	}
	at.X, at.Z = math.Floor(at.X)+0.5, math.Floor(at.Z)+0.5
	if in := blockAt(at); up(in) {
		at.Y--
	} else if up(beside(in, geom.Down)) {
		return at, false
	}
	at.Y = r.floorBelow(s, at)
	return at, at.Y >= floor && at.Y < floor+1 && r.space.Free(size.At(at), entity.Stance{})
}

// ashore finds the place in front of who gets off a boat. It may be under water, but nobody jumps down into some.
func (s *Entities) ashore(r *room, rider *entity.Entity, boat *entity.Body) (geom.Vec3, bool) {
	size := rider.Body.Size
	sin, cos := math.Sincos(float64(rider.Body.Rot.Yaw) * math.Pi / 180)
	reach := (float64(boat.Size.Width)*math.Sqrt2 + float64(size.Width)) / 2 / max(math.Abs(sin), math.Abs(cos))
	at := geom.Vec3{X: boat.Pos.X - sin*reach, Y: boat.Pos.Y + float64(boat.Size.Height), Z: boat.Pos.Z + cos*reach}
	p := blockAt(at)
	for range 2 {
		under := geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z}
		state, _ := r.Blocks.Get(p)
		below, _ := r.Blocks.Get(under)
		if floor := s.terrain.Top(state); floor > 0 && floor < 1 {
			at.Y = float64(p.Y) + float64(floor)
		} else if floor = s.terrain.Top(below); floor >= 1 && s.terrain.Top(state) <= 0 {
			at.Y = float64(under.Y) + float64(floor)
		} else {
			at.Y = math.Inf(-1)
		}
		if !math.IsInf(at.Y, -1) && r.space.Free(size.At(at), entity.Stance{}) {
			return at, true
		}
		if water, _ := r.space.Fluids(below, under); water > 0 {
			break
		}
		p = under
	}
	return at, false
}

// floorBelow returns the height at which one stands at a place.
func (r *room) floorBelow(s *Entities, at geom.Vec3) float64 {
	p := blockAt(at)
	for _, y := range [...]int32{p.Y, p.Y - 1} {
		state, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: y, Z: p.Z})
		if top := s.terrain.Top(state); top > 0 && top <= 1 {
			return float64(y) + float64(top)
		}
	}
	return math.Inf(-1)
}

const (
	rootVehicle = "RootVehicle"
	attached    = "Attach" // the seat of the player among what it rides
	besideMount = 100.0    // squared blocks
)

// remount brings back the vehicle in the file of a player, where the game itself keeps it while its rider is away. It waits for
// the chunk, because nobody would save the vehicle without one.
func (s *Entities) remount(r *room, p *Player) {
	saved, _ := p.data.Compound(rootVehicle)
	c, _ := saved.Compound("Entity")
	at, ok := vector(c, "Pos")
	if ok && r.Blocks.Column(entity.ChunkAt(bounded(at))) == nil {
		return
	}
	p.mounted = false
	e, err := s.Load(c.Clone())
	if err != nil {
		s.warn(fmt.Errorf("the vehicle of %s stays in its file: %w", p.Name, err))
		return
	}
	p.data.Delete(rootVehicle)
	if s.Enter(e, r.Level) == nil { // which fails when it was saved with its chunk, too
		s.file(lot{by: p}, r.ents, []*entity.Entity{e}) // so that this file is written as soon as another one gets it
	}
	seat, _ := saved.Get(attached)
	id, _ := entity.ReadUUID(seat)
	if v := r.ents.ByUUID(id); v != nil && p.Vehicle == 0 && !p.Dead() && !p.sleeps && between(v.Body.Pos, p.Body.Pos) < besideMount {
		s.Board(p.Entity, v)
	}
}

// tickRiders keeps everybody who rides at their seat.
func (s *Entities) tickRiders(*tick.Tick) {
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		for i := 0; i < len(r.players); i++ { // listeners may send somebody away
			p := r.players[i]
			if p.wants&WantsOff != 0 && p.Vehicle != 0 && !p.pressed && !p.Dead() {
				s.Dismount(p.Entity)
			}
			p.pressed = false
		}
		kept := r.ridden[:0]
		for _, id := range r.ridden {
			v := r.ents.ByID(id)
			if v != nil && len(v.Riders) > 0 {
				s.sit(r, v)
				kept = append(kept, id)
			}
		}
		r.ridden = kept
	}
}

// turnRiders turns those along who do not look where they want to, also those who ride on riders.
func (s *Entities) turnRiders(r *room, v *entity.Entity, by float32) {
	if by == 0 {
		return
	}
	for _, id := range v.Riders {
		o := r.ents.ByID(id)
		if o == nil || o.Vehicle != v.ID {
			continue
		}
		s.turnRiders(r, o, by)
		if m, ok := o.Logic.(*Mob); !isPlayer(o) && (!ok || m.Still) {
			edit(o, func(b *entity.Body) { b.Rot.Yaw, b.HeadYaw = between180(b.Rot.Yaw+by), between180(b.HeadYaw+by) })
			faces(o)
		}
	}
}

func (s *Entities) sit(r *room, v *entity.Entity) {
	_, sails := v.Logic.(*Boat)
	for i, id := range v.Riders {
		o := r.ents.ByID(id)
		if o == nil || o.Vehicle != v.ID {
			continue
		}
		at := s.seatOf(v, o, i)
		turn := v.Body.Rot.Yaw - v.Next.Rot.Yaw
		_, looks := o.Logic.(*Mob) // at the bow by itself
		edit(o, func(b *entity.Body) {
			b.Pos, b.Vel, b.OnGround = at, geom.Vec3{}, false
			if !isPlayer(o) && turn != 0 {
				b.Rot.Yaw = between180(b.Rot.Yaw + turn)
			}
			if sails && !looks && !isPlayer(o) {
				b.Rot.Yaw = nearYaw(b.Rot.Yaw, v.Body.Rot.Yaw, boatTurn)
			}
		})
		if l := LivingOf(o); l != nil {
			l.Fallen = 0
		}
		r.ents.Moved(o)
		if len(o.Riders) > 0 {
			s.sit(r, o)
		}
	}
}

// seatOf returns where the feet of a rider are.
func (s *Entities) seatOf(v, rider *entity.Entity, place int) geom.Vec3 {
	info := s.Types.Info(v.Type)
	seat := geom.Vec3{Y: float64(v.Body.Size.Height)}
	if len(info.Seats) > 0 {
		seat = info.Seats[min(place, len(info.Seats)-1)]
		if info.Height > 0 {
			seat.Y *= float64(v.Body.Size.Height / info.Height)
		}
	}
	if x, ok := v.Logic.(*Boat); ok {
		seat = x.seat(v, place, isPlayer(rider))
	}
	if m, ok := v.Logic.(*Mob); ok {
		seat = s.mountSeat(v, m, seat, place)
	}
	kind := s.Types.Info(rider.Type)
	grip, scale := kind.Grip, float64(1)
	if kind.Is("Avatar") {
		scale = float64(s.factor(rider)) // those that sneak sit no higher
	} else if kind.Height > 0 {
		scale = float64(rider.Body.Size.Height / kind.Height)
	}
	if grip.Y *= scale; s.lying(rider) {
		grip = geom.Vec3{}
	}
	_, rolls := v.Logic.(*Cart)
	switch {
	case rolls && kind.Is("AbstractVillager"):
		seat, grip = geom.Vec3{}, geom.Vec3{}
	case kind.Is("Spider") && rider.Body.Size.Width >= v.Body.Size.Width:
		if kind.Class == "CaveSpider" {
			scale *= smallSpider
		}
		grip.Y += spiderSinks * scale
	}
	sin, cos := math.Sincos(float64(v.Body.Rot.Yaw) * math.Pi / 180)
	return geom.Vec3{X: v.Body.Pos.X + seat.X*cos - seat.Z*sin, Y: v.Body.Pos.Y + seat.Y - grip.Y, Z: v.Body.Pos.Z + seat.Z*cos + seat.X*sin}
}

// lying reports whether a rider lies on its seat instead of sitting in it.
func (s *Entities) lying(rider *entity.Entity) bool {
	k, pose := &s.known, rider.Body.Pose
	if pose == k.standing || LivingOf(rider) == nil {
		return false
	}
	return s.prone(rider, pose) || (pose == k.swimming || pose == k.gliding || pose == k.spinning) && s.Types.Info(rider.Type).Is("Avatar")
}

// Bits of what a client says its player wants to do.
const (
	WantsAhead uint8 = 1 << iota
	WantsBack
	WantsLeft
	WantsRight
	WantsUp
	WantsOff
)

// Steer takes over what a player who rides wants.
func (s *Entities) Steer(p *Player, wants uint8) {
	p.wants = wants
	if p.Vehicle == 0 {
		return
	}
	if wants&WantsOff != 0 {
		p.pressed = true
		s.Dismount(p.Entity)
		return
	}
	v := s.roomOf(p.Entity).ents.ByID(p.Vehicle)
	if v == nil || v.Riders[0] != p.ID {
		return
	}
	if x, ok := v.Logic.(*Boat); ok {
		ahead := wants&WantsAhead != 0
		x.paddle(s, v, wants&WantsRight != 0 && wants&WantsLeft == 0 || ahead, wants&WantsLeft != 0 && wants&WantsRight == 0 || ahead)
	}
}

const (
	fastestDrive = 100.0 // squared blocks per tick
	mostAstray   = 0.0625
	driveMargin  = 0.0625
)

// Drive takes over where a client says the vehicle of its player is now. It returns false when that cannot be, and the client
// has to be told where the vehicle really is.
func (s *Entities) Drive(p *Player, to geom.Vec3, look geom.Rot, ground bool) bool {
	r := s.roomOf(p.Entity)
	if !alive(p.Entity) || p.Vehicle == 0 {
		return false
	}
	v := r.ents.ByID(p.Vehicle)
	if v == nil || v.Riders[0] != p.ID {
		return false
	}
	x := s.reinsOf(p, v)
	if x == nil {
		return s.driveMob(p, v, to, look)
	}
	if v.Vehicle != 0 {
		return false
	}
	if x.driven != v.Age {
		x.start = v.Body.Pos
	}
	if !(between(to, x.start) <= fastestDrive) {
		return false
	}
	to = bounded(to)
	way := geom.Vec3{X: to.X - v.Body.Pos.X, Y: to.Y - v.Body.Pos.Y, Z: to.Z - v.Body.Pos.Z}
	if r.space.Free(entity.Grow(v.Body.Box(), -driveMargin, -driveMargin, -driveMargin), entity.Stance{}) {
		alone := func(is bool) {
			if h, ok := v.Logic.(vessel); ok {
				h.hull().alone = is
			}
		}
		tried, slim := v.Body, entity.Grow(v.Body.Box(), -boxMargin, -boxMargin, -boxMargin)
		alone(true)
		_, ok := r.space.MoveBy(&tried, way, &entity.Traits{Stance: entity.Stance{By: v}})
		enters := r.space.Caught(moveBox(slim, way), v) && !r.space.Caught(slim, v)
		if alone(false); !ok || enters || between(tried.Pos, to) > mostAstray {
			return false
		}
	} else if there := v.Body.Size.At(to); !r.space.Free(there, entity.Stance{}) && !r.space.Stuck(there, entity.Stance{}) {
		return false // the chunk is missing
	}
	look, was := turned(look), v.Body
	edit(v, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw, b.Vel, b.OnGround = to, look, look.Yaw, way, ground })
	x.driven, x.level = v.Age, way.Y >= -leastSink
	r.ents.Moved(v)
	s.sit(r, v)
	s.tellWay(v, was)
	return true
}

// reins are what the client of a player holds that moves a vehicle.
type reins struct {
	driven int32     // age of the vehicle when that happened last
	start  geom.Vec3 // where it was then before the first move
	level  bool      // it did not sink
}

const leastSink = 1.0 / 32 // blocks in a tick

// Hovering returns the vehicle that the client of a player has just moved without letting it sink, or nil.
func (s *Entities) Hovering(p *Player) *entity.Entity {
	r := s.roomOf(p.Entity)
	if r == nil {
		return nil
	}
	v := r.ents.ByID(p.Vehicle)
	if v == nil || v.Riders[0] != p.ID {
		return nil
	}
	if weightless, _ := v.Meta[s.known.noGravity].(bool); weightless {
		return nil
	}
	if x := s.reinsOf(p, v); x == nil || !x.level || v.Age-x.driven > 1 {
		return nil
	}
	return v
}

// reinsOf returns nil when the client of a player does not move what it rides.
func (s *Entities) reinsOf(p *Player, v *entity.Entity) *reins {
	switch x := v.Logic.(type) {
	case *Boat:
		return &x.reins
	case *Mob:
		if rod := s.rodFor(v); rod != "" && x.Gear[Saddle].Count > 0 && !x.Dead() && (s.isItem(p.equipment(MainHand), rod) || s.isItem(p.equipment(OffHand), rod)) {
			return &x.reins
		}
	}
	return nil
}

// tellWay tells of the way of a vehicle.
func (s *Entities) tellWay(e *entity.Entity, from entity.Body) {
	if (from.Pos != e.Body.Pos || from.Rot != e.Body.Rot) && s.env.Listener.Rolls() {
		s.env.Listener.Rolled(e, from)
	}
}

// takeBumps lets a listener for collisions alone cost one check per worker on a quiet tick.
func (s *Entities) takeBumps() (found bool) {
	for i := range s.workers {
		if s.workers[i].bumped {
			s.workers[i].bumped = false
			found = true
		}
	}
	return found
}

// tickVehicles visits vehicles in index order even when different workers noticed their collisions.
func (s *Entities) tickVehicles(*tick.Tick) {
	all := s.env.Listener.Rolls() || s.hears&Drives != 0
	bumps := s.hears&Bumps != 0 && s.takeBumps()
	if !all && !bumps {
		return
	}
	for _, r := range s.rooms {
		if r == nil || !r.has(s.classes["VehicleEntity"]) {
			continue
		}
		for e := range r.ents.All() {
			v, ok := e.Logic.(vessel)
			if !ok {
				continue
			}
			if !all && !v.hull().bumps.hit {
				if c, ok := e.Logic.(*Cart); !ok || c.glide == nil || len(c.met) == 0 {
					continue
				}
			}
			s.vehicles = append(s.vehicles, e)
		}
		for _, e := range s.vehicles {
			v, ok := e.Logic.(vessel)
			if ok && s.hears&Drives != 0 && alive(e) {
				s.env.Listener.Ticked(e)
			}
			if ok && all && alive(e) {
				from := v.hull().was
				if x, ok := v.(*Boat); ok && x.shifted {
					x.shifted, from = false, x.left
				}
				s.tellWay(e, from)
			}
			if ok && bumps && alive(e) {
				s.tellBumps(r.Level, e, v.hull())
			}
		}
		clear(s.vehicles)
		s.vehicles = s.vehicles[:0]
	}
}

// --- hits ---------------------------------------------------------------------------------------------------------------

func (s *Entities) hurtVessel(e *entity.Entity, v vessel, src Source, amount float32) bool {
	h, about := v.hull(), s.hurtOf(src.Type)
	if lasts, _ := e.Extra.Bool("Invulnerable"); lasts && !about.ignoresInvulnerable {
		return false
	}
	if !s.env.Listener.Cracking(e, src.By, &amount) || !alive(e) {
		return false
	}
	x, _ := v.(*Cart)
	if missile, ok := entityLogic[*Projectile](src.Direct); ok && x != nil && x.bomb != nil && missile.flight.arrow && missile.Fire > 0 {
		s.burst(e, x, src.Direct.Body.Vel.Squared())
		return true
	}
	h.side, h.rocking = -h.side, rocksFor
	if h.side == 0 {
		h.side = 1
	}
	h.Damage += countable(amount) * hullHit
	h.show(s, e)
	s.hiss(e, src.Type)
	s.noiseBy(e, noise.Hurt, src.By)
	if !alive(e) {
		return true
	}
	p, _ := s.playerOf(src.By)
	creative := p != nil && p.Abilities.Instabuild
	lights := x != nil && x.bomb != nil && (about.fire || about.blast || burningMissile(src.Direct))
	if !creative && h.Damage <= hullHolds && !lights {
		return true
	}
	if !s.env.Listener.Wrecking(e, src.By) || !alive(e) {
		h.Damage = hullHolds
		h.show(s, e)
		return true
	}
	if x != nil && x.bomb != nil && (lights || !creative && flatSquare(e.Body.Vel) >= pickUpSpeed) {
		if x.bomb.fuse < 0 {
			s.light(e, x, s.rand.Int32N(shortFuse)+s.rand.Int32N(shortFuse))
		}
		return true
	}
	l, at := s.Level(e), e.Body.Pos
	left := s.one(h.Item)
	if name, _ := e.Meta[s.known.customName].(*text.Text); name != nil && left.Count > 0 {
		left = s.withPart(left, namePart, name.Value)
	}
	if creative { // is heard as a hit only
		s.exit(e, entity.Killed)
	} else {
		s.breaks(e, nil)
	}
	if info := s.Types.Info(e.Type); p != nil && (info.Is("MinecartChest") || info.Is("AbstractChestBoat")) {
		s.AngerPiglins(p, blockAt(at), false)
	}
	if !creative && s.rule(l, "minecraft:entity_drops") {
		s.shed(e, l, at, s.hopping(), left)
	}
	return true
}

func burningMissile(e *entity.Entity) bool {
	x, ok := entityLogic[*Projectile](e)
	return ok && (x.Fire > 0 || x.flight.burns)
}

func flatSquare(v geom.Vec3) float64 { return v.X*v.X + v.Z*v.Z }

// --- what players do ----------------------------------------------------------------------------------------------------

// board lets a player get into a vehicle, or use it.
func (s *Entities) board(p *Player, e *entity.Entity, t Touch) bool {
	v, ok := e.Logic.(vessel)
	if !ok || p.Vehicle == e.ID {
		return false
	}
	x, isCart := v.(*Cart)
	switch {
	case isCart && x.burner:
		return s.stoke(p, e, x, t.Off)
	case isCart && !x.Seat:
		return s.showCargo(p, e)
	case t.Sneaks, len(e.Riders) >= v.seats(), s.drowned(e):
		return s.showCargo(p, e)
	}
	if !s.Mount(p.Entity, e) {
		return false
	}
	if isCart && s.has("minecraft:cushion") { // up to 26.2 no arm moves
		s.waves(p, p.slot(t.Off))
	}
	return true
}

// Launch puts a new boat or minecart into the world. It returns nil when there is no room for it.
func (s *Entities) Launch(l *tick.Level, kind registry.ID, at geom.Vec3, yaw float32) *entity.Entity {
	return s.launch(l, kind, at, yaw, item.Stack{}, nil, nil)
}

// launch makes a vehicle out of a stack, whose name it gets. costs is nil when no player pays for it, and ask may refuse it.
func (s *Entities) launch(l *tick.Level, kind registry.ID, at geom.Vec3, yaw float32, from item.Stack, costs *price, ask func(*entity.Entity) bool) *entity.Entity {
	if kind < 0 || int(kind) >= len(s.data.Entities) || !s.data.Entities[kind].Is("VehicleEntity") {
		return nil
	}
	r := s.rooms[l.Index]
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	e.Body.Pos, e.Body.Rot.Yaw = bounded(at), yaw
	e.Body.HeadYaw = yaw
	e.Next = e.Body
	dispensed := costs == nil && from.Count > 0 // that needs no room
	room := entity.Grow(e.Body.Box(), -boxMargin, -boxMargin, -boxMargin)
	if !dispensed && !r.space.Free(room, entity.Stance{}) || costs != nil && r.ends.Reaches(room) {
		return nil
	}
	s.loadVessel(e, e.Extra)
	if x, ok := e.Logic.(*Cart); ok && x.glide != nil && from.Count > 0 {
		if x.setOn(s, r, e); costs != nil && s.cartsIn(r, e) {
			return nil
		}
	}
	if name := s.part(from, namePart); name != nil {
		e.Set(s.known.customName, &text.Text{Value: name})
	}
	e.Dim = l.Dim.Key
	if ask != nil && !ask(e) || !s.env.Listener.Spawning(e, l, ByDefault) || !alive(e) || l.Ents.ByID(e.ID) != nil || !costs.paid() {
		return nil
	}
	s.enter(e, l)
	if costs != nil {
		at := e.Body.Pos
		if _, ok := e.Logic.(*Cart); ok {
			at.Y = math.Floor(at.Y) + 0.5
		}
		s.noiseAt(costs.by.Entity, noise.Place, at)
	}
	return e
}

// loadVessel gives a boat or minecart its logic.
func (s *Entities) loadVessel(e *entity.Entity, c *nbt.Compound) {
	info := s.Types.Info(e.Type)
	h := Hull{side: 1, Item: info.Key, cargo: s.stow(e, c)}
	h.fire, h.fallen = number(c, "Fire", 0), decimal(c, "fall_distance", 0)
	if s.data.ID(itemTypes, h.Item) == registry.None || info.Class == "MinecartCommandBlock" {
		h.Item = "minecraft:minecart"
	}
	if info.Is("AbstractMinecart") {
		x := &Cart{Hull: h, Seat: info.Class == "Minecart"}
		x.turned, _ = c.Bool("FlippedRotation")
		if s.glides {
			x.glide = &glide{}
		}
		x.tuning = readTuning(c)
		x.Fuel, x.Push = number(c, "Fuel", 0), geom.Vec3{X: decimal(c, "PushX", 0), Z: decimal(c, "PushZ", 0)}
		if x.drag = freeDrag; info.Is("AbstractMinecartContainer") {
			x.drag = float64(fullDrag + emptyBonus*fullest)
		}
		x.burner, x.lamp = info.Class == "MinecartFurnace", s.Types.Of(e.Type, "MinecartFurnace", "DATA_ID_FUEL")
		switch info.Class {
		case "MinecartHopper":
			enabled, known := c.Bool("Enabled")
			x.sucks, x.halted = x.cargo != nil, known && !enabled
		case "MinecartCommandBlock":
			x.order = orderOf(c, "")
			s.showOrder(e, x)
		case "MinecartSpawner":
			x.cage = cage.Read(c)
		case "MinecartTNT":
			x.bomb = &bomb{fuse: number(c, "fuse", unlit), power: decimal(c, "explosion_power", bombPower), factor: decimal(c, "explosion_speed_factor", 1)}
		}
		e.Logic = x
		s.dressUp(e)
		return
	}
	x := &Boat{Hull: h, Chest: info.Is("AbstractChestBoat"), Raft: info.Is("Raft") || info.Is("ChestRaft"), reins: reins{driven: neverDriven}}
	e.Logic = x
}

// TakeVehicle moves what a player rides into its file, together with the other riders, when it leaves the game. A vehicle that
// carries another player stays.
func (s *Entities) TakeVehicle(p *Player, file *nbt.Compound) {
	var all []*entity.Entity
	root, seat := s.stackOf(p)
	if p.Vehicle != 0 { // its file says where it has sat
		was := p.Body
		s.Dismount(p.Entity)
		s.Unseat(p.Entity)
		edit(p.Entity, func(b *entity.Body) { *b = was })
	}
	if root != nil && alive(root) {
		if saved := s.unload(root, &all); saved != nil {
			file.Put(rootVehicle, nbt.NewCompound().Put(attached, uuidInts(seat.UUID)).Put("Entity", saved))
		}
	}
	if r := s.roomOf(p.Entity); r != nil {
		s.file(lot{by: p}, r.ents, all)
	}
	delete(s.files, lot{by: p})
}

// NoteVehicle writes what a player rides into its file, so that both are together again after a crash.
func (s *Entities) NoteVehicle(p *Player, file *nbt.Compound) {
	r := s.roomOf(p.Entity)
	if r == nil {
		return
	}
	root, seat := s.stackOf(p)
	if root == nil || Fleeting(root) {
		s.file(lot{by: p}, r.ents, nil)
		return
	}
	file.Put(rootVehicle, nbt.NewCompound().Put(attached, uuidInts(seat.UUID)).Put("Entity", s.Save(root)))
	s.file(lot{by: p}, r.ents, []*entity.Entity{root})
}

// ShowVehicle adds what a player rides to its data, for commands, and says where it is as Describe does.
func (s *Entities) ShowVehicle(p *Player, data *nbt.Compound) *nbt.Compound {
	s.placeOnSeat(p.Entity, data)
	if root, seat := s.stackOf(p); root != nil {
		data.Put(rootVehicle, nbt.NewCompound().Put(attached, uuidInts(seat.UUID)).Put("Entity", s.Save(root)))
	}
	return data
}

// stackOf returns the lowest of the vehicles and the one that a player sits on. They are nil when the player rides on nothing of its own.
func (s *Entities) stackOf(p *Player) (root, seat *entity.Entity) {
	r := s.roomOf(p.Entity)
	if r == nil || !s.in(r, p.Entity) || p.Vehicle == 0 {
		return nil, nil
	}
	seat = r.ents.ByID(p.Vehicle)
	root = seat
	for range deepestStack {
		if above := r.ents.ByID(entityOf(root).Vehicle); above != nil {
			root = above
		}
	}
	if !alive(seat) || !alive(root) || isPlayer(root) || s.crew(r, root, 0) != 1 {
		return nil, nil
	}
	return root, seat
}

func entityOf(e *entity.Entity) *entity.Entity {
	if e == nil {
		return &entity.Entity{}
	}
	return e
}

// crew counts the players who ride e, directly or not.
func (s *Entities) crew(r *room, e *entity.Entity, depth int) (n int) {
	for _, id := range e.Riders {
		o := r.ents.ByID(id)
		switch {
		case o == nil || depth > deepestStack:
		case isPlayer(o):
			n += 1 + s.crew(r, o, depth+1)
		default:
			n += s.crew(r, o, depth+1)
		}
	}
	return n
}

// Rider is somebody who rides on something.
type Rider struct {
	Entity *entity.Entity
	On     entity.ID
}

// Party returns everybody who rides e, directly or not, those below first.
func (s *Entities) Party(e *entity.Entity) (list []Rider) {
	r := s.roomOf(e)
	if r == nil {
		return nil
	}
	for _, id := range e.Riders {
		if o := r.ents.ByID(id); o != nil {
			list = append(list, Rider{o, e.ID})
		}
	}
	for i := 0; i < len(list) && len(list) < manyRiders; i++ {
		for _, id := range list[i].Entity.Riders {
			if o := r.ents.ByID(id); o != nil {
				list = append(list, Rider{o, list[i].Entity.ID})
			}
		}
	}
	return list
}

const manyRiders = 1000
