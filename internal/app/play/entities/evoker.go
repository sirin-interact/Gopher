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
	evokerMemory  = 150 // half ticks without seeing a target
	evokerScope   = 16.0
	evokerVexes   = 3
	evokerCrowd   = 8 // vexes around that are enough
	evokerFlock   = 4 // blocks above and below in which it finds sheep
	evokerRow     = 16
	evokerRowStep = 1.25
	evokerRing    = 3.0 // blocks to a target from which on the fangs come in a row
)

// evokerSpell is one kind of magic of evokers and illusioners. The times are in ticks, the pause counts from the start.
type evokerSpell struct {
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
}

func (x *Caster) caster() *Caster { return x }

func (t *thought) caster() *Caster { return t.m.Nature.(*Caster) }

func (x *Caster) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Raider.load(s, e, c)
	x.Ticks = number(c, "SpellTicks", 0)
}

func (x *Caster) save(s *Entities, c *nbt.Compound) {
	x.Raider.save(s, c)
	note(c, "SpellTicks", x.Ticks, x.Ticks == 0)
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
	evokerSummons = evokerSpell{code: 1, warms: 20, lasts: 100, rest: 340, sound: "minecraft:entity.evoker.prepare_summon", seeks: evokerWantsVexes, works: evokerCallsVexes}
	evokerFangs   = evokerSpell{code: 2, warms: 20, lasts: 40, rest: 100, sound: "minecraft:entity.evoker.prepare_attack", seeks: evokerPrey, works: evokerPlantsFangs}
	evokerDyes    = evokerSpell{code: 3, warms: 40, lasts: 60, rest: 140, calm: true, sound: "minecraft:entity.evoker.prepare_wololo", seeks: evokerSheep, allows: evokerMayDye, works: evokerDyesRed}

	evokerSpells = [evokerCodes]*evokerSpell{1: &evokerSummons, 2: &evokerFangs, 3: &evokerDyes, 4: &illusionerMirrors, 5: &illusionerBlinds}
)

func evokerSpecies() *species {
	hunts := []goal{
		strikesBack(1, true), huntsPlayers(2, raiderSeeks), onlyWhen(raiderSeeks, hunts(3, "AbstractVillager", nil)), onlyWhen(raiderSeeks, hunts(3, "IronGolem", nil)),
	}
	for i := range hunts {
		hunts[i].stay = evokerKeeps
	}
	k := illagerSpecies("evoker", 3, hunts, []goal{
		staysAfloat(0), evokerCasts(1), shuns(2, "Creaking", 8, 1, 1.2), shunsPlayers(2, 10, 0.6, 1, nil), evokerBegins(4, &evokerSummons), evokerBegins(5, &evokerFangs), evokerBegins(6, &evokerDyes),
	})
	k.act, k.worth = evokerActs, 10
	k.nature = func() nature { return &Caster{} }
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
		raiderBorn(s, e, b, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}

// evokerKeeps is keeps for those that do not forget a target soon.
func evokerKeeps(t *thought) bool {
	m, o, reach := &t.m.mind, t.prey(), t.sight()
	if o == nil || between(o.Body.Pos, t.b.Pos) > reach*reach {
		return false
	}
	if m.lost++; t.sees(o) {
		m.lost = 0
	}
	return m.lost <= evokerMemory
}

// --- casting ------------------------------------------------------------------------------------------------------------

// evokerBegins starts a spell now and then. It needs no part of the body: evokerCasts keeps the caster still.
func evokerBegins(rank int8, p *evokerSpell) goal {
	return goal{rank: rank, begin: func(t *thought) bool {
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
		t.halt()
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
	if x.Ticks > 0 {
		x.Ticks--
		if x.warm--; x.warm == 0 {
			t.plan(deed{do: evokerWorks})
		}
	}
	if x.Ticks <= 0 && x.spell != nil {
		t.plan(deed{do: evokerRests})
	}
}

// evokerRaisesArms begins the spell with the code n, unless another one goes on.
func evokerRaisesArms(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, p := m.Nature.(*Caster), evokerSpells[int(d.n)]
	if x.spell != nil {
		return
	}
	if x.from[p.code] = e.Age + p.rest; p.allows != nil && !p.allows(s, e) {
		return
	}
	if r := s.roomOf(e); !s.env.Listener.Casting(e, uint8(p.code)) || !s.still(r, e, m) {
		return
	}
	x.spell, x.about, x.warm, x.Ticks = p, d.other, p.warms, p.lasts
	x.show(s, e)
	s.play(e, p.sound, 1, 1, true)
}

func evokerRests(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Caster)
	x.spell = nil
	x.show(s, e)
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
		size, _ := s.Types.Size(kind, s.known.standing, false)
		if !r.space.Free(size.At(at), entity.Stance{}) {
			continue
		}
		vex := s.newMob(kind, at)
		if x, ok := vex.Logic.(*Mob).Nature.(*Vex); ok {
			x.Owner, x.Home, x.Life = e.UUID, &here, vexLives+s.rand.Int32N(vexLivesMore)
		}
		s.finish(vex, r.Level, Conjured)
		if s.appear(vex, r.Level, Conjured) {
			s.noise(vex, noise.Place)
		}
	}
}

// evokerPlantsFangs lets fangs come in a row towards somebody, or in rings around the evoker when that one is close.
func evokerPlantsFangs(s *Entities, e *entity.Entity, _ *Caster, o *entity.Entity) {
	from, to := e.Body.Pos, o.Body.Pos
	low, high := min(from.Y, to.Y), max(from.Y, to.Y)+1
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
		far          float64
	}{{5, 0, 1.5}, {8, 3, 2.5}} {
		for i := range ring.count {
			plant(angle+2*math.Pi*float64(i)/float64(ring.count), ring.far, ring.waits)
		}
	}
}

func evokerSheep(t *thought, _ *Caster) entity.ID {
	if t.prey() != nil || t.m.mind.dice.below(huntOdds) != 0 || !t.w.room.has(t.w.s.classes["Sheep"]) {
		return 0
	}
	blue := uint8(slices.Index(t.w.s.data.Enums["DyeColor"], "BLUE"))
	o := t.closest(evokerScope, evokerFlock, func(_ *entity.Entity, m *Mob) bool {
		x, ok := m.Nature.(*Sheep)
		return ok && x.Color == blue && !x.Sheared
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
		s.Dye(o, nil, uint8(red))
	}
}
