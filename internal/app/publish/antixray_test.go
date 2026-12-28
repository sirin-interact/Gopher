package publish

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestNothingToHide(t *testing.T) {
	log := &noted{testLog: testLog{TB: t}}
	for _, a := range []AntiXray{
		{Mode: 1, Hidden: []string{"stone"}, MaxHeight: 64},
		{Enabled: true, Mode: 1, MaxHeight: 64},
		{Enabled: true, Mode: 1, Hidden: []string{"air", "no_such_block"}, MaxHeight: 64},
		{Enabled: true, Mode: 1, Hidden: []string{"stone"}, MaxHeight: -16},
	} {
		q := newQuarry(t, simple(), 1, a, func(o *Options) { o.Log = log })
		q.step()
		if q.levels[0].veil != nil {
			t.Errorf("%+v hides something", a)
		}
	}
	if len(log.warnings) != 1 {
		t.Errorf("not one warning about the unknown block: %q", log.warnings)
	}
}

func TestMixture(t *testing.T) {
	d := simple()
	names := d.Reg["minecraft:block"].ByKey
	names["minecraft:diamond_ore"] = names["minecraft:gold_ore"] // the test data has none
	q := newQuarry(t, d, 1, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"chest"}, Replacements: []string{"stone"}, MaxHeight: 16, UpdateRadius: 9}, nil)
	v := q.veilOf(q.level)
	if v == nil || !slices.Equal(v.mixed, []uint16{uint16(q.ore)}) {
		t.Fatalf("%+v does not mix in diamonds alone", v)
	}
	if len(v.reach) != 25 {
		t.Errorf("an opening uncovers %d places", len(v.reach))
	}
}

func TestGround(t *testing.T) {
	for _, c := range []struct{ dim, low, high string }{{"overworld", "obsidian", "stone"}, {"the_nether", "netherrack", "netherrack"}, {"the_end", "end_stone", "end_stone"}} {
		t.Run(c.dim, func(t *testing.T) {
			q := solidQuarry(t, oresOnly, map[geom.BlockPos]string{at(5, -1, 5): "gold_ore", at(9, 0, 5): "gold_ore", at(5, 15, 5): "gold_ore"}, nil)
			blocktest.Register(q.data, "dimension_type", "overworld", "the_nether", "the_end")
			q.level.Dim.Type = q.data.ID("minecraft:dimension_type", key.MC(c.dim))
			names := q.data.Reg["minecraft:block"].ByKey
			names["minecraft:deepslate"] = names["minecraft:obsidian"] // the test data has none
			who := q.join(q.level, 0, 0, 2)
			q.settled()
			for p, want := range map[geom.BlockPos]string{at(5, -1, 5): c.low, at(9, 0, 5): c.high, at(5, 15, 5): c.high} {
				if got := who.chunks[p.Chunk()][p]; got != q.state(want) {
					t.Errorf("%d at %v, not %s", got, p, want)
				}
			}
		})
	}
}

func TestOnlyWholeBlocksCover(t *testing.T) {
	q := newQuarry(t, simple(), 1, oresOnly, nil)
	glass := q.state("glass")
	q.data.States[glass].Flags = ^registry.SolidRender
	if v := q.veilOf(q.level); v.kinds[glass]&covers != 0 || v.kinds[q.stone]&covers == 0 {
		t.Error("the wrong blocks cover")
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
