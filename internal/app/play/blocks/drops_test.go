package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dropping is a spike of some blocks below a fluid, and a cauldron below it.
type dropping struct {
	*scene
	pot, tip, source pos
}

func newDropping(t *testing.T, d *registry.Data, fluid string, long, far int32) dropping {
	s := sceneOf(t, d, "minecraft:overworld").floor()
	pot := p3(0, 1, 0)
	tip := block.Far(pot, geom.Up, far)
	x := dropping{scene: s, pot: pot, tip: tip, source: block.Far(tip, geom.Up, long+1)}
	s.raw(pot, "cauldron")
	for i := range long {
		s.raw(block.Far(tip, geom.Up, i), "pointed_dripstone[vertical_direction=down,thickness="+map[bool]string{true: "tip", false: "middle"}[i == 0]+"]")
	}
	s.raw(block.Far(tip, geom.Up, long), "stone")
	s.raw(x.source, fluid)
	return x
}

func (x dropping) drop() { x.l.drip(x.tip, x.source, 0) }

func TestDropsNeedTimeToFall(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, far := range []int32{1, 4, 10} {
			for fluid, full := range map[string]string{"water": "water_cauldron[level=1]", "lava": "lava_cauldron"} {
				x := newDropping(t, d, fluid, 2, far)
				x.drop()
				x.run(int(50 + far - 1))
				x.expect(x.pot, "cauldron")
				x.run(1)
				x.expect(x.pot, full)
			}
		}
		x := newDropping(t, d, "water", 1, 2)
		for _, level := range []string{"1", "2", "3", "3"} {
			x.drop()
			x.run(60)
			x.expect(x.pot, "water_cauldron[level="+level+"]")
		}
	})
}

func TestReachOfDrops(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			long, far int32
			fills     bool
		}{{1, 10, true}, {1, 11, false}, {10, 1, true}, {11, 1, false}} {
			x := newDropping(t, d, "water", c.long, c.far)
			root := block.Far(x.tip, geom.Up, c.long-1)
			for range 200 {
				randomSpike(x.l, root, x.l.get(root))
			}
			if x.run(70); x.name(x.pot) == "water_cauldron" != c.fills {
				t.Errorf("a spike of %d blocks fills a cauldron %d blocks below: %v", c.long, c.far, !c.fills)
			}
		}
	})
}

const wetTip = "pointed_dripstone[vertical_direction=down,thickness=tip,waterlogged=true]"

// TestWhereDripstoneGrows: seen on the official servers, also that blocks with water in them count since 26.1 only.
func TestWhereDripstoneGrows(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for what, c := range map[string]struct {
			source string
			wet    bool
			below  string
			grows  bool
		}{
			"below water":         {"water", false, "air", true},
			"below kelp":          {"kelp", false, "air", d.Version.Protocol >= 775},
			"below a wet slab":    {"oak_slab[waterlogged=true]", false, "air", d.Version.Protocol >= 775},
			"below flowing water": {"water[level=1]", false, "air", false},
			"below falling water": {"water[level=8]", false, "air", false},
			"in water":            {"water", true, "air", false},
			"above water":         {"water", false, "water", false},
		} {
			if d.Version.Name == "test" && c.source == "kelp" {
				continue
			}
			x := newDropping(t, d, c.source, 1, 6)
			x.raw(block.Next(x.tip, geom.Up), "dripstone_block")
			x.raw(block.Next(x.tip, geom.Down), c.below)
			if c.wet {
				x.raw(x.tip, wetTip)
			}
			for range 4000 {
				randomSpike(x.l, x.tip, x.l.get(x.tip))
			}
			if got := x.name(block.Next(x.tip, geom.Down)) == "pointed_dripstone"; got != c.grows {
				t.Errorf("a spike %s grows: %v", what, got)
			}
			if got := x.name(x.pot) == "pointed_dripstone" || x.name(block.Next(x.pot, geom.Up)) == "pointed_dripstone"; got != (c.grows && c.below == "air") {
				t.Errorf("a spike %s lets one grow from the floor: %v", what, got)
			}
		}
	})
}

func TestWhatDripsIntoCauldrons(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for source, full := range map[string]string{"water": "water_cauldron", "oak_slab[waterlogged=true]": "water_cauldron", "lava": "lava_cauldron", "water[level=1]": "cauldron", "water[level=8]": "cauldron", "lava[level=8]": "cauldron"} {
			for _, wet := range []bool{false, true} {
				x, want := newDropping(t, d, source, 1, 4), full
				if wet {
					x.raw(x.tip, wetTip)
					want = "cauldron"
				}
				for range 2000 {
					randomSpike(x.l, x.tip, x.l.get(x.tip))
				}
				if x.run(60); x.name(x.pot) != want {
					t.Errorf("a %s below a spike below %s, in water %v", x.name(x.pot), source, wet)
				}
			}
		}
		if d.ID("minecraft:block", "minecraft:mud") != registry.None && d.ID("minecraft:block", "minecraft:clay") != registry.None {
			x := newDropping(t, d, "mud", 1, 4)
			x.raw(x.tip, wetTip)
			for range 2000 {
				randomSpike(x.l, x.tip, x.l.get(x.tip))
			}
			x.expect(x.source, "clay")
		}
	})
}

func TestMudDriesAboveLongSpikes(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:mud") == registry.None || d.ID("minecraft:block", "minecraft:clay") == registry.None {
			t.Skip("no mud")
		}
		for long, dries := range map[int32]bool{10: true, 11: true, 12: false, 13: false} {
			x := newDropping(t, d, "mud", long, 3)
			root := block.Far(x.tip, geom.Up, long-1)
			for range 200 {
				randomSpike(x.l, root, x.l.get(root))
			}
			if x.name(x.source) == "clay" != dries {
				t.Errorf("mud dries above a spike of %d blocks: %v", long, !dries)
			}
		}
	})
}

func TestWhatDropsFallThrough(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for between, passes := range map[string]bool{
			"oak_sign": true, "powder_snow": true, "oak_door[open=true]": true, "oak_fence_gate[open=true]": true, "oak_trapdoor[open=true]": true, "short_grass": true,
			"oak_trapdoor[open=false]": false, "lily_pad": false, "white_carpet": false, "water": false, "oak_sign[waterlogged=true]": false, "glass_pane": false, "stone": false,
		} {
			x := newDropping(t, d, "water", 1, 3)
			x.raw(block.Next(x.pot, geom.Up), between)
			x.drop()
			if x.run(60); x.name(x.pot) == "water_cauldron" != passes {
				t.Errorf("drops fall through %s: %v", between, !passes)
			}
		}
	})
}

// TestDropsLookAgain changes something while the drop falls.
func TestDropsLookAgain(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, c := range map[string]struct {
			change func(x dropping)
			ends   string
		}{
			"no water":        {func(x dropping) { x.raw(x.source, "air") }, "cauldron"},
			"lava":            {func(x dropping) { x.raw(x.source, "lava") }, "lava_cauldron"},
			"no spike":        {func(x dropping) { x.raw(x.tip, "air") }, "cauldron"},
			"something below": {func(x dropping) { x.raw(block.Next(x.pot, geom.Up), "stone") }, "cauldron"},
			"longer":          {func(x dropping) { x.raw(block.Next(x.tip, geom.Down), "pointed_dripstone[vertical_direction=down]") }, "water_cauldron[level=1]"},
			"full of snow":    {func(x dropping) { x.raw(x.pot, "powder_snow_cauldron[level=2]") }, "powder_snow_cauldron[level=2]"},
			"water in it":     {func(x dropping) { x.raw(x.pot, "water_cauldron[level=1]") }, "water_cauldron[level=1]"},
		} {
			t.Run(name, func(t *testing.T) {
				x := newDropping(t, d, "water", 1, 4)
				x.drop()
				x.run(20)
				c.change(x)
				x.run(60)
				x.expect(x.pot, c.ends)
			})
		}
	})
}

func TestPlayersHearDrops(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			d.LevelEvents = map[string]registry.LevelEvent{"DRIPSTONE_DRIP": {Number: 1}, "SOUND_DRIP_WATER_INTO_CAULDRON": {Number: 2}, "SOUND_DRIP_LAVA_INTO_CAULDRON": {Number: 3}}
		}
		for _, c := range []struct {
			fluid, below string
			heard        []string
		}{
			{"water", "cauldron", []string{"DRIPSTONE_DRIP", "SOUND_DRIP_WATER_INTO_CAULDRON"}},
			{"lava", "cauldron", []string{"DRIPSTONE_DRIP", "SOUND_DRIP_LAVA_INTO_CAULDRON"}},
			{"water", "water_cauldron[level=3]", []string{"DRIPSTONE_DRIP"}},
			{"lava", "water_cauldron[level=1]", nil},
			{"water", "powder_snow_cauldron[level=1]", nil},
			{"water", "stone", nil},
		} {
			x := newDropping(t, d, c.fluid, 1, 3)
			x.raw(x.pot, c.below)
			x.news.happens = nil
			x.drop()
			x.run(60)
			if len(x.news.happens) != len(c.heard) {
				t.Errorf("%s over %s: heard %v, want %v", c.fluid, c.below, x.news.happens, c.heard)
				continue
			}
			for i, name := range c.heard {
				if at := map[bool]pos{true: x.tip, false: x.pot}[i == 0]; x.news.happens[i].Code != d.LevelEvents[name] || x.news.happens[i].Pos != at {
					t.Errorf("%s over %s: heard %v, want %s at %v", c.fluid, c.below, x.news.happens[i], name, at)
				}
			}
		}
	})
}
