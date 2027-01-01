package bind

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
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
		if got := fmt.Sprint(power, lit); got != "[15 0 0 0 0 0 0 0] [true true true true true false false false]" {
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
		if s.signal(meter) == 0 {
			t.Fatal("the comparator does not see the lectern")
		}
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if s.name(at) == "minecraft:air" {
				s.blocks.Set(s.level, at, s.state("dirt"), true)
			}
		})
		s.tick() // which looks for listeners
		turn(7)
		s.shows(at, "powered", "true")
		s.blocks.Set(s.level, at, s.state("air"), true)
		s.ticks(8)
		if n := s.signal(meter); s.name(at) != "minecraft:dirt" || n != 0 {
			t.Errorf("%s gives a signal of %d", s.name(at), n)
		}
	})
}

// What plugins do to a lectern shows at once, as when somebody uses it.
func TestPluginsUseLecterns(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		wire := block.Next(at, geom.East)
		s.put(at, "lectern")
		s.put(wire, "redstone_wire")
		signal := func(power string) {
			t.Helper()
			s.shows(at, "powered", strconv.FormatBool(power != "0"))
			s.shows(wire, "power", power)
		}
		west := block.Next(at, geom.West)
		s.put(west, "comparator[facing=east]")
		s.fill(at, 0, "emerald", 1)
		s.shows(at, "has_book", "false")
		if s.ticks(4); s.signal(west) != 0 {
			t.Errorf("a comparator reads %d from an emerald", s.signal(west))
		}
		s.fill(at, 0, "written_book", 1)
		s.shows(at, "has_book", "true")
		signal("0")
		s.hall.near = nil
		s.blocks.Order(s.level, at, "page", nil) // when a plugin writes the block, whether the page is another one or not
		s.hears("SOUND_PAGE_TURN 0")
		signal("15")
		s.tick()
		signal("15")
		s.tick()
		signal("0")
		s.blocks.Order(s.level, at, "page", nil)
		s.fill(at, 0, "air", 0)
		s.shows(at, "has_book", "false")
		signal("0")
		s.reload(at.Chunk())
		s.shows(at, "has_book", "false")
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

func TestEachPageIsHeard(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "lectern")
		turn := s.read()
		s.hall.near = nil
		turn(1)
		s.hears("SOUND_PAGE_TURN 0") // without waiting for the tick
		turn(2)
		turn(2)
		turn(5)
		s.ticks(3)
		s.hears("SOUND_PAGE_TURN 0", "SOUND_PAGE_TURN 0")
	})
}

// A window stays open until the eyes are 4 blocks further away than the player can reach.
func TestWindowsCloseFarAway(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		p, reach := s.ents.Players()[0], s.d.ID("minecraft:attribute", "minecraft:block_interaction_range")
		s.put(at, "crafter")
		here := p.Entity.Body.Pos
		for _, far := range []float64{4.5, 2, 7} {
			p.SetBase(reach, far)
			for _, c := range []struct {
				more float64
				kind key.Key
			}{{3.99, "minecraft:crafter_3x3"}, {4.01, ""}} {
				p.Entity.Body.Pos = here
				if s.click(at); s.screen.Window().Kind != "minecraft:crafter_3x3" {
					t.Fatal("no window")
				}
				p.Entity.Body.Pos = geom.Vec3{X: float64(at.X) + 1 + far + c.more, Y: float64(at.Y) + 0.5 - float64(s.ents.Eyes(p.Entity)), Z: float64(at.Z) + 0.5}
				if s.screen.Sync(); s.screen.Window().Kind != c.kind {
					t.Errorf("reach %v: %v blocks beyond it the window is %q", far, c.more, s.screen.Window().Kind)
				}
			}
		}
	})
}

// Builders show books and records that are not there. What was there goes from the block with it.
func TestShownBooksStay(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		for _, c := range []struct {
			block, shows string
			signal       int32
		}{{"lectern", "has_book", 14}, {"jukebox", "has_record", 0}} {
			s.put(east, "comparator[facing=west]")
			s.put(at, c.block+"["+c.shows+"=true]")
			s.ticks(5)
			s.shows(at, c.shows, "true")
			if n := s.signal(east); n != c.signal {
				t.Errorf("a %s that only shows it gives %d", c.block, n)
			}
			s.put(at, c.block)
		}
		s.put(at, "lectern")
		s.holdBook(3)
		s.click(at)
		s.tick()
		s.shows(at, "has_book", "true")
		s.reload(at.Chunk())
		s.fill(at, 0, "air", 0)
		s.tick()
		s.shows(at, "has_book", "false")
	})
}

// A jukebox no longer shows the record that a plugin takes out of its data. After a command it goes on, and lecterns go on after both.
func TestBlocksShowWhatTheirDataLoses(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		for _, c := range []struct {
			block, shows, item, key string
			signal                  int32 // while it only shows it
		}{
			{"lectern", "has_book", "written_book", "Book", 14},
			{"jukebox", "has_record", "music_disc_13", "RecordItem", 0},
		} {
			for _, loaded := range []bool{false, true} {
				for _, byCommand := range []bool{false, true} {
					s.put(at, c.block)
					s.put(east, "comparator[facing=west]")
					s.fill(at, 0, c.item, 1)
					s.ticks(3)
					s.shows(at, c.shows, "true")
					data := s.blocks.EntityData(s.level, at)
					if loaded {
						s.reload(at.Chunk())
					}
					data.Delete(c.key)
					want, signal := "false", int32(0)
					if now, _ := s.world.Get(at); byCommand {
						s.blocks.Place(s.level, at, command.Block{State: now, Data: data}, true)
						want, signal = "true", c.signal
					} else {
						if s.blocks.SetEntityData(s.level, at, data); c.block == "lectern" {
							want, signal = "true", c.signal
						}
					}
					s.ticks(5)
					s.shows(at, c.shows, want)
					if n := s.signal(east); n != signal {
						t.Errorf("a %s without contents gives %d, not %d", c.block, n, signal)
					}
					s.put(at, "air")
				}
			}
			s.put(at, c.block+"["+c.shows+"=true]")
			s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at))
			s.ticks(5)
			s.shows(at, c.shows, "true") // it never held any
		}
	})
}
