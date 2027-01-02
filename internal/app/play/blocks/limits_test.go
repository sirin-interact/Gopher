package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// told returns what a player has read above its hotbar since the last time.
func (b *builder) told() (list []string) {
	for _, m := range b.seen {
		if m, ok := m.(*out.SystemChat); ok && m.ActionBar {
			c := m.Text.Value.(*nbt.Compound)
			name, _ := c.String("translate")
			color, _ := c.String("color")
			if y, ok := c.Get("with"); ok {
				name += fmt.Sprint(" ", y.(*nbt.List).Items[0])
			}
			list = append(list, strings.TrimSpace(name+" "+color))
		}
	}
	b.seen = nil
	return list
}

// Measured in all versions: a lighter is used up at the top of the world until players are told that nothing burns there.
func TestLightersAboveTheWorld(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		p, top, bottom := s.player(), s.l.Dim.MinY+s.l.Dim.Height()-1, s.l.Dim.MinY
		try := func(y int32, side geom.Face, block, item string) (left, worn int32) {
			p.stand(0.5, float64(y), 1.5, 0, 0)
			s.raw(p3(0, y, 0), block)
			p.hold(item, 1)
			s.worn = 0
			p.click(p3(0, y, 0), side)
			return p.hands[0].Count, s.worn
		}
		used := int32(0)
		if d.Version.Protocol < 779 {
			used = 1
		}
		for _, block := range []string{"stone", "netherrack", "oak_planks"} {
			if left, _ := try(top, geom.Up, block, "fire_charge"); left != 1-used {
				t.Errorf("%d fire charges left at the top of %s", left, block)
			}
			if left, worn := try(top, geom.Up, block, "flint_and_steel"); left != 1 || worn != used {
				t.Errorf("%d flint and steel, worn by %d, left at the top of %s", left, worn, block)
			}
			if left, _ := try(bottom, geom.Down, block, "fire_charge"); left != 1 {
				t.Errorf("the fire charge is gone at the bottom of %s", block)
			}
		}
		if left, _ := try(top, geom.North, "stone", "fire_charge"); left != 1 {
			t.Error("the fire charge is gone beside a stone that does not burn")
		}
		p.barred = true
		if left, _ := try(top, geom.Up, "stone", "fire_charge"); left != 1 {
			t.Error("the fire charge is gone where the player may change nothing")
		}
	})
}

// Measured with 91 items and blocks at the upper end of the world and 62 at the lower one.
func TestPlayersAreToldWhereTheWorldEnds(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		p := s.player()
		top, bottom := s.l.Dim.MinY+s.l.Dim.Height()-1, s.l.Dim.MinY
		high, low := fmt.Sprint("build.tooHigh ", top, " red"), fmt.Sprint("build.tooLow ", bottom, " red")
		const builds, burns, neither = "builds", "burns", ""
		for _, c := range []struct{ item, block, what string }{
			{"stone", "stone", builds}, {"oak_door", "stone", builds}, {"wheat_seeds", "stone", builds}, {"string", "stone", builds}, {"stone", "tnt", builds},
			{"water_bucket", "stone", builds}, {"lava_bucket", "stone", builds}, {"powder_snow_bucket", "stone", builds}, {"cod_bucket", "stone", builds},
			{"flint_and_steel", "stone", burns}, {"fire_charge", "stone", burns},
			{"bucket", "stone", neither}, {"bone_meal", "stone", neither}, {"stick", "stone", neither}, {"", "stone", neither}, {"stone", "chest", neither},
		} {
			if c.item != "" && d.ID("minecraft:item", key.MC(c.item)) == registry.None {
				continue
			}
			for _, end := range []struct {
				at    int32
				side  geom.Face
				text  string
				since int32
			}{{top, geom.Up, high, 0}, {bottom, geom.Down, low, 775}} {
				at := p3(0, end.at, 0)
				p.stand(0.5, float64(end.at), 1.5, 0, 0)
				for _, spectates := range []bool{false, true} {
					var want []string
					if c.what == builds && d.Version.Protocol >= end.since || c.what == burns && d.Version.Protocol >= 779 {
						want = []string{end.text}
					}
					if spectates && c.block != "stone" {
						continue
					}
					p.spectator = spectates
					s.raw(at, c.block)
					if p.hands[0].Count = 0; c.item != "" {
						p.hold(c.item, 1)
					}
					p.told()
					if p.click(at, end.side); !slices.Equal(p.told(), want) {
						t.Errorf("%q on %s at %d, a spectator %t: not told %q", c.item, c.block, end.at, spectates, want)
					}
					p.told()
				}
			}
		}
	})
}

// Measured: flint and fire charges do the same to TNT that may not explode as to any block, and say why it stays.
func TestPlayersAreToldWhyTntStays(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			item          string
			off, visits   bool
			told          []string
			above, leaves string
		}{
			{"flint_and_steel", true, false, []string{"block.minecraft.tnt.disabled"}, "fire", "1 flint_and_steel"},
			{"fire_charge", true, false, []string{"block.minecraft.tnt.disabled"}, "fire", "2 fire_charge"},
			{"flint_and_steel", true, true, []string{"block.minecraft.tnt.disabled"}, "air", "1 flint_and_steel"},
			{"apple", true, false, nil, "air", "3 apple"},
			{"fire_charge", false, false, nil, "air", "2 fire_charge"},
		} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			p, at := s.player(), p3(0, 1, 2)
			if s.raw(at, "tnt"); c.off {
				s.rules["minecraft:tnt_explodes"] = 0
			}
			if c.visits {
				p.fits = func(pos) bool { return false }
			}
			if p.hold(c.item, 3); c.item == "flint_and_steel" {
				p.hold(c.item, 1)
			}
			p.click(at, geom.Up)
			if got := p.told(); !slices.Equal(got, c.told) || s.name(block.Next(at, geom.Up)) != c.above || p.holds() != c.leaves || (s.name(at) == "tnt") != c.off {
				t.Errorf("%+v: told %q, %s above %s, holds %s", c, got, s.name(block.Next(at, geom.Up)), s.name(at), p.holds())
			}
			if worn := c.off && c.item == "flint_and_steel" && !c.visits; (s.worn > 0) != worn {
				t.Errorf("%+v: worn by %d", c, s.worn)
			}
		}
	})
}

// A scaffolding grows at its upper end, wherever it is clicked.
func TestScaffoldingEndsWithTheWorld(t *testing.T) {
	s := newScene(t)
	p, top := s.player(), s.l.Dim.MinY+s.l.Dim.Height()-1
	s.fill(p3(0, top-2, 0), p3(0, top, 0), "scaffolding")
	p.stand(0.5, float64(top-2), 1.5, 0, 0)
	p.hold("scaffolding", 2)
	for _, c := range []struct {
		at     int32
		side   geom.Face
		sneaks bool
	}{{top - 1, geom.North, false}, {top, geom.Down, false}, {top, geom.Up, true}} {
		p.sneaking = c.sneaks
		p.click(p3(0, c.at, 0), c.side)
		if got, want := p.told(), []string{fmt.Sprint("build.tooHigh ", top, " red")}; !slices.Equal(got, want) || p.holds() != "2 scaffolding" {
			t.Errorf("%+v: told %q, holds %s", c, got, p.holds())
		}
	}
}

// noFire forbids all fire.
type noFire struct {
	Quiet
	asked []geom.BlockPos
}

func (x *noFire) Igniting(at Place, _ Spark, _ *entity.Entity, _ geom.BlockPos) bool {
	x.asked = append(x.asked, at.Pos)
	return false
}

func TestPluginsForbidNoFireBeyondTheWorld(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := sceneOf(t, d, "minecraft:overworld"), &noFire{}
		p, top := s.player(), s.l.Dim.MinY+s.l.Dim.Height()-1
		s.b.env.Listener = x
		at := p3(0, top, 0)
		p.stand(0.5, float64(top), 1.5, 0, 0)
		p.hold("flint_and_steel", 1)
		var high []string
		if d.Version.Protocol >= 779 {
			high = []string{fmt.Sprint("build.tooHigh ", top, " red")}
		}
		s.raw(at, "stone")
		if p.click(at, geom.Up); len(x.asked) != 0 || !slices.Equal(p.told(), high) {
			t.Errorf("asked about fire at %v", x.asked)
		}
		s.raw(at, "candle[lit=false]")
		if p.click(at, geom.Up); !slices.Equal(x.asked, []geom.BlockPos{at}) || len(p.told()) != 0 {
			t.Errorf("asked about a candle at %v, or told of the end of the world", x.asked)
		}
	})
}
