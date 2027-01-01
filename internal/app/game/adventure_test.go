package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestAdventurersOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		is := func(dx, dy, dz int32, name string) bool {
			t.Helper()
			return strings.Contains(r.run("execute if block "+place(dx, dy, dz)+" minecraft:"+name), "passed")
		}
		click := func(dx, dy, dz int32, side geom.Face) {
			cursor := [3]float32{0.5, 0.5, 0.5}
			if side == geom.Up {
				cursor[1] = 1
			}
			a.push(in.UseOn{Pos: geom.BlockPos{X: at.X + dx, Y: at.Y + dy, Z: at.Z + dz}, Face: side, Cursor: cursor})
			a.settle()
		}
		hold := func(what string) {
			t.Helper()
			r.must("item replace entity Alice weapon.mainhand with minecraft:" + what)
		}
		dig := func(dx, dy, dz int32) {
			a.push(in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: at.X + dx, Y: at.Y + dy, Z: at.Z + dz}, Face: geom.Up})
			a.settle()
		}
		r.must("gamemode adventure Alice")
		r.must("fill " + place(-2, -1, 2) + " " + place(2, -1, 2) + " minecraft:grass_block")
		r.must("fill " + place(-2, 0, 2) + " " + place(2, 0, 2) + " minecraft:short_grass")
		r.must("fill " + place(-2, 0, 3) + " " + place(2, 1, 3) + " minecraft:oak_log")

		hold("diamond_axe")
		dig(0, 0, 2)
		if !is(0, 0, 2, "short_grass") {
			t.Error("a plain axe breaks blocks")
		}
		hold(`diamond_axe[can_break={blocks:"minecraft:sand"}]`)
		dig(0, 0, 2)
		if !is(0, 0, 2, "short_grass") {
			t.Error("an axe breaks what it is not made for")
		}
		hold(`diamond_axe[can_break=[{blocks:"minecraft:sand"},{blocks:["minecraft:short_grass"]}]]`)
		dig(0, 0, 2)
		if !is(0, 0, 2, "air") {
			t.Error("an axe does not break what it is made for")
		}
		hold(`diamond_axe[can_place_on={blocks:"#minecraft:logs",state:{axis:"x"}}]`)
		click(-1, 1, 3, geom.North)
		if !is(-1, 1, 3, "oak_log") {
			t.Error("the wrong state of a block fits")
		}
		hold(`diamond_axe[can_place_on={blocks:"#minecraft:logs",state:{axis:"y"}}]`)
		click(-1, 1, 3, geom.North)
		if !is(-1, 1, 3, "stripped_oak_log") {
			t.Error("an axe strips no log")
		}

		hold("stone")
		click(1, 1, 3, geom.North)
		if !is(1, 1, 2, "air") {
			t.Error("a plain block is placed")
		}
		hold(`stone[can_place_on={blocks:"minecraft:oak_log"}]`)
		click(1, 1, 3, geom.North)
		if !is(1, 1, 2, "stone") {
			t.Error("a block is not placed on what it is made for")
		}
		click(1, 1, 2, geom.North)
		if !is(1, 1, 1, "air") {
			t.Error("a block is placed on what it is not made for")
		}
		for _, thing := range []string{"item_frame", "painting"} {
			hold(thing)
			click(0, 1, 3, geom.North)
			if n := r.beings(thing); n != 0 {
				t.Errorf("a plain %s is placed", thing)
			}
			hold(thing + `[can_place_on={blocks:"minecraft:oak_log"}]`)
			click(0, 1, 3, geom.North)
			if n := r.beings(thing); n != 1 {
				t.Errorf("%d of %s hang there", n, thing)
			}
			r.must("kill @e[type=" + thing + "]")
		}
		r.must("setblock " + place(-2, 0, 0) + " minecraft:grass_block")
		hold("armor_stand")
		if click(-2, 0, 0, geom.Up); r.beings("armor_stand") != 0 {
			t.Error("a plain armor stand is placed")
		}
		hold(`armor_stand[can_place_on={blocks:"minecraft:grass_block"}]`)
		if click(-2, 0, 0, geom.Up); r.beings("armor_stand") != 1 {
			t.Error("no armor stand is placed")
		}
		r.must("kill @e[type=armor_stand]")
		r.must("setblock " + place(-2, 0, 0) + " minecraft:obsidian")
		for thing, being := range map[string]string{"end_crystal": "end_crystal", "red_cushion": "cushion"} {
			if r.data.ID("minecraft:entity_type", key.MC(being)) == registry.None || r.data.ID("minecraft:item", key.MC(thing)) == registry.None {
				continue
			}
			hold(thing)
			if click(-2, 0, 0, geom.Up); r.beings(being) != 0 {
				t.Errorf("a plain %s is placed", thing)
			}
			hold(thing + `[can_place_on={blocks:"minecraft:obsidian"}]`)
			if click(-2, 0, 0, geom.Up); r.beings(being) != 1 {
				t.Errorf("no %s is placed", thing)
			}
			r.must("kill @e[type=" + being + "]")
		}
		r.must("setblock " + place(-2, 0, 0) + " minecraft:grass_block")
		hold("bone_meal")
		if click(-2, 0, 0, geom.Up); a.count("bone_meal") != 1 {
			t.Error("plain bone meal works")
		}
	})
}
