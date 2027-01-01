package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestSeatsOnFoals compares the feet of a rider with those of the foal.
func TestSeatsOnFoals(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		old := b.data.Version.Name == "1.21.11"
		first := 0.0
		for i, c := range []struct {
			name     string
			old, now float64 // blocks above the seat on a horse foal
		}{{"horse", 0, 0}, {"donkey", 0.671875 - 0.8625, 0.765625 - 1.0325}, {"mule", 0.721875 - 0.8625, 0.815625 - 1.0325}, {"zombie_horse", 0.784375 - 0.8625, 0.945 - 1.0325}, {"llama", 0.52875 - 0.8625, 0.81 - 1.0325}} {
			e, _ := b.put(c.name, 0.5, 64, 0.5)
			b.SetGrowth(e, -childhood)
			z, _ := b.put("zombie", 0.5, 64, 0.5)
			b.Mount(z, e)
			high := z.Body.Pos.Y - e.Body.Pos.Y
			if i == 0 {
				first = high
			}
			want := c.now
			if old {
				want = c.old
			}
			near(t, c.name+": seat of its foal", high-first, want)
			b.exit(z, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestSeatsOnCamels looks where two zombies sit on a camel: 0.1 blocks lower than players do.
func TestSeatsOnCamels(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		up, sits, first, second := 0.70625, -0.14875, 0.3, -0.42 // of a calf
		if v := b.data.Version.Name; v == "1.21.11" {
			up, sits, first, second = 0.3, -0.2535, 0.225, -0.315
		} else if v == "26.1.2" {
			up, sits = 0.6, -0.138
		}
		for _, c := range []struct {
			young, sits      bool
			up, first, other float64
		}{{false, false, 1.4, 0.5, -0.7}, {false, true, 0.17, 0.5, -0.7}, {true, false, up, first, second}, {true, true, sits, first, second}} {
			e, m := b.put("camel", 0.5, 64, 0.5)
			if c.young {
				b.SetGrowth(e, -childhood)
			}
			if c.sits {
				m.Nature.(*Camel).Since = -1
			}
			for i, forward := range []float64{c.first, c.other} {
				z, _ := b.put("zombie", 0.5, 64, 0.5)
				b.Mount(z, e)
				at := minus(z.Body.Pos, e.Body.Pos)
				if math.Abs(at.Y+0.1-c.up) > 0.001 || math.Abs(at.Z-forward) > 0.001 {
					t.Errorf("seat %d, calf %v, sits %v: %.4f up and %.4f ahead, want %.4f and %.4f", i, c.young, c.sits, at.Y+0.1, at.Z, c.up, forward)
				}
			}
			for _, r := range slices.Clone(e.Riders) {
				b.exit(b.level.Ents.ByID(r), entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWaysOffByLook turns the rider and not the mount, which looks to the south.
func TestWaysOffByLook(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 20.5)
	for _, c := range []struct {
		mob  string
		yaw  float32
		x, z float64
	}{{"horse", 0, -0.498, 0.5}, {"horse", 180, 1.498, 0.5}, {"horse", 270, 0.5, 1.498}, {"horse", 90, 0.5, -0.498}, {"horse", 30, -0.498, -0.076}, {"camel", 180, 1.65, 0.5}, {"camel", 90, 0.5, -0.65}, {"llama", 180, -0.25, 0.5}} {
		e, _ := b.tamely(c.mob, 0.5, 0.5)
		b.Mount(p.Entity, e)
		p.Body.Rot.Yaw = c.yaw
		b.Dismount(p.Entity)
		if at := p.Body.Pos; math.Abs(at.X-c.x) > 0.02 || math.Abs(at.Z-c.z) > 0.02 {
			t.Errorf("off a %s with a look of %v: %.3f %.3f, want %.3f %.3f", c.mob, c.yaw, at.X, at.Z, c.x, c.z)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestSticksDoNotTempt has a client that says nothing for a while after it has sat down.
func TestSticksDoNotTempt(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("strider", 1.5, 64, 0.5)
		m.Gear[Saddle] = b.one("minecraft:saddle")
		b.hold(p, "warped_fungus_on_a_stick", 1)
		b.Mount(p.Entity, e)
		b.pass(20)
		name, _, _ := m.kind.sound(m, "ambient")
		equal(t, "voice with a rider", name, "minecraft:entity.strider.ambient")
		b.hold(p, "stone", 1)
		b.pass(5)
		b.hold(p, "warped_fungus_on_a_stick", 1)
		b.Dismount(p.Entity)
		b.pass(5)
		call, _ := striderMood(m)
		equal(t, "call without a rider", call, "happy")
	})
}

// TestRiddenMountsPushLess compares how far one beside a villager moves it. The official ones with a rider push half as much.
func TestRiddenMountsPushLess(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 12.5)
		for _, ridden := range []bool{false, true} {
			e, m := b.put("villager", 0.5, 64, 0.5)
			mount, x := b.put("horse", 1.4, 64, 0.5)
			m.SetBase(b.known.speed, 0)
			x.Still = true
			if ridden {
				zombie, z := b.put("zombie", 1.4, 64, 0.5)
				z.Still = true
				b.Mount(zombie, mount)
			}
			b.pass(1)
			from := e.Body.Pos.X
			b.pass(1)
			near(t, fmt.Sprintf("push with a rider: %v", ridden), from-e.Body.Pos.X, math.Sqrt(0.9)*map[bool]float64{false: 0.1, true: 0.05}[ridden])
			for _, kind := range []string{"villager", "zombie", "horse"} {
				for _, o := range b.of(kind) {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

// TestVillagersSitLowInCarts looks at how high somebody sits above the feet of the vehicle.
func TestVillagersSitLowInCarts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			on, who string
			high    float64
		}{
			{"minecart", "villager", 0}, {"minecart", "wandering_trader", 0}, {"minecart", "cow", 0.1875}, {"tnt_minecart", "villager", 0},
			{"oak_boat", "villager", 0.1875}, {"oak_boat", "cow", 0.1875},
		} {
			on, e := b.load(t, c.on, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}), b.load(t, c.who, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.Mount(e, on)
			near(t, c.who+" in "+c.on, e.Body.Pos.Y-on.Body.Pos.Y, c.high)
			b.exit(e, entity.Discarded)
			b.exit(on, entity.Discarded)
		}
	})
}

// TestDataOfRiders: it names the middle of the vehicle, wherever the seat is.
func TestDataOfRiders(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	camel, _ := b.put("camel", 0.5, 64, 0.5)
	z, _ := b.put("zombie", 0.5, 64, 0.5)
	b.Mount(z, camel)
	if z.Body.Pos.Z == camel.Body.Pos.Z {
		t.Fatalf("it sits in the middle, at %v", z.Body.Pos)
	}
	at, _ := vector(b.Describe(z), "Pos")
	equal(t, "told", at, geom.Vec3{X: 0.5, Y: z.Body.Pos.Y, Z: 0.5})
	at, _ = vector(b.Save(z), "Pos")
	equal(t, "saved", at, z.Body.Pos)
}

// TestFallsOfStandsHurtRiders: each rider falls for itself, and a hen does not feel it.
func TestFallsOfStandsHurtRiders(t *testing.T) {
	for deep, want := range map[float64]float32{3: 10, 5: 8, 13: 0} {
		b := newMeadow(t, nil)
		stand := b.load(t, "armor_stand", geom.Vec3{X: 0.5, Y: 64 + deep, Z: 0.5})
		pig, m := b.put("pig", 0.5, 64+deep, 0.5)
		b.Mount(pig, stand)
		hen, n := b.put("chicken", 0.5, 64+deep, 0.5)
		b.Mount(hen, pig)
		m.Still, n.Still = true, true
		b.until("the stand lands", 200, func() bool { return stand.Body.OnGround })
		b.pass(2)
		equal(t, fmt.Sprint("health of the pig from ", deep), m.Health, want)
		equal(t, fmt.Sprint("health of the hen from ", deep), n.Health, 4)
	}
}
