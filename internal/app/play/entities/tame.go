package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Tame is what belongs to somebody. Natures of pets embed it.
type Tame struct {
	Owner entity.UUID // zero for nobody
	Sits  bool        // is told to

	tamed bool      // although nobody owns it, which only plugins can do
	alone bool      // its owner is not in the level, so that it sits without being told
	end   *Source   // what has killed it
	owner entity.ID // of the last look
	heard int32     // age of its owner at the last hit it has reacted to
	shown int8      // bits that were set last
}

type pet interface{ pet() *Tame }

func (x *Tame) pet() *Tame { return x }

const (
	sitting   = 1
	belonging = 4

	teleportsFrom = 12.0 // blocks to the owner
	besideOwner   = 3    // blocks, at most
	clearOfOwner  = 2    // at least, to one side
)

// Aims of pets, in the words of the plugin API.
const (
	ForOwner  Aim = "TARGET_ATTACKED_OWNER"
	WithOwner Aim = "OWNER_ATTACKED_TARGET"
)

func (x *Tame) owned() bool { return x.Owner != entity.UUID{} }

func (x *Tame) load(c *nbt.Compound) {
	v, _ := c.Get("Owner")
	x.Owner, _ = entity.ReadUUID(v)
	x.Sits, _ = c.Bool("Sitting")
	x.tamed, _ = c.Bool(savedTamed)
}

func (x *Tame) save(c *nbt.Compound) {
	if x.owned() {
		c.Put("Owner", uuidInts(x.Owner))
	}
	c.Put("Sitting", switched(x.Sits))
}

func (x *Tame) rereads(_ *Entities, fresh nature) { x.takes(fresh.(pet).pet()) }

func (x *Tame) show(s *Entities, e *entity.Entity) {
	x.shown = 0
	if x.Sits || x.alone {
		x.shown |= sitting
	}
	if x.tamed {
		x.shown |= belonging
	}
	if x.owned() {
		x.shown |= belonging
	}
	s.mark(e, "TamableAnimal", "DATA_FLAGS_ID", x.shown)
	s.names(e, "TamableAnimal", "DATA_OWNERUUID_ID", x.Owner)
}

// names shows whom a being knows, nobody for the zero UUID.
func (s *Entities) names(e *entity.Entity, class, field string, id entity.UUID) {
	slot := s.Types.Of(e.Type, class, field)
	if id == (entity.UUID{}) {
		e.Set(slot, nil)
	} else if int(slot) < len(e.Meta) {
		if was, ok := e.Meta[slot].(*entity.UUID); !ok || *was != id {
			e.Replace(slot, &id)
		}
	}
}

// looks makes a pet look as if it sits, or not, whatever it was told.
func (x *Tame) looks(s *Entities, e *entity.Entity, sits bool) {
	if sits != (x.shown&sitting != 0) {
		x.shown ^= sitting
		s.mark(e, "TamableAnimal", "DATA_FLAGS_ID", x.shown)
	}
}

// adopts takes over what somebody else has set in the flags of a pet since they were shown.
func (x *Tame) adopts(t *thought) {
	if now, ok := t.e.Meta[t.w.s.petFlags(t.e)].(int8); ok && now != x.shown {
		t.plan(deed{do: obeysFlags})
	}
}

func (s *Entities) petFlags(e *entity.Entity) entity.Slot { return s.tames[e.Type] }

func obeysFlags(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(pet).pet()
	now, _ := e.Meta[s.petFlags(e)].(int8)
	if (now^x.shown)&sitting != 0 {
		x.Sits = now&sitting != 0
	}
	x.shown = now
}

// minds notices whether the owner of a pet is in the level.
func (x *Tame) minds(t *thought) {
	if x.alone != (x.owned() && t.master() == nil) {
		t.plan(deed{do: waitsForOwner})
	}
}

func waitsForOwner(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(pet).pet()
	x.alone = !x.alone
	if _, ok := m.Nature.(*Parrot); ok {
		parrotWaits(s, e, m)
		return
	}
	m.Nature.show(s, e)
}

// master returns the owner of a being when it is in the same level, or nil.
func (t *thought) master() *entity.Entity {
	x, ok := t.m.Nature.(pet)
	if !ok || !x.pet().owned() {
		return nil
	}
	p := x.pet()
	if o := t.w.room.owner(&p.owner, p.Owner); LivingOf(o) != nil {
		return o
	}
	return nil
}

// sits keeps a pet where it was told to stay, or where it has lost its owner.
func sits(rank int8) goal {
	told := func(t *thought) bool {
		x := t.m.Nature.(pet).pet()
		return x.owned() && (x.Sits || x.alone) && t.b.OnGround && t.m.fluids.Water <= 0
	}
	return goal{name: "sit_when_ordered_to", rank: rank, uses: walks | jumps, begin: told, stay: told, run: halts}
}

// leader returns whom a pet follows, or nil.
func (t *thought) leader() *entity.Entity {
	o := t.master()
	if o == nil || t.m.Nature.(pet).pet().Sits || t.e.Vehicle != 0 {
		return nil
	}
	if p, ok := o.Logic.(*Player); ok && p.Mode == Spectator {
		return nil
	}
	return o
}

// follows takes a pet to its owner when it is far away, and too far from there it teleports.
func follows(rank int8, pace, near, far float64) goal {
	return goal{name: "follow_owner", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		o := t.leader()
		if o == nil || between(o.Body.Pos, t.b.Pos) <= far*far {
			return false
		}
		t.m.mind.retry = 0
		return true
	}, stay: func(t *thought) bool {
		o := t.leader()
		return o != nil && t.walking() && between(o.Body.Pos, t.b.Pos) > near*near
	}, run: func(t *thought) {
		o := t.master()
		t.lookAtEntity(o, headTurn)
		if between(o.Body.Pos, t.b.Pos) >= teleportsFrom*teleportsFrom {
			t.rejoins(o)
		} else if t.b.OnGround || t.m.fluids.Water > 0 {
			t.chase(o, pace, 1)
		}
	}, end: halts}
}

// rejoins teleports a pet to somebody if there is a place for it.
func (t *thought) rejoins(o *entity.Entity) {
	if at, ok := t.beside(o); ok {
		t.plan(deed{do: joins, other: o.ID, at: at})
	}
}

// beside picks a place around somebody, but not next to them.
func (t *thought) beside(o *entity.Entity) (geom.Vec3, bool) {
	d, here := &t.m.mind.dice, blockAt(o.Body.Pos)
	for range placeTries {
		dx, dz := d.spread(besideOwner), d.spread(besideOwner)
		if max(dx, -dx, dz, -dz) < clearOfOwner {
			continue
		}
		p := geom.BlockPos{X: here.X + dx, Y: here.Y + d.spread(1), Z: here.Z + dz}
		if t.w.paths.Kind(p) == path.Walkable && t.landsOn(p) && t.w.space.Free(t.b.Size.At(middle(p)), entity.Stance{}) {
			return middle(p), true
		}
	}
	return geom.Vec3{}, false
}

// landsOn reports whether a pet would teleport onto a block that it could walk on.
func (t *thought) landsOn(p geom.BlockPos) bool {
	d := t.w.s.data
	here, _ := t.w.room.Blocks.Get(p)
	below, _ := t.w.room.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
	switch d.BlockOf(below).Class {
	case "PointedDripstoneBlock", "SulfurSpikeBlock", "IcicleBlock":
		return false
	}
	id := d.States[below].Block
	return d.BlockOf(here).Class != "WitherRoseBlock" && !d.Tagged(blocks, "minecraft:trapdoors", id) && (t.free() || !d.Tagged(blocks, "minecraft:leaves", id))
}

func joins(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.Teleport(e, Place{Level: s.Level(e), Pos: d.at, Rot: e.Body.Rot}, "ENTITY")
	}
}

// guards makes a pet hunt whoever hurts its owner, and assists whom its owner hurts. What came last counts.
func guards(rank int8) goal {
	return sides("owner_hurt_by", rank, func(t *thought, l *Living) (entity.ID, int32, Aim) {
		if l.struckAt > l.blamedAt && t.may("owner_hurt") {
			return 0, 0, ForOwner
		}
		return l.attacker, l.blamedAt, ForOwner
	})
}

func assists(rank int8) goal {
	return sides("owner_hurt", rank, func(t *thought, l *Living) (entity.ID, int32, Aim) {
		if l.struckAt <= l.blamedAt && t.may("owner_hurt_by") {
			return 0, 0, WithOwner
		}
		return l.struck, l.struckAt, WithOwner
	})
}

func sides(name string, rank int8, foe func(*thought, *Living) (by entity.ID, at int32, why Aim)) goal {
	return goal{name: name, rank: rank, uses: aims, begin: func(t *thought) bool {
		o := t.master()
		if o == nil || t.m.Nature.(pet).pet().Sits {
			return false
		}
		x := t.m.Nature.(pet).pet()
		by, at, why := foe(t, LivingOf(o))
		if by == 0 || at == x.heard || o.Age-at > blameTicks {
			return false
		}
		x.heard = at
		victim := t.fair(t.w.room.ents.ByID(by))
		if victim == nil || t.w.s.sided(t.w.room, t.e, t.m, victim) {
			return false
		}
		t.aim(victim, why)
		return true
	}, stay: keeps, end: gives}
}

// sparesOwn keeps a pet from hunting its owner and the other pets of its owner.
func sparesOwn(t *thought, o *entity.Entity) bool {
	x := t.m.Nature.(pet).pet()
	if !x.owned() {
		return false
	}
	if o.UUID == x.Owner {
		return true
	}
	m, ok := o.Logic.(*Mob)
	if !ok {
		return false
	}
	y, ok := m.Nature.(pet)
	return ok && y.pet().Owner == x.Owner
}

// sided reports whether somebody is on the team of a pet or on that of its owner.
func (s *Entities) sided(r *room, e *entity.Entity, m *Mob, o *entity.Entity) bool {
	side := s.team(o)
	if side == "" || side == s.team(e) {
		return side != ""
	}
	x := m.Nature.(pet).pet()
	if !x.owned() {
		return false
	}
	by := r.owner(&x.owner, x.Owner)
	return by != nil && side == s.team(by)
}

// tame uses up one item. One of so many makes the being belong to the player.
func (s *Entities) tame(c *click, odds int32) bool {
	if !s.takeOne(c) {
		return false
	}
	if s.rand.Int32N(odds) != 0 || !s.befriend(c.e, c.m, c.p) {
		s.emit(c.e, "TAMING_FAILED")
		return false
	}
	c.m = c.e.Logic.(*Mob) // which may have been rewritten
	return true
}

// befriend makes a pet belong to a player unless somebody objects. All ways to tame one end here.
func (s *Entities) befriend(e *entity.Entity, m *Mob, p *Player) bool {
	r := s.roomOf(e)
	if s.env.Taming != nil && !s.env.Taming(e, p) || !s.in(r, e) {
		return false
	}
	if m = e.Logic.(*Mob); m.Dead() { // which may have been rewritten
		return false
	}
	x := m.Nature.(pet).pet()
	x.Owner, m.Stays, m.mind.target = p.UUID, true, 0
	m.Nature.show(s, e)
	s.emit(e, "TAMING_SUCCEEDED")
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:tame_animal", Entity: e})
	return true
}

// credit remembers whom somebody has hurt, and lets the kills of a wolf count for its owner.
func (s *Entities) credit(e *entity.Entity, l *Living, by *entity.Entity) {
	h := LivingOf(by)
	if h == nil {
		return
	}
	if by != e {
		h.struck, h.struckAt = e.ID, by.Age
	}
	if who, ok := Backer(by); ok {
		l.slayer, l.slainAt = who, e.Age
		l.byPlayer = l.byPlayer || l.attacker == by.ID
	}
}

// Backer returns the player who gets the kills of a being: itself, or the owner of a tamed wolf. Other pets kill for themselves.
func Backer(e *entity.Entity) (who entity.UUID, ok bool) {
	if e == nil {
		return who, false
	}
	switch x := e.Logic.(type) {
	case *Player:
		return e.UUID, true
	case *Mob:
		if w, ok := x.Nature.(*Wolf); ok && w.pet().owned() {
			return w.pet().Owner, true
		}
	}
	return who, false
}

// getsUp makes a pet that has been hurt get up. It is a wounded hook.
func getsUp(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	if x := m.Nature.(pet).pet(); x.Sits && !m.Dead() {
		x.Sits = false
		m.Nature.show(s, e)
	}
}
