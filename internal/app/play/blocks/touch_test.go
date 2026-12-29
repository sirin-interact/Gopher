package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestStirsKnowsWhatInsideDoes(t *testing.T) {
	s := newScene(t)
	cow := s.crowd.add("cow", geom.Vec3{X: 5.5, Y: 1, Z: 5.5})
	for block, want := range map[string]bool{"air": false, "stone": false, "stone_pressure_plate": true, "tripwire": true} {
		s.put(p3(5, 1, 5), block)
		if got := s.b.Stirs(s.l.Level, cow.Body.Box()); got != want {
			t.Errorf("%s: %v", block, got)
		}
	}
	s.put(p3(5, 1, 5), "air")
	s.put(p3(6, 1, 5), "stone_pressure_plate")
	if s.b.Stirs(s.l.Level, cow.Body.Box()) {
		t.Error("a cow stirs a plate next to it")
	}
	cow.Body.Pos.X += 0.3
	if !s.b.Stirs(s.l.Level, cow.Body.Box()) {
		t.Error("a cow does not stir a plate that it reaches")
	}
}
