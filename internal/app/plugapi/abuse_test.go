package plugapi

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// others counts the entities of a world that are no players.
func (r *rig) others(w int) (n int) {
	r.levels[w].Ents.InBox(geom.AABB(everywhere), func(e *entity.Entity) bool {
		if _, player := e.Logic.(*entities.Player); !player {
			n++
		}
		return true
	})
	return n
}

// arrivals are the ways in which something appears, each with the event that lets plugins look at it before.
func arrivals(r *rig, c *client) map[event.Kind]func() {
	return map[event.Kind]func(){
		event.KindItemSpawn:      func() { _, _ = r.api.Core().WorldDropItem(r.here(4, 1, 4), r.stones(3), false) },
		event.KindPlayerDropItem: func() { r.entities.Throw(r.people[entity.ID(c.id)].body, r.stones(3)) },
		event.KindCreatureSpawn: func() {
			_, _ = r.api.Core().WorldSpawn(r.here(4, 1, 4), r.typeOf("cow"), nil, "CUSTOM")
		},
	}
}

func arriving(e event.Event) int32 {
	switch x := e.(type) {
	case *event.ItemSpawn:
		return x.ID
	case *event.PlayerDropItem:
		return x.ID
	}
	return e.(*event.CreatureSpawn).Info.ID
}

func TestRemovedInsideItsEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		for kind, arrive := range arrivals(r, c) {
			r.host.gone = nil
			r.host.On(kind, func(e event.Event) {
				if err := r.api.Core().EntityRemove(arriving(e)); err != nil {
					t.Error(err)
				}
			})
			arrive()
			if n := r.others(0); n != 0 {
				t.Errorf("event %d: %d entities appeared after a plugin had removed them", kind, n)
			}
			if len(r.host.gone) != 1 {
				t.Errorf("event %d: the plugins heard %+v", kind, r.host.gone)
			}
			r.host.On(kind, func(event.Event) {})
		}
	})
}

// TestItemTakenInsideItsEvent checks that the thrower does not get back what a plugin has taken.
func TestItemTakenInsideItsEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.host.On(event.KindPlayerDropItem, func(e event.Event) { _ = r.api.Core().EntityRemove(arriving(e)) })
	r.do(func() {
		if !r.entities.Throw(r.people[entity.ID(c.id)].body, r.stones(3)) {
			t.Error("the item goes back to the player")
		}
	})
}

func TestAddedInsideItsEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		for kind, arrive := range arrivals(r, c) {
			before, once := r.others(0), false
			r.host.On(kind, func(e event.Event) {
				if !once {
					once = true
					_, _ = r.api.Core().WorldAdd(arriving(e), "CUSTOM")
				}
			})
			arrive()
			if n := r.others(0) - before; n != 1 {
				t.Errorf("event %d: %d entities appeared", kind, n)
			}
			r.host.On(kind, func(event.Event) {})
		}
	})
}

func TestTeleportedInsideItsEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		for kind, arrive := range arrivals(r, c) {
			for w := range int32(2) {
				before := r.others(0) + r.others(1)
				r.host.On(kind, func(e event.Event) {
					_, _ = r.api.Core().EntityTeleport(arriving(e), Loc{W: w, X: 9, Y: 2, Z: 9}, "PLUGIN", 0)
				})
				arrive()
				if n := r.others(0) + r.others(1) - before; n != 1 {
					t.Errorf("event %d to world %d: one entity became %d", kind, w, n)
				}
				r.host.On(kind, func(event.Event) {})
			}
		}
	})
}

func TestMadeEntityGoesToAnotherWorld(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		id, _ := core.WorldMake(r.here(3, 1, 3), r.typeOf("cow"), nil)
		if ok, err := core.EntityTeleport(id, Loc{W: 1, X: 5, Y: 2, Z: 5}, "PLUGIN", 0); !ok || err != nil {
			t.Errorf("teleport: %v, %v", ok, err)
		}
		if n := r.others(0) + r.others(1); n != 0 {
			t.Errorf("%d entities before it was added", n)
		}
		if ok, err := core.WorldAdd(id, "CUSTOM"); !ok || err != nil {
			t.Errorf("add: %v, %v", ok, err)
		}
		if at, err := core.EntityLoc(id); err != nil || at.W != 1 || at.X != 5 || r.others(0) != 0 || r.others(1) != 1 {
			t.Errorf("it is at %+v, %v", at, err)
		}
	})
}

func TestTwoWithTheSameIdentity(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		form := nbt.NewCompound().Put("UUID", []int32{1, 2, 3, 4})
		if _, err := core.WorldSpawn(r.here(3, 1, 3), r.typeOf("cow"), form, "CUSTOM"); err != nil {
			t.Fatal(err)
		}
		id, _ := core.WorldMake(r.here(3, 1, 3), r.typeOf("cow"), form)
		_, err := core.WorldAdd(id, "CUSTOM")
		r.wantErr("a second cow with the same UUID", err, ErrState)
		if _, err = core.EntityInfo(id); err != ErrGone || len(r.host.gone) != 1 || r.host.gone[0].id != id {
			t.Errorf("%v, the plugins heard %+v", err, r.host.gone)
		}
	})
}

func TestSpawnWhereNothingIsLoaded(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		far := r.here(35*16, 1, 1)
		made, _ := core.WorldMake(r.here(37*16, 1, 1), r.typeOf("cow"), nil)
		_, _ = core.WorldAdd(made, "CUSTOM")
		_, _ = core.WorldSpawn(far, r.typeOf("cow"), nil, "CUSTOM")
		far.X += 16
		_, _ = core.WorldDropItem(far, r.stones(1), false)
		for _, x := range []int32{35, 36, 37} {
			if ok, _ := core.WorldLoaded(0, x, 0); !ok || len(r.levels[0].Ents.InChunk(geom.ChunkPos{X: x})) != 1 {
				t.Errorf("chunk %d is loaded: %v, and nobody would ever save what is in it", x, ok)
			}
		}
	})
}

// TestWindowOverSomebodyWhoLeaves checks that nothing can be taken from an inventory that was saved with its owner.
func TestWindowOverSomebodyWhoLeaves(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	var w *container.Window
	r.do(func() {
		core := r.api.Core()
		_ = core.PlayerSetInvItem(b.id, 0, r.stones(9))
		theirs, _ := core.EntityInventory(b.id, carried)
		if v, err := core.ViewOpen(a.id, theirs, text.Plain("")); v <= 0 || err != nil {
			t.Fatalf("open: %d, %v", v, err)
		}
		w = r.screen(a).Window()
		_ = core.PlayerKick(b.id, text.Plain("bye"))
	})
	r.leaves(b)
	r.do(func() {
		core := r.api.Core()
		r.screen(a).Click(in.Click{Container: w.ID(), Slot: 0, Mode: in.ClickMode(inventory.QuickMove)})
		if all, _ := core.PlayerInvAll(a.id); slices.ContainsFunc(all, func(s item.Stack) bool { return !s.Empty() }) {
			t.Errorf("Steve has %v, which Alex still has as well", all)
		}
		if r.screen(a).Window() == w {
			t.Error("the window is still open")
		}
		if len(r.api.shelves.byID) != 0 || len(r.api.shelves.byContent) != 0 || len(r.api.shelves.byHolder) != 0 {
			t.Errorf("inventories %+v, %+v are left", r.api.shelves.byID, r.api.shelves.byContent)
		}
	})
}

func TestWindowOverAChestThatIsUnloaded(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	at := geom.BlockPos{X: 33 << 4, Y: 1}
	r.do(func() {
		core := r.api.Core()
		r.blocks.chests[at] = []*inventory.Inventory{inventory.New(r.items, 27)}
		r.blocks.chests[at][0].Set(0, r.stones(9))
		chest, err := core.BlockInventory(0, at, true)
		if err != nil {
			t.Fatal(err)
		}
		if v, err := core.ViewOpen(c.id, chest, text.Plain("")); v <= 0 || err != nil {
			t.Fatalf("open: %d, %v", v, err)
		}
	})
	r.ticks(2)
	r.do(func() {
		if r.screen(c).Window().ID() == 0 {
			t.Error("the window over a loaded chest is closed")
		}
		if ok, _ := r.api.Core().WorldChunk(0, 33, 0, false); !ok {
			t.Error("the chunk stays")
		}
	})
	r.heard("the unload", func() bool { return r.levels[0].Blocks.Column(at.Chunk()) == nil })
	r.do(func() {
		screen := r.screen(c)
		screen.Click(in.Click{Container: screen.Window().ID(), Slot: 0, Mode: in.ClickMode(inventory.QuickMove)})
		if all, _ := r.api.Core().PlayerInvAll(c.id); slices.ContainsFunc(all, func(s item.Stack) bool { return !s.Empty() }) {
			t.Errorf("Steve has %v from a chest that was saved", all)
		}
	})
}

func TestOwnInventoryInAWindow(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		own, _ := core.EntityInventory(c.id, carried)
		if v, err := core.ViewOpen(c.id, own, text.Plain("")); v != noView || err != nil {
			t.Errorf("open: %d, %v", v, err)
		}
		if v, err := core.ViewInfo(c.id); err != nil || v.View != 0 || v.Top == noShelf {
			t.Errorf("view %+v, %v", v, err)
		}
	})
}

func TestNothingIsLeftOfAPlayer(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		_, _ = core.ViewInfo(c.id)
		_, _ = core.EntityInventory(c.id, carried)
		_, _ = core.EntityInventory(c.id, enderChest)
		_ = core.PlayerKick(c.id, text.Plain("bye"))
	})
	r.leaves(c)
	r.do(func() {
		if n, k := len(r.api.shelves.byID), len(r.api.shelves.byContent); n != 0 || k != 0 {
			t.Errorf("%d inventories and %d windows are left", n, k)
		}
	})
}

// TestWindowOfAnEnderChest looks into it before any plugin has asked for its inventory.
func TestWindowOfAnEnderChest(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		w, err := r.screen(c).Chest(container.Station{At: &geom.BlockPos{X: 4, Y: 1, Z: 4}}, r.people[entity.ID(c.id)].body.Ender.(*inventory.Inventory))
		if err != nil || !r.screen(c).Open(w, text.Plain("")) {
			t.Fatalf("no window: %v", err)
		}
		v, _ := core.ViewInfo(c.id)
		if info, err := core.InvInfo(v.Top); err != nil || info.Kind != "ENDER_CHEST" || info.Holder != c.id {
			t.Errorf("plugins see %+v, %v", info, err)
		}
		if own, err := core.EntityInventory(c.id, enderChest); own != v.Top || err != nil {
			t.Errorf("the inventory %d is %d for plugins, %v", v.Top, own, err)
		}
	})
}

func TestGridOfSomebodyElse(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		if !r.screen(b).Open(r.screen(b).CraftingTable(container.Station{}), text.Plain("")) {
			t.Fatal("no window")
		}
		v, _ := core.ViewInfo(b.id)
		_, err := core.ViewOpen(a.id, v.Top, text.Plain(""))
		r.wantErr("the grid of somebody else", err, ErrState)
	})
}

func TestShulkerBoxStaysOutOfAnother(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		id, err := core.InvCreate(27, int32(r.data.ID(menuRegistry, "minecraft:shulker_box")), text.Plain(""))
		if err != nil {
			t.Fatal(err)
		}
		if v, err := core.ViewOpen(c.id, id, text.Plain("")); v <= 0 || err != nil {
			t.Fatalf("open: %d, %v", v, err)
		}
		if w := r.screen(c).Window(); w.Slots[0].Accept == nil || w.Kind != "minecraft:shulker_box" {
			t.Errorf("a %s takes everything", w.Kind)
		}
	})
}

func TestInventorySizes(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		_, err := core.InvCreate(math.MaxInt32, noMenu, text.Plain(""))
		r.wantErr("an endless inventory", err, ErrArgument)
		// This is what the API asks for when a plugin wants an inventory like that of a player.
		id, err := core.InvCreate(43, int32(r.data.ID(menuRegistry, "minecraft:generic_9x4")), text.Plain(""))
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := core.InvInfo(id); info.Kind != "PLAYER" || info.Size != 43 {
			t.Errorf("info %+v", info)
		}
		if v, err := core.ViewOpen(c.id, id, text.Plain("")); v <= 0 || err != nil {
			t.Errorf("open: %d, %v", v, err)
		}
	})
}

func TestManyInventories(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		for range 5000 {
			id, err := core.InvCreate(54, noMenu, text.Plain("Shop"))
			if err != nil {
				t.Fatal(err)
			}
			if v, err := core.ViewOpen(c.id, id, text.Plain("Shop")); v <= 0 || err != nil {
				t.Fatalf("open: %d, %v", v, err)
			}
			_, _ = core.ViewInfo(c.id)
			_ = core.InvFree(id)
		}
		_ = core.ViewClose(c.id, "PLUGIN")
		if n, k := len(r.api.shelves.byID), len(r.api.shelves.byContent); n != 0 || k != 0 {
			t.Errorf("%d inventories and %d windows are left", n, k)
		}
	})
}

func TestPlacesFarUpAndDown(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		stone := r.state("minecraft:stone")
		for _, y := range []int32{math.MinInt32, math.MinInt32 + 15, -17, 48, math.MaxInt32 - 20, math.MaxInt32} {
			p := geom.BlockPos{X: 1, Y: y, Z: 1}
			if s, err := core.BlockGet(0, p); s != 0 || err != nil {
				t.Errorf("block at %d: %d, %v", y, s, err)
			}
			if v, err := core.BlockView(0, p); v != (BlockView{}) || err != nil {
				t.Errorf("view at %d: %+v, %v", y, v, err)
			}
			if err := core.BlockSetBiome(0, p, 1); err != nil {
				t.Errorf("biome at %d: %v", y, err)
			}
			if _, err := core.BlockSet(0, p, stone, true); err != nil {
				t.Errorf("change at %d: %v", y, err)
			}
			if b, err := core.BlockSection(0, 0, y, 0); len(b) != stateBytes || b[0] != 0 || err != nil {
				t.Errorf("section %d: %d bytes, %v", y, len(b), err)
			}
		}
	})
}

// TestSpeeds has the numbers of the API, which are twice those of the game.
func TestSpeeds(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		fly, walk := float32(0.05), float32(0.1)
		for _, change := range []func() error{
			func() error { return nil },
			func() error { return core.PlayerFly(c.id, true, false, 0.1, 0.2) },
			func() error { return core.EntitySetNumber(c.id, uint16(NumFlySpeed), float64(float32(0.1))) },
			func() error { return core.EntitySetNumber(c.id, uint16(NumWalkSpeed), float64(float32(0.2))) },
		} {
			if err := change(); err != nil {
				t.Error(err)
			}
			f, _ := core.EntityGetNumber(c.id, uint16(NumFlySpeed))
			w, _ := core.EntityGetNumber(c.id, uint16(NumWalkSpeed))
			if a := r.people[entity.ID(c.id)].body.Abilities; float32(f) != 0.1 || float32(w) != 0.2 || a.FlySpeed != fly || a.WalkSpeed != walk {
				t.Errorf("speeds %v and %v, the game has %+v", f, w, a)
			}
		}
		pace := int32(r.data.ID("minecraft:attribute", "minecraft:movement_speed"))
		_ = core.EntitySetAttribute(c.id, pace, 0.7)
		_ = core.PlayerFly(c.id, true, true, 0.1, 0.2)
		if s, _ := core.EntityAttribute(c.id, pace); s.Base != 0.7 {
			t.Errorf("flying changed the pace to %v", s.Base)
		}
		_ = core.PlayerFly(c.id, true, true, 0.1, 0.5)
		if s, _ := core.EntityAttribute(c.id, pace); s.Base != 0.25 {
			t.Errorf("the pace is %v", s.Base)
		}
	})
}

func TestSprintingWithoutAnEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	speed := int32(r.data.ID("minecraft:attribute", "minecraft:movement_speed"))
	r.do(func() {
		core := r.api.Core()
		depth := 0
		r.host.On(event.KindPlayerToggle, func(event.Event) {
			if depth++; depth < 10 {
				_ = core.EntitySetFlags(c.id, 1<<FlagSprinting, 1<<FlagSprinting)
			}
		})
		slow, _ := core.EntityAttribute(c.id, speed)
		if err := core.EntitySetFlags(c.id, 1<<FlagSprinting, 1<<FlagSprinting); err != nil {
			t.Error(err)
		}
		if fast, _ := core.EntityAttribute(c.id, speed); depth != 0 || fast.Value <= slow.Value {
			t.Errorf("%d events, speed %v after %v", depth, fast.Value, slow.Value)
		}
	})
}

// TestTeleportsStopWhoeverMoves unless the plugin wants it to go on.
func TestTeleportsStopWhoeverMoves(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		speed := geom.Vec3{X: 0.1, Y: 0.4, Z: 0.2}
		for _, x := range []struct {
			flags uint32
			want  geom.Vec3
		}{
			{0, geom.Vec3{}}, {1 << KeepVelocityY, geom.Vec3{Y: 0.4}}, {1<<KeepVelocityX | 1<<KeepVelocityY | 1<<KeepVelocityZ, speed},
		} {
			for w := range int32(2) {
				cow := r.spawnCow(r.here(3, 9, 3))
				for what, id := range map[string]int32{"cow": cow, "player": c.id} {
					if err := errors.Join(core.EntityVelocity(id, speed), core.EntitySetNumber(id, uint16(NumFallen), 7)); err != nil {
						t.Fatal(err)
					}
					ok, err := core.EntityTeleport(id, Loc{W: w, X: 5, Y: 9, Z: 5}, "PLUGIN", x.flags)
					if id == cow && w > 0 {
						id = r.host.gone[len(r.host.gone)-1].last.ID
					}
					info, err2 := core.EntityInfo(id)
					if fallen, err3 := core.EntityGetNumber(id, uint16(NumFallen)); !ok || errors.Join(err, err2, err3) != nil || info.Vel != x.want || fallen != 7 {
						t.Errorf("a %s goes to world %d with the flags %#x: %v, %v, its speed is %+v, want %+v, and it has fallen %v", what, w, x.flags, ok, errors.Join(err, err2, err3), info.Vel, x.want, fallen)
					}
				}
				_, _ = core.EntityTeleport(c.id, r.here(8, 1, 8), "PLUGIN", 0)
			}
		}
	})
}

func TestTeleportKeeps(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var flags []uint32
	r.host.On(event.KindPlayerTeleport, func(e event.Event) { flags = append(flags, e.(*event.PlayerTeleport).Flags) })
	r.do(func() {
		core := r.api.Core()
		const speed = 1<<KeepVelocityX | 1<<KeepVelocityY | 1<<KeepVelocityZ | 1<<KeepTurnVelocity
		if _, err := core.EntityTeleport(c.id, r.here(9, 1, 9), "PLUGIN", speed); err != nil || !slices.Equal(flags, []uint32{speed}) {
			t.Errorf("flags %#x, %v", flags, err)
		}
		if m := last[*out.Position](c); m.Relative != speed {
			t.Errorf("the client gets the flags %#x", m.Relative)
		}
		boat, rider := r.spawnCow(r.here(3, 1, 3)), r.spawnCow(r.here(3, 1, 3))
		riding := func() bool { list, _ := core.EntityRiders(boat); return slices.Equal(list, []int32{rider}) }
		_, _ = core.EntityRide(boat, rider, true)
		for _, flags := range []uint32{0, 1 << KeepPassengers} {
			if ok, _ := core.EntityTeleport(boat, r.here(5, 1, 5), "PLUGIN", flags); !ok || !riding() {
				t.Errorf("the rider fell off with the flags %#x", flags)
			}
		}
		if ok, _ := core.EntityTeleport(rider, r.here(5, 1, 5), "PLUGIN", 1<<KeepVehicle); !ok || !riding() {
			t.Error("the rider left a vehicle in which it should stay")
		}
		if ok, _ := core.EntityTeleport(rider, r.here(5, 1, 5), "PLUGIN", 0); !ok || riding() {
			t.Error("the rider is still there")
		}
		_, _ = core.EntityRide(boat, rider, true)
		if ok, _ := core.EntityTeleport(boat, Loc{W: 1, X: 5, Y: 1, Z: 5}, "PLUGIN", 0); !ok {
			t.Error("a vehicle does not go to another world with somebody in it")
		}
		var there []int32
		for e := range r.levels[1].Ents.(*entity.Index).All() {
			for _, id := range e.Riders {
				there = append(there, int32(e.ID), int32(id))
			}
		}
		if len(there) != 2 {
			t.Errorf("vehicles and riders in the other world: %v", there)
			return
		}
		if riders, err := core.EntityRiders(there[0]); err != nil || !slices.Equal(riders, there[1:]) {
			t.Errorf("there %v ride: %v, %v", there, riders, err)
		}

		cow := r.spawnCow(r.here(3, 1, 3))
		_, _ = core.EntityRide(c.id, cow, true)
		if ok, _ := core.EntityTeleport(c.id, Loc{W: 1, X: 5, Y: 1, Z: 5}, "PLUGIN", 0); ok {
			t.Error("a player went to another world with somebody on it")
		}
		if ok, _ := core.EntityTeleport(c.id, r.here(7, 1, 7), "PLUGIN", 0); !ok {
			t.Error("a player does not go anywhere with somebody on it")
		}
		if list, _ := core.EntityRiders(c.id); !slices.Equal(list, []int32{cow}) {
			t.Errorf("the player carries %v", list)
		}
	})
}

// TestTurnsAreNoTeleports: nobody hears of Entity.setRotation, and the riders look on as before.
func TestTurnsAreNoTeleports(t *testing.T) {
	r := newRig(t)
	sent := 0
	r.host.On(event.KindEntityPortal, func(event.Event) { sent++ })
	r.do(func() {
		core := r.api.Core()
		cart, rider := r.spawnCow(r.here(3, 1, 3)), r.spawnCow(r.here(3, 1, 3))
		_, _ = core.EntityRide(cart, rider, true)
		_ = core.EntitySetFlags(rider, 1<<FlagNoAi, 1<<FlagNoAi)
		turn := func(id int32, yaw float32) {
			t.Helper()
			to, _ := core.EntityLoc(id)
			to.Yaw, to.Pitch = yaw, 10
			ok, err := core.EntityTeleport(id, to, "PLUGIN", justTurns)
			if at, _ := core.EntityLoc(id); !ok || err != nil || at != to {
				t.Errorf("it is at %+v, want %+v: %v, %v", at, to, ok, err)
			}
		}
		turn(rider, 20)
		turn(cart, 90)
		if at, _ := core.EntityLoc(rider); at.Yaw != 20 {
			t.Errorf("the rider looks to %v", at.Yaw)
		}
		if list, _ := core.EntityRiders(cart); !slices.Equal(list, []int32{rider}) || sent != 0 {
			t.Errorf("riders %v, %d teleports", list, sent)
		}
	})
}

func TestTeleportClosesTheWindow(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		shop, _ := core.InvCreate(9, noMenu, text.Plain(""))
		_, _ = core.ViewOpen(c.id, shop, text.Plain(""))
		if _, err := core.EntityTeleport(c.id, r.here(9, 1, 9), "PLUGIN", 1<<KeepView); err != nil || r.screen(c).Window().ID() == 0 {
			t.Errorf("the window should stay open: %v", err)
		}
		if _, err := core.EntityTeleport(c.id, r.here(10, 1, 9), "PLUGIN", 0); err != nil || r.screen(c).Window().ID() != 0 {
			t.Errorf("the window is still open: %v", err)
		}
	})
}

func TestNumbersThatDoNotFit(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		_ = core.EntitySetNumber(c.id, uint16(NumFrozen), 20)
		r.wantErr("less than no ice", core.EntitySetNumber(c.id, uint16(NumFrozen), -1), ErrArgument)
		if v, _ := core.EntityGetNumber(c.id, uint16(NumFrozen)); v != 20 {
			t.Errorf("a refused number changed the old one to %v", v)
		}
		cow := r.spawnCow(r.here(3, 1, 3))
		if err := core.EntitySetNumber(cow, uint16(NumFlags), 1<<FlagGlowing); err != nil {
			t.Error(err)
		}
		if info, _ := core.EntityInfo(cow); info.Flags>>FlagGlowing&1 == 0 {
			t.Errorf("flags %#x", info.Flags)
		}
		seconds, changes := float32(0), false
		r.host.On(event.KindEntityCombust, func(e event.Event) {
			if changes {
				e.(*event.EntityCombust).Seconds = seconds
			}
		})
		burning := func() int32 {
			ticks := int32(301)
			r.api.Beings().Burning(r.people[entity.ID(c.id)].body.Entity, &ticks, entities.Spark{})
			return ticks
		}
		if ticks := burning(); ticks != 301 {
			t.Errorf("a handler that does nothing makes 301 ticks %d", ticks)
		}
		changes = true
		for _, x := range []struct {
			seconds float32
			ticks   int32
		}{{5, 100}, {float32(math.Inf(1)), math.MaxInt32}, {math.MaxInt32, math.MaxInt32}, {-3, -60}, {float32(math.NaN()), 0}} {
			seconds = x.seconds
			if ticks := burning(); ticks != x.ticks {
				t.Errorf("%v seconds are %d ticks, want %d", x.seconds, ticks, x.ticks)
			}
		}
		if err := core.WorldSetBorder(0, Border{Size: 10, Target: 10, WarnTime: math.MaxInt32}); err != nil || r.ether.border.WarnTicks <= 0 {
			t.Errorf("a long warning became %d ticks, %v", r.ether.border.WarnTicks, err)
		}
	})
}

func TestBrokenTree(t *testing.T) {
	r := newRig(t)
	for _, tree := range [][]Node{
		{{Children: []int32{7}, Redirect: -1}},
		{{Children: []int32{-1}, Redirect: -1}},
		{{Children: []int32{1}, Redirect: -1}, {Kind: 1, Name: "a", Redirect: 9}},
	} {
		r.host.tree = func(int32) []Node { return tree }
		c := r.join("Steve")
		if m := last[*out.Commands](c); len(m.Nodes) < 3 {
			t.Errorf("%+v became %+v", tree, m)
		}
		c.inbox.Closed(nil)
		r.heard("the quit", func() bool { return r.sessions.Online() == 0 })
	}
}

// TestGoneWhileTheTickEnds removes an entity in the last event of a tick.
func TestGoneWhileTheTickEnds(t *testing.T) {
	r := newRig(t)
	r.host.tree = pluginTree
	c := r.join("Steve")
	var cow int32
	r.do(func() {
		cow = r.spawnCow(r.here(3, 1, 3))
		r.host.On(event.KindPlayerCommandSend, func(event.Event) { _ = r.api.Core().EntityRemove(cow) })
		_ = r.api.Core().PlayerSendCommands(c.id)
	})
	r.ticks(2)
	r.do(func() {
		if g := r.host.gone; len(g) != 1 || g[0].id != cow {
			t.Errorf("the plugins heard %+v", g)
		}
	})
}

func TestRefusedCompletion(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	r.host.On(event.KindAsyncTabComplete, func(e event.Event) {
		x := e.(*event.AsyncTabComplete)
		x.List, x.Cancelled = []string{"secret"}, true
	})
	var words session.Completion
	if err := r.api.Sessions().Completing(r.Context(), r.sessions.Players()[0], "/a ", &words); err != nil || len(words.List) != 0 || !words.Done {
		t.Errorf("Steve gets %+v, %v", words, err)
	}
}

// TestLongLine lets a plugin say more than clients can read from another player.
func TestLongLine(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	line := strings.Repeat("a", 300)
	r.do(func() {
		if err := r.api.Core().PlayerChat(a.id, line); err != nil {
			t.Error(err)
		}
	})
	r.until("the line", func() bool {
		return count[*out.PlayerChat](b) > 0 || count[*out.DisguisedChat](b) > 0 && last[*out.DisguisedChat](b).Text == text.Plain(line)
	})
	if n := count[*out.PlayerChat](b); n != 0 {
		t.Error("the line came in a form that is not made for it")
	}
}

func TestQualifiedField(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		if err := core.EntitySetMeta(cow, "Cow.DATA_VARIANT_ID", "minecraft:warm"); err != nil {
			t.Error(err)
		}
		if v, _ := core.EntityMeta(cow, "DATA_VARIANT_ID"); v != "minecraft:warm" {
			t.Errorf("variant %v", v)
		}
		if err := core.EntitySetMeta(cow, "Paper.SpawnReason", "CUSTOM"); err != nil {
			t.Error(err)
		}
		if v, _ := core.EntityMeta(cow, "Paper.SpawnReason"); v != "CUSTOM" {
			t.Errorf("reason %v", v)
		}
	})
}

func TestExperienceAfterADeath(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.host.On(event.KindPlayerDeath, func(e event.Event) { e.(*event.PlayerDeath).NewXP = 20 })
	r.do(func() {
		core := r.api.Core()
		_ = core.PlayerLevel(c.id, 30, 0.5, 1395)
		_ = core.EntitySetNumber(c.id, uint16(NumHealth), 0)
		body := r.people[entity.ID(c.id)].body
		if _, ok := r.entities.Respawn(body, r.homeOf()); !ok || body.XP.Total != 20 || body.XP.Level != 2 {
			t.Errorf("experience %+v", body.XP)
		}
	})
}

func TestRayGoesThroughPlants(t *testing.T) {
	r := newRig(t)
	plant := r.state("minecraft:stone")
	r.data.States[plant].Collision = 0
	r.do(func() {
		core := r.api.Core()
		_, _ = core.BlockSet(0, geom.BlockPos{X: 3, Y: 0, Z: 3}, plant, false)
		for passable, found := range map[bool]bool{false: true, true: false} {
			if hit, err := core.WorldRayTrace(r.here(3.5, 5, 3.5), geom.Vec3{Y: -1}, 5.5, 0, passable, false); err != nil || (hit != nil) != found {
				t.Errorf("passable %v: hit %+v, %v", passable, hit, err)
			}
		}
	})
}

// TestPromisesOfAnotherHost finishes a load after the plugin host that asked for it is gone.
func TestPromisesOfAnotherHost(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		_ = r.api.Core().WorldChunkAsync(0, 21, 21, true, 1)
		_ = r.api.Core().EntityTeleportAsync(4711, r.here(1, 1, 1), "PLUGIN", 0, 2)
		r.api.Reset()
		_ = r.api.Core().WorldChunkAsync(0, 22, 22, true, 3)
	})
	r.heard("the chunk", func() bool { return r.host.done[3] })
	r.do(func() {
		if len(r.host.done) != 1 {
			t.Errorf("the new host heard %v", r.host.done)
		}
	})
}

// TestMessageBeforeTheLogin sends something from a plugin thread while the login of the player has not left the server yet.
func TestMessageBeforeTheLogin(t *testing.T) {
	r := newRig(t)
	var injected int32
	r.host.On(event.KindPlayerJoin, func(e event.Event) {
		id, done := e.(*event.PlayerJoin).P, make(chan struct{})
		go func() {
			defer close(done)
			if err := r.api.Async().PlayerMessage(id, text.Plain("welcome"), false); err != nil {
				t.Error(err)
			}
		}()
		<-done
		injected = r.sessions.Of(entity.ID(id)).Link().(*fake.Link).Injected.Load()
	})
	c := r.join("Steve")
	if injected != 0 {
		t.Error("the message overtakes the login")
	}
	welcomed := func() bool {
		return slices.ContainsFunc(c.read(), func(m out.Message) bool { s, ok := m.(*out.SystemChat); return ok && s.Text == text.Plain("welcome") })
	}
	r.until("the message", welcomed)
	c.forget()
	r.ticks(1)
	if err := r.api.Async().PlayerMessage(c.id, text.Plain("welcome"), false); err != nil || c.link.Injected.Load() != 1 || !welcomed() {
		t.Errorf("a later message waits: %v", err)
	}
}

func TestBothMeetings(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var heard []bool
	refuse := false
	r.host.On(event.KindPlayerInteractEntity, func(e event.Event) {
		x := e.(*event.PlayerInteractEntity)
		heard = append(heard, x.Precise)
		x.Cancelled = refuse && !x.Precise
	})
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		cow, _ := r.api.entity(r.spawnCow(r.here(3, 1, 3)))
		if ok := r.api.Meeting(p, cow, in.Interact{At: geom.Vec3{Y: 1}}); !ok || !slices.Equal(heard, []bool{true, false}) {
			t.Errorf("events %v, %v", heard, ok)
		}
		if refuse = true; r.api.Meeting(p, cow, in.Interact{At: geom.Vec3{Y: 1}}) {
			t.Error("a refused meeting takes place")
		}
	})
}

func TestHandOfPlayer(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		for _, left := range []bool{false, true, false} {
			r.entities.SetLook(p, 0, left)
			if info, _ := r.api.Core().EntityInfo(c.id); info.Flags>>FlagLeftHanded&1 != 0 != left {
				t.Errorf("left handed: %v, flags %#x", left, info.Flags)
			}
		}
	})
}
