package plugapi

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (r *rig) stones(n int32) item.Stack {
	return item.Stack{Item: r.item("minecraft:stone"), Count: n}
}

// Plugins make an inventory of the class that belongs to its type.
func TestTypesOfInventoriesOfBlocks(t *testing.T) {
	for block, want := range map[key.Key]string{
		"minecraft:chiseled_bookshelf": "CHISELED_BOOKSHELF", "minecraft:oak_shelf": "SHELF", "minecraft:copper_chest": "CHEST", "minecraft:red_shulker_box": "SHULKER_BOX",
		"minecraft:ender_chest": "ENDER_CHEST", "minecraft:lectern": "LECTERN",
	} {
		if got := kindOfBlock(block); got != want {
			t.Errorf("the inventory of %s is a %s, not a %s", block, got, want)
		}
	}
}

func TestPluginInventoryViews(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		id, err := core.InvCreate(9, noMenu, text.Plain("Shop"))
		if err != nil {
			t.Fatal(err)
		}
		if err = core.InvSet(id, 4, r.stones(3)); err != nil {
			t.Fatal(err)
		}
		first, err := core.InvSlot(id, 4)
		if err != nil || first.Revision <= 0 || first.Stack.Count != 3 {
			t.Fatalf("first read %+v, %v", first, err)
		}
		v := r.api.Contents(id)[0]
		v.Set(0, r.stones(1))
		next, err := core.InvWriteBack(id, 4, first.Revision, r.stones(6))
		if err != nil || next <= first.Revision || v.Get(4).Count != 6 {
			t.Fatalf("write after a change in another slot, revision %d, %v", next, err)
		}
		slots, err := core.InvSlots(id)
		if err != nil || len(slots) != 9 || slots[4].Revision != next || slots[4].Stack.Count != 6 {
			t.Fatalf("all slots %+v, %v", slots, err)
		}

		// The core can also replace an item without going through the plugin API.
		v.Set(4, r.stones(6))
		if rev, err := core.InvWriteBack(id, 4, next, r.stones(8)); err != nil || rev != 0 || v.Get(4).Count != 6 {
			t.Errorf("an old view wrote over an equal replacement, revision %d, %v", rev, err)
		}
		if rev, err := core.InvWriteBack(id, 3, 0, r.stones(2)); err != nil || rev != 0 || !v.Get(3).Empty() {
			t.Errorf("an unobserved slot accepted a change, revision %d, %v", rev, err)
		}
		if _, err := core.InvSlot(id, -1); err == nil {
			t.Error("a read accepted a negative slot")
		}
		if _, err := core.InvWriteBack(id, 9, next, r.stones(1)); err == nil {
			t.Error("a write accepted a slot past the end")
		}
		last, err := core.InvSlot(id, 4)
		if err != nil {
			t.Fatal(err)
		}
		v.Retire()
		if rev, err := core.InvWriteBack(id, 4, last.Revision, r.stones(3)); err != nil || rev != 0 {
			t.Errorf("a retired inventory accepted a change, revision %d, %v", rev, err)
		}
	})
}

// A plugin that has looked at a chest still sees what was in it after the chest has vanished, and nobody else does.
func TestVanishedChests(t *testing.T) {
	r := newRig(t)
	at := geom.BlockPos{X: 3, Y: 1, Z: 3}
	r.do(func() {
		core := r.api.Core()
		v := inventory.New(r.items, 27)
		r.blocks.chests[at] = []*inventory.Inventory{v, inventory.New(r.items, 27)}
		r.blocks.saved[at] = nbt.NewCompound()
		v.Set(4, r.stones(5))
		view, err := core.BlockView(0, at)
		if err != nil || view.Held <= 0 {
			t.Fatalf("the block has the inventory %d, %v", view.Held, err)
		}
		if half, err := core.BlockInventory(0, at, false); err != nil || half != view.Held {
			t.Errorf("the block has the inventory %d and %d, %v", view.Held, half, err)
		}
		delete(r.blocks.chests, at)
		v.Abandon()
		if it, err := core.InvGet(view.Held, 4); err != nil || it != r.stones(5) {
			t.Errorf("a plugin sees %v, %v", it, err)
		}
		if !v.Get(4).Empty() || !v.Take(4, 1).Empty() || v.Put(5, r.stones(1)).Count != 1 || v.Retire() != nil {
			t.Error("somebody else gets something")
		}
		if err := core.InvSet(view.Held, 4, r.stones(2)); err != nil {
			t.Error(err)
		}
		if list, err := core.InvAll(view.Held); err != nil || list[4] != r.stones(2) || !v.Get(4).Empty() {
			t.Errorf("a plugin sees %v, %v", list, err)
		}
		gone := view.Held
		if view, err = core.BlockView(0, at); err != nil || view.Held != 0 {
			t.Errorf("the block without a chest has the inventory %d, %v", view.Held, err)
		}
		later := uint64(sweepEvery * (shelfLife/sweepEvery + 2))
		r.api.shelves.sweep(later)
		if it, err := core.InvGet(gone, 4); err != nil || it != r.stones(2) {
			t.Errorf("after a while a plugin sees %v, %v", it, err)
		}
		if err := core.InvSet(gone, 4, item.Stack{}); err != nil {
			t.Error(err)
		}
		r.api.shelves.sweep(2 * later)
		if _, err := core.InvGet(gone, 4); err != ErrGone {
			t.Errorf("a vanished chest with nothing in it: %v", err)
		}
	})
}

// Plugins that hold the inventory of a chest keep it while its chunk comes and goes, here those of the two halves of a large one.
func TestChestsComeBackWithTheirChunks(t *testing.T) {
	r := newRig(t)
	at, beside := geom.BlockPos{X: 33 << 4, Y: 1}, geom.BlockPos{X: 33<<4 - 1, Y: 1}
	put := func() (first, second *inventory.Inventory) {
		first, second = inventory.New(r.items, 27), inventory.New(r.items, 27)
		first.Set(4, r.stones(5))
		r.blocks.chests[at], r.blocks.chests[beside] = []*inventory.Inventory{first, second}, []*inventory.Inventory{second}
		return first, second
	}
	loaded := func(p geom.BlockPos) bool { return r.levels[0].Blocks.Column(p.Chunk()) != nil }
	var half, whole int32
	var old *inventory.Inventory
	r.do(func() {
		core := r.api.Core()
		old, _ = put()
		for _, load := range []bool{true, false} {
			for _, p := range []geom.BlockPos{at, beside} {
				if ok, err := core.WorldChunk(0, p.X>>4, 0, load); !ok || err != nil {
					t.Fatalf("chunk %d: %t, %v", p.X>>4, ok, err)
				}
			}
			if load {
				half, _ = core.BlockInventory(0, at, false)
				whole, _ = core.BlockInventory(0, at, true)
			}
		}
	})
	r.heard("the unload", func() bool { return !loaded(at) && !loaded(beside) })
	r.do(func() {
		core := r.api.Core()
		if it, err := core.InvGet(half, 4); err != nil || it != r.stones(5) || loaded(at) {
			t.Errorf("without the chunk a plugin sees %v, %v", it, err)
		}
		if !old.Get(4).Empty() || len(r.api.Contents(half)) > 0 {
			t.Error("somebody else can take what was saved")
		}
		r.wantErr("a change from another thread", r.api.Async().InvSet(half, 4, r.stones(1)), ErrUnloaded)
		first, second := put()
		if err := core.InvSet(half, 6, r.stones(2)); err != nil || first.Get(6) != r.stones(2) || loaded(beside) {
			t.Errorf("the chest in the world has %v, %v", first.All(), err)
		}
		if it, err := core.InvGet(whole, 6); err != nil || it != r.stones(2) {
			t.Errorf("in the large chest a plugin sees %v, %v", it, err)
		}
		if err := core.InvSet(whole, 30, r.stones(3)); err != nil || second.Get(3) != r.stones(3) {
			t.Errorf("the other half has %v, %v", second.All(), err)
		}
		for _, number := range []int32{half, whole} {
			if now, err := core.BlockInventory(0, at, number == whole); now != number || err != nil {
				t.Errorf("the inventory %d has become %d, %v", number, now, err)
			}
		}
		if n := len(r.api.shelves.byContent) - len(r.api.shelves.byID); n != 0 {
			t.Errorf("%d contents too many", n)
		}
		first.Retire()
		if it, err := core.InvGet(half, 4); err != nil || !it.Empty() {
			t.Errorf("once somebody has broken it a plugin sees %v, %v", it, err)
		}
	})
}

// What was in a chunk that a plugin does not want to be saved is not in the chest that comes back.
func TestChestsThatWereNotSaved(t *testing.T) {
	r := newRig(t)
	at := geom.BlockPos{X: 33 << 4, Y: 1}
	var chest int32
	r.host.On(event.KindChunkUnload, func(e event.Event) { e.(*event.ChunkUnload).Save = false })
	r.do(func() {
		core := r.api.Core()
		if _, err := core.BlockSet(0, at, r.state("minecraft:stone"), false); err != nil {
			t.Fatal(err)
		}
		r.blocks.chests[at] = []*inventory.Inventory{inventory.New(r.items, 27)}
		chest, _ = core.BlockInventory(0, at, true)
		_, _ = core.WorldChunk(0, at.X>>4, 0, false)
	})
	r.heard("the unload", func() bool { return r.levels[0].Blocks.Column(at.Chunk()) == nil })
	r.do(func() {
		if _, err := r.api.Core().InvGet(chest, 0); err != ErrGone {
			t.Errorf("a plugin still has the old chest: %v", err)
		}
	})
}

func TestInventories(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		id, err := core.InvCreate(27, noMenu, text.Plain("Shop"))
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := core.InvInfo(id); info.Kind != "CHEST" || info.Size != 27 || info.Title == nil || info.At != nil || info.Holder != nobody ||
			info.Menu != int32(r.data.ID(menuRegistry, "minecraft:generic_9x3")) {
			t.Errorf("info %+v", info)
		}
		if err := core.InvSet(id, 3, r.stones(5)); err != nil {
			t.Error(err)
		}
		if it, _ := core.InvGet(id, 3); it != r.stones(5) {
			t.Errorf("slot 3 holds %v", it)
		}
		if err := core.InvSetAll(id, []item.Stack{r.stones(1), r.stones(2)}); err != nil {
			t.Error(err)
		}
		if all, _ := core.InvAll(id); len(all) != 27 || all[1] != r.stones(2) || !all[3].Empty() {
			t.Errorf("content %v", all)
		}
		_, err = core.InvGet(id, 27)
		r.wantErr("slot 27", err, ErrArgument)
		r.wantErr("too many items", core.InvSetAll(id, make([]item.Stack, 28)), ErrArgument)
		_, err = core.InvCreate(0, noMenu, text.Plain(""))
		r.wantErr("no slots", err, ErrArgument)
		_, err = core.InvCreate(4, int32(r.data.ID(menuRegistry, "minecraft:hopper")), text.Plain(""))
		r.wantErr("a hopper with 4 slots", err, ErrArgument)
		if odd, err := core.InvCreate(7, noMenu, text.Plain("")); err != nil {
			t.Error(err)
		} else if _, err := core.ViewOpen(c.id, odd, text.Plain("")); err == nil {
			t.Error("7 slots fit into no window")
		}
		for _, menu := range []int32{int32(r.data.ID(menuRegistry, "minecraft:lectern")), int32(r.data.ID(menuRegistry, "minecraft:jukebox"))} {
			one, _ := core.InvCreate(1, menu, text.Plain(""))
			_, err = core.ViewOpen(c.id, one, text.Plain(""))
			r.wantErr("a window with other slots", err, ErrState)
		}
		if err := core.InvFree(id); err != nil {
			t.Error(err)
		}
		_, err = core.InvGet(id, 0)
		r.wantErr("an inventory that was given back", err, ErrGone)

		own, err := core.EntityInventory(c.id, carried)
		if err != nil || own == noShelf {
			t.Fatalf("inventory of a player: %d, %v", own, err)
		}
		if info, _ := core.InvInfo(own); info.Kind != "PLAYER" || info.Size != 43 || info.Holder != c.id {
			t.Errorf("info %+v", info)
		}
		if err := core.PlayerSetInvItem(c.id, 40, r.stones(7)); err != nil {
			t.Error(err)
		}
		if it, _ := core.InvGet(own, 40); it != r.stones(7) {
			t.Errorf("the off hand holds %v", it)
		}
		if err := core.InvSet(own, 42, r.stones(4)); err != nil {
			t.Error(err)
		}
		if it, _ := core.PlayerInvItem(c.id, 42); it != r.stones(4) {
			t.Errorf("the last extra slot holds %v", it)
		}
		if again, _ := core.EntityInventory(c.id, carried); again != own {
			t.Error("the same inventory has two numbers")
		}
		ender, err := core.EntityInventory(c.id, enderChest)
		if info, _ := core.InvInfo(ender); err != nil || info.Kind != "ENDER_CHEST" || info.Size != 27 {
			t.Errorf("ender chest %+v, %v", info, err)
		}
		if v, err := core.EntityInventory(r.spawnCow(r.here(3, 1, 3)), carried); v != noShelf || err != nil {
			t.Errorf("inventory of a cow: %d, %v", v, err)
		}

		at := geom.BlockPos{X: 4, Y: 1, Z: 4}
		r.blocks.chests[at] = []*inventory.Inventory{inventory.New(r.items, 27), inventory.New(r.items, 27)}
		half, _ := core.BlockInventory(0, at, false)
		whole, _ := core.BlockInventory(0, at, true)
		if a, _ := core.InvInfo(half); a.Size != 27 || a.At == nil || *a.At != (Loc{X: 4, Y: 1, Z: 4}) {
			t.Errorf("one half %+v", a)
		}
		if err := core.InvSet(whole, 30, r.stones(9)); err != nil {
			t.Error(err)
		}
		if got := r.blocks.chests[at][1].Get(3); got != r.stones(9) || half == whole {
			t.Errorf("the other half holds %v", got)
		}
		if none, err := core.BlockInventory(0, geom.BlockPos{X: 1, Y: 1, Z: 1}, false); none != noShelf || err != nil {
			t.Errorf("inventory of air: %d, %v", none, err)
		}
	})
}

func TestChestOnAJukeboxIsAChest(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		s := r.screen(c)
		s.Open(s.Playlist(container.Station{}, inventory.New(r.items, 27), func() int { return -1 }), text.Plain(""))
		view, _ := r.api.Core().ViewInfo(c.id)
		if info, err := r.api.Core().InvInfo(view.Top); err != nil || info.Kind != "CHEST" || info.Size != 27 {
			t.Errorf("plugins see %+v, %v", info, err)
		}
	})
}

func TestForgottenInventories(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		at := geom.BlockPos{X: 4, Y: 1, Z: 4}
		r.blocks.chests[at] = []*inventory.Inventory{inventory.New(r.items, 27)}
		chest, _ := core.BlockInventory(0, at, false)
		made, _ := core.InvCreate(9, noMenu, text.Plain(""))
		r.api.shelves.sweep(sweepEvery * (shelfLife/sweepEvery + 2))
		if _, err := core.InvInfo(chest); err != ErrGone {
			t.Errorf("an inventory of the game that nobody used: %v", err)
		}
		if _, err := core.InvInfo(made); err != nil {
			t.Errorf("an inventory of a plugin: %v", err)
		}
		if again, _ := core.BlockInventory(0, at, false); again == noShelf || again == chest {
			t.Errorf("the new number is %d after %d", again, chest)
		}
	})
}

// The menu of a kind is the one that a search through all menus finds.
func TestMenusOfKinds(t *testing.T) {
	r := newRig(t)
	kinds := map[string]bool{"DROPPER": true, "SHELF": true, "STONE": true, "": true}
	for _, about := range menus {
		kinds[about.kind] = true
	}
	for kind := range kinds {
		want, sought := registry.None, kind
		if kind == "DROPPER" {
			sought = "DISPENSER"
		}
		for name, about := range menus {
			if about.kind == sought && sought != kindChest {
				want = r.api.data.ID(menuRegistry, name)
			}
		}
		if got := r.api.menuFor(kind); got != want {
			t.Errorf("the menu of %q is %d, want %d", kind, got, want)
		}
	}
}

// Who has gone takes its inventories along, however many there are, except for those that somebody looks at.
func TestInventoriesOfHolders(t *testing.T) {
	s := shelves{byID: map[int32]*shelf{}, byContent: map[content]*shelf{}, byHolder: map[int32][]*shelf{}}
	random := rand.New(rand.NewPCG(1, 2))
	var all []*shelf
	for round := range 20_000 {
		switch random.IntN(4) {
		case 0, 1:
			if x := (&shelf{holder: random.Int32N(12) - 1, key: content{round, 1}, shown: random.IntN(5) / 4}); x.holder != 0 { // no entity has this number
				all = append(all, s.put(x))
			}
		case 2:
			if len(all) > 0 {
				s.drop(all[random.IntN(len(all))]) // some for the second time
			}
		case 3:
			id, want := random.Int32N(11)+1, map[int32]bool{}
			for _, x := range s.byID {
				if x.holder != id || x.shown > 0 {
					want[x.id] = true
				}
			}
			s.dropHolder(id)
			if len(s.byID) != len(want) || len(s.byContent) != len(want) {
				t.Fatalf("%d inventories, %d of them with contents, are left, want %d", len(s.byID), len(s.byContent), len(want))
			}
			for _, x := range all {
				if x.holder == id && x.shown > 0 && s.byID[x.id] == x {
					if !x.freed {
						t.Fatal("an inventory of who has gone would stay after the last look at it")
					}
					x.freed = false
				}
			}
		}
	}
	listed := 0
	for id, list := range s.byHolder {
		for _, x := range list {
			if listed++; x.holder != id || s.byID[x.id] != x {
				t.Errorf("%+v is still among the inventories of %d", x, id)
			}
		}
	}
	for _, x := range s.byID {
		if x.holder != nobody {
			listed--
		}
	}
	if listed != 0 {
		t.Errorf("the inventories of the holders are %d more than there are", listed)
	}
}

func TestTooManyInventories(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		warnings := func() (n int) {
			r.log.mu.Lock()
			defer r.log.mu.Unlock()
			for _, line := range r.log.lines {
				if strings.Contains(line, "inventories") {
					n++
				}
			}
			return n
		}
		id, _ := r.api.Core().InvCreate(9, noMenu, text.Plain(""))
		x := r.api.shelves.byID[id]
		endOfTick{r.api}.Run(&tick.Tick{Number: sweepEvery})
		for i := range int32(manyShelves) {
			r.api.shelves.byID[-i-10] = x
		}
		endOfTick{r.api}.Run(&tick.Tick{Number: sweepEvery + 1})
		if n := warnings(); n != 0 {
			t.Errorf("%d warnings too early", n)
		}
		endOfTick{r.api}.Run(&tick.Tick{Number: 2 * sweepEvery})
		if n := warnings(); n != 1 {
			t.Errorf("%d warnings", n)
		}
	})
}

func TestViews(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var opened, closed []string
	refuse := false
	r.host.On(event.KindInventoryOpen, func(e event.Event) {
		x := e.(*event.InventoryOpen)
		v, err := r.api.Core().ViewInfo(x.P)
		info, _ := r.api.Core().InvInfo(v.Top)
		if err != nil || v.View != x.View || info.Size != 27 {
			t.Errorf("while a window opens: %+v, %+v, %v", v, info, err)
		}
		if list, _ := r.api.Core().InvViewers(v.Top); !slices.Equal(list, []int32{x.P}) {
			t.Errorf("while a window opens it is seen by %v", list)
		}
		opened = append(opened, info.Kind)
		renamed := text.Plain("Sale")
		x.Title, x.Cancelled = &renamed, refuse
	})
	r.host.On(event.KindInventoryClose, func(e event.Event) { closed = append(closed, e.(*event.InventoryClose).Reason) })
	r.do(func() {
		core := r.api.Core()
		if v, err := core.ViewInfo(c.id); err != nil || v.View != 0 || v.Menu != noMenu {
			t.Errorf("without a window: %+v, %v", v, err)
		} else if info, _ := core.InvInfo(v.Top); info.Kind != "CRAFTING" || info.Size != 5 {
			t.Errorf("above the own inventory: %+v", info)
		}
		shop, _ := core.InvCreate(27, noMenu, text.Plain("Shop"))
		number, err := core.ViewOpen(c.id, shop, text.Plain("Shop"))
		if err != nil || number <= 0 {
			t.Fatalf("open: %d, %v", number, err)
		}
		if m := last[*out.OpenScreen](c); m.Title != text.Plain("Sale") || m.Container != number {
			t.Errorf("the client opens %+v", m)
		}
		if v, _ := core.ViewInfo(c.id); v.View != number || v.Top != shop || v.Title != text.Plain("Sale") {
			t.Errorf("view %+v", v)
		}
		if list, _ := core.InvViewers(shop); !slices.Equal(list, []int32{c.id}) {
			t.Errorf("viewers %v", list)
		}
		if err := core.InvFree(shop); err != nil {
			t.Error(err)
		}
		if _, err := core.InvInfo(shop); err != nil {
			t.Error("an inventory is gone while somebody looks at it")
		}
		if err := core.ViewSetCursor(c.id, r.stones(4)); err != nil {
			t.Error(err)
		}
		if it, _ := core.ViewCursor(c.id); it != r.stones(4) {
			t.Errorf("the cursor holds %v", it)
		}
		if err := core.ViewClose(c.id, "PLUGIN"); err != nil {
			t.Error(err)
		}
		if it, _ := core.PlayerInvItem(c.id, 0); it != r.stones(4) {
			t.Errorf("the cursor fell into nothing: %v", it)
		}
		if _, err := core.InvInfo(shop); err != ErrGone {
			t.Errorf("the inventory is still there: %v", err)
		}
		refuse = true
		again, _ := core.InvCreate(27, noMenu, text.Plain("Shop"))
		if number, err := core.ViewOpen(c.id, again, text.Plain("Shop")); number != noView || err != nil {
			t.Errorf("a refused window: %d, %v", number, err)
		}
		if !slices.Equal(opened, []string{"CHEST", "CHEST"}) || !slices.Equal(closed, []string{"PLUGIN"}) {
			t.Errorf("opened %v, closed %v", opened, closed)
		}
		if n := len(r.api.shelves.byContent) - len(r.api.shelves.byID); n != 0 {
			t.Errorf("%d windows were not forgotten", n)
		}
	})
}

// TestInventoryOfWhoQuits: the own inventory closes behind every quit, also when a window has closed before it.
func TestInventoryOfWhoQuits(t *testing.T) {
	r := newRig(t)
	var heard []string
	r.host.On(event.KindPlayerQuit, func(event.Event) { heard = append(heard, "quit") })
	r.host.On(event.KindInventoryClose, func(e event.Event) {
		x := e.(*event.InventoryClose)
		v, err := r.api.Core().ViewInfo(x.P)
		top, _ := r.api.Core().InvInfo(v.Top)
		if err != nil || v.View != x.View {
			t.Errorf("while window %d closes: %+v, %v", x.View, v, err)
		}
		heard = append(heard, x.Reason+" "+top.Kind)
	})
	for _, x := range []struct {
		window bool
		want   []string
	}{{false, []string{"quit", "UNLOADED CRAFTING"}}, {true, []string{"DISCONNECT CHEST", "quit", "UNLOADED CRAFTING"}}} {
		heard = nil
		c := r.join("Steve")
		if x.window {
			r.do(func() {
				shop, _ := r.api.Core().InvCreate(27, noMenu, text.Plain("Shop"))
				if number, err := r.api.Core().ViewOpen(c.id, shop, text.Plain("Shop")); err != nil || number <= 0 {
					t.Errorf("open: %d, %v", number, err)
				}
			})
		}
		c.inbox.Closed(nil)
		r.leaves(c)
		r.do(func() {
			if !slices.Equal(heard, x.want) {
				t.Errorf("with a window %v plugins heard %q, want %q", x.window, heard, x.want)
			}
		})
	}
}

// TestWindowOfPlayer opens the 43 slots of a player in rows of nine.
func TestWindowOfPlayer(t *testing.T) {
	r := newRig(t)
	c, other := r.join("Steve"), r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		_ = core.PlayerSetInvItem(other.id, 0, r.stones(3))
		_ = core.PlayerSetInvItem(c.id, 0, r.stones(9))
		theirs, _ := core.EntityInventory(other.id, carried)
		if _, err := core.ViewOpen(c.id, theirs, text.Plain("")); err != nil {
			t.Fatal(err)
		}
		if v, _ := core.ViewInfo(c.id); v.Top != theirs {
			t.Errorf("above is %d, want %d", v.Top, theirs)
		}
		w := r.screen(c).Window()
		hotbar := len(w.Slots) - 9
		r.screen(c).Click(in.Click{Container: w.ID(), Slot: int16(hotbar)})
		r.screen(c).Click(in.Click{Container: w.ID(), Slot: 43})
		if got := w.Carried; got != r.stones(9) {
			t.Errorf("a slot that no player has took something, the cursor holds %v", got)
		}
	})
}

func (r *rig) screen(c *client) *container.Screen {
	return r.api.game.Screen(bodyOf(r.api.peers.find(c.id).Player))
}

func TestClicks(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var clicks []event.InventoryClick
	var drags []event.InventoryDrag
	deny := false
	r.host.On(event.KindInventoryClick, func(e event.Event) {
		x := e.(*event.InventoryClick)
		clicks = append(clicks, *x)
		if deny {
			x.Result = uint8(ResultDeny)
		}
	})
	r.host.On(event.KindInventoryDrag, func(e event.Event) {
		x := e.(*event.InventoryDrag)
		drags = append(drags, *x)
		x.Cursor = r.stones(1)
	})
	r.do(func() {
		core := r.api.Core()
		shop, _ := core.InvCreate(9, noMenu, text.Plain("Shop"))
		_ = core.InvSet(shop, 0, r.stones(10))
		number, _ := core.ViewOpen(c.id, shop, text.Plain("Shop"))
		screen := r.screen(c)
		for _, x := range []struct {
			m      in.Click
			click  Click
			action SlotAction
			hotbar int8
		}{
			{in.Click{Slot: 0}, ClickLeft, SlotActionPickupAll, -1}, {in.Click{Slot: 1, Button: 1}, ClickRight, SlotActionPlaceOne, -1},
			{in.Click{Slot: 2}, ClickLeft, SlotActionPlaceAll, -1}, {in.Click{Slot: 2, Mode: in.ClickMode(inventory.QuickMove)}, ClickShiftLeft, SlotActionMoveToOtherInventory, -1},
			{in.Click{Slot: 1, Button: 3, Mode: in.ClickMode(inventory.Swap)}, ClickNumberKey, SlotActionHotbarSwap, 3},
			{in.Click{Slot: 1, Button: 40, Mode: in.ClickMode(inventory.Swap)}, ClickSwapOffhand, SlotActionNothing, -1},
			{in.Click{Slot: 5, Mode: in.ClickMode(inventory.Throw)}, ClickDrop, SlotActionNothing, -1},
			{in.Click{Slot: -999}, ClickLeft, SlotActionNothing, -1},
		} {
			x.m.Container = number
			clicks = nil
			screen.Click(x.m)
			if len(clicks) != 1 {
				t.Errorf("%+v: %d events", x.m, len(clicks))
				continue
			}
			got := clicks[0]
			if got.P != c.id || got.View != number || got.Raw != x.m.Slot || Click(got.Click) != x.click || SlotAction(got.Action) != x.action || got.Hotbar != x.hotbar {
				t.Errorf("%+v: %v %v %+v", x.m, Click(got.Click), SlotAction(got.Action), got)
			}
		}
		_ = core.InvSet(shop, 0, r.stones(10))
		deny = true
		screen.Click(in.Click{Container: number, Slot: 0})
		if it, _ := core.InvGet(shop, 0); it != r.stones(10) {
			t.Errorf("a denied click took something: %v", it)
		}
		deny = false
		_ = core.ViewSetCursor(c.id, r.stones(8))
		drag := func(slot int16, button int8) {
			screen.Click(in.Click{Container: number, Slot: slot, Button: button, Mode: in.ClickMode(inventory.Drag)})
		}
		drag(-999, 0)
		drag(6, 1)
		drag(7, 1)
		drag(-999, 2)
		if len(drags) != 1 || !slices.Equal(drags[0].Slots, []int16{6, 7}) || drags[0].Old != r.stones(8) || Drag(drags[0].Kind_) != DragEven {
			t.Errorf("drags %+v", drags)
		}
		if it, _ := core.ViewCursor(c.id); it != r.stones(1) {
			t.Errorf("the cursor holds %v, not what the plugin put there", it)
		}
	})
}
