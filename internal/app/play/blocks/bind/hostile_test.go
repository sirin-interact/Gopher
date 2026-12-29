package bind

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// catcher keeps what a window throws away.
type catcher struct {
	guest
	caught []item.Stack
}

func (c *catcher) Drop(s item.Stack) { c.caught = append(c.caught, s) }

// yard is a small space full of machines whose blocks a plugin breaks at the worst moments.
type yard struct {
	*shop
	r      *rand.Rand
	floor  *catcher
	places []geom.BlockPos
	worth  map[registry.ID]int
	seen   map[key.Key]int // clicks by window
	moved  map[key.Key]int // stacks by the block that gave them away
	calm   int             // one of so many events makes the plugin break a block
	busy   bool
}

func newYard(s *shop, seed uint64) *yard {
	y := &yard{shop: s, r: rand.New(rand.NewPCG(seed, 7)), floor: &catcher{guest: guest{s.hall}}, worth: map[registry.ID]int{}}
	y.seen, y.moved = map[key.Key]int{}, map[key.Key]int{}
	// Where blocks break all the time, a crafter hardly ever lives until it crafts.
	y.calm = []int{3, 30}[seed%2]
	// The only recipes for these turn one into the other.
	for name, worth := range map[string]int{"emerald_block": 9, "emerald": 1, "music_disc_13": 1000, "written_book": 100000} {
		y.worth[s.d.ID("minecraft:item", key.MC(name))] = worth
	}
	for x := range int32(4) {
		for h := range int32(3) {
			for z := range int32(3) {
				y.places = append(y.places, geom.BlockPos{X: x, Y: h + 1, Z: z + 2})
			}
		}
	}
	s.screen = container.NewScreen(s.goods.Book, y.floor, s.own, nil)
	s.screens(s.screen)
	for _, kind := range []event.Kind{event.KindBlockPhysics, event.KindBlockRedstone} {
		s.bus.On(kind, func(event.Event) { y.harm() })
	}
	s.bus.On(event.KindInventoryMoveItem, func(e event.Event) {
		move := e.(*event.InventoryMoveItem)
		y.moved[s.d.BlockOf(registry.State(move.From)).Key]++
		move.Cancelled = y.r.IntN(4) == 0
		y.harm()
	})
	c := s.goods.Items
	stack := func(name string, n int32) item.Stack { return item.Stack{Item: c.Item(key.MC(name)), Count: n} }
	pages := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("raw", "a"), nbt.NewCompound().Put("raw", "b"))
	book := c.With(stack("written_book", 1), c.Types.WrittenBookContent, nbt.NewCompound().Put("pages", pages))
	for i, x := range []item.Stack{stack("emerald_block", 64), stack("music_disc_13", 1), stack("music_disc_13", 1), book, book} {
		s.own.Set(9+i, x)
	}
	return y
}

func (y *yard) harm() {
	if y.busy {
		return
	}
	y.busy = true
	if y.r.IntN(y.calm) == 0 {
		y.blocks.BreakAt(y.level, y.any(), true, nil)
	}
	if y.r.IntN(2) == 0 {
		y.screen.Close(container.ByPlugin)
	}
	y.busy = false
}

func (y *yard) any() geom.BlockPos { return y.places[y.r.IntN(len(y.places))] }

// find returns a place with one of the blocks, or any place when there is none.
func (y *yard) find(names ...string) geom.BlockPos {
	for _, i := range y.r.Perm(len(y.places)) {
		if slices.Contains(names, y.name(y.places[i])) {
			return y.places[i]
		}
	}
	return y.any()
}

func (y *yard) storage(p geom.BlockPos) *blocks.Storage {
	if e := y.world.Column(p.Chunk()).Entity(p); e != nil {
		d, _ := e.Data.(*blocks.Storage)
		return d
	}
	return nil
}

func (y *yard) sum() (n int) {
	add := func(x item.Stack) { n += y.worth[x.Item] * int(x.Count) }
	for _, p := range y.places {
		if d := y.storage(p); d != nil {
			for i := range d.Inventory.Len() {
				add(d.Inventory.Get(i))
			}
		}
	}
	for e := range y.items() {
		add(y.hands.Beings.Stack(e))
	}
	for _, x := range append(y.own.All(), y.floor.caught...) {
		add(x)
	}
	add(y.screen.Window().Carried)
	return n
}

// clicks does random things in the open window.
func (y *yard) clicks() {
	w := y.screen.Window()
	if w.Kind == "" { // the crafting grid of the player is not counted
		return
	}
	y.seen[w.Kind]++
	for range 5 {
		y.screen.Click(in.Click{Container: w.ID(), Slot: int16(y.r.IntN(len(w.Slots)+1) - 1), Mode: in.ClickMode(y.r.IntN(3)), Button: int8(y.r.IntN(2))})
	}
	y.screen.Button(in.ContainerButton{Container: w.ID(), Button: int32(1 + y.r.IntN(3))})
	y.screen.Toggle(in.ToggleSlot{Container: w.ID(), Slot: int32(y.r.IntN(9)), On: y.r.IntN(2) == 0})
}

// keep puts something away from the hand.
func (y *yard) keep(x item.Stack) {
	if rest := y.own.Add(x, 9, 36); !rest.Empty() {
		y.floor.caught = append(y.floor.caught, rest)
	}
}

func (y *yard) build(p geom.BlockPos, kind string) {
	y.blocks.BreakAt(y.level, p, true, nil)
	y.put(p, kind)
}

// craft gives a crafter that faces a chest something to craft and a new signal.
func (y *yard) craft() {
	east, west := block.Next(at, geom.East), block.Next(at, geom.West)
	if y.name(at) != "minecraft:crafter" {
		y.build(at, "crafter[orientation=east_up]")
	}
	if y.name(east) != "minecraft:chest" {
		y.build(east, "chest")
	}
	if d := y.storage(east); d != nil && y.r.IntN(8) == 0 { // the chest is full
		for i := range d.Inventory.Len() {
			if d.Inventory.Get(i).Empty() {
				d.Inventory.Set(i, item.Stack{Item: y.d.ID("minecraft:item", "minecraft:stone"), Count: 64})
			}
		}
	}
	emeralds := slices.IndexFunc(y.own.All(), func(x item.Stack) bool { return y.worth[x.Item] == 9 })
	if d := y.storage(at); d != nil && emeralds >= 0 {
		y.keep(d.Inventory.Put(y.r.IntN(d.Inventory.Len()), y.own.Take(emeralds, 1)))
	}
	y.build(west, "redstone_block")
}

func (y *yard) step() string {
	kinds := [...]string{
		"crafter[orientation=east_up]", "crafter[orientation=down_north]", "jukebox", "jukebox", "lectern", "hopper[facing=down]", "hopper[facing=east]",
		"hopper[facing=west]", "chest", "comparator[facing=west]", "comparator[facing=east]", "dropper[facing=east]", "redstone_block", "stone", "air",
	}
	p := y.any()
	if y.r.IntN(30) == 0 { // nobody is near when a chunk leaves
		y.screen.Close(container.OutOfReach)
		y.reload(p.Chunk())
		return "reload"
	}
	switch n := y.r.IntN(14); {
	case n < 2:
		y.build(p, kinds[y.r.IntN(len(kinds))])
		return "build"
	case n < 5:
		if d := y.storage(p); d != nil {
			y.keep(d.Inventory.Put(y.r.IntN(d.Inventory.Len()), y.own.Take(9+y.r.IntN(8), 1)))
		}
		return "store"
	case n < 7:
		y.keep(y.own.Take(0, 64))
		for _, i := range y.r.Perm(27) {
			if y.worth[y.own.Get(9+i).Item] >= 1000 { // a disc or a book
				y.me.SetHeld(false, y.own.Take(9+i, 1))
				break
			}
		}
		if y.r.IntN(2) == 0 {
			p = y.find("minecraft:jukebox", "minecraft:lectern")
		}
		y.click(p)
		y.keep(y.own.Take(0, 64))
		y.click(p) // opens what now holds something
		if y.r.IntN(2) == 0 {
			y.clicks()
		}
		return "use"
	case n < 8:
		y.clicks()
		return "click"
	case n < 9:
		for _, x := range y.floor.caught {
			y.hands.Beings.Pop(y.level, y.places[0], x)
		}
		y.floor.caught = nil
		for e := range y.items() {
			x := y.hands.Beings.Stack(e)
			if y.level.Ents.Remove(e.ID, 0); y.worth[x.Item] > 0 {
				y.keep(x)
			}
		}
		return "pick up"
	case n < 11:
		y.craft()
		return "craft"
	}
	y.tick()
	return "tick"
}

func TestPluginsCannotDuplicateItems(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		all, moved := map[key.Key]int{}, map[key.Key]int{}
		for seed := range uint64(12) {
			y := newYard(newShop(t, s.goods), seed)
			want := y.sum()
			for n := range 3000 {
				what := y.step()
				y.screen.Sync()
				if got := y.sum(); got != want {
					t.Fatalf("seed %d, step %d, %s: worth %d instead of %d", seed, n, what, got, want)
				}
			}
			for kind, n := range y.seen {
				all[kind] += n
			}
			for from, n := range y.moved {
				moved[from] += n
			}
		}
		if all["minecraft:crafter_3x3"] < 50 || all["minecraft:lectern"] < 50 {
			t.Errorf("clicks by window: %v", all)
		}
		if moved["minecraft:crafter"] < 50 || moved["minecraft:hopper"] < 50 {
			t.Errorf("stacks by the block that gave them away: %v", moved)
		}
	})
}
