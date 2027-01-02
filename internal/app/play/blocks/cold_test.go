package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/weather"
)

// TestWhereItIsCold: a field of stone and water side by side in a storm. Package weather knows from Paper where it is cold enough there.
func TestWhereItIsCold(t *testing.T) {
	const top, edge = 2, 48 // above the field, and half of its length
	for name, x := range map[string]struct {
		climate    weather.Climate
		sea        int32
		cold, warm bool // whether there are such places
	}{
		"a frozen sea has warmer spots":     {weather.Climate{Wet: true, Frozen: true}, usualSea, true, true},
		"a hill where the snow begins":      {weather.Climate{Wet: true, Warmth: 0.25}, top - 17 - 80, true, true},
		"the same height above a usual sea": {weather.Climate{Wet: true, Warmth: 0.25}, usualSea, false, true},
		"a desert at night":                 {weather.Climate{Warmth: 0}, usualSea, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t, func(e *Env) { e.Sea = func(*tick.Level) int32 { return x.sea } }).floor()
			for i := range s.b.known.biomes {
				s.b.known.biomes[i] = x.climate
			}
			s.fill(p3(-edge, 1, -edge), p3(edge-1, 1, edge-1), "stone")
			wet := func(at pos) bool { return (at.X+at.Z)&1 == 0 }
			each := func(visit func(at pos)) {
				for x := int32(-edge + 1); x < edge-1; x++ {
					for z := int32(-edge + 1); z < edge-1; z++ {
						visit(p3(x, 1, z))
					}
				}
			}
			each(func(at pos) {
				if wet(at) {
					s.raw(at, "water")
				}
			})
			s.random, s.sky.rain = true, true
			s.rules["minecraft:random_tick_speed"] = 480
			s.run(400)
			var cold, warm int
			each(func(at pos) {
				above := p3(at.X, top, at.Z)
				snows := x.climate.Snows(above.X, above.Y, above.Z, x.sea)
				if snows {
					cold++
				} else {
					warm++
				}
				if got := s.l.rainsOn(above); got != x.climate.Rains(above.X, above.Y, above.Z, x.sea) {
					t.Errorf("rain at %v: %v", above, got)
				}
				switch what, on := s.name(at), s.name(above); {
				case wet(at) && (what == "ice") != snows:
					t.Errorf("%s at %v, and it is cold: %v", what, at, snows)
				case !wet(at) && (on == "snow") != snows:
					t.Errorf("%s at %v, and it is cold: %v", on, above, snows)
				}
			})
			if cold > 0 != x.cold || warm > 0 != x.warm {
				t.Errorf("%d cold places and %d warm ones", cold, warm)
			}
		})
	}
}
