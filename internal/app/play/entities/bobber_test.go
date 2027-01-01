package entities

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bobberMeets writes down what bobbers run into, and may refuse it.
type bobberMeets struct {
	*hears
	met []Impact
	do  func(h *Impact) bool // nil for yes
}

func (x *bobberMeets) Striking(_ *entity.Entity, h *Impact) bool {
	x.met = append(x.met, *h)
	return x.do == nil || x.do(h)
}

// bobberFeels writes down which blocks were struck and what they hear.
type bobberFeels struct {
	Feeling
	at     []geom.BlockPos
	by     *entity.Entity
	speed  geom.Vec3   // of it
	asks   registry.ID // the block that wants to hear of what is inside of it
	inside []geom.Vec3
	noises []bobberNoise
}

type bobberNoise struct {
	what noise.Event
	at   geom.Vec3
	by   *entity.Entity
}

func (x *bobberFeels) Reacts(id registry.ID) (inside, under, hit bool) {
	return id == x.asks, false, false
}
func (*bobberFeels) Listens(*tick.Level) bool                     { return true }
func (*bobberFeels) Within(*tick.Level, func(geom.ChunkPos)) bool { return false }
func (x *bobberFeels) Inside(_ *tick.Level, e *entity.Entity) {
	x.inside = append(x.inside, e.Body.Pos)
}
func (x *bobberFeels) Noise(_ *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity, _ registry.State) {
	x.noises = append(x.noises, bobberNoise{what, at, by})
}
func (x *bobberFeels) Strike(_ *tick.Level, at geom.BlockPos, _ geom.Face, _ geom.Vec3, by *entity.Entity) {
	x.at, x.by, x.speed = append(x.at, at), by, by.Body.Vel
}

// bobberShore is a pond without water.
func bobberShore(t *testing.T, version string) (*lab, *bobberMeets, *Player) {
	t.Helper()
	b, x, p, _ := pond(t, version)
	b.blocks.Fill(-20, 60, -20, 20, 63, 40, "stone")
	meets := &bobberMeets{hears: x}
	b.env.Listener = meets
	return b, meets, p
}

// bobberAt casts and lets the bobber fly from a place to positive Z.
func bobberAt(b *lab, p *Player, from geom.Vec3) (*entity.Entity, *Bobber) {
	b.t.Helper()
	equal(b.t, "casts", b.UseItem(p, false), true)
	e, h := b.bobber(p)
	b.Move(e, Place{Level: b.level, Pos: from})
	b.SetVelocity(e, geom.Vec3{Z: 1})
	return e, h
}

// bobberTo lets a bobber fly at something from one and a half blocks in front of it.
func bobberTo(b *lab, p *Player, o *entity.Entity) (*entity.Entity, *Bobber) {
	b.t.Helper()
	box := o.Body.Box()
	e, h := bobberAt(b, p, geom.Vec3{X: (box.Min.X + box.Max.X) / 2, Y: (box.Min.Y + box.Max.Y) / 2, Z: box.Min.Z - 1.5})
	b.pass(2)
	return e, h
}

// bobberLies reports whether a bobber rests on the ground. It only touches it in every other tick.
func bobberLies(e *entity.Entity) bool {
	return alive(e) && math.Abs(e.Body.Pos.Y-64) < 1e-3 && e.Body.Vel == geom.Vec3{}
}

func (b *lab) bobberHooks(e *entity.Entity) int32 {
	id, _ := e.Meta[b.Types.Slot("FishingHook", "DATA_HOOKED_ENTITY")].(int32)
	return id
}

func TestBobbersFly(t *testing.T) {
	b, _, p := bobberShore(t, "")
	from := geom.Vec3{X: 0.5, Y: 70, Z: 4.5}
	e, _ := bobberAt(b, p, from)
	b.pass(1)
	near(t, "way ahead", e.Body.Pos.Z-from.Z, 1)
	near(t, "way down", e.Body.Pos.Y-from.Y, -0.03)
	near(t, "speed ahead", e.Body.Vel.Z, 0.92)
	near(t, "speed down", e.Body.Vel.Y, -0.03*0.92)
	e.Set(b.known.noGravity, true)
	b.SetVelocity(e, geom.Vec3{Z: 1})
	b.pass(5)
	near(t, "way down without weight", e.Body.Pos.Y-from.Y, -0.03)
}

func TestBobbersFloat(t *testing.T) {
	const surface = 64 - 1.0/9
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			b.blocks.Fill(-20, 50, 2, 20, 63, 40, "water")
			b.UseItem(p, false)
			e, h := b.bobber(p)
			var was entity.Body
			b.until("the bobber is in the water", 60, func() bool {
				if !h.swims {
					was = e.Body
				}
				return h.swims
			})
			equal(t, "place in the first tick", e.Body.Pos, was.Pos)
			equal(t, "speed in the first tick", e.Body.Vel, overlay(was.Vel, 0.3, 0.2, 0.3))
			b.pass(60)
			slot := b.Types.Slot("FishingHook", "DATA_BITING")
			deepest := 0.0
			for range 60 {
				for range 60 {
					b.pass(1)
					if d := surface - e.Body.Pos.Y; math.Abs(d) > 0.4 {
						t.Fatalf("it floats %v below the surface", d)
					}
				}
				equal(t, "bites", e.Meta[slot] == any(true), false)
				h.phase, h.left = coming, 1
				from := 0.0
				b.until("a bite", 20, func() bool {
					if h.phase != biting {
						from = e.Body.Pos.Y
					}
					return h.phase == biting
				})
				if d := from - e.Body.Pos.Y; d < 0.24-1e-9 || d > 0.4+1e-9 {
					t.Fatalf("a fish pulls it down by %v in the tick of its bite", d)
				}
				equal(t, "bites with a fish", e.Meta[slot], any(true))
				b.until("the fish is gone", 200, func() bool {
					deepest = max(deepest, surface-e.Body.Pos.Y)
					return h.phase != biting
				})
				h.phase, h.left = waiting, 1000
				b.pass(40)
			}
			if deepest < 1 || deepest > 5 {
				t.Errorf("fish pull it %v below the surface", deepest)
			}
			if d := flat(e, p.Entity); math.Abs(d-9.64) > 0.4 {
				t.Errorf("it rests %v blocks away", d)
			}
			equal(t, "hooks", b.bobberHooks(e), 0)
		})
	}
}

// TestBobbersFloatAsMeasured holds the pull of the water against what 285000 ticks of the official server show, in 1.21.11 as in 26.4.1.
// It depends on the distance from the surface of the place that the bobber would get to, is up to 0.2 of that and half of it on average.
// Closer than 0.01 it is that of 0.1 more.
func TestBobbersFloatAsMeasured(t *testing.T) {
	const ticks, speed = 20000, 0.004
	_, _, _, e, h := biteFloats(t, "")
	for _, far := range []float64{0.001, 0.0099, 0.0101, 0.05, 0.3} {
		most := 0.2 * far
		if far < 0.01 {
			most += 0.02
		}
		for _, side := range []float64{1, -1} {
			sum, largest, least := 0.0, 0.0, 1.0
			for e.Age = range int32(ticks) {
				e.Next.Pos.Y, e.Next.Vel = 64+side*far-speed, geom.Vec3{X: 1, Y: speed, Z: -2}
				h.float(e, 64)
				pull := side * (speed - e.Next.Vel.Y)
				sum, largest, least = sum+pull, max(largest, pull), min(least, pull)
				near(t, "speed to the east", e.Next.Vel.X, 0.9)
				near(t, "speed to the north", e.Next.Vel.Z, -1.8)
			}
			if math.Abs(sum/ticks-most/2) > most/50 || largest > most+1e-9 || largest < most*0.99 || least < -1e-9 || least > most*0.01 {
				t.Errorf("%v from the surface water pulls with %v to %v, on average %v; want up to %v", side*far, least, largest, sum/ticks, most)
			}
		}
	}
}

// TestSplashesAsMeasured: speeds that commands gave to bobbers in water of the official server, and how loud clients heard them.
func TestSplashesAsMeasured(t *testing.T) {
	for _, c := range []struct {
		speed geom.Vec3
		loud  float64
	}{
		{geom.Vec3{Y: -1}, 0.2},
		{geom.Vec3{Y: -4.9}, 0.98},
		{geom.Vec3{Y: -5.1}, 1},
		{geom.Vec3{Y: -9.5}, 1},
		{geom.Vec3{X: 2, Y: -2, Z: 1}, 0.447214},
		{geom.Vec3{X: 9}, 0.804985},
		{geom.Vec3{X: 9, Y: -4, Z: 5}, 1},
	} {
		if loud := float64(splashOf(c.speed)); math.Abs(loud-c.loud) > 2e-6 {
			t.Errorf("%v splashes with %v, want %v", c.speed, loud, c.loud)
		}
	}
}

// TestJerksAsMeasured: bites of the official server up to 26.3, by the second half of the UUID of the bobber and the age of the world. In
// 26.4.1 they have dice of their own.
func TestJerksAsMeasured(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, _, e, _ := biteFloats(t, version)
			const times = 50
			fits, all := 0, 0
			for _, c := range []struct {
				half uint64
				age  int64
				jerk float64
			}{
				{0x966b07a5784836a4, 905, 0.2828205}, {0xbb704bf5965e9868, 3314, 0.2760314}, {0xbc90f59f15035ca5, 5921, 0.3834071},
				{0x8a6780e8b2eeea7d, 7593, 0.3862613}, {0x87cd996dea83a386, 12553, 0.2743755}, // in 1.21.11
				{0x9e27e330a87db9cb, 1397, 0.3844819}, {0xa041865b4047ba09, 6015, 0.3208816}, // in 26.3
			} {
				binary.BigEndian.PutUint64(e.UUID[8:], c.half)
				b.env.Clock = func(*tick.Level) int64 { return c.age }
				for range times {
					jerk := b.jerk(b.level, e)
					if jerk < 0.24 || jerk > 0.4 {
						t.Errorf("jerks with %v", jerk)
					}
					if all++; math.Abs(jerk-c.jerk) < 1e-6 {
						fits++
					}
				}
			}
			if own := b.Entities.data.Version.Data > version263; !own && fits != all || own && fits > all/10 {
				t.Errorf("%d of %d jerks are as measured", fits, all)
			}
		})
	}
}

// TestFishPullAnewInEachTick: a fish has no strength of its own. In each tick of its bite it pulls with 0.1 of the product of both dice, on
// top of what the water does.
func TestFishPullAnewInEachTick(t *testing.T) {
	const ticks = 4000
	b, _, _, e, h := biteFloats(t, "")
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	speed := func(now phase) float64 {
		h.phase, e.Body.Pos.Y, e.Body.Vel = now, 63, geom.Vec3{}
		h.act(w, e, nil)
		return e.Next.Vel.Y / bobberDrag
	}
	sum, most := 0.0, 0.0
	for age := range int64(ticks) {
		b.env.Clock = func(*tick.Level) int64 { return age * 7919 }
		e.Age = int32(age)
		first, second := b.tugs(b.level, e)
		pull := speed(waiting) - speed(biting)
		near(t, "pull", pull, 0.1*first*second)
		sum, most = sum+pull, max(most, pull)
	}
	if mean := sum / ticks; math.Abs(mean-0.025) > 0.002 || most > 0.1 || most < 0.09 {
		t.Errorf("fish pull with %v on average, and at most with %v", mean, most)
	}
}

// TestJavaDice are the first numbers of java.util.Random.
func TestJavaDice(t *testing.T) {
	for seed, want := range map[int64][2]float64{0: {0.73096776, 0.831441}, 1: {0.7308782, 0.100473166}, -5: {0.26930094, 0.36343312}, -7050416893500474145: {0.9000556, 0.30601585}} {
		r := newJavaRandom(seed)
		near(t, "first", math.Round(r.share()*1e6), math.Round(want[0]*1e6))
		near(t, "second", math.Round(r.share()*1e6), math.Round(want[1]*1e6))
	}
}

func TestBobbersInBubbles(t *testing.T) {
	for _, up := range []bool{true, false} {
		b, _, p, _ := pond(t, "")
		b.UseItem(p, false)
		e, h := b.bobber(p)
		b.until("the bobber is in the water", 60, func() bool { return h.swims })
		b.pass(60)
		at := blockAt(e.Body.Pos)
		b.blocks.Fill(at.X, 60, at.Z, at.X, 63, at.Z, fmt.Sprintf("bubble_column[drag=%t]", !up))
		low, high := 64.0, 63.0
		for range 60 {
			b.pass(1)
			low, high = min(low, e.Body.Pos.Y), max(high, e.Body.Pos.Y)
		}
		if up && high < 64.05 || !up && low > 63.5 {
			t.Errorf("with bubbles that rise (%v) it is between %v and %v", up, low, high)
		}
	}
}

func TestBobbersTellBlocks(t *testing.T) {
	b, _, p := bobberShore(t, "")
	feels := &bobberFeels{asks: b.data.ID("minecraft:block", "minecraft:fire")}
	b.SetFeeling(feels)
	b.blocks.Fill(-3, 64, 5, 3, 64, 12, "fire")
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65.5, Z: 4.5})
	b.pass(1)
	equal(t, "calls in the air", len(feels.inside), 0)
	b.until("it lies", 200, func() bool { return e.Body.OnGround })
	feels.inside = nil
	b.pass(3)
	equal(t, "calls of one that lies in a block", len(feels.inside), 3)
	equal(t, "place", feels.inside[2], e.Body.Pos)
}

func TestBobbersStickInCobwebs(t *testing.T) {
	b, _, p := bobberShore(t, "")
	b.blocks.Fill(-3, 64, 6, 3, 70, 7, "cobweb")
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 67.5, Z: 5.5})
	b.pass(1)
	equal(t, "place in the web", e.Body.Pos.Z, 6.5)
	b.pass(1)
	near(t, "way in the web", e.Body.Pos.Z, 6.5+0.92*0.25)
	b.pass(20)
	if e.Body.Pos.Z > 7 || e.Body.Pos.Y < 67 {
		t.Errorf("it got to %v", e.Body.Pos)
	}
}

// TestNoisesOfFishing follows what sculk hears.
func TestNoisesOfFishing(t *testing.T) {
	b, _, p, _ := pond(t, "")
	feels := &bobberFeels{asks: registry.None}
	b.SetFeeling(feels)
	heard := func(what string, want ...bobberNoise) {
		t.Helper()
		equal(t, what, fmt.Sprint(feels.noises), fmt.Sprint(want))
		feels.noises = nil
	}
	b.UseItem(p, false)
	e, h := b.bobber(p)
	heard("cast", bobberNoise{noise.Shoot, e.Body.Pos, p.Entity})
	b.audience.near = nil
	b.until("the bobber is in the water", 60, func() bool { return h.swims })
	heard("splash", bobberNoise{noise.Splash, e.Body.Pos, e})
	splash, ok := last[*out.Sound](b.audience.near)
	equal(t, "sound of the splash", ok && splash.Name == "minecraft:entity.generic.splash" && splash.Volume > 0.04 && splash.Volume < 0.08, true)
	b.pass(60)
	feels.noises = nil
	h.phase, h.left = coming, 1
	b.until("a bite", 20, func() bool { return h.phase == biting })
	// A bobber that floats falls into the water again and again. The bite itself makes no noise.
	feels.noises = slices.DeleteFunc(feels.noises, func(n bobberNoise) bool { return n.what == noise.Splash })
	heard("bite")
	b.UseItem(p, false)
	heard("catch", bobberNoise{noise.UseFinish, p.Body.Pos, p.Entity})

	cow := b.cow(0.5, 64, -4.5)
	b.UseItem(p, false)
	e, h = b.bobber(p)
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 65, Z: -6.5}})
	b.SetVelocity(e, geom.Vec3{Z: 1})
	feels.noises = nil
	b.until("the bobber hangs on the cow", 5, func() bool { return h.on == cow.ID })
	heard("hit", bobberNoise{noise.Land, e.Body.Pos, e})
}

// TestBobbersSplashWhileTheyFloat counts for some minutes. In the real game it is once in 19 or 20 ticks, and sculk hears all of it.
func TestBobbersSplashWhileTheyFloat(t *testing.T) {
	const ticks = 4000
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, _, e, h := biteFloats(t, version)
			feels := &bobberFeels{asks: registry.None}
			b.SetFeeling(feels)
			h.left = 2 * ticks
			b.pass(60)
			feels.noises, b.audience.near = nil, nil
			b.pass(ticks)
			splashes := 0
			for _, m := range b.audience.near {
				if m, ok := m.(*out.Sound); ok && m.Name == "minecraft:entity.generic.splash" {
					if splashes++; m.Volume <= 0 || m.Volume > 0.01 {
						t.Errorf("a splash as loud as %v", m.Volume)
					}
				}
			}
			for _, n := range feels.noises {
				if n.what != noise.Splash || n.by != e {
					t.Errorf("sculk hears %+v", n)
				}
			}
			if splashes < ticks/22 || splashes > ticks/17 || len(feels.noises) != splashes {
				t.Errorf("%d splashes, and sculk hears %d", splashes, len(feels.noises))
			}
		})
	}
}

// TestBobbersSplashOnce lets one hit a cow in the tick in which it touches the water of a fall.
func TestBobbersSplashOnce(t *testing.T) {
	b, _, p := bobberShore(t, "")
	feels := &bobberFeels{asks: registry.None}
	b.SetFeeling(feels)
	b.blocks.Fill(1, 64, 5, 1, 70, 12, "water")
	cow := b.cow(0.5, 64, 6.4)
	e, h := bobberAt(b, p, geom.Vec3{X: 0.9, Y: 65, Z: 4.4})
	feels.noises = nil
	b.until("it hangs on the cow", 5, func() bool { return h.on == cow.ID })
	b.pass(40)
	equal(t, "hangs on", h.on, cow.ID)
	splashes := 0
	for _, n := range feels.noises {
		if n.what == noise.Splash && n.by == e {
			splashes++
		}
	}
	equal(t, "splashes", splashes, 1)
}

func TestBreezesDeflectBobbers(t *testing.T) {
	for _, version := range versions {
		for _, refuses := range []bool{false, true} {
			t.Run(version, func(t *testing.T) {
				b, x, p := bobberShore(t, version)
				x.do = func(*Impact) bool { return !refuses }
				breeze, _ := b.put("breeze", 0.5, 64, 6.5)
				breeze.Still = true
				e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 5.4})
				b.audience.near = nil
				b.pass(1)
				near(t, "place", e.Body.Pos.Z, 5.4-0.5)
				heard := 0
				for _, m := range b.audience.near {
					if m, ok := m.(*out.Sound); ok && m.Name == "minecraft:entity.breeze.deflect" {
						equal(t, "loudness", [2]float32{m.Volume, m.Pitch}, [2]float32{1, 1})
						equal(t, "category", m.Source, sourceHostile)
						equal(t, "who sounds", m.Entity, int32(breeze.ID))
						heard++
					}
				}
				if refuses {
					near(t, "speed of one that flies on", e.Body.Vel.Z, 1)
				} else {
					near(t, "speed", e.Body.Vel.Z, -0.5*0.92)
				}
				equal(t, "sounds", heard == 1, !refuses)
				b.pass(10)
				equal(t, "hangs on", h.on, 0)
				if past := e.Body.Pos.Z > 7; past != refuses {
					t.Errorf("it gets to %v", e.Body.Pos)
				}
				if len(x.met) == 0 || x.met[0].Entity != breeze {
					t.Fatalf("questions %+v", x.met)
				}
				for _, m := range x.met[1:] {
					equal(t, "asked again about", m.Entity, nil)
				}
			})
		}
	}
}

func TestBobbersBurn(t *testing.T) {
	b, _, p := bobberShore(t, "")
	b.blocks.Fill(-3, 64, 5, 3, 64, 5, "fire")
	e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 64.5, Z: 4.5})
	burns := func(what string, want bool) {
		t.Helper()
		equal(t, what, e.Flag(b.known.flags, flagBurning), want)
		equal(t, what+" for commands", Fire(e) > 0, want)
	}
	burns("cold", false)
	b.pass(1)
	equal(t, "ticks", h.fire, flameFire)
	burns("in the fire", true)
	b.until("it lies", 60, func() bool { return e.Body.OnGround })
	was := h.fire
	b.pass(10)
	equal(t, "ticks later", h.fire, was-10)
	b.pass(int(h.fire))
	burns("burnt out", false)
	b.SetAlight(e, true)
	b.pass(1)
	equal(t, "flames that a plugin wants", e.Flag(b.known.flags, flagBurning), true)
	b.SetAlight(e, false)
	SetFire(e, 100)
	b.pass(1)
	burns("lit", true)
	at := blockAt(e.Body.Pos)
	b.blocks.Put(at.X, at.Y, at.Z, "water")
	b.pass(2)
	burns("in the water", false)

	b, _, p = bobberShore(t, "")
	weather := biteWeather(t, b)
	e, _ = bobberAt(b, p, geom.Vec3{X: 0.5, Y: 70, Z: 5.5})
	SetFire(e, 100)
	weather("plains", false, true)
	b.pass(1)
	burns("under a clear sky", true)
	weather("plains", true, true)
	b.pass(1)
	burns("in the rain", false)

	// While it hangs, neither water nor rain puts it out.
	cow := b.cow(0.5, 64, 6.5)
	b.UseItem(p, false)
	e, h = bobberTo(b, p, cow)
	equal(t, "hangs on", h.on, cow.ID)
	at = blockAt(e.Body.Pos)
	b.blocks.Put(at.X, at.Y, at.Z, "water")
	SetFire(e, 100)
	b.pass(99)
	burns("while it hangs", true)
	b.pass(1)
	burns("burnt out while it hangs", false)
}

func TestBobbersDrift(t *testing.T) {
	b, _, p := bobberShore(t, "")
	for i := range int32(7) {
		b.blocks.Fill(-3, 64, 5+i, 3, 64, 5+i, fmt.Sprintf("water[level=%d]", i+1))
	}
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 64.5, Z: 5.5})
	b.SetVelocity(e, geom.Vec3{})
	b.pass(60)
	if e.Body.Pos.Z < 7.5 {
		t.Errorf("the current only took it to %v", e.Body.Pos)
	}
}

// TestBobbersTurnAsMeasured: speeds and turns of bobbers of the official server in one tick, and in the next.
func TestBobbersTurnAsMeasured(t *testing.T) {
	b, _, p := bobberShore(t, "")
	for _, c := range []struct {
		speed     geom.Vec3
		yaw       float64
		pitch, to float64
	}{
		{geom.Vec3{X: 0.6256, Y: -0.9261, Z: -0.6792}, 137.35, -45.08, -45.27},
		{geom.Vec3{X: -0.7646, Y: -0.2886, Z: 0.7629}, -45.06, -14.96, -15.25},
		{geom.Vec3{X: -0.7034, Y: -0.2931, Z: 0.7019}, -45.06, -15.25, -15.81},
		{geom.Vec3{X: 1.0857, Y: -0.2710}, 90, -14.02, -14.31},
		{geom.Vec3{Y: 3.0476, Z: 0.6188}, 0, 78.52, 78.50},
	} {
		b.UseItem(p, false)
		e, _ := b.bobber(p)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 70, Z: 6.5}, Rot: geom.Rot{Yaw: float32(c.yaw), Pitch: float32(c.pitch)}})
		b.SetVelocity(e, c.speed)
		b.pass(1)
		if yaw, pitch := float64(e.Body.Rot.Yaw), float64(e.Body.Rot.Pitch); math.Abs(yaw-c.yaw) > 0.02 || math.Abs(pitch-c.to) > 0.02 {
			t.Errorf("with %v it turns from %v %v to %v %v, want pitch %v", c.speed, c.yaw, c.pitch, yaw, pitch, c.to)
		}
		equal(t, "head for the clients", e.Body.HeadYaw, 0)
		b.exit(e, entity.Discarded)
	}
}

// TestBobbersHookAsMeasured: how a bobber of the official server came to its seat on a cow. In the tick of the hit it weighs nothing.
func TestBobbersHookAsMeasured(t *testing.T) {
	b, _, p := bobberShore(t, "")
	cow := b.cow(0.5, 64, 6.5)
	b.UseItem(p, false)
	e, h := b.bobber(p)
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5 - 1.1143, Y: 65.3190, Z: 6.5}})
	b.SetVelocity(e, geom.Vec3{X: 0.9988, Y: -0.2769})
	e.Age = 1
	for i, want := range []struct{ at, speed geom.Vec3 }{
		{geom.Vec3{X: 0.5 - 0.1155, Y: 65.0421, Z: 6.5}, geom.Vec3{X: 0.9189, Y: -0.2548}},
		{geom.Vec3{X: 0.5 - 0.1155, Y: 65.0421, Z: 6.5}, geom.Vec3{}},
		{geom.Vec3{X: 0.5, Y: 65.12, Z: 6.5}, geom.Vec3{}},
	} {
		b.pass(1)
		equal(t, "hangs on", h.on, cow.ID)
		if between(e.Body.Pos, want.at) > 1e-7 || between(e.Body.Vel, want.speed) > 1e-7 {
			t.Errorf("tick %d: it is at %v with %v, want %v with %v", i, e.Body.Pos, e.Body.Vel, want.at, want.speed)
		}
	}
}

// TestBobbersReachFartherWithTime: a young bobber has to touch a being, and one that has flown for a while passes by it at up to 0.3 blocks.
func TestBobbersReachFartherWithTime(t *testing.T) {
	for _, c := range []struct {
		age   int32
		off   float64
		hooks bool
	}{{0, 0.05, false}, {0, -0.05, true}, {3, 0.2, false}, {5, 0.25, false}, {5, 0.15, true}, {30, 0.25, true}, {30, 0.35, false}} {
		b, _, p := bobberShore(t, "")
		cow := b.cow(0.5, 64, 6.5)
		box := cow.Body.Box()
		e, h := bobberAt(b, p, geom.Vec3{X: box.Max.X + c.off, Y: 65, Z: box.Min.Z - 0.5})
		e.Age = c.age
		b.pass(1)
		equal(t, fmt.Sprintf("hooks at the age of %d from %v beside it", c.age, c.off), h.on == cow.ID, c.hooks)
	}
}

func TestBobbersStopAtWalls(t *testing.T) {
	const wall = 9
	b, x, p := bobberShore(t, "")
	b.blocks.Fill(-40, 64, wall, 40, 75, wall, "stone")
	for i := range 400 {
		z := wall - 0.3 - float64(i)*0.013
		b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: z}, geom.Rot{Yaw: float32(i%41 - 20), Pitch: float32(i%60 - 30)})
		b.level.Ents.(*entity.Index).Moved(p.Entity)
		b.pass(1)
		x.met = nil
		equal(t, "casts", b.UseItem(p, false), true)
		e, h := b.bobber(p)
		for range 60 {
			// It strikes a block in every tick in which its middle would get there.
			want, from := len(x.met), e.Body
			if _, ok := b.rooms[0].space.Trace(from.Pos, plus(from.Pos, from.Vel)); ok && from.Vel != (geom.Vec3{}) {
				want++
			}
			b.pass(1)
			if len(x.met) != want {
				t.Fatalf("cast %d, %v from the wall, at %v: %d strikes, want %d", i, wall-z, e.Body.Pos, len(x.met), want)
			}
		}
		// One that begins inside of the face of the wall may stay on a block of it.
		if hangs := i < 10 && e.Body.Pos.Y == 65 && e.Body.Vel == (geom.Vec3{}); e.Body.Pos.Z > wall || !bobberLies(e) && !hangs || h.on != 0 {
			t.Fatalf("cast %d, %v from the wall, strikes %+v: %+v", i, wall-z, x.met, e.Body)
		}
		b.UseItem(p, false)
	}
}

// TestBobbersSlowDownBeforeBlocks: the speed of one that would get into a block becomes the square of the distance.
func TestBobbersSlowDownBeforeBlocks(t *testing.T) {
	b, x, p := bobberShore(t, "")
	b.blocks.Fill(-3, 64, 8, 3, 70, 8, "stone")
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 66.5, Z: 7.5})
	e.Set(b.known.noGravity, true)
	b.pass(1)
	near(t, "way", e.Body.Pos.Z, 7.5+0.5*0.5)
	near(t, "speed", e.Body.Vel.Z, 0.5*0.5*0.92)
	equal(t, "strikes", len(x.met), 1)
	b.pass(1)
	near(t, "its box stops it", e.Body.Pos.Z, 8-float64(e.Body.Size.Width)/2)
	equal(t, "speed at the wall", e.Body.Vel, geom.Vec3{})
	equal(t, "strikes when only its box touches", len(x.met), 1)
}

func TestBobbersStrikeBlocks(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		b, x, p := bobberShore(t, "")
		x.do = func(*Impact) bool { return !refuses }
		feels := &bobberFeels{}
		b.SetFeeling(feels)
		b.blocks.Fill(-3, 64, 8, 3, 70, 8, "stone")
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 66.5, Z: 6.8})
		b.pass(100)
		equal(t, "lies", bobberLies(e), true)
		wall, ground := 0, 0
		for i, m := range x.met {
			switch {
			case m.Block == geom.BlockPos{Y: 66, Z: 8} && m.Face == geom.North:
				wall++
			case m.Block == geom.BlockPos{Y: 63, Z: 7} && m.Face == geom.Up:
				ground++
			default:
				t.Errorf("strike %d: %+v", i, m)
			}
		}
		if wall == 0 || ground == 0 {
			t.Errorf("%d questions about the wall, %d about the ground", wall, ground)
		}
		if refuses {
			equal(t, "refused strikes", len(feels.at), 0)
			continue
		}
		equal(t, "strikes", len(feels.at), len(x.met))
		equal(t, "struck", feels.at[0], x.met[0].Block)
		equal(t, "struck by", feels.by, e)

		was := len(feels.at)
		x.do = func(*Impact) bool { b.exit(e, entity.Discarded); return true }
		h.meets = true
		b.tend(b.level, e.ID)
		equal(t, "strikes of a bobber that is gone", len(feels.at), was)
	}
}

func TestBobbersHookTheFirst(t *testing.T) {
	for _, first := range []float64{8.5, 6.5} {
		b, _, p := bobberShore(t, "")
		near, far := b.cow(0.5, 64, first), b.cow(0.5, 64, 15-first)
		if first > 8 {
			near = far
		}
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.SetVelocity(e, geom.Vec3{Z: 5})
		b.pass(1)
		equal(t, "hooks", h.on, near.ID)

		b.exit(e, entity.Discarded)
		b.pass(1)
		b.blocks.Fill(-3, 64, 5, 3, 70, 5, "stone")
		e, h = bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.SetVelocity(e, geom.Vec3{Z: 5})
		b.pass(20)
		equal(t, "hooks through a wall", h.on, 0)
	}
}

func TestWhatBobbersHook(t *testing.T) {
	kinds := map[string]bool{
		"cow": true, "zombie": true, "shulker": true, "squid": true, "item": true,
		"oak_boat": true, "oak_chest_boat": true, "bamboo_raft": true, "minecart": true, "hopper_minecart": true, "tnt_minecart": true,
		"end_crystal": true, "cushion": true, "tnt": true, "falling_block": true,
		"fireball": true, "small_fireball": true, "dragon_fireball": true, "wither_skull": true, "wind_charge": true, "shulker_bullet": true,

		"arrow": false, "trident": false, "snowball": false, "egg": false, "firework_rocket": false, "eye_of_ender": false, "fishing_bobber": false,
		"experience_orb": false, "area_effect_cloud": false, "evoker_fangs": false, "marker": false, "interaction": false, "text_display": false,
	}
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			for name, hooks := range kinds {
				b, x, p := bobberShore(t, version)
				if b.Types.ID(key.MC(name)) == registry.None {
					if version != "" && (name != "cushion" || version >= "26.3") {
						t.Errorf("no type %s", name)
					}
					continue
				}
				stone := b.env.Items.Encode(b.stack("stone", 1))
				o, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 66, Z: 5.5})).Put("Item", stone).Put("PickupDelay", int16(1000)))
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Enter(o, b.level); err != nil {
					t.Fatal(err)
				}
				e, h := bobberTo(b, p, o)
				want := int32(0)
				if hooks {
					want = int32(o.ID) + 1
				}
				equal(t, name+" is there", alive(o), true)
				equal(t, name+" hangs on it", h.on == o.ID, hooks)
				equal(t, name+" for the clients", b.bobberHooks(e), want)
				equal(t, name+" was asked for", len(x.met) > 0 && x.met[0].Entity == o, hooks)
			}
		})
	}
}

func TestBobbersSpareTheirOwner(t *testing.T) {
	b, _, p := bobberShore(t, "")
	q, _ := b.join("Bela", 2.5, 64, 6.5)
	boat, cow := b.launch("oak_boat", 0.5, 64, 6.5), b.cow(-3.5, 64, 6.5)
	throw := func(who string, o *entity.Entity, hooks bool) {
		t.Helper()
		e, h := bobberTo(b, p, o)
		equal(t, who, h.on == o.ID, hooks)
		b.exit(e, entity.Discarded)
		b.pass(1)
	}
	throw("a player", q.Entity, true)
	throw("a boat", boat, true)
	throw("a cow", cow, true)
	throw("oneself", p.Entity, false)
	b.Ride(q.Entity, boat)
	throw("somebody in a boat", q.Entity, true)
	b.Ride(p.Entity, boat)
	b.Ride(cow, p.Entity)
	b.pass(1)
	equal(t, "riders of the boat", len(boat.Riders), 2)
	equal(t, "riders of the owner", len(p.Riders), 1)
	throw("oneself in a boat", p.Entity, false)
	throw("the own boat", boat, false)
	throw("somebody in the own boat", q.Entity, false)
	throw("what rides on the owner", cow, false)
	b.SetMode(q, Spectator)
	throw("a spectator", q.Entity, false)
}

func TestRefusedBobbersFlyOn(t *testing.T) {
	frames, cows := 0, 0 // one that begins a tick inside of the margin of something does not meet it
	for i := range 40 {
		b, x, p := bobberShore(t, "")
		x.do = func(h *Impact) bool { return h.Entity == nil }
		b.blocks.Fill(-3, 64, 9, 3, 70, 9, "stone")
		first, second := b.frame(t, "item_frame", geom.BlockPos{Y: 66, Z: 8}, geom.North), b.cow(0.5, 65.5, 7.5)
		second.Set(b.known.noGravity, true)
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 66.75, Z: 4.5 + float64(i)/40})
		b.pass(60)
		asked := map[*entity.Entity]int{}
		for _, m := range x.met {
			if m.Entity != nil {
				asked[m.Entity]++
			}
		}
		frames, cows = frames+asked[first], cows+asked[second]
		if asked[first] > 1 || asked[second] > 1 || e.Body.Pos.Z < 8.5 {
			t.Errorf("throw %d: asked for %v, it gets to %v", i, asked, e.Body.Pos)
		}
		equal(t, "hangs on", h.on, 0)
		equal(t, "for the clients", b.bobberHooks(e), 0)
		equal(t, "lies", bobberLies(e), true)
	}
	if frames < 30 || cows < 36 {
		t.Errorf("%d of 40 met the cow, and %d the frame behind it", cows, frames)
	}
}

func TestBobbersFollowAndFall(t *testing.T) {
	for name, let := range map[string]func(b *lab, q *Player){
		"dies":      func(b *lab, q *Player) { b.Kill(q.Entity) },
		"leaves":    func(b *lab, q *Player) { b.Leave(q) },
		"spectator": func(b *lab, q *Player) { b.SetMode(q, Spectator) },
		"other level": func(b *lab, q *Player) {
			b.Move(q.Entity, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}})
		},
	} {
		b, _, p := bobberShore(t, "")
		q, _ := b.join("Bela", 0.5, 64, 6.5)
		e, h := bobberTo(b, p, q.Entity)
		equal(t, name+": hangs on", h.on, q.ID)
		b.pass(1)
		for range 10 {
			b.Walk(q, plus(q.Body.Pos, geom.Vec3{X: 0.2}), true)
			b.pass(1)
			equal(t, name+": place", e.Body.Pos, plus(q.Body.Pos, geom.Vec3{Y: float64(q.Body.Size.Height) * bobberSeat}))
		}
		let(b, q)
		b.pass(1)
		equal(t, name+": is there", alive(e), true)
		equal(t, name+": hangs on nothing", h.on, 0)
		equal(t, name+": for the clients", b.bobberHooks(e), 0)
		b.pass(20)
		equal(t, name+": height", e.Body.Pos.Y, 64)
		equal(t, name+": lies", bobberLies(e), true)
	}
}

func TestBobbersFollowBeings(t *testing.T) {
	b, _, p := bobberShore(t, "")
	cow := b.cow(0.5, 64, 6.5)
	e, h := bobberTo(b, p, cow)
	from, hit := cow.Body.Pos, e.Body.Pos
	b.pass(1)
	equal(t, "place in the next tick", e.Body.Pos, hit)
	equal(t, "speed in the next tick", e.Body.Vel, geom.Vec3{})
	for range 20 {
		b.SetVelocity(cow, geom.Vec3{X: 0.2})
		was := cow.Body.Pos
		b.pass(1)
		equal(t, "place", e.Body.Pos, plus(was, geom.Vec3{Y: float64(cow.Body.Size.Height) * bobberSeat}))
	}
	if cow.Body.Pos.X < from.X+1 {
		t.Errorf("the cow only got to %v", cow.Body.Pos)
	}
	b.rules.off["minecraft:mob_drops"] = true // or it hangs on the meat
	b.Kill(cow)
	b.pass(20)
	equal(t, "hangs on a dead cow", h.on, 0)
	equal(t, "lies", bobberLies(e), true)
}

// TestHangingAgain: a plugin may say in every tick what hangs on a bobber.
func TestHangingAgain(t *testing.T) {
	b, _, p := bobberShore(t, "")
	cow := b.cow(0.5, 64, 6.5)
	b.UseItem(p, false)
	e, _ := b.bobber(p)
	for range 10 {
		Hang(e, cow)
		b.pass(1)
	}
	was := cow.Body.Pos
	Hang(e, cow)
	b.pass(1)
	equal(t, "place", e.Body.Pos, plus(was, geom.Vec3{Y: float64(cow.Body.Size.Height) * bobberSeat}))
	pig, from := b.cow(3.5, 64, 6.5), e.Body.Pos
	Hang(e, pig)
	b.pass(1)
	equal(t, "place in the first tick on another one", e.Body.Pos, from)
}

// TestBobbersMissWhatIsGone lets a listener take away what a bobber has just met.
func TestBobbersMissWhatIsGone(t *testing.T) {
	for name, do := range map[string]func(b *lab, o *entity.Entity){
		"removed": func(b *lab, o *entity.Entity) { b.exit(o, entity.Discarded) },
		"other level": func(b *lab, o *entity.Entity) {
			b.Move(o, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}})
		},
	} {
		b, x, p := bobberShore(t, "")
		x.do = func(h *Impact) bool {
			if h.Entity != nil {
				do(b, h.Entity)
			}
			return true
		}
		cow := b.cow(0.5, 64, 6.5)
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.until("it meets the cow", 5, func() bool { return len(x.met) > 0 })
		h.met, h.meets = impact{other: cow.ID}, true
		b.tend(b.level, e.ID)
		equal(t, name+": questions", len(x.met), 1)
		equal(t, name+": hangs on", h.on, 0)
		equal(t, name+": for the clients", b.bobberHooks(e), 0)
		b.pass(30)
		equal(t, name+": lies", bobberLies(e), true)
	}
}

func TestBobbersInWaterHookNothing(t *testing.T) {
	b, _, p, _ := pond(t, "")
	cow := b.cow(0.5, 62.5, 10.5)
	e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 63.2, Z: 9.6})
	b.pass(1)
	equal(t, "hooks when it is in the water already", h.on, 0)
	equal(t, "swims", h.swims, true)
	b.exit(e, entity.Discarded)
	e, h = bobberAt(b, p, geom.Vec3{X: 0.5, Y: 63.2, Z: 5.5})
	b.pass(1)
	b.SetVelocity(e, geom.Vec3{Z: 1})
	b.pass(20)
	equal(t, "hooks later", h.on, 0)
	if e.Body.Pos.Z < cow.Body.Pos.Z {
		t.Errorf("it only got to %v, the cow is at %v", e.Body.Pos, cow.Body.Pos)
	}
}

// TestBobbersStayOnTheGround: in the real game they lie there for good, and touch the ground in every other tick.
func TestBobbersStayOnTheGround(t *testing.T) {
	b, x, p := bobberShore(t, "")
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 64.2, Z: 5.5})
	b.until("it lies", 60, func() bool { return bobberLies(e) })
	at, asked := e.Body.Pos, len(x.met)
	for range 4000 {
		was := e.Body.OnGround
		b.pass(1)
		if e.Body.OnGround == was || !bobberLies(e) || e.Body.Pos != at {
			t.Fatalf("after %d ticks: %+v", e.Age, e.Body)
		}
	}
	equal(t, "strikes", len(x.met), asked)
	under := blockAt(at)
	b.blocks.Fill(under.X-1, 63, under.Z-1, under.X+1, 63, under.Z+1, "air")
	b.pass(60)
	near(t, "height", e.Body.Pos.Y, 63)
}

func TestBobbersWaitForChunks(t *testing.T) {
	for _, name := range []string{"air", "water"} {
		b, _, p := bobberShore(t, "")
		b.blocks.Fill(-3, 64, 12, 3, 67, 20, name)
		b.blocks.Radius = 1 // chunks, so the last blocks are at 15
		from, speed := geom.Vec3{X: 0.5, Y: 66, Z: 15.8}, geom.Vec3{Z: 1}
		e, h := bobberAt(b, p, from)
		b.pass(5)
		if name == "water" {
			speed.Z = 0.3 // it falls in where it is
		}
		equal(t, name+": place", e.Body.Pos, from)
		equal(t, name+": speed", e.Body.Vel, speed)
		b.blocks.Radius = 8
		b.pass(1)
		want, swims := 0.92, false
		if name == "water" {
			want, swims = 0.3*0.9*0.92, true
		}
		near(t, name+": speed afterwards", e.Body.Vel.Z, want)
		equal(t, name+": swims", h.swims, swims)
	}
}

func TestBobbersAreNotSaved(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			b.UseItem(p, false)
			e, h := b.bobber(p)
			b.until("the bobber is in the water", 60, func() bool { return h.swims })
			equal(t, "saved", len(b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))), 0)
			if err := b.Rewrite(e, b.Save(e).Put("BukkitValues", nbt.NewCompound().Put("a", int32(1)))); err != nil {
				t.Fatal(err)
			}
			equal(t, "logic", e.Logic, any(h))
			SetFleeting(e, false) // a plugin may ask for that
			equal(t, "saved afterwards", len(b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))), 0)
			equal(t, "owner for the clients", b.Data(e), int32(p.ID))
			h.phase, h.left = coming, 1
			b.until("it bites", 5, func() bool { return h.phase == biting })
		})
	}
}

func TestBobbersDoNotAllocate(t *testing.T) {
	b, _, p, _ := pond(t, "")
	b.blocks.Fill(-20, 63, 20, 20, 63, 30, "stone")
	cow := b.cow(0.5, 64, 22.5)
	b.UseItem(p, false)
	e, h := b.bobber(p)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	var dst []tick.Intent
	for name, c := range map[string]struct {
		at    geom.Vec3
		on    entity.ID
		phase phase
		quiet bool // nobody sees or hears the water move
	}{
		"waits": {at: geom.Vec3{X: 0.5, Y: 63.7, Z: 8.5}}, "comes": {at: geom.Vec3{X: 0.5, Y: 63.7, Z: 8.5}, phase: coming},
		"bites": {at: geom.Vec3{X: 0.5, Y: 63.3, Z: 8.5}, phase: biting, quiet: true}, "lies": {at: geom.Vec3{X: 0.5, Y: 64, Z: 25.5}, quiet: true},
		"hangs": {at: geom.Vec3{X: 0.5, Y: 64, Z: 25.5}, on: cow.ID, quiet: true},
	} {
		b.Move(e, Place{Level: b.level, Pos: c.at})
		b.SetVelocity(e, geom.Vec3{})
		h.on, h.nibble = c.on, nibble{phase: c.phase, left: 1 << 30}
		round := func() {
			dst = h.act(w, e, dst[:0])
			b.settle(e)
			if c.quiet {
				h.splash = 0
				b.tend(b.level, e.ID)
			}
		}
		for range 5 {
			round()
		}
		if n := testing.AllocsPerRun(5, func() {
			for range 100 {
				round()
			}
		}); n != 0 {
			t.Errorf("%s: %v allocations in 100 ticks", name, n)
		}
		equal(t, name+": hangs on", h.on, c.on)
	}
}
