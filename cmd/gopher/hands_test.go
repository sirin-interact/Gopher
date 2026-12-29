package main

import (
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// hands lets the plugin hear of what Alice picks, writes and names, and of bells and beacons.
func (x *eavesdropper) hands() {
	x.Helper()
	x.returns()
	x.order("kill @e[type=!player]")
	at := x.at(2, 0, 0)
	pick := func(name string) {
		x.Helper()
		x.sets(at, name)
		x.alice.seesBlock(at, key.Key(name))
		x.alice.must("pick", x.alice.Raw("pick_item_from_block", func(w *wire.Writer) {
			w.BlockPos(at.X, at.Y, at.Z)
			w.Bool(false)
		}))
	}
	x.holds("minecraft:gold_block", "")
	pick("minecraft:gold_block")
	x.hears("Heard PlayerPickBlockEvent GOLD_BLOCK from 0 to 0")
	pick("minecraft:emerald_block")
	x.hears("Heard PlayerPickBlockEvent EMERALD_BLOCK from -1 to 1")
	x.sets(at, "minecraft:air")

	x.sets(at, "minecraft:bell[attachment=floor,facing=east]")
	x.alice.must("ring", x.alice.Press(soon(x.T), at, geom.West))
	x.hears("Heard BellRingEvent Alice WEST")
	x.refuses("BellRingEvent")
	x.alice.must("ring", x.alice.Press(soon(x.T), at, geom.East))
	x.hears("Refused BellRingEvent Alice EAST")
	x.allows("BellRingEvent")
	x.sets(at, "minecraft:air")

	x.holds("minecraft:writable_book", "")
	book := func(title string, pages ...string) {
		x.Helper()
		x.alice.must("write", x.alice.Raw("edit_book", func(w *wire.Writer) {
			w.VarInt(0)
			w.VarInt(int32(len(pages)))
			for _, page := range pages {
				w.String(page)
			}
			if w.Bool(title != ""); title != "" {
				w.String(title)
			}
		}))
	}
	book("", "one", "two")
	x.hears("Heard PlayerEditBookEvent 2 pages in 0 written")
	time.Sleep(3 * time.Second / 2) // or the server takes it for somebody who writes too fast
	book("Story", "one")
	x.hears("Heard PlayerEditBookEvent 1 pages in 0 signed Story")
	x.alice.until("a signed book", func() bool { return x.alice.carries("minecraft:written_book") > 0 })
	x.command(`minecraft:execute if items entity Alice hotbar.0 minecraft:written_book[minecraft:written_book_content~{pages:{size:2}}] run say it has the page of the plugin`)
	x.says("it has the page of the plugin")

	x.holds("minecraft:name_tag", `[minecraft:custom_name="Tag"]`)
	pig := x.summons("pig", 2, "{NoAI:1b}")
	x.alice.must("name", x.alice.Meet(pig.ID))
	x.hears("Heard PlayerNameEntityEvent PIG by Alice")
	x.command("minecraft:execute if entity @e[type=pig,name=Named] run say the pig has another name")
	x.says("the pig has another name")
	x.order("kill @e[type=pig]")

	x.order("fill %d %d %d %d %d %d minecraft:iron_block", at.X-1, at.Y-2, at.Z-1, at.X+1, at.Y-2, at.Z+1)
	x.order(`setblock %d %d %d minecraft:beacon{primary_effect:"minecraft:speed"}`, at.X, at.Y-1, at.Z)
	x.hears("Heard BeaconEffectEvent Alice speed first true")
}
