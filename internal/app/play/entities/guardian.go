package entities

import (
	"math"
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
	guardianClose   = 3.0 // blocks at which it backs off
	guardianAims    = 9   // ticks before the beam shows
	guardianCharge  = 80  // ticks until it hurts
	guardianCalms   = 2   // ticks after that in which it finds nobody
	guardianStarts  = 40  // one of so many checks starts a swim
	guardianOpenSea = 20  // one of so many appears where the sky is above the sea
	guardianSide    = 9   // blocks around in which it looks for a place
	guardianUp      = 7
	guardianDry     = 16  // levels of light that a place in the water is ahead of any other
	guardianPush    = 0.1 // blocks per tick along the ground, for each point of its pace
	guardianCruise  = 0.3
	guardianHop     = 0.5  // blocks per tick, up
	guardianFlop    = 0.4  // and to each side
	guardianSways   = 0.05 // blocks per tick to both sides while it swims
	guardianSwings  = 0.5  // of a turn of these, in each tick
	guardianBobs    = 0.0125
	guardianBeats   = 0.75
	guardianFar     = 2.0   // blocks ahead of it to which it looks while it swims
	guardianLifts   = 0.5   // and up or down
	guardianLags    = 0.125 // share of the way to there that its look gets on in a tick
	guardianMagic   = 2     // damage before the difficulty
	guardianSpite   = 2     // more magic in hard worlds
	guardianThorns  = 2
	guardianWorth   = 10
	guardianPatient = 100 // ticks without a player in which it still moves

	elderCharge     = 60
	elderStarts     = 200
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

	fins
	seaDips
	aims int32     // ticks until the beam hurts
	whom entity.ID // at whom it aims
	turn float32   // degrees per tick that its body turns to that one as soon as the beam shows
	done bool      // its beam has hurt somebody, or it got hurt, so that it swims away
	calm int32     // age until which it does not look for prey after that
	gaze geom.Vec3 // where it looks while it swims
	lit  bool      // a plugin has lit its beam before its time
}

func (*Guardian) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Guardian) save(*Entities, *nbt.Compound)                 {}
func (*Guardian) rereads(*Entities, nature)                     {}

func (x *Guardian) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Guardian", "DATA_ID_MOVING", x.Moving)
}

func guardian(prey *[]registry.ID) *species {
	k := guardianLike("guardian", guardianCharge, guardianStarts, guardianMagic, prey)
	k.goals = append([]goal{guardianBacksOff(3)}, k.goals...)
	k.act, k.spawns = guardianActs, guardianAppears
	return k
}

func elderGuardian(prey *[]registry.ID) *species {
	k := guardianLike("elder_guardian", elderCharge, elderStarts, elderMagic, prey)
	k.act = func(t *thought) {
		guardianActs(t)
		if (t.e.Age+int32(t.e.ID))%elderCurses == 0 && len(t.w.room.players) > 0 {
			t.plan(deed{do: elderCursesAll})
		}
	}
	k.born = func(_ *Entities, _ *entity.Entity, m *Mob, b *birth) { m.Stays = m.Stays || b.why != Summoned }
	return k
}

func guardianLike(voice string, charge, starts int32, magic float32, prey *[]registry.ID) *species {
	return &species{
		hunts: []goal{onlyWhen(guardianHunts, huntsAny(1, huntOdds, prey, guardianReaches)), huntsPlayers(1, guardianHunts)},
		goals: []goal{guardianBeams(4, charge, magic), returnsHome(5, 1), guardianRoams(7, starts), watches(8, 8), glances(9)},
		costs: path.Wet, voice: voice, loud: 1, calls: 160, worth: guardianWorth, prowls: true, gills: true, nature: func() nature { return &Guardian{} },
		hooks: hooks{
			roams: swims, cruise: guardianCruise, strict: true, nods: 90, moves: guardianMoves, wounded: guardianStings, spares: guardianSpares,
			sound: func(m *Mob, sound string) (key.Key, float32, float32) {
				if m.fluids.Water <= 0 {
					sound += "_land"
				}
				return key.Key("minecraft:entity." + voice + "." + sound), 1, 1
			},
		},
	}
}

// guardianAppears lets guardians appear in water that something covers, and only now and then in the open sea.
func guardianAppears(w *worker, d dice, at geom.BlockPos) bool {
	return w.wet(beside(at, geom.Down)) && (at.Y >= seaTop || d.below(guardianOpenSea) == 0 || !w.seaOpen(at))
}

// seaOpen reports whether nothing but water and what light passes is above a place in the sea.
func (w *worker) seaOpen(at geom.BlockPos) bool {
	for ; at.Y < seaTop; at.Y++ {
		state, _ := w.room.Blocks.Get(at)
		if x := &w.s.data.States[state]; x.Dampening > 0 && w.s.data.Fluids[x.Fluid].Amount == 0 {
			return false
		}
	}
	return w.room.Open(at)
}

// guardianMoves lets a guardian swim, in which it sways, or else sink. It is a moves hook.
func guardianMoves(t *thought, g gait) bool {
	if !t.free() {
		return t.stride(gait{}, &t.drift)
	}
	x, b := t.m.Nature.(*Guardian), t.b
	x.push(t, g, guardianPush)
	if g.pace <= 0 {
		t.m.fluids.Push(&b.Vel, t.w.room.fastLava, false)
		return t.seaGlides(seaLift)
	}
	at := float64(t.e.Age + int32(t.e.ID))
	side := math.Sin(at*guardianSwings) * guardianSways
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	b.Vel = plus(b.Vel, geom.Vec3{X: side * cos, Y: math.Sin(at*guardianBeats) * guardianBobs * (sin + cos), Z: side * sin})
	return t.seaGlides(0)
}

// gazes lets a guardian look ahead while it swims, but with some delay.
func (x *Guardian) gazes(t *thought) {
	to, eyes := t.m.mind.want.to, t.b.Pos
	eyes.Y += float64(t.m.eyes)
	d := geom.Vec3{X: to.X - t.b.Pos.X, Y: to.Y - t.b.Pos.Y, Z: to.Z - t.b.Pos.Z}
	n := max(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), boxMargin)
	at := plus(eyes, geom.Vec3{X: d.X / n * guardianFar, Y: d.Y / n * guardianLifts, Z: d.Z / n * guardianFar})
	if !x.Moving {
		x.gaze = at
	}
	x.gaze = plus(x.gaze, geom.Vec3{X: (at.X - x.gaze.X) * guardianLags, Y: (at.Y - x.gaze.Y) * guardianLags, Z: (at.Z - x.gaze.Z) * guardianLags})
	t.lookAt(x.gaze, headTurn)
}

// guardianHunts keeps a guardian from finding prey at the first check after its beam has hurt.
func guardianHunts(t *thought) bool { return t.e.Age > t.m.Nature.(*Guardian).calm }

// guardianReaches leaves out prey in the corners, which is farther away than a guardian sees.
func guardianReaches(t *thought, o *entity.Entity, _ *Mob) bool {
	return between(o.Body.Pos, t.b.Pos) <= t.sight()*t.sight()
}

// guardianSpares lets those live that play dead.
func guardianSpares(t *thought, o *entity.Entity) bool { return t.w.s.playsDead(o) }

func (s *Entities) playsDead(e *entity.Entity) bool {
	slot := s.feigns[e.Type]
	if slot == entity.NoSlot {
		return false
	}
	dead, _ := e.Meta[slot].(bool)
	return dead
}

func guardianActs(t *thought) {
	x := t.m.Nature.(*Guardian)
	x.dips(t, "minecraft:entity.hostile.splash")
	if t.seaFlops(guardianFlop, guardianHop) {
		t.b.Rot = turned(geom.Rot{Yaw: float32(360 * t.m.mind.dice.share())})
		t.b.HeadYaw = t.b.Rot.Yaw
	}
	if x.lit && !guardianAble(t) {
		t.plan(deed{do: guardianLocks})
	}
	swims := t.walking() && t.m.fluids.Water > 0
	if swims {
		x.gazes(t)
	}
	if swims != x.Moving {
		n := float32(0)
		if swims {
			n = 1
		}
		t.plan(deed{do: guardianStirs, n: n})
	}
}

func guardianStirs(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Guardian)
	x.Moving = d.n > 0
	x.show(s, e)
}

// guardianAble reports whether a guardian can aim at its prey, as far away as it hunts. Nobody may come in between.
func guardianAble(t *thought) bool {
	o, reach := t.prey(), t.sight()
	return o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach && t.sees(o)
}

// guardianBeams lets a guardian aim at its prey until its beam hurts.
func guardianBeams(rank int8, charge int32, magic float32) goal {
	return goal{name: "guardian_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !guardianAble(t) {
			return false
		}
		t.halt()
		x := t.m.Nature.(*Guardian)
		x.whom, x.aims, x.turn = t.m.mind.target, charge+guardianAims+1, 180
		if x.Moving {
			x.turn = mostHeadTurn
		}
		return true
	}, stay: func(t *thought) bool { return t.m.mind.target == t.m.Nature.(*Guardian).whom && guardianAble(t) }, run: func(t *thought) {
		x, o := t.m.Nature.(*Guardian), t.prey()
		if o == nil || o.ID != x.whom || x.aims <= 0 {
			return
		}
		t.lookAtEntity(o, sharpestTurn)
		if x.aims <= charge {
			t.b.Rot.Yaw = turned(geom.Rot{Yaw: towards(t.b.Rot.Yaw, t.b.HeadYaw, x.turn)}).Yaw
		}
		switch x.aims--; x.aims {
		case charge:
			t.plan(deed{do: guardianLocks, other: o.ID})
		case 0:
			x.done, x.calm, t.m.mind.target = true, t.e.Age+guardianCalms, 0
			t.plan(deed{do: guardianHurts, other: o.ID, n: magic})
			t.plan(deed{do: forgetsTarget})
		}
	}, end: func(t *thought) { t.plan(deed{do: guardianLocks}) }}
}

// guardianLocks shows at whom the beam points. Without anybody it goes out.
func guardianLocks(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	m.Nature.(*Guardian).lit = false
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
		hits(s, e, m, &deed{other: d.other}) // without its magic, which is not the depth of a fall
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

// guardianRoams takes a guardian to the brightest of some places in the water, now and then, after each beam and when it is hurt.
// Without water at any of them it swims as close as it can.
func guardianRoams(rank int8, starts int32) goal {
	return goal{name: "random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		m, x := &t.m.mind, t.m.Nature.(*Guardian)
		if m.idle >= guardianPatient || t.m.fluids.Water <= 0 || !x.done && m.dice.below(starts) != 0 || !t.mayLook() {
			return false
		}
		x.done = false
		var best geom.Vec3
		most, here, fence := math.MinInt, blockAt(t.b.Pos), t.fence(guardianSide)
		for range placeTries {
			p := fence.pulls(t, geom.BlockPos{X: here.X + m.dice.spread(guardianSide), Y: here.Y + m.dice.spread(guardianUp), Z: here.Z + m.dice.spread(guardianSide)})
			if fence.shuts(p, false) {
				continue
			}
			v := int(t.w.room.brightness(p))
			if t.w.paths.Kind(p) != path.Water {
				v -= guardianDry
			}
			if v > most {
				best, most = middle(p), v
			}
		}
		return most > math.MinInt && t.leave(best, 1)
	}, stay: walking, end: halts}
}

// guardianStings hurts those that hit a guardian with their own hands while its spikes are out, and lets it swim away. It is a wounded hook.
func guardianStings(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Guardian)
	if x.done, x.calm = true, e.Age+guardianCalms; m.mind.target != 0 {
		m.mind.target = 0
		forgetsTarget(s, e, m, nil)
	}
	if x.Moving || LivingOf(h.By) == nil || h.Direct != nil && h.Direct != h.By || s.data.Tagged(damageTypes, "minecraft:avoids_guardian_thorns", h.Type) {
		return
	}
	m.deeds = append(m.deeds, deed{do: guardianPricks, other: h.By.ID})
}

func guardianPricks(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.Hurt(o, Source{Type: s.Damage("minecraft:thorns").Type, By: e}, guardianThorns)
	}
}

// elderCursesAll makes all players around tired who are not tired already, and in no team with the elder guardian.
func elderCursesAll(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	r, team := s.roomOf(e), s.team(e)
	for _, p := range slices.Clone(r.players) {
		if !s.in(r, p.Entity) || !s.in(r, e) || p.Dead() || p.Mode != Survival && p.Mode != Adventure || between(p.Body.Pos, e.Body.Pos) > elderReach*elderReach {
			continue
		}
		if team != "" && team == s.team(p.Entity) {
			continue
		}
		if x, ok := p.effect(s.known.fatigue); ok && x.Level >= elderLevel && !lasts(elderCurseSpare, x.Ticks) {
			continue
		}
		if !s.env.Listener.Cursing(e, p) || !s.in(r, p.Entity) || p.Dead() {
			continue
		}
		if s.AddEffect(p.Entity, Effect{ID: s.known.fatigue, Level: elderLevel, Ticks: elderLasts, Flags: Visible | Icon}, ByHit, e) {
			p.send(&out.Event{Code: elderAppears, Value: 1})
		}
	}
}
