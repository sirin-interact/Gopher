package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestMudShearsAndDispensersOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		pos := func(dx, dy, dz int32) geom.BlockPos {
			return geom.BlockPos{X: at.X + dx, Y: at.Y + dy, Z: at.Z + dz}
		}
		is := func(p, name string) bool {
			t.Helper()
			return strings.Contains(r.run("execute if block "+p+" minecraft:"+name), "passed")
		}
		hold := func(what string) {
			t.Helper()
			r.must("clear Alice")
			r.must("item replace entity Alice weapon.mainhand with minecraft:" + what)
		}
		click := func(dx, dy, dz int32, side geom.Face) {
			a.push(in.UseOn{Pos: pos(dx, dy, dz), Face: side, Cursor: [3]float32{0.5, 0.5, 0.5}})
			a.settle()
		}

		// Water on soil, and dripstone below it.
		r.must("setblock " + place(0, 0, 2) + " minecraft:dirt")
		hold(`potion[potion_contents="minecraft:water"]`)
		if click(0, 0, 2, geom.North); !is(place(0, 0, 2), "mud") || a.count("glass_bottle") != 1 {
			t.Error("water makes no mud of dirt")
		}
		r.must("setblock " + place(4, 3, 0) + " minecraft:pointed_dripstone[vertical_direction=down]")
		r.must("setblock " + place(4, 4, 0) + " minecraft:dripstone_block")
		r.must("setblock " + place(4, 3, 0) + " minecraft:pointed_dripstone[vertical_direction=down]")
		r.must("setblock " + place(4, 5, 0) + " minecraft:mud")
		r.must("gamerule minecraft:random_tick_speed 4000")
		r.until("clay", func() bool { return is(place(4, 5, 0), "clay") })
		r.must("gamerule minecraft:random_tick_speed 0")

		// Shears.
		r.must("fill " + place(-2, 2, 2) + " " + place(-2, 2, 2) + " minecraft:stone")
		r.must("setblock " + place(-2, 1, 2) + " minecraft:weeping_vines[age=3]")
		hold("shears")
		if click(-2, 1, 2, geom.North); !is(place(-2, 1, 2), "weeping_vines[age=25]") {
			t.Error("shears do not stop a vine")
		}
		r.must("fill " + place(-4, 1, 3) + " " + place(4, 1, 3) + " minecraft:air")
		r.must("setblock " + place(-4, 1, 3) + " minecraft:stone")
		r.must("setblock " + place(3, 1, 3) + " minecraft:stone")
		r.must("fill " + place(-2, 0, 3) + " " + place(1, 0, 3) + " minecraft:stone")
		r.must("setblock " + place(-3, 1, 3) + " minecraft:tripwire_hook[facing=east]")
		r.must("setblock " + place(2, 1, 3) + " minecraft:tripwire_hook[facing=west]")
		for x := int32(-2); x <= 1; x++ {
			r.must("setblock " + place(x, 1, 3) + " minecraft:tripwire")
		}
		r.must("setblock " + place(-3, 1, 3) + " minecraft:air")
		hold("tripwire_hook")
		click(-4, 1, 3, geom.East)
		a.wait(12)
		if !is(place(-3, 1, 3), "tripwire_hook[attached=true]") {
			t.Fatal("the trap is not ready")
		}
		hold("shears")
		a.push(in.Dig{Action: in.StartDig, Pos: pos(0, 1, 3), Face: geom.Up})
		a.settle()
		if !is(place(0, 1, 3), "air") || is(place(-3, 1, 3), "tripwire_hook[powered=true]") {
			t.Error("shears set off a trap")
		}

		// Dispensers.
		dispense := func(what string) {
			t.Helper()
			r.must("setblock " + place(6, 2, 4) + " minecraft:air")
			r.must("setblock " + place(6, 2, 4) + " minecraft:dispenser[facing=west]{Items:[{Slot:0b,id:\"minecraft:" + what + "\",count:1}]}")
			r.must("setblock " + place(6, 3, 4) + " minecraft:redstone_block")
			a.wait(8)
			r.must("setblock " + place(6, 3, 4) + " minecraft:air")
			a.wait(4)
		}
		r.must("setblock " + place(5, 2, 4) + " minecraft:bee_nest[honey_level=5]")
		r.must("kill @e[type=item]")
		dispense("shears")
		if !is(place(5, 2, 4), "bee_nest[honey_level=0]") || r.beings("item") == 0 {
			t.Error("a dispenser does not shear a hive")
		}
		r.must("fill " + place(5, 0, 4) + " " + place(5, 1, 4) + " minecraft:snow_block")
		r.must("setblock " + place(5, 2, 4) + " minecraft:air")
		if dispense("carved_pumpkin"); r.beings("snow_golem") != 1 {
			t.Error("a dispenser builds no golem")
		}
		r.must("setblock " + place(5, 2, 4) + " minecraft:dirt")
		dispense(`potion",components:{"minecraft:potion_contents":{potion:"minecraft:water"}},x:"`)
		if !is(place(5, 2, 4), "mud") {
			t.Error("a dispenser makes no mud")
		}

		// The breath of a dragon.
		r.must("summon minecraft:ender_dragon " + place(0, 60, 0) + " {NoAI:1b,UUID:[I;1,2,3,4]}")
		r.must("summon minecraft:area_effect_cloud " + place(0, 0, 0) + " {Radius:3f,Duration:2000,Owner:[I;1,2,3,4]}")
		hold("glass_bottle 2")
		a.look(0, -90)
		a.push(in.Use{})
		if a.settle(); a.count("dragon_breath") != 1 || a.count("glass_bottle") != 1 {
			t.Error("a bottle takes no dragon's breath")
		}
		if c := r.being("area_effect_cloud").Logic.(*entities.Cloud); c.Radius > 2.5 {
			t.Errorf("the cloud is still %v blocks wide", c.Radius)
		}
	})
}
