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
	besideOwner   = 2    // blocks
)

// Aims of pets, in the words of the plugin API.
const (
	ForOwner  Aim = "TARGET_ATTACKED_OWNER"
	WithOwner Aim = "OWNER_ATTACKED_TARGET"
)

func (x *Tame) owned() bool { return x.Owner != entity.UUID{} }

func (x *Tame) load(c *nbt.Compound) {
	v, _ := c.Get("Owner")
	x.Owner, _ = uuidOf(v)
	x.Sits, _ = c.Bool("Sitting")
	x.tamed, _ = c.Bool(savedTamed)
}

func (x *Tame) save(c *nbt.Compound) {
	if x.owned() {
		c.Put("Owner", uuidInts(x.Owner))
	}
	note(c, "Sitting", switched(x.Sits), !x.Sits)
}

func (x *Tame) show(s *Entities, e *entity.Entity) {
	x.shown = 0
	if x.Sits {
		x.shown |= sitting
	}
	if x.tamed {
		x.shown |= belonging
	}
	var by any
	if x.owned() {
		id := x.Owner
		x.shown, by = x.shown|belonging, &id
	}
	s.mark(e, "TamableAnimal", "DATA_FLAGS_ID", x.shown)
	e.Replace(s.Types.Of(e.Type, "TamableAnimal", "DATA_OWNERUUID_ID"), by)
}

// adopts takes over what somebody else has set in the flags of a pet since they were shown.
func (x *Tame) adopts(t *thought) {
	if now, ok := t.e.Meta[t.w.s.petFlags(t.e)].(int8); ok && now != x.shown {
		t.plan(deed{do: obeysFlags})
	}
}

func (s *Entities) petFlags(e *entity.Entity) entity.Slot {
	return s.Types.Of(e.Type, "TamableAnimal", "DATA_FLAGS_ID")
}

func obeysFlags(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(pet).pet()
	x.shown, _ = e.Meta[s.petFlags(e)].(int8)
	x.Sits = x.shown&sitting != 0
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

// sits keeps a pet where it was told to stay.
func sits(rank int8) goal {
	told := func(t *thought) bool {
		x := t.m.Nature.(pet).pet()
		return x.owned() && x.Sits && t.b.OnGround && t.m.fluids.Water <= 0
	}
	return goal{name: "sit_when_ordered_to", rank: rank, uses: walks | jumps, begin: told, stay: told, run: halts}
}

// follows takes a pet to its owner when it is far away, and to far from there it teleports.
func follows(rank int8, pace, near, far float64) goal {
	wants := func(t *thought) *entity.Entity {
		o := t.master()
		if o == nil || t.m.Nature.(pet).pet().Sits || t.e.Vehicle != 0 {
			return nil
		}
		if p, ok := o.Logic.(*Player); ok && p.Mode == Spectator {
			return nil
		}
		return o
	}
	return goal{name: "follow_owner", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		o := wants(t)
		t.m.mind.retry = 0
		return o != nil && between(o.Body.Pos, t.b.Pos) > far*far
	}, stay: func(t *thought) bool {
		o := wants(t)
		return o != nil && between(o.Body.Pos, t.b.Pos) > near*near
	}, run: func(t *thought) {
		o := t.master()
		t.lookAtEntity(o, headTurn)
		if between(o.Body.Pos, t.b.Pos) < teleportsFrom*teleportsFrom {
			t.chase(o, pace, 1)
			return
		}
		if t.m.mind.retry--; t.m.mind.retry > 0 || !o.Body.OnGround {
			return
		}
		t.m.mind.retry = 5
		if at, ok := t.beside(o); ok {
			t.plan(deed{do: joins, other: o.ID, at: at})
		}
	}, end: halts}
}

// beside picks a place at the edge of the square around somebody.
func (t *thought) beside(o *entity.Entity) (geom.Vec3, bool) {
	d, here := &t.m.mind.dice, blockAt(o.Body.Pos)
	for range placeTries {
		dx, dz := d.spread(besideOwner), d.spread(besideOwner)
		if max(dx, -dx) < besideOwner && max(dz, -dz) < besideOwner {
			continue
		}
		p := geom.BlockPos{X: here.X + dx, Y: here.Y + d.spread(1), Z: here.Z + dz}
		if t.w.paths.Kind(p) == path.Walkable && t.w.space.Free(t.b.Size.At(middle(p)), entity.Stance{}) {
			return middle(p), true
		}
	}
	return geom.Vec3{}, false
}

func joins(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.Teleport(e, Place{Level: s.Level(e), Pos: d.at, Rot: e.Body.Rot}, "ENTITY")
	}
}

// guards makes a pet hunt whoever hurts its owner, and whom its owner hurts.
func guards(rank int8) goal {
	return goal{name: "owner_hurt_by", rank: rank, uses: aims, begin: func(t *thought) bool {
		o := t.master()
		if o == nil || t.m.Nature.(pet).pet().Sits {
			return false
		}
		l, x := LivingOf(o), t.m.Nature.(pet).pet()
		by, at, why := l.attacker, l.blamedAt, ForOwner
		if l.struckAt > at {
			by, at, why = l.struck, l.struckAt, WithOwner
		}
		if by == 0 || at == x.heard || o.Age-at > blameTicks {
			return false
		}
		x.heard = at
		victim := t.fair(t.w.room.ents.ByID(by))
		if victim == nil {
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

// tame uses up one item. One of so many makes the being belong to the player.
func (s *Entities) tame(c *click, odds int32) bool {
	if !s.takeOne(c) {
		return false
	}
	if s.rand.Int32N(odds) != 0 || !s.befriend(c.e, c.m, c.p) {
		s.emit(c.e, "TAMING_FAILED")
		return false
	}
	return true
}

// befriend makes a pet belong to a player unless somebody objects. All ways to tame one end here.
func (s *Entities) befriend(e *entity.Entity, m *Mob, p *Player) bool {
	r, x := s.roomOf(e), m.Nature.(pet).pet()
	if s.env.Taming != nil && !s.env.Taming(e, p) || !s.still(r, e, m) {
		return false
	}
	x.Owner, m.Stays, m.mind.target = p.UUID, true, 0
	m.Nature.show(s, e)
	s.emit(e, "TAMING_SUCCEEDED")
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:tame_animal", Entity: e})
	return true
}

// credit remembers whom somebody has hurt, and lets the kills of a pet count for its owner.
func (s *Entities) credit(e *entity.Entity, l *Living, by *entity.Entity) {
	h := LivingOf(by)
	if h == nil || by == e {
		return
	}
	h.struck, h.struckAt = e.ID, by.Age
	if m, ok := by.Logic.(*Mob); ok {
		if x, ok := m.Nature.(pet); ok && x.pet().owned() && l.attacker == by.ID {
			l.byPlayer = true
		}
	}
}

// getsUp makes a pet that has been hurt get up. It is a wounded hook.
func getsUp(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	if x := m.Nature.(pet).pet(); x.Sits && !m.Dead() {
		x.Sits = false
		m.Nature.show(s, e)
	}
}
