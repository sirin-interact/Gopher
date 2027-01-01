package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	vexLives     = 30 * 20 // ticks of one that an evoker has called, and up to so many more
	vexLivesMore = 90 * 20
	vexStarves   = 20
	vexOdds      = 4   // of a new place to go to, in every second tick
	vexNear      = 2.0 // blocks from which on it does not start to charge
	vexSide      = 7
	vexUp        = 5
	vexDrift     = 0.25
	vexPush      = 0.05 // blocks per tick that it gets faster by in a tick at a pace of 1
	vexCruise    = 0.72 // where plugins send it
	vexCharging  = 1    // bit of its flags
)

// Vex is what only vexes have.
type Vex struct {
	Owner entity.UUID    // the evoker that called it, zero for nobody
	Home  *geom.BlockPos // where it stays; replaced, never changed
	Life  int32          // ticks until it starts to die, Endless for never

	charges, glows bool

	to   geom.Vec3 // where it is bound for
	pace float64   // 0 once it is there
}

func (x *Vex) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	v, _ := c.Get("owner")
	x.Owner, _ = entity.ReadUUID(v)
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
		x.charges, x.glows, x.to, x.pace = old.charges, old.glows, old.to, old.pace
	}
}

func (x *Vex) show(s *Entities, e *entity.Entity) {
	x.glows = x.charges
	e.Set(s.known.noGravity, true)
	if slot := s.Types.Of(e.Type, "Vex", "DATA_FLAGS_ID"); slot != entity.NoSlot {
		e.SetFlag(slot, vexCharging, x.charges)
	}
}

func vexSpecies() *species {
	k := monster("vex", []goal{raiderStrikesBack(1, true), vexCopies(2), huntsPlayers(3, nil)}, nil)
	k.goals = []goal{vexCharges(4), vexDrifts(8), watches(9, 3), watches(10, 8)}
	k.roams, k.cruise, k.drifts, k.ghosts = passes, vexCruise, true, true
	k.moves = vexMoves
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
	t.vexSteers(x)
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

// vexSteers pushes a vex towards the place it is bound for. Once it is there it glides on by itself.
func (t *thought) vexSteers(x *Vex) {
	if x.pace <= 0 {
		return
	}
	b := t.b
	d := geom.Vec3{X: x.to.X - b.Pos.X, Y: x.to.Y - b.Pos.Y, Z: x.to.Z - b.Pos.Z}
	far := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	if far < float64(2*b.Size.Width+b.Size.Height)/3 {
		x.pace, b.Vel = 0, overlay(b.Vel, 0.5, 0.5, 0.5)
		return
	}
	push := x.pace * vexPush / far
	b.Vel = plus(b.Vel, geom.Vec3{X: d.X * push, Y: d.Y * push, Z: d.Z * push})
	face := b.Vel
	if t.prey() != nil {
		o := t.prey().Body.Pos
		face = geom.Vec3{X: o.X - b.Pos.X, Z: o.Z - b.Pos.Z}
	}
	b.Rot = turned(geom.Rot{Yaw: yawTo(face), Pitch: b.Rot.Pitch})
}

// vexMoves takes a vex through everything.
func vexMoves(t *thought, g gait) bool {
	if g.pace > 0 {
		return t.float(g) // a plugin has sent it
	}
	t.m.Fallen, t.m.mind.want.hopping = 0, false
	b := t.b
	at := plus(b.Pos, b.Vel)
	if _, ok := t.w.room.Blocks.Get(blockAt(at)); !ok {
		return false
	}
	b.Pos, b.OnGround = at, false
	if t.e.Age == 0 { // it falls until it has begun to fly
		b.Vel.Y -= t.m.power(&t.w.s.known).gravity
	}
	if t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 {
		b.Vel = overlay(b.Vel, glideKeeps, glideKeeps, glideKeeps)
	} else {
		keeps, up := t.m.power(&t.w.s.known).losses.keeps(1)
		keeps = t.e.Keeps(keeps)
		b.Vel = overlay(b.Vel, keeps, t.e.Keeps(up), keeps)
	}
	return true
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

// vexCharges makes a vex fly right through everything at its target. It never does on its way to another place.
func vexCharges(rank int8) goal {
	aim := func(t *thought, x *Vex, o *entity.Entity) {
		x.to, x.pace = o.Body.Pos, 1
		x.to.Y += float64(t.w.s.eye(o))
	}
	return goal{name: "vex_charge_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Vex), t.prey()
		if o == nil || x.pace > 0 || t.m.mind.dice.below(vexOdds) != 0 || between(o.Body.Pos, t.b.Pos) <= vexNear*vexNear {
			return false
		}
		x.charges = true
		aim(t, x, o)
		t.plan(deed{do: vexScreams})
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Vex)
		return x.charges && x.pace > 0 && t.prey() != nil
	}, run: func(t *thought) {
		x, o := t.m.Nature.(*Vex), t.prey()
		if o == nil || !x.charges {
			return
		}
		t.lookAtEntity(o, mostHeadTurn)
		if entity.Overlap(t.b.Box(), o.Body.Box()) {
			x.charges = false
			t.plan(deed{do: hits, other: o.ID})
		} else if x.pace > 0 {
			aim(t, x, o)
		}
	}, end: func(t *thought) { t.m.Nature.(*Vex).charges = false }}
}

func vexScreams(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.vex.charge", 1, 1, true)
}

// vexDrifts sends a vex to some place in the air around its home.
func vexDrifts(rank int8) goal {
	return goal{name: "vex_random_move", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, dice := t.m.Nature.(*Vex), &t.m.mind.dice
		if x.pace > 0 || t.walking() || dice.below(vexOdds) != 0 {
			return false
		}
		home := blockAt(t.b.Pos)
		if x.Home != nil {
			home = *x.Home
		}
		for range 3 {
			p := geom.BlockPos{X: home.X + dice.spread(vexSide), Y: home.Y + dice.spread(vexUp), Z: home.Z + dice.spread(vexSide)}
			if state, ok := t.w.room.Blocks.Get(p); ok && t.w.s.data.States[state].Flags&registry.Air != 0 {
				x.to, x.pace = middle(p), vexDrift
				x.to.Y += 0.5
				break
			}
		}
		return false
	}}
}
