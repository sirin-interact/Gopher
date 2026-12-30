package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// kindsIn counts the blocks of each kind in a box.
func (r *rig) kindsIn(a, b geom.BlockPos) map[string]int {
	r.Helper()
	n := map[string]int{}
	r.do(func() {
		for x := a.X; x <= b.X; x++ {
			for y := a.Y; y <= b.Y; y++ {
				for z := a.Z; z <= b.Z; z++ {
					s, _ := r.main().level.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z})
					n[strings.TrimPrefix(string(r.data.BlockOf(s).Key), "minecraft:")]++
				}
			}
		}
	})
	return n
}

func TestBoneMealOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		pos := func(dx, dy, dz int32) geom.BlockPos {
			return geom.BlockPos{X: at.X + dx, Y: at.Y + dy, Z: at.Z + dz}
		}
		around := func() map[string]int { return r.kindsIn(pos(-7, -2, -5), pos(7, 4, 9)) }
		r.must("gamemode creative Alice")
		r.must("gamerule minecraft:random_tick_speed 0")
		feed := func(times int) {
			t.Helper()
			r.must("item replace entity Alice weapon.mainhand with minecraft:bone_meal")
			for range times {
				a.push(in.UseOn{Pos: pos(0, -1, 2), Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
			}
			a.settle()
		}
		clean := func(ground string) {
			t.Helper()
			r.must("fill " + place(-7, 0, -5) + " " + place(7, 6, 9) + " minecraft:air")
			r.must("fill " + place(-7, -1, -5) + " " + place(7, -1, 9) + " minecraft:" + ground)
		}

		for _, moss := range []string{"moss", "pale_moss"} {
			clean("dirt")
			r.must("setblock " + place(0, -1, 2) + " minecraft:" + moss + "_block")
			feed(1)
			if n := around(); n[moss+"_block"] < 6 || n["short_grass"]+n["tall_grass"]+n[moss+"_carpet"]+n["azalea"]+n["flowering_azalea"] == 0 {
				t.Errorf("bone meal makes %v of %s", n, moss)
			}
		}
		clean("netherrack")
		r.must("setblock " + place(0, -1, 2) + " minecraft:crimson_nylium")
		feed(30)
		if n := around(); n["crimson_roots"]+n["crimson_fungus"]+n["warped_fungus"] != 1 {
			t.Errorf("on one block of crimson nylium grow %v", n)
		}
		clean("warped_nylium")
		feed(8)
		if n := around(); n["warped_roots"] == 0 || n["nether_sprouts"] == 0 {
			t.Errorf("on warped nylium grow %v", n)
		}
		clean("grass_block")
		feed(1)
		if n := around(); n["short_grass"] < 5 {
			t.Errorf("on grass grow %v", n)
		}
		flowers := 0
		for range 12 {
			clean("grass_block")
			feed(1)
			n := around()
			flowers += n["azure_bluet"] + n["oxeye_daisy"] + n["cornflower"] + n["red_tulip"] + n["orange_tulip"] + n["white_tulip"] + n["pink_tulip"]
		}
		if flowers == 0 {
			t.Error("only dandelions grow on the plains")
		}
		clean("dirt")
		r.must("fill " + place(-7, 0, -5) + " " + place(7, 2, 9) + " minecraft:water")
		r.must("fill " + place(-7, 0, -5) + " " + place(7, 2, -5) + " minecraft:glass")
		feed(1)
		if n := around(); n["seagrass"] < 5 {
			t.Errorf("under water grow %v", n)
		}

		clean("stone")
		r.must("fill " + place(0, 0, 3) + " " + place(0, 2, 3) + " minecraft:stone")
		r.must("item replace entity Alice weapon.mainhand with minecraft:pale_moss_carpet")
		a.push(in.UseOn{Pos: pos(0, -1, 2), Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		a.settle()
		if said := r.run("execute if block " + place(0, 0, 2) + " minecraft:pale_moss_carpet[bottom=true,south=none]"); strings.Contains(said, "passed") {
			t.Error("a carpet of pale moss does not climb")
		}
		r.must("setblock " + place(0, 1, 2) + " minecraft:air")
		r.must("item replace entity Alice weapon.mainhand with minecraft:bone_meal")
		a.push(in.UseOn{Pos: pos(0, 0, 2), Face: geom.Up, Cursor: [3]float32{0.5, 0, 0.5}})
		a.settle()
		if said := r.run("execute if block " + place(0, 1, 2) + " minecraft:pale_moss_carpet[bottom=false,south=low]"); !strings.Contains(said, "passed") {
			t.Error("bone meal does not let the carpet climb higher")
		}
		if said := r.run("execute if block " + place(0, 0, 2) + " minecraft:pale_moss_carpet[south=tall]"); !strings.Contains(said, "passed") {
			t.Error("the lower part does not reach the upper one")
		}
	})
}
