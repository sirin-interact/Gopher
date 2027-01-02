package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	evokerScope   = 16.0
	evokerVexes   = 3
	evokerCrowd   = 8 // vexes around that are enough
	evokerShuns   = 8 // blocks to a player from which on it runs away
	evokerFlock   = 4 // blocks above its head and below in which it finds sheep
	evokerRow     = 16
	evokerRowStep = 1.25
	evokerRing    = 3.0             // blocks to a target from which on the fangs come in a row
	evokerTwist   = 2 * math.Pi / 5 // of the wide ring against the narrow one
)

// evokerSpell is one kind of magic of evokers and illusioners. The times are in ticks, the pause counts from the start.
type evokerSpell struct {
	name               string
	code               int8 // as clients know it
	warms, lasts, rest int32
	sound              key.Key
	calm               bool                                                             // needs no target
	seeks              func(t *thought, x *Caster) entity.ID                            // whom it is about, 0 to wait
	allows             func(s *Entities, e *entity.Entity) bool                         // what only the tick goroutine can tell; may be nil
	works              func(s *Entities, e *entity.Entity, x *Caster, o *entity.Entity) // o is alive
}

const evokerCodes = 6

// Caster is what evokers and illusioners have.
type Caster struct {
	Raider
	Ticks int32 // that its arms stay up

	spell   *evokerSpell // nil for none
	warm    int32        // ticks until it works
	about   entity.ID    // whom it is about
	from    [evokerCodes]int32
	blinded entity.ID // whom an illusioner has blinded last
	wool    entity.ID // the sheep that an evoker dyes, or dyes next
}

func (t *thought) caster() *Caster { return t.m.Nature.(*Caster) }

func (x *Caster) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Raider.load(s, e, c)
	x.Ticks = number(c, "SpellTicks", 0)
}

func (x *Caster) save(s *Entities, c *nbt.Compound) {
	x.Raider.save(s, c)
	c.Put("SpellTicks", x.Ticks)
}

func (x *Caster) rereads(s *Entities, fresh nature) {
	x.Raider.rereads(s, fresh)
	x.Ticks = fresh.(*Caster).Ticks
}

func (x *Caster) show(s *Entities, e *entity.Entity) {
	x.Raider.show(s, e)
	code := int8(0)
	if x.spell != nil {
		code = x.spell.code
	}
	s.mark(e, "SpellcasterIllager", "DATA_SPELL_CASTING_ID", code)
}

var (
	evokerSummons = evokerSpell{name: "evoker_summon_spell", code: 1, warms: 18, lasts: 100, rest: 340, sound: "minecraft:entity.evoker.prepare_summon", seeks: evokerWantsVexes, works: evokerCallsVexes}
	evokerFangs   = evokerSpell{name: "evoker_attack_spell", code: 2, warms: 18, lasts: 40, rest: 100, sound: "minecraft:entity.evoker.prepare_attack", seeks: evokerPrey, works: evokerPlantsFangs}
	evokerDyes    = evokerSpell{name: "evoker_wololo_spell", code: 3, warms: 38, lasts: 60, rest: 140, calm: true, sound: "minecraft:entity.evoker.prepare_wololo", seeks: evokerSheep, allows: evokerMayDye, works: evokerDyesRed}

	evokerSpells = [evokerCodes]*evokerSpell{1: &evokerSummons, 2: &evokerFangs, 3: &evokerDyes, 4: &illusionerMirrors, 5: &illusionerBlinds}
)

func evokerSpecies(x *illagerKit) *species {
	k := illagerSpecies("evoker", 3, evokerHunts(), []goal{
		staysAfloat(0), evokerCasts(1), x.fetchesBanner(1, bannerWalk), shuns(2, "Creaking", 8, 0.6, 1), shunsPlayers(2, evokerShuns, 0.6, 1, nil), evokerBegins(4, &evokerSummons), evokerBegins(5, &evokerFangs), evokerBegins(6, &evokerDyes),
	})
	k.act, k.worth = x.takesBanners(evokerActs), 10
	k.nature = func() nature { return &Caster{} }
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
		raiderBorn(s, e, b, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}

// evokerHunts is raiderHunts for evokers and illusioners, who never forget a villager or a golem behind a wall.
func evokerHunts() []goal {
	hunts := raiderHunts(2)
	hunts[0].stay, hunts[1].stay, hunts[2], hunts[3] = keepsLong, keepsLong, remembers(hunts[2]), remembers(hunts[3])
	return hunts
}

// --- casting ------------------------------------------------------------------------------------------------------------

// evokerBegins starts a spell now and then. It needs no part of the body: evokerCasts keeps the caster still.
func evokerBegins(rank int8, p *evokerSpell) goal {
	return goal{name: p.name, rank: rank, begin: func(t *thought) bool {
		x := t.caster()
		if x.Ticks > 0 || t.e.Age < x.from[p.code] {
			return false
		}
		if about := p.seeks(t, x); about != 0 {
			t.halt()
			t.plan(deed{do: evokerRaisesArms, other: about, n: float32(p.code)})
		}
		return false
	}}
}

// evokerCasts makes a caster stand still and look at whom its spell is about.
func evokerCasts(rank int8) goal {
	busy := func(t *thought) bool { return t.caster().Ticks > 0 }
	return goal{name: "spellcaster_casting_spell", rank: rank, uses: walks | looks, begin: busy, stay: busy, run: func(t *thought) {
		o := t.prey()
		if o == nil {
			o = t.w.room.ents.ByID(t.caster().about)
		}
		if o != nil {
			t.lookAtEntity(o, mostHeadTurn)
		}
	}}
}

func evokerActs(t *thought) {
	raiderActs(t)
	x := t.caster()
	if x.Ticks <= 0 {
		if x.spell != nil {
			t.plan(deed{do: evokerRests})
		}
		return
	}
	x.Ticks--
	if x.warm--; x.warm == 0 {
		t.plan(deed{do: evokerWorks})
	}
}

// evokerRaisesArms begins the spell with the code n, unless another one goes on.
func evokerRaisesArms(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, p := m.Nature.(*Caster), evokerSpells[int(d.n)]
	if x.Ticks > 0 {
		return
	}
	if x.from[p.code] = e.Age - 1 + p.rest; p.allows != nil && !p.allows(s, e) {
		return
	}
	if r := s.roomOf(e); !s.env.Listener.Casting(e, uint8(p.code)) || !s.still(r, e, m) {
		return
	}
	if p == &evokerDyes {
		x.wool = d.other
	} else if x.spell == &evokerDyes { // it has just ended
		x.wool = 0
	}
	x.spell, x.about, x.warm, x.Ticks = p, d.other, p.warms, p.lasts-1 // this tick is one of them
	x.show(s, e)
	s.play(e, p.sound, 1, 1, true)
}

func evokerRests(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*Caster); x.Ticks <= 0 { // or the next spell has begun
		if x.spell == &evokerDyes {
			x.wool = 0
		}
		x.spell, x.warm = nil, 0 // or warm would run out without a spell once data raises its arms again
		x.show(s, e)
	}
}

func evokerWorks(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Caster)
	about := m.mind.target
	if x.spell.calm {
		about = x.about
	}
	o := s.roomOf(e).ents.ByID(about)
	if l := LivingOf(o); !alive(o) || l == nil || l.Dead() {
		return
	}
	s.play(e, key.Key("minecraft:entity."+m.kind.voice+".cast_spell"), 1, 1, true)
	x.spell.works(s, e, x, o)
}

// --- the spells of evokers ----------------------------------------------------------------------------------------------

func evokerPrey(t *thought, _ *Caster) entity.ID {
	if o := t.prey(); o != nil {
		return o.ID
	}
	return 0
}

// evokerWantsVexes makes vexes the likelier the fewer there are.
func evokerWantsVexes(t *thought, x *Caster) entity.ID {
	id := evokerPrey(t, x)
	if id == 0 {
		return 0
	}
	vexes, missing := t.w.s.classes["Vex"], 1+t.m.mind.dice.below(evokerCrowd)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), evokerScope, evokerScope, evokerScope), func(o *entity.Entity) bool {
		if contains(vexes, o.Type) {
			missing--
		}
		return missing > 0
	})
	if missing == 0 {
		return 0
	}
	return id
}

func evokerCallsVexes(s *Entities, e *entity.Entity, _ *Caster, _ *entity.Entity) {
	r, here := s.roomOf(e), blockAt(e.Body.Pos)
	kind := s.Types.ID("minecraft:vex")
	for range evokerVexes {
		if !s.in(r, e) || kind == registry.None {
			return
		}
		at := middle(geom.BlockPos{X: here.X + s.rand.Int32N(5) - 2, Y: here.Y + 1, Z: here.Z + s.rand.Int32N(5) - 2})
		vex := s.newMob(kind, at)
		if x, ok := vex.Logic.(*Mob).Nature.(*Vex); ok {
			x.Owner, x.Home, x.Life = e.UUID, &here, vexLives+s.rand.Int32N(vexLivesMore)
		}
		s.finish(vex, r.Level, Conjured)
		if s.appear(vex, r.Level, Conjured) {
			if s.env.Join != nil {
				s.env.Join(vex, e)
			}
			if m, ok := vex.Logic.(*Mob); ok && s.in(r, vex) {
				vexAsksOwner(s, vex, m, &deed{other: e.ID})
			}
			s.noise(vex, noise.Place)
		}
	}
}

// evokerPlantsFangs lets fangs come in a row towards somebody, or in rings around the evoker when that one is close.
func evokerPlantsFangs(s *Entities, e *entity.Entity, _ *Caster, o *entity.Entity) {
	from, to := e.Body.Pos, o.Body.Pos
	low, high := min(from.Y, to.Y)-1, max(from.Y, to.Y)+1
	angle := math.Atan2(to.Z-from.Z, to.X-from.X)
	plant := func(angle, far float64, waits int32) {
		sin, cos := math.Sincos(angle)
		s.growFangs(e, geom.Vec3{X: from.X + cos*far, Z: from.Z + sin*far}, low, high, angle, waits)
	}
	if x, z := to.X-from.X, to.Z-from.Z; x*x+z*z >= evokerRing*evokerRing {
		for i := range int32(evokerRow) {
			plant(angle, evokerRowStep*float64(i+1), i)
		}
		return
	}
	for _, ring := range [...]struct {
		count, waits int32
		far, twist   float64
	}{{5, 0, 1.5, 0}, {8, 3, 2.5, evokerTwist}} {
		for i := range ring.count {
			plant(angle+ring.twist+2*math.Pi*float64(i)/float64(ring.count), ring.far, ring.waits)
		}
	}
}

func evokerSheep(t *thought, x *Caster) entity.ID {
	if t.prey() != nil || !t.w.room.has(t.w.s.classes["Sheep"]) {
		return 0
	}
	if o, _ := t.mob(x.wool); o != nil && between(o.Body.Pos, t.b.Pos) < evokerScope*evokerScope { // a plugin wants that one
		return o.ID
	}
	blue := uint8(slices.Index(t.w.s.data.Enums["DyeColor"], "BLUE"))
	o := t.closest(evokerScope, evokerFlock, func(o *entity.Entity, m *Mob) bool {
		x, ok := m.Nature.(*Sheep)
		return ok && x.Color == blue && between(o.Body.Pos, t.b.Pos) < evokerScope*evokerScope
	})
	if o == nil {
		return 0
	}
	return o.ID
}

func evokerMayDye(s *Entities, e *entity.Entity) bool {
	return s.rule(s.Level(e), "minecraft:mob_griefing")
}

func evokerDyesRed(s *Entities, _ *entity.Entity, _ *Caster, o *entity.Entity) {
	if red := slices.Index(s.data.Enums["DyeColor"], "RED"); red >= 0 {
		s.dyeWool(o, nil, uint8(red))
	}
}
