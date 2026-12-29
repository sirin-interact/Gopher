package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// slot tells what is in a slot of the inventory of a player, as in saved files.
func (c *client) slot(i int) (s string) {
	c.r.Helper()
	p := c.person()
	c.r.do(func() {
		if x := p.screen.Inv.Get(i); !x.Empty() {
			s = nbt.Format(c.r.items.Encode(x))
		}
	})
	return s
}

func (c *client) held() (slot int) {
	c.r.Helper()
	p := c.person()
	c.r.do(func() { slot = p.body.Held })
	return slot
}

// fill puts items into the inventory of a player, by slot.
func (c *client) fill(items map[int]string) {
	c.r.Helper()
	p := c.person()
	c.r.do(func() {
		p.screen.Inv.Clear()
		p.body.Held = 0
		for i, name := range items {
			p.screen.Inv.Set(i, item.Stack{Item: c.r.items.Item(key.MC(name)), Count: 1})
		}
	})
}

func TestPickOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		at := block.At(p)
		at.X++
		set := func(block string) {
			t.Helper()
			r.must(fmt.Sprintf("setblock %d %d %d air", at.X, at.Y, at.Z))
			r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", at.X, at.Y, at.Z, block))
		}
		pick := func(data bool) {
			t.Helper()
			a.push(in.PickBlock{Pos: at, Data: data})
			a.settle()
		}
		picks := hear(h, func(e *event.PlayerPick) { e.Cancelled = e.From == 20 })

		set("stone")
		a.fill(map[int]string{4: "stone"})
		if pick(false); a.held() != 4 {
			t.Errorf("the hand is at %d", a.held())
		}
		if last[*out.HeldSlot](a).Slot != 4 {
			t.Error("the client is not told")
		}
		a.fill(map[int]string{0: "dirt", 12: "stone"})
		if pick(false); a.held() != 1 || !strings.Contains(a.slot(1), "minecraft:stone") || a.slot(12) != "" {
			t.Errorf("the hand is at %d, %s and %s", a.held(), a.slot(1), a.slot(12))
		}
		full := map[int]string{20: "gold_block", 30: "stone"}
		for i := range inventory.HotbarSize {
			full[i] = "dirt"
		}
		a.fill(full)
		if pick(false); a.held() != 0 || !strings.Contains(a.slot(0), "minecraft:stone") || !strings.Contains(a.slot(30), "dirt") {
			t.Errorf("full hotbar: %d, %s and %s", a.held(), a.slot(0), a.slot(30))
		}
		set("gold_block")
		if pick(false); !strings.Contains(a.slot(20), "gold_block") {
			t.Error("a plugin cannot forbid it")
		}
		set("diamond_block")
		n := len(*picks)
		if pick(true); a.held() != 0 || !strings.Contains(a.slot(0), "stone") || len(*picks) != n+1 || (*picks)[n].From != -1 {
			t.Errorf("without the item: %+v", (*picks)[n:])
		}

		r.must("gamemode creative Alice")
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:stone", at.X, at.Y+1, at.Z)) // vines hang from it
		a.fill(map[int]string{0: "dirt"})
		for block, want := range map[string]string{
			"diamond_block": "diamond_block", "wheat": "wheat_seeds", "potted_poppy": "poppy", "flower_pot": "flower_pot", "redstone_wire": "redstone", "wall_torch": "torch",
			"piston_head[type=sticky,facing=up]": "sticky_piston", "attached_melon_stem": "melon_seeds", "tall_seagrass": "seagrass", "cave_vines_plant": "glow_berries",
			"candle_cake": "cake", "water": "", "powder_snow": "powder_snow_bucket", "oak_wall_sign": "oak_sign", "light[level=7]": "light",
		} {
			set(block)
			a.fill(nil)
			pick(false)
			if got := a.slot(0); want == "" && got != "" || want != "" && !strings.Contains(got, `"minecraft:`+want+`"`) {
				t.Errorf("%s gives %q", block, got)
			}
		}
		set("light[level=7]")
		a.fill(nil)
		if pick(false); !strings.Contains(a.slot(0), `level: "7"`) && !strings.Contains(a.slot(0), `level:"7"`) {
			t.Errorf("the light is %s", a.slot(0))
		}

		set(`chest{Items:[{Slot:3b,id:"minecraft:apple",count:2}],CustomName:"Box",custom:1b}`)
		a.fill(nil)
		if pick(false); strings.Contains(a.slot(0), "apple") {
			t.Errorf("without its data it is %s", a.slot(0))
		}
		a.fill(nil)
		if pick(true); !strings.Contains(a.slot(0), "apple") || !strings.Contains(a.slot(0), "Box") {
			t.Errorf("with its data it is %s", a.slot(0))
		}
		// Put down again, the chest is the same as before.
		a.push(in.UseOn{Pos: geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		set("air")
		a.push(in.UseOn{Pos: geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		a.settle()
		r.do(func() {
			if c := r.blocks.Saved(r.main().level, at); !strings.Contains(nbt.Format(c), "apple") || !strings.Contains(nbt.Format(c), "custom_name") && !strings.Contains(nbt.Format(c), "CustomName") {
				t.Errorf("the chest is now %s", nbt.Format(c))
			}
		})

		set("air")
		for kind, want := range map[string]string{"pig": "pig_spawn_egg", "armor_stand": "armor_stand", "chest_minecart": "chest_minecart", "oak_boat": "oak_boat"} {
			r.must(fmt.Sprintf("summon minecraft:%s %d %d %d", kind, at.X, at.Y, at.Z))
			var id int32
			r.do(func() {
				for e := range r.main().level.Ents.(*entity.Index).All() {
					if e.Type == r.data.ID("minecraft:entity_type", key.MC(kind)) {
						id = int32(e.ID)
					}
				}
			})
			a.fill(nil)
			a.push(in.PickEntity{Entity: id})
			if a.settle(); !strings.Contains(a.slot(0), want) {
				t.Errorf("%s gives %q", kind, a.slot(0))
			}
			r.must("kill @e[type=minecraft:" + kind + "]")
		}
		set("stone")
		a.fill(nil)
		a.push(in.PickBlock{Pos: geom.BlockPos{X: at.X + 20, Y: at.Y - 1, Z: at.Z}})
		if a.settle(); a.slot(0) != "" {
			t.Error("a block far away is picked")
		}
	})
}

func TestBooksOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		var refuse bool
		edits := hear(h, func(e *event.PlayerEditBook) { e.Cancelled = refuse })
		a.fill(map[int]string{0: "writable_book", 1: "dirt", 40: "writable_book"})
		a.push(in.EditBook{Slot: 0, Pages: []string{"one", "two"}})
		if a.settle(); !strings.Contains(a.slot(0), "two") || !strings.Contains(a.slot(0), "writable_book") {
			t.Fatalf("the book is %s", a.slot(0))
		}
		refuse = true
		a.push(in.EditBook{Slot: 0, Pages: []string{"three"}})
		if a.settle(); strings.Contains(a.slot(0), "three") || len(*edits) != 2 {
			t.Errorf("a plugin cannot forbid it: %s", a.slot(0))
		}
		refuse = false
		a.push(in.EditBook{Slot: 0, Pages: []string{"end"}, Title: "Story", Signed: true}, in.EditBook{Slot: 40, Pages: []string{"left"}}, in.EditBook{Slot: 1, Pages: []string{"dirt"}}, in.EditBook{Slot: 12})
		a.settle()
		if s := a.slot(0); !strings.Contains(s, "minecraft:written_book") || !strings.Contains(s, "Story") || !strings.Contains(s, "Alice") || !strings.Contains(s, "end") || strings.Contains(s, "writable") {
			t.Errorf("the signed book is %s", s)
		}
		if !strings.Contains(a.slot(40), "left") || strings.Contains(a.slot(1), "pages") {
			t.Errorf("the others are %s and %s", a.slot(40), a.slot(1))
		}
		if e := (*edits)[len(*edits)-1]; e.Slot != -1 || e.Signs {
			t.Errorf("plugins hear of %+v", e)
		}
		a.push(in.EditBook{Slot: 0, Pages: []string{"again"}})
		if a.settle(); strings.Contains(a.slot(0), "again") {
			t.Error("a signed book can be changed")
		}
		a.push(in.EditBook{Slot: 40, Pages: []string{strings.Repeat("한", 1000)}})
		r.until("the end of somebody who writes too much", func() bool { gone := false; r.do(func() { gone = r.sessions.ByName("Alice") == nil }); return gone })
	})
}

func TestModeKeysOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		mode := func() (m int32) { p := a.person(); r.do(func() { m = int32(p.body.Mode) }); return m }
		a.push(in.ChooseMode{Mode: 1}, in.AskEntity{ID: 5, Entity: int32(b.person().body.ID)})
		if a.settle(); mode() != 0 || has(a, func(*out.QueriedData) bool { return true }) {
			t.Error("everybody may do this")
		}
		r.must("op Alice")
		a.push(in.ChooseMode{Mode: 3}, in.AskEntity{ID: 5, Entity: int32(b.person().body.ID)}, in.ChooseDifficulty{Difficulty: 3})
		if a.settle(); mode() != 3 {
			t.Error("an operator cannot change its mode")
		}
		if m := last[*out.QueriedData](a); m.ID != 5 || !m.Data.Has("Inventory") {
			t.Errorf("the data is %+v", m)
		}
		if last[*out.Difficulty](a).Level != 3 {
			t.Error("the difficulty stays")
		}
		r.must("tp Bob ~30 ~5 ~")
		b.settle()
		a.push(in.Visit{Who: idOf("Bob")})
		a.settle()
		if d := b.at().X - a.at().X; d > 1 || d < -1 {
			t.Errorf("a spectator is %v blocks away", d)
		}
	})
}
