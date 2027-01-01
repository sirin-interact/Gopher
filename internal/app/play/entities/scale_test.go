package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The numbers are those of the official 1.21.11 and 26.4.1, which agree for 30 kinds of beings and scales from 0.0625 to 16.
func TestScaleChangesSizes(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			for i, x := range []struct {
				what              string
				set               func(*entity.Entity, *Mob)
				scale             float64
				width, high, eyes float32
			}{
				{"cow", nil, 3.3, 2.97, 4.62, 4.29}, {"cow", nil, 0.5, 0.45, 0.7, 0.65}, {"zombie", nil, 3.3, 1.98, 6.435, 5.742}, {"zombie", nil, 0.0625, 0.0375, 0.121875, 0.10875},
				{"cow", nil, 99, 14.4, 22.4, 20.8}, {"shulker", nil, 2, 2, 2, 1}, {"shulker", nil, 5, 3, 3, 1.5}, {"ender_dragon", nil, 0.5, 16, 8, 6.8},
				{"slime", func(e *entity.Entity, m *Mob) { m.Nature.(*Slime).Size = 2; b.resize(e, m) }, 1.5, 1.56, 1.56, 0.975},
			} {
				e, m := b.put(x.what, float64(i*6)-20.5, 64, 0.5)
				m.Still = true
				if x.set != nil {
					x.set(e, m)
				}
				m.SetBase(b.known.scale, x.scale)
				b.pass(2)
				box := e.Body.Box()
				if got := [3]float64{box.Max.X - box.Min.X, box.Max.Y - box.Min.Y, float64(b.Eyes(e))}; !nearly(got[0], float64(x.width)) || !nearly(got[1], float64(x.high)) || !nearly(got[2], float64(x.eyes)) {
					t.Errorf("%s with the scale %v is %v wide and high with its eyes, want %v %v %v", x.what, x.scale, got, x.width, x.high, x.eyes)
				}
				m.SetBase(b.known.scale, 1)
				b.pass(2)
				usual, _ := b.Types.Size(e.Type, e.Body.Pose, false)
				if s, ok := m.Nature.(*Slime); ok {
					usual = entity.Size{Width: usual.Width * float32(s.Size), Height: usual.Height * float32(s.Size)}
				}
				equal(t, x.what+" as before", e.Body.Size, usual)
			}
		})
	}
}

func nearly(a, b float64) bool { return a-b < 1e-3 && b-a < 1e-3 }

// The numbers are those of beings without gravity that the official servers let grow, in the air and on the ground.
func TestBeingsGrowAroundTheirMiddle(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			for i, x := range []struct {
				what     string
				above    float64
				from, to float64
				down     float64
			}{
				{"cow", 6, 0.5, 1.5, 0.7}, {"bat", 6, 1, 3.3, 1.035}, {"camel", 6, 0.5, 1.5, 1.1875}, {"cow", 6, 1.5, 0.5, 0},
				{"enderman", 6, 0.5, 1.5, 0}, {"cow", 6, 1, 3.3, 0}, {"slime", 6, 0.5, 1.5, 0}, {"cow", 0, 0.5, 1.5, 0},
				{"sulfur_cube", 6, 0.5, 1.5, 0}, {"cow", 0.3, 1, 2, 0.3}, {"spider", 6, 1, 2.8, 0.81}, {"spider", 6, 1, 3, 0}, {"bat", 6, 1, 4.4, 1.53}, {"bat", 6, 1, 4.5, 0},
			} {
				if b.Types.ID(key.MC(x.what)) == registry.None {
					continue
				}
				e, m := b.put(x.what, float64(i*5)-36.5, 64+x.above, 0.5)
				m.Still = true
				m.SetBase(b.known.scale, x.from)
				b.pass(2)
				before := e.Body.Pos.Y
				m.SetBase(b.known.scale, x.to)
				b.pass(2)
				if down := before - e.Body.Pos.Y; !nearly(down, x.down) {
					t.Errorf("a %s %v above the ground goes down by %v when it gets from %v to %v, want %v", x.what, x.above, down, x.from, x.to, x.down)
				}
			}
		})
	}
}

// A cow beside a wall gets out of its way, also on the ground.
func TestBeingsGrowAwayFromWalls(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(1, 64, -2, 1, 74, 2, "stone")
	for _, y := range []float64{64, 70} {
		e, m := b.put("cow", 0.5, y, 0.5)
		m.Still = true
		b.pass(2)
		m.SetBase(b.known.scale, 2)
		b.pass(2)
		if p := e.Body.Pos; !nearly(p.X, 0.1) || p.Z != 0.5 || !nearly(p.Y, max(y-0.7, 64)) {
			t.Errorf("a cow that grows at %v stands at %v", y, p)
		}
		b.exit(e, entity.Discarded)
	}
}

// The ways are those of the official 1.21.11 and 26.4.1, for the young that have grown up in the air or 0.25 blocks beside a wall.
func TestYoungGrowAwayFromWalls(t *testing.T) {
	for _, version := range [...]string{"1.21.11", "26.4.1"} {
		b := newPackLab(t, version, &testSky{})
		b.blocks.Fill(1, 64, -2, 1, 74, 2, "stone")
		for _, x := range []struct {
			what      string
			at, y     float64
			way, down float64
		}{{"cow", 0.75, 64, 0.2, 0}, {"cow", 0.75, 70, 0.2, 0.35}, {"cow", 0.5, 64.1, 0, 0.1}, {"sheep", 0.75, 64, 0.2, 0}, {"villager", 0.8, 64, map[string]float64{"1.21.11": 0.1}[version], 0}} {
			e, m := b.put(x.what, x.at, x.y, 0.5)
			m.Still = true
			b.SetGrowth(e, -24000)
			b.pass(2)
			if p := e.Body.Pos; p.X != x.at || p.Y != x.y {
				t.Fatalf("a young %s has moved to %v", x.what, p)
			}
			b.SetGrowth(e, 0)
			if p := e.Body.Pos; !nearly(p.X, x.at-x.way) || !nearly(p.Y, x.y-x.down) || p.Z != 0.5 {
				t.Errorf("%s: a %s that grows up at %v, %v stands at %v", version, x.what, x.at, x.y, p)
			}
			b.exit(e, entity.Discarded)
		}
	}
}

// Measured like the sizes of mobs. Players have them in all poses, and bend down where they do not fit any more.
func TestScaleOfPlayersAndStands(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.pass(3)
			size := func(what string, width, high, eyes float64) {
				t.Helper()
				if s := p.Body.Size; !nearly(float64(s.Width), width) || !nearly(float64(s.Height), high) || !nearly(float64(b.Eyes(p.Entity)), eyes) {
					t.Errorf("%s: %v with eyes at %v, want %v %v %v", what, s, b.Eyes(p.Entity), width, high, eyes)
				}
			}
			p.SetBase(b.known.scale, 0.5)
			b.pass(1)
			size("small", 0.3, 0.9, 0.81)
			p.SetBase(b.known.scale, 2)
			b.pass(1)
			size("large", 1.2, 3.6, 3.24)
			b.blocks.Fill(-2, 67, -2, 3, 67, 3, "stone")
			b.pass(2)
			size("large below a roof", 1.2, 3, 2.54)
			p.SetBase(b.known.scale, 1)
			b.pass(2)
			size("as before", 0.6, 1.8, 1.62)

			stand, x := b.stand(t, geom.Vec3{X: 8.5, Y: 64, Z: 0.5})
			x.SetBase(b.known.scale, 2)
			b.pass(2)
			equal(t, "stand", fmt.Sprintf("%.3f %.3f", stand.Body.Size.Width, stand.Body.Size.Height), "1.000 3.950")
		})
	}
}

// A zombie has its feet 0.7 blocks below the seat, times its own scale.
func TestScaleMovesRiders(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			for i, x := range []struct {
				mount              string
				mountScale, scaled float64
				up                 float64
			}{
				{"pig", 2, 1, 1.0375}, {"pig", 1, 2, -0.53125}, {"pig", 2, 2, 0.3375}, {"pig", 0.5, 1, -0.265625}, {"horse", 2, 1, 2.1875}, {"horse", 0.5, 1, 0.021875},
				{"strider", 2, 1, 2.7}, {"ravager", 2, 1, 3.825}, {"minecart", 1, 2, -1.2125},
			} {
				at := geom.Vec3{X: float64(i*5) - 20.5, Y: 64, Z: 0.5}
				mount := b.load(t, x.mount, at)
				rider, m := b.put("zombie", at.X, at.Y, at.Z)
				m.Dull = true
				if l := LivingOf(mount); l != nil {
					l.SetBase(b.known.scale, x.mountScale)
					mount.Logic.(*Mob).Dull = true
				}
				m.SetBase(b.known.scale, x.scaled)
				equal(t, "it rides", b.Mount(rider, mount), true)
				b.pass(3)
				if up := rider.Body.Pos.Y - mount.Body.Pos.Y; !nearly(up, x.up) {
					t.Errorf("a zombie of %v on a %s of %v is %v higher, want %v", x.scaled, x.mount, x.mountScale, up, x.up)
				}
			}
		})
	}
}
