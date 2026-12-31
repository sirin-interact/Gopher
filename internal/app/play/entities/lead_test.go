package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestLeadsAcrossChunks ties a cow to a fence in the next chunk, which goes and comes at other times than that of the cow.
func TestLeadsAcrossChunks(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.place(-32, 60, -32, 31, 63, 31, "stone")
	b.place(17, 64, 2, 17, 64, 2, "oak_fence")
	fence, land := geom.ChunkPos{X: 1}, b.level.Blocks.(*world.World)
	cow, m := b.put("cow", 14.5, 64, 2.5)
	m.Attributes.SetBase(b.known.speed, 0) // or it strolls so far away that its lead breaks
	equal(t, "tied", b.Lead(cow, b.knotAt(b.rooms[0], geom.BlockPos{X: 17, Y: 64, Z: 2})), true)
	b.pass(5)
	for range 2 {
		b.UnloadChunk(b.level, fence)
		land.Remove(fence)
		b.pass(leadWaits + 20)
		equal(t, "leads on the ground", len(b.of("item")), 0)
		if err := land.Add(b.level.Dim.NewColumn(fence)); err != nil {
			t.Fatal(err)
		}
		b.place(16, 63, 0, 31, 63, 15, "stone")
		b.place(17, 64, 2, 17, 64, 2, "oak_fence")
		b.pass(5)
		if holder := b.HolderOf(cow); holder == nil || b.Types.Info(holder.Type).Class != "LeashFenceKnotEntity" {
			t.Fatalf("the cow hangs on %v", holder)
		}
	}
	b.place(17, 64, 2, 17, 64, 2, "air")
	b.pass(leadWaits + looksEvery + 20)
	equal(t, "leads without a fence", len(b.of("item")), 1)
}

// tiedTo puts a being on a lead whose knot is so many blocks away.
func (b *lab) tiedTo(name string, x, up int32) (*entity.Entity, *Mob) {
	e, m := b.put(name, 0.5, 64, 0.5)
	b.place(x, 64+up, 0, x, 64+up, 0, "oak_fence")
	b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{X: x, Y: 64 + up}))
	return e, m
}

// TestHowHardLeadsPull has the places and the yaw of the official server, on which everything was tied and could not walk by itself.
func TestHowHardLeadsPull(t *testing.T) {
	for _, x := range []struct {
		name  string
		x, up int32
		want  [][4]float64 // x, y and z from where it began, and yaw
	}{
		{"wolf", 9, 0, [][4]float64{{0.721154, 0.004006, -0.024038, -9.0144}, {1.842053, 0, -0.061262, -23.8799}, {2.999871, 0, -0.098980, -40.3033}}},
		{"wolf", 11, 0, [][4]float64{{1.200773, 0.005458, -0.032748, -15.0097}, {3.067241, 0, -0.082906, -39.5383}, {4.997664, 0, -0.131558, -65.9602}}},
		{"cow", 8, 0, [][4]float64{{0.482336, 0, -0.027131, -9.0438}, {1.222574, 0, -0.068694, -23.8048}, {1.967116, 0, -0.109898, -39.7822}}},
		{"wolf", 6, 6, [][4]float64{{0.439198, 0.113459, -0.021960, -5.4900}, {1.154616, 0.241583, -0.057735, -14.9831}, {1.979039, 0.360104, -0.098634, -26.6189}}},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		e, m := b.tiedTo(x.name, x.x, x.up)
		quiet := *m.kind
		quiet.goals, quiet.hunts = nil, nil
		m.kind = &quiet
		m.Attributes.SetBase(b.known.speed, 0)
		for i, w := range x.want {
			b.pass(1)
			at := e.Body.Pos
			for j, v := range []float64{at.X - 0.5, at.Y - 64, at.Z - 0.5, float64(e.Body.Rot.Yaw)} {
				if math.Abs(v-w[j]) > 0.0005 {
					t.Errorf("a %s tied %v blocks away, %v up, tick %d: %.6f %s, want %.6f", x.name, x.x, x.up, i+1, v, []string{"x", "y", "z", "yaw"}[j], w[j])
				}
			}
		}
	}
}

// TestWhereBeingsOnLeadsGo has what the official server does: those that are tied up stand still, those 5 blocks away come closer, even when
// they have been told to sit, and only fear lets them run.
func TestWhereBeingsOnLeadsGo(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		for _, name := range []string{"cow", "wolf"} {
			e, m := b.tiedTo(name, 1, 0)
			moved := 0
			for range 2000 {
				was := e.Body.Pos
				if b.pass(1); e.Body.Pos != was {
					moved++
				}
			}
			if moved > 60 { // 20 there, 300 without a lead
				t.Errorf("a %s that is tied up moves in %d of 2000 ticks", name, moved)
			}
			b.Hurt(e, b.Damage("minecraft:lava"), 0.1)
			b.until("the "+name+" flees", 60, func() bool { return m.mind.pace > 1 && t2far(e) > 1.5 })
			b.exit(e, entity.Discarded)
		}
		e, m := b.tiedTo("wolf", 5, 0)
		x := petOf(m)
		x.Owner, x.Sits = entity.UUID{1}, true
		b.pass(60)
		if far := 5.5 - e.Body.Pos.X; far < 3 || far > 3.5 {
			t.Errorf("a wolf that sits is %.2f blocks away from the knot", far)
		}
	})
}

// TestTiedFliersFlyAbout has what 48 of each did on the official server. Allays were on the move for half of the time and got nearly 6 blocks away,
// happy ghasts nearly always and nearly 9 blocks.
func TestTiedFliersFlyAbout(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		for i, name := range []string{"allay", "happy_ghast"} {
			e, _ := b.tiedTo(name, 1, 1)
			moved, most := 0, 0.0
			for range 3000 {
				was := e.Body.Pos
				if b.pass(1); between(was, e.Body.Pos) > 0.001*0.001 {
					moved++
				}
				most = max(most, between(e.Body.Pos, geom.Vec3{X: 1.5, Y: 65, Z: 0.5}))
			}
			if far, want := math.Sqrt(most), float64(6+3*i); moved < 1000 || far < want-2 || far > want {
				t.Errorf("a tied %s moves in %d of 3000 ticks and gets %.2f blocks away, want about %v", name, moved, far, want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFearIsStrongerThanLeads has kinds whose fear has a name of its own in the plugin API.
func TestFearIsStrongerThanLeads(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		for _, name := range []string{"cow", "horse", "llama", "parrot"} {
			e, m := b.tiedTo(name, 1, 0)
			b.pass(20)
			b.hurts(e, p.Entity, 1)
			far := 0.0
			for range 60 {
				b.pass(1)
				far = max(far, t2far(e))
			}
			if far < 1.5 || m.Dead() {
				t.Errorf("a %s that has been hurt gets %.2f blocks away", name, far)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestLeadsLeadThroughWater ties those that swim to a knot 6 blocks away, once with glass in between.
func TestLeadsLeadThroughWater(t *testing.T) {
	for _, name := range []string{"dolphin", "nautilus", "axolotl"} {
		for _, wall := range []string{"water", "glass"} {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.blocks.Fill(-12, 58, -12, 12, 63, 12, "water")
			b.join("Anna", 0.5, 66, 9.5)
			b.place(3, 58, -12, 3, 63, 12, wall)
			e, m := b.put(name, 0.5, 60, 0.5)
			quiet := *m.kind
			quiet.goals, quiet.hunts = nil, nil
			m.kind = &quiet
			b.place(6, 60, 0, 6, 60, 0, "oak_fence")
			b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{X: 6, Y: 60}))
			b.pass(100)
			asks := 0
			for range 100 {
				was := m.mind.toll
				m.mind.toll = -1
				if b.pass(1); m.mind.toll != -1 {
					asks++
				} else {
					m.mind.toll = was
				}
			}
			far := math.Sqrt(between(e.Body.Pos, geom.Vec3{X: 6.5, Y: 60.5, Z: 0.5}))
			if wall == "water" && far > 3.5 || asks > 25 {
				t.Errorf("a %s behind %s stays %.2f blocks away, and looks for a way in %d of 100 ticks", name, wall, far, asks)
			}
		}
	}
}

func t2far(e *entity.Entity) float64 { return math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) }

// TestHowFarTiedWolvesFight lets a wolf hunt a sheep that is more or less than 5 blocks away from the knot.
func TestHowFarTiedWolvesFight(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		for far, want := range map[float64]bool{4.5: true, 5: false} {
			e, m := b.tiedTo("wolf", 1, 0)
			prey, o := b.put("sheep", 1.5-far, 64, 0.5)
			o.Still, o.Health = true, 1000
			o.Attributes.SetBase(b.known.maxHealth, 1000)
			b.until("it hunts the sheep", 400, func() bool { return m.mind.target == prey.ID })
			fights, longest := 0, 0
			for range 100 {
				b.pass(1)
				fights++
				if !slices.ContainsFunc(b.Wishes(e), func(w Wish) bool { return w.Running && w.Name == "melee_attack" }) {
					fights = 0
				}
				longest = max(longest, fights)
			}
			if want && longest < 40 || !want && longest > 2 {
				t.Errorf("a wolf fights for %d ticks with a sheep %v blocks away from the knot", longest, far)
			}
			b.exit(e, entity.Discarded)
			b.exit(prey, entity.Discarded)
		}
	})
}
