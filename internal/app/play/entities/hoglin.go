package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	hoglinBabies    = 0.2
	hoglinWorth     = 5
	hoglinBabyWorth = 3
	hoglinPause     = 40 // ticks between two hits
	hoglinBabyPause = 15
	hoglinBabyBlow  = 0.5
	hoglinRepelled  = 7 // blocks

	hoglinPushLeast, hoglinPushMore = 0.2, 0.5 // blocks per tick for each point of attack knockback
	hoglinLift                      = 0.5
)

// Hoglin is what only hoglins have.
type Hoglin struct {
	netherExile
	netherFlight
	hoglinTusks
	CannotBeHunted bool
	repelled       bool // something it cannot stand is close by
}

// hoglinTusks counts the pause between two hits of hoglins and zoglins. Natures embed it.
type hoglinTusks struct{ pause int32 }

func hoglins(lore *netherLore) *species {
	calm := func(t *thought) bool { return !t.m.Nature.(*Hoglin).repelled }
	k := animal("hoglin", 1.3, 1, 0.6, "minecraft:hoglin_food")
	k.hunts = []goal{hoglinStrikesBack(1), huntsPlayers(2, calm)}
	k.goals = []goal{
		netherFlees(1, 1.3), netherShuns(1, 1, hoglinRepelled, hoglinRepelled, &lore.hoglinDreads, func(t *thought, near bool) { t.m.Nature.(*Hoglin).repelled = near }),
		breeds(2, 0.6), fights(3, 1, nil), heels(4, 1), followsParent(4, 0.6), netherRoams(5, 0.4), watches(6, 6), glances(7),
	}
	k.grazes, k.prowls = false, true
	k.nature = func() nature { return &Hoglin{} }
	k.act = func(t *thought) {
		x := t.m.Nature.(*Hoglin)
		x.strays(t, lore.turns, "minecraft:zoglin")
		x.runs = max(x.runs-1, 0)
		if at := t.m.mind.target; x.strikes(t, at, hoglinBabyPause) && !t.m.Baby() {
			t.plan(deed{do: hoglinsJoin, other: at})
		}
	}
	k.hit = hoglinFlings
	k.hooks = hooks{
		spawns: netherGround(netherAnyLight), blow: hoglinBlow, wounded: hoglinWounded, uses: hoglinUses, wilful: true,
		spares: func(t *thought, o *entity.Entity) bool { return t.m.Nature.(*Hoglin).runs > 0 || t.hoglinLedBy(o) },
		born:   func(s *Entities, e *entity.Entity, _ *Mob, _ *birth) { s.litter(e, hoglinBabies) },
		pays: func(_ *Entities, m *Mob) int32 {
			if m.Baby() {
				return hoglinBabyWorth
			}
			return hoglinWorth
		},
		sound: netherVoice("hoglin", func(m *Mob) string {
			if x := m.Nature.(*Hoglin); x.runs > 0 || x.away > 0 {
				return "retreat"
			}
			return netherMood(m)
		}, "ambient", "angry", "retreat", "attack", "hurt", "death", "converted_to_zombified"),
	}
	return k
}

func (x *Hoglin) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	x.CannotBeHunted, _ = c.Bool("CannotBeHunted")
}

func (x *Hoglin) save(_ *Entities, c *nbt.Compound) {
	x.netherExile.save(c)
	note(c, "CannotBeHunted", switched(x.CannotBeHunted), !x.CannotBeHunted)
}

func (x *Hoglin) show(s *Entities, e *entity.Entity) { x.showOf(s, e, "Hoglin") }

// hoglinLedBy reports whether somebody out of reach holds the lead of a being. It does not go after them.
func (t *thought) hoglinLedBy(o *entity.Entity) bool {
	l := t.w.room.leadOf(t.e)
	return l != nil && l.holder == o && !t.reaches(o)
}

// strikes follows each blow at somebody with what others hear and see of it, and makes the pause longer than usual. It reports
// whether there was one.
func (x *hoglinTusks) strikes(t *thought, at entity.ID, young int32) (struck bool) {
	rest := &t.m.mind.rest
	x.pause = max(x.pause-1, 0)
	if struck = x.pause == 0 && *rest == strikePause; struck {
		if x.pause = hoglinPause; t.m.Baby() {
			x.pause = young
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
	push := geom.Vec3{X: x * side, Y: force * s.rand.Float64() * hoglinLift, Z: z * side}
	if push, ok := s.env.Listener.Shoving(victim, e, ShovedByHit, force, push); ok && alive(victim) {
		s.SetVelocity(victim, plus(victim.Body.Vel, push))
	}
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
	if m.Baby() || s.isPiglin(by) && s.hoglinOutnumbered(e) {
		x.runsFrom(by, netherLeastRun+s.rand.Int32N(netherRunMore))
		s.call(e, "retreat")
	}
}

// hoglinStrikesBack makes a hoglin hunt whoever hurt it, when it sees them. Each hit brings all others around, too.
func hoglinStrikesBack(rank int8) goal {
	g := strikesBack(rank, false)
	begin := g.begin
	hit := func(t *thought) bool {
		m := t.m
		o := t.w.room.ents.ByID(m.attacker)
		if o == nil || m.blamedAt == m.mind.noted {
			return false
		}
		if o.Type == t.e.Type || !t.notices(o) || !t.sees(o) {
			m.mind.noted = m.blamedAt
			return false
		}
		return true
	}
	g.begin = func(t *thought) bool {
		if !hit(t) || !begin(t) {
			return false
		}
		t.plan(deed{do: hoglinsJoin, other: t.m.attacker})
		return true
	}
	g.run = func(t *thought) {
		if hit(t) {
			t.m.mind.noted = t.m.blamedAt
			t.plan(deed{do: hoglinsJoin, other: t.m.attacker})
		}
	}
	return g
}

func hoglinsJoin(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r := s.roomOf(e)
	for _, o := range s.netherGrown(e, func(o *entity.Entity, m *Mob, _ string) bool { return o.Type == e.Type && m.mind.target == 0 }) {
		if by := r.ents.ByID(d.other); by != nil && s.in(r, o) {
			s.SetTarget(o, by, ForOthers)
		}
	}
}

// hoglinOutnumbered reports whether there are more grown piglins around than hoglins.
func (s *Entities) hoglinOutnumbered(e *entity.Entity) bool {
	more := -1
	for _, o := range s.netherGrown(e, func(o *entity.Entity, _ *Mob, _ string) bool { return o.Type == e.Type || s.isPiglin(o) }) {
		if o.Type == e.Type {
			more--
		} else {
			more++
		}
	}
	return more > 0
}

// hoglinUses feeds one, which then never vanishes.
func hoglinUses(s *Entities, c *click) (done, swings bool) {
	if !c.m.kind.eats(c.st) {
		return false, false
	}
	if !s.feed(c.e, c.m, c.price()) {
		return true, false
	}
	c.m.Stays = true
	return true, true
}
