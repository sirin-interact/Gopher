package entities

import (
	"fmt"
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
			v := plus(e.Body.Pos, overlay(from, -1, -1, -1))
			equal(t, "it looks there", e.Body.Rot, turned(geom.Rot{Yaw: yawTo(v)}))
			equal(t, "with its head", e.Body.HeadYaw, e.Body.Rot.Yaw)
			way := math.Hypot(x.spot.X-from.X, x.spot.Z-from.Z)
			near(t, "its length", 2*math.Hypot(v.X, v.Z)*v.Y/0.08/0.95/0.95+0.5, way)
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

// TestBreezesGoBehindTheirTarget has them choose places, most of them no more than 45 degrees from straight behind it.
func TestBreezesGoBehindTheirTarget(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	o, k := b.put("iron_golem", 0.5, 64, 0.5)
	k.Still = true
	e, m := b.put("breeze", 0.5, 64, 12.5)
	b.pass(1)
	for _, yaw := range []float32{0, 90, 200} {
		edit(o, func(to *entity.Body) { to.Rot.Yaw = yaw })
		x := &thought{w: &b.workers[0], e: e, m: m, b: &e.Next}
		x.w.enter(b.Entities, b.rooms[0])
		const n = 2000
		mean, square, close := 0.0, 0.0, 0
		for range n {
			at, ok := x.breezePlace(o, breezeDeep)
			if !ok {
				t.Fatalf("it cannot stand at %v", at)
			}
			d := geom.Vec3{X: at.X - o.Body.Pos.X, Z: at.Z - o.Body.Pos.Z}
			if far := math.Hypot(d.X, d.Z); far < breezeLeast-0.8 || far > breezeMost+0.8 {
				t.Fatalf("a place %v blocks away", far)
			} else if far < (breezeLeast+breezeMost)/2 {
				close++
			}
			off := float64(between180(yawTo(d) - yaw - 180))
			mean, square = mean+off/n, square+off*off/n
		}
		if spread := math.Sqrt(square); math.Abs(mean) > 5 || spread < 40 || spread > 48 {
			t.Errorf("with a yaw of %v: %v degrees from behind it, %v on average", yaw, spread, mean)
		}
		if close < n*4/10 || close > n*6/10 {
			t.Errorf("%d of %d places are in the inner half", close, n)
		}
	}
}

// TestBreezesLeapFromWhere has targets that are too close, too far away or too high for a leap.
func TestBreezesLeapFromWhere(t *testing.T) {
	for _, c := range []struct {
		name    string
		far, up float64
		leaps   bool
	}{{"close", 3.9, 0, false}, {"far enough", 4.1, 0, true}, {"close but higher", 1.5, 4, true}, {"nearly too far", 23.5, 0, true}, {"too far", 24.1, 0, false}, {"high", 8, 9, true}, {"too high", 8, 11, false}} {
		t.Run(c.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			b.join("Anna", 40.5, 64, 40.5)
			if c.up > 0 {
				b.blocks.Put(0, int32(63+c.up), 0, "stone")
			}
			o, k := b.put("iron_golem", 0.5, 64+c.up, 0.5)
			k.Still = true
			edit(o, func(to *entity.Body) { to.Rot.Yaw = 180 })
			e, m := b.put("breeze", 0.5, 64, 0.5+c.far)
			b.aimAt(m, o)
			x := m.Nature.(*Breeze)
			b.pass(3)
			equal(t, "it gets ready to leap", e.Body.Pose == b.Types.Pose("inhaling"), c.leaps)
			if ground := 64.0; c.leaps {
				if c.up > 0 {
					ground++ // as if the ground was a block higher below a target that stands higher
				}
				equal(t, "the height that it aims at", x.spot.Y, ground)
			}
			if !c.leaps && c.far < breezeReach {
				b.until("it slides instead", 5, func() bool { return x.tires > 0 })
			}
		})
	}
}

// TestBreezesSlideAtOnce has most of the new ones do so, and none of them look around.
func TestBreezesSlideAtOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	n := 0
	for range 300 {
		e, m := b.put("breeze", 0.5, 64, 0.5)
		b.pass(3)
		if m.Nature.(*Breeze).tires > 0 {
			n++
		}
		b.exit(e, entity.Discarded)
	}
	if n < 160 || n > 240 {
		t.Errorf("%d of 300 slide at once, want about 200", n)
	}
	e, _ := b.put("breeze", 0.5, 64, 0.5)
	for range 600 {
		b.pass(1)
		if off := math.Abs(float64(between180(e.Body.HeadYaw - e.Body.Rot.Yaw))); e.Body.Rot.Pitch != 0 || off > breezeNeck+0.01 {
			t.Fatalf("its head is %v degrees aside, its pitch %v", off, e.Body.Rot.Pitch)
		}
	}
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
		{name: "in water", build: func(b *lab) { b.blocks.Fill(-3, 60, -3, 3, 63, 3, "water") }, shots: true, slides: true, leaps: true, leaves: true},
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
				for i := 0; i < ticks || c.leaves && i < 20*ticks && (!left || heard["jump"] == 0 || heard["slide"] == 0); i++ {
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
			e, m := b.put("breeze", 0.5, 64+c.high, 0.5)
			m.Nature.(*Breeze).fresh = false // so that it does not slide at once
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
				if slides, long = slides+1, 0; name != "slide" {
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

// TestBreezesSlideBetweenShots has one below a roof, where it cannot leap. Half of the slides only take it closer or farther away.
func TestBreezesSlideBetweenShots(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(-30, 67, -30, 30, 67, 30, "stone")
	o, k := b.put("iron_golem", 0.5, 64, 0.5)
	k.Still = true
	b.join("Anna", 40.5, 64, 40.5)
	e, m := b.put("breeze", 0.5, 64, 10.5)
	m.Stays = true
	b.breezeCalls()
	var from geom.Vec3
	shots, along, aside, slid := 0, 0, 0, true
	for range 12000 {
		b.pass(1)
		o.Logic.(*Mob).Health = 100
		for _, call := range b.breezeCalls() {
			switch at := minus(e.Body.Pos, o.Body.Pos); call {
			case "slide":
				from, slid = at, true
			case "inhale":
				if !slid {
					t.Fatal("it breathes before it has slid")
				}
				if math.Hypot(at.X-from.X, at.Z-from.Z) < 1.5 {
					continue // too short to tell where it wanted to go
				}
				if math.Abs(float64(between180(yawTo(from)-yawTo(at)))) < 8 {
					along++
				} else {
					aside++
				}
			case "shoot":
				shots++
				slid = false
			}
		}
	}
	if shots < 200 || along*6 < aside || along > aside*2 {
		t.Errorf("%d shots, %d slides along the line to its target and %d to its back", shots, along, aside)
	}
}

// TestBreezesSlideOnTime follows the speed of slides from tick to tick.
func TestBreezesSlideOnTime(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	e, m := b.put("breeze", 0.5, 64, 0.5)
	m.Stays = true
	sliding, n, was := b.Types.Pose("sliding"), 0, 0.0
	for pose := e.Body.Pose; n < 20; pose = e.Body.Pose {
		from := e.Body.Pos
		b.pass(1)
		step := math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z)
		pushed := step > was*0.6+0.03
		switch slides := e.Body.Pose == sliding; {
		case slides && pose != sliding:
			equal(t, "the tick in which one hears it pushes it", pushed, false)
		case !slides && pose == sliding:
			equal(t, "the tick in which it ends pushes it", pushed, true)
			n++
		case !slides:
			equal(t, "it is pushed while it stands", pushed, false)
		}
		if was = step; e.Age > 20000 {
			t.Fatalf("only %d slides", n)
		}
	}
}

// TestBreezesSlideToTowers has a breeze below a target on a high pillar.
func TestBreezesSlideToTowers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(0, 64, 0, 0, 77, 0, "stone")
	b.join("Anna", 40.5, 64, 40.5)
	o, k := b.put("iron_golem", 0.5, 78, 0.5)
	k.Still = true
	e, m := b.put("breeze", 0.5, 64, 6.5)
	m.Stays = true
	x := &thought{w: &b.workers[0], e: e, m: m, b: &e.Next}
	b.pass(3)
	x.w.enter(b.Entities, b.rooms[0])
	b.aimAt(m, o)
	slides, close, wide := breezeSlides(2), 0, 0
	for range 400 {
		*m.Nature.(*Breeze) = Breeze{}
		x.halt()
		x.looked, x.w.looked = false, x.w.paths.Looked
		if !slides.begin(x) {
			continue
		}
		end := m.mind.way[len(m.mind.way)-1]
		if end.X == 0 && end.Z > 0 && end.Z <= 4 {
			close++
		} else {
			wide++
		}
	}
	if close < 150 || wide < 150 {
		t.Errorf("%d slides end at the foot of the pillar and %d farther away", close, wide)
	}
}

// TestBreezesSlideNowhere has a breeze at the foot of a pillar, whose top it cannot get to.
func TestBreezesSlideNowhere(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(0, 64, 0, 0, 77, 0, "stone")
	b.join("Anna", 40.5, 64, 40.5)
	o, k := b.put("iron_golem", 0.5, 78, 0.5)
	k.Still = true
	sliding, n := b.Types.Pose("sliding"), 0
	for range 100 {
		e, m := b.put("breeze", 0.5, 64, 1.5)
		b.pass(1)
		*m.Nature.(*Breeze) = Breeze{}
		b.aimAt(m, o)
		b.until("it slides", 60, func() bool { return e.Body.Pose == sliding })
		from, ticks := e.Body.Pos, 0
		for ; e.Body.Pose == sliding; ticks++ {
			b.pass(1)
		}
		if e.Body.Pos == from {
			equal(t, "ticks of a slide to nowhere", ticks, 2)
			n++
		}
		b.exit(e, entity.Discarded)
	}
	if n < 20 || n > 60 {
		t.Errorf("%d of 100 slide nowhere", n)
	}
}

// TestBreezesThatAreMovedInACharge has something take a breeze away while it gets ready to leap.
func TestBreezesThatAreMovedInACharge(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(-60, 63, -10, 10, 63, 10, "stone")
	b.join("Anna", 40.5, 64, 40.5)
	o, k := b.put("iron_golem", 0.5, 64, 0.5)
	k.Still = true
	for i := range 60 {
		far := 8.0
		if i%2 > 0 {
			far = 40
		}
		e, m := b.put("breeze", 0.5, 64, 6.5)
		b.aimAt(m, o)
		x := m.Nature.(*Breeze)
		x.cool, x.leaps, k.Health = 1000, true, 100
		b.until("it gets ready", 20, func() bool { return x.busy })
		b.pass(3)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5 - far, Y: 64, Z: 6.5}})
		b.until("its charge is over", 20, func() bool { return x.flies || !x.busy })
		equal(t, fmt.Sprint("it leaps when it was moved by ", far), x.flies, far < 9)
		if v := math.Sqrt(e.Body.Vel.Squared()); v > breezeFast {
			t.Errorf("moved by %v it leaps with %v blocks per tick", far, v)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestBreezesTryAgainToSlide has a target in the middle of a lake, so that a breeze finds no place.
func TestBreezesTryAgainToSlide(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	b.blocks.Fill(-10, 63, -10, 10, 63, 10, "water")
	o, k := b.put("iron_golem", 0.5, 64, 0.5)
	k.Still = true
	e, m := b.put("breeze", 0.5, 64, 12.5)
	b.pass(1)
	b.aimAt(m, o)
	m.Nature.(*Breeze).leaps = false
	b.pass(1)
	var tries []int32
	for range 40 {
		was := m.mind.dice
		if b.pass(1); m.mind.dice != was {
			tries = append(tries, e.Age)
		}
	}
	if len(tries) != 20 {
		t.Fatalf("it looks for a place at %v", tries)
	}
	for i := 1; i < len(tries); i++ {
		equal(t, "ticks from one try to the next", tries[i]-tries[i-1], 2)
	}
}

// TestBreezesShootWithoutSight puts a breeze below the edge of the block that its target stands on.
func TestBreezesShootWithoutSight(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(-3, 70, -3, 3, 70, 3, "stone")
	p, _ := b.join("Anna", 0.5, 71, 0.5)
	e, m := b.put("breeze", 0.5, 64, 2.5)
	p.Mode = Creative
	b.aimAt(m, p.Entity)
	m.mind.hunts = 1 << 1 // as if it had found the player by itself
	p.Mode = Survival
	x := m.Nature.(*Breeze)
	x.leaps, x.slid = false, true
	b.pass(1)
	equal(t, "it breathes", e.Body.Pose, b.Types.Pose("shooting"))
	b.blocks.Fill(-20, 67, -20, 20, 67, 20, "stone")
	m.mind.lost = 0
	n := 0
	for ; m.mind.target != 0 && n < 400; n++ {
		b.pass(1)
	}
	if n < 118 || n > 122 {
		t.Errorf("it hunts whom it does not see for %d ticks, want 120", n)
	}
}

func TestBreezeSendsRocketsBack(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, -0.5)
		_, m := b.put("breeze", 0.5, 64, 8.5)
		m.Still = true
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:firework_rocket"), By: p.Entity, Item: b.stack("firework_rocket", 1), At: geom.Vec3{X: 0.5, Y: 65, Z: 5.5}, Way: geom.Vec3{Z: 1}, Force: 1})
		x := e.Logic.(*Projectile)
		x.rocket.aimed, x.rocket.lasts = true, 60
		b.until("it meets the breeze", 20, func() bool { return !alive(e) || e.Body.Vel.Z < 0 })
		equal(t, "it is there", alive(e), true)
		near(t, "its speed", e.Body.Vel.Z, -0.5)
	})
}
