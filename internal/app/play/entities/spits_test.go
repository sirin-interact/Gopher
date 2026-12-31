package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestLlamasHurryOnALead walks away with a llama on a lead.
func TestLlamasHurryOnALead(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("llama", 2.5, 64, 0.5)
	m.SetBase(b.known.speed, 0.175)
	b.Lead(e, p.Entity)
	b.pass(2)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -2.5, Y: 64, Z: 0.5}}) // so near that the lead does not pull
	fastest, at := 0.0, e.Body.Pos
	for range 12 {
		b.pass(1)
		fastest = max(fastest, math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z))
		at = e.Body.Pos
	}
	if fastest < 0.2 {
		t.Errorf("%.3f blocks per tick, want 0.27", fastest)
	}
}

func TestSpitGoesOn(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		var all []*Mob
		for _, x := range []float64{2, 4} {
			_, m := b.put("cow", x, 64, 0.5)
			all = append(all, m)
		}
		by, _ := b.put("llama", -4, 64, 0.5)
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:llama_spit"), By: by, At: geom.Vec3{X: 0, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1, Y: 0.2}, Force: 1})
		b.pass(6)
		for i, m := range all {
			equal(t, fmt.Sprint("health of cow ", i), m.Health, 9)
		}
		equal(t, "it flies on", alive(e) && e.Body.Pos.X > 4.5, true)
		b.pass(20)
		equal(t, "it flies on forever", alive(e), false)
	})
}

func TestLlamasSpitOnTheirWay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		for _, x := range []struct {
			far    float64
			spits  int
			stands bool
		}{{10, 1, true}, {19, 0, true}, {24, 4, true}, {24, 1, false}} {
			victim := b.load(t, "iron_golem", geom.Vec3{X: x.far - 12, Y: 64, Z: 0.5}, "NoAI", int8(1))
			e, m := b.put("llama", -12, 64, 0.5)
			m.SetBase(b.data.ID(attributes, "minecraft:knockback_resistance"), 1)
			if x.stands {
				m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), 0)
			}
			b.pass(5) // until it stands
			b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: victim}, 1)
			got := b.spits(190)
			if x.stands && got != x.spits || !x.stands && got > x.spits {
				t.Errorf("a llama that stands %v spits %d times at one %v blocks away, want %d", x.stands, got, x.far, x.spits)
			}
			b.exit(e, entity.Discarded)
			b.exit(victim, entity.Discarded)
		}
	})
}

// TestLlamasTakeAStepBeforeTheySpit has llamas that find their victim as soon as they are there. Most of the official ones come .42 blocks closer.
func TestLlamasTakeAStepBeforeTheySpit(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 20.5)
	b.load(t, "husk", geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
	const many = 60
	usual, none := 0, 0
	for range many {
		e, _ := b.put("trader_llama", 0.5, 64, 0.5)
		b.pass(36)
		way := math.Abs(e.Body.Pos.X - 0.5)
		usual += int(switched(way > 0.3 && way < 0.6))
		none += int(switched(way < 0.05))
		b.exit(e, entity.Discarded)
	}
	if usual < many/2 || none > many/5 {
		t.Errorf("of %d llamas %d come as close as usual, and %d take no step", many, usual, none)
	}
}

// TestWaysOfSpit has the way of one on the official server.
func TestWaysOfSpit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:llama_spit"), At: geom.Vec3{X: 0, Y: 70, Z: 0.5}, Way: geom.Vec3{X: 1.4629, Y: 0.275}, Force: float32(math.Hypot(1.4629, 0.275))})
		for i, want := range []geom.Vec3{{X: 1.4629, Y: 0.275}, {X: 2.9112, Y: 0.4873}, {X: 4.345, Y: 0.6375}, {X: 5.7645, Y: 0.7261}} {
			b.pass(1)
			if at := e.Body.Pos; math.Abs(at.X-want.X) > 0.001 || math.Abs(at.Y-70-want.Y) > 0.001 {
				t.Errorf("after tick %d it is at %.4f %.4f, want %.4f %.4f", i+1, at.X, at.Y-70, want.X, want.Y)
			}
		}
		llama, _ := b.put("llama", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 3.5, 64, 4.5)
		llamaShoots(b.Entities, llama, nil, &deed{other: cow.ID})
		for _, o := range b.of("llama_spit") {
			if o != e {
				near(t, "blocks before the llama", math.Hypot(o.Body.Pos.X-0.5, o.Body.Pos.Z-0.5), 0.95)
				near(t, "to the side of the victim", (o.Body.Pos.X-0.5)/(o.Body.Pos.Z-0.5), 0.75)
			}
		}
	})
}

func TestLlamasMindOnlyWolvesNearby(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		for _, name := range []string{"llama", "trader_llama"} {
			for far, hates := range map[float64]bool{3.9: true, 4.2: false, 8: false} {
				wolf := b.load(t, "wolf", geom.Vec3{X: 0.5 + far, Y: 64, Z: 0.5}, "NoAI", int8(1))
				e, m := b.put(name, 0.5, 64, 0.5)
				m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), 0)
				aims := false
				for range 300 {
					b.pass(1)
					aims = aims || m.mind.target != 0
				}
				equal(t, fmt.Sprintf("%s hunts a wolf %.1f blocks away", name, far), aims, hates)
				if hates {
					b.Move(wolf, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 0.5}})
					b.pass(3)
					equal(t, name+" forgets one that has gone away", m.mind.target, 0)
				}
				b.exit(e, entity.Discarded)
				b.exit(wolf, entity.Discarded)
			}
		}
		wolf, tame := b.put("wolf", 2.5, 64, 0.5)
		tame.Nature.(pet).pet().Owner, tame.Still = entity.UUID{1}, true
		_, m := b.put("llama", 0.5, 64, 0.5)
		for range 100 {
			b.pass(1)
			if m.mind.target == wolf.ID {
				t.Fatal("it hunts a tame wolf")
			}
		}
	})
}

func TestWolvesDoNotMindSpit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 264, 0.5)
		for name, minds := range map[string]bool{"wolf": false, "polar_bear": true, "iron_golem": true} {
			for _, by := range []string{"llama", "trader_llama"} {
				e, m := b.put(name, 0.5, 64, 0.5)
				llama := b.load(t, by, geom.Vec3{X: 4.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
				b.pass(5)
				b.Hurt(e, Source{Type: b.data.ID(damageTypes, "minecraft:spit"), By: llama}, 1)
				b.pass(5)
				equal(t, name+" aims at a "+by, m.mind.target == llama.ID, minds)
				b.exit(e, entity.Discarded)
				b.exit(llama, entity.Discarded)
			}
		}
	})
}
