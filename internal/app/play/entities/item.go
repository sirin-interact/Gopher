package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	itemGravity = 0.04
	itemHealth  = 5
	itemDrag    = thingDrag

	// NeverPicked is a delay after which nobody can pick an item up, however long it takes.
	NeverPicked   = 32767
	pickedAfter   = 10 // ticks, for what blocks and dead mobs drop
	throwDelay    = 40
	mergeMoving   = 2 // ticks between looks for equal items
	mergeResting  = 40
	mostPerThing  = 64
	mostCompared  = 32 // candidates for one item or orb, even when a listener keeps the whole heap apart
	settledBounce = -0.5
	itemsTread    = 775 // protocol from which on items weigh on the block below in every tick, and not only when they move
)

// Item is the logic of a dropped stack.
type Item struct {
	Stack   item.Stack
	Health  int32
	Delay   int32       // ticks until it can be picked up, or NeverPicked; SetDelay changes it
	Owner   entity.UUID // the only one who may pick it up, zero for everybody
	Thrower entity.UUID

	drift
	life  int32 // ticks after which it vanishes, by the settings
	next  itemMotion
	calm  bool      // lies where nothing moves it
	speed geom.Vec3 // that it has while it lies there
	merge func(*tick.Tick)
}

// itemMotion is what act works out for the next tick.
type itemMotion struct {
	drift
	delay int32
	calm  bool
	speed geom.Vec3
}

// Pop drops what a block at p gives, unless blocks drop nothing.
func (s *Entities) Pop(l *tick.Level, p geom.BlockPos, st item.Stack) *entity.Entity {
	if !s.rule(l, "minecraft:block_drops") {
		return nil
	}
	around := func(v int32) float64 { return float64(v) + 0.25 + s.rand.Float64()*0.5 }
	size, _ := s.Types.Size(s.known.item, 0, false)
	at := geom.Vec3{X: around(p.X), Y: around(p.Y) - float64(size.Height)/2, Z: around(p.Z)}
	return s.Spill(l, at, s.hopping(), st, pickedAfter)
}

// Spill is DropItem for what comes out of a block.
func (s *Entities) Spill(l *tick.Level, at, speed geom.Vec3, st item.Stack, delay int32) *entity.Entity {
	if s.withheld.in != l || st.Count <= 0 {
		return s.DropItem(l, at, speed, st, delay)
	}
	e := s.newItem(at, speed, st, delay)
	e.Dim = l.Dim.Key
	s.withheld.items = append(s.withheld.items, e)
	return e
}

// withheld are the items of a level that Spill collects while somebody wants that.
type withheld struct {
	in    *tick.Level // nil for none
	items []*entity.Entity
}

// Withhold collects what Spill makes in a level during a call instead of dropping it.
func (s *Entities) Withhold(l *tick.Level, do func()) []*entity.Entity {
	outer := s.withheld
	s.withheld = withheld{in: l}
	defer func() { s.withheld = outer }()
	do()
	return s.withheld.items
}

// Let drops items that are not in the world yet.
func (s *Entities) Let(l *tick.Level, items []*entity.Entity) {
	for _, e := range items {
		if it, ok := e.Logic.(*Item); ok && alive(e) {
			s.release(e, l, it.Stack)
		}
	}
}

// DropItem puts a stack into the world. It returns nil when there is nothing to drop or a plugin refuses.
func (s *Entities) DropItem(l *tick.Level, at, speed geom.Vec3, st item.Stack, delay int32) *entity.Entity {
	e := s.newItem(at, speed, st, delay)
	if !s.release(e, l, st) || !alive(e) {
		return nil
	}
	return e
}

// Loose returns an item that is not in the world.
func (s *Entities) Loose(l *tick.Level, at geom.Vec3, st item.Stack) *entity.Entity {
	e := s.newItem(at, geom.Vec3{}, st, 0)
	e.Dim = l.Dim.Key
	return e
}

func (s *Entities) newItem(at, speed geom.Vec3, st item.Stack, delay int32) *entity.Entity {
	e := s.Types.New(s.NewID(), s.newUUID(), s.known.item)
	speed, _ = limited(speed)
	e.Body.Pos, e.Body.Vel, e.Body.Rot.Yaw = bounded(at), speed, s.rand.Float32()*360
	e.Next = e.Body
	it := &Item{Health: itemHealth, Delay: delay}
	e.Logic = it
	s.setStack(e, it, st)
	return e
}

func (s *Entities) setStack(e *entity.Entity, it *Item, st item.Stack) {
	it.Stack = st
	e.Set(s.known.stack, st)
}

// release adds a new item to a level unless a plugin refuses. A plugin may also take it for itself, then it is gone.
func (s *Entities) release(e *entity.Entity, l *tick.Level, st item.Stack) bool {
	e.Dim = l.Dim.Key
	if st.Count <= 0 || !s.env.Listener.Appearing(e, st) {
		return false
	}
	if alive(e) {
		s.enter(e, l)
	}
	return true
}

// SetDelay changes after how many ticks the item can be picked up, also while a move of it is on the way.
func (it *Item) SetDelay(ticks int32) { it.Delay, it.next.delay = ticks, ticks }

// SetAge changes how long the item lies there, unless it stays for ever.
func (it *Item) SetAge(ticks int32) {
	if it.age != ageless {
		it.age, it.next.age = ticks, ticks
	}
}

const savedForMobs = "Paper.CanMobPickup"

// forMobs reports whether a mob may pick a thing up now, which plugins can forbid.
func (it *Item) forMobs(e *entity.Entity) bool {
	return it.Delay == 0 && it.Stack.Count > 0 && !guarded(e)
}

// guarded reports whether only players may pick a thing up.
func guarded(e *entity.Entity) bool {
	may, said := e.Extra.Bool(savedForMobs)
	return said && !may
}

func (it *Item) bind(s *Entities, l *tick.Level, id entity.ID) {
	it.life = s.rooms[l.Index].itemLife(it.Stack.Item)
	it.merge = func(*tick.Tick) { s.mergeItem(l, id) }
}

func (it *Item) mergeable(s *Entities) bool {
	return it.Delay != NeverPicked && it.age != ageless && it.age < it.life && it.Stack.Count < s.env.Items.StackSize(it.Stack)
}

// walled reports whether a block between two things keeps them from flowing together.
func (r *room) walled(space *entity.Space, a, b *entity.Entity) bool {
	return r.set.WalledMerge && !space.Clear(middleOf(a), middleOf(b))
}

func middleOf(e *entity.Entity) geom.Vec3 {
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	return at
}

func (it *Item) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	s, n, b := w.s, &it.next, &e.Next
	e.Next, n.drift, n.delay = e.Body, it.drift, it.Delay
	dst = append(dst, moved(e))
	if it.Stack.Count <= 0 || w.room.void(b.Pos.Y) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	if it.lies(w, e) {
		if n.delay > 0 && n.delay != NeverPicked {
			n.delay--
		}
		return n.growTo(it.life, e, dst)
	}
	now := e.Age + 1
	eye := s.Types.Info(e.Type).Eye
	im := w.fluidsAround(b, eye)
	dst = w.smoulder(e, &n.drift, &im, dst)
	if n.delay > 0 && n.delay != NeverPicked {
		n.delay--
	}
	gravity := itemGravity
	if weightless, _ := e.Meta[s.known.noGravity].(bool); weightless {
		gravity = 0
	}
	switch {
	case im.Water > floats:
		b.Vel = drifting(b.Vel, waterDrag)
	case im.Lava > floats:
		b.Vel = drifting(b.Vel, lavaDrag)
	default:
		b.Vel.Y -= gravity
	}
	moves := !b.OnGround || b.Vel.X*b.Vel.X+b.Vel.Z*b.Vel.Z > restingPace || (now+int32(e.ID))%restingGap == 0
	var f felt
	if moves {
		var ok bool
		if f, ok = w.step(e, n, gravity); !ok {
			e.Next, n.calm = e.Body, false
			return n.growTo(it.life, e, dst)
		}
	} else {
		w.space.Rest(b, entity.Stance{})
		f = w.feel(e, &n.drift, b.Vel)
	}
	treads := w.treads(b)
	f.noticed = f.noticed || treads && (moves || s.data.Version.Protocol >= itemsTread)
	every := int32(mergeResting)
	if blockAt(b.Pos) != blockAt(e.Body.Pos) {
		every = mergeMoving
	}
	if now%every == 0 && it.mergeable(s) && w.partner(e, it) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: it.merge})
	}
	if moves {
		im = w.fluidsAround(b, eye)
	} else {
		im.Push(&b.Vel, w.room.fastLava, false)
	}
	dst = w.harm(e, &n.drift, &im, &f, dst)
	n.calmDown(e, &im, &f)
	n.calm = n.calm && !treads
	return n.growTo(it.life, e, dst)
}

const (
	floats    = float64(float32(0.1)) // depth from which a thing no longer falls
	boxMargin = 1e-7
)

func drifting(v geom.Vec3, drag float64) geom.Vec3 {
	up := v.Y
	if up < floatSpeed {
		up += buoyancy
	}
	return geom.Vec3{X: v.X * drag, Y: up, Z: v.Z * drag}
}

// step moves an item for one tick. It fails while the blocks around are not loaded.
func (w *worker) step(e *entity.Entity, n *itemMotion, gravity float64) (f felt, ok bool) {
	b, friction := &e.Next, itemDrag
	speed := b.Vel
	var c entity.Contact
	inner := entity.Grow(b.Box(), -boxMargin, -boxMargin, -boxMargin)
	stuck := w.room.ends.Reaches(inner) || w.space.Stuck(inner, entity.Stance{}) || w.space.Caught(inner, e)
	if stuck {
		w.escape(e, b)
		b.Pos = plus(b.Pos, b.Vel)
		_, ok = w.room.Blocks.Get(blockAt(b.Pos))
	} else {
		c, ok = w.travel(b, &n.drift, &entity.Traits{Gravity: gravity, Drag: itemDrag})
	}
	if !ok {
		return f, false
	}
	if b.OnGround {
		friction *= w.space.Friction(b, &c)
	}
	// Blocks do nothing to what is stuck in them.
	if !stuck {
		f = w.feel(e, &n.drift, speed)
	}
	aside := e.Keeps(float64(friction))
	b.Vel = overlay(b.Vel, aside, e.Keeps(float64(itemDrag)), aside)
	if b.OnGround && b.Vel.Y < 0 {
		b.Vel.Y *= settledBounce
	}
	return f, true
}

func (it *Item) settle(s *Entities, e *entity.Entity) {
	it.drift, it.Delay, it.calm, it.speed = it.next.drift, it.next.delay, it.next.calm, it.next.speed
	s.flame(e, it.fire > 0)
}

func (it *Item) survives(s *Entities, damage registry.ID) bool { return s.resists(it.Stack, damage) }

func (it *Item) wear(_ *entity.Entity, amount float32) int32 {
	it.Health = worn(it.Health, amount)
	return it.Health
}

func (r *room) mergeBox(b *entity.Body) geom.AABB {
	up := 0.0
	if !r.set.FlatMerge {
		up = max(r.set.Merge-0.5, 0)
	}
	return entity.Grow(b.Box(), r.set.Merge, up, r.set.Merge)
}

// partner reports whether something around e may flow together with it.
func (w *worker) partner(e *entity.Entity, it *Item) bool {
	found, compared := false, 0
	w.items(w.room.mergeBox(&e.Body), func(o *entity.Entity, other *Item) bool {
		if o != e && other.Stack.Item == it.Stack.Item && other.mergeable(w.s) {
			found = w.s.together(e, o) && !w.room.walled(w.space, e, o)
			compared++
		}
		return !found && compared < mostCompared
	})
	return found
}

// together reports whether two items fit into one stack.
func (s *Entities) together(e, o *entity.Entity) bool {
	a, b := e.Logic.(*Item), o.Logic.(*Item)
	return a.Stack.Item == b.Stack.Item && a.Owner == b.Owner && guarded(e) == guarded(o) && a.mergeable(s) && b.mergeable(s) &&
		a.Stack.Count+b.Stack.Count <= min(s.env.Items.StackSize(a.Stack), mostPerThing) && item.Same(a.Stack, b.Stack)
}

func (s *Entities) mergeItem(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) {
		return
	}
	it := e.Logic.(*Item)
	if !it.mergeable(s) {
		return
	}
	// Take a bounded snapshot before calling listeners, which may change the index.
	// OthersWithin skips players and keeps the same order as InBox.
	var candidates [mostCompared]*entity.Entity
	near := candidates[:0]
	r := s.rooms[l.Index]
	r.ents.OthersWithin(r.mergeBox(&e.Body), func(o *entity.Entity) bool {
		if other, ok := o.Logic.(*Item); ok && o != e && other.Stack.Item == it.Stack.Item && other.mergeable(s) {
			near = append(near, o)
		}
		return len(near) < cap(near)
	})
	for _, o := range near {
		if !alive(e) {
			return
		}
		other := o.Logic.(*Item)
		if !alive(o) || !s.together(e, o) || r.walled(r.space, e, o) {
			continue
		}
		to, from := e, o
		if other.Stack.Count >= it.Stack.Count {
			to, from = o, e
		}
		if !s.env.Listener.Merging(from, to) {
			continue
		}
		if !alive(e) {
			return
		}
		if !alive(o) || !s.together(e, o) {
			continue
		}
		s.join(to, from)
		s.exitAs(from, entity.Discarded, Merged)
		if from == e || !it.mergeable(s) {
			return
		}
	}
}

func (s *Entities) join(to, from *entity.Entity) {
	a, b := to.Logic.(*Item), from.Logic.(*Item)
	st := a.Stack
	st.Count += b.Stack.Count
	s.setStack(to, a, st)
	a.Delay, a.age = max(a.Delay, b.Delay), min(a.age, b.age)
	a.next.delay, a.next.age = max(a.next.delay, b.next.delay), min(a.next.age, b.next.age)
}

// mouth is where the things appear that somebody lets go of.
func (s *Entities) mouth(e *entity.Entity) geom.Vec3 {
	at := e.Body.Pos
	at.Y += float64(s.eye(e)) - float64(float32(0.3))
	return at
}

// throwItem makes the item that somebody throws the way it looks.
func (s *Entities) throwItem(e *entity.Entity, st item.Stack) *entity.Entity {
	const speed, strew = 0.3, 0.02
	yaw, pitch := float64(e.Body.Rot.Yaw)*math.Pi/180, float64(e.Body.Rot.Pitch)*math.Pi/180
	angle, off := s.rand.Float64()*2*math.Pi, strew*s.rand.Float64()
	return s.newItem(s.mouth(e), geom.Vec3{
		X: -math.Sin(yaw)*math.Cos(pitch)*speed + math.Cos(angle)*off,
		Y: -math.Sin(pitch)*speed + 0.1 + (s.rand.Float64()-s.rand.Float64())*0.1,
		Z: math.Cos(yaw)*math.Cos(pitch)*speed + math.Sin(angle)*off,
	}, st, throwDelay)
}

// hopping is how fast something flies that has just fallen out of what broke.
func (s *Entities) hopping() geom.Vec3 {
	return geom.Vec3{X: s.rand.Float64()*0.2 - 0.1, Y: 0.2, Z: s.rand.Float64()*0.2 - 0.1}
}

// scattered is the speed of what falls anywhere next to a body.
func (s *Entities) scattered() geom.Vec3 {
	speed, angle := s.rand.Float64()*0.5, s.rand.Float64()*2*math.Pi
	return geom.Vec3{X: -math.Sin(angle) * speed, Y: float64(float32(0.2)), Z: math.Cos(angle) * speed}
}

// Throw lets a player drop a stack that was taken out of its inventory already. It returns false when a plugin refuses: the
// player gets the stack back then, as far as it has room.
func (s *Entities) Throw(p *Player, st item.Stack) bool {
	if st.Count <= 0 || s.quits(p) {
		return false
	}
	e := s.throwItem(p.Entity, st)
	it := e.Logic.(*Item)
	it.Thrower, e.Dim = p.UUID, p.Dim
	if !s.env.Listener.Dropping(p, e) && alive(p.Entity) {
		s.takeBack(p, it.Stack)
		return false
	}
	return !alive(e) || s.release(e, s.Level(p.Entity), it.Stack)
}

// takeBack returns what a player may not drop, to its hand if that is empty.
func (s *Entities) takeBack(p *Player, st item.Stack) {
	if p.Inventory.Get(p.Held).Count <= 0 {
		p.Inventory.Set(p.Held, st)
	} else if left := p.Inventory.Give(st, p.Held); left.Count > 0 {
		e := s.throwItem(p.Entity, left)
		s.release(e, s.Level(p.Entity), left)
	}
}

// TakeUnseen lets e vanish instead of flying to whoever takes it at this moment. Listeners call it when they are asked about that.
func (s *Entities) TakeUnseen(e *entity.Entity, on bool) {
	if s.unseen = nil; on {
		s.unseen = e
	}
}

// taken shows how something flies to whoever picks it up.
func (s *Entities) taken(e, by *entity.Entity, count int32) {
	if s.unseen == e {
		s.unseen = nil
		return
	}
	s.env.Audience.Watchers(e, &out.Pickup{Item: int32(e.ID), By: int32(by.ID), Count: count})
}

// pick lets a player take an item it touches.
func (s *Entities) pick(p *Player, e *entity.Entity, it *Item) {
	if it.Delay != 0 || it.Owner != (entity.UUID{}) && it.Owner != p.UUID {
		return
	}
	room := p.room(s, it.Stack)
	if room <= 0 && !p.Abilities.Instabuild {
		return
	}
	before := it.Stack
	s.unseen = nil
	if !s.env.Listener.Picking(p.Entity, e, max(before.Count-room, 0)) || !alive(e) || e.Logic != it || p.gone() || it.Stack.Count <= 0 {
		return
	}
	st := it.Stack
	left := p.Inventory.Give(st, p.Held)
	if p.Abilities.Instabuild {
		left = item.Stack{}
	}
	if taken := st.Count - max(left.Count, 0); taken > 0 {
		s.taken(e, p.Entity, taken)
		if left.Count > 0 {
			s.setStack(e, it, left)
		} else {
			s.setStack(e, it, item.Stack{})
			s.exitAs(e, entity.Killed, Taken)
		}
	}
}
