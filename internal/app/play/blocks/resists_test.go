package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestExplosionsOfTheirOwnForce(t *testing.T) {
	s := newScene(t)
	bedrock := s.state("bedrock")
	weak := func(at state, usual float32) float32 {
		if at == bedrock {
			return usual
		}
		return min(usual, 0.8)
	}
	for _, own := range []bool{false, true} {
		s.fill(p3(-3, 0, -3), p3(3, 6, 3), "obsidian")
		s.fill(p3(-3, 0, -3), p3(3, 2, 3), "bedrock")
		s.fill(p3(0, 3, 0), p3(0, 3, 0), "air")
		s.fill(p3(1, 3, 0), p3(1, 3, 0), "water")
		x := Explosion{At: geom.Vec3{X: 0.5, Y: 3.5, Z: 0.5}, Power: 1}
		if own {
			x.Resists = weak
		}
		s.b.Explode(s.l.Level, x)
		for _, p := range []pos{p3(-1, 3, 0), p3(0, 3, 1), p3(0, 3, -1), p3(0, 4, 0)} {
			if gone := s.l.get(p) == block.Air; gone != own {
				t.Errorf("own force %t: obsidian at %v is gone %t", own, p, gone)
			}
		}
		if gone := s.name(p3(1, 3, 0)) == "air"; gone != own {
			t.Errorf("own force %t: water is gone %t", own, gone)
		}
		s.expect(p3(0, 2, 0), "bedrock")
	}
}
