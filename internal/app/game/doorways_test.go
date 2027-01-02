package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestPluginsHearOfWhatAppearsForTravellers: of the platform in the End, whenever somebody goes there, and of a second portal in the nether, each with
// who it is for. Nothing appears that a plugin refuses, and the platform is no reason to stay.
func TestPluginsHearOfWhatAppearsForTravellers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r.join("Alice")
		r.must("gamemode spectator Alice") // who pushes nobody
		refuses := false
		made := hear(h, func(e *event.PortalCreate) { e.Cancelled = refuses })
		gone, leaves := hear[event.PortalExit](h, nil), hear[event.EntityPortal](h, nil)
		const end = "execute in minecraft:the_end run "
		travels := func(what, place string, reason blocks.Doorway, count int) {
			t.Helper()
			before, heard := 0, 0
			r.do(func() { before, heard = len(*gone), len(*made) })
			r.must(fmt.Sprintf("summon cow %s {NoAI:1b,NoGravity:1b}", place))
			r.until(what, func() (came bool) {
				r.do(func() { came = len(*gone) > before })
				return came
			})
			r.do(func() {
				if len(*made) != heard+1 {
					t.Fatalf("%s: plugins hear %d times of what appears", what, len(*made)-heard)
				}
				if x, id := (*made)[heard], (*leaves)[len(*leaves)-1].ID; x.By != id || x.Reason != uint8(reason) || len(x.Blocks) != count {
					t.Errorf("%s: plugins hear of %d blocks for %d because of %d, want %d for %d because of %d", what, len(x.Blocks), x.By, x.Reason, count, id, reason)
				}
			})
			r.must("kill @e[type=cow]")
			r.must(end + "kill @e[type=cow]")
			r.must("execute in minecraft:the_nether run kill @e[type=cow]")
		}
		r.must("setblock 4 10 4 minecraft:end_portal")
		r.must(end + "forceload add 96 -16 111 15")
		obsidian := func() (n int) {
			r.do(func() {
				for x := int32(98); x <= 102; x++ {
					for z := int32(-2); z <= 2; z++ {
						if s, _ := r.landNamed(theEnd).level.Blocks.Get(geom.BlockPos{X: x, Y: 48, Z: z}); r.data.BlockOf(s).Key == "minecraft:obsidian" {
							n++
						}
					}
				}
			})
			return n
		}
		clear := end + "fill 98 48 -2 102 51 2 minecraft:air"
		r.must(clear + " strict")
		travels("to the End", "4.5 10.2 4.5", blocks.Platform, 25)
		if n := obsidian(); n != 25 {
			t.Errorf("the platform has %d blocks", n)
		}
		travels("to the End again", "4.5 10.2 4.5", blocks.Platform, 0)
		r.must(clear)
		r.do(func() { refuses = true })
		travels("to an End without a platform", "4.5 10.2 4.5", blocks.Platform, 25)
		if n := obsidian(); n != 0 {
			t.Errorf("the platform that a plugin refuses has %d blocks", n)
		}
		r.do(func() { refuses = false })
		r.must("fill 7 4 8 10 8 8 minecraft:obsidian")
		r.must("fill 8 5 8 9 7 8 minecraft:nether_portal[axis=x]")
		travels("to the nether", "9.0 5.0 8.5", blocks.PairedPortal, 20)
	})
}
