package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// netherRoots takes the legs of somebody away, but not its will.
func (b *lab) netherRoots(m *Mob) { m.SetBase(b.known.speed, 0) }

// TestHoglinsInLoveByThrees has one in love whose mate cannot come to it, and another one that courts it all the same.
func TestHoglinsInLoveByThrees(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		places := []float64{-5, 0, 6} // the first one cannot move, the middle one courts it, and the last one the middle one
		for _, order := range [][]int{{0, 1, 2}, {1, 0, 2}, {2, 1, 0}} {
			b.blocks.Fill(-7, 64, -2, -3, 65, 2, "stone")
			b.blocks.Fill(-6, 64, -1, -4, 65, 1, "air")
			for _, i := range order {
				_, m := b.put("hoglin", places[i]+0.5, 64, 0.5)
				if m.Love = inLove; i == 0 {
					b.netherRoots(m)
				}
			}
			if after := b.until(fmt.Sprint("a young one is born, order ", order), 200, func() bool { return len(b.of("hoglin")) == 4 }); after < hoglinCourting-2 {
				t.Errorf("order %v: a young one is born after %d ticks", order, after)
			}
			b.clearNether()
		}
		b.blocks.Fill(-7, 64, -2, -3, 65, 2, "air")
		for _, still := range []int{0, 1} {
			for i := range 2 {
				_, m := b.put("hoglin", float64(i)*4+0.5, 64, 0.5)
				m.Love, m.Still = inLove, i == still
			}
			b.until(fmt.Sprintf("a young one is born, number %d has no will", still), 200, func() bool { return len(b.of("hoglin")) == 3 })
			b.clearNether()
		}
	})
}

// TestHoglinsCourt checks when two in love begin, and which of them counts the time.
func TestHoglinsCourt(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		o, x := b.put("hoglin", 3.5, 64, 0.5)
		first, other := m.Nature.(*Hoglin), x.Nature.(*Hoglin)
		m.Love, x.Love = inLove, inLove
		first.awake, first.looks, other.awake, other.looks = true, [2]int32{12, 12}, true, [2]int32{6, 6}
		b.pass(5)
		equal(t, "mates before their first look", [2]entity.ID{m.mind.mate, x.mind.mate}, [2]entity.ID{})
		b.pass(5)
		equal(t, "mates after the look of one", [2]entity.ID{m.mind.mate, x.mind.mate}, [2]entity.ID{0, e.ID})
		b.pass(5)
		equal(t, "mates after both looks", [2]entity.ID{m.mind.mate, x.mind.mate}, [2]entity.ID{o.ID, e.ID})
		hoglinBears(b.Entities, e, m, &deed{other: o.ID})
		equal(t, "hoglins when the later one has counted", len(b.of("hoglin")), 2)
		hoglinBears(b.Entities, o, x, &deed{other: e.ID})
		equal(t, "hoglins when the first one has", len(b.of("hoglin")), 3)
	})
}

// netherAsked is a listener that notes who takes aim at whom and why. It objects when it is told to.
type netherAsked struct {
	Quiet
	refuses bool
	list    []string
}

func (x *netherAsked) Targeting(e *entity.Entity, to **entity.Entity, why Aim) bool {
	x.list = append(x.list, fmt.Sprint(e.ID, " ", why))
	return !x.refuses || *to == nil
}

func (x *netherAsked) take() (list []string) {
	list, x.list = x.list, nil
	return list
}

// TestHoglinsAskOnce counts what plugins hear of a herd of which one is struck.
func TestHoglinsAskOnce(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		heard := &netherAsked{}
		b.env.Listener = heard
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		herd := func() (e, o *entity.Entity) {
			e, m := b.put("hoglin", 0.5, 64, 0.5)
			o, x := b.put("hoglin", 6.5, 64, 0.5)
			b.netherRoots(m)
			b.netherRoots(x)
			b.pass(2)
			return e, o
		}
		want := func(what string, list ...string) {
			t.Helper()
			if got := heard.take(); !slices.Equal(got, list) {
				t.Errorf("%s: %v, want %v", what, got, list)
			}
		}
		e, o := herd()
		own, others := fmt.Sprint(e.ID, " ", AtAttacker), fmt.Sprint(o.ID, " ", ForOthers)
		b.netherHits(foe, e, 1)
		want("the first blow", own, others)
		for range 3 {
			b.pass(5)
			b.netherHits(foe, e, 1)
		}
		b.pass(5)
		want("more of them")
		equal(t, "targets", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{foe.ID, foe.ID})

		b.exit(e, entity.Discarded)
		b.exit(o, entity.Discarded)
		heard.refuses = true
		e, o = herd()
		own, others = fmt.Sprint(e.ID, " ", AtAttacker), fmt.Sprint(o.ID, " ", ForOthers)
		b.netherHits(foe, e, 1)
		b.pass(2 * brainLooks)
		want("a blow that plugins forgive", own, others)
		equal(t, "targets then", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{})
	})
}

// TestHoglinHerdAtAFungus strikes one of two while it, or the other one, shuns a fungus. That one answers no blow, but it calls for help.
func TestHoglinHerdAtAFungus(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newNether(t, version, 3)
			heard := &netherAsked{}
			b.env.Listener = heard
			foe, f := b.put("cow", 0.5, 64, 4.5)
			f.Still = true
			for _, at := range []int32{3, -15} {
				b.place(at, 64, 0, at, 64, 0, "warped_fungus")
				e, m := b.put("hoglin", 0.5, 64, 0.5)
				o, x := b.put("hoglin", -11.5, 64, 0.5)
				b.netherRoots(m)
				b.netherRoots(x)
				answers, why, shuns := o, ForOthers, e
				if at < 0 {
					answers, why, shuns = e, AtAttacker, o
				}
				b.pass(brainLooks + 2)
				equal(t, "it has seen the fungus", shuns.Logic.(*Mob).Nature.(*Hoglin).calm > 0, true)
				b.audience.near = nil
				heard.take()
				for range 3 {
					b.netherHits(foe, e, 1)
					b.pass(5)
				}
				equal(t, "target of the one beside it", TargetOf(shuns), entity.ID(0))
				equal(t, "target of the other one", TargetOf(answers), foe.ID)
				equal(t, "calls", b.netherHeard("entity.hoglin.angry"), 1)
				equal(t, "what plugins hear", fmt.Sprint(heard.take()), fmt.Sprintf("[%d %s]", answers.ID, why))
				b.place(at, 64, 0, at, 64, 0, "air")
				b.pass(hoglinCalm + brainLooks)
				equal(t, "target without the fungus", TargetOf(shuns), entity.ID(0))
				b.netherHits(foe, e, 1)
				equal(t, "target after one more blow", TargetOf(shuns), foe.ID)
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		})
	}
}

// TestHoglinsTurnBack strikes one of two while it, or the other one, runs away.
func TestHoglinsTurnBack(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		heard := &netherAsked{}
		b.env.Listener = heard
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		for _, refuses := range []bool{false, true} {
			e, m := b.put("hoglin", 0.5, 64, 0.5)
			o, x := b.put("hoglin", 6.5, 64, 0.5)
			b.netherRoots(m)
			b.netherRoots(x)
			first, other := m.Nature.(*Hoglin), x.Nature.(*Hoglin)
			first.runs = 300
			b.pass(2)
			b.audience.near = nil
			b.netherHits(foe, e, 1)
			b.pass(5)
			equal(t, "targets when the struck one runs", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{})
			first.runs, other.runs, heard.refuses = 0, 300, refuses
			b.pass(2)
			heard.take()
			b.audience.near = nil
			b.netherHits(foe, e, 1)
			b.pass(5)
			want, calls := foe.ID, 2
			if refuses {
				want, calls = 0, 0
			}
			equal(t, "targets when the other one runs", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{want, want})
			equal(t, "it still runs", other.runs > 0, refuses)
			equal(t, "calls", b.netherHeard("entity.hoglin.angry"), calls)
			equal(t, "what plugins hear", fmt.Sprint(heard.take()), fmt.Sprintf("[%d %s %d %s]", e.ID, AtAttacker, o.ID, ForOthers))
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestHoglinHerdGoesBySight has a mate behind a wall, and one that sees the struck one be struck again. Those without a will count as well when
// they are outnumbered.
func TestHoglinHerdGoesBySight(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		b.blocks.Fill(3, 64, -9, 3, 68, 9, "stone")
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		o, x := b.put("hoglin", 6.5, 64, 0.5)
		b.netherRoots(m)
		b.netherRoots(x)
		b.netherHits(foe, e, 1)
		b.pass(5)
		equal(t, "targets with a wall between them", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{foe.ID, 0})
		b.blocks.Fill(3, 64, -9, 3, 68, 9, "air")
		b.netherHits(foe, e, 1)
		b.pass(100)
		b.netherHits(foe, e, 1)
		b.pass(netherAnswers - 5)
		equal(t, "targets after two more blows", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{foe.ID, foe.ID})
		b.pass(10)
		equal(t, "targets when it is over", [2]entity.ID{TargetOf(e), TargetOf(o)}, [2]entity.ID{})
		b.exit(e, entity.Discarded)
		b.exit(o, entity.Discarded)

		e, m = b.put("hoglin", 0.5, 64, 0.5)
		for i := range 2 {
			_, p, _ := b.netherPiglin(float64(i)*2-0.5, -3.5)
			p.Still = true
		}
		piglin := b.of("piglin")[0]
		hoglinHasStruck(b.Entities, e, m, &deed{other: piglin.ID})
		equal(t, "it runs from two", m.Nature.(*Hoglin).runs > 0, true)
		m.Nature.(*Hoglin).runs = 0
		b.blocks.Fill(-9, 64, -2, 9, 68, -2, "stone")
		hoglinHasStruck(b.Entities, e, m, &deed{other: piglin.ID})
		equal(t, "it runs from two behind a wall", m.Nature.(*Hoglin).runs > 0, false)
	})
}

// netherGlances counts how often somebody looks out of the block where its eyes are.
type netherGlances struct {
	world.Blocks
	eyes geom.BlockPos
	n    int
}

func (x *netherGlances) Get(p geom.BlockPos) (registry.State, bool) {
	if p == x.eyes {
		x.n++
	}
	return x.Blocks.Get(p)
}

// TestHoglinsLookOnlyWhereItMatters has a herd in which everybody calls all others with each blow.
func TestHoglinsLookOnlyWhereItMatters(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		const mates = 8
		foe, f := b.put("cow", 0.5, 64, 6.5)
		f.Still = true
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		b.netherRoots(m)
		var herd []*entity.Entity
		for i := range mates {
			o, x := b.put("hoglin", float64(i)*2-7.5, 64, -3.5)
			b.netherRoots(x)
			herd = append(herd, o)
		}
		b.pass(2)
		r := b.roomOf(e)
		eyes := e.Body.Pos
		eyes.Y += float64(b.eye(e))
		look := &netherGlances{Blocks: r.space.Blocks, eyes: blockAt(eyes)}
		r.space.Blocks = look
		count := func(what string, want int, does func()) {
			t.Helper()
			look.n = 0
			does()
			equal(t, "looks "+what, look.n, want)
		}
		calls := func() { b.hoglinsJoin(r, e, foe) }
		all := func(does func(m *Mob)) {
			for _, o := range herd {
				does(o.Logic.(*Mob))
			}
		}
		all(func(m *Mob) { m.Nature.(*Hoglin).calm = hoglinCalm })
		count("for those at a fungus", 0, calls)
		all(func(m *Mob) { m.Nature.(*Hoglin).calm = 0 })
		count("for those that come", mates, calls)
		count("for those that have come", 0, calls)
		closer, c := b.put("cow", 0.5, 64, -5.5)
		c.Still = true
		all(func(m *Mob) { m.mind.target = closer.ID })
		count("for those with a closer foe", 0, calls)
		_, p, _ := b.netherPiglin(0.5, 3.5)
		p.Still = true
		count("at a single piglin", 1, func() { equal(t, "outnumbered by one", b.hoglinOutnumbered(r, e), false) })
		for i := range 2 {
			_, p, _ := b.netherPiglin(float64(i)*2+2.5, 3.5)
			p.Still = true
		}
		count("at three piglins and as many as needed of its own", 3+2, func() { equal(t, "outnumbered by three", b.hoglinOutnumbered(r, e), false) })
	})
}

// TestNetherWithoutGoals takes goals away, as plugins do.
func TestNetherWithoutGoals(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 5.5)
		for _, name := range []string{"piglin", "piglin_brute", "hoglin", "zoglin", "zombie"} {
			for what, takes := range map[string]func(e *entity.Entity){
				"nothing": func(*entity.Entity) {}, "aims": func(e *entity.Entity) { b.Mute(e, Aims, false) }, "all goals": func(e *entity.Entity) { b.Mute(e, 0, true) },
				"all hunts": func(e *entity.Entity) { b.Take(e, "", true, true) }, "goals by name": func(e *entity.Entity) {
					b.Take(e, "nearest_attackable", true, true)
				},
			} {
				e, m := b.put(name, 0.5, 64, 0.5)
				b.netherRoots(m)
				takes(e)
				hunts := 0
				for range 100 {
					b.pass(1)
					hunts += int(switched(m.mind.target != 0))
				}
				if hunts > 0 != (what == "nothing") {
					t.Errorf("a %s without %s hunts in %d of 100 ticks", name, what, hunts)
				}
				if what == "aims" {
					b.netherHits(p.Entity, e, 1)
					b.pass(5)
					equal(t, name+" strikes back", m.mind.target, entity.ID(0))
				}
				b.clearNether()
			}
		}
		b.exit(p.Entity, entity.Unloaded)
		for range 30 {
			e, m, x := b.netherPiglin(0.5, 0.5)
			b.Mute(e, 0, true)
			m.Gear[OffHand], x.admires = b.stack("gold_ingot", 1), 5
			b.pass(20)
			equal(t, "place of a piglin that has paid", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.clearNether()
		}
	})
}

// netherEar is a plugin that hears of every target, and may do something then.
type netherEar struct {
	Quiet
	heard int
	does  func(e *entity.Entity, why Aim)
}

func (x *netherEar) Targeting(e *entity.Entity, _ **entity.Entity, why Aim) bool {
	if x.heard++; x.does != nil {
		x.does(e, why)
	}
	return true
}

// Whom nobody may attack does not stir up a herd.
func TestHoglinsIgnoreWhomTheyMayNotAttack(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		ear := &netherEar{}
		b.env.Listener = ear
		for i := range 3 {
			b.put("hoglin", 0.5+float64(i)*2, 64, 0.5)
		}
		b.pass(30)
		p, _ := b.join("Anna", 0.5, 64, 4.5)
		b.SetMode(p, Creative)
		cow, m := b.put("cow", 4.5, 64, 4.5)
		m.Still, m.Invulnerable = true, true
		ear.heard = 0
		for _, by := range []*entity.Entity{p.Entity, cow} {
			b.Hurt(b.of("hoglin")[0], Source{Type: b.Damage(mobAttack).Type, By: by, Direct: by}, 1)
			b.pass(12)
		}
		equal(t, "targets that plugins hear of", ear.heard, 0)
	})
}

// A hoglin on a lead does not strike back at somebody who is far from the holder.
func TestStruckHoglinOnALead(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"hoglin", "zoglin"} {
			p, _ := b.join("Anna", 0.5, 64, 4.5)
			b.SetMode(p, Creative)
			e, m := b.put(name, 0.5, 64, 0.5)
			b.Lead(e, p.Entity)
			foe, l := b.put("creeper", 0.5, 64, -5.5)
			l.Still = true
			b.pass(2)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: foe, Direct: foe}, 1)
			after := 0
			for range 100 {
				if b.pass(1); m.mind.target == foe.ID {
					after++
				}
			}
			equal(t, name+" is after somebody far from its holder", after, 0)
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// Zoglins care for no stand that is a marker, invisible or cannot be hurt, and find the player behind it.
func TestZoglinsPassDecorations(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, tags := range [][]any{{"Invulnerable", int8(1)}, {"Marker", int8(1)}, {"Invisible", int8(1)}} {
			stand, _ := b.stand(t, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, tags...)
			e, m := b.put("zoglin", 0.5, 64, 0.5)
			p, _ := b.join("Anna", 0.5, 64, 9.5)
			b.until("it is after the player", 60, func() bool { return m.mind.target == p.ID })
			equal(t, "is after the stand", m.mind.target == stand.ID, false)
			b.exit(e, entity.Discarded)
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// A plugin kills a piglin that forgets its target over an ingot. The ingot falls down with all that it had.
func TestIngotsOfKilledPiglinsStay(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		ear := &netherEar{}
		ear.does = func(e *entity.Entity, why Aim) {
			if why == Forgotten {
				b.Hurt(e, b.Damage("minecraft:generic"), 1000)
			}
		}
		b.env.Listener = ear
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _, _ := b.netherPiglin(0.5, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(2)
		b.hold(p, "gold_ingot", 3)
		b.Interact(p, e, Touch{})
		b.pass(3)
		equal(t, "ingots", p.Inventory.Get(p.Held).Count+b.dropped()["minecraft:gold_ingot"], int32(3))
	})
}

// TestHoglinsCourtInPeace: on the official servers two that have chosen each other aim at a player only after the young one is born.
func TestHoglinsCourtInPeace(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40.5)
		_, m := b.put("hoglin", 0.5, 64, 0.5)
		_, x := b.put("hoglin", 6.5, 64, 0.5)
		m.Love, x.Love = inLove, inLove
		b.until("they choose each other", 30, func() bool { return m.mind.mate != 0 && x.mind.mate != 0 })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 5.5}})
		b.until("a young one is born", 200, func() bool {
			if m.Love > 0 && (m.mind.target != 0 || x.mind.target != 0) {
				t.Fatal("they hunt before that")
			}
			return m.Love == 0
		})
		b.until("they hunt after that", 60, func() bool { return m.mind.target == p.ID && x.mind.target == p.ID })
	})
}
