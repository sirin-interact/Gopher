package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// riding is how players ride a species.
type riding struct {
	seats int                                                                   // 0 for one
	seat  func(s *Entities, e *entity.Entity, m *Mob, place int) geom.Vec3      // nil: as the data say
	holds func(s *Entities, p *Player, e *entity.Entity, m *Mob) bool           // whether a player steers; workers ask, too
	pace  func(s *Entities, e *entity.Entity, m *Mob) float64                   // most blocks per tick
	leaps func(s *Entities, e *entity.Entity, m *Mob, x *ridden, share float64) // nil: it cannot jump
	flies bool
	early bool // its foals wear saddles
}

// ridden is what a mount knows of the way its client takes. Natures of mounts embed it.
type ridden struct {
	at     int32   // age of the mount at its last move, refused or not
	went   int32   // the same for the last one that was not refused
	side   float64 // blocks it may still go; upwards they count for those that fly or swim
	rise   float64 // blocks that its last leap still lifts it
	aloft  int32   // moves in the air since it last stood, swam or was held
	rested int32   // age from which on it can leap again
}

func (x *ridden) bridle() *ridden { return x }

type steed interface{ bridle() *ridden }

const (
	spareTicks  = 10  // of its way that a mount may catch up with
	silentTicks = 10  // without word from the client until the mount falls by itself
	mostAloft   = 40  // moves until it has to sink
	deepestDrop = 4.0 // blocks per tick
	stepsUp     = 1.0 // blocks, at least when somebody steers
	swimsUp     = 0.5
	groundDepth = 0.1
	leastCharge = 0.4
	chargeFull  = 90
	riseSlack   = 0.1
	fullCharge  = 100
)

// steeredBy reports whether a player steers a being.
func (s *Entities) steeredBy(p *Player, e *entity.Entity, m *Mob) bool {
	return m.kind != nil && m.kind.rides != nil && e.Vehicle == 0 && !m.Dead() && len(e.Riders) > 0 && e.Riders[0] == p.ID && m.kind.rides.holds(s, p, e, m)
}

// led reports whether a player steers a being, so that it has no will of its own.
func (t *thought) led() bool {
	if len(t.e.Riders) == 0 {
		return false
	}
	p := t.player(t.e.Riders[0])
	return p != nil && (t.w.s.reinsOf(p, t.e) != nil || t.w.s.steeredBy(p, t.e, t.m))
}

// driven reports whether the client of the rider has moved a being lately.
func (t *thought) driven() bool {
	if t.m.ridden(t.w, t.e) {
		return true
	}
	x, ok := t.m.Nature.(steed)
	return ok && t.e.Age-x.bridle().went <= silentTicks
}

// obeys is think for a being that somebody steers.
func (t *thought) obeys() {
	if d := &t.m.dash; d.lasts > 0 {
		over := d.over > d.lasts
		if d.over++; over {
			d.lasts = 0
			if t.w.s.has("minecraft:frostbite") {
				t.plan(deed{do: tellsDash})
			}
		}
	}
	if t.m.kind.act != nil {
		t.m.kind.act(t)
	}
	t.speak()
}

// touches is what the blocks do to a being that the client of its rider moves.
func (t *thought) touches() {
	d := drift{fallen: t.m.Fallen}
	f := t.w.feel(t.e, &d, geom.Vec3{})
	if f.noticed {
		t.plan(deed{do: feelsBlocks})
	}
	t.m.grip = t.w.s.clutch(&t.m.Living, &f, t.m.kind.slips)
	t.bear(&f)
}

func seatsOn(e *entity.Entity) int {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.rides != nil {
		return max(m.kind.rides.seats, 1)
	}
	return 1
}

// foalSeats are where riders sit on the young, in 1.21.11 and since 26.1. They are not where the grown ones have them.
var foalSeats = map[string][2]geom.Vec3{
	"horse":          {{Y: 0.8625}, {Y: 1.0325}},
	"skeleton_horse": {{Y: 0.784375}, {Y: 0.945}},
	"zombie_horse":   {{Y: 0.784375}, {Y: 0.945}},
	"donkey":         {{Y: 0.671875}, {Y: 0.765625, Z: -0.15625}},
	"mule":           {{Y: 0.721875}, {Y: 0.815625, Z: -0.15625}},
	"llama":          {{Y: 0.52875, Z: -0.15}, {Y: 0.81, Z: -0.15}},
}

// mountSeat returns the seat of a rider on a mob, where that is not as the data say.
func (s *Entities) mountSeat(e *entity.Entity, m *Mob, usual geom.Vec3, place int) geom.Vec3 {
	if m.kind == nil || m.kind.rides == nil {
		return usual
	}
	size, _ := s.Types.Size(e.Type, e.Body.Pose, m.Baby())
	scale := float64(e.Body.Size.Height / size.Height)
	if seat := m.kind.rides.seat; seat != nil {
		return times(seat(s, e, m, place), scale)
	}
	if seats, ok := foalSeats[m.kind.voice]; ok && m.Baby() {
		return times(seats[switched(s.modernMounts(e))], scale)
	}
	return usual
}

// driveMob is Drive for a being.
func (s *Entities) driveMob(p *Player, v *entity.Entity, to geom.Vec3, look geom.Rot) bool {
	m, ok := v.Logic.(*Mob)
	if !ok || !s.steeredBy(p, v, m) {
		return false
	}
	k, ok := m.Nature.(steed)
	if !ok {
		return false
	}
	x, r := k.bridle(), s.roomOf(v)
	pace := m.kind.rides.pace(s, v, m)
	x.side = min(x.side+pace*float64(min(v.Age-x.at, spareTicks)), pace*spareTicks)
	x.at, m.rest.now = v.Age, false
	if v.Body.OnGround {
		x.aloft = 0
	}
	to = bounded(to)
	way := geom.Vec3{X: to.X - v.Body.Pos.X, Y: to.Y - v.Body.Pos.Y, Z: to.Z - v.Body.Pos.Z}
	far := math.Hypot(way.X, way.Z)
	flies, wet := m.kind.rides.flies, m.fluids.Water > 0 || m.fluids.Lava > 0
	if flies {
		far = math.Hypot(far, way.Y)
	} else if wet {
		far = math.Hypot(far, max(way.Y, 0))
	}
	step := m.Value(s.known.stepHeight)
	if !(far <= x.side) || way.Y < -deepestDrop || !flies && !wet && way.Y > max(x.rise, step, stepsUp)+riseSlack {
		return false
	}
	x.side -= far // now, because a refused move costs the search, too
	stance, tried := s.feet(v, &m.Living), v.Body
	c, ok := r.space.MoveBy(&tried, way, &entity.Traits{Step: float32(step), Stance: stance})
	down, _ := r.space.Slide(tried.Box(), geom.Vec3{Y: -groundDepth}, 0, false, stance)
	ground := c.Supported || down.Y > -groundDepth
	loose := !flies && !ground && !wet && m.grip == geom.Vec3{}
	switch {
	case !ok || between(tried.Pos, to) > mostAstray:
		return false
	case !flies && !ground && way.Y > x.rise+riseSlack && !(wet && way.Y <= swimsUp):
		return false
	case loose && way.Y > -leastSink && x.aloft >= mostAloft:
		return false
	}
	to = tried.Pos // where the blocks let it go
	way = geom.Vec3{X: to.X - v.Body.Pos.X, Y: to.Y - v.Body.Pos.Y, Z: to.Z - v.Body.Pos.Z}
	x.went = v.Age
	if x.aloft++; !loose {
		x.aloft = 0
	}
	if x.rise = max(x.rise-max(way.Y, 0), 0); ground {
		x.rise = 0
	}
	look, was := turned(look), v.Body
	edit(v, func(b *entity.Body) {
		b.Pos, b.Rot, b.HeadYaw, b.Vel, b.OnGround = to, geom.Rot{Yaw: look.Yaw, Pitch: look.Pitch / 2}, look.Yaw, way, ground
	})
	r.ents.Moved(v)
	s.sit(r, v)
	s.fall(r, v, &m.Living, way)
	s.tellWay(v, was)
	return true
}

// mountOf returns what a player steers, or nil.
func (s *Entities) mountOf(p *Player) (*entity.Entity, *Mob, *ridden) {
	if !alive(p.Entity) || p.Vehicle == 0 {
		return nil, nil, nil
	}
	v := s.roomOf(p.Entity).ents.ByID(p.Vehicle)
	if !alive(v) {
		return nil, nil, nil
	}
	m, ok := v.Logic.(*Mob)
	if !ok || !s.steeredBy(p, v, m) {
		return nil, nil, nil
	}
	x, ok := m.Nature.(steed)
	if !ok {
		return nil, nil, nil
	}
	return v, m, x.bridle()
}

// Leap lets the mount of a player jump, or dash. charge is from 0 to 100. It returns false when it cannot.
func (s *Entities) Leap(p *Player, charge int32) bool {
	v, m, x := s.mountOf(p)
	if v == nil || m.kind.rides.leaps == nil || v.Age < x.rested || !v.Body.OnGround && m.fluids.Water <= 0 {
		return false
	}
	share := 1.0
	if charge = min(max(charge, 0), fullCharge); charge < chargeFull {
		share = leastCharge + leastCharge*float64(charge)/chargeFull
	}
	if !s.env.Listener.Vaulting(v, float32(share)) || !s.still(s.roomOf(v), v, m) {
		return false
	}
	x.aloft = 0
	m.kind.rides.leaps(s, v, m, x, share)
	return true
}

// sheds drops riders whose heads are under water from those that cannot carry them there.
func (t *thought) sheds() {
	if len(t.e.Riders) == 0 || t.m.fluids.Water <= 0 || !t.w.s.data.Tagged(entityTypes, "minecraft:dismounts_underwater", t.e.Type) {
		return
	}
	for _, id := range t.e.Riders {
		if o := t.w.room.ents.ByID(id); o != nil {
			at := o.Body.Pos
			if at.Y += float64(t.w.s.eye(o)); t.drowns(at) {
				t.plan(deed{do: dropsRider, other: id})
			}
		}
	}
}

func (t *thought) drowns(at geom.Vec3) bool {
	p := blockAt(at)
	state, _ := t.w.room.Blocks.Get(p)
	deep, _ := t.w.space.Fluids(state, p)
	return deep > 0 && float64(p.Y)+float64(deep) > at.Y
}

func dropsRider(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) && o.Vehicle == e.ID {
		s.Dismount(o)
	}
}

// steedExit finds a place for who gets off a horse, a llama or a camel: on the side of its main hand, or else on the other one. Which
// side that is depends on where the rider looks, only llamas and those without a will of their own go by the look of the mount. A
// player bends down where it has to. Without a place it stays where the mount is.
func (s *Entities) steedExit(r *room, rider, mount *entity.Entity) geom.Vec3 {
	b, sizes := &mount.Body, []entity.Size{rider.Body.Size}
	if isPlayer(rider) {
		for _, pose := range [...]string{"crouching", "swimming"} {
			low, _ := s.built(rider, s.Types.Pose(pose), false)
			sizes = append(sizes, low)
		}
	}
	side, look := 90.0, rider.Body.Rot.Yaw
	if s.leftHanded(rider) {
		side = -side
	}
	if s.data.Entities[mount.Type].Is("Llama") || mount.Logic.(*Mob).Still {
		look = b.Rot.Yaw
	}
	for _, turn := range [...]float64{side, -side} {
		sin, cos := math.Sincos((float64(look) + turn) * math.Pi / 180)
		gap := (float64(b.Size.Width+rider.Body.Size.Width)/2 + exitGap) / max(math.Abs(sin), math.Abs(cos))
		x, z, top := b.Pos.X-sin*gap, b.Pos.Z+cos*gap, b.Pos.Y+float64(b.Size.Height)+exitHigher
		for _, size := range sizes {
			for y := math.Floor(b.Pos.Y); y < top; y++ {
				at := geom.Vec3{X: x, Y: r.footing(s, geom.Vec3{X: x, Y: y, Z: z}), Z: z}
				if at.Y <= top && !math.IsInf(at.Y, 0) && r.space.Free(size.At(at), entity.Stance{}) {
					return at
				}
			}
		}
	}
	return b.Pos
}

const (
	exitGap    = 1e-5 // blocks between a mount and who gets off
	exitHigher = 0.75 // than the mount, at most
)

// footing returns how high one stands in a block, or on the one below when that fills its own.
func (r *room) footing(s *Entities, at geom.Vec3) float64 {
	p := blockAt(at)
	in, _ := r.Blocks.Get(p)
	if top := s.terrain.Top(in); top > 0 {
		return at.Y + float64(top)
	}
	p.Y--
	if below, _ := r.Blocks.Get(p); s.terrain.Top(below) >= 1 {
		return at.Y - 1 + float64(s.terrain.Top(below))
	}
	return math.Inf(-1)
}

func (s *Entities) leftHanded(e *entity.Entity) bool {
	if isPlayer(e) {
		return e.Meta[s.known.mainHand] == uint8(0)
	}
	left, _ := e.Extra.Bool("LeftHanded")
	return left
}

const longestLeap = 200 // ticks, for those that no weight pulls down

// leapHeight returns how high a jump with a speed upwards gets.
func leapHeight(speed, gravity float64) (height float64) {
	for n := 0; speed > 0 && n < longestLeap; n++ {
		height, speed = height+speed, (speed-gravity)*airDrag
	}
	return height
}

// loaded is the Nature of a mount with a window, in which not everybody lets others look.
type loaded interface{ shares() bool }

// OpenBags shows a player the things of the mount it rides. It returns false when there is no window.
func (s *Entities) OpenBags(p *Player) bool {
	if !alive(p.Entity) || p.Vehicle == 0 || s.env.Saddle == nil {
		return false
	}
	v := s.roomOf(p.Entity).ents.ByID(p.Vehicle)
	if !alive(v) {
		return false
	}
	m, ok := v.Logic.(*Mob)
	if !ok || m.Dead() {
		return false
	}
	x, ok := m.Nature.(loaded)
	return ok && x.shares() && s.env.Saddle(p, v, s.Bag(v))
}

// porter is the Nature of a being that can carry a chest.
type porter interface {
	takesChest(s *Entities, e *entity.Entity, m *Mob) bool
}

func (s *Entities) dispenseChest(d Dispenser, front geom.BlockPos) bool {
	for _, e := range s.beingsIn(d.Level, front) {
		if m, ok := e.Logic.(*Mob); ok {
			if x, ok := m.Nature.(porter); ok && x.takesChest(s, e, m) {
				if s.has("minecraft:frostbite") {
					at := middle(front)
					at.Y += 0.5
					s.sound(d.Level, at, key.Key("minecraft:entity."+m.kind.voice+".chest"), sourceBlocks, 1, s.voice())
				}
				return true
			}
		}
	}
	return false
}
