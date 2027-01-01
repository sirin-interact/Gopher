package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestPluginsHearOfStatistics also makes sure that plugins do not come in between while something goes on.
func TestPluginsHearOfStatistics(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who, heard := a.person(), 0
		h.On(event.KindStatisticGrow, func(e event.Event) {
			x := e.(*event.StatisticGrow)
			if x.Name != "minecraft:damage_taken" {
				return
			}
			if heard++; heard == 1 && who.body.Health == 20 {
				t.Error("plugins hear of the damage in the middle of it")
			}
			x.Cancelled = heard == 1
		})
		for want := int32(0); want <= 20; want += 20 {
			r.must("damage Alice 2 minecraft:out_of_world")
			for range 15 { // until it can be hurt again
				a.settle()
			}
			var n int32
			r.do(func() { n = r.statistic(who.body, "minecraft:custom", "minecraft:damage_taken") })
			if n != want {
				t.Errorf("%d tenths of damage are counted, not %d", n, want)
			}
		}
		if heard != 2 {
			t.Errorf("plugins heard of damage %d times", heard)
		}
	})
}

// TestOnlyTheRightToolMines breaks blocks as on the official server: what the tool is wrong for does not count as mined, what drops nothing may.
func TestOnlyTheRightToolMines(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		at, who := block.At(a.at()), a.person()
		at.Z += 2
		takes := false
		h.On(event.KindBlockBreak, func(event.Event) {
			if takes {
				who.screen.Inv.Set(who.body.Held, item.Stack{})
			}
		})
		for _, c := range []struct {
			block, tool key.Key
			mined       int32
		}{
			{"stone", "", 0}, {"stone", "wooden_shovel", 0}, {"stone", "wooden_pickaxe", 1}, {"iron_ore", "wooden_pickaxe", 0}, {"iron_ore", "stone_pickaxe", 1}, {"snow_block", "", 0},
			{"snow_block", "wooden_shovel", 1}, {"glass", "", 1}, {"ice", "", 1}, {"gold_block", "stone_pickaxe", 0}, {"gold_block", "iron_pickaxe", 1},
		} {
			for _, takes = range []bool{false, true} { // a plugin takes the tool away
				r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", at.X, at.Y, at.Z, c.block))
				r.do(func() {
					held := item.Stack{}
					if c.tool != "" {
						held = item.Stack{Item: itemOf(r.data, "minecraft:"+c.tool), Count: 1}
					}
					who.screen.Inv.Set(who.body.Held, held)
					was := r.statistic(who.body, "minecraft:mined", "minecraft:"+c.block)
					if !(works{r.Game}).Mine(who.body, at) {
						t.Errorf("%s stays", c.block)
					}
					if n := r.statistic(who.body, "minecraft:mined", "minecraft:"+c.block) - was; n != c.mined {
						t.Errorf("%s with %q, taken away %t: counted %d times, want %d", c.block, c.tool, takes, n, c.mined)
					}
				})
			}
		}
	})
}

func TestStatisticsOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		who := a.person()
		want := func(kind, name key.Key, least, most int32) {
			t.Helper()
			var n int32
			r.do(func() { n = r.statistic(who.body, "minecraft:"+kind, "minecraft:"+name) })
			if n < least || n > most {
				t.Errorf("%s of %s is %d, not between %d and %d", kind, name, n, least, most)
			}
		}
		click := func(dx, dy, dz int32, side geom.Face) {
			a.push(in.UseOn{Pos: geom.BlockPos{X: at.X + dx, Y: at.Y + dy, Z: at.Z + dz}, Face: side, Cursor: [3]float32{0.5, 0.5, 0.5}})
			a.settle()
		}
		hold := func(what string) {
			t.Helper()
			r.must("item replace entity Alice weapon.mainhand with minecraft:" + what)
		}

		r.must("scoreboard objectives add clicks minecraft.used:minecraft.carrot_on_a_stick")
		hold("carrot_on_a_stick")
		a.push(in.Use{})
		a.settle()
		a.push(in.Use{})
		a.settle()
		want("used", "carrot_on_a_stick", 2, 2)
		if n := r.score("clicks", "Alice"); n != 2 {
			t.Errorf("%d clicks with a carrot on a stick", n)
		}

		hold("stone 2")
		click(1, -1, 0, geom.Up)
		want("used", "stone", 1, 1)
		hold("air")
		for name, stat := range map[string]key.Key{
			"chest": "open_chest", "trapped_chest": "trigger_trapped_chest", "barrel": "open_barrel", "ender_chest": "open_enderchest", "shulker_box": "open_shulker_box",
			"dispenser": "inspect_dispenser", "dropper": "inspect_dropper", "hopper": "inspect_hopper", "furnace": "interact_with_furnace", "blast_furnace": "interact_with_blast_furnace",
			"smoker": "interact_with_smoker", "brewing_stand": "interact_with_brewingstand", "crafting_table": "interact_with_crafting_table", "anvil": "interact_with_anvil",
			"grindstone[face=floor]": "interact_with_grindstone", "loom": "interact_with_loom", "smithing_table": "interact_with_smithing_table", "stonecutter": "interact_with_stonecutter",
			"cartography_table": "interact_with_cartography_table", "beacon": "interact_with_beacon", "note_block": "tune_noteblock", "bell[facing=north]": "bell_ring",
		} {
			r.must("setblock " + place(0, 0, 2) + " minecraft:" + name)
			click(0, 0, 2, geom.North)
			want("custom", stat, 1, 1)
			for _, m := range a.read() {
				if m, ok := m.(*out.OpenScreen); ok {
					a.push(in.CloseContainer{Container: m.Container})
				}
			}
			a.settle()
		}
		r.must("setblock " + place(0, 0, 2) + " minecraft:note_block")
		a.push(in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}, Face: geom.Up}, in.Dig{Action: in.AbortDig, Pos: geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}})
		a.settle()
		want("custom", "play_noteblock", 1, 1)

		for _, x := range []struct {
			block, item string
			stat        key.Key
		}{
			{"water_cauldron[level=3]", "leather_boots[dyed_color=255]", "clean_armor"}, {"water_cauldron[level=3]", "bucket", "use_cauldron"},
			{"cauldron", "water_bucket", "fill_cauldron"}, {"flower_pot", "poppy", "pot_flower"}, {"jukebox", "music_disc_13", "play_record"},
			{"campfire", "beef", "interact_with_campfire"},
		} {
			r.must("setblock " + place(0, 0, 2) + " minecraft:" + x.block)
			hold(x.item)
			click(0, 0, 2, geom.North)
			want("custom", x.stat, 1, 1)
		}
		want("used", "bucket", 1, 1)
		want("used", "water_bucket", 1, 1)
		want("used", "poppy", 0, 0)
		want("used", "beef", 0, 0)
		r.must("setblock " + place(0, 0, 2) + " minecraft:cake")
		hold("air")
		r.do(func() { who.body.Food.Level = 5 })
		click(0, 0, 2, geom.North)
		want("custom", "eat_cake_slice", 1, 1)

		// Tools and weapons wear off and break.
		hold("wooden_pickaxe[damage=58]")
		r.must("setblock " + place(0, 0, 2) + " minecraft:netherrack")
		dig := geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}
		a.push(in.Dig{Action: in.StartDig, Pos: dig, Face: geom.Up})
		a.wait(30)
		a.push(in.Dig{Action: in.FinishDig, Pos: dig, Face: geom.Up})
		a.settle()
		want("used", "wooden_pickaxe", 1, 1)
		want("broken", "wooden_pickaxe", 1, 1)
		want("mined", "netherrack", 1, 1)
		breaks, err := r.data.EntityEvent("MAINHAND_BREAK")
		if err != nil || !has(a, func(m *out.EntityStatus) bool { return m.ID == int32(who.body.ID) && m.Code == breaks }) {
			t.Error("nobody sees how the pickaxe breaks")
		}
		r.must("summon minecraft:cow " + place(0, 0, 2) + " {NoAI:1b}")
		hold("iron_sword")
		a.wait(20)
		a.push(in.Attack{Entity: int32(r.being("cow").ID)})
		a.settle()
		want("used", "iron_sword", 1, 1)
		want("custom", "damage_dealt", 40, 90)
		r.must("kill @e[type=cow]")

		// What hurts.
		r.must("effect give Alice minecraft:resistance 100 1 true")
		r.must("damage Alice 5 minecraft:magic")
		want("custom", "damage_resisted", 20, 20)
		want("custom", "damage_taken", 30, 30)
		r.must("effect clear Alice")
		r.must("effect give Alice minecraft:absorption 100 0 true")
		r.do(func() { who.body.Living.SetPause(0) })
		r.must("damage Alice 5 minecraft:generic_kill")
		want("custom", "damage_absorbed", 40, 40)
		want("custom", "damage_taken", 40, 40)

		// Meals, windows and ways.
		hold("golden_apple")
		a.push(in.Use{})
		a.wait(40)
		want("used", "golden_apple", 1, 1)
		r.must("clear Alice")
		r.must("give Alice minecraft:oak_log 1")
		a.push(in.Click{Slot: 36, Mode: 0}, in.Click{Slot: 1, Mode: 0}, in.Click{Slot: 0, Mode: 0})
		a.settle()
		want("crafted", "oak_planks", 4, 4)
		a.push(in.Input{Flags: 32})
		a.walk(0, 0, 0.5)
		a.wait(20)
		a.push(in.Input{}, in.Command{Action: in.StartSprint})
		a.walk(0, 0, -0.5)
		a.push(in.Command{Action: in.StopSprint})
		a.wait(20)
		want("custom", "crouch_one_cm", 50, 50)
		want("custom", "sprint_one_cm", 50, 50)
		want("custom", "sneak_time", 15, 35)
		r.must("summon minecraft:minecart " + place(0, 0, 0))
		r.must("ride Alice mount @e[type=minecart,limit=1]")
		a.settle()
		cart := r.being("minecart")
		r.do(func() {
			r.entities.Teleport(cart, wayTo(r.main().level, geom.Vec3{X: float64(at.X) + 3.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}, 0).To, "")
		})
		a.settle()
		want("custom", "minecart_one_cm", 200, 400)
		r.must("ride Alice dismount")
	})
}
