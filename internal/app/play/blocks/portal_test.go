package blocks

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestFindPortalAfterChanges(t *testing.T) {
	s := newScene(t)
	w, l := s.l.world, s.l.Level
	left, right := p3(-16, 4, 0), p3(16, 4, 0)
	center := p3(0, 4, 0)
	check := func(distance int32, want pos, present bool) {
		t.Helper()
		if got, ok := s.b.FindPortal(l, center, distance); ok != present || got != want {
			t.Fatalf("within %d of %v got %v %t, want %v %t", distance, center, got, ok, want, present)
		}
	}
	w.Set(right, s.state("nether_portal[axis=z]"))
	w.Set(left, s.state("nether_portal[axis=x]"))
	check(15, pos{}, false)
	check(16, left, true)
	check(math.MaxInt32, left, true)
	c := w.Column(left.Chunk())
	c.Status = world.Partial
	check(16, right, true)
	c.Status = world.Full
	below := p3(-16, 3, 0)
	w.Set(below, s.state("nether_portal"))
	check(16, below, true)
	var list []pos
	s.b.PortalsIn(l, c, func(p pos) { list = append(list, p) })
	if !slices.Equal(list, []pos{below, left}) {
		t.Fatalf("portals in one chunk: %v", list)
	}
	w.Set(left, 0)
	check(16, right, true)
	w.Remove(right.Chunk())
	check(16, below, true)
	if err := w.Add(w.Dim.NewColumn(right.Chunk())); err != nil {
		t.Fatal(err)
	}
	center = p3(16, 1, 1)
	check(0, pos{}, false)
	w.Set(center, s.state("nether_portal"))
	check(0, center, true)
	check(-1, pos{}, false)
	center = p3(math.MaxInt32, math.MaxInt32, math.MaxInt32)
	check(math.MaxInt32, p3(16, 1, 1), true)
}

func BenchmarkFindPortal(b *testing.B) {
	s := newScene(b)
	w := s.l.world
	for i := range int32(4096) {
		if err := w.Add(w.Dim.NewColumn(geom.ChunkPos{X: 100 + i})); err != nil {
			b.Fatal(err)
		}
	}
	w.Set(p3(-1, 1, -1), s.state("nether_portal"))
	b.ReportAllocs()
	for b.Loop() {
		s.b.FindPortal(s.l.Level, pos{}, 16)
	}
}
