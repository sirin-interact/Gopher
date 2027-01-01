package bind

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var (
	machineEvents = strings.Fields("SOUND_PLAY_JUKEBOX_SONG SOUND_STOP_JUKEBOX_SONG SOUND_PAGE_TURN SOUND_CRAFTER_CRAFT SOUND_CRAFTER_FAIL PARTICLES_SHOOT_WHITE_SMOKE")
	machineSounds = []string{"item.book.put", "ui.cartography_table.take_result"}
)

// hears checks what the machines played since the last call: level events with their data, and sounds.
func (s *shop) hears(want ...string) {
	s.t.Helper()
	var got []string
	for _, m := range s.hall.near {
		switch m := m.(type) {
		case out.WorldEvent:
			for _, name := range machineEvents {
				if m.Code == s.d.LevelEvents[name] {
					got = append(got, fmt.Sprint(name, " ", m.Data))
				}
			}
		case out.Sound:
			for _, name := range machineSounds {
				if m.ID == s.d.ID("minecraft:sound_event", key.MC(name)) {
					got = append(got, name)
				}
			}
		}
	}
	if s.hall.near = nil; !slices.Equal(got, want) {
		s.t.Errorf("played %q, want %q", got, want)
	}
}

func (s *shop) shows(p geom.BlockPos, property, want string) {
	s.t.Helper()
	now, _ := s.world.Get(p)
	if got, _ := s.d.BlockOf(now).Value(now, property); got != want {
		s.t.Errorf("%s of %s is %q, want %q", property, s.name(p), got, want)
	}
}

func (s *shop) ticks(n int) {
	for range n {
		s.tick()
	}
}

// signal returns what a comparator gives.
func (s *shop) signal(p geom.BlockPos) int32 {
	n, _ := s.blocks.EntityData(s.level, p).Int32("OutputSignal")
	return n
}

// marksChunk checks that the next tick marks the chunk of a machine for saving.
func (s *shop) marksChunk() {
	s.t.Helper()
	c := s.world.Column(at.Chunk())
	c.Dirty = false
	if s.tick(); !c.Dirty {
		s.t.Errorf("the work of %s is not saved", s.name(at))
	}
}

// stored counts what a container holds.
func (s *shop) stored(p geom.BlockPos) map[string]int32 {
	if e := s.world.Column(p.Chunk()).Entity(p); e != nil {
		return s.count(e.Data.(*blocks.Storage).Inventory)
	}
	return map[string]int32{}
}

func (s *shop) count(v interface {
	Len() int
	Get(int) item.Stack
}) map[string]int32 {
	got := map[string]int32{}
	for i := range v.Len() {
		if x := v.Get(i); !x.Empty() {
			got[strings.TrimPrefix(string(s.d.Items[x.Item].Key), "minecraft:")] += x.Count
		}
	}
	return got
}

// reload saves a chunk, takes it out of the world and loads it again.
func (s *shop) reload(p geom.ChunkPos) {
	s.t.Helper()
	store, err := anvil.New(anvil.Options{Data: s.d, Folder: func(key.Key) string { return "" }})
	if err != nil {
		s.t.Fatal(err)
	}
	old := s.world.Column(p)
	store.Freeze(old, nil)
	c, _, err := store.Load(context.Background(), old.Dim, p)
	if err != nil {
		s.t.Fatal(err)
	}
	s.world.Remove(p)
	if err := s.world.Add(c); err != nil {
		s.t.Fatal(err)
	}
	s.blocks.Attach(s.level, c)
}

// staysAway takes the item out of the block at at, after its chunk was loaded with it.
func (s *shop) staysAway() {
	s.t.Helper()
	if s.reload(at.Chunk()); s.held(at, 0) != 1 {
		s.t.Fatalf("%s forgets its item", s.name(at))
	}
	s.world.Column(at.Chunk()).Entity(at).Data.(*blocks.Storage).Inventory.Take(0, 1)
	s.ticks(3)
	if s.reload(at.Chunk()); s.held(at, 0) != 0 {
		s.t.Errorf("the item of %s is back", s.name(at))
	}
}

// An item that this version cannot read stays in its block, and no other one takes its place.
func TestUnknownItemsStay(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for _, c := range []struct{ block, shows, saved, item string }{
			{"jukebox", "has_record", `{RecordItem:{id:"plugin:disc",count:1}}`, "music_disc_13"},
			{"lectern", "has_book", `{Book:{id:"plugin:book",count:1},Page:3}`, "written_book"},
		} {
			v, err := nbt.Parse(c.saved)
			if err != nil {
				t.Fatal(err)
			}
			saved := v.(*nbt.Compound)
			s.put(at, c.block+"["+c.shows+"=true]")
			s.blocks.SetEntityData(s.level, at, saved)
			s.reload(at.Chunk())
			s.hold(c.item)
			s.click(at)
			s.tick()
			s.shows(at, c.shows, "true")
			s.reload(at.Chunk())
			now := s.blocks.EntityData(s.level, at)
			for name, want := range saved.All() {
				if got, _ := now.Get(name); !nbt.Equal(want, got) {
					t.Errorf("%s of a %s was %s and is %s", name, c.block, nbt.Format(want), nbt.Format(got))
				}
			}
			if s.me.Held(false).Empty() {
				t.Errorf("a %s that is not empty takes %s", c.block, c.item)
			}
		}
	})
}

// Commands and plugins can write an item without an id, which no version could ever read.
func TestItemsWithoutIDAreNone(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for _, c := range []struct{ block, shows, saved, item string }{
			{"jukebox", "has_record", `{RecordItem:{}}`, "music_disc_13"},
			{"lectern", "has_book", `{Book:{}}`, "written_book"},
		} {
			v, err := nbt.Parse(c.saved)
			if err != nil {
				t.Fatal(err)
			}
			s.put(at, c.block)
			s.blocks.SetEntityData(s.level, at, v.(*nbt.Compound))
			s.tick()
			s.shows(at, c.shows, "false")
			s.hold(c.item)
			s.click(at)
			s.tick()
			s.shows(at, c.shows, "true")
			if s.held(at, 0) != 1 || !s.me.Held(false).Empty() {
				t.Errorf("a %s with %s takes no %s", c.block, c.saved, c.item)
			}
		}
	})
}

// A signal changes the block while a command puts it down.
func TestPlacedBlocksGetTheirDataOnASignal(t *testing.T) {
	v, err := nbt.Parse(`{Items:[{Slot:0b,id:"minecraft:dirt",count:5}],disabled_slots:[I;8]}`)
	if err != nil {
		t.Fatal(err)
	}
	data := v.(*nbt.Compound)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for _, kind := range []string{"crafter", "hopper"} {
			for _, beside := range []string{"stone", "redstone_block"} {
				s.put(block.Next(at, geom.West), beside)
				s.blocks.Place(s.level, at, command.Block{State: s.state(kind), Data: data}, false)
				if n := s.held(at, 0); n != 5 {
					t.Errorf("a %s beside %s holds %d of 5", kind, beside, n)
				}
				want, _ := data.Get("disabled_slots")
				if got, _ := s.blocks.EntityData(s.level, at).Get("disabled_slots"); !nbt.Equal(want, got) {
					t.Errorf("a %s beside %s has the slots %v off", kind, beside, got)
				}
				s.put(at, "air")
				s.clean()
			}
		}
	})
}

// eachWorkshop also runs on data made by hand, for machines without version packs.
func eachWorkshop(t *testing.T, f func(*testing.T, *shop), change ...func(*blocks.Env)) {
	t.Run("test", func(t *testing.T) {
		d := version()
		itemtest.Registry(d, "menu", []string{"crafter_3x3", "lectern", "cartography_table", "jukebox"})
		song := nbt.NewCompound().Put("length_in_seconds", float32(178)).Put("comparator_output", int32(1))
		itemtest.Registry(d, "jukebox_song", []string{"cat", "13"}, song, song)
		for i, name := range machineEvents {
			d.LevelEvents[name] = registry.LevelEvent{Number: int32(1000 + i)}
		}
		itemtest.Tag(d, "item", "lectern_books", "written_book")
		itemtest.Tag(d, "item", "bookshelf_books", "written_book")
		thing := func(name string) registry.ID { return d.ID("minecraft:item", key.MC(name)) }
		d.Items[thing("honey_bottle")].Remainder = thing("glass_bottle")
		d.Fuels = []registry.Fuel{{Item: thing("oak_log"), Ticks: 300, FastTicks: 150, Speed: 1, FastSpeed: 2}}
		d.Composts = append(d.Composts, registry.Compost{Item: thing("wheat"), Chance: 0.65})
		files := d.Files
		drop := func(name string) string {
			return `{"type":"minecraft:block","pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:` + name + `"}]}]}`
		}
		docs := map[string]string{
			"data/minecraft/recipe/planks.json":             `{"type":"crafting_shapeless","ingredients":["oak_log"],"result":{"id":"oak_planks","count":4}}`,
			"data/minecraft/recipe/trapped_chest.json":      `{"type":"crafting_shapeless","ingredients":["chest","tripwire_hook"],"result":{"id":"trapped_chest"}}`,
			"data/minecraft/recipe/emerald.json":            `{"type":"crafting_shapeless","ingredients":["emerald_block"],"result":{"id":"emerald","count":9}}`,
			"data/minecraft/recipe/wheat.json":              `{"type":"crafting_shapeless","ingredients":["hay_block"],"result":{"id":"wheat","count":9}}`,
			"data/minecraft/recipe/glass.json":              `{"type":"smelting","ingredient":"sand","result":{"id":"glass"}}`,
			"data/minecraft/recipe/honey_block.json":        `{"type":"crafting_shaped","key":{"#":"honey_bottle"},"pattern":["##","##"],"result":{"id":"honey_block"}}`,
			"data/minecraft/loot_table/blocks/jukebox.json": drop("jukebox"), "data/minecraft/loot_table/blocks/crafter.json": drop("crafter"),
		}
		itemtest.Files(d, docs)
		made := d.Files
		d.Files = func(path string) ([]byte, bool) {
			if b, ok := made(path); ok {
				return b, true
			}
			return files(path)
		}
		f(t, newShop(t, stockedWith(t, d), change...))
	})
	eachShop(t, f, change...)
}

// A wrong name of an effect would only be silent.
func TestEffectsOfMachinesAreKnown(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		for _, name := range machineEvents {
			if _, ok := d.LevelEvents[name]; !ok {
				t.Errorf("no level event %s", name)
			}
		}
		for _, name := range machineSounds {
			if d.ID("minecraft:sound_event", key.MC(name)) == registry.None {
				t.Errorf("no sound %s", name)
			}
		}
	})
}

// The item must not be in the hopper any more when others hear that the box below has it.
func TestHopperBreaksWhileItMoves(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up, east := block.Next(at, geom.Up), block.Next(at, geom.East)
		s.put(block.Next(east, geom.Down), "stone")
		s.put(at, "chest")
		s.put(east, "comparator[facing=west]")
		s.put(up, "hopper[facing=down]")
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if s.held(at, 0) == 1 && s.name(up) == "minecraft:hopper" {
				s.blocks.BreakAt(s.level, up, true, nil)
			}
		})
		s.fill(up, 0, "music_disc_13", 1)
		s.ticks(20)
		if s.name(up) != "minecraft:air" {
			t.Fatal("the hopper was not broken")
		}
		if n := s.held(at, 0) + s.lying()["music_disc_13"]; n != 1 {
			t.Errorf("one disc became %d", n)
		}
	})
}

// An item that fits neither the box nor the hopper any more falls to the ground.
func TestHopperAndBoxBreakWhileItMoves(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up, beside := block.Next(at, geom.Up), block.Next(at, geom.East)
		s.put(at, "chest")
		s.put(up, "hopper[facing=down]")
		s.put(beside, "stone")
		s.put(block.Next(beside, geom.Up), "comparator[facing=west]")
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if s.held(up, 0) == 0 {
				s.blocks.BreakAt(s.level, up, true, nil)
				s.blocks.BreakAt(s.level, at, true, nil)
			}
		})
		s.fill(up, 0, "music_disc_13", 1)
		s.ticks(20)
		if s.name(up) != "minecraft:air" || s.name(at) != "minecraft:air" {
			t.Fatalf("%s and %s are left", s.name(up), s.name(at))
		}
		if n := s.lying()["music_disc_13"]; n != 1 {
			t.Errorf("one disc became %d", n)
		}
	})
}

// A furnace that breaks when it takes its fuel must not be put back to show its fire.
func TestFurnaceBreaksWhileItWorks(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "furnace")
		s.put(block.Next(at, geom.East), "comparator[facing=west]")
		s.fill(at, 1, "oak_log", 1)
		broken := false
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if !broken && s.held(at, 1) == 0 {
				broken = s.blocks.BreakAt(s.level, at, false, nil)
			}
		})
		s.tick() // which looks for listeners
		s.fill(at, 0, "sand", 1)
		s.ticks(5)
		if got := s.lying(); s.name(at) != "minecraft:air" || got["sand"] != 1 || len(got) != 1 {
			t.Errorf("%s is left and %v lies there", s.name(at), got)
		}
	})
}

// A plugin can put down a new container as soon as it hears that the old one is gone.
func TestContainerIsReplacedWhileItBreaks(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		next := ""
		s.put(block.Next(at, geom.East), "comparator[facing=west]")
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if kind := next; kind != "" && s.name(at) == "minecraft:air" {
				next = ""
				s.put(at, kind)
				s.fill(at, 0, "music_disc_13", 1)
			}
		})
		for old, kind := range map[string]string{"jukebox": "jukebox", "crafter": "chest"} {
			s.put(at, old)
			s.fill(at, 0, "music_disc_13", 1)
			s.ticks(4)
			next = kind
			s.blocks.BreakAt(s.level, at, false, nil)
			if in, out := s.held(at, 0), s.lying()["music_disc_13"]; in != 1 || out != 1 || s.name(at) != "minecraft:"+kind {
				t.Errorf("a %s after a %s holds %d discs, %d lie there", s.name(at), old, in, out)
			}
			s.put(at, "air")
			s.clean()
		}
	})
}

// Plugins are only asked about items that can move, or a waiting hopper would ask in every tick.
func TestNobodyIsAskedAboutAFullBox(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up, asked := block.Next(at, geom.Up), 0
		s.bus.On(event.KindInventoryMoveItem, func(event.Event) { asked++ })
		for _, box := range []string{"chest", "crafter"} {
			s.put(at, box)
			s.put(up, "hopper[facing=down]")
			for i := range s.world.Column(at.Chunk()).Entity(at).Data.(*blocks.Storage).Inventory.Len() {
				s.fill(at, i, "stone", 64)
			}
			for i, name := range []string{"stone", "dirt", "wheat", "emerald", "apple"} {
				s.fill(up, i, name, 1)
			}
			if s.ticks(20); asked != 0 {
				t.Errorf("a full %s: %d questions", box, asked)
			}
			s.fill(at, 0, "stone", 63)
			if s.ticks(20); asked != 1 || s.held(up, 0) != 0 {
				t.Errorf("a %s with room for one stone: %d questions", box, asked)
			}
			asked = 0
			s.put(up, "air")
		}
	})
}

func TestRegionalFurnaces(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, workshop *shop) {
		for _, listen := range []bool{false, true} {
			g := newShop(t, workshop.goods)
			var all systems
			g.blocks.Install(&all, 2)
			ovens := []geom.BlockPos{{X: -24, Y: 1, Z: -24}, {X: 24, Y: 1, Z: 24}}
			for _, p := range ovens {
				g.put(p, "furnace")
				g.fill(p, 0, "sand", 1)
				g.fill(p, 1, "oak_log", 2)
			}
			var asked []geom.BlockPos
			if listen {
				g.bus.On(event.KindCook, func(e event.Event) {
					if c := e.(*event.Cook); c.What == cookingBurn {
						asked = append(asked, c.Block)
						c.Cancelled = c.Block == ovens[1]
					}
				})
			}
			g.world.Time++
			tk := &tick.Tick{Number: 1, Levels: []*tick.Level{g.level}}
			for _, sys := range all.serial {
				sys.Run(tk)
			}
			var machines tick.Ahead
			for _, sys := range all.commit[tick.BlockEntities] {
				if sys.Name() == "block entities" {
					machines = sys.(tick.Ahead)
				}
			}
			n := machines.Items(tk)
			if listen && n != 0 || !listen && n != 2 {
				t.Fatalf("listener %v: got %d components", listen, n)
			}
			var group sync.WaitGroup
			for i := range n {
				group.Go(func() { machines.Ahead(tk, i, i) })
			}
			group.Wait()
			if !listen {
				g.fill(ovens[1], 0, "glass", 1) // a hopper took the sand
			}
			machines.Run(tk)
			if listen && !slices.Equal(asked, ovens) {
				t.Fatalf("events out of order: %v", asked)
			}
			g.shows(ovens[0], "lit", "true")
			g.shows(ovens[1], "lit", "false")
			if g.held(ovens[0], 1) != 1 || g.held(ovens[1], 1) != 2 {
				t.Fatalf("listener %v: wrong fuel consumption", listen)
			}
		}
	})
}

// asked counts for whom plugins are looked up.
type asked struct {
	Events
	about map[registry.State]int
}

func (a asked) Working(at blocks.Place) blocks.Worker {
	a.about[at.State]++
	return a.Events.Working(at)
}

// A machine that is between batches of work should not even need to look
// up plugin listeners. Changing a slot must make it ask on its very next turn.
func TestIdleMachinesNoticeInventoryChanges(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		about := map[registry.State]int{}
		g := newShop(t, s.goods, func(e *blocks.Env) {
			e.Listener = asked{e.Listener.(Events), about}
		})
		g.bus.On(event.KindCook, func(event.Event) {})
		for _, kind := range []string{"furnace", "blast_furnace", "smoker", "brewing_stand"} {
			if g.d.ID("minecraft:block", key.MC(kind)) == registry.None {
				continue
			}
			g.put(at, kind)
			clear(about)
			g.ticks(20)
			state := g.state(kind)
			before := about[state]
			if before < 1 || before > 3 {
				t.Errorf("%s asked %d times in 20 idle ticks", kind, before)
			}
			g.fill(at, 0, "stone", 1)
			g.tick()
			if got := about[state]; got != before+1 {
				t.Errorf("%s did not wake when its inventory changed: %d to %d", kind, before, got)
			}
			g.put(at, "air")
		}
	})
}

// A plugin may refuse the fuel only for a while, such as until the owner of the furnace is back.
func TestRefusedFurnacesAskAgain(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		refuses, asked := true, 0
		s.bus.On(event.KindCook, func(e event.Event) {
			if c := e.(*event.Cook); c.What == cookingBurn {
				asked++
				c.Cancelled = refuses
			}
		})
		s.put(at, "furnace")
		s.fill(at, 0, "sand", 1)
		s.fill(at, 1, "oak_log", 2)
		if s.ticks(30); asked != 30 || s.held(at, 1) != 2 {
			t.Errorf("asked %d times in 30 ticks, %d of 2 logs are left", asked, s.held(at, 1))
		}
		refuses = false
		s.tick()
		s.shows(at, "lit", "true")
		if s.ticks(10); asked != 31 || s.held(at, 1) != 1 {
			t.Errorf("asked %d times, %d of 2 logs are left", asked, s.held(at, 1))
		}
	})
}

// Plugins bring some of their recipes long after the start, and the items may be in the furnace by then.
func TestFurnacesWakeForNewRecipes(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "furnace")
		s.fill(at, 0, "wheat", 1)
		s.fill(at, 1, "oak_log", 1)
		s.ticks(10)
		s.shows(at, "lit", "false")
		thing := func(name string) registry.ID { return s.d.ID("minecraft:item", key.MC(name)) }
		if err := s.goods.Book.AddCooking(recipe.Furnace, recipe.Cooking{
			Name: "my:gem", Input: recipe.Ingredient{thing("wheat")}, Result: item.Stack{Item: thing("emerald"), Count: 1}, Ticks: 5,
		}); err != nil {
			t.Fatal(err)
		}
		if s.ticks(6); s.held(at, 2) != 1 {
			t.Errorf("made %d emeralds", s.held(at, 2))
		}
	})
}

// A plugin lights a furnace through its window.
func TestIdleFurnacesNoticeNewTimes(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "furnace")
		s.ticks(20)
		f := s.world.Column(at.Chunk()).Entity(at).Data.(*blocks.Storage).Machine.(*oven).Furnace
		if !s.screen.Furnace(container.Station{}, f).Tune(0, 400) {
			t.Fatal("the window takes no time")
		}
		s.tick()
		s.shows(at, "lit", "true")
	})
}

func TestOnlyFurnacesAsk(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		about := map[registry.State]int{}
		g := newGame(t, s.d, func(e *blocks.Env) {
			e.Items, e.Goods, e.Spoils, e.Listener = s.goods, s.goods, s.goods, asked{e.Listener.(Events), about}
		})
		g.bus.On(event.KindCook, func(event.Event) {})
		for _, kind := range []string{"furnace", "crafter", "jukebox", "lectern"} {
			g.put(at, kind)
			g.tick()
			g.tick()
			if n := about[g.state(kind)]; (n > 0) != (kind == "furnace") {
				t.Errorf("a %s asks %d times in two ticks", kind, n)
			}
		}
	})
}

func TestStow(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for _, x := range []struct {
			block, item string
			count, rest int32
		}{
			{"chest", "diamond", 64, 0}, {"chiseled_bookshelf", "diamond", 9, 9}, {"chiseled_bookshelf", "written_book", 9, 3}, {"jukebox", "diamond", 9, 9}, {"jukebox", "stone", 9, 9}, {"jukebox", "music_disc_13", 1, 0}, {"furnace", "stone", 9, 0},
			{"lectern", "book", 1, 1}, {"brewing_stand", "diamond", 9, 9}, {"brewing_stand", "blaze_powder", 64, 0}, {"furnace", "coal", 64, 0}, {"stone", "coal", 9, 9},
		} {
			if s.d.ID("minecraft:item", key.MC(x.item)) == registry.None || s.d.ID("minecraft:block", key.MC(x.block)) == registry.None {
				continue // in the small version
			}
			s.put(at, "air")
			s.put(at, x.block)
			if rest := s.blocks.Stow(s.level, at, item.Stack{Item: s.d.ID("minecraft:item", key.MC(x.item)), Count: x.count}); rest.Count != x.rest {
				t.Errorf("%d of %d %s are left at a %s, want %d", rest.Count, x.count, x.item, x.block, x.rest)
			}
		}
	})
}
