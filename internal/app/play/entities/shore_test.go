package entities

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

type shoreSky struct {
	testSky
	thunder bool
}

func (s *shoreSky) Thundering(*tick.Level) bool { return s.thunder }

// eachShore runs a test in a meadow of each version.
func eachShore(t *testing.T, sky shoreSky, test func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			own := sky
			b := newPackLab(t, v, &own.testSky)
			b.env.Sky = &own
			test(t, b)
		})
	}
}

// shorePond digs a basin with water in it, so deep that its surface is that of the meadow.
func (b *lab) shorePond(x0, z0, x1, z1, deep int32) {
	b.blocks.Fill(x0-1, 62-deep, z0-1, x1+1, 63, z1+1, "stone")
	b.blocks.Fill(x0, 64-deep, z0, x1, 63, z1, "water")
}

// shoreClear takes away everything that is no living being.
func (b *lab) shoreClear() {
	var list []*entity.Entity
	for e := range b.rooms[0].ents.All() {
		if LivingOf(e) == nil {
			list = append(list, e)
		}
	}
	for _, e := range list {
		b.exit(e, entity.Discarded)
	}
}

// shoreBiome makes a biome that of the whole world. It returns false when the version has none of that tag.
func (b *lab) shoreBiome(tag key.Key) bool {
	list := b.data.Tags[biomes][tag]
	if len(list) == 0 {
		return false
	}
	c := b.blocks.Column(geom.ChunkPos{})
	for i := range c.Sec {
		c.Sec[i].Biome = uint16(list[0])
	}
	return true
}

// shoreRain lets rain fall on everything, also through roofs.
func (b *lab) shoreRain() {
	b.t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](2<<20, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.blocks.Column(geom.ChunkPos{}).Dim.Bind(arena, states); err != nil {
		b.t.Fatal(err)
	}
	b.shoreBiome("minecraft:is_forest")
	b.env.Sky.(*shoreSky).raining = true
}

func (b *lab) shoreBlock(at geom.BlockPos) string {
	state, _ := b.level.Blocks.Get(at)
	return string(b.data.BlockOf(state).Key)
}

func (b *lab) shoreCount(name string) (at []geom.BlockPos) {
	for x := int32(-48); x <= 48; x++ {
		for y := int32(58); y <= 70; y++ {
			for z := int32(-48); z <= 48; z++ {
				if p := (geom.BlockPos{X: x, Y: y, Z: z}); b.shoreBlock(p) == name {
					at = append(at, p)
				}
			}
		}
	}
	return at
}

// shoreThought is what a being thinks with when nothing happens.
func (b *lab) shoreThought(e *entity.Entity) *thought {
	w := &b.workers[0]
	b.look(b.rooms[0]) // who has joined since the last tick
	w.enter(b.Entities, b.rooms[0])
	w.looked, e.Next = w.paths.Looked, e.Body
	return &thought{w: w, e: e, m: e.Logic.(*Mob), b: &e.Next}
}

// shoreEar refuses new beings, what beings do to blocks, what hurts them and what they turn into, and counts that.
type shoreEar struct {
	Quiet
	asked int
	why   Reason
}

func (x *shoreEar) no() bool {
	x.asked++
	return false
}

func (x *shoreEar) Hurting(*entity.Entity, *Hit) bool { return x.no() }
func (x *shoreEar) Spawning(_ *entity.Entity, _ *tick.Level, why Reason) bool {
	x.why = why
	return x.no()
}
func (x *shoreEar) Changing(*entity.Entity, geom.BlockPos, registry.State) bool { return x.no() }
func (x *shoreEar) Transforming(*entity.Entity, []*entity.Entity, string) bool  { return x.no() }

// TestShoreGoalsBegin asks each goal often enough to be sure. Water lies to the east.
func TestShoreGoalsBegin(t *testing.T) {
	const land, pond = 0.5, 6.5
	nothing := func(*lab, *entity.Entity, *Mob) {}
	carries := func(_ *lab, _ *entity.Entity, m *Mob) {
		switch x := m.Nature.(type) {
		case *Turtle:
			x.Eggs = true
		case *Frog:
			x.Pregnant = true
		}
	}
	cube := func(x, z float64, set func(x *Frog, o *entity.Entity)) func(*lab, *entity.Entity, *Mob) {
		return func(b *lab, _ *entity.Entity, m *Mob) { set(m.Nature.(*Frog), b.shoreCube("slime", x, z, 1)) }
	}
	sits := func(under bool) func(*lab, *entity.Entity, *Mob) {
		return func(b *lab, e *entity.Entity, m *Mob) {
			o, _ := b.put("cow", land, 64, land)
			if under {
				e, o = o, e
			}
			b.Seat(o, e)
			o.Body.OnGround, e.Body.OnGround = true, true
		}
	}
	frogLooksAround := func(x *shoreline) goal {
		return shoreNotices(0, func(m *Mob) *shoreEyes { return &m.Nature.(*Frog).shoreEyes }, x.frogFinds, frogWants)
	}
	for _, c := range []struct {
		name, mob string
		x         float64
		darkness  uint8
		set       func(*lab, *entity.Entity, *Mob)
		goal      func(x *shoreline) goal
		want      bool
	}{
		{"turtle to the water", "turtle", land, 0, nothing, func(*shoreline) goal { return turtleSeeksWater(0) }, true},
		{"turtle in the water", "turtle", pond, 0, nothing, func(*shoreline) goal { return turtleSeeksWater(0) }, false},
		{"turtle with eggs to the water", "turtle", land, 0, carries, func(*shoreline) goal { return turtleSeeksWater(0) }, false},
		{"turtle to seagrass", "turtle", land, 0, func(b *lab, _ *entity.Entity, _ *Mob) { b.blocks.Fill(4, 61, -2, 8, 63, 2, "seagrass") },
			func(*shoreline) goal { return turtleSeeksWater(0) }, false},
		{"turtle lays", "turtle", land, 0, carries, func(*shoreline) goal { return turtleLays(0) }, true},
		{"turtle lays far from home", "turtle", land, 0, func(b *lab, e *entity.Entity, m *Mob) {
			carries(b, e, m)
			m.Nature.(*Turtle).settles(geom.BlockPos{X: -12, Y: 64})
		}, func(*shoreline) goal { return turtleLays(0) }, false},
		{"drowned to the water by day", "drowned", land, 0, nothing, func(*shoreline) goal { return drownedSeeksWater(0) }, true},
		{"drowned to the water by night", "drowned", land, night, nothing, func(*shoreline) goal { return drownedSeeksWater(0) }, false},
		{"drowned up by night", "drowned", pond, night, nothing, func(*shoreline) goal { return drownedSurfaces(0) }, true},
		{"drowned up by day", "drowned", pond, 0, nothing, func(*shoreline) goal { return drownedSurfaces(0) }, false},
		{"frog croaks", "frog", land, 0, nothing, func(*shoreline) goal { return frogCroaks(0) }, true},
		{"frog croaks in the water", "frog", pond, 0, nothing, func(*shoreline) goal { return frogCroaks(0) }, false},
		{"frog jumps", "frog", land, 0, nothing, func(x *shoreline) goal { return frogLeaps(0, x) }, true},
		{"frog jumps with a rider", "frog", land, 0, sits(false), func(x *shoreline) goal { return frogLeaps(0, x) }, false},
		{"frog jumps off a mount", "frog", land, 0, sits(true), func(x *shoreline) goal { return frogLeaps(0, x) }, false},
		{"frog eats", "frog", land, 0, cube(-6.5, 0.5, func(*Frog, *entity.Entity) {}), frogLooksAround, true},
		{"frog eats across the corner", "frog", land, 0, cube(-8.5, -8.5, func(*Frog, *entity.Entity) {}), frogLooksAround, false},
		{"frog eats the one it missed", "frog", land, 0, cube(-6.5, 0.5, func(x *Frog, o *entity.Entity) { x.missed, x.leaves = o.ID, 1 }),
			frogLooksAround, false},
		{"frog eats the one it missed long ago", "frog", land, 0, cube(-6.5, 0.5, func(x *Frog, o *entity.Entity) { x.missed = o.ID }),
			frogLooksAround, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, known := newPackLab(t, "26.4.1", &testSky{darkness: c.darkness}), &shoreline{}
			known.find(b.Entities)
			b.blocks.Fill(-3, 63, -3, -2, 63, 3, "sand")
			b.shorePond(4, -2, 8, 2, 3)
			e, m := b.put(c.mob, c.x, map[float64]float64{land: 64, pond: 61}[c.x], land)
			b.pass(3)
			c.set(b, e, m)
			g, got := c.goal(known), false
			for range 3000 {
				if x, ok := m.Nature.(*Frog); ok {
					x.rests = 0
				}
				e.Age++
				if m.mind.way = m.mind.way[:0]; g.begin(b.shoreThought(e)) {
					got = true
					break
				}
			}
			equal(t, "begins", got, c.want)
		})
	}
}

func TestShoreGoalsGiveUp(t *testing.T) {
	b, known := newPackLab(t, "26.4.1", &testSky{}), &shoreline{}
	known.find(b.Entities)
	b.blocks.Put(1, 63, 0, "sand")
	b.shorePond(4, -2, 8, 2, 3)
	frog, f := b.put("frog", 0.5, 64, 0.5)
	turtle, u := b.put("turtle", 0.5, 64, 0.5)
	cube := b.shoreCube("slime", 3.5, 0.5, 1)
	b.pass(1)
	x, y := f.Nature.(*Frog), u.Nature.(*Turtle)
	for name, c := range map[string]struct {
		e    *entity.Entity
		g    goal
		set  func()
		tire func()
	}{
		"to the water":    {turtle, turtleSeeksWater(0), func() {}, func() { y.seeks = turtleGivesUp }},
		"to a nest":       {turtle, turtleLays(0), func() { y.Eggs, y.nest = true, geom.BlockPos{X: 1, Y: 64} }, func() { y.seeks = turtleGivesUp }},
		"without eggs":    {turtle, turtleLays(0), func() { y.Eggs, y.nest = true, geom.BlockPos{X: 1, Y: 64} }, func() { y.Eggs = false }},
		"to lay spawn":    {frog, frogLays(0), func() { x.Pregnant, x.spot = true, geom.BlockPos{X: 6, Y: 64} }, func() { x.waits = frogPatience }},
		"to eat":          {frog, frogEats(0), func() { x.snack, f.mind.target = cube.ID, cube.ID }, func() { x.hunted = frogPatience }},
		"without a way":   {frog, frogEats(0), func() { x.snack, f.mind.target = cube.ID, cube.ID }, func() { f.mind.failed = frogTries }},
		"what is no more": {frog, frogEats(0), func() { x.snack, f.mind.target = cube.ID, cube.ID }, func() { x.snack = 0 }},
	} {
		y.seeks, x.waits, x.hunted, f.mind.failed, x.missed = 0, 0, 0, 0, 0
		c.set()
		equal(t, name, c.g.stay(b.shoreThought(c.e)), true)
		c.tire()
		equal(t, name+", tired", c.g.stay(b.shoreThought(c.e)), false)
	}
}

func TestShoreSounds(t *testing.T) {
	for _, c := range []struct {
		mob  string
		wet  float64
		far  bool
		want map[string]int
	}{
		{"turtle", 0, false, map[string]int{}}, {"turtle", 1, false, map[string]int{"generic.splash": 1, "turtle.swim": 9}},
		{"axolotl", 1, false, map[string]int{"axolotl.swim": 2, "axolotl.splash": 1}}, {"drowned", 1, false, map[string]int{"hostile.splash": 1, "drowned.swim": 2}},
		{"drowned", 1, true, map[string]int{"hostile.splash": 1}},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.put(c.mob, 0.5, 64, 0.5)
		b.join("Anna", map[bool]float64{true: 60, false: 5}[c.far], 64, 0.5)
		b.pass(2)
		var x *shoreStroke
		switch n := m.Nature.(type) {
		case *Turtle:
			x = &n.shoreStroke
		case *Axolotl:
			x = &n.shoreStroke
		case *drownedLife:
			x = &n.shoreStroke
		}
		th, got := b.shoreThought(e), map[string]int{}
		b.audience.near, m.fluids.Water = nil, c.wet
		for range 9 {
			e.Next.Pos.X, e.Next.OnGround = e.Next.Pos.X+0.5, true
			x.goes(th)
		}
		b.carryOut(b.level, e.ID)
		for _, p := range b.audience.near {
			if p, ok := p.(*out.Sound); ok {
				got[strings.TrimPrefix(string(p.Name), "minecraft:entity.")]++
			}
		}
		equal(t, fmt.Sprintf("%+v", c), fmt.Sprint(got), fmt.Sprint(c.want))
	}
}

// The numbers are those of the official servers 1.21.11 and 26.4.1.
func TestShoreSoundsInTheWater(t *testing.T) {
	move := geom.Vec3{X: 0.3, Y: 0.1, Z: 0.4}
	force := math.Sqrt(0.2*0.25 + 0.01)
	for mob, want := range map[string]map[string]float64{
		"turtle":  {"turtle.swim": 0.525 * force, "generic.splash": 0.2 * force},
		"axolotl": {"axolotl.swim": 0.35 * force, "axolotl.splash": 0.2 * force},
		"drowned": {"drowned.swim": 0.35 * force, "hostile.splash": 0.2 * force},
		"frog":    {"generic.swim": 0.35 * force, "generic.splash": 0.2 * force},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.put(mob, 0.5, 64, 0.5)
		b.join("Anna", 5, 64, 0.5)
		b.pass(2)
		th, x := b.shoreThought(e), &shoreStroke{was: e.Next.Pos}
		b.audience.near, m.fluids.Water = nil, 1
		for i := range 400 {
			if i%2 == 0 {
				e.Next.Pos = plus(e.Next.Pos, move)
			} else {
				e.Next.Pos = plus(e.Next.Pos, overlay(move, -1, -1, -1))
			}
			x.goes(th)
		}
		b.carryOut(b.level, e.ID)
		heard, low, high := map[string]bool{}, float32(1), float32(1)
		for _, p := range b.audience.near {
			if p, ok := p.(*out.Sound); ok {
				name := strings.TrimPrefix(string(p.Name), "minecraft:entity.")
				if heard[name] = true; math.Abs(float64(p.Volume)-want[name]) > 1e-6 {
					t.Errorf("%s at %.4f, want %.4f", name, p.Volume, want[name])
				}
				low, high = min(low, p.Pitch), max(high, p.Pitch)
			}
		}
		if len(heard) != 2 || low < 0.6 || low > 0.8 || high < 1.2 || high > 1.4 {
			t.Errorf("%s makes %v at %.2f to %.2f", mob, heard, low, high)
		}
	}
}

func TestAxolotlsLoadInWater(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-3, -3, 3, 3, 3)
		b.join("Anna", 5.5, 64, 0.5)
		e, _ := b.put("axolotl", 0.5, 62, 0.5)
		e.Age = 5000
		saved := b.Save(e)
		b.exit(e, entity.Unloaded)
		e, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		b.enter(e, b.level)
		b.quiet()
		b.pass(3)
		equal(t, "age", e.Age > 5000, true)
		equal(t, "splashes", b.heard("minecraft:entity.axolotl.splash"), 0)
	})
}

func TestShoreBeingsAreComplete(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"axolotl", "turtle", "frog", "tadpole", "drowned"} {
			for _, wet := range []float64{0, 1} {
				for _, growth := range []int32{0, -100} {
					e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
					m := e.Logic.(*Mob)
					m.fluids.Water = wet
					b.SetGrowth(e, growth)
					for _, sound := range []string{"ambient", "hurt", "death", "swim", "splash"} {
						if m.kind.sound == nil {
							continue
						}
						if id, _, _ := m.kind.sound(m, sound); id != "" && b.data.ID(sounds, id) == registry.None {
							t.Errorf("no sound %s", id)
						}
					}
					if m.kind.diet != "" && len(m.kind.food) == 0 {
						t.Errorf("%s has no food", name)
					}
					b.again(e)
					b.pass(3)
					b.exit(e, entity.Discarded)
				}
			}
		}
		for _, id := range []key.Key{
			"entity.axolotl.attack", "entity.turtle.lay_egg", "entity.frog.tongue", "entity.frog.eat", "entity.frog.long_jump", "entity.frog.lay_spawn", "entity.tadpole.flop",
			"entity.tadpole.grow_up", "entity.drowned.shoot", "entity.tadpole.hurt", "entity.tadpole.death", "item.bucket.fill_axolotl", "item.bucket.fill_tadpole",
		} {
			if b.data.ID(sounds, "minecraft:"+id) == registry.None {
				t.Errorf("no sound %s", id)
			}
		}
		for _, event := range []string{"PARTICLES_AND_SOUND_DESTROY_BLOCK"} {
			if _, ok := b.data.LevelEvents[event]; !ok {
				t.Errorf("no event %s", event)
			}
		}
		for _, pose := range []string{"swimming", "croaking", "using_tongue", "long_jumping"} {
			if b.Types.Pose(pose) == 0 {
				t.Errorf("no pose %s", pose)
			}
		}
	})
}

// newShore is a coast with lakes in the world model, and with many of the beings that live there.
func newShore(t *testing.T, darkness uint8) (*lab, world.Slots) {
	t.Helper()
	b := newPackLab(t, "26.4.1", &testSky{darkness: darkness})
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-4); x < 4; x++ {
		for z := int32(-4); z < 4; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.place(-64, 55, -64, 63, 63, 63, "sand")
	for x := int32(-60); x < 50; x += 28 {
		for z := int32(-60); z < 50; z += 28 {
			b.place(x, 58, z, x+13, 63, z+13, "water")
			b.place(x+3, 64, z+3, x+3, 64, z+3, "lily_pad")
		}
	}
	for i := range 4 {
		b.join(fmt.Sprint("Player", i), float64(i*20-30), 64, float64(i*17-28))
	}
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 300 {
		name := []string{"axolotl", "turtle", "frog", "tadpole", "drowned", "slime"}[i%6]
		e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: r.Float64()*110 - 55, Y: 63, Z: r.Float64()*110 - 55}, Summoned)
		switch x := e.Logic.(*Mob).Nature.(type) {
		case *Turtle:
			x.Eggs = i%4 == 1
		case *Frog:
			x.Pregnant = i%4 == 2
		case *Tadpole:
			x.Age = tadpoleGrown - int32(i)
		case *Slime:
			x.become(b.Entities, e, 1)
		}
	}
	return b, arena
}

// TestShoreSwims lets each kind swim straight ahead with the paces that it has, and measures blocks per tick along the ground and degrees of its first turn.
func TestShoreSwims(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -4, 14, 4, 12)
	for _, c := range []struct {
		name  string
		baby  bool
		pace  float64
		level float64
		turns float64
	}{
		{"axolotl", false, axolotlPace, 0.25, 10}, {"axolotl", false, axolotlEager, 0.36, 10},
		{"tadpole", false, tadpolePace, 0.05, 10}, {"tadpole", false, 1, 0.1, 10}, {"tadpole", false, 1.25, 0.1, 10},
		{"frog", false, frogDawdles, 0.1125, 10}, {"frog", false, 1, 0.2, 10}, {"frog", false, frogLeaves, 0.29, 10},
		{"turtle", false, 1, 0.10125, 90}, {"turtle", true, 1, 0.08375, 90},
	} {
		t.Run(fmt.Sprintf("%s, pace %v, baby %v", c.name, c.pace, c.baby), func(t *testing.T) {
			b.t = t
			aimless := *b.kinds[b.Types.ID(key.MC(c.name))]
			aimless.goals, aimless.hunts = nil, nil
			b.teach(c.name, &aimless)
			at := geom.Vec3{X: -12.5, Y: 58, Z: 0.5}
			e, m := b.put(c.name, at.X, at.Y, at.Z)
			if c.baby {
				b.SetGrowth(e, -childhood)
			}
			e.Body.Rot.Yaw, e.Body.HeadYaw = 90, 90 // it looks the other way
			b.pass(1)
			m.mind.way = m.mind.way[:0]
			for x := int32(-12); x <= 13; x++ {
				m.mind.way = append(m.mind.way, geom.BlockPos{X: x, Y: 58})
			}
			m.mind.at, m.mind.pace, m.mind.slow, m.mind.origin, m.mind.since = 6, c.pace, 0, e.Body.Pos, b.clock
			b.pass(2)
			was := e.Body.Rot.Yaw
			b.pass(1)
			if d := math.Abs(math.Remainder(float64(e.Body.Rot.Yaw-was), 360)); c.turns < 90 && math.Abs(d-c.turns) > 0.01 {
				t.Errorf("it turns %.2f degrees in a tick, want %v", d, c.turns)
			}
			most := 0.0
			for range 160 {
				from := e.Body.Pos
				b.pass(1)
				most = max(most, math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z))
			}
			if math.Abs(most-c.level) > c.level*0.03 {
				t.Errorf("%.4f blocks per tick, want %.4f", most, c.level)
			}
			if y := e.Body.Pos.Y; c.name != "frog" && math.Abs(y-at.Y) > 0.3 {
				t.Errorf("it ends at a height of %.2f, want %v", y, at.Y)
			}
			b.exit(e, entity.Discarded)
		})
	}
}

// One that has come to rest a little below the second block of water stays at that height for good, higher ones go up and down.
func TestAxolotlPlaces(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -14, 14, 14, 12)
	b.join("Anna", 0.5, 64, 18.5)
	for _, c := range []struct {
		height float64
		leaves bool
	}{{0.9999, false}, {5.5, true}} {
		e, _ := b.put("axolotl", 0.5, 52+c.height, 0.5)
		low, high, way := e.Body.Pos.Y, e.Body.Pos.Y, 0.0
		for range 1000 {
			was := e.Body.Pos
			b.pass(1)
			low, high, way = min(low, e.Body.Pos.Y), max(high, e.Body.Pos.Y), way+math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
		}
		if leaves := high-low > 1; leaves != c.leaves || way < 60 {
			t.Errorf("from %v blocks above the ground it swims %.0f blocks at heights of %.2f to %.2f", c.height, way, low-52, high-52)
		}
		b.exit(e, entity.Discarded)
	}
}

func TestShoreTellsNothingUsual(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, name := range []string{"axolotl", "tadpole", "turtle"} {
		e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		clear(e.Meta)
		e.Logic.(*Mob).Nature.show(b.Entities, e)
		for i, v := range e.Meta {
			if v != nil {
				t.Errorf("a new %s tells %v in slot %d", name, v, i)
			}
		}
	}
}

// Those that swim come up to the very one who holds food, and go on swimming there.
func TestShoreComesToFood(t *testing.T) {
	for name, food := range map[string]string{"axolotl": "tropical_fish_bucket", "tadpole": "slime_ball", "turtle": "seagrass"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.shorePond(-10, -10, 10, 10, 4)
		p, _ := b.join("Anna", 0.5, 61, 0.5)
		b.hold(p, food, 1)
		e, _ := b.put(name, 6.5, 61, 0.5)
		closest := math.Inf(1)
		for range 400 {
			b.pass(1)
			closest = min(closest, math.Hypot(e.Body.Pos.X-p.Body.Pos.X, e.Body.Pos.Z-p.Body.Pos.Z))
		}
		if closest > 1.5 {
			t.Errorf("a %s comes as close as %.2f blocks to the food", name, closest)
		}
	}
}

// Ways that would lead into the ground end there, so tadpoles are mostly low in the water.
func TestTadpolesSwimLow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-16, -16, 16, 16, 18)
	b.join("Anna", 0.5, 70, 24.5)
	var all []*entity.Entity
	for i := range 16 {
		e, _ := b.put("tadpole", float64(i%4)*4-6, 55, float64(i/4)*4-6)
		all = append(all, e)
	}
	b.pass(1000)
	sum, n := 0.0, 0.0
	for range 40 {
		b.pass(50)
		for _, e := range all {
			sum, n = sum+e.Body.Pos.Y-46, n+1
		}
	}
	if sum/n > 7 {
		t.Errorf("they swim %.1f blocks above the ground of water that is 18 deep", sum/n)
	}
}

func TestTurtlesSwimAboveTheGround(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -14, 14, 14, 6)
	b.join("Anna", 0.5, 64, 20.5)
	var all []*entity.Entity
	for i := range 4 {
		e, _ := b.put("turtle", float64(i)*4-6, 61, 0.5)
		all = append(all, e)
	}
	b.pass(200)
	least := 64.0
	for range 1500 {
		b.pass(1)
		for _, e := range all {
			least = min(least, e.Body.Pos.Y)
		}
	}
	if least < 58.6 || least > 59 {
		t.Errorf("they come as close as %.2f blocks to the ground, want 0.6 to 1", least-58)
	}
}

func TestAxolotlStopsAtItsVictim(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-10, -10, 10, 10, 5)
	b.join("Anna", 0.5, 64, 14.5)
	stays := 0
	for range 20 {
		e, m := b.put("axolotl", 0.5, 61, 0.5)
		o, x := b.put("cod", 3.5, 61, 0.5)
		x.Still = true
		fed := func(ticks int) {
			for range ticks / 10 {
				x.Health = 3
				b.pass(10)
			}
		}
		fed(300)
		equal(t, "it fights", m.mind.target, o.ID)
		at := e.Body.Pos
		if fed(60); between(at, e.Body.Pos) < 0.01 {
			stays++
		}
		b.exit(e, entity.Discarded)
		b.exit(o, entity.Discarded)
	}
	if stays < 14 {
		t.Errorf("%d of 20 stay beside their victim and bite it, want nearly all", stays)
	}
}

// Turtles swim up to 2.5 times as fast while they carry eggs.
func TestTurtlesWithEggsHurry(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -14, 14, 14, 6)
	b.join("Anna", 0.5, 64, 20.5)
	for _, c := range []struct{ eggs, least, most float64 }{{0, 0.085, 0.105}, {1, 0.2, 0.26}} {
		e, m := b.put("turtle", 0.5, 61, 0.5)
		m.Nature.(*Turtle).Eggs = c.eggs > 0
		b.pass(200)
		fastest := 0.0
		for range 600 {
			at := e.Body.Pos
			b.pass(1)
			fastest = max(fastest, math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z))
		}
		if fastest < c.least || fastest > c.most {
			t.Errorf("with %v eggs it gets up to %.3f blocks along the ground in a tick, want %v to %v", c.eggs, fastest, c.least, c.most)
		}
		b.exit(e, entity.Discarded)
	}
}

func TestDrownedMovesInWater(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -4, 14, 4, 12)
	e, m := b.put("drowned", 0.5, 62, 0.5)
	b.pass(40)
	was := e.Body.Pos.Y
	b.pass(1)
	near(t, "blocks that it sinks in a tick", was-e.Body.Pos.Y, 0.065)
	equal(t, "swims without a victim", e.Flag(b.known.flags, flagSwimming), false)
	b.join("Bert", 0.5, 64, 9.5)
	b.pass(150)
	way, high := 0.0, 0.0
	for range 1500 {
		at := e.Body.Pos
		b.pass(1)
		way, high = way+math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z), max(high, e.Body.Pos.Y)
	}
	if way < 4 || high > 53 {
		t.Errorf("by day it walks %.1f blocks on the ground of the water and gets up to %.1f", way, high-52)
	}
	b.exit(e, entity.Discarded)

	p, _ := b.join("Anna", 12.5, 58, 0.5)
	e, m = b.put("drowned", -8.5, 58, 0.5)
	b.until("it hunts her", 200, func() bool { return m.mind.target == p.ID })
	b.pass(30)
	was = e.Body.Pos.Y
	b.pass(90)
	at := e.Body.Pos
	b.pass(1)
	if far := e.Body.Pos.X - at.X; far < 0.045 || far > 0.05 {
		t.Errorf("it swims %.4f blocks in a tick, want 0.049", far)
	}
	if up := e.Body.Pos.Y - was; math.Abs(up) > 1 { // without swimming it is 6 blocks lower
		t.Errorf("it gets %.2f blocks up behind her, want 0", up)
	}
	equal(t, "swims behind her, in the pose of one that stands", [2]any{e.Flag(b.known.flags, flagSwimming), e.Body.Pose}, [2]any{true, b.known.standing})
}

func TestShoreOnManyWorkers(t *testing.T) {
	counts := []int{1, 4}
	got := make([]string, len(counts))
	t.Run("group", func(t *testing.T) {
		for i, workers := range counts {
			t.Run(fmt.Sprint(workers), func(t *testing.T) {
				t.Parallel()
				b, slots := newShore(t, night)
				pool := work.NewPool(workers)
				defer pool.Close()
				e := tick.New(tick.Options{
					Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
					Online: func() int { return 0 }, Log: testLog{t},
				})
				e.AddLevel(b.level)
				b.Install(e, workers)
				done := 0
				e.AddEnd(system{"count", func(*tick.Tick) {
					if done++; done == 60 {
						got[i] = b.hash()
						e.Stop("done")
					}
				}})
				if err := e.Run(context.Background()); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	equal(t, "with more workers", got[1], got[0])
}

func TestShoreBeingsDoNotAllocate(t *testing.T) {
	for _, darkness := range []uint8{0, night} {
		b, _ := newShore(t, darkness)
		m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
		var chunks []geom.ChunkPos
		for x := range int32(8) {
			for z := range int32(8) {
				chunks = append(chunks, geom.ChunkPos{X: x - 4, Z: z - 4})
			}
		}
		var intents []tick.Intent
		think := func() { intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0]) }
		const rounds = 100
		all := 0.0
		b.pass(600)
		for range rounds {
			all += testing.AllocsPerRun(1, think)
			b.pass(1)
		}
		if all >= rounds { // now and then a list grows
			t.Errorf("%v allocations in %d ticks", all, rounds)
		}
	}
}

// --- axolotls -----------------------------------------------------------------------------------------------------------

func TestAxolotlFaints(t *testing.T) {
	for _, x := range []struct {
		lot, force int32
		damage     float32
		weak, want bool
	}{
		{0, 0, 1, false, true}, {0, 2, 1, false, false}, {0, 2, 1, true, true}, {0, 2, 3, false, true}, {1, 0, 9, true, false}, {2, 0, 9, true, false}, {0, 0, 0, false, false},
	} {
		equal(t, fmt.Sprintf("%+v", x), axolotlFaints(x.lot, x.force, x.damage, x.weak), x.want)
	}
}

func TestAxolotlPlaysDead(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-8, -8, 8, 8, 4)
		var e *entity.Entity
		var x *Axolotl
		var foe *entity.Entity
		b.until("it plays dead", 200, func() bool {
			if e != nil && alive(e) {
				b.exit(e, entity.Discarded)
				b.exit(foe, entity.Discarded)
			}
			var m *Mob
			e, m = b.put("axolotl", 0.5, 61, 0.5)
			foe, _ = b.put("drowned", 3.5, 61, 0.5)
			x = m.Nature.(*Axolotl)
			b.pass(1)
			b.SetTarget(foe, e, AtPrey)
			b.SetTarget(e, foe, AtPrey)
			m.Health = 6
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: foe}, 1)
			return x.playing > 0
		})
		m := e.Logic.(*Mob)
		equal(t, "others see it", e.Meta[b.Types.Slot("Axolotl", "DATA_PLAYING_DEAD")], any(true))
		equal(t, "target of the other", TargetOf(foe), entity.ID(0))
		equal(t, "own target", TargetOf(e), entity.ID(0))
		if fx, ok := m.effect(b.known.regeneration); !ok || fx.Level != 0 || fx.Ticks != axolotlPlays {
			t.Errorf("effect %+v", fx)
		}
		b.exit(foe, entity.Discarded)
		b.pass(60) // the blow has pushed it
		at := e.Body.Pos
		b.pass(100)
		equal(t, "still plays", x.playing > 0, true)
		if d := math.Sqrt(between(at, e.Body.Pos)); d > 0.01 {
			t.Errorf("it moved %.2f blocks", d)
		}
		b.pass(60)
		equal(t, "it gets up", e.Meta[b.Types.Slot("Axolotl", "DATA_PLAYING_DEAD")], any(false))
	})
}

func TestAxolotlNeverFaintsOnLand(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for range 40 {
		e, m := b.put("axolotl", 0.5, 64, 0.5)
		b.pass(1)
		m.Health = 5
		b.Hurt(e, b.Damage(mobAttack), 2)
		equal(t, "plays dead on land", m.Nature.(*Axolotl).playing, int32(0))
		b.exit(e, entity.Discarded)
	}
}

// TestAxolotlIsWeakBeforeTheHit counts how often a hit of 1 makes one play dead, whose health is above or below half before it.
func TestAxolotlIsWeakBeforeTheHit(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-3, -3, 3, 3, 3)
	e, m := b.put("axolotl", 0.5, 62, 0.5)
	b.pass(1)
	x := m.Nature.(*Axolotl)
	foe, _ := b.put("drowned", 2.5, 62, 0.5)
	hit := Source{Type: b.Damage(mobAttack).Type, By: foe}
	for _, c := range [][2]float64{{7.5, 1.0 / 9}, {6.5, 1.0 / 3}} {
		health, want := float32(c[0]), c[1]
		n := 0
		for range 600 {
			m.Health, m.pause, x.playing = health, 0, 0
			if b.Hurt(e, hit, 1); x.playing > 0 {
				n++
			}
		}
		if got := float64(n) / 600; math.Abs(got-want) > 0.07 {
			t.Errorf("health %v: %.2f play dead, want %.2f", health, got, want)
		}
	}
	x.playing = 0
	for range 100 {
		m.Health, m.pause = 6.5, 0
		if b.Hurt(e, b.Damage(mobAttack), 1); x.playing > 0 {
			t.Fatal("it plays dead though nobody has hit it")
		}
	}
}

func TestAxolotlNotices(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("axolotl", 0.5, 64, 0.5)
	b.pass(1)
	x, th := m.Nature.(*Axolotl), b.shoreThought(e)
	for _, c := range []struct {
		far          float64
		sated, plays int32
		foe, fish    bool
	}{{7.9, 0, 0, true, true}, {8.1, 0, 0, false, false}, {1, 5, 0, true, false}, {1, 0, 5, false, false}} {
		o, _ := b.put("cod", 0.5+c.far, 64, 0.5)
		x.Sated, x.playing = c.sated, c.plays
		equal(t, fmt.Sprintf("a foe, %+v", c), axolotlSees(th, o, nil), c.foe)
		equal(t, fmt.Sprintf("a fish, %+v", c), axolotlHungers(th, o, nil), c.fish)
	}
}

func TestAxolotlNoticesPreyAboveAndBelow(t *testing.T) {
	b, lore := newPackLab(t, "26.4.1", &testSky{}), &shoreline{}
	lore.find(b.Entities)
	b.shorePond(-10, -10, 10, 10, 24)
	e, m := b.put("axolotl", 0.5, 52, 0.5)
	b.pass(1)
	e.Body.Pos = geom.Vec3{X: 0.5, Y: 52, Z: 0.5}
	hunt := m.kind.hunts[0]
	for _, c := range []struct {
		side, up float64
		found    bool
	}{{0, 7.5, true}, {0, -7.5, true}, {3, 7, true}, {0, 8.5, false}, {0, -8.5, false}, {7.5, 0, true}, {5, 7, false}} {
		cod, _ := b.put("cod", 0.5+c.side, 52+c.up, 0.5)
		found := false
		for range 2 * shoreLooksEvery {
			e.Age++
			found = found || hunt.begin(b.shoreThought(e))
		}
		if found != c.found {
			t.Errorf("prey %.1f to the side and %.1f up: %v", c.side, c.up, found)
		}
		m.mind.target = 0
		b.exit(cod, entity.Discarded)
	}
}

// TestAxolotlTakesTheClosest puts a foe and a fish beside one. Neither of them comes first, only the distance counts.
func TestAxolotlTakesTheClosest(t *testing.T) {
	b, lore := newPackLab(t, "26.4.1", &testSky{}), &shoreline{}
	lore.find(b.Entities)
	b.shorePond(-10, -10, 10, 10, 4)
	e, _ := b.put("axolotl", 0.5, 61, 0.5)
	foe, _ := b.put("drowned", 6.5, 61, 0.5)
	fish, _ := b.put("cod", 3.5, 61, 0.5)
	b.pass(1)
	e.Body.Pos, foe.Body.Pos, fish.Body.Pos = geom.Vec3{X: 0.5, Y: 61, Z: 0.5}, geom.Vec3{X: 6.5, Y: 61, Z: 0.5}, geom.Vec3{X: 3.5, Y: 61, Z: 0.5}
	equal(t, "whom it takes", lore.axolotlFinds(b.shoreThought(e)), fish)
	foe.Body.Pos.X = 2.5
	equal(t, "whom it takes when the foe is closer", lore.axolotlFinds(b.shoreThought(e)), foe)
}

func TestAxolotlDoesNotBiteWhileItPlaysDead(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-5, -5, 5, 5, 3)
	b.mindless("cod")
	e, m := b.put("axolotl", 0.5, 61, 0.5)
	cod, o := b.put("cod", 1.2, 61, 0.5)
	m.Nature.(*Axolotl).playing = 100
	b.SetTarget(e, cod, AimByPlugin)
	b.pass(90)
	equal(t, "health of the fish", o.Health, float32(3))
	b.until("it bites", 100, func() bool { return o.Health < 3 })
}

func TestAxolotlBabiesLieStill(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-10, -10, 10, 10, 3)
	b.put("axolotl", 6.5, 61, 0.5)
	e, m := b.put("axolotl", -0.5, 61, 0.5)
	b.SetGrowth(e, -childhood)
	b.until("it follows", 400, func() bool { return m.mind.goals>>5&1 != 0 && m.mind.at < len(m.mind.way) })
	m.Nature.(*Axolotl).playing = 200
	b.pass(60)
	at := e.Body.Pos
	b.pass(100)
	if d := math.Sqrt(between(at, e.Body.Pos)); d > 0.05 {
		t.Errorf("it moved %.2f blocks", d)
	}
}

func TestAxolotlHunts(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.mindless("cod")
		b.mindless("drowned")
		b.shorePond(-10, -10, 10, 10, 4)
		e, m := b.put("axolotl", 0.5, 61, 0.5)
		x := m.Nature.(*Axolotl)
		zombie, _ := b.put("drowned", -0.5, 61, 0.5)
		zombie.Logic.(*Mob).SetBase(b.known.maxHealth, 1000)
		zombie.Logic.(*Mob).Health, zombie.Logic.(*Mob).Still = 1000, true
		b.until("it hunts the drowned", 400, func() bool { return m.mind.target == zombie.ID })
		b.until("it bites", 200, func() bool { return zombie.Logic.(*Mob).Health < 1000 })
		b.exit(zombie, entity.Discarded)
		cod, _ := b.put("cod", 2.5, 61, 0.5)
		cod.Logic.(*Mob).Still = true
		b.until("it kills the fish", 1000, func() bool { return cod.Logic.(*Mob).Dead() })
		equal(t, "sated", x.Sated > axolotlSated-10, true)
		b.pass(30)
		cod, _ = b.put("cod", 2.5, 61, 0.5)
		cod.Logic.(*Mob).Still = true
		b.pass(400)
		equal(t, "bites while it is sated", cod.Logic.(*Mob).Health, float32(3))
		x.Sated = 0
		b.until("it is hungry again", 1000, func() bool { return cod.Logic.(*Mob).Dead() })
		equal(t, "in the water", e.Logic.(*Mob).fluids.Water > 0, true)
	})
}

func TestAxolotlLeavesLandAlone(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.mindless("drowned")
	_, m := b.put("axolotl", 0.5, 64, 0.5)
	b.put("drowned", 2.5, 64, 0.5)
	for range 200 {
		b.pass(1)
		equal(t, "target", m.mind.target, entity.ID(0))
	}
}

func TestAxolotlColors(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	seen := [5]int{}
	const n = 1200000
	for range n {
		seen[axolotlColor(r, 1, 3)]++
	}
	if blue := seen[axolotlBlue]; blue < 900 || blue > 1100 || seen[0]+seen[2] != 0 || max(seen[1], seen[3])-min(seen[1], seen[3]) > n/100 {
		t.Errorf("colors %v", seen)
	}
}

func TestAxolotlFamilyColors(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	all, groups := [5]int{}, 0
	_, old := b.put("axolotl", 0.5, 64, 0.5)
	old.Nature.(*Axolotl).Color = axolotlBlue
	b.pass(5)
	for range 100 {
		family, list := map[int32]bool{}, []*entity.Entity{}
		for i := range 4 {
			e := b.Spawn(b.level, b.Types.ID("minecraft:axolotl"), geom.Vec3{X: float64(i), Y: 64, Z: 0.5}, Naturally)
			color := e.Logic.(*Mob).Nature.(*Axolotl).Color
			family[color] = true
			all[color]++
			list = append(list, e)
			equal(t, "baby", e.Logic.(*Mob).Baby(), false)
		}
		if len(family) > 2 {
			t.Fatalf("a group with %d colors", len(family))
		}
		groups += len(family) - 1
		for _, e := range list {
			b.exit(e, entity.Discarded)
		}
	}
	if slices.Min(all[:axolotlCommon]) < 40 || all[axolotlBlue] != 0 || groups < 20 {
		t.Errorf("colors %v, %d groups with two", all, groups)
	}
}

func TestAxolotlAir(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*shoreSky)
		e := b.Spawn(b.level, b.Types.ID("minecraft:axolotl"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
		m := e.Logic.(*Mob)
		m.Still = true
		equal(t, "air", m.Air, int32(axolotlAir))
		b.pass(100)
		equal(t, "air on land", m.Air, int32(axolotlAir-100))
		b.throwBottle("splash_potion", e)
		if m.Air < axolotlAir-10 {
			t.Errorf("air after a bottle: %d", m.Air)
		}
		m.Air = 100
		b.throwBottle("lingering_potion", e)
		if got := m.Air; got < axolotlDrink || got > axolotlDrink+100 {
			t.Errorf("air after a lingering one: %d", got)
		}
		far, other := b.put("axolotl", 5.5, 64, 0.5)
		m.Air, other.Air = 100, 100
		other.Still = true
		b.throwBottle("splash_potion", e)
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:splash_potion"), Item: b.potion("splash_potion", "swiftness"), At: far.Body.Pos, Way: geom.Vec3{Y: -1}, Force: 0.5})
		b.pass(10)
		equal(t, "one far away drinks, or anything but water", other.Air < 100, true)
		b.exit(far, entity.Discarded)
		m.Air, m.Still = 1, false
		b.shoreRain()
		b.pass(100)
		equal(t, "air in the rain", m.Air, int32(axolotlAir))
		sky.raining = false
		m.Air = 1
		b.until("it dries out", 2000, m.Dead)
	})
}

// throwBottle breaks a bottle of water next to somebody.
func (b *lab) throwBottle(name string, on *entity.Entity) {
	b.t.Helper()
	at := on.Body.Pos
	at.Y += 1.5
	if b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), Item: b.potion(name, "water"), At: at, Way: geom.Vec3{Y: -1}, Force: 0.5}) == nil {
		b.t.Fatalf("no %s", name)
	}
	b.pass(10)
}

func TestAxolotlGoesBack(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-3, -3, 3, 3, 3)
		_, m := b.put("axolotl", 7.5, 64, 0.5)
		m.Air = axolotlAir
		b.until("it is back in the water", 3000, func() bool { return m.fluids.Water > 0 })
	})
}

func TestAxolotlThanks(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.mindless("drowned")
		b.shorePond(-10, -10, 10, 10, 4)
		_, m := b.put("axolotl", 0.5, 61, 0.5)
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		for i, was := range []int32{0, 300, axolotlMostHelp - 20, Endless} {
			b.RemoveEffect(p.Entity, b.known.regeneration, ByUnknown)
			if was != 0 {
				b.AddEffect(p.Entity, Effect{ID: b.known.regeneration, Ticks: was}, ByUnknown, nil)
			}
			foe, _ := b.put("drowned", 3.5, 61, 0.5)
			foe.Logic.(*Mob).Still = true
			b.until("it hunts", 400, func() bool { return m.mind.target == foe.ID })
			b.pass(2)
			b.AddEffect(p.Entity, Effect{ID: b.known.fatigue, Ticks: 1000}, ByUnknown, nil)
			before, _ := p.effect(b.known.regeneration)
			b.Hurt(foe, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 100)
			b.pass(4)
			now, ok := p.effect(b.known.regeneration)
			want := min(before.Ticks+axolotlHelp, axolotlMostHelp)
			if was == Endless {
				want = Endless
			}
			if !ok || now.Ticks > want || now.Ticks < want-5 {
				t.Errorf("%d: effect %+v, want %d ticks", i, now, want)
			}
			equal(t, "fatigue", p.Effect(b.known.fatigue), 0)
			b.pass(30)
		}
	})
}

func TestAxolotlThanksOnlyWhoIsNear(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.mindless("drowned")
		b.shorePond(-10, -10, 10, 10, 4)
		e, m := b.put("axolotl", 0.5, 61, 0.5)
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		for _, at := range []struct {
			x, y, z float64
			thanks  bool
		}{{20.3, 0, 0, true}, {21, 0, 0, false}, {0, 0, -20.3, true}, {0, 0, -21, false}, {0, 20.3, 0, true}, {0, 21, 0, false}, {19, 19, 19, true}, {60, 0, 0, false}} {
			b.RemoveEffect(p.Entity, b.known.regeneration, ByUnknown)
			b.AddEffect(p.Entity, Effect{ID: b.known.fatigue, Ticks: 1000}, ByUnknown, nil)
			foe, _ := b.put("drowned", 3.5, 61, 0.5)
			foe.Logic.(*Mob).Still = true
			b.until("it hunts", 400, func() bool { return m.mind.target == foe.ID })
			b.pass(2)
			b.Hurt(foe, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 100)
			for range 4 {
				p.Body.Pos = plus(e.Body.Pos, geom.Vec3{X: at.x, Y: at.y, Z: at.z})
				b.pass(1)
			}
			equal(t, fmt.Sprintf("thanks at %v", at), [2]bool{p.Effect(b.known.regeneration) > 0, p.Effect(b.known.fatigue) == 0}, [2]bool{at.thanks, at.thanks})
			p.Body.Pos = geom.Vec3{X: 5.5, Y: 64, Z: 0.5}
			b.pass(30)
		}
	})
}

func TestAxolotlThanksOnlyForTheDead(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.mindless("drowned")
	b.shorePond(-10, -10, 10, 10, 4)
	e, m := b.put("axolotl", 0.5, 61, 0.5)
	p, _ := b.join("Anna", 5.5, 64, 0.5)
	foe, _ := b.put("drowned", 3.5, 61, 0.5)
	b.until("it hunts", 400, func() bool { return m.mind.target == foe.ID })
	b.pass(2)
	b.Hurt(foe, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
	b.SetTarget(e, nil, Forgotten)
	b.pass(4)
	equal(t, "regeneration", p.Effect(b.known.regeneration), 0)
}

func TestAxolotlBuckets(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		kind := b.Types.ID("minecraft:axolotl")
		e, m := b.put("axolotl", 1.5, 64, 0.5)
		x := m.Nature.(*Axolotl)
		x.Color, x.Sated, m.Health = 3, 77, 5
		b.SetGrowth(e, -500)
		locks := b.locks[kind] != entity.NoSlot
		e.Extra.PutBool("AgeLocked", locks)
		b.present(e, m)
		b.hold(p, "water_bucket", 1)
		equal(t, "scooped", b.Interact(p, e, Touch{}), true)
		st := p.Inventory.Get(p.Held)
		equal(t, "bucket", b.data.Items[st.Item].Key, key.Key("minecraft:axolotl_bucket"))
		o := b.Hatch(b.level, nil, st, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, FromBucket)
		got, n := o.Logic.(*Mob), o.Logic.(*Mob).Nature.(*Axolotl)
		equal(t, "color", n.Color, 3)
		equal(t, "others see its color", o.Meta[b.Types.Slot("Axolotl", "DATA_VARIANT")], any(int32(3)))
		equal(t, "cooldown", n.Sated, 77)
		equal(t, "age", got.Growth, -500)
		equal(t, "stays as young", b.locked(o), locks)
		b.hold(p, "tropical_fish_bucket", 1)
		equal(t, "eats", b.Interact(p, o, Touch{}), !locks)
		equal(t, "health", got.Health, float32(5))
		equal(t, "stays", got.remains(o), true)
		plain := b.Hatch(b.level, nil, b.stack("axolotl_bucket", 1), geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, FromBucket).Logic.(*Mob)
		equal(t, "usual color", plain.Nature.(*Axolotl).Color, 0)
		equal(t, "usual age", plain.Growth, 0)
	})
}

func TestAxolotlIsKept(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("axolotl", 0.5, 64, 0.5)
		x := m.Nature.(*Axolotl)
		x.Color, x.Sated, m.Air = 2, 90, 4000
		e.Extra.PutBool(savedBucket, true)
		saved := b.again(e)
		b.exit(e, entity.Discarded)
		fresh, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		n := fresh.Logic.(*Mob).Nature.(*Axolotl)
		equal(t, "color, cooldown, bucket and air", [4]any{n.Color, n.Sated, fresh.Logic.(*Mob).remains(fresh), fresh.Logic.(*Mob).Air}, [4]any{int32(2), int32(90), true, int32(4000)})
		equal(t, "ticks in the file", number(farmMemory(saved, axolotlHunted), "ttl", 0), 90)
		n.Sated = 0
		equal(t, "forgets the hunt", farmMemory(b.Save(fresh), axolotlHunted) == nil, true)
		equal(t, "others see its color", fresh.Meta[b.Types.Slot("Axolotl", "DATA_VARIANT")], any(int32(2)))
		equal(t, "others see the bucket", fresh.Meta[b.Types.Slot("Axolotl", "FROM_BUCKET")], any(true))
		saved.Delete("Air")
		if fresh, err = b.Load(saved); err != nil {
			t.Fatal(err)
		}
		equal(t, "air that no file names", fresh.Logic.(*Mob).Air, int32(axolotlAir))
	})
}

func TestShoreBucketsKeepThemHere(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 200, 64, 0.5)
	for _, bucket := range []bool{true, false} {
		e, _ := b.put("axolotl", 0.5, 64, 0.5)
		o, n := b.put("tadpole", 0.5, 64, 4.5)
		e.Extra.PutBool(savedBucket, bucket)
		o.Extra.PutBool(savedBucket, bucket)
		equal(t, "tadpole counts as one that stays", n.remains(o), bucket)
		b.pass(2 * watchEvery)
		equal(t, "axolotl stays", alive(e), bucket)
	}
}

// axolotlGoes reports whether an axolotl sets out for the water within some ticks, as it does not look in each.
func (b *lab) axolotlGoes(e *entity.Entity) bool {
	goes := axolotlSeeksWater(0).begin
	for range axolotlLooks {
		if goes(b.shoreThought(e)) {
			return true
		}
	}
	return false
}

func TestAxolotlStrays(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(0, 0, 4, 4, 3)
	for _, c := range []struct {
		x         float64
		goes, now bool // and while it is on its way to somewhere else
	}{{12.5, false, false}, {8.5, true, false}, {2.5, false, false}} {
		e, m := b.put("axolotl", c.x, 64, 2.5)
		b.pass(3)
		m.mind.way = append(m.mind.way[:0], geom.BlockPos{X: 20, Y: 64, Z: 2})
		m.mind.at = 0
		equal(t, fmt.Sprintf("goes from %v on, in the middle of a stroll", c.x), b.axolotlGoes(e), c.now)
		m.mind.way = m.mind.way[:0]
		equal(t, fmt.Sprintf("goes from %v on", c.x), b.axolotlGoes(e), c.goes)
		b.exit(e, entity.Discarded)
	}
}

// TestAxolotlsFindPuddles has one block of water, or what looks like it. They set out at once, before they stroll around.
func TestAxolotlsFindPuddles(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-12, 62, -12, 12, 63, 12, "stone")
		for _, c := range []struct {
			x, z  int32
			block string
			goes  bool
		}{{3, 0, "water", true}, {6, 0, "water", true}, {6, 6, "water", true}, {-4, 5, "water", true}, {7, 0, "water", false}, {7, 3, "water", false}, {3, 0, "oak_stairs[waterlogged=true]", false}} {
			b.blocks.Put(c.x, 63, c.z, c.block)
			e, m := b.put("axolotl", 0.5, 64, 0.5)
			b.pass(5)
			if c.goes {
				end := geom.BlockPos{}
				if n := len(m.mind.way); n > 0 {
					end = m.mind.way[n-1]
				}
				equal(t, fmt.Sprintf("where to, %+v", c), [2]int32{end.X, end.Z}, [2]int32{c.x, c.z})
			} else {
				m.mind.way = m.mind.way[:0]
				equal(t, fmt.Sprintf("goes to %+v", c), b.axolotlGoes(e), false)
			}
			b.exit(e, entity.Discarded)
			b.blocks.Put(c.x, 63, c.z, "stone")
		}
	})
}

func TestAxolotlBreeds(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-5, -5, 5, 5, 3)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i, color := range []int32{1, 3} {
			e, m := b.put("axolotl", float64(i)*2-0.5, 62, 0.5)
			m.Nature.(*Axolotl).Color = color
			b.hold(p, "tropical_fish_bucket", 1)
			equal(t, "eats", b.Interact(p, e, Touch{}), true)
			equal(t, "what is left", b.data.Items[p.Inventory.Get(p.Held).Item].Key, key.Key("minecraft:water_bucket"))
			equal(t, "in love", m.Love > 0, true)
			b.hold(p, "tropical_fish_bucket", 1)
			b.Interact(p, e, Touch{})
			equal(t, "not twice", b.data.Items[p.Inventory.Get(p.Held).Item].Key, key.Key("minecraft:tropical_fish_bucket"))
		}
		b.hold(p, "stone", 1)
		b.until("a child", 600, func() bool { return len(b.of("axolotl")) == 3 })
		for _, e := range b.of("axolotl") {
			if m := e.Logic.(*Mob); m.Baby() {
				if c := m.Nature.(*Axolotl).Color; c != 1 && c != 3 && c != axolotlBlue {
					t.Errorf("a child of color %d", c)
				}
				equal(t, "air", m.Air, int32(axolotlAir))
				was := m.Growth
				b.hold(p, "tropical_fish_bucket", 1)
				b.Interact(p, e, Touch{})
				equal(t, "a meal", m.Growth > was+childhood/mealShare-100, true)
			}
		}
	})
}

func TestAxolotlSpawnsOverClay(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(0, 0, 4, 4, 3)
		b.blocks.Put(1, 60, 1, "clay")
		b.pass(1)
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		f := b.kinds[b.Types.ID("minecraft:axolotl")].spawns
		equal(t, "above clay", f(w, 1, geom.BlockPos{X: 1, Y: 61, Z: 1}), true)
		equal(t, "above stone", f(w, 1, geom.BlockPos{X: 2, Y: 61, Z: 2}), false)
		equal(t, "higher", f(w, 1, geom.BlockPos{X: 1, Y: 62, Z: 1}), false)
	})
}

// --- turtles ------------------------------------------------------------------------------------------------------------

func (b *lab) shoreHome(saved *nbt.Compound) geom.BlockPos {
	b.t.Helper()
	e, err := b.Load(saved)
	if err != nil {
		b.t.Fatal(err)
	}
	return e.Logic.(*Mob).Nature.(*Turtle).Home
}

func TestTurtleKeepsItsHome(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		home := geom.BlockPos{X: 3, Y: 64, Z: -5}
		for name, e := range map[string]*entity.Entity{
			"hatched":  b.HatchTurtle(b.level, home),
			"summoned": b.Spawn(b.level, b.Types.ID("minecraft:turtle"), middle(home), Summoned),
		} {
			equal(t, name, e.Logic.(*Mob).Nature.(*Turtle).Home, home)
			equal(t, name+" young", e.Logic.(*Mob).Growth, map[string]int32{"hatched": -childhood}[name])
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 20.5}})
			saved := b.again(e)
			b.exit(e, entity.Discarded)
			fresh, err := b.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			equal(t, name+" and saved", fresh.Logic.(*Mob).Nature.(*Turtle).Home, home)
			saved.Delete("home_pos")
			if fresh, err = b.Load(saved); err != nil {
				t.Fatal(err)
			}
			equal(t, name+" with a broken one", b.shoreHome(saved.Clone().Put("home_pos", []int32{1})), geom.BlockPos{X: 20, Y: 64, Z: 20})
			equal(t, name+" without one in the file", fresh.Logic.(*Mob).Nature.(*Turtle).Home, geom.BlockPos{X: 20, Y: 64, Z: 20})
		}
	})
}

func TestTurtleEggIsRefused(t *testing.T) {
	b, ear := newPackLab(t, "26.4.1", &testSky{}), &shoreEar{}
	b.env.Listener = ear
	equal(t, "nobody", b.HatchTurtle(b.level, geom.BlockPos{Y: 64}) == nil, true)
	equal(t, "reason", ear.why, Thrown)
	equal(t, "turtles", len(b.of("turtle")), 0)
}

func TestTurtleFindsAWayAround(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-3, 64, -12, -3, 67, 12, "stone")
	b.blocks.Fill(-3, 64, -12, 3, 67, -12, "stone")
	b.blocks.Fill(-3, 64, 12, 3, 67, 12, "stone")
	e, m := b.put("turtle", 0.5, 64, 0.5)
	x := m.Nature.(*Turtle)
	x.Eggs = true
	x.settles(geom.BlockPos{X: -30, Y: 64})
	b.until("it is home", 30000, func() bool { return !x.farFromHome(e.Body.Pos) })
}

func TestTurtleBreeds(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		var both [2]*Mob
		for i := range both {
			var e *entity.Entity
			e, both[i] = b.put("turtle", float64(i)*2+0.5, 64, 2.5)
			b.hold(p, "seagrass", 1)
			equal(t, "eats", b.Interact(p, e, Touch{}), true)
		}
		b.hold(p, "stone", 1)
		b.until("they have bred", 600, func() bool { return both[0].Growth > 0 })
		x, y := both[0].Nature.(*Turtle), both[1].Nature.(*Turtle)
		equal(t, "one of them carries eggs", x.Eggs != y.Eggs, true)
		equal(t, "turtles", len(b.of("turtle")), 2)
		if _, points := b.things(); points < 1 || points > birthWorth {
			t.Errorf("%d points", points)
		}
		for _, e := range b.of("turtle") {
			m := e.Logic.(*Mob)
			carries := m.Nature.(*Turtle).Eggs
			equal(t, "others see it", e.Meta[b.Types.Slot("Turtle", "HAS_EGG")] == any(true), carries)
			m.Growth, m.Love = 0, 0
			b.hold(p, "seagrass", 1)
			b.Move(e, Place{Level: b.level, Pos: plus(p.Body.Pos, geom.Vec3{X: 1})})
			b.Interact(p, e, Touch{})
			equal(t, "loves again", m.Love > 0, !carries)
		}
	})
}

func TestTurtleLaysAtHome(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		for i, sand := range []bool{false, true} {
			if sand {
				b.blocks.Fill(-24, 63, -4, -16, 63, 4, "sand")
			}
			e, m := b.put("turtle", 20.5, 64, float64(i)+0.5)
			x := m.Nature.(*Turtle)
			x.Eggs = true
			x.settles(geom.BlockPos{X: -20, Y: 64})
			b.until("it is home", 6000, func() bool { return !x.farFromHome(e.Body.Pos) })
			if !sand {
				b.pass(1500)
				equal(t, "it still carries them", x.Eggs, true)
				equal(t, "eggs on grass", len(b.shoreCount("minecraft:turtle_egg")), 0)
				b.exit(e, entity.Discarded)
				continue
			}
			b.until("it digs", 1500, func() bool { return e.Meta[b.Types.Slot("Turtle", "LAYING_EGG")] == any(true) })
			equal(t, "digs before it lays", x.Eggs, true)
			equal(t, "laid", b.until("eggs", 1000, func() bool { return !x.Eggs }) > turtleDigs/2, true)
			list := b.shoreCount("minecraft:turtle_egg")
			if len(list) != 1 {
				t.Fatalf("eggs at %v", list)
			}
			equal(t, "below them", b.shoreBlock(beside(list[0], geom.Down)), "minecraft:sand")
			b.pass(4)
			equal(t, "it stops", e.Meta[b.Types.Slot("Turtle", "LAYING_EGG")], any(false))
		}
	})
}

func TestTurtleTakesAnotherNest(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.soil(20)
	b.blocks.Fill(2, 64, 2, 2, 65, 2, "sand") // too high
	b.blocks.Fill(-6, 63, -3, -5, 63, -2, "sand")
	for range 8 {
		e, m := b.put("turtle", 0.5, 64, 0.5)
		x := m.Nature.(*Turtle)
		x.Eggs = true
		b.until("it has laid", 16*turtleGivesUp, func() bool {
			if e.Age%turtleGivesUp == 0 {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{}) // or it may wait where it sees no nest
			}
			return !x.Eggs
		})
		equal(t, "height of the nest", x.nest.Y, 64)
		b.blocks.Put(x.nest.X, 64, x.nest.Z, "air")
		b.exit(e, entity.Discarded)
	}
}

func TestTurtleLaysWhereItIs(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "sand")
	e, m := b.put("turtle", 0.5, 64, 0.5)
	x := m.Nature.(*Turtle)
	x.Eggs = true
	b.until("it digs", 1500, func() bool { return x.digs == 1 })
	b.audience.near = nil
	b.pass(100)
	equal(t, "clouds in 100 ticks", count[*out.WorldEvent](b.audience.near), 20)
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 30.5, Y: 64, Z: 0.5}})
	b.pass(turtleDigs)
	equal(t, "it still carries them", x.Eggs, true)
	equal(t, "it still digs", e.Meta[b.Types.Slot("Turtle", "LAYING_EGG")], any(false))
	equal(t, "eggs", len(b.shoreCount("minecraft:turtle_egg")), 0)
}

// Silent turtles are quiet from 26.4 on. The sand flies where they stand. The sound of laying is that of all five official servers.
func TestTurtleDigsQuietly(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "sand")
		e, m := b.put("turtle", 0.5, 64, 0.5)
		x := m.Nature.(*Turtle)
		codes := map[bool]registry.LevelEvent{false: b.data.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"], true: b.data.LevelEvents["PARTICLES_DESTROY_BLOCK"]}
		quiet := b.has("minecraft:frostbite")
		for _, silent := range []bool{false, true} {
			e.Set(b.known.silent, silent)
			b.audience.near, x.Eggs, x.nest = nil, true, geom.BlockPos{X: 1, Y: 64}
			turtleScatters(b.Entities, e, m, nil)
			dust, _ := last[*out.WorldEvent](b.audience.near)
			equal(t, "dust", fmt.Sprint(dust.Code, dust.Pos, dust.Data), fmt.Sprint(codes[silent && quiet], geom.BlockPos{Y: 64}, b.state("sand")))
			turtleLaysEggs(b.Entities, e, m, nil)
			equal(t, "eggs", x.Eggs, false)
			equal(t, "heard", b.heard("minecraft:entity.turtle.lay_egg") > 0, !silent || !quiet)
			if laid, ok := last[*out.Sound](b.audience.near); ok {
				equal(t, "sound", fmt.Sprint(laid.Source, laid.Volume, laid.At), fmt.Sprint(sourceBlocks, 0.3, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}))
				equal(t, "pitch", laid.Pitch >= 0.9 && laid.Pitch < 1.1, true)
			}
		}
	})
}

// The volumes, pitches and sources are those of the official servers 1.21.11, 26.3 and 26.4.1, also for silent beings.
func TestShoreVoices(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(4, -2, 8, 2, 3)
		for _, c := range []struct {
			mob, sound string
			source     uint8
			volume     float32
			steady     bool // always at the same pitch
			silent     bool // it is heard from silent ones, too
			do         func(e *entity.Entity, m *Mob)
		}{
			{"frog", "frog.tongue", sourceNeutral, 2, true, true, func(e *entity.Entity, m *Mob) { frogAims(b.Entities, e, m, &deed{}) }},
			{"frog", "frog.eat", sourceNeutral, 2, true, true, func(e *entity.Entity, m *Mob) {
				frogBites(b.Entities, e, m, &deed{other: b.shoreCube("slime", 1.5, 0.5, 1).ID})
			}},
			{"frog", "frog.long_jump", sourceNeutral, 1, true, true, func(e *entity.Entity, m *Mob) { frogJumps(b.Entities, e, m, nil) }},
			{"frog", "frog.step", sourceNeutral, 2, true, true, func(e *entity.Entity, m *Mob) { frogTouchesDown(b.Entities, e, m, nil) }},
			{"frog", "frog.lay_spawn", sourceBlocks, 1, true, true, func(e *entity.Entity, m *Mob) {
				x := m.Nature.(*Frog)
				x.Pregnant, x.spot = true, geom.BlockPos{X: 6, Y: 64}
				frogSpawns(b.Entities, e, m, nil)
				b.blocks.Put(6, 64, 0, "air")
			}},
			{"tadpole", "tadpole.flop", sourceNeutral, 1, false, false, func(e *entity.Entity, m *Mob) { tadpoleFlops(b.Entities, e, m, nil) }},
			{"tadpole", "tadpole.grow_up", sourceNeutral, 0.15, true, false, func(e *entity.Entity, m *Mob) { tadpoleTurns(b.Entities, e, m, nil) }},
			{"turtle", "turtle.ambient_land", sourceNeutral, 1, false, false, func(e *entity.Entity, m *Mob) { m.ground.Supported = true; b.call(e, "ambient") }},
		} {
			for _, silent := range []bool{false, true} {
				e, m := b.put(c.mob, 0.5, 64, 0.5)
				if e.Set(b.known.silent, silent); silent {
					e.Extra.PutBool("Silent", true)
				}
				b.audience.near = nil
				c.do(e, m)
				var got []string
				for _, p := range b.audience.near {
					if p, ok := p.(*out.Sound); ok && strings.HasSuffix(string(p.Name), c.sound) {
						got = append(got, fmt.Sprint(p.Source, p.Volume, !c.steady || p.Pitch == 1))
					}
				}
				want := []string{fmt.Sprint(c.source, c.volume, true)}
				if silent && !c.silent {
					want = nil
				}
				equal(t, fmt.Sprintf("%s, silent %v", c.sound, silent), fmt.Sprint(got), fmt.Sprint(want))
				for _, o := range slices.Collect(b.rooms[0].ents.All()) {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

func TestTurtleEggCount(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	seen := map[string]int{}
	b.blocks.Fill(0, 63, 0, 9, 63, 9, "sand")
	e, m := b.put("turtle", 0.5, 64, 0.5)
	x := m.Nature.(*Turtle)
	for i := range int32(100) {
		x.Eggs, x.nest = true, geom.BlockPos{X: i % 10, Y: 64, Z: i / 10}
		turtleLaysEggs(b.Entities, e, m, nil)
		state, _ := b.level.Blocks.Get(x.nest)
		n, _ := b.data.BlockOf(state).Value(state, "eggs")
		seen[n]++
	}
	if len(seen) != turtleMostEggs || seen["1"] == 0 || seen["4"] == 0 {
		t.Errorf("eggs %v", seen)
	}
}

func TestTurtleScute(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		name := "minecraft:turtle_scute"
		for i, off := range []bool{true, false} {
			b.rules.off["minecraft:mob_drops"] = off
			e, m := b.put("turtle", 0.5, 64, 0.5)
			b.SetGrowth(e, -5)
			b.pass(3)
			equal(t, "scutes of a baby", b.dropped()[name], 0)
			b.pass(8)
			equal(t, "grown up", m.Growth, 0)
			equal(t, "scutes", b.dropped()[name], int32(i))
			b.pass(20)
			equal(t, "scutes later", b.dropped()[name], int32(i))
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWhereTurtlesCall(t *testing.T) {
	m := &Mob{}
	for _, x := range []struct {
		where  string
		change func()
		want   key.Key
	}{
		{"in the air", func() {}, ""}, {"on land", func() { m.ground.Supported = true }, "minecraft:entity.turtle.ambient_land"},
		{"at the bottom of the water", func() { m.fluids.Water = 1 }, ""}, {"young", func() { m.fluids.Water, m.Growth = 0, -1 }, ""},
		{"without a will", func() { m.Growth, m.Still = 0, true }, ""},
	} {
		x.change()
		name, _, _ := turtleSound(m, "ambient")
		equal(t, x.where, name, x.want)
	}
}

func TestTurtlePanicsToWater(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(4, -2, 8, 2, 3)
	e, m := b.put("turtle", -1.5, 64, 0.5)
	b.pass(3)
	m.scared = e.Age + 100
	equal(t, "runs", turtlePanics(0, 1.2).begin(b.shoreThought(e)), true)
	equal(t, "to", blockAt(m.mind.goal), geom.BlockPos{X: 4, Y: 63})
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 62, Z: 0.5}})
	b.pass(1)
	n := 0
	for range 100 {
		if turtlePanics(0, 1.2).begin(b.shoreThought(e)) && blockAt(m.mind.goal) != blockAt(e.Body.Pos) {
			n++
		}
	}
	equal(t, "runs away in the water", n > 20, true)
}

func TestTurtleDiesOfLightning(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("turtle", 0.5, 64, 0.5)
		m.SetBase(b.known.maxHealth, 1000)
		b.Hurt(e, b.Damage("minecraft:lightning_bolt"), 1<<20)
		equal(t, "dead", m.Dead(), true)
		equal(t, "bowls", b.dropped()["minecraft:bowl"], 1)
	})
}

func TestTurtleSeeksWater(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(12, -3, 16, 3, 3)
		_, m := b.put("turtle", -8.5, 64, 0.5)
		b.until("it is in the water", 6000, func() bool { return m.fluids.Water > 0 })
	})
}

func TestTurtleSpawnsOnBeaches(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.blocks.Put(1, 63, 1, "sand")
		b.blocks.Put(1, 66, 3, "sand")
		b.pass(1)
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		f := b.kinds[b.Types.ID("minecraft:turtle")].spawns
		equal(t, "on sand", f(w, 1, geom.BlockPos{X: 1, Y: 64, Z: 1}), true)
		b.rooms[0].darkness = night
		equal(t, "on sand at midnight", f(w, 1, geom.BlockPos{X: 1, Y: 64, Z: 1}), true)
		equal(t, "on grass", f(w, 1, geom.BlockPos{X: 2, Y: 64, Z: 1}), false)
		equal(t, "higher", f(w, 1, geom.BlockPos{X: 1, Y: 67, Z: 3}), false)
		c := b.blocks.Column(geom.ChunkPos{})
		for i := range c.Sec {
			if err := c.SetLevels(world.Sky, i, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
		}
		equal(t, "in the dark", f(w, 1, geom.BlockPos{X: 1, Y: 64, Z: 1}), false)
		babies := 0
		for range 2000 {
			e := b.newMob(b.Types.ID("minecraft:turtle"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			if b.finish(e, b.level, Naturally); e.Logic.(*Mob).Baby() {
				babies++
			}
		}
		if share := float64(babies) / 2000; math.Abs(share-turtleBabies) > 0.02 {
			t.Errorf("%.3f are babies", share)
		}
	})
}

// --- frogs --------------------------------------------------------------------------------------------------------------

// cube puts a slime or magma cube of a size that does nothing.
func (b *lab) shoreCube(name string, x, z float64, size int32) *entity.Entity {
	if name != "slime" {
		b.mindless(name)
	}
	e, m := b.put(name, x, 64, z)
	if cube, ok := m.Nature.(*Slime); ok {
		cube.become(b.Entities, e, size)
	}
	e.SetInt(b.known.size, size)
	m.Still, m.Health = true, float32(size*size)
	return e
}

func TestFrogEats(t *testing.T) {
	lights := map[string]string{"cold": "minecraft:verdant_froglight", "warm": "minecraft:pearlescent_froglight", "temperate": "minecraft:ochre_froglight", "": "minecraft:ochre_froglight"}
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		for look, light := range lights {
			for prey, want := range map[string]string{"magma_cube": light, "slime": "minecraft:slime_ball"} {
				e, _ := b.put("frog", 0.5, 64, 0.5)
				if look != "" {
					e.Extra.Put("variant", "minecraft:"+look)
				}
				b.dressUp(e)
				big := b.shoreCube(prey, 2.5, 4.5, 2)
				o := b.shoreCube(prey, 6.5, 0.5, 1)
				tongue := false
				b.until(look+" eats "+prey, 1200, func() bool {
					tongue = tongue || e.Body.Pose == b.Types.Pose("using_tongue") && e.Meta[b.Types.Slot("Frog", "DATA_TONGUE_TARGET_ID")] == any(int32(o.ID))
					return !alive(o)
				})
				equal(t, "tongue", tongue, true)
				got := b.dropped()
				equal(t, look+" leaves of "+prey, got[want], 1)
				equal(t, "kinds of drops", len(got), 1)
				b.pass(20)
				equal(t, "still eats", e.Body.Pose == b.Types.Pose("using_tongue"), false)
				equal(t, "tongue is back", e.Meta[b.Types.Slot("Frog", "DATA_TONGUE_TARGET_ID")], nil)
				equal(t, "the big one", alive(big), true)
				b.exit(e, entity.Discarded)
				b.exit(big, entity.Discarded)
				b.shoreClear()
			}
		}
	})
}

// A frog cannot eat a player whom a plugin gives it, and goes on as before.
func TestFrogsEatNoPlayers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	e, m := b.put("frog", 0.5, 64, 0.5)
	b.pass(3)
	m.Nature.(*Frog).croaks = 0
	equal(t, "takes the target", b.SetTarget(e, p.Entity, AtPrey), true)
	equal(t, "still has it", m.mind.target, p.ID)
	equal(t, "goes to eat her", frogEats(0).begin(b.shoreThought(e)), false)
}

// frogKeeper is a plugin that lets no frog take aim at anybody.
type frogKeeper struct{ Quiet }

func (frogKeeper) Targeting(_ *entity.Entity, to **entity.Entity, _ Aim) bool { return *to == nil }

// What a plugin keeps from a frog, or takes away from it, is not eaten.
func TestFrogsLeaveWhatPluginsKeep(t *testing.T) {
	for _, late := range []bool{false, true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 9.5)
		if !late {
			b.env.Listener = frogKeeper{}
		}
		e, m := b.put("frog", 0.5, 64, 0.5)
		o := b.shoreCube("slime", 5.5, 0.5, 1)
		if late {
			b.until("it takes aim", 400, func() bool { return m.mind.target == o.ID })
			b.SetTarget(e, nil, AimByPlugin)
			b.env.Listener = frogKeeper{}
		}
		b.pass(600)
		equal(t, "the slime lives", alive(o), true)
	}
}

// On a lead in the water they rest beside whoever holds it.
func TestTiedSwimmersRest(t *testing.T) {
	for _, name := range []string{"axolotl", "frog"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.shorePond(-10, -10, 10, 10, 6)
		p, _ := b.join("Anna", 0.5, 62, 0.5)
		e, m := b.put(name, 3.5, 62, 0.5)
		b.Lead(e, p.Entity)
		ways, was := 0, m.mind.since
		for range 1000 {
			if b.pass(1); m.mind.since != was {
				ways, was = ways+1, m.mind.since
			}
		}
		if ways > 60 {
			t.Errorf("a tied %s looks for %d ways in 1000 ticks", name, ways)
		}
	}
}

// Nobody takes aim at somebody in the corner of what they look through, whom they would lose again at once.
func TestHuntersLookInACircle(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 40.5)
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	m.SetBase(b.known.speed, 0)
	b.place(14, 77, 0, 14, 77, 0, "stone")
	_, z := b.put("zombie", 14.5, 78, 0.5)
	z.Still = true
	for range 400 {
		b.pass(1)
		equal(t, "target of "+string(b.Types.Info(e.Type).Key), m.mind.target, entity.ID(0))
	}
}

func TestFrogSpots(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(0, 0, 0, 0, 1)
	b.pass(1)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	at := geom.BlockPos{Y: 64}
	equal(t, "a single block of water", frogSpot(w, at), false)
	b.blocks.Put(1, 63, 0, "water[level=3]")
	equal(t, "beside flowing water", frogSpot(w, at), true)
	equal(t, "above flowing water", frogSpot(w, beside(at, geom.East)), false)
	b.blocks.Put(0, 64, 0, "stone")
	equal(t, "below a block", frogSpot(w, at), false)
}

func TestFrogBites(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("frog", 0.5, 64, 0.5)
	x, far, near := m.Nature.(*Frog), b.shoreCube("slime", 4.5, 0.5, 1), b.shoreCube("slime", 1.5, 0.5, 1)
	frogBites(b.Entities, e, m, &deed{other: far.ID})
	equal(t, "one that got away lives", alive(far), true)
	b.env.Listener = &shoreEar{}
	frogBites(b.Entities, e, m, &deed{other: near.ID})
	equal(t, "one that nobody may hurt lives", alive(near), true)
	equal(t, "leaves it alone", x.missed == near.ID && x.leaves > 0, true)
	b.env.Listener, near.Logic.(*Mob).pause = Quiet{}, 0
	frogBites(b.Entities, e, m, &deed{other: near.ID})
	equal(t, "swallowed whole", alive(near), false)
	equal(t, "drops", b.dropped()["minecraft:slime_ball"], 1)
}

func TestFrogLooks(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		for tag, want := range map[key.Key]string{"minecraft:spawns_cold_variant_frogs": "cold", "minecraft:spawns_warm_variant_frogs": "warm", "minecraft:is_river": "temperate"} {
			if want == "temperate" { // rivers are of two kinds
				id := b.data.ID(biomes, "minecraft:river")
				for i := range b.blocks.Column(geom.ChunkPos{}).Sec {
					b.blocks.Column(geom.ChunkPos{}).Sec[i].Biome = uint16(id)
				}
			} else if !b.shoreBiome(tag) {
				t.Fatalf("no biome of %s", tag)
			}
			e := b.Spawn(b.level, b.Types.ID("minecraft:frog"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
			look, _ := e.Extra.String("variant")
			equal(t, "a frog", look, "minecraft:"+want)
			child := b.newMob(e.Type, e.Body.Pos)
			b.SetGrowth(child, -childhood)
			b.bears(child, e, e)
			look, _ = child.Extra.String("variant")
			equal(t, "one out of an egg", look, "minecraft:"+want)
			equal(t, "a small one", child.Logic.(*Mob).Baby(), false)
			b.exit(e, entity.Discarded)

			tad, m := b.put("tadpole", 0.5, 64, 0.5)
			m.Nature.(*Tadpole).Age, m.Stays = tadpoleGrown-3, true
			b.pass(8)
			equal(t, "tadpoles", alive(tad), false)
			grown := b.of("frog")
			if len(grown) != 1 {
				t.Fatalf("%d frogs", len(grown))
			}
			look, _ = grown[0].Extra.String("variant")
			equal(t, "one that was a tadpole", look, "minecraft:"+want)
			id := b.data.ID("minecraft:frog_variant", key.Full(look))
			equal(t, "others see it", grown[0].Meta[b.Types.Slot("Frog", "DATA_VARIANT_ID")], any(id))
			equal(t, "it stays", grown[0].Logic.(*Mob).Stays, true)
			equal(t, "young", grown[0].Logic.(*Mob).Baby(), false)
			b.exit(grown[0], entity.Discarded)
		}
	})
}

func TestFrogBreeds(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		var both [2]*Mob
		var list [2]*entity.Entity
		for i := range both {
			list[i], both[i] = b.put("frog", float64(i)*2+0.5, 64, 2.5)
			b.hold(p, "slime_ball", 1)
			equal(t, "eats", b.Interact(p, list[i], Touch{}), true)
		}
		b.hold(p, "stone", 1)
		b.until("they have bred", 600, func() bool { return both[0].Growth > 0 })
		carries := 0
		if both[1].Nature.(*Frog).Pregnant {
			carries = 1
		}
		equal(t, "the other one", both[1-carries].Nature.(*Frog).Pregnant, false)
		equal(t, "frogs", len(b.of("frog")), 2)
		b.exit(list[1-carries], entity.Discarded)
		b.pass(300)
		saved := b.again(list[carries])
		b.exit(list[carries], entity.Discarded)
		fresh, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		x := fresh.Logic.(*Mob).Nature.(*Frog)
		equal(t, "carries after loading", x.Pregnant, true)
		b.enter(fresh, b.level)
		b.shorePond(-14, -3, -10, 3, 2)
		b.Move(fresh, Place{Level: b.level, Pos: geom.Vec3{X: -6.5, Y: 64, Z: 0.5}})
		b.env.Listener = &shoreEar{}
		x.spot = geom.BlockPos{X: -10, Y: 64}
		frogSpawns(b.Entities, fresh, fresh.Logic.(*Mob), nil)
		equal(t, "waits when somebody objects", x.waits, int32(frogPatience))
		equal(t, "and carries them on", x.Pregnant, true)
		b.env.Listener = Quiet{}
		b.until("it lays", 3000, func() bool { return !x.Pregnant })
		spawn := b.shoreCount("minecraft:frogspawn")
		if len(spawn) != 1 || spawn[0].Y != 64 || b.shoreBlock(beside(spawn[0], geom.Down)) != "minecraft:water" {
			t.Errorf("spawn at %v", spawn)
		} else if d := math.Sqrt(between(fresh.Body.Pos, middle(spawn[0]))); d > frogTongue+0.5 {
			t.Errorf("laid from %.1f blocks away", d)
		}
		_, there := func() (any, bool) {
			brain, _ := b.Save(fresh).Compound("Brain")
			memories, _ := brain.Compound("memories")
			return memories.Get(frogCarries)
		}()
		equal(t, "carries after that", there, false)
	})
}

// frogPen is a meadow of 13 by 13 blocks with high walls, and a lily pad in the middle.
func (b *lab) frogPen() {
	b.blocks.Fill(-7, 64, -7, 7, 80, 7, "stone")
	b.blocks.Fill(-6, 64, -6, 6, 80, 6, "air")
	b.blocks.Put(0, 63, 0, "water")
	b.blocks.Put(0, 64, 0, "lily_pad")
}

// On the official server 71 of 111 jumps with the only lily pad in reach went there.
func TestFrogJumps(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.frogPen()
		b.join("Anna", 20.5, 64, 0.5)
		pads, near := 0, 0
		for i := range 20 {
			e, m := b.put("frog", 2.5, 64, float64(i%4)-1.5)
			x, was, could := m.Nature.(*Frog), int32(0), false
			for range 6000 {
				b.pass(1)
				if x.aloft > 0 && was == 0 {
					equal(t, "pose", e.Body.Pose, b.Types.Pose("long_jumping"))
					p := blockAt(e.Body.Pos)
					could = max(abs(p.X), abs(p.Z)) <= frogFarthest && (p.X != 0 || p.Z != 0)
				}
				if x.aloft == 0 && was > 0 && could {
					if near++; b.shoreBlock(blockAt(e.Body.Pos)) == "minecraft:lily_pad" {
						pads++
					}
				}
				was = x.aloft
			}
			b.exit(e, entity.Discarded)
		}
		if near < 150 || pads*100 < near*45 || pads*100 > near*85 {
			t.Errorf("%d of %d jumps go to the lily pad", pads, near)
		}
	})
}

// shoreLeap waits until a frog is in the middle of a jump.
func (b *lab) shoreLeap(e *entity.Entity) *Frog {
	b.t.Helper()
	x := e.Logic.(*Mob).Nature.(*Frog)
	b.until("it jumps", 6000, func() bool { return x.aloft == 4 })
	equal(b.t, "pose", e.Body.Pose, b.Types.Pose("long_jumping"))
	return x
}

func TestFrogJumpsEnd(t *testing.T) {
	for name, meddle := range map[string]func(b *lab, e *entity.Entity){
		"by itself": func(*lab, *entity.Entity) {},
		"floating": func(b *lab, e *entity.Entity) {
			b.AddEffect(e, Effect{ID: b.known.lift, Ticks: Endless}, ByUnknown, nil)
		},
		"in a boat": func(b *lab, e *entity.Entity) {
			b.Ride(e, b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), e.Body.Pos, 0))
			b.pass(2)
			equal(b.t, "ticks in the air", e.Logic.(*Mob).Nature.(*Frog).aloft, int32(0))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.frogPen()
			e, _ := b.put("frog", 2.5, 64, 0.5)
			x := b.shoreLeap(e)
			meddle(b, e)
			b.until("it is over", frogLongest+4, func() bool { return x.aloft == 0 })
			b.until("it stands or croaks", 4, func() bool { return e.Body.Pose != b.Types.Pose("long_jumping") })
		})
	}
}

func TestFrogJumpEndsItsCroak(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.frogPen()
	e, m := b.put("frog", 2.5, 64, 0.5)
	x := m.Nature.(*Frog)
	x.rests = math.MaxInt32
	b.until("it croaks", 6000, func() bool { return e.Body.Pose == b.Types.Pose("croaking") })
	e.Body.Pos = geom.Vec3{X: 2.5, Y: 64, Z: 0.5}
	x.croaks, x.rests = 6000, 0
	b.shoreLeap(e)
	equal(t, "goes on croaking", x.croaks > 0, false)
}

func TestFrogIsPushedInTheAir(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.frogPen()
	e, _ := b.put("frog", 2.5, 64, 0.5)
	b.shoreLeap(e)
	b.SetVelocity(e, geom.Vec3{X: 0.3, Y: 0.5, Z: 0.4})
	from := e.Body.Pos
	b.pass(3)
	if x, z := e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z; x < 0.8 || z < 1.1 {
		t.Errorf("it moved by %.2f, %.2f", x, z)
	}
}

func TestFrogArcs(t *testing.T) {
	for _, height := range []float64{-3, 0, 1, 3} {
		for up := frogWeakest; up <= frogStrongest; up += 0.04 {
			ticks, ok := frogFlight(up, 0.08, height)
			y, v := 0.0, up
			for range ticks {
				y += v
				v = (v - 0.08) * airDrag
			}
			if ok && (y > height || y < height-1.2) {
				t.Errorf("with %.2f it comes down at %.2f, not %.0f", up, y, height)
			}
		}
	}
}

// The official server lets frogs jump at 65 to 80 degrees, up to 4 blocks to each side and 2 up or down, and in between up to 8 blocks high.
func TestFrogArcsReach(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("frog", 0.5, 64, 0.5)
	b.pass(1)
	high := 0.0
	for x := range frogFarthest + int32(1) {
		for y := int32(-frogUp); y <= frogUp; y++ {
			for range 20 {
				v, ok := b.shoreThought(e).frogArc(geom.BlockPos{X: x, Y: 64 + y, Z: 4})
				angle := math.Atan2(v.Y, math.Hypot(v.X, v.Z)) * 180 / math.Pi
				if off := math.Abs(angle/5 - math.Round(angle/5)); y >= 0 && (!ok || off > 1e-6 || angle < 64 || angle > 81) {
					t.Fatalf("to %d %d: %v at %.1f degrees", x, y, ok, angle)
				}
				rise := 0.0
				for v.Y > 0 {
					rise, v.Y = rise+v.Y, (v.Y-0.08)*airDrag
				}
				high = max(high, rise)
			}
		}
	}
	if high < 7 || high > 9 {
		t.Errorf("the highest rises by %.1f", high)
	}
	b.blocks.Fill(3, 64, -2, 3, 74, 2, "stone")
	_, ok := b.shoreThought(e).frogArc(geom.BlockPos{X: 4, Y: 64})
	equal(t, "through a wall", ok, false)
}

// The official server showed no jump on level ground, and many as soon as something is in the way or water is near.
func TestFrogsJumpWhereTheyCannotWalk(t *testing.T) {
	for name, c := range map[string]struct {
		alter func(b *lab)
		jumps bool
		fits  func(p geom.Vec3) bool // where it may come down
	}{
		"level":  {func(*lab) {}, false, nil},
		"carpet": {func(b *lab) { b.blocks.Fill(2, 64, -6, 2, 64, 6, "red_carpet") }, false, nil},
		"far":    {func(b *lab) { b.blocks.Fill(6, 64, -6, 7, 65, 6, "stone") }, false, nil},
		"too high": {func(b *lab) {
			b.blocks.Fill(-6, 64, -6, -1, 66, 6, "stone")
			b.blocks.Fill(1, 64, -6, 6, 66, 6, "stone")
		}, false, nil},
		"ditch": {func(b *lab) { b.blocks.Fill(2, 50, -6, 2, 63, 6, "air") }, true, func(p geom.Vec3) bool { return p.X > 2.5 }},
		"ledge": {func(b *lab) { b.blocks.Fill(3, 64, -6, 5, 65, 6, "stone") }, true, func(p geom.Vec3) bool { return p.X > 2.5 && p.Y == 66 }},
		"water": {func(b *lab) { b.blocks.Put(4, 63, 4, "water") }, true, func(p geom.Vec3) bool { return true }},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			c.alter(b)
			e, _ := b.put("frog", 0.5, 64, 0.5)
			b.pass(2)
			count := 0
			for range 1000 {
				v, ok := b.shoreThought(e).frogJump(make([]bool, len(b.data.States)))
				if !ok {
					continue
				}
				count++
				at := e.Body.Pos
				for at = plus(at, v); v.Y > 0 || b.rooms[0].space.Free(e.Body.Size.At(at), entity.Stance{}); at = plus(at, v) {
					v.Y = (v.Y - 0.08) * airDrag
				}
				if at.Y = math.Ceil(at.Y); !c.fits(at) {
					t.Fatalf("it comes down at %.2f", at)
				}
			}
			if c.jumps != (count > 50) || !c.jumps && count > 0 {
				t.Errorf("%d jumps", count)
			}
		})
	}
}

func TestLonelyFrogsJump(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.frogPen()
	e, m := b.put("frog", 2.5, 64, 0.5)
	m.mind.idle = boredAfter
	b.shoreLeap(e)
}

func TestFrogFallsSoftly(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("frog", 0.5, 64, 0.5)
		for _, x := range []struct{ damage, left float32 }{{4, 10}, {5, 10}, {7, 8}} {
			m.Health = 10
			b.pass(25)
			b.Hurt(e, b.Damage("minecraft:fall"), x.damage)
			equal(t, fmt.Sprint("health after ", x.damage), m.Health, x.left)
		}
		b.pass(25)
		m.Health = 10
		b.Hurt(e, b.Damage(mobAttack), 4)
		equal(t, "health after a blow", m.Health, 6)
	})
}

func TestFrogCroaks(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("frog", 0.5, 64, 0.5)
	m.Nature.(*Frog).rests = math.MaxInt32
	b.until("it croaks", 6000, func() bool { return e.Body.Pose == b.Types.Pose("croaking") })
	equal(t, "others see it", e.Meta[b.known.pose], any(e.Body.Pose))
	n := 0
	b.until("it stops", frogCroakLong+10, func() bool {
		n++
		return e.Body.Pose != b.Types.Pose("croaking")
	})
	if n < frogCroakLong-3 || n > frogCroakLong+3 {
		t.Errorf("it croaks for %d ticks, want %d", n, frogCroakLong)
	}
}

func TestFrogGoesAshore(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-6, -6, 6, 6, 4)
		e, m := b.put("frog", 0.5, 60, 0.5)
		b.until("it is on land", 3000, func() bool { return m.fluids.Water <= 0 && e.Body.OnGround })
	})
}

// --- tadpoles -----------------------------------------------------------------------------------------------------------

func TestTadpoleBuckets(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		slot := b.Types.Slot("Tadpole", "AGE_LOCKED")
		for _, locked := range []bool{false, true} {
			if locked && slot == entity.NoSlot {
				continue
			}
			e, m := b.put("tadpole", 1.5, 64, 0.5)
			m.Nature.(*Tadpole).Age, m.Health = 20000, 3
			if locked {
				e.Extra.PutBool("AgeLocked", true)
				b.present(e, m)
			}
			b.hold(p, "water_bucket", 1)
			equal(t, "scooped", b.Interact(p, e, Touch{}), true)
			st := p.Inventory.Get(p.Held)
			equal(t, "bucket", b.data.Items[st.Item].Key, key.Key("minecraft:tadpole_bucket"))
			o := b.Hatch(b.level, nil, st, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, FromBucket)
			x := o.Logic.(*Mob).Nature.(*Tadpole)
			equal(t, "age", x.Age, 20000)
			equal(t, "health", o.Logic.(*Mob).Health, float32(3))
			equal(t, "others see the bucket", o.Meta[b.Types.Slot("AbstractFish", "FROM_BUCKET")], any(true))
			b.pass(10)
			equal(t, "older", x.Age, map[bool]int32{false: 20010, true: 20000}[locked])
			b.hold(p, "slime_ball", 2)
			b.Interact(p, o, Touch{})
			equal(t, "slime balls", p.Inventory.Get(p.Held).Count, map[bool]int32{false: 1, true: 2}[locked])
			want := int32(20010 + (tadpoleGrown-20010)/perSecond/mealShare*perSecond)
			equal(t, "after a meal", x.Age, map[bool]int32{false: want, true: 20000}[locked])
			saved := b.again(o)
			equal(t, "saved age", number(saved, "Age", 0), x.Age)
			equal(t, "saved bucket", number(saved, "FromBucket", 0), int32(1))
			b.exit(o, entity.Discarded)
		}
	})
}

func TestTadpoleOnLand(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		_, m := b.put("tadpole", 0.5, 64, 0.5)
		jumped := false
		b.until("it dries out", 2000, func() bool {
			jumped = jumped || !m.Dead() && m.fluids.Water <= 0 && b.of("tadpole")[0].Body.Pos.Y > 64.2
			return m.Dead()
		})
		equal(t, "flops", jumped, true)
		equal(t, "others hear it", slices.ContainsFunc(b.audience.near, func(p out.Message) bool {
			x, ok := p.(*out.Sound)
			return ok && x.Name == "minecraft:entity.tadpole.flop"
		}), true)
		items, points := b.things()
		equal(t, "drops", len(items)+int(points), 0)
	})
}

func TestTadpoleOfAnyAge(t *testing.T) {
	for _, age := range []int32{tadpoleGrown, tadpoleGrown + 100, math.MaxInt32} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.put("tadpole", 0.5, 64, 0.5)
		m.Nature.(*Tadpole).Age = age
		b.pass(4)
		equal(t, fmt.Sprint("is gone at ", age), alive(e), false)
		equal(t, "frogs", len(b.of("frog")), 1)
	}
}

func TestTadpoleAsksAgain(t *testing.T) {
	b, ear := newPackLab(t, "26.4.1", &testSky{}), &shoreEar{}
	b.env.Listener = ear
	b.shorePond(-2, -2, 2, 2, 3)
	e, m := b.put("tadpole", 0.5, 62, 0.5)
	m.Nature.(*Tadpole).Age = tadpoleGrown - 1
	b.pass(5 * tadpoleWaits)
	equal(t, "asked", ear.asked, 5)
	b.env.Listener = Quiet{}
	b.until("it is a frog", tadpoleWaits+2, func() bool { return !alive(e) })
}

func TestTadpoleSwims(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-6, -6, 6, 6, 4)
	b.join("Anna", 9.5, 64, 0.5)
	e, m := b.put("tadpole", 0.5, 62, 0.5)
	from, far := e.Body.Pos, 0.0
	for range 1500 {
		b.pass(1)
		far = max(far, math.Sqrt(between(from, e.Body.Pos)))
	}
	if far < 2 || m.Dead() || m.fluids.Water <= 0 {
		t.Errorf("it swam %.1f blocks, dead %v", far, m.Dead())
	}
}

// --- drowned ------------------------------------------------------------------------------------------------------------

func TestDrownedTargets(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*shoreSky)
		b.shorePond(-8, -8, 8, 8, 1)
		p, _ := b.join("Anna", 40.5, 64, 40.5)
		for _, name := range []string{"axolotl", "iron_golem"} {
			b.mindless(name)
		}
		for _, time := range []string{"day", "night", "thunder"} {
			sky.darkness, sky.thunder = 0, time == "thunder"
			if time == "night" {
				sky.darkness = night
			}
			dark := time != "day"
			for _, wet := range []bool{false, true} {
				for _, armed := range []bool{false, true} {
					for _, victim := range []string{"player", "player in a boat", "villager", "wandering_trader", "iron_golem", "turtle", "baby turtle", "axolotl", "cow"} {
						at := geom.Vec3{X: 11.5, Y: 64, Z: 0.5}
						if wet {
							at = geom.Vec3{X: 5.5, Y: 63, Z: 0.5}
						}
						want := true // the hour and a trident matter for no one but players
						var o *entity.Entity
						switch victim {
						case "player":
							o, want = p.Entity, dark || wet
							b.Move(o, Place{Level: b.level, Pos: at})
						case "player in a boat":
							if !wet {
								continue
							}
							o, want = p.Entity, dark
							boat := b.launch("oak_boat", at.X, 63.5, at.Z)
							b.Move(o, Place{Level: b.level, Pos: boat.Body.Pos})
							equal(t, "rows", b.Mount(o, boat), true)
						case "turtle", "cow":
							o, _ = b.put(victim, at.X, at.Y, at.Z)
							want = false
						case "baby turtle":
							o, _ = b.put("turtle", at.X, at.Y, at.Z)
							b.SetGrowth(o, -1000)
							want = !wet
						default:
							o, _ = b.put(victim, at.X, at.Y, at.Z)
						}
						if m, ok := o.Logic.(*Mob); ok {
							m.Still = true
						}
						e, m := b.put("drowned", 0.5, 63, 0.5)
						if armed {
							m.Gear[MainHand] = b.stack("trident", 1)
						}
						got := false
						for range 120 {
							b.pass(1)
							if got = m.mind.target == o.ID; got {
								break
							}
						}
						equal(t, fmt.Sprintf("hunts a %s by %s, in water %v, with a trident %v", victim, time, wet, armed), got, want)
						b.exit(e, entity.Discarded)
						if o == p.Entity {
							b.Dismount(o)
							b.Move(o, Place{Level: b.level, Pos: geom.Vec3{X: 40.5, Y: 64, Z: 40.5}})
							b.SetHealth(o, 20)
						} else {
							b.exit(o, entity.Discarded)
						}
						b.shoreClear()
					}
				}
			}
		}
	})
}

func TestDrownedLeaveVillagersAlone(t *testing.T) {
	eachShore(t, shoreSky{testSky: testSky{darkness: night}}, func(t *testing.T, b *lab) {
		_, m := b.put("drowned", 0.5, 64, 0.5)
		m.Stays = true
		for _, name := range []string{"villager", "wandering_trader", "iron_golem"} {
			for _, mild := range []bool{false, true} {
				set := b.rooms[0].set
				set.MildZombies = mild
				b.rooms[0].settle(b.Entities, set)
				o, x := b.put(name, 6.5, 64, 0.5)
				x.Still = true
				hunts := false
				for i := 0; i < 200 && !hunts; i++ {
					b.pass(1)
					hunts = m.mind.target == o.ID
				}
				equal(t, fmt.Sprintf("hunts a %s, mild %v", name, mild), hunts, !mild || name == "iron_golem")
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// By day drowned only aim at those on land, and hit nobody but those in the water. In the dark they hit both.
func TestDrownedCloses(t *testing.T) {
	for _, c := range []struct {
		victim    string
		dark, wet bool
		hits      bool
	}{
		{"villager", false, false, false}, {"iron_golem", false, false, false}, {"villager", false, true, true}, {"villager", true, false, true},
	} {
		sky := &testSky{}
		if c.dark {
			sky.darkness = night
		}
		b := newPackLab(t, "26.4.1", sky)
		if c.wet {
			b.shorePond(7, -1, 9, 1, 1)
		}
		p, _ := b.join("Anna", 0.5, 64, 30.5)
		p.Abilities.Invulnerable = true // nobody hunts her
		at := geom.Vec3{X: 8.5, Y: 64, Z: 0.5}
		if c.wet {
			at.Y = 63
		}
		o, x := b.put(c.victim, at.X, at.Y, at.Z)
		x.Still = true
		_, m := b.put("drowned", 0.5, 64, 0.5)
		m.SetBase(b.known.maxHealth, 1000)
		m.Health = 1000 // the sun burns it
		b.until("it aims at a "+c.victim, 200, func() bool { return m.mind.target == o.ID })
		whole, aims := x.Health, 0
		for range 400 {
			if b.pass(1); m.mind.target == o.ID {
				aims++
			}
		}
		equal(t, fmt.Sprintf("hits a %s, dark %v, in water %v", c.victim, c.dark, c.wet), x.Health < whole, c.hits)
		if !c.hits && aims < 400 {
			t.Errorf("it aims at a %s in %d of 400 ticks, want all", c.victim, aims)
		}
	}
}

// Behind somebody on land drowned do not swim. They walk to the wall of the water, forget the player whom they do not see from there, and get out.
func TestDrownedClimbsOutToItsVictim(t *testing.T) {
	for v, lifted := range map[string]bool{"1.21.11": true, "26.3": true, "26.4.1": false} {
		b := newPackLab(t, v, &testSky{darkness: night})
		b.shorePond(-14, -6, 0, 6, 2)
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		high := 0.0
		for i := range 8 {
			e, m := b.put("drowned", -3.5, 62, float64(i%4)-1)
			b.until("it hunts her", 200, func() bool { return m.mind.target == p.ID })
			swims := false
			b.until("it is ashore", 3000, func() bool {
				swims, high = swims || e.Flag(b.known.flags, flagSwimming), max(high, e.Body.Pos.Y-64)
				b.SetHealth(p.Entity, 20)
				return e.Body.OnGround && e.Body.Pos.Y >= 64
			})
			equal(t, v+": swims", swims, false)
			b.exit(e, entity.Discarded)
		}
		if high < 0.05 || high > 0.7 || high > 0.3 != lifted {
			t.Errorf("%s: the highest of them hops %.2f blocks above the shore, want more than .3: %v", v, high, lifted)
		}
	}
}

// Villagers they never forget, so they stay at the wall.
func TestDrownedStaysAtTheWall(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.shorePond(-14, -6, 0, 6, 2)
	p, _ := b.join("Anna", 0.5, 64, 20.5)
	p.Abilities.Invulnerable = true // nobody hunts her
	o, x := b.put("villager", 5.5, 64, 0.5)
	x.Still = true
	e, m := b.put("drowned", -3.5, 62, 0.5)
	b.until("it hunts", 200, func() bool { return m.mind.target == o.ID })
	b.pass(300)
	for range 700 {
		b.pass(1)
		if at := e.Body.Pos; at.X < 0.6 || at.X > 0.75 || at.Y > 63.1 {
			t.Fatalf("it is at %.2f %.2f, want the ground at the wall", at.X, at.Y)
		}
	}
	equal(t, "still hunts", m.mind.target, o.ID)
}

// In water that is not deeper than their legs they jump as on land.
func TestDrownedJumpsInShallowWater(t *testing.T) {
	for _, water := range []string{"water[level=5]", "water[level=7]", "water"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.blocks.Fill(-8, 64, -8, 8, 64, 8, water)
		b.blocks.Fill(3, 64, -8, 8, 64, 8, "stone")
		e, m := b.put("drowned", 0.5, 64, 0.5)
		high := 0.0
		for range 200 {
			m.mind.want = steering{to: geom.Vec3{X: 3.5, Y: 65, Z: 0.5}, pace: 1, on: true, hopping: m.mind.want.hopping}
			b.pass(1)
			high = max(high, e.Body.Pos.Y-64)
		}
		if high < 1 || high > 2 {
			t.Errorf("in %s it gets %.2f blocks up at a step, want 1 to 2", water, high)
		}
	}
}

// However far away a plugin sends them, they swim no faster than on their own ways.
func TestDrownedIsSentFarAway(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -4, 14, 4, 12)
	p, _ := b.join("Anna", 12.5, 58, 0.5)
	e, m := b.put("drowned", -12.5, 58, 0.5)
	b.until("it hunts her", 200, func() bool { return m.mind.target == p.ID })
	fastest := 0.0
	for range 60 {
		b.Head(e, geom.Vec3{X: 2000, Y: 58, Z: 0.5}, 1)
		at := e.Body.Pos
		b.pass(1)
		fastest = max(fastest, e.Body.Pos.X-at.X)
	}
	if fastest < 0.03 || fastest > 0.08 {
		t.Errorf("it swims up to %.3f blocks in a tick, want 0.03 to 0.08", fastest)
	}
}

// On the official server drowned keep whom they hunt when he gets out of the water, and when the sun rises.
func TestDrownedKeepsWhoGoesAshore(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-4, -4, 4, 4, 3)
	p, _ := b.join("Anna", 2.5, 62, 0.5)
	e, m := b.put("drowned", 0.5, 61, 0.5)
	b.until("it hunts", 200, func() bool { return m.mind.target == p.ID })
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 7.5, Y: 64, Z: 0.5}})
	b.pass(20)
	equal(t, "target", TargetOf(e), p.ID)
}

// On the official server drowned go to water 10 blocks away to the west and north, 9 to the east and south, 5 below and 2 above their feet.
func TestDrownedLeaveLandByDay(t *testing.T) {
	for _, c := range []struct {
		x, y, z int32
		goes    bool
	}{
		{9, -1, 0, true}, {10, -1, 0, false}, {-10, -1, 0, true}, {-11, -1, 0, false}, {0, -1, 9, true}, {0, -1, 10, false}, {0, -1, -10, true}, {0, -1, -11, false},
		{5, -5, 0, true}, {5, -6, 0, false}, {5, 2, 0, true}, {5, 3, 0, false},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.put("drowned", 0.5, 64, 0.5)
		b.pass(3)
		b.blocks.Put(c.x, 64+c.y, c.z, "water")
		g, went := drownedSeeksWater(0), false
		for i := 0; i < 30000 && !went; i++ { // one of 320 finds it
			m.mind.way = m.mind.way[:0]
			went = g.begin(b.shoreThought(e))
		}
		if went != c.goes {
			t.Errorf("to water at %d %d %d: %v", c.x, c.y, c.z, went)
		}
	}
}

// On the official server drowned beside a pond are in it within 120 ticks by day, whether there are eggs or not.
func TestDrownedLeaveEggsByDay(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.farmLand(2)
		b.place(-12, 62, -4, -9, 63, 4, "water")
		for _, caged := range []bool{false, true} {
			if caged {
				b.place(-1, 64, -1, 1, 66, 1, "glass")
				b.place(0, 64, 0, 0, 66, 0, "air")
			}
			b.place(0, 64, 0, 0, 64, 0, "turtle_egg")
			e, m := b.put("drowned", -2.5, 64, 0.5)
			b.until("it is in the water", 300, func() bool { return m.fluids.Water > 0 })
			equal(t, "eggs", b.shoreBlock(geom.BlockPos{Y: 64}), "minecraft:turtle_egg")
			b.exit(e, entity.Discarded)
		}
	})
}

func TestDrownedStrikesBack(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m := b.put("drowned", 0.5, 64, 0.5)
		other, x := b.put("drowned", 0.5, 64, 4.5)
		m.Gear[MainHand], m.Gear[Head] = b.stack("trident", 1), b.stack("iron_helmet", 1) // no hit counts right after the sun has hurt it
		m.SetBase(b.known.maxHealth, 1000)
		m.Health = 1000
		b.pass(2)
		b.Hurt(e, Source{Type: b.Damage("minecraft:trident").Type, By: other}, 1)
		b.pass(4)
		equal(t, "target after a stray trident", m.mind.target, entity.ID(0))
		b.pass(30)
		m.pause = 0 // the sun may have burned it just now
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.pass(4)
		equal(t, "target", m.mind.target, p.ID)
		equal(t, "of the other", x.mind.target, p.ID)
	})
}

func TestDrownedGear(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		kind, seen := b.Types.ID("minecraft:drowned"), map[string]float64{}
		const n = 20000
		for range n {
			e := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.finish(e, b.level, ByPlugin)
			m := e.Logic.(*Mob)
			for slot, st := range m.Gear {
				if st.Count > 0 {
					seen[gearNames[slot]+" "+string(b.data.Items[st.Item].Key)]++
				}
			}
			if m.Gear[OffHand].Count > 0 {
				chances, _ := e.Extra.Compound("drop_chances")
				equal(t, "chance to drop the shell", decimal(chances, "offhand", 0), float64(alwaysDropped))
			}
			if m.Baby() {
				seen["baby"]++
			}
			if pace := m.Value(b.known.speed) / m.Base(b.known.speed); math.Abs(pace-map[bool]float64{true: 1 + babySpeed, false: 1}[m.Baby()]) > 1e-6 {
				t.Errorf("baby %v: %.2f times as fast", m.Baby(), pace)
			}
		}
		want := map[string]float64{"mainhand minecraft:trident": 0.0625, "mainhand minecraft:fishing_rod": 0.0375, "offhand minecraft:nautilus_shell": 0.03, "baby": 0.05}
		for name, share := range want {
			if got := seen[name] / n; math.Abs(got-share) > 0.007 {
				t.Errorf("%s: %.4f, want %.4f", name, got, share)
			}
		}
		equal(t, "kinds of gear", len(seen), len(want))
	})
}

func TestDrownedRiders(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.mindless("chicken")
		kind := b.Types.ID("minecraft:drowned")
		for _, x := range []struct {
			river bool
			why   Reason
			share float64
		}{{false, Naturally, 0.5}, {true, Naturally, 0}, {false, Called, 0}, {false, ByPlugin, 0}} { // the share of zombie nautiluses
			b.shoreBiome("minecraft:is_ocean")
			if x.river {
				b.shoreBiome("minecraft:more_frequent_drowned_spawns")
			}
			armed, ride, babies, chickens := 0.0, 0.0, 0.0, 0.0
			for range 6000 {
				e := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.finish(e, b.level, x.why)
				m := e.Logic.(*Mob)
				trident := b.isItem(m.Gear[MainHand], trident)
				if !trident && !m.Baby() {
					equal(t, "one without a trident rides", m.Nature.(*drownedLife).rides, false)
					continue
				}
				b.appear(e, b.level, x.why)
				mount := b.level.Ents.ByID(e.Vehicle)
				switch {
				case m.Baby():
					if babies++; mount != nil {
						equal(t, "mount of a baby", b.data.Entities[mount.Type].Key, "minecraft:chicken")
						chickens++
					}
				default:
					if armed++; mount != nil {
						equal(t, "mount", b.data.Entities[mount.Type].Key, "minecraft:zombie_nautilus")
						ride++
					}
				}
				if mount != nil {
					b.exit(mount, entity.Discarded)
				}
				if alive(e) {
					b.exit(e, entity.Discarded)
				}
			}
			if got := ride / armed; math.Abs(got-x.share) > 0.12 {
				t.Errorf("%+v: %.2f ride", x, got)
			}
			if got := chickens / babies; got < 0.01 || got > 0.1 {
				t.Errorf("%+v: %.2f ride chickens", x, got)
			}
		}
	})
}

func TestDrownedComeWithTheirMount(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.mindless("zombie_nautilus")
	b.shorePond(-4, -4, 4, 4, 4)
	e := b.newMob(b.Types.ID("minecraft:drowned"), geom.Vec3{X: 0.5, Y: 61, Z: 0.5})
	e.Logic.(*Mob).Nature.(*drownedLife).rides = true
	b.appear(e, b.level, Naturally)
	equal(t, "rides", e.Vehicle != 0, true)
	equal(t, "mounts", len(b.of("zombie_nautilus")), 1)
	b.pass(20)
	equal(t, "mounts later", len(b.of("zombie_nautilus")), 1)
}

func TestDrownedSpares(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		o, m := b.put("axolotl", 0.5, 64, 0.5)
		other, _ := b.put("drowned", 0.5, 64, 0.5)
		spares, x := b.kinds[other.Type].spares, b.shoreThought(other)
		equal(t, "one of its kind", spares(x, other), true)
		equal(t, "an axolotl", spares(x, o), false)
		m.Nature.(*Axolotl).playing = 5
		m.Nature.show(b.Entities, o)
		equal(t, "one that plays dead", spares(x, o), true)
	})
}

func TestDrownedFollowsTheDay(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*shoreSky)
		b.shorePond(-6, -6, 6, 6, 5)
		sky.darkness = night
		e, m := b.put("drowned", 0.5, 59, 0.5)
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		p.Abilities.Invulnerable = true                        // nobody hunts her
		b.until("it is on land by night", 40000, func() bool { // it seldom thinks of it
			if e.Flag(b.known.flags, flagSwimming) {
				t.Fatal("it swims without a victim")
			}
			return m.fluids.Water <= 0 && e.Body.OnGround
		})
		b.pass(20)
		equal(t, "pose on land", e.Body.Pose, b.known.standing)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 11.5, Y: 64, Z: 0.5}})
		sky.darkness = 0
		m.SetBase(b.known.maxHealth, 1000)
		m.Health = 1000
		b.until("it is in the water by day", 4000, func() bool { return m.fluids.Water > 0 })
		b.until("it is at the bottom", 3000, func() bool { return e.Body.Pos.Y < 59.1 })
	})
}

func TestDrownedThrowsTridents(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.env.Sky.(*shoreSky).darkness = night
		e, m := b.put("drowned", 0.5, 64, 0.5)
		m.Gear[MainHand] = b.stack("trident", 1)
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		p.SetBase(b.known.maxHealth, 1000)
		b.SetHealth(p.Entity, 1000)
		seen, first, last := map[entity.ID]int{}, 0, 0
		hits, was := []float32{}, p.Health
		for n := range 400 {
			b.pass(1)
			for _, o := range b.of("trident") {
				if x := o.Logic.(*Projectile); seen[o.ID] == 0 {
					equal(t, "picked up by", x.Pickup, Nobody)
					if last = n; len(seen) == 0 {
						first = n
					}
					seen[o.ID] = n + 1
				}
			}
			if p.Health < was {
				hits = append(hits, was-p.Health)
			}
			was = p.Health
		}
		if pause := float64(last-first) / float64(len(seen)-1); len(seen) < 8 || math.Abs(pause-drownedThrowRest) > 2 {
			t.Errorf("%d tridents, one in %.1f ticks", len(seen), pause)
		}
		if len(hits) == 0 || slices.Max(hits) != tridentDamage {
			t.Errorf("damage %v", hits)
		}
		equal(t, "keeps it", m.Gear[MainHand].Count, 1)
		equal(t, "raises it", e.Flag(b.known.living, usesItem), true)
		if d := flat(e, p.Entity); d < 5 {
			t.Errorf("it came as close as %.1f blocks", d)
		}
	})
}

// loyalSpells lets everything with a patch come back.
type loyalSpells struct{ noSpells }

func (loyalSpells) Change(q loot.Quantity, _ string, st item.Stack, v float32, _ *loot.Context) float32 {
	if q == loot.ReturnSpeed && st.Patch != nil {
		return 3
	}
	return v
}

// On the official server the first trident flies 40 ticks after the drowned has found somebody, also from 25 blocks. Then it comes up to 10 blocks close.
func TestDrownedThrowsFromAfar(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	e, m := b.put("drowned", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("trident", 1)
	p, _ := b.join("Anna", 25.5, 64, 0.5)
	p.SetBase(b.known.maxHealth, 1000)
	b.SetHealth(p.Entity, 1000)
	b.SetTarget(e, p.Entity, AtPlayer)
	first := 0
	for n := 1; n <= 60 && first == 0; n++ {
		if b.pass(1); len(b.of("trident")) > 0 {
			first = n
		}
	}
	if first < 40 || first > 43 {
		t.Errorf("the first trident flies after %d ticks", first)
	}
	b.pass(300)
	if far := flat(e, p.Entity); far < 9 || far > 10 {
		t.Errorf("it stops %.1f blocks away", far)
	}
}

func TestDrownedTridentsComeBack(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.env.Spells = loyalSpells{}
	_, m := b.put("drowned", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.env.Items.WithDamage(b.stack("trident", 1), 1)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	p.SetBase(b.known.maxHealth, 1000)
	b.SetHealth(p.Entity, 1000)
	b.until("it throws", 400, func() bool { return len(b.of("trident")) > 0 })
	first := b.of("trident")[0]
	b.until("it comes back", 60, func() bool { return first.Logic.(*Projectile).returning })
	b.until("it is there again", 60, func() bool { return !alive(first) })
	equal(t, "items", len(b.of("item")), 0)
}

func TestDrownedSpawns(t *testing.T) {
	eachShore(t, shoreSky{testSky: testSky{darkness: night}}, func(t *testing.T, b *lab) {
		b.shorePond(-3, -3, 3, 3, 8)
		c := b.blocks.Column(geom.ChunkPos{})
		for i := range c.Sec {
			if err := c.SetLevels(world.Sky, i, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
		}
		b.pass(1)
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		f, d := b.kinds[b.Types.ID("minecraft:drowned")].spawns, dice(7)
		share := func(y int32) float64 {
			n := 0
			for range 20000 {
				if d.next(); f(w, d, geom.BlockPos{X: 0, Y: y, Z: 0}) {
					n++
				}
			}
			return float64(n) / 20000
		}
		b.shoreBiome("minecraft:more_frequent_drowned_spawns")
		if got := share(62); math.Abs(got-1.0/drownedInRivers) > 0.01 {
			t.Errorf("share in rivers %.4f", got)
		}
		b.shoreBiome("minecraft:is_ocean")
		if got := share(57); math.Abs(got-1.0/drownedElsewhere) > 0.006 {
			t.Errorf("share in the sea %.4f", got)
		}
		equal(t, "higher", share(58), 0)
		equal(t, "at the bottom", share(56), 0)
		equal(t, "on land", share(64), 0)
		b.sunlight()
		b.env.Sky.(*shoreSky).darkness = 0
		b.pass(1)
		equal(t, "in the light", share(57), 0)
	})
}

// The official servers 1.21.11, 26.3 and 26.4.1 were asked for all of these.
func TestTurnTimesAreDescribed(t *testing.T) {
	const wet, iced, stray = "InWaterTime", "FrostbiteConversionTime", "StrayConversionTime"
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		want := map[string]string{"drowned": wet, "zombie": wet, "husk": wet, "zombie_villager": wet, "zombified_piglin": wet, "skeleton": stray, "stray": "", "bogged": "", "cow": ""}
		if b.has("minecraft:frostbite") {
			want = map[string]string{"drowned": iced, "zombie": wet + iced, "husk": wet + iced, "zombie_villager": "", "zombified_piglin": "", "frostbite": wet, "skeleton": stray, "stray": ""}
		}
		for name, times := range want {
			e, _ := b.put(name, 0.5, 64, 0.5)
			c, got := b.Describe(e), ""
			for _, field := range []string{wet, iced, stray} {
				if number(c, field, 0) == -1 {
					got += field
				}
			}
			equal(t, name, got, times)
			equal(t, name+" under water", c.Has("DrownedConversionTime"), strings.Contains(times, wet))
			b.exit(e, entity.Discarded)
		}
	})
}

func TestDrownedTurningIsSaved(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("drowned", 0.5, 64, 0.5)
		turningOf(m).Turns = 123
		saved := b.Save(e)
		equal(t, "saved", number(saved, "FrostbiteConversionTime", -1), 123)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		want := int32(-1)
		if b.has("minecraft:frostbite") {
			want = 123
		}
		equal(t, "loaded", turningOf(again.Logic.(*Mob)).Turns, want)
	})
}

func TestDrownedKeepsGearWhenTurned(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		m.Gear[MainHand] = b.stack("iron_sword", 1)
		to := b.turnInto(e, m, b.Types.ID("minecraft:drowned"), Drowned)
		equal(t, "sword", to.Logic.(*Mob).Gear[MainHand], b.stack("iron_sword", 1))
		equal(t, "rides", to.Logic.(*Mob).Nature.(*drownedLife).rides || to.Logic.(*Mob).mind.mounts, false)
	})
}

// The official server moves all but those that live in the water by 0.07 blocks in a tick, in every version.
func TestCurrentsCarryBeings(t *testing.T) {
	eachShore(t, shoreSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(0, 64, 0, 6, 66, 9, "stone")
		b.blocks.Fill(1, 64, 1, 5, 66, 8, "air")
		for z := range int32(8) {
			b.blocks.Fill(1, 64, z+1, 5, 64, z+1, fmt.Sprintf("water[level=%d]", z))
		}
		for kind, speed := range map[string]float64{
			"zombie": 0.07, "drowned": 0.07, "bee": 0.07, "allay": 0.07, "bat": 0.07, "ghast": 0.07, "vex": 0.07,
			"axolotl": 0, "turtle": 0, "frog": 0, "tadpole": 0, "cod": 0, "dolphin": 0,
		} {
			e, m := b.put(kind, 3.5, 64, 3.5)
			m.Dull = true
			b.pass(30)
			from := e.Body.Pos.Z
			b.pass(1)
			if got := e.Body.Pos.Z - from; math.Abs(got-speed) > 0.001 {
				t.Errorf("the current moves a %s by %.4f, want %.2f", kind, got, speed)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestZombiesStompEggs(t *testing.T) {
	eachShore(t, shoreSky{testSky: testSky{darkness: 11}}, func(t *testing.T, b *lab) {
		b.farmLand(2)
		at := geom.BlockPos{Y: 64}
		for _, kind := range []string{"zombie", "husk", "drowned", "zombie_villager", "zombified_piglin", "frostbite"} {
			if !b.has(key.MC(kind)) {
				continue
			}
			for _, silent := range []bool{false, true} {
				b.place(0, 64, 0, 0, 64, 0, "turtle_egg[eggs=3]")
				e, m := b.put(kind, 0.5, 64, 5.5)
				e.Set(b.known.silent, silent)
				healthy := m.Health
				b.audience.near = nil
				var first, gone int
				for i := 1; i < 300 && gone == 0; i++ {
					b.pass(1)
					n, _ := b.deepHeard("entity.zombie.destroy_egg")
					if now, _ := b.level.Blocks.Get(at); now != b.state("turtle_egg[eggs=3]") {
						gone = i
					} else if first == 0 && n > 0 {
						first = i
					}
				}
				stamps, volume := b.deepHeard("entity.zombie.destroy_egg")
				broken, _ := b.deepHeard("entity.turtle.egg_break")
				if want := silent && b.has("minecraft:frostbite"); want {
					if gone == 0 || stamps+broken > 0 {
						t.Errorf("a silent %s breaks the eggs at %d with %d sounds", kind, gone, stamps+broken)
					}
				} else if gone == 0 || gone-first != 61 || stamps != 11 || volume != 0.5 || broken != 1 {
					t.Errorf("a %s stomps from %d to %d with %d sounds of volume %v, and %d break", kind, first, gone, stamps, volume, broken)
				}
				if now, _ := b.level.Blocks.Get(at); now != b.state("air") {
					t.Errorf("a %s leaves some eggs", kind)
				}
				if b.pass(20); m.Health != healthy || !e.Body.OnGround {
					t.Errorf("a %s has %v of %v health after its hops", kind, m.Health, healthy)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestZombiesLookForEggs(t *testing.T) {
	const x, z = 30, 8
	for name, c := range map[string]struct {
		dx, dy int32
		above  int32 // where a block is above the eggs
		calm   bool
		want   bool
	}{
		"near": {dx: 5, want: true}, "far": {dx: 23, want: true}, "too far": {dx: 24}, "above": {dx: 5, dy: 2, want: true}, "too high": {dx: 5, dy: 3},
		"below": {dx: 5, dy: -4, want: true}, "too low": {dx: 5, dy: -5}, "covered": {dx: 5, above: 1}, "low roof": {dx: 5, above: 2}, "high roof": {dx: 5, above: 3, want: true},
		"no griefing": {dx: 5, calm: true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.farmLand(3)
			if c.calm {
				b.rules.off["minecraft:mob_griefing"] = true
			}
			at := geom.BlockPos{X: x - c.dx, Y: 64 + c.dy, Z: z}
			b.place(at.X, at.Y, at.Z, at.X, at.Y+2, at.Z, "air")
			if b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "turtle_egg"); c.above > 0 {
				b.place(at.X, at.Y+c.above, at.Z, at.X, at.Y+c.above, at.Z, "glass")
			}
			_, m := b.put("zombie", x+0.5, 64, z+0.5)
			b.pass(3)
			if got := m.mind.stomps.at == at; got != c.want {
				t.Errorf("a zombie notices the eggs: %v", got)
			}
		})
	}
}

// What the official servers 1.21.11 and 26.4.1 do when something changes after a zombie has set out for eggs.
func TestZombiesOnTheirWayToEggs(t *testing.T) {
	for name, c := range map[string]struct {
		change func(b *lab, m *Mob)
		breaks bool
	}{
		"nothing":           {func(*lab, *Mob) {}, true},
		"the rule goes off": {func(b *lab, _ *Mob) { b.rules.off["minecraft:mob_griefing"] = true }, true},
		"a roof for a while": {func(b *lab, _ *Mob) {
			b.place(0, 66, 0, 0, 66, 0, "glass")
			b.pass(stompAgain + 10) // it looks for others in vain and then waits
			b.place(0, 66, 0, 0, 66, 0, "air")
		}, false},
		"it is late": {func(_ *lab, m *Mob) { m.mind.stomps.seeks = stompGivesUp - 100 }, true},
		"it is too late": {func(b *lab, m *Mob) {
			b.rules.off["minecraft:mob_griefing"] = true // so it does not set out again
			m.mind.stomps.seeks = stompGivesUp
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			b.farmLand(2)
			b.place(0, 64, 0, 0, 64, 0, "turtle_egg")
			_, m := b.put("zombie", 5.5, 64, 0.5)
			b.pass(3)
			equal(t, "aims at", m.mind.stomps.at, geom.BlockPos{Y: 64})
			c.change(b, m)
			b.pass(200)
			equal(t, "breaks them", b.shoreBlock(geom.BlockPos{Y: 64}) == "minecraft:air", c.breaks)
		})
	}
}

// The official server gives up eggs behind glass after 1200 ticks, waits 20 and takes the closest ones again.
func TestZombiesGiveUpEggs(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.farmLand(2)
	b.place(-1, 64, -1, 1, 66, 1, "glass")
	b.place(0, 64, 0, 0, 66, 0, "air")
	b.place(0, 64, 0, 0, 64, 0, "turtle_egg")
	caged, free := geom.BlockPos{Y: 64}, geom.BlockPos{X: 3, Y: 64, Z: 1}
	_, m := b.put("zombie", 6.5, 64, 0.5)
	b.until("it sets out", 4, func() bool { return m.mind.stomps.at == caged })
	b.pass(100)
	b.place(free.X, free.Y, free.Z, free.X, free.Y, free.Z, "turtle_egg")
	if n := 100 + b.until("it takes others", 1300, func() bool { return m.mind.stomps.at == free }); n < 1220 || n > 1224 {
		t.Errorf("it takes others after %d ticks", n)
	}
}

func TestStompingIsRefused(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.farmLand(2)
	b.place(0, 64, 0, 0, 64, 0, "turtle_egg")
	ear := &shoreEar{}
	b.env.Listener = ear
	b.put("zombie", 3.5, 64, 0.5)
	b.until("somebody is asked", 300, func() bool { return ear.asked > 0 })
	b.pass(10 * stompLasts)
	if ear.asked < 6 || ear.asked > 10 {
		t.Errorf("asked %d times in %d ticks", ear.asked, 10*stompLasts)
	}
	equal(t, "eggs", b.shoreBlock(geom.BlockPos{Y: 64}), "minecraft:turtle_egg")
	feet := &guardedGround{}
	b.env.Listener = feet
	b.pass(10 * stompLasts)
	equal(t, "asked about its feet", feet.asked >= 6 && feet.asked <= 10, true)
	equal(t, "eggs that nobody may trample", b.shoreBlock(geom.BlockPos{Y: 64}), "minecraft:turtle_egg")
}

// guardedGround only lets nobody trample something, which most plugins hear of in this way.
type guardedGround struct {
	Quiet
	asked int
}

func (x *guardedGround) Trampling(*entity.Entity, geom.BlockPos) bool {
	x.asked++
	return false
}

// The official server gives points for each piece that does not fall, also when a curse makes it vanish.
func TestGearThatFallsGivesNoPoints(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 5.5, 64, 0.5)
			for name, c := range map[string]struct {
				chance float32
				cursed bool
				points bool
			}{"never": {0, false, true}, "at the hands of a player": {1, false, false}, "always": {2, false, false}, "cursed": {2, true, true}} {
				e, m := b.put("drowned", 0.5, 64, 0.5)
				m.Gear = [len(m.Gear)]item.Stack{}
				if m.Gear[OffHand] = b.stack("nautilus_shell", 1); c.cursed {
					m.Gear[OffHand] = b.spelled("iron_sword", "vanishing_curse", 1)
				}
				e.Extra.Put("drop_chances", nbt.NewCompound().Put("offhand", c.chance))
				Blame(e, p.Entity)
				d := &Death{}
				b.leave(e, m, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, d)
				fell := slices.ContainsFunc(d.Drops, func(st item.Stack) bool { return st.Item == m.Gear[OffHand].Item })
				if more := d.Experience - 5; fell == c.points || (more > 0) != c.points || more > gearPoints {
					t.Errorf("a shell that falls %s: %v, and %d points for it", name, fell, more)
				}
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// Beside a player whom they cannot get to, tadpoles still hurry.
func TestTadpolesHurryBesidePlayers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.shorePond(-14, -14, 14, 14, 6)
	var all []*entity.Entity
	for i := range 8 {
		e, _ := b.put("tadpole", float64(i)*3-10, 61, 0.5)
		all = append(all, e)
	}
	fast := func() float64 {
		b.pass(300)
		n := 0
		for range 1500 {
			b.pass(1)
			for _, e := range all {
				if v := e.Body.Vel; math.Hypot(v.X, v.Z)+math.Abs(v.Y) > 0.07 {
					n++
				}
			}
		}
		return float64(n) / 1500 / 8
	}
	if got := fast(); got > 0.02 {
		t.Errorf("alone they hurry in %.2f of all ticks, want 0", got)
	}
	b.join("Anna", 0.5, 70, 0.5)
	if got := fast(); got < 0.3 {
		t.Errorf("beside a player they hurry in %.2f of all ticks, want 0.4", got)
	}
}

// Drowned rest twice as long as others between two walks.
func TestDrownedRests(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 9.5)
	odds := func(name string) float64 {
		e, m := b.put(name, 0.5, 64, 0.5)
		b.pass(3)
		n := 0
		for _, g := range m.kind.goals {
			if g.name != "water_avoiding_random_stroll" {
				continue
			}
			for range 40000 {
				if m.mind.way = m.mind.way[:0]; g.begin(b.shoreThought(e)) {
					n++
				}
			}
		}
		b.exit(e, entity.Discarded)
		return float64(n) / 40000
	}
	if one, other := odds("drowned"), odds("cow"); one <= 0 || other/one < 1.7 || other/one > 2.4 {
		t.Errorf("it sets out in %.4f of all looks and a cow in %.4f, want half as often", one, other)
	}
}

// On land frogs croak three times as often as they walk.
func TestFrogsRestOnLand(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 9.5)
	moves, n := 0, 0
	for i := range 6 {
		b.put("frog", float64(i)*4-10, 64, 0.5)
	}
	for range 6000 {
		b.pass(1)
		for e := range b.rooms[0].ents.All() {
			if m, ok := e.Logic.(*Mob); ok {
				if n++; m.mind.way != nil && len(m.mind.way) > 0 {
					moves++
				}
			}
		}
	}
	if share := float64(moves) / float64(n); share < 0.3 || share > 0.6 {
		t.Errorf("they walk in %.2f of all ticks, want 0.47", share)
	}
}

// Steps of the first ticks of a way to the left, in thousandths of a block.
func TestFrogsTurnBeforeTheyWalk(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, pace := range map[string]float64{"frog": 1, "axolotl": 0.1 / axolotlCrawl} {
			e, m := b.put(name, 0.5, 64, 0.5)
			aimless := *m.kind
			aimless.goals, aimless.hunts = nil, nil
			m.kind = &aimless
			e.Body.Rot.Yaw, e.Body.HeadYaw = 0, 0
			b.pass(3)
			m.mind.way = append(m.mind.way[:0], geom.BlockPos{X: -3, Y: 64}, geom.BlockPos{X: -6, Y: 64})
			m.mind.at, m.mind.pace, m.mind.origin, m.mind.since = 0, pace, e.Body.Pos, b.clock
			var steps []int
			for range 11 {
				at := e.Body.Pos
				b.pass(1)
				steps = append(steps, int(math.Round(1000*math.Sqrt(between(at, e.Body.Pos)))))
			}
			equal(t, name, fmt.Sprint(steps), "[0 0 0 0 2 4 6 13 17 19 21]")
			b.exit(e, entity.Discarded)
		}
	})
}

// Steps of axolotls on the way to a mate, on land and in the water, in ten thousandths of a block for each tick.
func TestPacesOfAxolotls(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.shorePond(-10, 20, 10, 24, 3)
		for _, x := range []struct {
			where string
			y, z  float64
			want  int
		}{{"land", 64, 0.5, 220}, {"water", 62, 22.5, 400}} {
			e, m := b.put("axolotl", 3.5, x.y, x.z)
			o, mate := b.put("axolotl", -3.5, x.y, x.z)
			mate.Still = true
			m.Love, mate.Love = inLove, inLove
			step := 0.0
			for range 90 {
				m.Love, mate.Love = inLove, inLove
				at := e.Body.Pos
				b.pass(1)
				step = math.Sqrt(between(at, e.Body.Pos))
			}
			if got := int(math.Round(step * 1e4)); got < x.want-15 || got > x.want+15 {
				t.Errorf("on its way to its mate %s: %d", x.where, got)
			}
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// A young axolotl swims about first, and goes to a grown one that is far away when its way has ended.
func TestYoungAxolotlsFollowAfterTheirWay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.shorePond(-10, 20, 10, 28, 3)
		follows := 0
		for range 8 {
			o, old := b.put("axolotl", -8.5, 62, 24.5)
			old.Still = true
			e, m := b.put("axolotl", 1.5, 62, 24.5)
			b.SetGrowth(e, -childhood)
			for range 110 {
				way := m.mind.since
				b.pass(1)
				if m.mind.goals>>5&1 != 0 {
					if follows++; e.Age <= brainLooks {
						t.Errorf("it follows after %d ticks", e.Age)
					}
					break
				}
				if far := flat(e, o); e.Age > brainLooks+2 && m.fluids.Water > 0 && m.mind.since != way && m.mind.brain.seen != 0 && far > brainStrays+1 && far < brainSees-1 {
					t.Errorf("%.1f blocks away it swims on", far)
				}
			}
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
		if follows < 4 {
			t.Errorf("%d of 8 follow", follows)
		}
		o, old := b.put("axolotl", -8.5, 64, 0.5)
		old.Still = true
		e, m := b.put("axolotl", 1.5, 64, 0.5)
		b.SetGrowth(e, -childhood)
		for range 120 {
			if b.pass(1); m.mind.goals>>5&1 != 0 {
				t.Fatal("on land it breaks off its way")
			}
		}
		b.exit(o, entity.Discarded)
	})
}
