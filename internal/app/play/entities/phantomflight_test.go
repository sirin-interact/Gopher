package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// glides lets a phantom fly towards a place without a will of its own.
func (b *lab) glides(e *entity.Entity, to geom.Vec3, n int) {
	x := e.Logic.(*Mob).Nature.(*Phantom)
	for range n {
		th := b.skyThought(e)
		th.w.space = b.rooms[0].space
		x.to, x.flies, e.Body.Vel = to, true, halted(e.Body.Vel)
		phantomGlides(th, gait{})
	}
}

// decides runs one look of a phantom.
func (b *lab) decides(e *entity.Entity) {
	th := b.skyThought(e)
	th.w.space, e.Age = b.rooms[0].space, 0
	phantomActs(th)
}

// The numbers of these flights are those of the official server.
func TestPhantomsFly(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	e, m := b.put("phantom", 0.5, 100, 0.5)
	x := m.Nature.(*Phantom)
	done := 0
	for _, c := range []struct {
		ticks int
		way   float64
		yaw   float32
	}{{1, 0.0017, -4}, {12, 0.0878, -48}, {22, 0.1403, -88}, {24, 0.1664, -90}, {34, 0.3385, -90}, {59, 0.6017, -90}, {119, 0.9741, -90}, {208, 1.3230, -90}} {
		for range c.ticks - done - 1 {
			b.glides(e, geom.Vec3{X: 1055, Y: 100, Z: 0.5}, 1)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 100, Z: 0.5}, e.Body.Rot)
		}
		was := e.Body.Pos
		b.glides(e, geom.Vec3{X: 1055, Y: 100, Z: 0.5}, 1)
		done = c.ticks
		if way := math.Sqrt(between(was, e.Body.Pos)); math.Abs(way-c.way) > 1e-3 || math.Abs(float64(e.Body.Rot.Yaw-c.yaw)) > 0.2 {
			t.Errorf("after %d ticks it flies %.4f blocks in a tick and looks at %.2f, want %.4f and %.0f", c.ticks, way, e.Body.Rot.Yaw, c.way, c.yaw)
		}
	}

	// Somebody who is far below is too steep for it: it first gets away from there.
	b.setPlace(e, geom.Vec3{X: 3.95761, Y: 91.13517, Z: 0.54779}, geom.Rot{Yaw: -81.8221})
	e.Body.Vel, x.pace = geom.Vec3{X: 0.207909, Y: -0.137814, Z: 0.010811}, 0.49072
	for i, c := range []struct {
		at         geom.Vec3
		yaw, pitch float32
	}{
		{geom.Vec3{X: 7.8426, Y: 83.9695, Z: 0.6011}, -85.517, -72.938}, {geom.Vec3{X: 9.95, Y: 72.5532, Z: 0.6116}, -50.241, -63.015},
		{geom.Vec3{X: 11.3986, Y: 68.9474, Z: 0.8296}, 29.759, -25.389}, {geom.Vec3{X: 9.1864, Y: 68.351, Z: 0.9176}, 95.598, -26.609},
	} {
		b.glides(e, geom.Vec3{Y: 64.9}, 20)
		if off := math.Sqrt(between(e.Body.Pos, c.at)); off > 0.01 || math.Abs(float64(between180(e.Body.Rot.Yaw-c.yaw))) > 0.1 || math.Abs(float64(e.Body.Rot.Pitch-c.pitch)) > 0.1 {
			t.Errorf("after %d ticks of a dive it is at %v and looks at %v, want %v, %v and %v", 20*i+20, e.Body.Pos, e.Body.Rot, c.at, c.yaw, c.pitch)
		}
	}
}

func TestPhantomsTurnAtWalls(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.blocks.Fill(10, 64, -20, 10, 120, 20, "stone")
	e, m := b.put("phantom", 5.5, 100, 0.5)
	to := geom.Vec3{X: 60, Y: 100, Z: 0.5}
	b.until("it hits the wall", 100, func() bool { b.glides(e, to, 1); return m.ground.X })
	b.glides(e, to, 1)
	if turn := math.Abs(float64(between180(e.Body.Rot.Yaw + 90))); math.Abs(turn-176) > 0.1 {
		t.Errorf("a wall turns it by %v degrees", turn)
	}
	near(t, "its pace after the wall", m.Nature.(*Phantom).pace, 0.125)
}

// Up to 26.3 the head is where the body was before the turn.
func TestPhantomHeads(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, _ *testSky) {
		e, _ := b.put("phantom", 0.5, 100, 0.5)
		b.glides(e, geom.Vec3{X: 60, Y: 100, Z: 0.5}, 5)
		head := float32(-20)
		if b.data.Version.Protocol < protocol26_4 {
			head = -16
		}
		equal(t, "head", e.Body.HeadYaw, head)
	})
}

func TestPhantomsHunt(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, sky *testSky) {
		sky.darkness = night
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("phantom", 0.5, 92, 0.5)
		x := m.Nature.(*Phantom)
		above := func(what string, least, ground int32) {
			t.Helper()
			if up := x.Anchor.Y - ground; up < least || up >= least+20 {
				t.Errorf("%s it circles %d blocks above the ground, want %d to %d", what, up, least, least+19)
			}
		}
		for round := range 3 {
			b.until("it has a target", 70, func() bool { return m.mind.target != 0 })
			above("when it has found somebody", 20, 64)
			x.Anchor.Y, x.shies = 0, phantomShies // it chooses both anew
			b.pass(8)
			equal(t, "swoops after 8 ticks", x.swoops && !x.dives, true)
			above("when it swoops", 20, 64)
			equal(t, "ticks until it looks for cats", x.shies, 0)
			b.pass(2)
			equal(t, "dives after 10 ticks", x.dives, true)
			near(t, "how far from the middle of its prey it wants to be", math.Sqrt(between(x.to, geom.Vec3{X: 0.5, Y: 64.9, Z: 0.5})), 0)
			b.SetHealth(p.Entity, 20)
			b.until("it bites", 200, func() bool { return p.Health < 20 })
			equal(t, "goes on for a look", x.dives && m.mind.target == p.ID, true)
			if round == 1 {
				b.setPlace(p.Entity, geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, geom.Rot{})
			}
			high := x.Anchor
			b.pass(2)
			equal(t, "2 ticks after the bite", [2]bool{x.dives, m.mind.target != 0}, [2]bool{})
			equal(t, "its circle 2 ticks after the bite", x.Anchor, high)
			b.pass(2)
			above("4 ticks after the bite", 10, -64) // these flat worlds do not know how high they are
			equal(t, "the middle of its circle", [2]int32{x.Anchor.X, x.Anchor.Z}, [2]int32{high.X, high.Z})
			b.pass(59)
			equal(t, "its target 63 ticks after the bite", m.mind.target, entity.ID(0))
			b.pass(1)
			equal(t, "its target 64 ticks after the bite", m.mind.target, p.ID)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.SetTarget(e, nil, AimByPlugin)
			x.dives, x.swoops, x.hunts = false, false, false
		}
	})
}

// phantomDiving puts a phantom into the world that dives at a player.
func (b *lab) phantomDiving(p *Player) (*entity.Entity, *Phantom) {
	b.t.Helper()
	e, m := b.put("phantom", 0.5, 92, 0.5)
	x := m.Nature.(*Phantom)
	b.until("it dives", 40, func() bool { return x.dives })
	b.pass(10)
	equal(b.t, "target", m.mind.target, p.ID)
	return e, x
}

func TestPhantomsGiveUp(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	p, _ := b.join("Anna", 0.5, 64, 0.5)

	e, x := b.phantomDiving(p)
	b.Hurt(e, b.skyBy(p), 1)
	b.pass(2)
	equal(t, "swoops after a hit", x.swoops, false)
	b.pass(2)
	equal(t, "dives after a hit", x.dives, false)
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.pass(6)
	equal(t, "swoops at once when a plugin sends it back", x.swoops, false)
	b.pass(6)
	equal(t, "swoops a little later", x.swoops, true)
	b.remove(e, entity.Discarded)

	e, x = b.phantomDiving(p)
	hit := &e.Logic.(*Mob).ground
	hit.Y = true
	b.decides(e)
	equal(t, "goes on when it touches a floor", x.swoops, true)
	hit.X, hit.Y = true, false
	b.decides(e)
	equal(t, "goes on at a wall", x.swoops, false)
	b.decides(e)
	equal(t, "dives after it has hit a wall", x.dives, false)
	b.remove(e, entity.Discarded)

	e, x = b.phantomDiving(p)
	b.blocks.Fill(-14, 72, -14, 14, 72, 14, "stone")
	b.pass(2)
	equal(t, "still dives when it sees nobody", x.dives, true)
	if up := x.Anchor.Y + 64; up < 10 || up > 29 {
		t.Errorf("it will circle %d blocks above the ground", up)
	}
	b.pass(200)
	equal(t, "still dives when it is on the roof", x.dives, true)
	equal(t, "health below a roof", p.Health, float32(20))
	b.blocks.Fill(-14, 72, -14, 14, 72, 14, "air")
	b.pass(4)
	equal(t, "dives on when it sees its prey again", x.dives, false)
	b.remove(e, entity.Discarded)

	e, x = b.phantomDiving(p)
	b.SetMode(p, Creative)
	b.pass(2)
	equal(t, "dives at somebody in creative mode", x.dives, false)
	b.remove(e, entity.Discarded)

	b.SetMode(p, Survival)
	e, m := b.put("phantom", 0.5, 92, 0.5)
	x = m.Nature.(*Phantom)
	b.until("it has a target", 40, func() bool { return m.mind.target != 0 })
	b.SetMode(p, Creative)
	b.pass(100)
	equal(t, "remembers whom it has found, and swoops", [2]bool{m.mind.target == p.ID, x.swoops}, [2]bool{true, false})
	b.SetMode(p, Survival)
	b.pass(10)
	equal(t, "swoops when it may hunt again", x.swoops, true)
}

// All cats close by hiss at a phantom, young ones too. Ocelots do not mind.
func TestPhantomsShunCats(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("phantom", 0.5, 92, 0.5)
	x := m.Nature.(*Phantom)
	shuns := func() (bool, int) {
		b.quiet()
		th := b.skyThought(e)
		x.shies = 0
		at := len(m.deeds)
		got := th.phantomShuns(x)
		n := len(m.deeds) - at
		m.deeds = m.deeds[:at]
		return got, n
	}
	wide := float64(e.Body.Size.Width)/2 + 16
	ocelot, _ := b.put("ocelot", 0.5, 88, 0.5)
	got, _ := shuns()
	equal(t, "an ocelot", got, false)
	b.remove(ocelot, entity.Discarded)
	c, k := b.put("cat", 0.5+wide+float64(ocelot.Body.Size.Width)/2-0.1, 92-16, 0.5+wide)
	got, n := shuns()
	equal(t, "a cat in the corner of a box of 16 blocks", got && n == 1, true)
	b.setPlace(c, geom.Vec3{X: 0.5 + wide + 1, Y: 92, Z: 0.5}, geom.Rot{})
	got, _ = shuns()
	equal(t, "a cat outside", got, false)
	b.setPlace(c, geom.Vec3{X: 5.5, Y: 92, Z: 0.5}, geom.Rot{})
	k.Growth = -24000
	other, _ := b.put("cat", -5.5, 92, 0.5)
	for _, far := range []float64{3, 9} { // whoever is nearer
		b.setPlace(other, geom.Vec3{X: 0.5 - far, Y: 92, Z: 0.5}, geom.Rot{})
		got, n = shuns()
		equal(t, "a cat and a kitten", got && n == 2, true)
	}
	looks := 0 // since the last one
	for ; !b.skyThought(e).phantomShuns(x); looks++ {
	}
	equal(t, "looks between two for cats", looks, 10)
}

func TestPhantomsCircle(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	e, m := b.put("phantom", 0.5, 200, 0.5)
	x := m.Nature.(*Phantom)
	b.decides(e)
	x.Anchor = geom.BlockPos{Y: 200}
	at := func() (wide, high, angle float64) {
		return math.Hypot(x.to.X, x.to.Z), x.to.Y - 200, math.Atan2(x.to.Z, x.to.X)
	}

	low, high, near, far, left := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1), 0
	for range 4000 { // a new circle each time
		x.circles = false
		b.decides(e)
		wide, up, _ := at()
		low, high, near, far = min(low, up), max(high, up), min(near, wide), max(far, wide)
		left += int(switched(x.left))
	}
	if low < -8 || low > -7.9 || high > 1 || high < 0.9 || near < 4.999 || near > 5.1 || far > 15.01 || far < 14.9 || left < 1700 || left > 2300 {
		t.Errorf("circles are %.2f to %.2f blocks wide and %.2f to %.2f high, %d of 4000 go left", near, far, low, high, left)
	}

	heights, widths, leaps, odd := 0, 0, 0, 0
	const looks = 400000
	for range looks { // far from the goal, so only chance changes it
		was := *x
		b.decides(e)
		if x.high != was.high {
			heights++
		}
		if x.wide != was.wide {
			widths++
			if x.wide != was.wide+1 && (x.wide != 5 || was.wide <= 14 || x.left == was.left) {
				odd++
			}
		}
		if x.angle != was.angle {
			leaps++
		}
		if x.wide > 15 || x.to != was.to && x.angle == was.angle {
			odd++
		}
	}
	for what, c := range map[string][2]int{"another height": {heights, 175}, "a wider circle": {widths, 125}, "another angle": {leaps, 225}} {
		if want := looks / c[1]; c[0] < want*85/100 || c[0] > want*115/100 {
			t.Errorf("%s in one of %d looks, want %d", what, looks/max(c[0], 1), c[1])
		}
	}
	equal(t, "odd changes", odd, 0)

	steps, early := 0, 0
	for range 200 { // at the goal it goes on by 15 degrees
		b.setPlace(e, plus(x.to, geom.Vec3{X: 1.9}), geom.Rot{})
		_, _, was := at()
		b.decides(e)
		_, _, is := at()
		turn := float64(between180(float32((is - was) * 180 / math.Pi)))
		if x.left {
			turn = -turn
		}
		steps += int(switched(math.Abs(turn-15) < 0.01))
		b.setPlace(e, plus(x.to, geom.Vec3{X: 2.1}), geom.Rot{})
		to := x.to
		b.decides(e)
		early += int(switched(x.to != to))
	}
	if steps < 185 || early > 15 {
		t.Errorf("%d of 200 steps are 15 degrees, and %d came too early", steps, early)
	}
}

// Phantoms do not want to get into the ground, and stay below roofs.
func TestPhantomsCircleAboveTheGround(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	e, m := b.put("phantom", 0.5, 80.5, 0.5)
	x := m.Nature.(*Phantom)
	looks := func(high float64) float64 {
		b.decides(e)
		x.wide, x.high, x.Anchor = 12, high, geom.BlockPos{Y: 83}
		x.next()
		angle := x.angle
		b.decides(e)
		if moved := math.Abs(math.Abs(x.angle-angle)-math.Pi/12) < 1e-9; moved != (x.high != high) {
			t.Errorf("from the height %v to %v, and to the next place: %v", high, x.high, moved)
		}
		return x.high
	}
	equal(t, "low goal in the air", looks(-7), -7)
	equal(t, "high goal in the air", looks(0), 0)
	for _, block := range []string{"stone", "short_grass", "water", "oak_leaves"} {
		b.blocks.Fill(-2, 79, -2, 2, 79, 2, block)
		equal(t, "low goal above "+block, looks(-7), -3)
		equal(t, "high goal above "+block, looks(0), 0)
	}
	b.blocks.Fill(-2, 79, -2, 2, 79, 2, "air")
	b.blocks.Fill(-2, 81, -2, 2, 81, 2, "glass")
	equal(t, "high goal below a roof", looks(0), -5)
	equal(t, "low goal below a roof", looks(-7), -7)
}

// After a hunt they circle above whatever is highest there: leaves and water, too.
func TestPhantomsCircleAboveRoofs(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{darkness: night})
	e, m := b.put("phantom", 0.5, 92, 0.5)
	x := m.Nature.(*Phantom)
	for name, top := range map[string]int32{"air": 64, "stone": 75, "oak_leaves": 75, "water": 75, "light": 64} {
		b.place(3, 74, 3, 3, 74, 3, name)
		b.level.Blocks.Column(geom.ChunkPos{}).BuildHeights()
		low, high := int32(math.MaxInt32), int32(0)
		for range 1000 {
			x.Anchor = geom.BlockPos{X: 3, Y: 200, Z: 3}
			b.skyThought(e).phantomLeaves(x)
			low, high = min(low, x.Anchor.Y), max(high, x.Anchor.Y)
		}
		equal(t, "circles above "+name, [2]int32{low - top, high - top}, [2]int32{10, 29})
	}
	b.level.Blocks.Column(geom.ChunkPos{}).Status = world.Partial // nobody knows yet how high it will be
	x.Anchor = geom.BlockPos{X: 3, Y: 200, Z: 3}
	b.skyThought(e).phantomLeaves(x)
	equal(t, "height of its circle where the land is not ready", x.Anchor.Y, 200)
}

func TestPhantomsRiseAboveTheSea(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.env.Sea = func(*tick.Level) int32 { return 90 }
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("phantom", 0.5, 92, 0.5)
	x, seen := m.Nature.(*Phantom), map[int32]int{}
	for range 1000 {
		b.skyThought(e).phantomRises(x, p.Entity)
		seen[x.Anchor.Y]++
	}
	for y := int32(80); y < 110; y++ {
		if want := y >= 90 && y < 104; (seen[y] > 0) != want {
			t.Errorf("%d of 1000 circles are at %d", seen[y], y)
		}
	}
	if seen[91] < 5*seen[90] {
		t.Errorf("%d circles are one above the sea and %d as high as it", seen[91], seen[90])
	}
}
