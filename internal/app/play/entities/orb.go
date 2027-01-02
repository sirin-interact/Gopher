package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	orbGravity = 0.03
	orbHealth  = 5
	orbBounce  = -0.4
	orbTouch   = 2 * boxMargin
	orbReach   = 8.0 // blocks from which a player attracts orbs
	orbPull    = 0.1
	orbScan    = 20 // ticks between looks for equal orbs
	orbGroups  = 40 // orbs of different groups never flow together
	orbMerge   = 0.5
	orbPause   = 2 // ticks between two orbs a player takes
	lavaJump   = float64(float32(0.2))
)

// orbSizes are the points an orb can hold.
var orbSizes = [...]int32{2477, 1237, 617, 307, 149, 73, 37, 17, 7, 3, 1}

// Orb is the logic of an experience orb. Orbs of the same size at the same place are one entity.
type Orb struct {
	Value, Count int32
	Health       int32

	drift
	ripe   uint64    // clock from which on players take it, so that clients see it before
	target entity.ID // player it flies to
	given  bool      // a player gets its points just now
	next   orbMotion
	merge  func(*tick.Tick)
}

type orbMotion struct {
	drift
	target entity.ID
}

// Award drops experience points as orbs.
func (s *Entities) Award(l *tick.Level, at geom.Vec3, points int32) {
	s.award(l, at, points, orbOrigin{})
}

type orbOrigin struct {
	reason          string
	source, trigger entity.UUID
}

// Only newly created orbs take the origin of an award. Growing an existing
// orb increases its count without changing how it came into the world.
func (s *Entities) award(l *tick.Level, at geom.Vec3, points int32, from orbOrigin) {
	r := s.rooms[l.Index]
	drop := func(value int32) bool { // false when somebody who hears of it has closed the world
		e := s.newOrb(at, value)
		if from.reason != "" {
			data := nbt.NewCompound().Put("reason", from.reason)
			if from.source != (entity.UUID{}) {
				data.Put("source", uuidInts(from.source))
			}
			if from.trigger != (entity.UUID{}) {
				data.Put("trigger", uuidInts(from.trigger))
			}
			e.Extra = nbt.NewCompound().Put("Paper.ExpData", data)
		}
		if s.welcome(e, l, ByDefault) {
			s.enter(e, l)
		}
		return s.rooms[l.Index] == r
	}
	if points > 0 && r.set.MergeOrbs > 0 {
		for points += s.absorb(r, at); points > 0 && drop(min(points, r.mostInOrb())); points -= r.mostInOrb() {
		}
		return
	}
	for points > 0 {
		size := orbSize(points)
		points -= size
		if !s.growOrb(l, at, size) && !drop(size) {
			return
		}
	}
}

// awardWhole drops experience points as one orb, however many they are.
func (s *Entities) awardWhole(l *tick.Level, at geom.Vec3, points int32) {
	if s.rooms[l.Index].set.MergeOrbs > 0 {
		s.Award(l, at, points)
	} else if points > 0 {
		if e := s.newOrb(at, points); s.welcome(e, l, ByDefault) {
			s.enter(e, l)
		}
	}
}

func orbSize(points int32) int32 {
	for _, size := range orbSizes {
		if points >= size {
			return size
		}
	}
	return 0
}

func (s *Entities) newOrb(at geom.Vec3, value int32) *entity.Entity {
	e := s.Types.New(s.NewID(), s.newUUID(), s.known.orb)
	e.Body.Pos, e.Body.Rot.Yaw = bounded(at), s.rand.Float32()*360
	e.Body.Vel = geom.Vec3{X: s.rand.Float64()*0.4 - 0.2, Y: s.rand.Float64() * 0.4, Z: s.rand.Float64()*0.4 - 0.2}
	e.Next = e.Body
	e.Logic = &Orb{Value: value, Count: 1, Health: orbHealth, ripe: s.clock + 1}
	e.SetInt(s.known.value, value)
	return e
}

// growOrb adds one more to an orb of the same size close by.
func (s *Entities) growOrb(l *tick.Level, at geom.Vec3, value int32) bool {
	groups, grown := max(s.rooms[l.Index].set.OrbGroups, 1), false
	group := s.rand.Int32N(groups)
	s.rooms[l.Index].ents.OthersWithin(entity.Grow(geom.AABB{Min: at, Max: at}, 0.5, 0.5, 0.5), func(e *entity.Entity) bool {
		if o, ok := e.Logic.(*Orb); ok && o.Value == value && o.Count > 0 && o.Count < math.MaxInt32 && int32(e.ID)%groups == group {
			o.Count++
			o.age, o.next.age, grown = 0, 0, true
		}
		return !grown
	})
	return grown
}

func (o *Orb) bind(s *Entities, l *tick.Level, id entity.ID) {
	o.merge = func(*tick.Tick) { s.mergeOrbs(l, id) }
}

func (o *Orb) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	s, n, b := w.s, &o.next, &e.Next
	e.Next, n.drift, n.target = e.Body, o.drift, o.target
	dst = append(dst, moved(e))
	if w.room.void(b.Pos.Y) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	weight := orbGravity
	if w.weightless(e) {
		weight = 0
	}
	im := w.fluidsAround(b, s.Types.Info(e.Type).Eye)
	dst = w.smoulder(e, &n.drift, &im, dst)
	stuck := w.space.Blocked(b.Box()) || w.space.Caught(entity.Grow(b.Box(), orbTouch, orbTouch, orbTouch), e) // also at one that it lies on
	if im.EyesWet {
		b.Vel = geom.Vec3{X: b.Vel.X * waterDrag, Y: min(b.Vel.Y+buoyancy, floatSpeed), Z: b.Vel.Z * waterDrag}
	} else if !stuck {
		b.Vel.Y -= weight
	}
	if w.inLava(b.Pos) {
		spread := func(i uint64) float64 { return float64((roll(e, i) - roll(e, i+1)) * 0.2) }
		b.Vel = geom.Vec3{X: spread(1), Y: lavaJump, Z: spread(3)}
	}
	if (e.Age+1)%orbScan == 1 && w.twin(e, o) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: o.merge})
	}
	w.follow(e, b, n)
	if n.target == 0 && stuck {
		next := b.Box()
		next.Min, next.Max = plus(next.Min, b.Vel), plus(next.Max, b.Vel)
		if w.space.Blocked(next) || w.space.Caught(next, e) {
			w.escape(e, b)
		}
	}
	speed := b.Vel
	c, ok := w.travel(b, &n.drift, &entity.Traits{Gravity: weight, Drag: thingDrag})
	if !ok {
		e.Next = e.Body
		return n.grow(e, dst)
	}
	f := w.feel(e, &n.drift, speed)
	f.noticed = f.noticed || w.treads(b)
	friction := thingDrag
	if b.OnGround {
		friction *= w.space.Friction(b, &c)
	}
	b.Vel = overlay(b.Vel, float64(friction), float64(friction), float64(friction))
	if b.OnGround && speed.Y < -orbGravity {
		b.Vel.Y = speed.Y * orbBounce
	}
	im = w.space.Immerse(b, s.Types.Info(e.Type).Eye)
	return n.grow(e, w.harm(e, &n.drift, &im, &f, dst))
}

func plus(a, b geom.Vec3) geom.Vec3 { return a.Plus(b) }

func between(a, b geom.Vec3) float64 {
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return float64(x*x) + float64(y*y) + float64(z*z) // the conversions keep ARM from rounding differently in every caller
}

func (w *worker) inLava(p geom.Vec3) bool {
	state, _ := w.room.Blocks.Get(blockAt(p))
	return w.s.shapes.Lava(state)
}

// follow pulls an orb to the player it flies to, or to the nearest one.
func (w *worker) follow(e *entity.Entity, b *entity.Body, n *orbMotion) {
	var to *entity.Entity
	if n.target != 0 {
		to = w.room.ents.ByID(n.target)
	}
	if to == nil || !w.attracts(to) || between(to.Body.Pos, b.Pos) > orbReach*orbReach {
		to, n.target = nil, 0
		nearest := orbReach * orbReach
		for _, g := range w.pullers(b.Pos) {
			if d := between(g.at, b.Pos); d < nearest {
				to, nearest = w.room.players[g.who].Entity, d
				n.target = to.ID
			}
		}
	}
	if to == nil {
		return
	}
	way := geom.Vec3{X: to.Body.Pos.X - b.Pos.X, Y: to.Body.Pos.Y + float64(w.s.eye(to))/2 - b.Pos.Y, Z: to.Body.Pos.Z - b.Pos.Z}
	n2 := math.Sqrt(way.X*way.X + way.Y*way.Y + way.Z*way.Z)
	if pull := 1 - n2/orbReach; n2 > tiny {
		f := pull * pull * orbPull / n2
		b.Vel = plus(b.Vel, overlay(way, f, f, f))
	}
}

func (w *worker) attracts(e *entity.Entity) bool {
	if !alive(e) {
		return false
	}
	p, ok := e.Logic.(*Player)
	return ok && p.Mode != Spectator && !p.Dead()
}

// pullers narrows a crowded region to the players who could reach any orb
// in this chunk. Keep player order for ties and test exact distances in follow.
func (w *worker) pullers(at geom.Vec3) []human {
	players := w.humans(orbReach)
	if w.every || len(players) <= 8 {
		return players
	}
	p := entity.ChunkAt(at)
	if !w.orbs.ready || w.orbs.chunk != p {
		w.orbs.chunk, w.orbs.ready = p, true
		x, z := float64(p.X)*16+8, float64(p.Z)*16+8
		w.orbs.near = w.orbs.near[:0]
		for _, g := range players {
			if math.Abs(g.at.X-x) <= 8+orbReach && math.Abs(g.at.Z-z) <= 8+orbReach {
				w.orbs.near = append(w.orbs.near, g)
			}
		}
	}
	return w.orbs.near
}

func (o *Orb) settle(s *Entities, e *entity.Entity) {
	o.drift, o.target = o.next.drift, o.next.target
	s.flame(e, o.fire > 0)
}

func (o *Orb) survives(*Entities, registry.ID) bool { return false }

func (o *Orb) wear(_ *entity.Entity, amount float32) int32 {
	o.Health = worn(o.Health, amount)
	return o.Health
}

func (r *room) twins(e *entity.Entity, o *Orb, x *entity.Entity) (*Orb, bool) {
	other, ok := x.Logic.(*Orb)
	return other, ok && x != e && other.Value == o.Value && int32(x.ID-e.ID)%max(r.set.OrbGroups, 1) == 0
}

func (w *worker) twin(e *entity.Entity, o *Orb) bool {
	found := false
	w.room.ents.AroundOf(&w.s.known.orbs, entity.Grow(e.Body.Box(), orbMerge, orbMerge, orbMerge), func(x *entity.Entity) bool {
		_, found = w.room.twins(e, o, x)
		return !found
	})
	return found
}

func (s *Entities) mergeOrbs(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) {
		return
	}
	o, r := e.Logic.(*Orb), s.rooms[l.Index]
	if o.Count <= 0 || o.Count == math.MaxInt32 {
		return
	}
	var candidates [mostCompared]*entity.Entity
	near := candidates[:0]
	r.ents.OthersWithin(entity.Grow(e.Body.Box(), orbMerge, orbMerge, orbMerge), func(x *entity.Entity) bool {
		if other, ok := r.twins(e, o, x); ok && other.Count > 0 && other.Count <= math.MaxInt32-o.Count {
			near = append(near, x)
		}
		return len(near) < cap(near)
	})
	for _, x := range near {
		if !alive(e) || o.Count <= 0 || o.Count == math.MaxInt32 {
			return
		}
		if !alive(x) || !s.env.Listener.Fusing(x, e) || !alive(e) || !alive(x) {
			continue
		}
		other, ok := r.twins(e, o, x)
		if !ok || o.Count <= 0 || other.Count <= 0 || other.Count > math.MaxInt32-o.Count {
			continue
		}
		o.Count += other.Count
		o.age, o.next.age = min(o.age, other.age), min(o.next.age, other.next.age)
		s.exitAs(x, entity.Discarded, Merged)
	}
}

// takeOrb gives a player the points of one orb.
func (s *Entities) takeOrb(p *Player, e *entity.Entity, o *Orb) {
	if p.orbPause > 0 || !s.env.Listener.Gathering(p, e) || !alive(e) || !alive(p.Entity) || p.Dead() {
		return
	}
	if p.orbPause = max(s.env.Listener.Sated(p, orbPause), 0); !alive(e) || !alive(p.Entity) || p.Dead() {
		return
	}
	s.taken(e, p.Entity, 1)
	o.given = true
	if left := s.mend(p, e, o.Value); left > 0 {
		if left = s.env.Listener.Learning(p, e, left); left != 0 {
			s.AddExperience(p, left)
		}
	}
	o.given = false
	if o.Count > 0 { // only now, because listeners look at it
		o.Count--
	}
	if o.Count <= 0 && alive(e) {
		s.exitAs(e, entity.Killed, Taken)
	}
}

// Mend is mend for experience that a plugin gives. It repairs one thing only, and costs the same when a listener wants it repaired more or less.
func (s *Entities) Mend(p *Player, points int32) int32 { return s.mend(p, nil, points) }

// mend repairs what a player wears and holds, as far as enchantments turn experience into that. It returns the points that are left.
// Without an orb it stops after the first thing.
func (s *Entities) mend(p *Player, orb *entity.Entity, points int32) int32 {
	for points > 0 {
		var some [gearSlots]struct {
			slot int
			gear uint8
			st   item.Stack
			most int32 // that the points repair
		}
		n := 0
		for gear := range gearSlots {
			st := p.equipment(gear)
			if st.Count <= 0 || st.Patch == nil || !s.env.Items.Damageable(st) || s.env.Items.Damage(st) <= 0 {
				continue
			}
			by := s.env.Spells.Change(loot.RepairByXP, gearNames[gear], st, float32(points), &loot.Context{Rand: s.rand, Tool: st})
			if by == float32(points) || !(by >= 1) {
				continue
			}
			some[n].slot, some[n].gear, some[n].st, some[n].most = inventorySlots[gear], gear, st, int32(min(by, math.MaxInt32/2))
			if gear == MainHand {
				some[n].slot = p.Held
			}
			n++
		}
		if n == 0 {
			break
		}
		x := &some[s.rand.IntN(n)]
		worn := s.env.Items.Damage(x.st)
		healed := min(x.most, worn)
		uses := int32(int64(points) * int64(healed) / int64(x.most))
		if !s.env.Listener.Mending(p, orb, x.st, x.gear, uses, &healed) {
			break
		}
		now := p.Inventory.Get(x.slot) // the listener may have changed it
		there := now.Count > 0 && now.Item == x.st.Item && s.env.Items.Damageable(now)
		if there {
			worn = s.env.Items.Damage(now)
			healed = min(max(healed, 0), worn)
			p.Inventory.Set(x.slot, s.env.Items.WithDamage(now, worn-healed))
		}
		if orb == nil {
			return points - uses
		}
		if !there {
			break
		}
		if uses = int32(int64(points) * int64(healed) / int64(x.most)); healed == 0 || uses == 0 && now != x.st { // or a listener could keep it worn for ever
			break
		}
		points -= uses
	}
	return points
}
