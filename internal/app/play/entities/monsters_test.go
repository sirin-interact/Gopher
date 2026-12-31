package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestZombiesCallTheirKin(t *testing.T) {
	for _, x := range []struct {
		name string
		come []string
	}{{"zombie", []string{"zombie", "husk", "zombie_villager", "drowned"}}, {"husk", []string{"husk"}}, {"zombie_villager", []string{"zombie_villager"}}, {"drowned", []string{"drowned"}}} {
		t.Run(x.name, func(t *testing.T) {
			b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.blocks.Fill(3, 64, -20, 3, 67, 20, "stone")
			e, _ := b.put(x.name, 5.5, 64, 0.5)
			others := map[string]*Mob{}
			for i, name := range []string{"zombie", "husk", "zombie_villager", "drowned", "frostbite", "zombified_piglin", "skeleton"} {
				_, others[name] = b.put(name, 9.5, 64, float64(2*i)-6)
			}
			b.pass(2)
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
			b.pass(4)
			for name, m := range others {
				want := false
				for _, n := range x.come {
					want = want || n == name
				}
				equal(t, name+" comes", m.mind.target == p.ID, want)
			}
		})
	}
}

// TestSwingsOfMobs: others do not see a swing that begins while the last one has only begun.
func TestSwingsOfMobs(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	var seen []int
	for n := range 10 {
		b.audience.watchers = nil
		if b.swing(e, m); count[*out.Animation](b.audience.watchers) > 0 {
			seen = append(seen, n)
		}
		b.clock++
	}
	equal(t, "swings in ticks", fmt.Sprint(seen), "[0 4 8]")
}

// TestFrostbiteStrolls: it rests twice as long as others.
func TestFrostbiteStrolls(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
	b.blocks.Fill(-48, 48, -48, 48, 62, 48, "stone") // or half of the places that they pick are below the ground
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	rest := func(name string) float64 {
		var all []*Mob
		for i := range 9 {
			_, m := b.put(name, float64(i%3)*24-23.5, 64, float64(i/3)*24-23.5)
			all = append(all, m)
		}
		walks, rests := 0, 0
		was := map[*Mob]bool{}
		for range 16000 {
			b.pass(1)
			for _, m := range all {
				now := m.mind.at < len(m.mind.way)
				m.mind.idle = 0
				if now && !was[m] {
					walks++
				} else if !now {
					rests++
				}
				was[m] = now
			}
		}
		for _, e := range b.of(name) {
			b.exit(e, entity.Discarded)
		}
		return float64(rests) / float64(walks)
	}
	if n, others := rest("frostbite"), rest("husk"); others < 100 || others > 145 || n < 200 || n > 290 {
		t.Errorf("a frostbite rests %.0f ticks and a husk %.0f", n, others)
	}
}

func TestLootOfMobs(t *testing.T) {
	b := newPackLab(t, versions[0], &testSky{})
	e, _ := b.put("cow", 0.5, 64, 0.5)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
	things := b.of("item")
	if len(things) == 0 {
		t.Fatal("it leaves nothing")
	}
	for _, x := range things {
		equal(t, "place", x.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		near(t, "speed up", x.Body.Vel.Y, 0.2)
		if v := x.Body.Vel; math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 {
			t.Errorf("it flies off with %v", v)
		}
		equal(t, "ticks until it can be picked up", x.Logic.(*Item).Delay, int32(pickedAfter))
	}
}

// TestArchersDriftOn: who has circled around somebody goes on sideways afterwards, with 0.98 of the strength in each tick.
func TestArchersDriftOn(t *testing.T) {
	b := newPackLab(t, versions[0], &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 12.5)
	e, m := b.put("skeleton", 0.5, 64, 0.5)
	calm := *m.kind
	calm.goals, calm.hunts = nil, nil
	m.kind = &calm
	for range 20 {
		m.mind.want = steering{sideways: true, pace: 1, side: 0.5}
		b.pass(1)
	}
	var steps []float64
	for range 200 {
		at := e.Body.Pos
		b.pass(1)
		steps = append(steps, math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z))
	}
	if share := steps[35] / steps[9]; math.Abs(steps[9]-0.0585) > 0.003 || math.Abs(share-math.Pow(0.98, 26)) > 0.02 {
		t.Errorf("%.4f blocks in the tenth tick, and %.3f of it 26 ticks later", steps[9], share)
	}
	equal(t, "rests in the end", b.restsWithin(e, 200), true)
}

// restsWithin reports whether a being comes to rest within some ticks.
func (b *lab) restsWithin(e *entity.Entity, ticks int) bool {
	for range ticks {
		at := e.Body.Pos
		if b.pass(1); e.Body.Pos == at {
			return true
		}
	}
	return false
}

func TestVoicesOfMobs(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 4.5, 64, 0.5)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	m.Still = true
	calls := func(ticks int) (at []int) {
		for n := range ticks {
			b.audience.near = nil
			b.pass(1)
			if x, ok := last[*out.Sound](b.audience.near); ok && x.Name == "minecraft:entity.zombie.ambient" {
				at = append(at, n)
			}
		}
		return at
	}
	if n := len(calls(6000)); n < 30 {
		t.Errorf("one without a will is heard %d times in 6000 ticks", n)
	}
	m.mind.quiet = 900
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type}, 1)
	if at := calls(80); len(at) > 0 {
		t.Errorf("it is heard %d ticks after it was hurt", at[0])
	}
	fresh := 0
	for range 100 {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		for m.Still = true; m.mind.quiet >= 0 && e.Age < 40; {
			b.pass(1)
		}
		if m.mind.quiet < 0 {
			fresh++
		}
		b.exit(e, entity.Discarded)
	}
	if fresh < 35 || fresh > 75 { // 56 % of them
		t.Errorf("%d of 100 call in the first 40 ticks of their lives", fresh)
	}
	b = newPackLab(t, versions[0], &testSky{})
	if golem := b.kindOf("snow_golem"); golem.calls != 120 {
		t.Errorf("a snow golem is quiet for %d ticks", golem.calls)
	}
	drowned, _ := b.put("drowned", 0.5, 64, 0.5)
	if _, volume, _ := b.voiceOf(drowned, "ambient"); volume != 1 {
		t.Errorf("a drowned calls at a volume of %v", volume)
	}
}

func (b *lab) kindOf(name string) *species { return b.kinds[b.Types.ID(key.MC(name))] }

// TestFireInTheSun: what is stuck in snow does not catch fire.
func TestFireInTheSun(t *testing.T) {
	for _, x := range []struct {
		inside string
		burns  bool
	}{{"air", true}, {"powder_snow", false}, {"cobweb", false}} {
		t.Run(x.inside, func(t *testing.T) {
			b := newPackLab(t, versions[0], &testSky{})
			b.sunlight()
			b.blocks.Put(0, 64, 0, x.inside)
			_, m := b.put("zombie", 0.5, 64, 0.5)
			m.Still = true
			burnt := false
			for range 600 {
				b.pass(1)
				burnt = burnt || m.Fire > 0
				m.Health = 20
			}
			equal(t, "catches fire", burnt, x.burns)
		})
	}
}

// TestBodiesBurnOn: others see the flames until the body is gone.
func TestBodiesBurnOn(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.Ignite(e, 200)
	b.pass(2)
	b.Kill(e)
	for range 10 {
		b.pass(1)
		if !e.Flag(b.known.flags, flagBurning) {
			t.Fatal("the flames are out")
		}
	}
	equal(t, "dead", m.Dead(), true)
}

func TestSwirlsOfEffects(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{})
	e, _ := b.put("cow", 0.5, 64, 0.5)
	for name, want := range map[string]string{
		"infested": "minecraft:infested", "oozing": "minecraft:item_slime", "weaving": "minecraft:item_cobweb", "wind_charged": "minecraft:small_gust",
		"raid_omen": "minecraft:raid_omen", "trial_omen": "minecraft:trial_omen", "freezing": "minecraft:freezing", "speed": swirlOption,
	} {
		b.ClearEffects(e, ByUnknown)
		b.afflict(e, name, 0, 1000)
		b.pass(2)
		list, _ := e.Meta[b.known.bubbles].([]*nbt.Compound)
		if len(list) != 1 {
			t.Fatalf("%s has %d kinds of particles", name, len(list))
		}
		got, _ := list[0].String("type")
		_, colored := list[0].Get("color")
		equal(t, name, got, want)
		equal(t, name+" has a color", colored, want == swirlOption)
	}
}

// TestDeathsRightAfterAHit: of a mob that the rest of a harder hit kills nobody hears how it dies.
func TestDeathsRightAfterAHit(t *testing.T) {
	b := newPackLab(t, versions[0], &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 4.5)
	for _, x := range []struct {
		wait  int
		heard bool
	}{{0, false}, {hurtPause/2 - 1, false}, {hurtPause/2 + 1, true}} {
		e, m := b.put("husk", 0.5, 64, 0.5)
		m.Still = true
		b.Hurt(e, b.Damage(anything), 1)
		b.pass(x.wait)
		b.audience.near = nil
		b.Hurt(e, b.Damage(anything), 1000)
		cry, _ := last[*out.Sound](b.audience.near)
		equal(t, fmt.Sprintf("heard %d ticks after a hit", x.wait), cry != nil && cry.Name == "minecraft:entity.husk.death", x.heard)
		equal(t, "dead", m.Dead(), true)
		b.exit(e, entity.Discarded)
	}
}
