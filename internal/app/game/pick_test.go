package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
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
		for _, c := range [][2]string{
			{"diamond_block", "diamond_block"}, {"wheat", "wheat_seeds"}, {"potted_poppy", "poppy"}, {"flower_pot", "flower_pot"}, {"redstone_wire", "redstone"}, {"wall_torch", "torch"},
			{"piston_head[type=sticky,facing=up]", "sticky_piston"}, {"attached_melon_stem", "melon_seeds"}, {"tall_seagrass", "seagrass"}, {"cave_vines_plant", "glow_berries"},
			{"candle_cake", "cake"}, {"powder_snow", "powder_snow_bucket"}, {"oak_wall_sign", "oak_sign"}, {"light[level=7]", "light"}, {"water", ""}, // which flows into others
		} {
			block, want := c[0], c[1]
			set(block)
			a.fill(nil)
			pick(false)
			if got := a.slot(0); want == "" && got != "" || want != "" && !strings.Contains(got, `"minecraft:`+want+`"`) {
				t.Errorf("%s gives %q", block, got)
			}
		}
		r.must(fmt.Sprintf("fill %d %d %d %d %d %d air replace minecraft:water", at.X-8, at.Y, at.Z-8, at.X+8, at.Y, at.Z+8))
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
			r.do(func() { r.entities.Erase(r.main().level.Ents.ByID(entity.ID(id)), entities.Erased) }) // it leaves nothing that she could pick up
		}
		set("stone")
		a.fill(nil)
		a.push(in.PickBlock{Pos: geom.BlockPos{X: at.X + 20, Y: at.Y - 1, Z: at.Z}})
		if a.settle(); a.slot(0) != "" {
			t.Errorf("a block far away gives %s", a.slot(0))
		}
	})
}

// TestOperatorsPickProfiles: with its data, players and mannequins give what /fetchprofile says about them.
func TestOperatorsPickProfiles(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		alice, bob := r.join("Alice"), r.join("Bob")
		r.must("op Alice")
		r.must("gamemode creative Alice")
		r.must("tp Alice 5 4 5")
		r.must("tp Bob 7 4 5")
		r.must("summon minecraft:mannequin 5 4 7 {profile:{name:\"Alex\"}}")
		r.must("summon minecraft:cow 3 4 5 {NoAI:1b}")
		alice.confirm()
		ids := map[string]int32{"Bob": int32(bob.person().body.ID)}
		r.do(func() {
			for e := range r.main().level.Ents.(*entity.Index).All() {
				ids[string(r.data.Entities[e.Type].Class)] = int32(e.ID)
			}
		})
		news := r.data.Version.Protocol >= protocol26_1
		picks := func(what, whom string, data, told bool) {
			t.Helper()
			alice.read()
			alice.got = nil
			alice.push(in.PickEntity{Entity: ids[whom], Data: data})
			if alice.settle(); alice.hears("commands.fetchprofile.entity.success") != (told && news) {
				t.Errorf("%s: a pick of %s says %v", what, whom, !told)
			}
		}
		picks("with its data", "Bob", true, true)
		if news {
			if said := plain(last[*out.SystemChat](alice).Text); !strings.Contains(said, `player:{name:"Bob"`) {
				t.Errorf("the profile of Bob is %s", said)
			}
		}
		picks("with its data", "Mannequin", true, true)
		picks("with its data", "Cow", true, false)
		picks("without its data", "Bob", false, false)
		r.must("gamerule send_command_feedback false")
		picks("without feedback", "Bob", true, false)
		r.must("gamerule send_command_feedback true")
		r.must("gamemode survival Alice")
		picks("in survival", "Bob", true, false)
		r.must("gamemode creative Alice")
		r.must("deop Alice")
		picks("without rights", "Bob", true, false)
	})
}

func TestPluginsAndBooksOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		var refuse bool
		edits := hear(h, func(e *event.PlayerEditBook) { e.Cancelled = refuse })
		write := func(m in.BookText) {
			t.Helper()
			a.push(m)
			a.wait(25)
		}
		a.fill(map[int]string{0: "writable_book", 40: "writable_book"})
		if write(in.BookText{Slot: 0, Pages: []string{"one", "two"}}); !strings.Contains(a.slot(0), "two") {
			t.Fatalf("the book is %s", a.slot(0))
		}
		refuse = true
		if write(in.BookText{Slot: 0, Pages: []string{"three"}}); strings.Contains(a.slot(0), "three") || len(*edits) != 2 {
			t.Errorf("a plugin cannot forbid it: %s", a.slot(0))
		}
		refuse = false
		write(in.BookText{Slot: 0, Pages: []string{"end"}, Title: "Story", Signed: true})
		if s := a.slot(0); !strings.Contains(s, "minecraft:written_book") || !strings.Contains(s, "Story") || !strings.Contains(s, "Alice") || !(*edits)[2].Signs {
			t.Errorf("the signed book is %s", s)
		}
		if write(in.BookText{Slot: 40, Pages: []string{"left"}}); !strings.Contains(a.slot(40), "left") || (*edits)[3].Slot != -1 {
			t.Errorf("the other hand has %s", a.slot(40))
		}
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
		b.push(in.LockDifficulty{On: true})
		b.settle()
		a.push(in.ChooseDifficulty{Difficulty: 2}, in.LockDifficulty{On: true}, in.ChooseDifficulty{Difficulty: 1})
		a.settle()
		b.settle()
		for _, c := range []*client{a, b} {
			if m := last[*out.Difficulty](c); m.Level != 2 || !m.Locked {
				t.Errorf("%s sees the locked difficulty %+v", c.name, m)
			}
		}
		r.must("difficulty easy")
		a.settle()
		if m := last[*out.Difficulty](a); m.Level != 1 || !m.Locked {
			t.Errorf("after the command the difficulty is %+v", m)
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
