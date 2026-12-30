package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	guardianReach   = 15.0 // blocks of the beam, for both
	guardianClose   = 3.0  // blocks at which it backs off
	guardianAims    = 10   // ticks before the beam shows
	guardianCharge  = 80   // ticks until it hurts
	guardianPause   = 60   // ticks after that
	guardianHunts   = 10   // one of so many checks finds prey
	guardianStarts  = 80   // one of so many checks starts a swim
	guardianSide    = 4    // blocks around in which it looks for a place
	guardianCruise  = 0.3
	guardianFlop    = 0.2
	guardianWeight  = 0.005 // blocks per tick by which it gets faster when it sinks
	guardianMagic   = 2     // damage before the difficulty
	guardianSpite   = 2     // more magic in hard worlds
	guardianThorns  = 2
	guardianWorth   = 10
	guardianPatient = 100 // ticks without a player in which it still moves

	elderCharge     = 60
	elderStarts     = 400
	elderMagic      = 4
	elderCurses     = 1200 // ticks between two curses
	elderReach      = 50.0
	elderLevel      = 2 // of the fatigue, counted from 0
	elderLasts      = 6000
	elderAppears    = 10 // event of the game that shows it to a player
	elderCurseSpare = 1200
)

// Guardian is what guardians of both kinds have.
type Guardian struct {
	Moving bool // swims, with its spikes drawn in

	aims, pause int32     // ticks until the beam hurts, and until the next one
	whom        entity.ID // at whom it aims
}

func (*Guardian) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Guardian) save(*Entities, *nbt.Compound)                 {}

func (x *Guardian) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Guardian", "DATA_ID_MOVING", x.Moving)
}

func guardian(prey *[]registry.ID) *species {
	k := guardianLike("guardian", guardianCharge, guardianStarts, guardianMagic, prey)
	k.goals = append([]goal{guardianBacksOff(3)}, k.goals...)
	k.act = guardianActs
	return k
}

func elderGuardian(prey *[]registry.ID) *species {
	k := guardianLike("elder_guardian", elderCharge, elderStarts, elderMagic, prey)
	k.stays = func(*Mob) bool { return true }
	k.act = func(t *thought) {
		guardianActs(t)
		if (t.e.Age+int32(t.e.ID))%elderCurses == 0 && len(t.w.room.players) > 0 {
			t.plan(deed{do: elderCursesAll})
		}
	}
	return k
}

func guardianLike(voice string, charge, starts int32, magic float32, prey *[]registry.ID) *species {
	return &species{
		hunts: []goal{huntsAny(1, guardianHunts, prey, nil), huntsPlayers(1, nil)},
		goals: []goal{guardianBeams(4, charge, magic), guardianRoams(7, starts), watches(8, 8), glances(9)},
		costs: path.Wet, voice: voice, loud: 1, calls: 160, worth: guardianWorth, prowls: true, gills: true, nature: func() nature { return &Guardian{} },
		hooks: hooks{
			roams: swims, cruise: guardianCruise, moves: guardianSinks, wounded: guardianStings, spares: guardianSpares, lurks: true,
			sound: func(m *Mob, sound string) (key.Key, float32, float32) {
				if sound != "flop" && m.fluids.Water <= 0 {
					sound += "_land"
				}
				return key.Key("minecraft:entity." + voice + "." + sound), 1, 1
			},
		},
	}
}

// guardianSinks lets a guardian that goes nowhere sink. It is a moves hook.
func guardianSinks(t *thought, g gait) bool {
	if t.free() && g.pace <= 0 {
		t.b.Vel.Y -= guardianWeight
	}
	return seaMoves(seaTurn)(t, g)
}

// guardianSpares lets those live that play dead.
func guardianSpares(t *thought, o *entity.Entity) bool {
	slot := t.w.s.Types.Of(o.Type, "Axolotl", "DATA_PLAYING_DEAD")
	if slot == entity.NoSlot {
		return false
	}
	dead, _ := o.Meta[slot].(bool)
	return dead
}

func guardianActs(t *thought) {
	x := t.m.Nature.(*Guardian)
	t.seaFlops(guardianFlop)
	if x.pause > 0 {
		x.pause--
	}
	if swims := t.walking() && t.m.fluids.Water > 0; swims != x.Moving {
		n := float32(0)
		if swims {
			n = 1
		}
		t.plan(deed{do: guardianMoves, n: n})
	}
}

func guardianMoves(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Guardian)
	x.Moving = d.n > 0
	x.show(s, e)
}

// guardianBeams lets a guardian aim at its prey until its beam hurts. That takes some ticks, and nobody may come in between.
func guardianBeams(rank int8, charge int32, magic float32) goal {
	able := func(t *thought) bool {
		o := t.prey()
		return o != nil && t.m.Nature.(*Guardian).pause <= 0 && between(o.Body.Pos, t.b.Pos) <= guardianReach*guardianReach && t.sees(o)
	}
	return goal{name: "guardian_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !able(t) {
			return false
		}
		t.halt()
		x := t.m.Nature.(*Guardian)
		x.whom, x.aims = t.m.mind.target, charge+guardianAims+1
		return true
	}, stay: func(t *thought) bool { return t.m.mind.target == t.m.Nature.(*Guardian).whom && able(t) }, run: func(t *thought) {
		x, o := t.m.Nature.(*Guardian), t.prey()
		if o == nil || o.ID != x.whom || x.pause > 0 {
			return
		}
		t.lookAtEntity(o, sharpestTurn)
		switch x.aims--; x.aims {
		case charge:
			t.plan(deed{do: guardianLocks, other: o.ID})
		case 0:
			x.pause = guardianPause
			t.plan(deed{do: guardianHurts, other: o.ID, n: magic})
		}
	}, end: func(t *thought) {
		if t.m.Nature.(*Guardian).aims <= charge {
			t.plan(deed{do: guardianLocks})
		}
	}}
}

// guardianLocks shows at whom the beam points. Without anybody it goes out.
func guardianLocks(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.mark(e, "Guardian", "DATA_ID_ATTACK_TARGET", int32(d.other))
	if d.other != 0 {
		s.emit(e, "GUARDIAN_ATTACK_SOUND")
	}
}

func guardianHurts(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o, harm := r.ents.ByID(d.other), d.n
	if !alive(o) {
		return
	}
	if s.env.Rules.Difficulty(r.Level) == hard {
		harm += guardianSpite / 1.5 // the difficulty makes it more by itself
	}
	s.Hurt(o, Source{Type: s.Damage(indirectMagic).Type, By: e}, harm)
	if s.still(r, e, m) {
		strikes(s, e, m, d)
	}
}

// guardianBacksOff takes a guardian away from prey that comes too close.
func guardianBacksOff(rank int8) goal {
	return goal{name: "move_towards_restriction", rank: rank, uses: walks, begin: func(t *thought) bool {
		o := t.prey()
		if o == nil || between(o.Body.Pos, t.b.Pos) > guardianClose*guardianClose || !t.mayLook() {
			return false
		}
		from := o.Body.Pos
		to, ok := t.place(10, 5, &from)
		return ok && between(to, from) > guardianClose*guardianClose && t.leave(to, 1)
	}, stay: walking, end: halts}
}

// guardianRoams takes a guardian to the brightest of some places close by, now and then and whenever its beam has to rest.
func guardianRoams(rank int8, starts int32) goal {
	return goal{name: "random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		m, rests := &t.m.mind, t.m.Nature.(*Guardian).pause > 0
		if m.idle >= guardianPatient || t.m.fluids.Water <= 0 || !rests && m.dice.below(starts) != 0 || !t.mayLook() {
			return false
		}
		var best geom.Vec3
		most, here := -1, blockAt(t.b.Pos)
		for range placeTries {
			p := geom.BlockPos{X: here.X + m.dice.spread(guardianSide), Y: here.Y + m.dice.spread(guardianSide), Z: here.Z + m.dice.spread(guardianSide)}
			if v := int(t.w.room.brightness(p)); v > most && t.w.paths.Kind(p) == path.Water {
				best, most = middle(p), v
			}
		}
		return most >= 0 && t.leave(best, 1)
	}, stay: walking, end: halts}
}

// guardianStings hurts those that hit a guardian with their own hands while its spikes are out. It is a wounded hook.
func guardianStings(s *Entities, _ *entity.Entity, m *Mob, h *Hit) {
	if m.Nature.(*Guardian).Moving || LivingOf(h.By) == nil || h.Direct != nil && h.Direct != h.By || s.data.Tagged(damageTypes, "minecraft:avoids_guardian_thorns", h.Type) {
		return
	}
	m.deeds = append(m.deeds, deed{do: guardianPricks, other: h.By.ID})
}

func guardianPricks(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.Hurt(o, Source{Type: s.Damage("minecraft:thorns").Type, By: e}, guardianThorns)
	}
}

// elderCursesAll makes all players around tired who are not tired already.
func elderCursesAll(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	r := s.roomOf(e)
	for _, p := range slices.Clone(r.players) {
		if !s.in(r, p.Entity) || !s.in(r, e) || p.Dead() || p.Mode != Survival && p.Mode != Adventure || between(p.Body.Pos, e.Body.Pos) > elderReach*elderReach {
			continue
		}
		if x, ok := p.effect(s.known.fatigue); ok && x.Level >= elderLevel && !lasts(elderCurseSpare, x.Ticks) {
			continue
		}
		if s.AddEffect(p.Entity, Effect{ID: s.known.fatigue, Level: elderLevel, Ticks: elderLasts, Flags: Visible | Icon}, ByHit, e) {
			p.send(&out.Event{Code: elderAppears, Value: 1})
		}
	}
}
