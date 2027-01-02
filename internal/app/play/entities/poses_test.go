package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestPosesOfPlugins has a player who lies, crawls and spins because a plugin wants it.
func TestPosesOfPlugins(t *testing.T) {
	heard := &poser{}
	b := newLab(t, func(e *Env) { e.Listener = heard })
	b.blocks.Fill(-4, 63, -4, 12, 63, 4, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	shown := func(what string, pose uint8, high float32) {
		t.Helper()
		equal(t, what, p.Body.Pose, pose)
		equal(t, what+", as others see it", p.Meta[b.known.pose], any(pose))
		equal(t, what+": height", p.Body.Size.Height, high)
	}
	b.pass(2)
	equal(t, "what others hear of a usual pose", p.Meta[b.known.pose], nil)
	for _, pose := range []uint8{b.known.swimming, b.known.sleeping} {
		b.Pose(p.Entity, pose, false)
		equal(t, "until the end of the tick", p.Body.Pose, pose)
		equal(t, "fixed", p.Posed, false)
		b.pass(1)
		equal(t, "its own again", p.Body.Pose, b.known.standing)
		equal(t, "what others see for a tick", p.Meta[b.known.pose], any(pose))
		b.pass(1)
		shown("its own for everybody", b.known.standing, 1.8)
	}
	for range 5 {
		b.Pose(p.Entity, b.known.swimming, false)
		b.pass(1)
		equal(t, "what others see of a pose in every tick", p.Meta[b.known.pose], any(b.known.swimming))
	}
	b.pass(1)
	shown("no longer", b.known.standing, 1.8)

	heard.poses = nil
	b.Pose(p.Entity, b.known.sleeping, true)
	b.pass(50)
	b.SetSneaking(p, true)
	b.pass(50)
	shown("lies", b.known.sleeping, 0.2)
	equal(t, "sleeps", p.sleeps || b.Sleeps(p.Entity), false)
	equal(t, "sneaks", p.Flag(b.known.flags, flagSneaking), true)
	b.Pose(p.Entity, b.known.swimming, true)
	b.pass(5)
	shown("crawls", b.known.swimming, 0.6)
	equal(t, "fixed", p.Posed, true)
	if want := []uint8{b.known.sleeping, b.known.swimming}; !slices.Equal(heard.poses, want) {
		t.Errorf("poses %v, want %v", heard.poses, want)
	}
	b.Unpose(p.Entity)
	shown("let go", b.known.crouching, 1.5)
	equal(t, "fixed", p.Posed, false)
	b.SetSneaking(p, false)

	b.Pose(p.Entity, b.known.swimming, true)
	p.sleeps = true
	b.pass(2)
	shown("crawls in bed", b.known.swimming, 0.6)
	b.Unpose(p.Entity)
	shown("sleeps", b.known.sleeping, 0.2)
	p.sleeps = false
	b.pass(1)
	shown("is up", b.known.standing, 1.8)
}

// TestPosesOutliveTheirPlayers: a fixed pose stays through death, and the dead can get one.
func TestPosesOutliveTheirPlayers(t *testing.T) {
	heard := &poser{}
	b := newLab(t, func(e *Env) { e.Listener = heard })
	b.blocks.Fill(-4, 63, -4, 12, 63, 4, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	back := Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}
	die := func() { b.Hurt(p.Entity, b.Damage("minecraft:generic_kill"), 1000) }
	b.pass(2)
	die()
	b.pass(3)
	equal(t, "pose of the dead", p.Body.Pose, b.known.standing)
	equal(t, "poses that somebody hears of", len(heard.poses), 0)
	b.Pose(p.Entity, b.known.sleeping, false)
	equal(t, "pose that the dead get", p.Body.Pose, b.known.sleeping)
	b.pass(1)
	equal(t, "pose of the dead again", p.Body.Pose, b.known.standing)
	b.Respawn(p, back)
	b.pass(2)

	b.Pose(p.Entity, b.known.swimming, true)
	die()
	b.pass(3)
	equal(t, "fixed pose of the dead", p.Body.Pose, b.known.swimming)
	b.Respawn(p, back)
	b.pass(2)
	equal(t, "pose after death", p.Body.Pose, b.known.swimming)
	equal(t, "as others see it", p.Meta[b.known.pose], any(b.known.swimming))
	equal(t, "height after death", p.Body.Size.Height, 0.6)
	equal(t, "fixed after death", p.Posed, true)
}

// poseMeddler gives a being another pose while it hears of one.
type poseMeddler struct {
	Quiet
	b     *lab
	pose  uint8
	fixed bool
	heard int
}

func (x *poseMeddler) Posed(e *entity.Entity, _ uint8) {
	if x.heard++; x.heard == 1 {
		x.b.Pose(e, x.pose, x.fixed)
	}
}

// TestLastPoseWins: what was asked for first comes last when a listener asks for something else.
func TestLastPoseWins(t *testing.T) {
	for _, c := range []struct{ fixed, inside bool }{{false, true}, {true, false}, {true, true}} {
		x := &poseMeddler{fixed: c.inside}
		b := newLab(t, func(e *Env) { e.Listener = x })
		e, _ := b.put("cow", 0.5, 64, 0.5)
		x.b, x.pose = b, b.known.sleeping
		b.Pose(e, b.known.swimming, c.fixed)
		equal(t, "pose", e.Body.Pose, b.known.swimming)
		equal(t, "fixed", e.Posed, c.fixed)
		equal(t, "poses heard of", x.heard, 2)
	}
}

func TestPosesOfPluginsForMobs(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, m := b.put("villager", 0.5, 64, 0.5)
		lies := func(what string, e *entity.Entity) {
			t.Helper()
			equal(t, what+": pose", e.Body.Pose, b.known.sleeping)
			equal(t, what+": pose as others see it", e.Meta[b.known.pose], any(b.known.sleeping))
			equal(t, what+": size", e.Body.Size, entity.Size{Width: 0.2, Height: 0.2})
			equal(t, what+": eyes", b.Eyes(e), 0.2)
			equal(t, what+": sleeps", b.Sleeps(e), false)
		}
		b.Pose(e, b.known.sleeping, true)
		b.pass(5)
		if err := b.Rewrite(e, b.Save(e).PutBool("Glowing", true)); err != nil {
			t.Fatal(err)
		}
		b.pass(5)
		lies("villager", e)
		equal(t, "asleep", m.Nature.(*Villager).slumber.asleep, false)
		b.Hurt(e, b.Damage("minecraft:generic_kill"), 1000)
		b.pass(3)
		lies("dead villager", e)
		b.Pose(e, b.known.standing, false)
		equal(t, "height of who stands", e.Body.Size.Height, 1.95)
		equal(t, "eyes of who stands", b.Eyes(e), 1.62)

		e, _ = b.put("cow", 0.5, 64, 0.5)
		b.Pose(e, b.known.sleeping, false)
		b.Hurt(e, b.Damage("minecraft:generic_kill"), 1000)
		equal(t, "pose of a dead cow", e.Body.Pose, b.known.dying)
		equal(t, "eyes of a dead cow", b.Eyes(e), 1.3)

		e = b.load(t, "slime", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Size", int32(3))
		b.Pose(e, b.known.sleeping, true)
		lies("slime", e)
		e = b.load(t, "frog", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Age", int32(-1000))
		b.Pose(e, b.known.sleeping, true)
		lies("young frog", e)
		e, m = b.put("cow", 0.5, 64, 0.5)
		m.SetBase(b.known.scale, 2)
		b.Pose(e, b.known.sleeping, true)
		lies("large cow", e)
		b.Pose(e, b.known.standing, false)
		equal(t, "height of a large cow", e.Body.Size.Height, 2.8)
		m.SetBase(b.known.scale, 1)
		b.pass(2)
		equal(t, "height of a cow that has shrunk", e.Body.Size.Height, 1.4)
		for _, kind := range []string{"Small", "Marker"} {
			e = b.load(t, "armor_stand", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, kind, int8(1))
			was, eyes := e.Body.Size, b.Eyes(e)
			b.Pose(e, b.known.sleeping, true)
			lies(kind, e)
			b.Pose(e, b.known.standing, true)
			equal(t, kind+": size", e.Body.Size, was)
			equal(t, kind+": eyes", b.Eyes(e), eyes)
		}
		e = b.load(t, "item", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Item", b.env.Items.Encode(b.stack("stone", 1)))
		was := e.Body.Size
		b.Pose(e, b.known.sleeping, true)
		b.pass(2)
		equal(t, "pose of an item", e.Body.Pose, b.known.sleeping)
		equal(t, "size of an item", e.Body.Size, was)
	})
}

// TestPosesEndWithTheWorld: whoever comes into another level has the pose that its file says.
func TestPosesEndWithTheWorld(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		to := Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}
		for kind, want := range map[string]string{"cow": "standing", "armor_stand": "standing", "camel": "sitting", "mannequin": "sleeping"} {
			e := b.load(t, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "LastPoseTick", int64(-1))
			b.Pose(e, b.known.sleeping, true)
			e = b.Move(e, to)
			equal(t, kind+": pose", e.Body.Pose, b.Types.Pose(want))
			equal(t, kind+": pose as others see it", e.Meta[b.known.pose], any(e.Body.Pose))
			equal(t, kind+": fixed", e.Posed, false)
			size, eyes := b.built(e, e.Body.Pose, false)
			equal(t, kind+": size", e.Body.Size, size)
			equal(t, kind+": eyes", b.Eyes(e), eyes)
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.Pose(p.Entity, b.known.sleeping, true)
		b.Move(p.Entity, to)
		equal(t, "pose of a player", p.Body.Pose, b.known.sleeping)
		equal(t, "fixed for a player", p.Posed, true)
	})
}

func TestPosesOfMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, _ := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		rewrite := func(pose string) {
			t.Helper()
			if err := b.Rewrite(e, b.Save(e).Put(savedPose, pose)); err != nil {
				t.Fatal(err)
			}
		}
		saved := func() string {
			name, _ := b.Save(e).String(savedPose)
			return name
		}
		b.Pose(e, b.known.swimming, false)
		equal(t, "saved", saved(), "swimming")
		rewrite("crouching")
		equal(t, "rewritten", e.Body.Pose, b.known.crouching)
		equal(t, "height", e.Body.Size.Height, 1.5)
		b.Pose(e, b.known.sleeping, true)
		rewrite("crouching")
		equal(t, "fixed and rewritten", e.Body.Pose, b.known.sleeping)
		equal(t, "as others see it", e.Meta[b.known.pose], any(b.known.sleeping))
		equal(t, "height", e.Body.Size.Height, 0.2)
		equal(t, "saved", saved(), "sleeping")
	})
}

// sleepers notes whether beings sleep while somebody hears of their poses.
type sleepers struct {
	Quiet
	b    *lab
	list []bool
}

func (x *sleepers) Posed(e *entity.Entity, _ uint8) { x.list = append(x.list, x.b.Sleeps(e)) }

// TestSleepBeginsAfterItsPose: whoever hears of a pose finds the being as it was before.
func TestSleepBeginsAfterItsPose(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
		heard := &sleepers{b: b}
		b.env.Listener = heard
		bed := x.slumber.bed
		b.Pose(e, b.known.crouching, false)
		equal(t, "sleeps in another pose", b.Sleeps(e), true)
		equal(t, "wakes up", b.GetUp(e), true)
		equal(t, "lies down", b.LieDown(e, bed), true)
		p, _ := b.join("Anna", 6.5, 65, 6.5)
		b.PutToBed(p, Bed{Head: bed, Foot: beside(bed, geom.North)})
		b.WakeUp(p)
		equal(t, "lies down again", b.LieDown(e, bed), true)
		b.Die(e)
		equal(t, "sleeps after its death", b.Sleeps(e), false)
		equal(t, "halves of the bed in use", b.bedUsed(), 0)
		if want := []bool{true, true, false, false, true, false, true, false}; !slices.Equal(heard.list, want) {
			t.Errorf("asleep %v, want %v", heard.list, want)
		}
	})
}

// TestSeatsOfPoses: who lies is as high as the seat, and who sits or stands sinks into it.
func TestSeatsOfPoses(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 63, -4, 4, 63, 4, "stone")
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		k := &b.known
		for _, c := range []struct {
			what string
			e    *entity.Entity
			sits float64
			flat []uint8
		}{
			{"player", p.Entity, 0.6, []uint8{k.swimming, k.sleeping, k.dying, k.gliding, k.spinning}},
			{"zombie", b.load(t, "zombie", geom.Vec3{X: 0.5, Y: 64, Z: 2.5}), 0.7, []uint8{k.sleeping}},
			{"cow", b.load(t, "cow", geom.Vec3{X: 0.5, Y: 64, Z: 2.5}), 0, []uint8{k.sleeping}},
		} {
			boat := b.launch("oak_boat", 0.5, 64, 0.5)
			equal(t, c.what+" gets in", b.Mount(c.e, boat), true)
			for _, pose := range []uint8{k.standing, k.crouching, k.swimming, k.sleeping, k.dying, k.gliding, k.spinning} {
				health := LivingOf(c.e).Health
				b.Pose(c.e, pose, true)
				b.pass(2)
				equal(t, c.what+": health in the seat", LivingOf(c.e).Health, health)
				want := 0.1875 - c.sits
				if slices.Contains(c.flat, pose) {
					want = 0.1875
				}
				if got := c.e.Body.Pos.Y - boat.Body.Pos.Y; math.Abs(got-want) > 1e-4 {
					t.Errorf("%s in pose %d is %v above the boat, want %v", c.what, pose, got, want)
				}
			}
			b.exit(boat, entity.Discarded)
			b.pass(1)
		}
	})
}

// TestPosedMobsBeginNothing: frogs croak and breezes attack only while they stand.
func TestPosedMobsBeginNothing(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		for _, fixed := range []bool{true, false} {
			frog, m := b.put("frog", 0.5, 64, 0.5)
			m.Nature.(*Frog).rests = math.MaxInt32
			o, _ := b.join("Anna", 15.5, 64, 15.5)
			o.Mode = Creative
			golem, k := b.put("iron_golem", 9.5, 64, 9.5)
			k.Still = true
			breeze, m := b.put("breeze", 9.5, 64, 16.5)
			b.aimAt(m, golem)
			b.Pose(frog, b.known.sleeping, fixed)
			b.Pose(breeze, b.known.sleeping, fixed)
			b.quiet()
			for range 300 {
				k.Health = 100
				b.pass(1)
				if frog.Body.Pose != b.known.sleeping || breeze.Body.Pose != b.known.sleeping || b.heard("minecraft:entity.breeze.shoot") > 0 {
					t.Fatalf("fixed %v: poses %d and %d", fixed, frog.Body.Pose, breeze.Body.Pose)
				}
			}
			b.Pose(breeze, b.known.standing, true)
			b.quiet()
			b.until("it shoots", 300, func() bool { k.Health = 100; return b.heard("minecraft:entity.breeze.shoot") > 0 })
			equal(t, "pose of who shoots", breeze.Body.Pose, b.known.standing)
			for _, e := range []*entity.Entity{frog, golem, breeze, o.Entity} {
				b.exit(e, entity.Discarded)
			}
		}
	})
}
