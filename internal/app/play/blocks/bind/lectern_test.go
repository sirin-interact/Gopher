package bind

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (s *shop) holdBook(pages int) {
	list := nbt.NewList(nbt.CompoundKind)
	for range pages {
		list.Append(nbt.NewCompound().Put("raw", "a"))
	}
	s.hold("written_book")
	s.me.SetHeld(false, s.goods.Items.With(s.me.Held(false), s.goods.Items.Types.WrittenBookContent, nbt.NewCompound().Put("pages", list)))
}

// read puts a book into the lectern at at, opens it and returns what turns its pages.
func (s *shop) read() func(page int32) {
	s.holdBook(9)
	s.click(at)
	s.tick()
	s.click(at)
	id := s.screen.Window().ID()
	return func(page int32) { s.screen.Button(in.ContainerButton{Container: id, Button: 100 + page}) }
}

func TestLecternIsRead(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		s.put(block.Far(at, geom.East, 2), "stone")
		s.put(at, "lectern")
		s.put(east, "comparator[facing=west]")
		s.hold("stone")
		s.click(at)
		if s.name(block.Next(at, geom.Up)) != "minecraft:air" || s.screen.Window().Kind != "" {
			t.Error("an empty lectern does something")
		}
		s.holdBook(2)
		s.click(at)
		s.tick()
		s.shows(at, "has_book", "true")
		s.hears("item.book.put")
		s.click(at)
		w := s.screen.Window()
		if w.Kind != "minecraft:lectern" || len(w.Slots) != 1 || !s.me.Held(false).Empty() {
			t.Fatalf("the window %q has %d slots", w.Kind, len(w.Slots))
		}
		s.screen.Button(in.ContainerButton{Container: w.ID(), Button: 2})
		s.tick()
		s.shows(at, "powered", "true")
		s.hears("SOUND_PAGE_TURN 0")
		s.ticks(4)
		s.shows(at, "powered", "false")
		if n := s.signal(east); n != 15 {
			t.Errorf("the last page gives a signal of %d", n)
		}
		s.screen.Button(in.ContainerButton{Container: w.ID(), Button: 3})
		s.screen.Sync()
		s.tick()
		s.shows(at, "has_book", "false")
		if s.carried("written_book") != 1 || s.screen.Window().Kind != "" {
			t.Errorf("%d books, the window %q is open", s.carried("written_book"), s.screen.Window().Kind)
		}
	})
}

func TestBookStaysOnItsLectern(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		p, down := s.ents.Players()[0], block.Next(at, geom.Down)
		take := func(why string) {
			t.Helper()
			s.screen.Button(in.ContainerButton{Container: s.screen.Window().ID(), Button: 3})
			if s.screen.Sync(); s.held(at, 0) != 1 || s.carried("written_book") != 0 {
				t.Errorf("%s takes the book", why)
			}
		}
		s.put(at, "lectern")
		s.read()
		p.Mode = entities.Adventure
		take("a player in adventure mode")
		p.Mode = entities.Survival
		p.Entity.Body.Pos.X += 12
		if take("a player far away"); s.screen.Window().Kind != "" {
			t.Error("the window stays open")
		}
		p.Entity.Body.Pos.X -= 12
		s.put(down, "hopper[facing=down]")
		s.hands.Beings.Pop(s.level, at, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:stone"), Count: 1})
		s.ticks(20)
		if got := s.stored(down); s.held(at, 0) != 1 || got["stone"] != 1 || len(got) != 1 {
			t.Errorf("the hopper below holds %v", got)
		}
		s.fill(at, 0, "stone", 1) // as a plugin does
		if s.click(at); s.screen.Window().Kind != "" {
			t.Error("a stone can be read")
		}
	})
}

func TestTurnedPagesGiveASignal(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		// The lamp is beside the stone below the lectern.
		wire, lamp := block.Next(at, geom.East), block.Next(block.Next(at, geom.Down), geom.West)
		s.put(at, "lectern")
		s.put(wire, "redstone_wire")
		s.put(lamp, "redstone_lamp")
		var power, lit []string
		value := func(p geom.BlockPos, property string) string {
			now, _ := s.world.Get(p)
			v, _ := s.d.BlockOf(now).Value(now, property)
			return v
		}
		turn := s.read()
		turn(1)
		turn(2)
		for n := range 8 {
			if n == 1 {
				turn(3) // which gives no other signal
			}
			s.tick()
			power, lit = append(power, value(wire, "power")), append(lit, value(lamp, "lit"))
		}
		if got := fmt.Sprint(power, lit); got != "[15 15 0 0 0 0 0 0] [true true true true true true false false]" {
			t.Errorf("the signal of a page: %s", got)
		}
		turn(4)
		s.tick()
		s.shows(wire, "power", "15")
		s.blocks.BreakAt(s.level, at, true, nil)
		s.ticks(8)
		s.shows(wire, "power", "0")
		s.shows(lamp, "lit", "false")
		s.put(at, "lectern[has_book=true,powered=true]")
		s.shows(wire, "power", "15")
		s.read()(1)
		s.ticks(8)
		s.shows(at, "powered", "false")
		s.shows(wire, "power", "0")
		s.shows(lamp, "lit", "false")
	})
}

// The end of the signal makes a plugin put down another block before the comparator hears that the lectern is gone.
func TestLecternIsReplacedTwice(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		meter := block.Next(east, geom.East)
		s.put(block.Next(meter, geom.Down), "stone")
		s.put(east, "stone")
		s.put(meter, "comparator[facing=west]")
		s.put(at, "lectern")
		turn := s.read()
		turn(8)
		s.ticks(8)
		turn(7)
		s.tick()
		s.shows(at, "powered", "true")
		if s.signal(meter) == 0 {
			t.Fatal("the comparator does not see the lectern")
		}
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if s.name(at) == "minecraft:air" {
				s.blocks.Set(s.level, at, s.state("dirt"), true)
			}
		})
		s.tick() // which looks for listeners
		s.blocks.Set(s.level, at, s.state("air"), true)
		s.ticks(8)
		if n := s.signal(meter); s.name(at) != "minecraft:dirt" || n != 0 {
			t.Errorf("%s gives a signal of %d", s.name(at), n)
		}
	})
}

func TestTakenBookStaysAway(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "lectern")
		s.hold("written_book")
		s.click(at)
		s.staysAway()
	})
}
