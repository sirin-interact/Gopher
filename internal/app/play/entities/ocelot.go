package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Ocelot is what only ocelots have. Trusts says that players do not scare it any more.
type Ocelot struct {
	stalker
	Trusts bool

	young int32 // little ones that it still has to bring along
}

const (
	ocelotOdds      = 3 // one of so many fish wins its trust
	ocelotReach     = 3 // blocks from which one that is lured begins to trust
	ocelotFails     = 3 // one of so many attempts to appear
	ocelotFamilies  = 7 // one of so many has little ones with it
	ocelotFamily    = 2
	ocelotPlayWatch = 10
	ocelotCalls     = 900 // ticks after a call in which it is silent
)

func newOcelot(f *petFinds) *species {
	distrusts := func(t *thought) bool { return !t.m.Nature.(*Ocelot).Trusts }
	return &species{
		goals: []goal{
			staysAfloat(0), stalkLured(3, distrusts),
			shunsPlayers(4, stalkAwe, stalkUsual, stalkFast, func(t *thought, _ *Player) bool { return distrusts(t) }),
			leapsAt(7, stalkHop), stalkPrey(8), breeds(9, stalkUsual), stroll(10, stalkUsual), watches(11, ocelotPlayWatch),
		},
		hunts: []goal{huntsAny(2, huntOdds, &f.ocelotPrey, f.stalkNear)},
		costs: path.Plain, act: ocelotLives, voice: "ocelot", loud: 1, calls: ocelotCalls, worth: 1, diet: "minecraft:ocelot_food", grazes: true, breeds: true,
		nature: func() nature { return &Ocelot{} },
		hooks:  hooks{spawns: ocelotSpawns, stays: func(m *Mob) bool { return m.Nature.(*Ocelot).Trusts }, born: ocelotBorn, uses: ocelotUses},
	}
}

func (x *Ocelot) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Trusts, _ = c.Bool("Trusting")
}

func (x *Ocelot) save(_ *Entities, c *nbt.Compound) {
	c.PutBool("Trusting", x.Trusts)
}

func (x *Ocelot) rereads(_ *Entities, fresh nature) { x.Trusts = fresh.(*Ocelot).Trusts }

func (x *Ocelot) show(s *Entities, e *entity.Entity) { s.mark(e, "Ocelot", "DATA_TRUSTING", x.Trusts) }

func ocelotLives(t *thought) {
	stalkMoves(t)
	if t.m.Nature.(*Ocelot).young > 0 {
		t.plan(deed{do: ocelotBrings})
	}
	petStrays(t)
}

// ocelotSpawns lets ocelots appear on grass and leaves that are not below the sea, by day and by night.
func ocelotSpawns(w *worker, d dice, at geom.BlockPos) bool {
	below, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
	return d.below(ocelotFails) != 0 && (w.s.lawn[w.s.data.States[below].Block] || w.stands(at, "minecraft:leaves")) && at.Y >= w.s.sea(w.room.Level)
}

func ocelotBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	if s.farmLitter(e, b); b.why == Naturally && !m.Baby() && s.rand.IntN(ocelotFamilies) == 0 {
		m.Nature.(*Ocelot).young = ocelotFamily
	}
}

// ocelotBrings lets the little ones of an ocelot appear next to it.
func ocelotBrings(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, x := s.roomOf(e), m.Nature.(*Ocelot)
	n := x.young
	x.young = 0
	for range n {
		child := s.newMob(e.Type, e.Body.Pos)
		s.SetGrowth(child, -childhood)
		if at, ok := s.strewn(r, e, child.Body.Size, 1); ok {
			edit(child, func(b *entity.Body) { b.Pos = at })
		}
		s.present(child, child.Logic.(*Mob))
		if s.appear(child, r.Level, Naturally); !s.still(r, e, m) {
			return
		}
	}
}

func ocelotUses(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*Ocelot)
	lured := x.lured && c.m.mind.feeder == c.p.ID && petNear(c.p.Body.Pos, c.e.Body.Pos, ocelotReach)
	if s.ownEgg(c) || x.Trusts || !lured || !c.m.kind.eats(c.st) {
		return false, false // fish brings it into love then
	}
	if !s.takeOne(c) {
		return true, false
	}
	if s.munches(c.e, c.m); s.rand.Int32N(ocelotOdds) != 0 {
		s.emit(c.e, "TRUSTING_FAILED")
		return true, true
	}
	x.Trusts = true
	x.show(s, c.e)
	s.emit(c.e, "TRUSTING_SUCCEEDED")
	return true, true
}
