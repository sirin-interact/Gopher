package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// aimJudge hears why beings hunt and follow somebody, and refuses what it is told to.
type aimJudge struct {
	Quiet
	heard  []Aim
	refuse []Aim
	other  *entity.Entity
	hunted entity.ID // by whoever it has heard of last
}

func (*aimJudge) Wants() Frequent { return Lures }

func (x *aimJudge) Targeting(e *entity.Entity, to **entity.Entity, why Aim) bool {
	x.heard, x.hunted = append(x.heard, why), TargetOf(e)
	if x.other != nil {
		*to = x.other
	}
	return !slices.Contains(x.refuse, why)
}

func (x *aimJudge) count(why Aim) (n int) {
	for _, have := range x.heard {
		if have == why {
			n++
		}
	}
	return n
}

// TestLostTargetsHaveAReason has the reasons that Paper gives in both versions.
func TestLostTargetsHaveAReason(t *testing.T) {
	for _, v := range []string{"1.21.11", "26.4.1"} {
		for _, being := range []string{"zombie", "piglin"} {
			t.Run(v+" "+being, func(t *testing.T) {
				b := newPackLab(t, v, &testSky{})
				x := &aimJudge{}
				b.env.Listener = x
				b.place(-32, 63, -32, 32, 63, 32, "stone")
				nether := b.addLevel("minecraft:the_nether", 1)
				died, barred, away, far := TargetBarred, TargetBarred, TargetElsewhere, TargetBarred
				if being == "zombie" {
					if died, away, far = TargetDied, Forgotten, Forgotten; v == "1.21.11" {
						died, barred = Forgotten, Forgotten
					}
				}
				for _, c := range []struct {
					name string
					why  Aim
					do   func(p *Player)
				}{
					{"creative", barred, func(p *Player) { b.SetMode(p, Creative) }},
					{"spectator", barred, func(p *Player) { b.SetMode(p, Spectator) }},
					{"dead", died, func(p *Player) { p.Health, p.DeadFor = 0, 1 }},
					{"far", far, func(p *Player) { p.Body.Pos.X = 90 }},
					{"elsewhere", away, func(p *Player) { b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{Y: 70}}) }},
					{"gone", died, func(p *Player) { b.Leave(p) }},
				} {
					p, _ := b.join("Anna", 6.5, 64, 0.5)
					e, m := b.put(being, 0.5, 64, 0.5)
					m.Stays = true
					b.until("a target", 400, func() bool { return m.mind.target == p.ID })
					x.heard = nil
					c.do(p)
					b.until("no target any more", 400, func() bool { return m.mind.target == 0 })
					if len(x.heard) == 0 || x.heard[0] != c.why {
						t.Errorf("%s: heard %v, not %s", c.name, x.heard, c.why)
					}
					if seen := x.hunted == p.ID; seen != (v == "1.21.11" || c.why == Forgotten || c.why == TargetElsewhere || c.name == "far") {
						t.Errorf("%s: whoever hears of it sees the target: %t", c.name, seen)
					}
					b.exit(e, entity.Discarded)
					if c.name != "gone" {
						b.Leave(p)
					}
				}
			})
		}
	}
}

// TestRefusedToForgetATarget: on Paper a being then keeps its target until it may not hunt that one any more, and asks nobody again.
func TestRefusedToForgetATarget(t *testing.T) {
	for _, redirects := range []bool{false, true} {
		x := &aimJudge{}
		b := newMeadow(t, func(e *Env) { e.Listener = x })
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		other, _ := b.join("Ben", -40, 64, 0.5)
		_, m := b.put("zombie", 0.5, 64, 0.5)
		m.Stays = true
		b.until("a target", 400, func() bool { return m.mind.target == p.ID })
		kept := p
		if x.heard, x.refuse = nil, []Aim{Forgotten}; redirects {
			x.refuse, x.other, kept = nil, other.Entity, other
		}
		p.Body.Pos.X = 90 // out of its sight
		b.until("a question", 40, func() bool { return len(x.heard) > 0 })
		if x.other = nil; redirects {
			other.Body.Pos.X = -90
		}
		b.pass(100)
		equal(t, "target", m.mind.target, kept.ID)
		equal(t, "questions", x.count(Forgotten), 1)
		x.refuse = []Aim{Forgotten, TargetBarred}
		b.SetMode(kept, Creative)
		b.pass(5)
		equal(t, "target that nobody may hunt", m.mind.target, 0)
		equal(t, "questions", len(x.heard), 2)
	}
}

func TestFoodAsksForATarget(t *testing.T) {
	for _, c := range []struct {
		being, food string
		every       int32 // ticks between two questions, as on Paper
	}{
		{"cow", "wheat", 2}, {"pig", "carrot", 2}, {"pig", "carrot_on_a_stick", 2}, {"ocelot", "cod", 2}, {"happy_ghast", "snowball", 2}, {"sulfur_cube", "iron_block", 2},
		{"goat", "wheat", 20}, {"camel", "cactus", 20}, {"frog", "slime_ball", 20}, {"armadillo", "spider_eye", 20},
	} {
		t.Run(c.being+" "+c.food, func(t *testing.T) {
			x := &aimJudge{}
			b := newPackLab(t, "26.4.1", &testSky{})
			b.env.Listener, b.Entities.hears = x, Lures
			b.place(-32, 63, -32, 32, 63, 32, "stone")
			p, _ := b.join("Anna", 7.5, 64, 0.5)
			other, _ := b.join("Ben", 0.5, 64, 6.5)
			b.hold(p, c.food, 1)
			comes := func(to *entity.Entity) bool {
				e, m := b.put(c.being, 0.5, 64, 0.5)
				m.Stays = true
				b.pass(22)
				x.heard = nil
				b.pass(100)
				if n := int32(x.count(AtFood)); n < 80/c.every || n > 100/c.every+1 {
					t.Errorf("%d questions in 100 ticks", n)
				}
				b.exit(e, entity.Discarded)
				return m.mind.feeder == to.ID
			}
			equal(t, "comes", comes(p.Entity), true)
			x.other = other.Entity
			equal(t, "comes to whom somebody names", comes(other.Entity), true)

			x.other, x.refuse = nil, []Aim{AtFood}
			e, m := b.put(c.being, 0.5, 64, 0.5)
			for range 40 {
				if b.pass(1); m.mind.feeder != 0 {
					t.Fatal("it follows although somebody objects")
				}
			}
			x.refuse = nil
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.until("follows as soon as nobody objects", int(2*c.every+2), func() bool { return m.mind.feeder == p.ID })
			x.heard, x.refuse = nil, []Aim{AtFood}
			b.pass(int(c.every) + 4)
			equal(t, "follows somebody against whom somebody objects later", m.mind.feeder, 0)

			x.heard, x.refuse, b.Entities.hears = nil, nil, 0
			b.pass(50)
			equal(t, "questions while nobody listens", len(x.heard), 0)
		})
	}
}

// TestTargetsForgottenOnTheWay: nobody hears of the target of a being that goes to another level itself, but bees tell of theirs.
func TestTargetsForgottenOnTheWay(t *testing.T) {
	x := &aimJudge{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	b.place(-32, 63, -32, 32, 63, 32, "stone")
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	nether := b.addLevel("minecraft:the_nether", 1)
	other, _ := b.join("Ben", 10.5, 64, 0.5)
	b.Move(other.Entity, Place{Level: nether, Pos: geom.Vec3{X: 60, Y: 64}})
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.until("a target", 400, func() bool { return m.mind.target == p.ID })
	x.heard = nil
	e = b.Move(e, Place{Level: nether, Pos: geom.Vec3{Y: 64}})
	b.pass(10)
	equal(t, "target", TargetOf(e), 0)
	equal(t, "questions", len(x.heard), 0)

	e, m = b.put("bee", 0.5, 66, 0.5)
	b.SetTarget(e, p.Entity, AimByPlugin)
	x.heard = nil
	beeCalms(b.Entities, e, m, &deed{})
	equal(t, "target of a bee that calms down", TargetOf(e), 0)
	equal(t, "heard", slices.Equal(x.heard, []Aim{Forgotten}), true)
}

// aimMeddler does something to a being while it is asked about.
type aimMeddler struct {
	aimJudge
	why  Aim
	does func(e *entity.Entity, to **entity.Entity) bool
}

func (x *aimMeddler) Targeting(e *entity.Entity, to **entity.Entity, why Aim) bool {
	if does := x.does; does != nil && why == x.why {
		x.does = nil
		return does(e, to)
	}
	return true
}

func TestMeddlingWithTargets(t *testing.T) {
	for _, c := range []struct {
		being string
		why   Aim
	}{{"cow", AtFood}, {"ocelot", AtFood}, {"camel", AtFood}, {"sulfur_cube", AtFood}, {"zombie", AtPlayer}, {"zombie", Forgotten}, {"piglin", TargetBarred}, {"hoglin", TargetElsewhere}} {
		t.Run(c.being+" "+string(c.why), func(t *testing.T) {
			b, x := newPackLab(t, "26.4.1", &testSky{}), &aimMeddler{why: c.why}
			b.env.Listener, b.Entities.hears = x, Lures
			b.place(-32, 63, -32, 32, 63, 32, "stone")
			nether := b.addLevel("minecraft:the_nether", 1)
			for what, does := range map[string]struct {
				left int
				do   func(e *entity.Entity)
			}{
				"kills it": {0, func(e *entity.Entity) { b.SetHealth(e, 0) }}, "removes it": {0, b.Vanish},
				"sends it away":        {1, func(e *entity.Entity) { b.Move(e, Place{Level: nether, Pos: geom.Vec3{Y: 70}}) }},
				"sets another target":  {1, func(e *entity.Entity) { b.SetTarget(e, b.only("IronGolem"), AimByPlugin) }},
				"takes its goals away": {1, func(e *entity.Entity) { b.Take(e, "", true, true) }},
				"gives it no will":     {1, func(e *entity.Entity) { e.Logic.(*Mob).Still = true }},
			} {
				for _, refuses := range []bool{false, true} {
					p, _ := b.join("Anna", 7.5, 64, 0.5)
					b.hold(p, map[string]string{"cow": "wheat", "ocelot": "cod", "camel": "cactus", "sulfur_cube": "iron_block"}[c.being]+map[bool]string{true: "stick"}[c.why != AtFood], 1)
					golem, gm := b.put("iron_golem", -20.5, 64, 0.5)
					gm.Still, gm.Invulnerable = true, true
					_, m := b.put(c.being, 0.5, 64, 0.5)
					m.Stays = true
					x.does = func(e *entity.Entity, to **entity.Entity) bool {
						does.do(e)
						*to = golem
						return !refuses
					}
					if c.why != AtFood && c.why != AtPlayer {
						b.until("a target", 400, func() bool { return m.mind.target == p.ID })
						switch c.why {
						case Forgotten:
							p.Body.Pos.X = 90
						case TargetBarred:
							b.SetMode(p, Creative)
						case TargetElsewhere:
							b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: 20, Y: 70}})
						}
					}
					b.until("a question", 400, func() bool { return x.does == nil })
					b.pass(60)
					left := does.left
					if what == "kills it" && c.being == "sulfur_cube" {
						left = sulfurParts
					}
					equal(t, what+": how many there are", b.everywhere(c.being), left)
					b.Leave(p)
					for _, r := range b.rooms {
						for _, o := range slices.Collect(r.ents.All()) {
							b.exit(o, entity.Discarded)
						}
					}
				}
			}
		})
	}
}

// TestTargetsWithoutHunting: a plugin takes the goals away that look for targets, and chooses one itself.
func TestTargetsWithoutHunting(t *testing.T) {
	x := &aimJudge{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	z, m := b.put("zombie", 0.5, 64, 0.5)
	b.Take(z, "", true, true)
	b.pass(50)
	equal(t, "target of its own", TargetOf(z), 0)
	health := p.Health
	equal(t, "may hunt", b.SetTarget(z, p.Entity, AimByPlugin), true)
	b.until("a hit", 200, func() bool { return p.Health < health })
	equal(t, "target", m.mind.target, p.ID)
	x.heard = nil
	b.SetMode(p, Creative)
	b.pass(3)
	equal(t, "target that nobody may hunt", m.mind.target, 0)
	equal(t, "questions", len(x.heard), 1)
}
