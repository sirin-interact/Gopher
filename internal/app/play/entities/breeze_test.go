package entities

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// breezeCalls returns the sounds of breezes since the last call.
func (b *lab) breezeCalls() (list []string) {
	for _, n := range b.audience.near {
		if s, ok := n.(*out.Sound); ok && strings.HasPrefix(string(s.Name), "minecraft:entity.breeze.") {
			list = append(list, strings.TrimPrefix(string(s.Name), "minecraft:entity.breeze."))
		}
	}
	b.quiet()
	return list
}

// TestBreezesLeapInAnArc has the air slow down no leap.
func TestBreezesLeapInAnArc(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		o, k := b.put("iron_golem", 0.5, 64, 0.5)
		k.Still = true
		for range 20 {
			k.Health = 100
			e, m := b.put("breeze", 0.5, 64, 6.5)
			b.aimAt(m, o)
			x := m.Nature.(*Breeze)
			x.cool, x.leaps = 1000, true
			from := e.Body.Pos
			b.until("it leaps", 40, func() bool { return x.flies || e.Body.Pos != from })
			v := x.speed
			slope := math.Atan2(v.Y, math.Hypot(v.X, v.Z)) * 180 / math.Pi
			if !slices.ContainsFunc(breezeAngles[:], func(a float64) bool { return math.Abs(a-slope) < 1e-6 }) {
				t.Errorf("it leaps at %v degrees", slope)
			}
			for ; x.flies && !e.Body.OnGround && flat(e, o) > 2; b.pass(1) { // closer ones push each other
				near(t, "its way along x", e.Body.Pos.X-from.X, v.X)
				near(t, "its way up", e.Body.Pos.Y-from.Y, v.Y)
				near(t, "its way along z", e.Body.Pos.Z-from.Z, v.Z)
				v.Y, from = v.Y-0.08, e.Body.Pos
				if math.Abs(v.Y) < 0.003 { // which counts as none
					v.Y = 0
				}
			}
			if far := flat(e, o); e.Body.OnGround && (far < breezeLeast-1.5 || far > breezeMost+1.5) {
				t.Errorf("it lands %v blocks from its target", far)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestBreezesHuntWhereTheyCannotSlide has new breezes that know nothing but whom they hunt.
func TestBreezesHuntWhereTheyCannotSlide(t *testing.T) {
	const ticks = 600
	for _, c := range []struct {
		name  string
		build func(b *lab)
		ride  string
		// whether it does something at all
		shots, slides, leaps, leaves bool
	}{
		{name: "in a boat", ride: "oak_boat", shots: true},
		{name: "in a cart", ride: "minecart", shots: true},
		{name: "in water", build: func(b *lab) { b.blocks.Fill(-3, 60, -3, 3, 63, 3, "water") }, shots: true, leaps: true, leaves: true},
		{name: "in water below a roof", build: func(b *lab) {
			b.blocks.Fill(-3, 60, -3, 3, 63, 3, "water")
			b.blocks.Fill(-3, 65, -3, 3, 65, 3, "glass")
		}, shots: true},
		{name: "in deep lava", build: func(b *lab) { b.blocks.Fill(-3, 58, -3, 3, 63, 3, "lava") }},
		{name: "in low lava", build: func(b *lab) { b.blocks.Fill(-1, 63, -1, 1, 63, 1, "lava") }, shots: true, slides: true, leaps: true, leaves: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
				b.join("Anna", 40.5, 64, 40.5)
				b.blocks.Fill(-8, 57, -8, 8, 62, 8, "stone")
				o, k := b.put("iron_golem", 0.5, 64, 10.5)
				k.Still = true
				if c.build != nil {
					c.build(b)
				}
				e, m := b.put("breeze", 0.5, 63, 0.5)
				if c.ride != "" {
					cart, _ := b.put(c.ride, 0.5, 64, 0.5)
					b.Mount(e, cart)
				}
				x := m.Nature.(*Breeze)
				b.aimAt(m, o)
				heard, left := map[string]int{}, false
				for i := 0; i < ticks || c.leaves && i < 20*ticks && (!left || heard["jump"] == 0); i++ {
					k.Health, m.Health = 100, 30
					b.pin(o, 0.5, 64, 10.5)
					was, fluid := x.flies, m.fluids.Lava > 0
					b.pass(1)
					if x.flies && !was && fluid {
						t.Fatal("it leaps out of lava")
					}
					for _, name := range b.breezeCalls() {
						heard[name]++
					}
					left = left || e.Body.OnGround && e.Body.Pos.Y >= 64
				}
				if c.shots && !c.leaps {
					if n := heard["shoot"]; n < ticks/breezeCycle-2 || n > ticks/breezeCycle+1 {
						t.Errorf("it shoots %d times", n)
					}
				}
				equal(t, "it shoots", heard["shoot"] > 0, c.shots)
				equal(t, "it slides", heard["slide"] > 0, c.slides)
				equal(t, "it leaps", heard["jump"] > 0, c.leaps)
				equal(t, "it leaves", left, c.leaves)
			})
		})
	}
}

// TestBreezesLeapToWhoIsFar puts a breeze back after each leap, so that it cannot shoot.
func TestBreezesLeapToWhoIsFar(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		o, k := b.put("iron_golem", 0.5, 64, 18.5)
		k.Still = true
		e, m := b.put("breeze", 0.5, 64, 0.5)
		x := m.Nature.(*Breeze)
		b.aimAt(m, o)
		landed, leaps := 0, 0
		for i := 1; i <= 400; i++ {
			was := x.flies
			b.pass(1)
			for _, name := range b.breezeCalls() {
				switch name {
				case "charge":
					if after := i - landed; leaps > 0 && (after < 10 || after > 12) {
						t.Errorf("it leaps again after %d ticks", after)
					}
					leaps++
				case "slide", "inhale":
					t.Fatalf("one hears %s", name)
				}
			}
			if was && !x.flies {
				landed = i
				b.pin(e, 0.5, 64, 0.5)
			}
		}
		if leaps < 5 {
			t.Errorf("it leaps %d times", leaps)
		}
	})
}

// TestBreezesFloatInLeaps has what makes others fall slower do so in a leap, too.
func TestBreezesFloatInLeaps(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		o, k := b.put("iron_golem", 0.5, 64, 10.5)
		k.Still = true
		give := func(name string, level int32) func(*entity.Entity) {
			return func(e *entity.Entity) { b.afflict(e, name, level, 200) }
		}
		for _, c := range []struct {
			name string
			do   func(*entity.Entity)
			next func(up float64) float64
		}{
			{"nothing", func(*entity.Entity) {}, func(up float64) float64 { return up - 0.08 }},
			{"levitation", give("levitation", 1), func(up float64) float64 { return up + (0.1-up)*0.2 }},
			{"slow falling", give("slow_falling", 0), func(up float64) float64 {
				if up <= 0 {
					return up - 0.01
				}
				return up - 0.08
			}},
			{"no gravity", func(e *entity.Entity) { e.Set(b.known.noGravity, true) }, func(up float64) float64 { return up }},
		} {
			e, m := b.put("breeze", 0.5, 64, 0.5)
			x := m.Nature.(*Breeze)
			b.aimAt(m, o)
			b.until("it leaps", 40, func() bool { return x.flies })
			c.do(e)
			for i := range 25 {
				v := e.Body.Vel
				if b.pass(1); !x.flies || e.Body.OnGround || flat(e, o) < 2 {
					if i < 5 {
						t.Fatalf("%s: it leaps for %d ticks", c.name, i)
					}
					break
				}
				near(t, c.name+", its speed along x", e.Body.Vel.X, v.X)
				near(t, c.name+", its speed along z", e.Body.Vel.Z, v.Z)
				if want := c.next(v.Y); math.Abs(v.Y) >= halt {
					near(t, c.name+", its speed up", e.Body.Vel.Y, want)
				}
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBreezesAimLow(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		o, _ := b.put("iron_golem", 0.5, 64, 10.5)
		e, m := b.put("breeze", 0.5, 64, 0.5)
		sum := 0.0
		for range 500 {
			breezeFires(b.Entities, e, m, &deed{other: o.ID})
			shot := b.of("breeze_wind_charge")[0]
			sum += shot.Body.Vel.Y / shot.Body.Vel.Z
			b.exit(shot, entity.Discarded)
		}
		want := (0.3*float64(o.Body.Size.Height) - float64(e.Body.Size.Height)/2 - 0.3) / 10
		if got := sum / 500; got < want-0.01 || got > want+0.01 {
			t.Errorf("on average its shots go down by %v, want %v", got, want)
		}
	})
}

func TestBreezesRiseInFluids(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for _, block := range []string{"water", "lava"} {
			b.blocks.Fill(-2, 64, -2, 2, 84, 2, block)
			var high [2]float64
			for i, name := range []string{"breeze", "zombie"} {
				e, _ := b.put(name, 0.5, 64, 0.5)
				b.pass(12)
				high[i] = e.Body.Pos.Y - 64
				b.exit(e, entity.Discarded)
			}
			if high[0] < 3 || high[0] < 3*high[1] {
				t.Errorf("in %s it rises %v blocks, a zombie %v", block, high[0], high[1])
			}
		}
	})
}

func TestBreezesAreHeardWhenTheyLand(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for _, c := range []struct {
			high float64
			want []string
		}{{2.9, nil}, {3.1, []string{"land"}}, {10, []string{"land"}}} {
			e, _ := b.put("breeze", 0.5, 64+c.high, 0.5)
			b.quiet()
			b.until("it lands", 60, func() bool { return e.Body.OnGround })
			b.pass(1)
			if got := b.breezeCalls(); !slices.Equal(got, c.want) {
				t.Errorf("after %v blocks one hears %v, want %v", c.high, got, c.want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestBreezesSlideAround has a breeze without a target, which never makes the sounds of idle ones.
func TestBreezesSlideAround(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		p.Abilities.Invulnerable = true
		e, _ := b.put("breeze", 0.5, 64, 0.5)
		slides, long, longest, fastest, sliding := 0, 0, 0, 0.0, b.Types.Pose("sliding")
		b.quiet()
		const ticks = 8000
		for range ticks {
			from := e.Body.Pos
			b.pass(1)
			p.Body.Pos = plus(e.Body.Pos, geom.Vec3{X: 10})
			for _, name := range b.breezeCalls() {
				if slides++; name != "slide" {
					t.Fatalf("one hears %s", name)
				}
				equal(t, "its pose", e.Body.Pose, sliding)
			}
			if long++; e.Body.Pose != sliding {
				long = 0
			}
			longest = max(longest, long)
			fastest = max(fastest, math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z))
		}
		if longest < breezeTires || longest > 2*breezeTires+3 {
			t.Errorf("it slides for %d ticks", longest)
		}
		if every := ticks / max(slides, 1); every < 60 || every > 130 {
			t.Errorf("it slides every %d ticks", every)
		}
		if fastest < 0.29 || fastest > 0.33 {
			t.Errorf("it slides with %v blocks per tick", fastest)
		}
	})
}

func TestBreezesSlideInBoats(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		p.Abilities.Invulnerable = true
		e, _ := b.put("breeze", 0.5, 64, 0.5)
		boat, _ := b.put("oak_boat", 0.5, 64, 0.5)
		b.Mount(e, boat)
		b.quiet()
		b.pass(1500)
		if n := len(b.breezeCalls()); n < 8 {
			t.Errorf("it slides %d times", n)
		}
	})
}

func TestVoiceOfBreezes(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		b.quiet()
		for range 5 {
			e, _ := b.put("breeze", 0.5, 64, 0.5)
			b.Hurt(e, b.Damage("minecraft:magic"), 100)
			b.exit(e, entity.Discarded)
		}
		pitches := map[float32]bool{}
		for _, n := range b.audience.near {
			if s, ok := n.(*out.Sound); ok && s.Name == "minecraft:entity.breeze.death" {
				pitches[s.Pitch] = true
			}
		}
		if len(pitches) != 5 {
			t.Errorf("the pitches of five that die: %v", pitches)
		}
	})
}
