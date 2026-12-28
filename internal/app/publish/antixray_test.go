package publish

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestNothingToHide(t *testing.T) {
	for _, a := range []AntiXray{
		{Mode: 1, Hidden: []string{"stone"}, MaxHeight: 64},
		{Enabled: true, Mode: 1, MaxHeight: 64},
		{Enabled: true, Mode: 1, Hidden: []string{"air", "no_such_block"}, MaxHeight: 64},
		{Enabled: true, Mode: 1, Hidden: []string{"stone"}, MaxHeight: -16},
	} {
		q := newQuarry(t, simple(), 1, a, nil)
		q.step()
		if q.levels[0].veil != nil {
			t.Errorf("%+v hides something", a)
		}
	}
}

func TestHeightLimit(t *testing.T) {
	for _, c := range []struct {
		lowest, sections int32
		limit, top       int
	}{
		{-64, 24, 64, 8}, {-64, 24, 79, 8}, {-64, 24, -1, 3}, {-64, 24, -64, 0}, {-64, 24, 5000, 24}, {0, 16, 128, 8}, {0, 16, 15, 0},
	} {
		q := newQuarry(t, simple(), 1, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore"}, MaxHeight: c.limit}, nil)
		top := 0
		if v := q.veilOf(&tick.Level{Dim: &world.Dimension{MinY: c.lowest, Sections: c.sections}}); v != nil {
			top = v.top
		}
		if top != c.top {
			t.Errorf("%+v: %d", c, top)
		}
	}
}

func TestConceals(t *testing.T) {
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore"}, MaxHeight: 16, UpdateRadius: 2},
		map[geom.BlockPos]string{at(5, 5, 5): "air", at(9, 5, 5): "gold_ore"}, nil)
	for p, want := range map[geom.BlockPos]bool{
		at(5, 5, 5): true, at(6, 5, 5): false, // the hole itself is covered as well
		at(9, 5, 5): true, at(9, 9, 5): true, // an ore and a stone get the same answer
		at(9, 15, 5): true, at(9, 16, 5): false, at(9, -16, 5): false, at(900, 5, 5): true,
	} {
		if got := q.Conceals(q.level, p); got != want {
			t.Errorf("%v: %v", p, got)
		}
	}
}
