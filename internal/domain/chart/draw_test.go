package chart_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/chart/charttest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

const (
	low    = 0 // shades
	normal = 1
	high   = 2
)

func newWorld(t testing.TB, d *registry.Data, kind registry.ID, radius int32) *world.World {
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	return charttest.World(t, d, slots, "minecraft:overworld", kind, radius)
}

// drawn walks around on a map until all of it is drawn.
func drawn(p *chart.Painter, w *world.World, roofed bool, scale uint8) *chart.Map {
	m := chart.New(1, "minecraft:overworld", 0, 0, scale)
	var h chart.Hand
	for range 40 {
		p.Draw(m, w, roofed, geom.Vec3{X: float64(m.X), Z: float64(m.Z)}, &h)
	}
	return m
}

func TestDrawnLand(t *testing.T) {
	d := charttest.New()
	w := newWorld(t, d, 0, 5)
	charttest.Fill(w, -80, 0, -80, 79, 0, 79, charttest.Grass)
	charttest.Fill(w, 0, 0, 0, 9, 5, 9, charttest.Stone)     // a hill
	charttest.Fill(w, 0, 6, 0, 3, 9, 3, charttest.Glass)     // on which nobody sees the glass
	charttest.Fill(w, 20, -3, 0, 29, 0, 9, charttest.Water)  // 4 blocks deep
	charttest.Fill(w, 20, 0, 0, 20, 0, 9, charttest.Coral)   // under water, so one sees that
	charttest.Fill(w, 30, -20, 0, 39, 0, 9, charttest.Water) // 21 blocks deep
	w.Set(geom.BlockPos{X: -20, Z: -20}, charttest.Air)      // a hole down to nothing
	p := chart.NewPainter(d)
	m := drawn(p, w, false, 0)
	at := func(x, z int) byte { return m.Pixels[(z+64)*chart.Side+x+64] }
	for _, c := range []struct {
		what       string
		x, z       int
		color, dye byte
	}{
		{"grass", -30, 10, charttest.GrassColor, normal}, {"more grass", -30, 11, charttest.GrassColor, normal},
		{"the edge of the hill", 5, 0, charttest.StoneColor, high}, {"the top of the hill", 5, 5, charttest.StoneColor, normal},
		{"behind the hill", 5, 10, charttest.GrassColor, low}, {"under glass", 1, 1, charttest.StoneColor, normal},
		{"shallow water", 24, 4, charttest.WaterColor, normal - 0}, {"coral", 20, 4, charttest.WaterColor, high},
		{"deep water", 34, 4, charttest.WaterColor, low}, {"nothing", -20, -20, charttest.StoneColor, low},
	} {
		if got := at(c.x, c.z); got/chart.Shades != c.color || c.what != "shallow water" && got%chart.Shades != c.dye {
			t.Errorf("%s is %d with the shade %d, want %d with %d", c.what, got/chart.Shades, got%chart.Shades, c.color, c.dye)
		}
	}
	if at(0, -63) == 0 || at(63, 63) == 0 {
		t.Error("the picture has holes")
	}
}

func TestMapsAreDrawnBitByBit(t *testing.T) {
	d := charttest.New()
	w := newWorld(t, d, 0, 5)
	charttest.Fill(w, -80, 0, -80, 79, 0, 79, charttest.Stone)
	p := chart.NewPainter(d)
	m := chart.New(1, "minecraft:overworld", 0, 0, 0)
	m.Fresh.Clear()
	for range 3 {
		m.Pixels = chart.Pixels{}
		for x := range chart.Side { // only the middle is new
			for y := range chart.Side {
				m.Pixels[y*chart.Side+x] = charttest.StoneColor*chart.Shades + normal
			}
		}
	}
	var h chart.Hand
	for range 40 {
		if looks := p.Draw(m, w, false, geom.Vec3{}, &h); looks > chart.Side*(chart.Side+1)/16+16 {
			t.Fatalf("%d blocks in one turn", looks)
		}
	}
	if m.Fresh.Any() || !h.Rests() {
		t.Error("the same picture counts as a change")
	}
	w.Set(geom.BlockPos{X: 3, Y: 0, Z: 3}, charttest.Grass)
	for range 16 {
		p.Draw(m, w, false, geom.Vec3{}, &h)
	}
	if areas := m.Fresh.Areas(nil); len(areas) != 1 || areas[0] != (chart.Area{X: 67, Y: 67, W: 1, H: 1}) || h.Rests() {
		t.Errorf("a new block changes %+v", areas)
	}
	p.Draw(m, w, false, geom.Vec3{X: 10000}, &h) // far away nothing changes, and chunks that are not there stay as they were
	other := chart.New(1, "minecraft:overworld", 1000, 0, 0)
	for range 20 {
		p.Draw(other, w, false, geom.Vec3{X: 1000}, &h)
	}
	if other.Pixels != (chart.Pixels{}) {
		t.Error("chunks that are not loaded are on the map")
	}
}

func TestSmallScaleAndRoof(t *testing.T) {
	d := charttest.New()
	w := newWorld(t, d, 0, 70)
	charttest.Fill(w, -64, 0, -64, 447, 0, 63, charttest.Grass)
	charttest.Fill(w, 0, 1, 0, 3, 1, 3, charttest.Stone)
	charttest.Fill(w, 8, 1, 0, 11, 1, 0, charttest.Stone) // a quarter of a pixel
	p := chart.NewPainter(d)
	m := chart.New(1, "minecraft:overworld", 0, 0, 2)
	var h chart.Hand
	for range 40 {
		p.Draw(m, w, false, geom.Vec3{}, &h)
	}
	at := func(x, z int32) byte { return m.Pixels[((z-m.Z)/4+64)*chart.Side+(x-m.X)/4+64] / chart.Shades }
	if at(0, 0) != charttest.StoneColor || at(8, 0) != charttest.GrassColor {
		t.Errorf("a pixel of 16 blocks is %d, one with 4 of stone is %d", at(0, 0), at(8, 0))
	}
	if m.Pixels[64*chart.Side+127] != 0 {
		t.Error("land that is too far away is on the map")
	}
	kinds := map[byte]int{}
	for _, c := range drawn(p, w, true, 0).Pixels {
		kinds[c/chart.Shades]++
	}
	if kinds[charttest.DirtColor] < 1000 || kinds[charttest.StoneColor] < 1000 || kinds[charttest.GrassColor] > 0 {
		t.Errorf("a dimension with a roof has the colours %v", kinds)
	}
}

func BenchmarkDraw(b *testing.B) {
	d := charttest.New()
	w := newWorld(b, d, 0, 20)
	charttest.Fill(w, -160, 0, -160, 159, 3, 159, charttest.Grass)
	p := chart.NewPainter(d)
	for _, scale := range []uint8{0, 2, 4} {
		b.Run("", func(b *testing.B) {
			m, h := chart.New(1, "minecraft:overworld", 0, 0, scale), chart.Hand{}
			b.ReportAllocs()
			for b.Loop() {
				p.Draw(m, w, false, geom.Vec3{}, &h)
			}
		})
	}
}
