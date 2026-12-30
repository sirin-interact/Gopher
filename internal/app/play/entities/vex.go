package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	vexLives     = 30 * 20 // ticks of one that an evoker has called, and up to so many more
	vexLivesMore = 90 * 20
	vexStarves   = 20
	vexOdds      = 7
	vexNear      = 2.0 // blocks from which on it does not start to charge
	vexSide      = 7
	vexUp        = 5
	vexDrift     = 0.25
	vexCruise    = 0.72
	vexCharging  = 1 // bit of its flags
)

// Vex is what only vexes have.
type Vex struct {
	Owner entity.UUID    // the evoker that called it, zero for nobody
	Home  *geom.BlockPos // where it stays; replaced, never changed
	Life  int32          // ticks until it starts to die, Endless for never

	charges, glows bool
}

func (x *Vex) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	v, _ := c.Get("owner")
	x.Owner, _ = uuidOf(v)
	x.Life = max(number(c, "life_ticks", Endless), Endless)
	if v, _ := c.Get("bound_pos"); v != nil {
		if at, ok := v.([]int32); ok && len(at) == 3 {
			x.Home = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		}
	}
}

func (x *Vex) save(_ *Entities, c *nbt.Compound) {
	if x.Owner != (entity.UUID{}) {
		c.Put("owner", uuidInts(x.Owner))
	}
	if x.Home != nil {
		c.Put("bound_pos", []int32{x.Home.X, x.Home.Y, x.Home.Z})
	}
	if x.Life != Endless {
		c.Put("life_ticks", x.Life)
	}
}

func (x *Vex) takesOver(_ *Entities, was nature) {
	if old, ok := was.(*Vex); ok {
		x.charges, x.glows = old.charges, old.glows
	}
}

func (x *Vex) show(s *Entities, e *entity.Entity) {
	x.glows = x.charges
	if slot := s.Types.Of(e.Type, "Vex", "DATA_FLAGS_ID"); slot != entity.NoSlot {
		e.SetFlag(slot, vexCharging, x.charges)
	}
}

func vexSpecies() *species {
	k := monster("vex", []goal{raiderStrikesBack(1, true), vexCopies(2), huntsPlayers(3, nil)}, nil)
	k.goals = []goal{vexCharges(4), vexDrifts(8), watches(9, 3), watches(10, 8)}
	k.roams, k.cruise, k.drifts, k.eludes = passes, vexCruise, true, true
	k.act, k.airs = vexActs, func(*thought) bool { return true }
	k.wards = func(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool {
		return h.Type == s.Damage(cactus).Type || h.Type == s.Damage(berryBush).Type
	}
	k.nature = func() nature { return &Vex{Life: Endless} }
	k.spares = func(t *thought, o *entity.Entity) bool {
		own := t.w.s.team(t.e)
		return o.UUID == t.m.Nature.(*Vex).Owner || own != "" && t.w.s.team(o) == own
	}
	k.born = func(_ *Entities, e *entity.Entity, _ *Mob, _ *birth) { SetDropChance(e, MainHand, 0) }
	return k
}

func vexActs(t *thought) {
	x := t.m.Nature.(*Vex)
	if x.glows != x.charges {
		t.plan(deed{do: showsItself})
	}
	if x.Life == Endless {
		return
	}
	if x.Life--; x.Life <= 0 {
		x.Life = vexStarves
		t.hurt(starving, 1)
	}
}

// vexCopies makes a vex hunt whom its owner hunts.
func vexCopies(rank int8) goal {
	return goal{name: "vex_copy_owner", rank: rank, uses: aims, begin: func(t *thought) bool {
		x, m := t.m.Nature.(*Vex), &t.m.mind
		if x.Owner == (entity.UUID{}) || m.hunts&1 != 0 || m.dice.below(huntOdds) != 0 {
			return false
		}
		if o := t.w.room.ents.ByUUID(x.Owner); o != nil {
			t.plan(deed{do: vexAsksOwner, other: o.ID})
		}
		return false
	}}
}

func vexAsksOwner(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	owner := r.ents.ByID(d.other)
	if !alive(owner) {
		return
	}
	if o := r.ents.ByID(TargetOf(owner)); alive(o) && o != e && o.ID != m.mind.target && LivingOf(o) != nil && !LivingOf(o).Dead() {
		s.SetTarget(e, o, WithOwner)
	}
}

// vexCharges makes a vex fly right through everything at its target.
func vexCharges(rank int8) goal {
	return goal{name: "vex_charge_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Vex), t.prey()
		if o == nil || t.m.mind.dice.below(vexOdds) != 0 || between(o.Body.Pos, t.b.Pos) <= vexNear*vexNear {
			return false
		}
		x.charges = true
		t.plan(deed{do: vexScreams})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Vex).charges && t.prey() != nil }, run: func(t *thought) {
		x, o := t.m.Nature.(*Vex), t.prey()
		if o == nil || !x.charges {
			return
		}
		if entity.Overlap(t.b.Box(), o.Body.Box()) {
			x.charges = false
			t.plan(deed{do: strikes, other: o.ID})
			return
		}
		to := o.Body.Pos
		to.Y += float64(t.w.s.eye(o))
		t.halt()
		t.lookAtEntity(o, mostHeadTurn)
		t.m.mind.want = steering{to: to, pace: 1, on: true}
	}, end: func(t *thought) {
		t.m.Nature.(*Vex).charges = false
		t.halt()
	}}
}

func vexScreams(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.call(e, "charge") }

// vexDrifts takes a vex to some place in the air around its home.
func vexDrifts(rank int8) goal {
	return goal{name: "vex_random_move", rank: rank, uses: walks, begin: func(t *thought) bool {
		dice := &t.m.mind.dice
		if dice.below(vexOdds) != 0 {
			return false
		}
		home := blockAt(t.b.Pos)
		if x := t.m.Nature.(*Vex); x.Home != nil {
			home = *x.Home
		}
		for range 3 {
			p := geom.BlockPos{X: home.X + dice.spread(vexSide), Y: home.Y + dice.spread(vexUp), Z: home.Z + dice.spread(vexSide)}
			if state, ok := t.w.room.Blocks.Get(p); ok && t.w.s.data.States[state].Flags&registry.Air != 0 {
				return t.walk(middle(p), vexDrift, 1)
			}
		}
		return false
	}, stay: walking, end: halts}
}
