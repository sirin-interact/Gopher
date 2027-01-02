package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	pufferSees   = 2.0 // blocks around its box
	pufferTouch  = 0.3 // blocks around its box in which its spines sting mobs; players notice them from as far as items
	pufferLooks  = 4   // ticks between two looks of a small one
	pufferSwells = 40  // ticks of fear until it is as big as it gets
	pufferSinks  = 60  // ticks of quiet until it is smaller
	pufferFlat   = 100 // and until it is small
	pufferFull   = 2
	pufferHarm   = 1  // damage at any size, one more for each step
	pufferPoison = 60 // ticks for each step
	pufferStung  = 9  // event of the game that the client of a player hears
)

var pufferSizes = [...]float32{1, 1.4, 2} // times that of a small one

// Pufferfish is what only pufferfish have. It never has a school.
type Pufferfish struct {
	School
	Puff int32 // 0 to pufferFull

	fear, quiet int32 // ticks
}

func (x *Pufferfish) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Puff = min(max(number(c, "PuffState", 0), 0), pufferFull)
}

func (x *Pufferfish) save(_ *Entities, c *nbt.Compound) {
	note(c, "PuffState", x.Puff, x.Puff == 0)
}

func (x *Pufferfish) rereads(_ *Entities, fresh nature) { x.Puff = fresh.(*Pufferfish).Puff }

func (x *Pufferfish) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Pufferfish", "PUFF_STATE", x.Puff)
}

func puffers() *species {
	k := schoolFish("puffer_fish", func() nature { return &Pufferfish{} })
	k.calls = 0
	k.goals = append(k.goals, habit("pufferfish_puff", 0))
	k.act = pufferActs
	k.scale = func(m *Mob) float32 { return pufferSizes[m.Nature.(*Pufferfish).Puff] }
	k.born = func(s *Entities, e *entity.Entity, m *Mob, _ *birth) { s.resize(e, m) }
	moves := k.moves
	k.moves = func(t *thought, g gait) bool {
		if t.m.Dead() {
			t.pufferSenses()
		}
		return moves(t, g)
	}
	return k
}

func pufferActs(t *thought) {
	x := t.m.Nature.(*Pufferfish)
	t.schoolFlops()
	x.dips(t, seaSplash)
	if x.Puff == 0 && (t.e.Age+int32(t.e.ID))%pufferLooks != 0 {
		return
	}
	size := x.Puff
	if t.pufferSenses() {
		if x.fear, x.quiet = x.fear+1, 0; x.Puff == 0 {
			size, x.fear = 1, 0
		} else if x.fear >= pufferSwells {
			size = pufferFull
		}
	} else if x.Puff > 0 {
		x.fear = 0
		if x.quiet++; x.quiet >= pufferFlat {
			size, x.quiet = 0, 0
		} else if x.quiet >= pufferSinks {
			size = 1
		}
	}
	if size != x.Puff && t.may("pufferfish_puff") {
		t.plan(deed{do: pufferPuffs, n: float32(size)})
	}
}

// pufferSenses reports whether somebody is around whom it fears, and stings those that touch its spines.
func (t *thought) pufferSenses() (scared bool) {
	stings, dead, touch := t.m.Nature.(*Pufferfish).Puff > 0, t.m.Dead(), t.b.Box()
	t.w.room.ents.Around(entity.Grow(t.b.Box(), pufferSees, pufferSees, pufferSees), func(o *entity.Entity) bool {
		if o == t.e {
			return true
		}
		spines := entity.Grow(touch, pufferTouch, pufferTouch, pufferTouch)
		switch l := o.Logic.(type) {
		case *Player:
			spines = entity.Grow(touch, gatherSide, gatherUp, gatherSide)
			if l.Dead() || l.Mode != Survival && l.Mode != Adventure {
				return true
			}
		case *Mob:
			if dead || l.Dead() || t.w.s.data.Tagged(entityTypes, "minecraft:not_scary_for_pufferfish", o.Type) {
				return true
			}
		case *Stand: // it scares, but nothing stings it
			scared = scared || !dead && !l.Dead()
			return true
		default:
			return true
		}
		scared = true
		if stings && entity.Overlap(spines, o.Body.Box()) {
			t.plan(deed{do: pufferStings, other: o.ID})
		}
		return true
	})
	return scared
}

func pufferPuffs(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Pufferfish)
	if !s.env.Listener.Puffing(e, int32(d.n)) || !alive(e) || m.Dead() {
		return
	}
	sound := "blow_up"
	if int32(d.n) < x.Puff {
		sound = "blow_out"
	}
	x.Puff = int32(d.n)
	s.mark(e, "Pufferfish", "PUFF_STATE", x.Puff)
	was := e.Body.Box()
	s.resize(e, m)
	s.pufferFits(e, was)
	s.call(e, sound)
}

// pufferFits moves a fish that has grown away from the walls that are inside of it now, if there is room.
func (s *Entities) pufferFits(e *entity.Entity, was geom.AABB) {
	r, size, at := s.roomOf(e), e.Body.Size, e.Body.Pos
	free := func(p geom.Vec3) bool {
		return r.space.Free(entity.Grow(size.At(p), -boxMargin, -boxMargin, -boxMargin), entity.Stance{})
	}
	if free(at) {
		return
	}
	slides := func(way geom.Vec3) geom.Vec3 {
		got, _ := r.space.Slide(was, way, 0, false, entity.Stance{})
		return got
	}
	wide, half, high := float64(size.Width), float64(size.Width)/2, float64(size.Height)
	low := geom.Vec3{X: was.Min.X + slides(geom.Vec3{X: -wide}).X, Y: was.Min.Y + slides(geom.Vec3{Y: -high}).Y, Z: was.Min.Z + slides(geom.Vec3{Z: -wide}).Z}
	top := geom.Vec3{X: was.Max.X + slides(geom.Vec3{X: wide}).X, Y: was.Max.Y + slides(geom.Vec3{Y: high}).Y, Z: was.Max.Z + slides(geom.Vec3{Z: wide}).Z}
	to := geom.Vec3{
		X: min(max(at.X, low.X+half), top.X-half),
		Y: max(min(at.Y, top.Y-high), low.Y),
		Z: min(max(at.Z, low.Z+half), top.Z-half),
	}
	if free(to) {
		edit(e, func(b *entity.Body) { b.Pos = to })
	}
}

func pufferStings(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, puff := s.roomOf(e).ents.ByID(d.other), m.Nature.(*Pufferfish).Puff
	if !alive(o) || s.Mates(o, e) || !s.Hurt(o, Source{Type: s.Damage(mobAttack).Type, By: e}, float32(pufferHarm+puff)) || !alive(o) {
		return
	}
	s.AddEffect(o, Effect{ID: s.known.poison, Ticks: pufferPoison * puff, Flags: Visible | Icon}, ByHit, e)
	if p, ok := o.Logic.(*Player); ok {
		p.send(&out.Event{Code: pufferStung})
	} else {
		s.play(e, "minecraft:entity.puffer_fish.sting", 1, 1, true)
	}
}
