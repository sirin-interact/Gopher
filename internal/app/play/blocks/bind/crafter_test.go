package bind

import (
	"fmt"
	"maps"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestCrafterCrafts(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up, east := block.Next(at, geom.Up), block.Next(at, geom.East)
		pulse := func() {
			s.put(block.Next(at, geom.West), "redstone_block")
			s.ticks(5)
			s.shows(at, "crafting", "true")
			s.shows(at, "triggered", "true")
			if on, _ := s.blocks.EntityData(s.level, at).Int32("triggered"); on != 1 {
				t.Error("the crafter does not know of its signal")
			}
			s.marksChunk()
			s.put(block.Next(at, geom.West), "air")
			s.ticks(8)
			s.shows(at, "crafting", "false")
			s.shows(at, "triggered", "false")
		}
		s.put(at, "crafter[orientation=east_up]")
		s.put(east, "chest")
		s.click(at)
		w := s.screen.Window()
		if w.Kind != "minecraft:crafter_3x3" || len(w.Slots) != 46 {
			t.Fatalf("the window %q has %d slots", w.Kind, len(w.Slots))
		}
		s.put(block.Next(at, geom.West), "redstone_block")
		s.ticks(5)
		s.hears("SOUND_CRAFTER_FAIL 0")
		s.put(block.Next(at, geom.West), "air")
		for i := range int32(9) {
			s.screen.Toggle(in.ToggleSlot{Slot: i, Container: w.ID(), On: i == 0})
		}
		s.put(up, "hopper[facing=down]")
		s.fill(up, 0, "oak_log", 3)
		s.ticks(40)
		if s.held(at, 0) != 3 {
			t.Fatalf("the crafter holds %d logs", s.held(at, 0))
		}
		pulse()
		if s.held(at, 0) != 2 || s.held(east, 0) != 4 {
			t.Errorf("%d logs are left, the chest got %d planks", s.held(at, 0), s.held(east, 0))
		}
		s.hears()
		s.put(east, "air")
		pulse()
		if got := s.lying(); got["oak_planks"] != 4 || len(got) != 1 {
			t.Errorf("the crafter throws %v", got)
		}
		s.hears("SOUND_CRAFTER_CRAFT 0", fmt.Sprint("PARTICLES_SHOOT_WHITE_SMOKE ", int(geom.East)))
		s.clean()
		s.blocks.BreakAt(s.level, at, true, nil)
		if got := s.lying(); got["oak_log"] != 1 || got["crafter"] != 1 {
			t.Errorf("a broken crafter leaves %v", got)
		}
	})
}

// The ingredients that a broken crafter drops must not come out as the result as well.
func TestCrafterBreaksWhileItCrafts(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		s.put(block.Next(east, geom.Down), "stone")
		s.put(at, "crafter[orientation=up_north]")
		s.put(east, "comparator[facing=west]")
		s.fill(at, 0, "chest", 1)
		s.fill(at, 1, "tripwire_hook", 1)
		s.ticks(4)
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if s.name(at) == "minecraft:crafter" && s.held(at, 0) == 0 {
				s.blocks.BreakAt(s.level, at, false, nil)
			}
		})
		s.put(block.Next(at, geom.West), "redstone_block")
		s.ticks(8)
		if s.name(at) != "minecraft:air" {
			t.Fatal("the crafter was not broken")
		}
		if got := s.lying(); got["chest"] != 1 || got["tripwire_hook"] != 1 || got["trapped_chest"] != 0 {
			t.Errorf("a chest and a hook became %v", got)
		}
	})
}

// Everything a crafter makes is either in the container in front of it or on the ground.
func TestCrafterGivesEverythingAway(t *testing.T) {
	type items = map[string]int32
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east, west := block.Next(at, geom.East), block.Next(at, geom.West)
		forbidden := false
		s.bus.On(event.KindInventoryMoveItem, func(e event.Event) { e.(*event.InventoryMoveItem).Cancelled = forbidden })
		for what, c := range map[string]struct {
			from          string
			slots         []int
			planks        int32 // in the only slot of the chest that is not full, or 0 for an empty chest
			forbidden     bool
			chest, ground items
		}{
			"a nearly full chest": {"oak_log", []int{0}, 62, false, items{"oak_planks": 64}, items{"oak_planks": 2}},
			"leftovers":           {"honey_bottle", []int{0, 1, 3, 4}, 0, false, items{"honey_block": 1, "glass_bottle": 4}, items{}},
			"a forbidden move":    {"oak_log", []int{0}, 0, true, items{}, items{"oak_planks": 4}},
			"forbidden leftovers": {"honey_bottle", []int{0, 1, 3, 4}, 0, true, items{}, items{"honey_block": 1, "glass_bottle": 4}},
		} {
			s.put(at, "crafter[orientation=east_up]")
			s.put(east, "chest")
			for _, i := range c.slots {
				s.fill(at, i, c.from, 1)
			}
			if c.planks > 0 {
				for i := range 27 {
					s.fill(east, i, "stone", 64)
				}
				s.fill(east, 5, "oak_planks", c.planks)
			}
			forbidden = c.forbidden
			s.put(west, "redstone_block")
			s.ticks(5)
			chest := s.stored(east)
			delete(chest, "stone")
			if ground := s.lying(); !maps.Equal(chest, c.chest) || !maps.Equal(ground, c.ground) || len(s.stored(at)) != 0 {
				t.Errorf("%s: the chest got %v, %v lies there, the crafter keeps %v", what, chest, ground, s.stored(at))
			}
			for _, p := range []geom.BlockPos{at, east, west} {
				s.put(p, "air")
			}
			s.clean()
		}
	})
}

// Nobody is asked about a move out of a crafter that is gone.
func TestCrafterBreaksWhileItGivesAway(t *testing.T) {
	for _, after := range []string{"air", "chest", "crafter"} {
		eachWorkshop(t, func(t *testing.T, s *shop) {
			east, asked := block.Next(at, geom.East), 0
			s.put(at, "crafter[orientation=east_up]")
			s.put(east, "chest")
			for _, i := range []int{0, 1, 3, 4} {
				s.fill(at, i, "honey_bottle", 1)
			}
			s.bus.On(event.KindInventoryMoveItem, func(event.Event) {
				if asked++; asked == 1 {
					s.blocks.BreakAt(s.level, at, false, nil)
					s.put(at, after)
				}
			})
			s.put(block.Next(at, geom.West), "redstone_block")
			s.ticks(8)
			if s.name(at) != "minecraft:"+after || asked != 1 {
				t.Errorf("%d questions, the crafter is now %s", asked, s.name(at))
			}
			chest, ground := s.stored(east), s.lying()
			if chest["honey_block"] != 1 || ground["glass_bottle"] != 4 || len(chest) != 1 || len(ground) != 1 || len(s.stored(at)) != 0 {
				t.Errorf("the chest got %v, %v lies there, %s holds %v", chest, ground, after, s.stored(at))
			}
		})
	}
}

// A crafter also gives things to a vehicle, and to no other one than the plugins were asked about.
func TestCrafterFillsVehicles(t *testing.T) {
	type items = map[string]int32
	const nobody, refuse, wreck = 0, 1, 2 // what a plugin does when it is asked
	eachWorkshop(t, func(t *testing.T, s *shop) {
		does, asked := nobody, map[*entity.Entity]int32{}
		s.bus.On(event.KindInventoryMoveItem, func(e event.Event) {
			move := e.(*event.InventoryMoveItem)
			cart := s.level.Ents.ByID(entity.ID(-move.To))
			if cart == nil || move.From != int32(s.state("crafter[orientation=east_up,triggered=true]")) {
				t.Fatalf("something moves from %d to %d", move.From, move.To)
			}
			asked[cart] += move.It.Count
			if move.Cancelled = does == refuse; does == wreck && asked[cart] > 1 {
				s.ents.Vanish(cart)
			}
		})
		s.put(at, "crafter[orientation=east_up]")
		for _, c := range []struct {
			kind         string
			vehicles     int
			full         bool
			does         int
			cargo, falls items
		}{
			{"chest_minecart", 1, false, nobody, items{"honey_block": 1, "glass_bottle": 4}, items{}},
			{"hopper_minecart", 1, false, nobody, items{"honey_block": 1, "glass_bottle": 4}, items{}},
			{"oak_chest_boat", 1, false, nobody, items{"honey_block": 1, "glass_bottle": 4}, items{}},
			{"chest_minecart", 8, false, nobody, items{"honey_block": 1, "glass_bottle": 4}, items{}},
			{"hopper_minecart", 1, true, nobody, items{"glass_bottle": 64, "stone": 256}, items{"honey_block": 1, "glass_bottle": 2}},
			{"chest_minecart", 1, false, refuse, items{}, items{"honey_block": 1, "glass_bottle": 4}},
			{"chest_minecart", 1, false, wreck, items{}, items{"honey_block": 1, "glass_bottle": 4}},
		} {
			var carts []*entity.Entity
			for range c.vehicles {
				cart := s.ents.Launch(s.level, s.d.ID("minecraft:entity_type", key.MC(c.kind)), geom.Vec3{X: 2.7, Y: 1, Z: 2.5}, 0)
				if cart == nil {
					t.Fatalf("no room for a %s", c.kind)
				}
				carts = append(carts, cart)
			}
			if c.full {
				v := s.ents.Cargo(carts[0])
				v.Set(0, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:glass_bottle"), Count: 62})
				for i := 1; i < v.Len(); i++ {
					v.Set(i, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:stone"), Count: 64})
				}
			}
			does = c.does
			clear(asked)
			for _, i := range []int{0, 1, 3, 4} {
				s.fill(at, i, "honey_bottle", 1)
			}
			s.put(block.Next(at, geom.West), "redstone_block")
			s.ticks(5)
			cargo := items{}
			for _, cart := range carts {
				got := s.count(s.ents.Cargo(cart))
				var n int32
				for name, some := range got {
					n += some
					cargo[name] += some
				}
				if !c.full && c.does == nobody && n != asked[cart] {
					t.Errorf("a %s got %v, the plugins were asked about %d items", c.kind, got, asked[cart])
				}
			}
			if len(asked) == 0 {
				t.Errorf("no plugin was asked about a %s", c.kind)
			}
			if ground := s.lying(); !maps.Equal(cargo, c.cargo) || !maps.Equal(ground, c.falls) || len(s.stored(at)) != 0 {
				t.Errorf("%+v: the vehicles got %v, %v lies there, the crafter keeps %v", c, cargo, ground, s.stored(at))
			}
			does = nobody
			for _, cart := range carts {
				s.ents.Vanish(cart)
			}
			s.put(block.Next(at, geom.West), "air")
			s.ticks(5)
			s.clean()
		}
	})
}

func TestComposterTakesOneItemOfACraft(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up := block.Next(at, geom.Up)
		s.put(at, "composter")
		s.put(up, "crafter[orientation=down_north]")
		s.fill(up, 0, "hay_block", 1)
		s.put(block.Next(up, geom.West), "redstone_block")
		s.ticks(8)
		s.shows(at, "level", "1")
		if got := s.lying(); got["wheat"] != 8 || len(got) != 1 {
			t.Errorf("%v lies beside the composter", got)
		}
	})
}

// A composter that is gone takes nothing more.
func TestComposterBreaksWhileACrafterFillsIt(t *testing.T) {
	for _, after := range []string{"air", "chest"} {
		eachWorkshop(t, func(t *testing.T, s *shop) {
			up := block.Next(at, geom.Up)
			s.put(at, "composter")
			s.put(up, "crafter[orientation=down_north]")
			s.fill(up, 0, "hay_block", 1)
			s.bus.On(event.KindBlockPhysics, func(event.Event) {
				if now, _ := s.world.Get(at); now == s.state("composter[level=1]") {
					s.put(at, after)
				}
			})
			s.put(block.Next(up, geom.West), "redstone_block")
			s.ticks(8)
			if s.name(at) != "minecraft:"+after {
				t.Fatalf("the composter is now %s", s.name(at))
			}
			if n := s.lying()["wheat"] + s.stored(at)["wheat"]; n != 8 {
				t.Errorf("%d of 8 wheat are left after the composter became %s", n, after)
			}
		})
	}
}

func TestHopperKeepsWhatIsPushedIntoIt(t *testing.T) {
	for from, content := range map[string][]string{
		"crafter[orientation=east_up]": {"chest", "tripwire_hook"}, "dropper[facing=east]": {"stone"}, "hopper[facing=east]": {"stone"},
	} {
		eachWorkshop(t, func(t *testing.T, s *shop) {
			east := block.Next(at, geom.East)
			s.put(at, from)
			s.put(east, "hopper[facing=down]")
			s.put(block.Next(east, geom.Down), "chest")
			for i, name := range content {
				s.fill(at, i, name, 1)
			}
			if s.name(at) != "minecraft:hopper" {
				s.put(block.Next(at, geom.West), "redstone_block")
			}
			kept := 0
			for range 30 {
				if s.tick(); s.held(east, 0) == 1 {
					kept++
				}
			}
			if kept != 7 || s.held(block.Next(east, geom.Down), 0) != 1 {
				t.Errorf("an item from %s stays for %d ticks", from, kept)
			}
		})
	}
}

func TestCrafterDoesNotFeelTheBlockAbove(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(block.Next(block.Next(at, geom.Up), geom.East), "redstone_block")
		for kind, triggered := range map[string]string{"crafter": "false", "dispenser": "true"} {
			s.put(at, kind)
			s.put(block.Next(at, geom.West), "stone")
			s.shows(at, "triggered", triggered)
			s.put(block.Next(at, geom.West), "air")
		}
	})
}

func TestCrafterBesideOthers(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east, down := block.Next(at, geom.East), block.Next(at, geom.Down)
		s.put(block.Next(east, geom.Down), "stone")
		s.put(at, "crafter")
		s.put(east, "comparator[facing=west]")
		s.click(at)
		s.world.Column(at.Chunk()).Dirty = false
		s.screen.Toggle(in.ToggleSlot{Slot: 0, Container: s.screen.Window().ID()})
		if !s.world.Column(at.Chunk()).Dirty {
			t.Error("a slot that is turned off is not saved")
		}
		s.reload(at.Chunk())
		if s.ticks(4); s.signal(east) != 1 {
			t.Errorf("one slot that is off gives a signal of %d", s.signal(east))
		}
		s.fill(at, 1, "oak_log", 1)
		s.put(down, "hopper[facing=down]")
		if s.ticks(2); s.held(at, 1) != 0 || s.held(down, 0) != 1 {
			t.Error("the hopper below takes nothing out")
		}
	})
}

func TestCrafterReplacesAWire(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		s.put(block.Next(at, geom.West), "redstone_block")
		s.put(east, "comparator[facing=west]")
		s.put(at, "redstone_wire")
		if s.ticks(5); s.signal(east) != 15 {
			t.Fatalf("a wire gives a signal of %d", s.signal(east))
		}
		s.put(at, "crafter")
		if s.ticks(5); s.signal(east) != 0 {
			t.Errorf("an empty crafter gives a signal of %d", s.signal(east))
		}
		s.shows(at, "triggered", "true")
	})
}

func TestCrafterIsPlacedOnASignal(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up := block.Next(at, geom.Up)
		lamp := block.Next(up, geom.East)
		s.put(at, "redstone_torch")
		s.put(lamp, "redstone_lamp")
		s.hold("crafter")
		s.click(at)
		if s.name(up) != "minecraft:crafter" {
			t.Fatalf("%s is on the torch", s.name(up))
		}
		s.shows(up, "triggered", "true")
		s.shows(lamp, "lit", "true")
		s.fill(up, 0, "oak_log", 1)
		if s.ticks(5); s.lying()["oak_planks"] != 4 {
			t.Errorf("the crafter throws %v", s.lying())
		}
	})
}

// A command that puts a crafter beside a signal does not set it off, only the next change beside it does.
func TestCrafterFromACommandWaits(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(block.Next(at, geom.West), "redstone_block")
		s.put(at, "crafter[orientation=east_up]")
		s.fill(at, 0, "oak_log", 2)
		s.ticks(10)
		s.shows(at, "triggered", "false")
		if s.held(at, 0) != 2 {
			t.Error("a crafter works without a new signal")
		}
		s.put(block.Next(at, geom.South), "stone")
		s.shows(at, "triggered", "true")
		if s.ticks(5); s.held(at, 0) != 1 {
			t.Errorf("%d logs are left after the change beside it", s.held(at, 0))
		}
	})
}

// It shows the craft for 5 ticks, or only as long as the signal lasts.
func TestCraftsAreShown(t *testing.T) {
	const left = "crafting_ticks_remaining"
	eachWorkshop(t, func(t *testing.T, s *shop) {
		west := block.Next(at, geom.West)
		for lasts, want := range map[int]string{4: "1", 5: "11", 6: "111", 20: "11111"} {
			s.put(at, "crafter[orientation=east_up]")
			s.fill(at, 0, "oak_log", 1)
			s.put(west, "redstone_block")
			got, counted := "", 0
			for n := range 30 {
				if n == lasts {
					s.put(west, "air")
				}
				s.tick()
				now, _ := s.world.Get(at)
				if shown, _ := s.d.BlockOf(now).Value(now, "crafting"); shown == "true" {
					got += "1"
				}
				if n, _ := s.blocks.EntityData(s.level, at).Int32(left); n > 0 {
					counted++
				}
			}
			if got != want || counted != 5 {
				t.Errorf("a signal of %d ticks: shown in %q, counted for %d ticks", lasts, got, counted)
			}
			s.put(at, "air")
		}
		s.put(at, "crafter[crafting=true]")
		s.ticks(10)
		s.shows(at, "crafting", "true")
		s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at).Put(left, int32(100)))
		s.ticks(99)
		s.shows(at, "crafting", "true")
		s.tick()
		s.shows(at, "crafting", "false")
	})
}
