package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	zombifiesAfter = 300 // ticks
	zombifiesAgain = 20  // ticks until the next try when somebody objects
	zombifiedSick  = 200 // ticks
)

// netherExile is what those of the Nether know about their time outside of it. Natures embed it.
type netherExile struct {
	Immune bool
	away   int32 // ticks
}

// turning reports whether it is about to become another being.
func (x *netherExile) turning() bool { return x.away > 0 }

func (x *netherExile) load(c *nbt.Compound) {
	x.away = number(c, "TimeInOverworld", 0)
	x.Immune, _ = c.Bool("IsImmuneToZombification")
}

func (x *netherExile) save(c *nbt.Compound) {
	note(c, "TimeInOverworld", x.away, x.away == 0)
	note(c, "IsImmuneToZombification", switched(x.Immune), !x.Immune)
}

func (x *netherExile) showOf(s *Entities, e *entity.Entity, class string) {
	e.Switch(s.Types.Of(e.Type, class, "DATA_IMMUNE_TO_ZOMBIFICATION"), x.Immune)
}

// strays counts the ticks that a being is away from home, until it becomes one of another type.
func (x *netherExile) strays(t *thought, to key.Key) {
	if x.Immune || !t.w.room.grants(t.w.s.says.zombify, blockAt(t.b.Pos)) {
		x.away = 0
		return
	}
	if x.away++; x.away <= zombifiesAfter {
		return
	}
	if t.w.room.difficulty == peaceful && t.m.kind.gentle {
		x.away = zombifiesAfter // it shakes for ever
		return
	}
	x.away -= zombifiesAgain
	t.plan(deed{do: zombifies, name: to})
}

func zombifies(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, _ := m.Nature.(*Piglin)
	admired := x != nil && x.admires > 0
	to := s.turnInto(e, m, s.Types.ID(d.name), Zombified)
	if to == nil {
		return
	}
	now := to.Logic.(*Mob)
	if now.Baby() {
		s.SetGrowth(to, forever)
	}
	if st := now.Gear[OffHand]; admired && st.Count > 0 {
		s.rearm(to, now, OffHand, item.Stack{})
		s.shedAfter(to, s.Level(to), to.Body.Pos, s.hopping(), st, throwDelay)
	}
	s.call(e, "converted_to_zombified")
	s.AddEffect(to, Effect{ID: s.data.ID(effectTypes, "minecraft:nausea"), Ticks: zombifiedSick, Flags: Visible | Icon}, ByUnknown, nil)
}
