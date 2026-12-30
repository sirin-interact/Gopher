package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Plugins name the containers of hoppers, close slots to them and hear of playlists.
func TestPluginsAndHoppers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		r.must("tp Alice 3.5 4 6.5")
		a.confirm()
		at, up := geom.BlockPos{X: 2, Y: 5, Z: 2}, geom.BlockPos{X: 2, Y: 6, Z: 2}
		stones := func(p geom.BlockPos) (n int32) {
			r.do(func() {
				for _, v := range r.blocks.Inventories(r.main().level, p, true) {
					for i := range v.Len() {
						n += v.Get(i).Count
					}
				}
			})
			return n
		}
		store := int32(-1)
		r.do(func() {
			var err error
			if store, err = h.core.InvCreate(9, -1, text.Text{}); err != nil {
				t.Fatal(err)
			}
			if err = h.core.InvSet(store, 4, item.Stack{Item: itemOf(r.data, "minecraft:stone"), Count: 3}); err != nil {
				t.Fatal(err)
			}
		})
		var found []int32
		hear(h, func(e *event.HopperSearch) {
			found = append(found, e.I)
			if e.Pull && e.Hopper == at && e.At == up {
				e.I = store
			}
		})
		moved := hear[event.InventoryMoveItem](h, nil)
		r.must("setblock 2 5 2 minecraft:hopper[facing=down]")
		r.until("the stones of the plugin", func() bool { return stones(at) == 3 })
		r.do(func() {
			if found[0] != -1 || len(*moved) != 3 || (*moved)[0].From != store {
				t.Errorf("the plugins heard of the container %d and %+v", found[0], *moved)
			}
		})
		r.must("setblock 6 5 2 minecraft:hopper[facing=down]")
		choices := hear(h, func(e *event.HopperChoice) { e.Barred = 1 << 2 })
		r.must(`setblock 6 6 2 minecraft:barrel{Items:[{Slot:2b,id:"minecraft:stone",count:1},{Slot:7b,id:"minecraft:stone",count:1}]}`)
		low, high := geom.BlockPos{X: 6, Y: 5, Z: 2}, geom.BlockPos{X: 6, Y: 6, Z: 2}
		r.until("the stone of the open slot", func() bool { return stones(low) == 1 })
		asked := func() (n int) { r.do(func() { n = len(*choices) }); return n }
		seen := asked()
		r.until("more questions", func() bool { return asked() > seen+2 })
		if n := stones(high); n != 1 {
			t.Errorf("%d stones are left in the closed slot", n)
		}
		r.do(func() {
			from, err := h.core.InvInfo((*choices)[0].From)
			if err != nil || from.Kind != "BARREL" || !(*choices)[0].Pull {
				t.Errorf("the plugins heard of %+v, %v", from, err)
			}
		})
		r.must("setblock 12 5 2 minecraft:hopper[facing=down]")
		r.must("setblock 12 6 2 minecraft:composter[level=8]")
		r.until("bone meal", func() bool { return stones(geom.BlockPos{X: 12, Y: 5, Z: 2}) == 1 })
		r.do(func() {
			for _, c := range *choices {
				if c.From < 0 || c.To < 0 {
					t.Errorf("the plugins heard of %+v", c)
				}
			}
		})
		if !r.blocks.Table().Has(stateOf(r.data, "minecraft:jukebox"), block.PlaylistMode) {
			return
		}
		refuse := true
		turns := hear(h, func(e *event.PlaylistTurn) { e.Cancelled = refuse })
		disc := key.Key("minecraft:music_disc_13")
		r.must("setblock 9 5 2 minecraft:jukebox")
		r.must(`setblock 9 6 2 minecraft:chest{Items:[{Slot:3b,id:"` + string(disc) + `",count:1}]}`)
		r.until("two questions", func() (ok bool) { r.do(func() { ok = len(*turns) >= 2 }); return ok })
		if n := stones(geom.BlockPos{X: 9, Y: 5, Z: 2}); n != 0 {
			t.Error("the record moves against a refusal")
		}
		r.do(func() { refuse = false })
		r.until("the record in the jukebox", func() bool { return stones(geom.BlockPos{X: 9, Y: 5, Z: 2}) == 1 })
		r.do(func() {
			if x := (*turns)[0]; x.Slot != 3 || x.Next.Item != itemOf(r.data, disc) || !x.Now.Empty() {
				t.Errorf("the plugins heard of %+v", x)
			}
		})
	})
}
