package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	hoglinBabies       = 0.2
	hoglinWorth        = 5
	hoglinBabyWorth    = 3
	hoglinPause        = 41 // ticks from one hit to the next
	hoglinBabyPause    = 16
	hoglinBabyBlow     = 0.5
	hoglinRepelled     = 8 // blocks
	hoglinFar          = 15.0
	hoglinShy          = 8.0 // blocks to a piglin
	hoglinCourting     = 60  // ticks that two in love stay together until their young is born, at least
	hoglinCourtingMore = 50  // more of them, at random
	hoglinCalm         = 201 // ticks without a hunt after it has found something that it cannot stand

	hoglinPushLeast, hoglinPushMore = 0.2, 0.5 // blocks per tick for each point of attack knockback
	hoglinLift                      = 0.5
)

// Hoglin is what only hoglins have.
type Hoglin struct {
	netherExile
	netherBrain
	netherFlight
	hoglinTusks
	CannotBeHunted bool
	repelled       bool // something it cannot stand is close by
	dreads         geom.BlockPos
	piglin         entity.ID // the closest grown one that it saw in its last look, 0 for none
	calm           int32     // ticks in which it hunts nobody because of that
	courts         uint64    // the tick in which it chose whom it courts
}

// hoglinTusks counts the pause between two hits of hoglins and zoglins. Natures embed it.
type hoglinTusks struct{ pause int32 }

func hoglins(lore *netherLore) *species {
	k := animal("hoglin", 1.3, 1, 0.6, "minecraft:hoglin_food")
	k.hunts = netherTold()
	k.goals = []goal{
		netherFlees(1, 1.3), netherShuns(1, func(t *thought) (geom.BlockPos, bool) {
			x := t.m.Nature.(*Hoglin)
			return x.dreads, x.repelled
		}),
		hoglinCourts(2, 0.6), netherClosesIn(3, strikePause, nil), hoglinFollows(4), hoglinShies(5, 0.4), netherRoams(6, 0.4), netherWatches(7, false),
	}
	k.grazes, k.prowls = false, true
	k.nature = func() nature { return &Hoglin{} }
	k.act = func(t *thought) {
		x := t.m.Nature.(*Hoglin)
		x.strays(t, "minecraft:zoglin")
		x.runs = max(x.runs-1, 0)
		if at := t.m.mind.target; x.strikes(t, at) && !t.m.Baby() {
			t.plan(deed{do: hoglinHasStruck, other: at})
		}
		t.netherChanges()
	}
	k.hit = hoglinFlings
	k.hooks = hooks{
		spawns: netherGround(netherAnyLight), blow: hoglinBlow, wounded: hoglinWounded, uses: hoglinUses, wilful: true, flings: true,
		spares: func(t *thought, o *entity.Entity) bool { return t.m.Nature.(*Hoglin).runs > 0 || t.hoglinLedBy(o) },
		born:   func(s *Entities, e *entity.Entity, _ *Mob, _ *birth) { s.litter(e, hoglinBabies) },
		pays: func(_ *Entities, m *Mob) int32 {
			if m.Baby() {
				return hoglinBabyWorth
			}
			return hoglinWorth
		},
		picks: func(t *thought) { hoglinPicks(t, lore) },
		sound: netherVoice("hoglin", func(m *Mob) string {
			if x := m.Nature.(*Hoglin); x.runs > 0 || x.away > 0 || x.repelled {
				return "retreat"
			}
			return netherMood(m)
		}, "ambient", "angry", "retreat", "attack", "hurt", "death", "converted_to_zombified"),
	}
	return k
}

// hoglinPicks chooses whom a hoglin hunts: who has struck it, or the closest player that it saw in its last look. It lets go of anybody
// and rests from hunts for a while when it finds something close by that it cannot stand. Until its young one is born it looks for nobody.
func hoglinPicks(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Hoglin)
	around, apart := x.wakes(t)
	if around {
		x.near = idOf(t.netherPlayer(nil))
	}
	if apart {
		x.dreads, x.repelled = t.seek(hoglinRepelled, hoglinRepelled, lore.hoglinDreads)
		x.piglin = idOf(t.closest(netherSight, netherSight, func(o *entity.Entity, m *Mob) bool {
			_, piglin := m.Nature.(*Piglin)
			return piglin && !m.Baby() && t.sees(o)
		}))
	}
	if x.calm = max(x.calm-1, 0); x.calm == 0 && x.repelled {
		x.calm = hoglinCalm
	}
	if x.calm > 0 {
		t.m.mind.noted = t.m.blamedAt // it answers no blow then, and not afterwards either
	}
	x.strikesBack(t)
	x.hunts(t, func(t *thought) (*entity.Entity, Aim) {
		if t.m.Nature.(*Hoglin).calm > 0 || t.m.mind.mate != 0 {
			return nil, ""
		}
		return t.known(t.m.Nature.(*Hoglin).near), AtPlayer
	}, func(t *thought) bool { return t.m.Nature.(*Hoglin).calm == 0 })
}

// hoglinCourts is breeds for hoglins, who keep some distance and take their time.
func hoglinCourts(rank int8, pace float64) goal {
	const near = 9
	g := petWhen(breeds(rank, pace), func(t *thought) bool { return t.m.ready() })
	begin, end := g.begin, g.end
	g.end = func(t *thought) {
		t.m.mind.mate = 0
		end(t)
	}
	g.begin = func(t *thought) bool {
		x := t.m.Nature.(*Hoglin)
		if !x.began || x.lag > 0 || !begin(t) {
			return false
		}
		x.courts = t.w.s.clock
		t.m.mind.courting = (hoglinCourting + t.m.mind.dice.below(hoglinCourtingMore)) / 2 // it runs in every second tick
		return true
	}
	g.run = func(t *thought) {
		o, _ := t.mob(t.m.mind.mate)
		t.lookAtEntity(o, headTurn)
		if a, b := blockAt(o.Body.Pos), blockAt(t.b.Pos); max(a.X-b.X, b.X-a.X)+max(a.Y-b.Y, b.Y-a.Y)+max(a.Z-b.Z, b.Z-a.Z) <= netherJoins {
			t.halt() // both of them walk
		} else if t.b.OnGround {
			t.chase(o, pace, netherJoins)
		}
		if t.m.mind.courting--; t.m.mind.courting <= 0 && between(o.Body.Pos, t.b.Pos) < near {
			t.plan(deed{do: hoglinBears, other: o.ID})
		}
	}
	return g
}

// hoglinBears lets a young one be born when one of two in love has waited long enough. Of two who court each other the one counts who began.
func hoglinBears(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o, ok := entityLogic[*Mob](s.roomOf(e).ents.ByID(d.other)); ok && o.mind.mate == e.ID && !o.Still {
		if x, y := m.Nature.(*Hoglin), o.Nature.(*Hoglin); y.courts < x.courts || y.courts == x.courts && d.other < e.ID {
			return
		}
	}
	givesBirth(s, e, m, d)
}

// hoglinShies makes a grown hoglin that stands walk away from a grown piglin nearby. It does not wait for the end of its rest.
func hoglinShies(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Hoglin)
		o := t.w.room.ents.ByID(x.piglin)
		if t.m.Baby() || x.does(t.m) != "" || x.lag > 0 || !alive(o) || between(o.Body.Pos, t.b.Pos) >= hoglinShy*hoglinShy || !t.mayLook() {
			return false
		}
		to, ok := t.place(16, 7, &o.Body.Pos)
		return ok && between(to, o.Body.Pos) >= between(t.b.Pos, o.Body.Pos) && t.netherSetsOut(to, pace, 0)
	}, stay: netherStrolls, end: halts}
}

// hoglinFollows is followsParent for a calf that has nothing better to do.
func hoglinFollows(rank int8) goal {
	g := followsParent(rank, 0.6)
	g.uses = walks
	return g
}

func (x *Hoglin) does(m *Mob) key.Key {
	if x.runs > 0 {
		return busyFleeing
	}
	return netherFights(m)
}

func (x *Hoglin) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	x.CannotBeHunted, _ = c.Bool("CannotBeHunted")
}

func (x *Hoglin) save(_ *Entities, c *nbt.Compound) {
	x.netherExile.save(c)
	note(c, "CannotBeHunted", switched(x.CannotBeHunted), !x.CannotBeHunted)
}

func (x *Hoglin) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Hoglin)
	x.netherExile, x.CannotBeHunted = f.netherExile, f.CannotBeHunted
}

func (x *Hoglin) show(s *Entities, e *entity.Entity) { x.showOf(s, e, "Hoglin") }

// hoglinLedBy reports whether somebody out of reach holds the lead of a being. It does not go after them.
func (t *thought) hoglinLedBy(o *entity.Entity) bool {
	l := t.w.room.leadOf(t.e)
	return l != nil && l.holder == o && !t.reaches(o)
}

// strikes follows each blow at somebody with what others hear and see of it, and makes the pause longer than usual. It reports
// whether there was one.
func (x *hoglinTusks) strikes(t *thought, at entity.ID) (struck bool) {
	rest := &t.m.mind.rest
	x.pause = max(x.pause-1, 0)
	if struck = x.pause == 0 && *rest == strikePause; struck {
		if x.pause = hoglinPause; t.m.Baby() {
			x.pause = hoglinBabyPause
		}
		t.plan(deed{do: hoglinTosses, other: at})
	}
	if x.pause > 0 {
		*rest = x.pause
	}
	return struck
}

// hoglinTosses comes after a blow. A shield keeps the harm away, but not the fling.
func hoglinTosses(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.emit(e, "START_ATTACKING")
	s.call(e, "attack")
	o := s.roomOf(e).ents.ByID(d.other)
	if p, ok := entityLogic[*Player](o); ok && alive(o) && p.Blocking() && p.pause > 0 && p.pause == p.MostPause() && p.lastHurt == 0 {
		hoglinFlings(s, e, m, o)
	}
}

// hoglinFlings throws somebody into the air.
func hoglinFlings(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
	l := LivingOf(victim)
	if m.Baby() || l == nil {
		return
	}
	force := m.Value(s.known.attackPush) - l.Value(s.known.steadiness)
	x, z := victim.Body.Pos.X-e.Body.Pos.X, victim.Body.Pos.Z-e.Body.Pos.Z
	n := math.Hypot(x, z)
	if force <= 0 || n < boxMargin {
		return
	}
	side := force * (hoglinPushLeast + s.rand.Float64()*hoglinPushMore) / n
	sin, cos := math.Sincos(s.rand.Float64() * 2 * math.Pi) // to any side
	push := geom.Vec3{X: (x*cos - z*sin) * side, Y: force * s.rand.Float64() * hoglinLift, Z: (x*sin + z*cos) * side}
	s.Fling(victim, e, ShovedByHit, force, push)
}

// hoglinBlow is half of the damage of its kind, and up to nearly as much as all of it by chance.
func hoglinBlow(s *Entities, _ *entity.Entity, m *Mob, _ *entity.Entity) float32 {
	if m.Baby() {
		return hoglinBabyBlow
	}
	n := float32(m.Value(s.known.attackDamage))
	return n/2 + float32(s.rand.Int32N(max(int32(min(n, math.MaxInt16)), 1)))
}

func hoglinWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x, by := m.Nature.(*Hoglin), h.By
	if m.Dead() || by == nil || by == e || LivingOf(by) == nil || !alive(by) || by.Type == e.Type {
		return
	}
	if r := s.roomOf(e); m.Baby() {
		x.scatters(s, by)
	} else if x.runs == 0 && r.mayBeHunted(by, false) && !s.Allied(e, by) && !r.netherClings(e, m, by) && s.netherNotices(e, m, by) && s.netherSees(r, e, by) {
		s.calledUpon(e, by, AtAttacker)
		s.hoglinsJoin(r, e, by)
	}
}

func (x *Hoglin) scatters(s *Entities, by *entity.Entity) {
	x.runsFrom(by, netherLeastRun+s.rand.Int32N(netherRunMore), hoglinFar)
	x.anew = true
}

// hoglinHasStruck comes after a blow: the others join, or all of them run when there are more piglins.
func hoglinHasStruck(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if o == nil {
		return
	}
	if s.isPiglin(o) && s.hoglinOutnumbered(r, e) {
		m.Nature.(*Hoglin).scatters(s, o)
		for _, near := range s.hoglinHerd(r, e) {
			near.Logic.(*Mob).Nature.(*Hoglin).scatters(s, o)
		}
		return
	}
	s.hoglinsJoin(r, e, o)
}

// hoglinHerd returns the other grown hoglins that one sees.
func (s *Entities) hoglinHerd(r *room, e *entity.Entity) []*entity.Entity {
	return s.netherGrown(e, func(o *entity.Entity, _ *Mob, _ string) bool { return o.Type == e.Type && s.netherSees(r, e, o) })
}

// hoglinsJoin calls all others that a hoglin sees. Those that are after the same one already go on for longer. It looks only for those that
// would come, because everybody in a herd calls with every blow.
func (s *Entities) hoglinsJoin(r *room, e, foe *entity.Entity) {
	herd := s.netherGrown(e, func(o *entity.Entity, m *Mob, _ string) bool {
		return o.Type == e.Type && r.hoglinHeeds(o, foe) && (m.mind.target == foe.ID || s.netherSees(r, e, o))
	})
	for _, o := range herd {
		if s.in(r, o) && r.hoglinHeeds(o, foe) {
			s.calledUpon(o, foe, ForOthers)
		}
	}
}

// hoglinHeeds reports whether a hoglin goes for somebody whom others point out to it.
func (r *room) hoglinHeeds(e, foe *entity.Entity) bool {
	now := e.Logic.(*Mob).mind.target
	return r.hoglinAnswers(e, foe) && (now == foe.ID || !r.netherPrefers(e, foe, now))
}

// hoglinAnswers reports whether a hoglin goes for somebody because of a blow, which it does not while it knows of something that it cannot
// stand.
func (r *room) hoglinAnswers(e, by *entity.Entity) bool {
	m := e.Logic.(*Mob)
	return m.Nature.(*Hoglin).calm <= 0 && m.netherMay(netherAnswering) && r.mayAnswer(e, by)
}

// hoglinOutnumbered reports whether a hoglin sees more grown piglins than hoglins, with itself.
func (s *Entities) hoglinOutnumbered(r *room, e *entity.Entity) bool {
	var herd []*entity.Entity
	more := -1
	for _, o := range s.netherAlive(r, e, func(o *entity.Entity) bool { return s.isPiglin(o) || o.Type == e.Type }) {
		if o.Type == e.Type {
			herd = append(herd, o)
		} else if s.netherSees(r, e, o) {
			more++
		}
	}
	for _, o := range herd {
		if more <= 0 {
			break
		}
		more -= int(switched(s.netherSees(r, e, o)))
	}
	return more > 0
}

// netherAlive returns the grown beings within 16 blocks that fit, with those that have no will.
func (s *Entities) netherAlive(r *room, e *entity.Entity, fits func(*entity.Entity) bool) (list []*entity.Entity) {
	r.ents.InBox(entity.Grow(e.Body.Box(), netherSight, netherSight, netherSight), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && !m.Dead() && !m.Baby() && fits(o) {
			list = append(list, o)
		}
		return true
	})
	return list
}

// hoglinUses feeds one, which then never vanishes. A grown one that has seen what it cannot stand does not eat.
func hoglinUses(s *Entities, c *click) (done, swings bool) {
	if !c.m.kind.eats(c.st) {
		return false, false
	}
	if !c.m.Baby() && c.m.Nature.(*Hoglin).calm > 0 || !s.feed(c.e, c.m, c.price()) {
		return true, false
	}
	c.m.Stays = true
	return true, true
}
