package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestStationsSoundInEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		here := geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}
		put := func(what string) { r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", here.X, here.Y, here.Z, what)) }
		open := func() int32 {
			a.push(in.UseOn{Pos: here, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0.5}})
			a.settle()
			return last[*out.OpenScreen](a).Container
		}
		heard := func(name key.Key) {
			t.Helper()
			id := r.data.ID("minecraft:sound_event", "minecraft:"+name)
			if id == registry.None {
				t.Fatalf("there is no sound %s", name)
			}
			if !has(a, func(m *out.Sound) bool { return m.ID == id }) {
				t.Errorf("nobody hears %s", name)
			}
		}
		lid := func(open uint8) bool {
			return has(a, func(m *out.BlockEvent) bool { return m.Pos == here && m.A == 1 && m.B == open })
		}
		a.push(in.BatchDone{ChunksPerTick: 64})
		who := a.person()
		r.until("the land", func() (there bool) {
			r.do(func() { there = who.session.Viewer().Has(here.Chunk()) })
			return there
		})

		put("ender_chest")
		window := open()
		if !lid(1) {
			t.Error("the lid of an ender chest does not open")
		}
		heard("block.ender_chest.open")
		a.push(in.CloseContainer{Container: window})
		a.settle()
		if !lid(0) {
			t.Error("the lid of an ender chest does not close")
		}
		heard("block.ender_chest.close")

		take := func(station, input string, choice, result int16) {
			t.Helper()
			put(station)
			r.must("clear Alice")
			r.must("item replace entity Alice hotbar.0 with minecraft:" + input)
			window := open()
			var hotbar int16
			r.do(func() {
				for i, s := range who.screen.Window().Slots {
					if s.Inv == who.screen.Inv && s.Index == 0 {
						hotbar = int16(i)
					}
				}
			})
			a.push(in.Click{Container: window, Slot: hotbar, Mode: 1})
			if choice >= 0 {
				a.push(in.ContainerButton{Container: window, Button: int32(choice)})
			}
			a.push(in.Click{Container: window, Slot: result, Mode: 0})
			a.settle()
			a.push(in.CloseContainer{Container: window})
			a.settle()
		}
		take("stonecutter", "stone", 0, 1)
		heard("ui.stonecutter.take_result")
		take("grindstone[face=floor]", "iron_sword[enchantments={sharpness:1}]", -1, 2)
		grinds := r.data.LevelEvents["SOUND_GRINDSTONE_USED"]
		if !has(a, func(m *out.WorldEvent) bool { return m.Code == grinds && m.Pos == here }) {
			t.Error("nobody hears the grindstone")
		}
		put("oak_wall_hanging_sign{is_waxed:1b}")
		a.push(in.UseOn{Pos: here, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		heard("block.hanging_sign.waxed_interact_fail")

		r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:prismarine", here.X-2, here.Y, here.Z-2, here.X+2, here.Y+4, here.Z+2))
		r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:water", here.X-1, here.Y+1, here.Z-1, here.X+1, here.Y+3, here.Z+1))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:conduit", here.X, here.Y+2, here.Z))
		a.wait(170)
		heard("block.conduit.activate")
		heard("block.conduit.ambient")
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:stone", here.X, here.Y+3, here.Z))
		a.wait(50)
		heard("block.conduit.deactivate")
	})
}
