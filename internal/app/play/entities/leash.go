package entities

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// lead ties a being or a boat to somebody or to a fence.
type lead struct {
	e, holder *entity.Entity // holder is nil until the one from the saved form shows up, and while it is away
	away      *entity.Entity // a player who holds it from another level
	left      geom.BlockPos  // where its holder was last
	waits     int32          // ticks that it has been looked for
	spin      float64        // degrees that it turns the being in this tick
	taut      bool           // whether it pulls
	lost      bool           // whether it leaves no item when its being goes
	taken     bool           // whether a plugin takes it away with its being, of which nobody hears
	saved     any            // its saved form between two beings
}

// Knot is the logic of a knot on a fence. It goes with its last lead, but one that never had a lead stays.
type Knot struct {
	At   geom.BlockPos
	wait int32
	fall func(*tick.Tick)
}

// Untying says why a lead comes off, in the words of the plugin API.
type Untying string

const (
	HolderGone Untying = "HOLDER_GONE"
	ByHand     Untying = "PLAYER_UNLEASH"
	TooLong    Untying = "DISTANCE"
	ByShears   Untying = "SHEAR"
	ByRiding   Untying = "UNKNOWN" // the API has no word for it
	ByRocket   Untying = "FIREWORK"
	LedGone    Untying = "LEASHED_GONE" // nobody can keep the lead on then
)

const saysLedGone = 775 // protocol of the first version in which those who hear of it are told that the one on the lead is gone

const (
	savedLead   = "leash"
	leadBreaks  = 12.0 // blocks
	leadPulls   = 6.0
	leadForce   = 0.3  // for each block that it is longer than that
	leadFlat    = 0.8  // share of the force along the ground
	leadSteep   = 0.2  // up and down
	leadDrag    = 0.11 // share of its speed that whoever is pulled loses
	leadSpin    = 10   // degrees for each block that it is longer and each block from the middle of the body to its front
	leadLeft    = 2.0  // blocks to its holder that a being on a lead keeps
	leadHome    = 5.0  // blocks around the holder where it fights and strolls
	leadReach   = 16.0
	leadWaits   = 100 // ticks
	knotHeight  = 0.375
	knotWide    = 0.1875
	knotLow     = 0.125
	knotHigh    = 0.375
	leadLiftsAt = 0.5 // blocks above the being from which on its lead lifts it
)

// leashable are the classes that decide whether their beings go on a lead, the closest one wins.
var leashable = map[string]bool{
	"TamableAnimal": true, "Axolotl": true, "Dolphin": true, "Squid": true, "Zoglin": true, "Hoglin": true, "Mob": true, "AbstractBoat": true,
	"AmbientCreature": false, "AgeableWaterCreature": false, "WaterAnimal": false, "Panda": false, "Turtle": false, "AbstractVillager": false,
	"EnderDragon": false, "Ghast": false, "Monster": false, "Phantom": false, "Shulker": false, "Slime": false, "MagmaCube": false,
}

func (s *Entities) canLead(kind registry.ID) bool {
	for _, class := range s.Types.Info(kind).Classes {
		if may, known := leashable[class]; known {
			return may
		}
	}
	return false
}

func (r *room) leadOf(e *entity.Entity) *lead { return r.leads[e.ID] }

// mayBeTied reports whether an entity can hang on a lead, which for most beings a player cannot bring about.
func (s *Entities) mayBeTied(e *entity.Entity) bool {
	_, ok := e.Logic.(*Mob)
	return ok || s.canLead(e.Type)
}

// by returns who holds a lead, in whatever level, or nil.
func (t *lead) by() *entity.Entity { return cmp.Or(t.holder, t.away) }

// end is the block where whoever holds a lead is, or was last in this level.
func (t *lead) end() geom.BlockPos {
	if t.holder != nil {
		return blockAt(t.holder.Body.Pos)
	}
	return t.left
}

// HolderOf returns who holds the lead of an entity, or nil.
func (s *Entities) HolderOf(e *entity.Entity) *entity.Entity {
	if r := s.roomOf(e); r != nil {
		if t := r.leadOf(e); t != nil {
			return t.by()
		}
	}
	return nil
}

// remindLead looks for the lead in the saved form of an entity that enters a level.
func (s *Entities) remindLead(r *room, e *entity.Entity) {
	if _, ok := e.Extra.Get(savedLead); ok && s.mayBeTied(e) {
		r.addLead(&lead{e: e})
	}
}

func (r *room) addLead(t *lead) {
	if r.leads == nil {
		r.leads = map[entity.ID]*lead{}
	}
	r.leads[t.e.ID] = t
	r.tied = append(r.tied, t)
}

func (r *room) cutLead(e *entity.Entity) {
	delete(r.leads, e.ID)
	r.tied = slices.DeleteFunc(r.tied, func(t *lead) bool { return t.e == e })
}

// Lead ties an entity to a holder, for which it gets off what it rides. Nil unties it. It returns false when that cannot be.
func (s *Entities) Lead(e, holder *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || !s.in(r, e) || r.ents.ByID(e.ID) != e || !s.mayBeTied(e) {
		return false
	}
	if holder == nil {
		if r.leadOf(e) == nil {
			return false
		}
		s.untie(r, e, false)
		return true
	}
	if !s.in(r, holder) || r.ents.ByID(holder.ID) != holder || holder == e {
		return false
	}
	if e.Vehicle != 0 && (!s.Dismount(e) || !s.in(r, e) || !s.in(r, holder)) {
		return false
	}
	t := r.leadOf(e)
	if t == nil {
		t = &lead{e: e}
		r.addLead(t)
	}
	was := t.holder
	t.holder, t.away, t.left = holder, nil, blockAt(holder.Body.Pos)
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	if k, ok := holder.Logic.(*Knot); ok {
		e.Extra.Put(savedLead, []int32{k.At.X, k.At.Y, k.At.Z})
	} else {
		e.Extra.Put(savedLead, nbt.NewCompound().Put("UUID", uuidInts(holder.UUID)))
	}
	s.env.Audience.Watchers(e, &out.Leash{ID: int32(e.ID), Holder: int32(holder.ID)})
	if was != nil && was != holder {
		s.freeKnot(r, was) // last, because plugins hear of it and may untie or remove anybody
	}
	return true
}

// untie takes the lead off an entity, and drops it.
func (s *Entities) untie(r *room, e *entity.Entity, drops bool) {
	t := r.leadOf(e)
	if t == nil {
		return
	}
	r.cutLead(e)
	e.Extra.Delete(savedLead)
	if alive(e) {
		s.env.Audience.Watchers(e, &out.Leash{ID: int32(e.ID)})
	}
	if t.holder != nil {
		s.freeKnot(r, t.holder)
	}
	if st := s.one("minecraft:lead"); drops && st.Count > 0 {
		s.shed(e, r.Level, e.Body.Pos, s.hopping(), st)
	}
}

// leavesLead asks whether the lead of an entity that is gone leaves an item.
func (s *Entities) leavesLead(r *room, t *lead) {
	drops, why := LivingOf(t.e) == nil || s.rule(r.Level, "minecraft:entity_drops"), LedGone
	t.lost = !drops // also when somebody takes the entity away now
	if s.data.Version.Protocol < saysLedGone {
		if why = ByHand; LivingOf(t.e) == nil {
			return // nobody hears of boats
		}
	}
	s.env.Listener.Untying(t.e, nil, why, false, &drops)
	t.lost = !drops
}

// takeLead takes the lead off a being that becomes another one, which gets it from giveLead.
func (r *room) takeLead(e *entity.Entity) *lead {
	t := r.leadOf(e)
	if t != nil {
		r.cutLead(e)
		v, _ := e.Extra.Get(savedLead)
		e.Extra.Delete(savedLead)
		t.saved = v
	}
	return t
}

func (s *Entities) giveLead(r *room, t *lead, to *entity.Entity) {
	if t == nil {
		return
	}
	if !s.in(r, to) || r.leadOf(to) != nil { // it has gone, or somebody has tied it meanwhile
		if t.holder != nil {
			s.freeKnot(r, t.holder)
		}
		if st := s.one("minecraft:lead"); st.Count > 0 && s.rule(r.Level, "minecraft:entity_drops") {
			s.shed(to, r.Level, to.Body.Pos, s.hopping(), st)
		}
		return
	}
	t.e = to
	if to.Extra == nil {
		to.Extra = nbt.NewCompound()
	}
	to.Extra.Put(savedLead, t.saved)
	r.addLead(t)
}

// loosen is untie after asking whether somebody objects.
func (s *Entities) loosen(r *room, e *entity.Entity, p *Player, why Untying, off, drops bool) bool {
	if !s.env.Listener.Untying(e, p, why, off, &drops) || r.leadOf(e) == nil {
		return false
	}
	s.untie(r, e, drops)
	return true
}

// slips takes the lead off a being that gets on something.
func (s *Entities) slips(e *entity.Entity) {
	r := s.roomOf(e)
	if t := r.leadOf(e); t != nil && t.by() != nil {
		s.loosen(r, e, nil, ByRiding, false, true)
	}
}

// snapLead breaks the lead of an entity unless somebody objects. It drops even where entities drop nothing.
func (s *Entities) snapLead(r *room, e *entity.Entity, why Untying) {
	if s.loosen(r, e, nil, why, false, true) {
		s.sound(r.Level, e.Body.Pos, "minecraft:item.lead.break", sourceNeutral, 1, 1)
	}
}

// snip cuts every lead that is tied to an entity, at either end. p is nil for a dispenser.
func (s *Entities) snip(r *room, e *entity.Entity, p *Player, off bool) (some bool) {
	if r.leadOf(e) != nil {
		some = s.loosen(r, e, p, ByShears, off, true)
	}
	for _, o := range r.heldBy(e, e.Body.Pos) {
		some = s.loosen(r, o, p, ByShears, off, true) || some
	}
	if some {
		source, at := sourceNeutral, middle(blockAt(e.Body.Pos))
		if at.Y += 0.5; p != nil || isPlayer(e) {
			source = sourcePlayers
		}
		s.sound(r.Level, at, "minecraft:item.shears.snip", source, 1, 1)
		s.noise(e, noise.Shear)
	}
	return some
}

// freeKnot takes a knot away that nothing hangs on any more.
func (s *Entities) freeKnot(r *room, knot *entity.Entity) {
	if _, ok := knot.Logic.(*Knot); ok && alive(knot) && !slices.ContainsFunc(r.tied, func(t *lead) bool { return t.holder == knot }) {
		s.exit(knot, entity.Discarded)
	}
}

// tickLeads pulls everything on a lead along, and breaks those that are too long.
func (s *Entities) tickLeads(*tick.Tick) {
	for _, r := range s.rooms {
		if r == nil || len(r.tied) == 0 {
			continue
		}
		for _, t := range slices.Clone(r.tied) {
			if r.leads[t.e.ID] == t {
				s.tug(r, t)
			}
		}
	}
}

func (s *Entities) tug(r *room, t *lead) {
	e := t.e
	drops := s.rule(r.Level, "minecraft:entity_drops")
	if !alive(e) {
		if e.Removed == entity.Unloaded {
			r.cutLead(e) // it comes back with its chunk
		} else {
			s.untie(r, e, drops)
		}
		return
	}
	if l := LivingOf(e); l != nil && l.Dead() {
		if s.leavesLead(r, t); r.leads[e.ID] == t {
			s.untie(r, e, !t.lost)
		}
		return
	}
	if t.holder != nil && t.holder.Removed == entity.Unloaded && !isPlayer(t.holder) {
		t.holder, t.waits = nil, 0 // it comes back with its chunk
	}
	if t.by() == nil {
		if s.findHolder(r, t); r.leads[e.ID] != t {
			return
		}
		if t.holder == nil {
			if !r.surrounded(blockAt(e.Body.Pos)) {
				return
			}
			if t.waits++; t.waits > leadWaits {
				to, _ := e.Extra.Get(savedLead)
				_, fence := to.([]int32)
				s.untie(r, e, drops || !fence)
			}
			return
		}
	}
	if s.misses(r, t); t.away != nil {
		return
	}
	if !s.in(r, t.holder) || !holds(t.holder) {
		if s.env.Listener.Untying(e, nil, HolderGone, false, &drops); r.leads[e.ID] == t {
			s.untie(r, e, drops)
		}
		return
	}
	t.left = t.end()
	d := geom.Vec3{X: t.holder.Body.Pos.X - e.Body.Pos.X, Y: t.holder.Body.Pos.Y - e.Body.Pos.Y, Z: t.holder.Body.Pos.Z - e.Body.Pos.Z}
	far := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	free, most := leadOn(r, e)
	if leadTo(e, t.holder.Body.Pos, t.holder.Body.Size.Height) > most*most {
		s.snapLead(r, e, TooLong)
		return
	}
	if e.Vehicle != 0 {
		return
	}
	if m, ok := e.Logic.(*Mob); ok && m.kind == nil {
		if far > free {
			s.drag(r, e, d, far)
		}
		return
	}
	s.haul(t, free)
}

// leadOn returns how long the lead of an entity is before it pulls, and before it breaks.
func leadOn(r *room, e *entity.Entity) (free, most float64) {
	if free, most = min(leadPulls, r.set.Lead/2), r.set.Lead; happyOf(e) != nil {
		free, most = free+happyLead, most+happyLead
	}
	return free, most
}

// leadTo returns the square of how long the lead of an entity is, from its middle to that of something so high.
func leadTo(e *entity.Entity, to geom.Vec3, high float32) float64 {
	to.Y += float64(high-e.Body.Size.Height) / 2
	return between(to, e.Body.Pos)
}

// holds reports whether an entity is able to hold a lead.
func holds(e *entity.Entity) bool {
	if p, ok := e.Logic.(*Player); ok && p.Mode == Spectator {
		return false
	}
	l := LivingOf(e)
	return alive(e) && (l == nil || !l.Dead())
}

// misses notices that a player who holds a lead goes to another level or comes back. The lead stays, but it does nothing meanwhile.
func (s *Entities) misses(r *room, t *lead) {
	by := t.by()
	if !isPlayer(by) || !holds(by) {
		t.holder, t.away = by, nil
		return
	}
	switch here := s.in(r, by); {
	case !here:
		t.holder, t.away = nil, by
	case t.holder == nil:
		t.holder, t.away = by, nil
		s.env.Audience.Watchers(t.e, &out.Leash{ID: int32(t.e.ID), Holder: int32(by.ID)})
	}
}

// haul lets the spring that a lead is pull at the front of a being, which turns it.
func (s *Entities) haul(t *lead, free float64) {
	b, to := t.e.Body, t.holder.Body
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	x, z := -sin*float64(b.Size.Width)/2, cos*float64(b.Size.Width)/2
	d := geom.Vec3{X: to.Pos.X - b.Pos.X - x, Y: to.Pos.Y - b.Pos.Y + float64(to.Size.Height-b.Size.Height)/2, Z: to.Pos.Z - b.Pos.Z - z}
	far := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	if t.taut = far > free; t.taut {
		share := (far - free) / far
		pull := func(v, d, most float64) float64 { return v + d*share*leadForce*most - v*leadDrag }
		b.Vel = geom.Vec3{X: pull(b.Vel.X, d.X, leadFlat), Y: pull(b.Vel.Y, d.Y, leadSteep), Z: pull(b.Vel.Z, d.Z, leadFlat)}
		t.spin += (z*d.X - x*d.Z) * share * leadSpin
	}
	b.Rot.Yaw = turned(geom.Rot{Yaw: b.Rot.Yaw - float32(t.spin)}).Yaw
	if t.spin *= flatDrag; b.OnGround {
		t.spin *= float64(s.roomOf(t.e).space.Ground(b.Box()))
	}
	edit(t.e, func(now *entity.Body) { now.Vel, now.Rot.Yaw = b.Vel, b.Rot.Yaw })
	if l := LivingOf(t.e); l != nil && t.taut && d.Y >= leadLiftsAt {
		l.Fallen = 0
	}
}

// surrounded reports whether all chunks around a place are there, so that everybody shows up who is near.
func (r *room) surrounded(at geom.BlockPos) bool {
	mid := at.Chunk()
	for x := mid.X - 1; x <= mid.X+1; x++ {
		for z := mid.Z - 1; z <= mid.Z+1; z++ {
			if r.Blocks.Column(geom.ChunkPos{X: x, Z: z}) == nil {
				return false
			}
		}
	}
	return true
}

// drag moves a being along that has no will of its own, and does not fall or walk either.
func (s *Entities) drag(r *room, e *entity.Entity, d geom.Vec3, far float64) {
	share := min((far-leadPulls)/far, leadForce/far)
	b := e.Body
	if _, ok := r.space.MoveBy(&b, geom.Vec3{X: d.X * share, Y: max(d.Y*share, 0) - standWeight, Z: d.Z * share}, &entity.Traits{Step: 1, Living: true}); !ok {
		return
	}
	b.Vel, b.Rot.Yaw = geom.Vec3{}, yawTo(d)
	b.HeadYaw = b.Rot.Yaw
	edit(e, func(now *entity.Body) { *now = b })
	r.ents.Moved(e)
}

// heels makes a being walk with whoever holds its lead, unless that pulls it. Whatever else it wants to walk to takes it there for single ticks only, unless
// it panics.
func (t *thought) heels() {
	l := t.w.room.leads[t.e.ID]
	if l == nil || l.holder == nil || l.taut || t.m.kind.heels < 0 || t.e.Vehicle != 0 || t.yoke&walks != 0 || t.frightened() {
		return
	}
	m, at, to := &t.m.mind, t.b.Pos, l.holder.Body.Pos
	if far := math.Sqrt(between(to, at)); far <= leadLeft {
		to = at
	} else {
		share := 1 - leadLeft/far
		to = geom.Vec3{X: at.X + (to.X-at.X)*share, Y: at.Y + (to.Y-at.Y)*share, Z: at.Z + (to.Z-at.Z)*share}
	}
	here, goal := blockAt(at), blockAt(to)
	switch {
	case path.Apart(here, goal) <= 1:
		if t.walking() {
			t.halt()
			m.retry = 0
		}
	case !m.heels || blockAt(m.goal) != goal || !t.walking() && m.from != here:
		if !t.mayLook() {
			return
		}
		t.after, t.looked = l.holder.ID, false
		t.walk(to, cmp.Or(t.m.kind.heels, 1), 1)
		m.heels, t.after, t.looked = t.looked, 0, false
	}
}

// frightened reports whether a being runs away because something hurts it.
func (t *thought) frightened() bool {
	for i := range t.m.kind.goals {
		if t.m.mind.goals>>i&1 != 0 && strings.HasSuffix(t.m.kind.goals[i].name, "panic") {
			return true
		}
	}
	return false
}

// heldFrom reports whether a being is on a lead that ends too far away from a place for it to fight there, or to want to go there.
func (t *thought) heldFrom(p geom.BlockPos) bool {
	l, home := t.w.room.leads[t.e.ID], leadHome
	if happyOf(t.e) != nil {
		home += happyLead
	}
	return l != nil && l.by() != nil && between(middle(l.end()), middle(p)) >= home*home
}

// nearHolder keeps a being on a lead from fighting far away from whoever holds it.
func nearHolder(when func(*thought) bool) func(*thought) bool {
	return func(t *thought) bool { return !t.heldFrom(blockAt(t.prey().Body.Pos)) && (when == nil || when(t)) }
}

// findHolder looks for the one that the saved form names. A fence that is too far away, such as one in another level, breaks the lead.
func (s *Entities) findHolder(r *room, t *lead) {
	v, _ := t.e.Extra.Get(savedLead)
	if at, ok := v.([]int32); ok && len(at) == 3 {
		p := geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		if _, most := leadOn(r, t.e); leadTo(t.e, plus(middle(p), geom.Vec3{Y: knotHeight}), knotLow+knotHigh) > most*most {
			s.snapLead(r, t.e, TooLong)
			return
		}
		if _, loaded := r.Blocks.Get(p); loaded {
			if knot := s.knotAt(r, p); knot != nil {
				s.Lead(t.e, knot)
			}
		}
		return
	}
	c, _ := v.(*nbt.Compound)
	id, _ := c.Get("UUID")
	if u, ok := entity.ReadUUID(id); ok {
		if o := r.ents.ByUUID(u); o != nil {
			s.Lead(t.e, o)
		}
	}
}

// --- knots --------------------------------------------------------------------------------------------------------------

func (s *Entities) isFence(r *room, p geom.BlockPos) bool {
	state, ok := r.Blocks.Get(p)
	return ok && s.data.Tagged(blocks, "minecraft:fences", s.data.States[state].Block)
}

// knotAt returns the knot on a fence, a new one when there is none yet. It is nil where no fence is.
func (s *Entities) knotAt(r *room, p geom.BlockPos) *entity.Entity {
	kind := s.Types.ID("minecraft:leash_knot")
	if kind == registry.None || !s.isFence(r, p) {
		return nil
	}
	if e := s.oldKnot(r, p); e != nil {
		return e
	}
	e := s.newKnot(kind, p)
	s.enter(e, r.Level)
	return e
}

func (s *Entities) oldKnot(r *room, p geom.BlockPos) (e *entity.Entity) {
	low := middle(p)
	r.ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 0.01, Y: 1, Z: 0.01})}, func(o *entity.Entity) bool {
		if k, ok := o.Logic.(*Knot); ok && k.At == p {
			e = o
		}
		return e == nil
	})
	return e
}

func (s *Entities) newKnot(kind registry.ID, p geom.BlockPos) *entity.Entity {
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	s.fasten(e, p)
	return e
}

// fasten gives a knot its logic and its place. It is never saved: the leads know where it is.
func (s *Entities) fasten(e *entity.Entity, p geom.BlockPos) {
	e.Logic = &Knot{At: p, wait: looksEvery + 1}
	at := middle(p)
	at.Y += knotHeight
	hold := &entity.Hold{Block: p, Space: geom.AABB{Min: geom.Vec3{X: -knotWide, Y: -knotLow, Z: -knotWide}, Max: geom.Vec3{X: knotWide, Y: knotHigh, Z: knotWide}}}
	edit(e, func(b *entity.Body) { b.Pos, b.Vel, b.Hold = at, geom.Vec3{}, hold })
	SetFleeting(e, true)
}

func (k *Knot) bind(s *Entities, l *tick.Level, id entity.ID) {
	k.fall = func(*tick.Tick) {
		e := l.Ents.ByID(id)
		if alive(e) && !s.isFence(s.rooms[l.Index], k.At) && s.env.Listener.Unhanging(e, nil, ByLoss) && alive(e) {
			s.exitAs(e, entity.Discarded, Dropped)
		}
	}
}

func (k *Knot) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if k.wait--; k.wait > 0 {
		return dst
	}
	if k.wait = looksEvery; !w.s.isFence(w.room, k.At) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: k.fall})
	}
	return dst
}

func (k *Knot) settle(*Entities, *entity.Entity) {}

func (s *Entities) hurtKnot(e *entity.Entity, src Source) bool {
	l := s.Level(e)
	if p, _ := s.playerOf(src.By); s.spares(l, src.By) || p != nil && p.Mode == Spectator {
		return false
	}
	if !s.env.Listener.Unhanging(e, src.By, s.wrecker(src)) || !alive(e) {
		return false
	}
	s.play(e, "minecraft:item.lead.untied", 1, 1, true)
	s.exit(e, entity.Killed)
	return true
}

// --- what players do ----------------------------------------------------------------------------------------------------

// heldBy returns everything near a place whose lead somebody holds.
func (r *room) heldBy(holder *entity.Entity, at geom.Vec3) (list []*entity.Entity) {
	for _, t := range r.tied {
		p := t.e.Body.Pos
		if t.holder == holder && alive(t.e) && max(math.Abs(p.X-at.X), math.Abs(p.Y-at.Y), math.Abs(p.Z-at.Z)) <= leadReach {
			list = append(list, t.e)
		}
	}
	return list
}

// useLead is a click on something that may be or go on a lead. done is false when leads have nothing to do with it.
func (s *Entities) useLead(p *Player, e *entity.Entity, t Touch) (done bool) {
	if !s.canLead(e.Type) {
		return false
	}
	r, slot := s.roomOf(e), p.slot(t.Off)
	st, tied := p.Inventory.Get(slot), r.leadOf(e)
	if t.Sneaks && len(r.tied) > 0 {
		if s.tieAll(r, p, e, t.Off) || !alive(e) {
			return true
		}
	}
	switch {
	case s.isItem(st, "minecraft:shears") && (tied != nil || len(r.heldBy(e, e.Body.Pos)) > 0):
		if s.snip(r, e, p, t.Off) {
			s.blunt(p, slot, st, 1)
		}
		return true
	case tied != nil && tied.holder == p.Entity:
		if s.loosen(r, e, p, ByHand, t.Off, !p.Abilities.Instabuild) {
			s.play(e, "minecraft:item.lead.untied", 1, 1, true)
		}
		return true
	case s.isItem(st, "minecraft:lead"):
		if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.balks != nil && m.kind.balks(s, e, m) || tied != nil && (tied.holder == nil || isPlayer(tied.holder)) {
			return false
		}
		if !s.env.Listener.Tying(e, p.Entity, p, t.Off) || !s.Dismount(e) {
			s.env.Audience.Watchers(e, &out.Leash{ID: int32(e.ID), Holder: holderID(r.leadOf(e))}) // its client believes that it worked
			return true
		}
		if !s.in(r, e) || !s.in(r, p.Entity) || p.Dead() || p.Inventory.Get(slot) != st || r.leadOf(e) != tied {
			return true
		}
		if tied != nil {
			if s.untie(r, e, true); p.Inventory.Get(slot) != st || r.leadOf(e) != nil {
				return true
			}
		}
		if s.in(r, e) && s.in(r, p.Entity) && (&price{p, slot, st}).paid() && s.Lead(e, p.Entity) {
			s.play(e, "minecraft:item.lead.tied", 1, 1, true)
			s.waves(p, slot)
		}
		return true
	}
	return false
}

func holderID(t *lead) int32 {
	if t == nil || t.holder == nil {
		return 0
	}
	return int32(t.holder.ID)
}

// monsterRides is a balks hook.
func monsterRides(s *Entities, e *entity.Entity, _ *Mob) bool {
	if len(e.Riders) == 0 {
		return false
	}
	by := s.roomOf(e).ents.ByID(e.Riders[0])
	return by != nil && s.Types.Info(by.Type).Is("Monster")
}

// tieAll ties everything that a player leads to another holder. Ghastlings hold nothing.
func (s *Entities) tieAll(r *room, p *Player, to *entity.Entity, off bool) (some bool) {
	if m := happyOf(to); m != nil && m.Baby() {
		return false
	}
	for _, e := range r.heldBy(p.Entity, to.Body.Pos) {
		if !alive(to) {
			break
		}
		if !alive(e) || e == to || s.HolderOf(to) == e || !s.env.Listener.Tying(e, to, p, off) || !s.in(r, e) || !s.in(r, to) || s.HolderOf(e) != p.Entity {
			continue
		}
		some = s.Lead(e, to) || some
	}
	if some {
		s.play(to, "minecraft:item.lead.tied", 1, 1, true)
	}
	return some
}

// Tie lets a player tie everything it leads to a fence. It returns false when there is nothing.
func (s *Entities) Tie(p *Player, at geom.BlockPos, off bool) bool {
	r := s.roomOf(p.Entity)
	if r == nil || len(r.tied) == 0 || !s.isFence(r, at) || len(r.heldBy(p.Entity, middle(at))) == 0 {
		return false
	}
	kind := s.Types.ID("minecraft:leash_knot")
	knot := s.oldKnot(r, at)
	if fresh := knot == nil; fresh && kind != registry.None {
		knot = s.newKnot(kind, at)
		knot.Dim = r.Dim.Key
		if !s.env.Listener.Placing(p, knot, at, noSide, off, item.Stack{}) || !alive(knot) || !s.welcome(knot, r.Level, ByDefault) || !s.in(r, p.Entity) || !s.isFence(r, at) {
			return false
		}
		s.enter(knot, r.Level)
	}
	if knot == nil {
		return false
	}
	some := s.tieAll(r, p, knot, off)
	s.freeKnot(r, knot)
	return some
}

const noSide geom.Face = 255

// useKnot ties what a player leads to a knot, or takes over what hangs on it.
func (s *Entities) useKnot(p *Player, knot *entity.Entity, t Touch) bool {
	r := s.roomOf(knot)
	if st := p.Inventory.Get(p.slot(t.Off)); s.isItem(st, "minecraft:shears") {
		cut := s.snip(r, knot, p, t.Off)
		if cut {
			s.blunt(p, p.slot(t.Off), st, 1)
		}
		return cut
	}
	if s.tieAll(r, p, knot, t.Off) {
		return true
	}
	if t.Sneaks {
		return false
	}
	some := false
	for _, e := range r.heldBy(knot, knot.Body.Pos) {
		if s.env.Listener.Tying(e, p.Entity, p, t.Off) && s.in(r, e) && s.in(r, p.Entity) && s.HolderOf(e) == knot {
			some = s.Lead(e, p.Entity) || some
		}
	}
	if some {
		s.sound(r.Level, knot.Body.Pos, "minecraft:item.lead.untied", sourceNeutral, 1, 1)
	}
	return some
}
