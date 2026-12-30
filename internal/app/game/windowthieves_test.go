package game

import (
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// stations are blocks with a window. None of them makes anything of five diamonds, or diamonds of anything.
var stations = strings.Fields("chest trapped_chest barrel shulker_box hopper dispenser dropper crafter furnace smoker blast_furnace brewing_stand crafting_table stonecutter grindstone anvil smithing_table loom " +
	"cartography_table enchanting_table beacon ender_chest")

// TestPluginsCannotCopyWhatIsInWindows clicks at random into the windows of blocks while a plugin does something in one of the events.
func TestPluginsCannotCopyWhatIsInWindows(t *testing.T) {
	rounds, first := 25, uint64(0)
	if n, err := strconv.Atoi(os.Getenv("GOPHER_ROUNDS")); err == nil {
		rounds = n
	}
	if n, err := strconv.Atoi(os.Getenv("GOPHER_SEED")); err == nil {
		first = uint64(n)
	}
	const diamond key.Key = "minecraft:diamond"
	inHaste(t, 20, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		alice := a.person()
		r.run("gamemode survival Alice")
		meddle, at, fired, where, busy := func(event.Event) {}, -1, 0, "", false
		for kind := event.Kind(1); kind < 400; kind++ {
			h.On(kind, func(e event.Event) {
				if !r.server.Engine().OnTick() || at < 0 || busy {
					return
				}
				if fired++; fired-1 == at {
					busy, where = true, reflect.TypeOf(e).Elem().Name()
					meddle(e)
					busy = false
				}
			})
		}
		main, nether := r.main().level, r.landNamed(theNether).level
		r.do(func() { r.chunks.Ticket(nether, geom.ChunkPos{}, 2, 1) }) // or what lies there would leave with its chunk
		diamonds := func(st item.Stack) bool { return st.Item == r.data.ID("minecraft:item", diamond) }
		empties := func(v *inventory.Inventory) {
			for i := range v.Len() {
				if st := v.Get(i); diamonds(st) {
					v.Set(i, item.Stack{})
					r.entities.DropItem(nether, geom.Vec3{X: 8, Y: 4, Z: 8}, geom.Vec3{}, st, 0)
				}
			}
		}
		meddles := map[string]func(event.Event){
			"cancels": func(e event.Event) {
				if f := reflect.ValueOf(e).Elem().FieldByName("Cancelled"); f.IsValid() && f.Kind() == reflect.Bool {
					f.SetBool(true)
				}
			},
			"takes the player away": func(event.Event) {
				if alice.body.Removed == entity.Alive && r.entities.Level(alice.body.Entity) == main {
					r.entities.Teleport(alice.body.Entity, entities.Place{Level: nether, Pos: geom.Vec3{X: 8.5, Y: 4, Z: 8.5}}, "PLUGIN")
				}
			},
			"kills the player":  func(event.Event) { r.entities.Kill(alice.body.Entity) },
			"closes the window": func(event.Event) { alice.screen.Close(container.ByPlugin) },
			"breaks the block":  func(event.Event) { r.blocks.BreakAt(main, usedOn, true, nil) },
			"empties the player": func(event.Event) {
				if r.sessions.ByName("Alice") != nil {
					empties(alice.screen.Inv)
				}
			},
			"empties the window": func(event.Event) {
				w := alice.screen.Window()
				for i := range w.Slots {
					if v := w.Slots[i].Inv; v != nil && v != alice.screen.Inv {
						empties(v)
					}
				}
			},
			"kicks the player": func(event.Event) {
				if who := r.sessions.ByName("Alice"); who != nil {
					who.Kick(text.Plain("away"))
				}
			},
		}
		ways := make([]string, 0, len(meddles))
		for name := range meddles {
			ways = append(ways, name)
		}
		slices.Sort(ways)
		total := func() (n int) {
			here := true
			r.do(func() { here = r.sessions.ByName("Alice") != nil })
			if !here {
				c, err := r.sessions.Saved(t.Context(), idOf("Alice"))
				if err != nil {
					t.Fatal(err)
				}
				n = amount(c, diamond)
			}
			r.do(func() {
				if alice.body.Dead() && here {
					n += amount(population{r.Game}.Save(alice.body.Entity), diamond)
				}
				for _, l := range []*tick.Level{main, nether} {
					l.Ents.InBox(everywhere, func(e *entity.Entity) bool {
						if x := entities.LivingOf(e); x == nil || !x.Dead() {
							n += amount(population{r.Game}.Save(e), diamond)
						}
						return true
					})
				}
				n += amount(r.blocks.EntityData(main, usedOn), diamond)
			})
			return n
		}
		clean := func() {
			for _, l := range [...]*tick.Level{main, nether} {
				var list []*entity.Entity
				l.Ents.InBox(everywhere, func(e *entity.Entity) bool {
					if e != alice.body.Entity {
						list = append(list, e)
					}
					return true
				})
				for _, e := range list {
					r.entities.Drop(e, entity.Discarded)
				}
			}
		}
		opened := map[string]int{}
		for seed := first; seed < first+uint64(rounds) && !t.Failed(); seed++ {
			dice := rand.New(rand.NewPCG(seed, 3))
			block, way := stations[dice.IntN(len(stations))], ways[dice.IntN(len(ways))]
			gone := false
			r.do(func() { at, gone = -1, r.sessions.ByName("Alice") == nil })
			if gone {
				a = r.join("Alice")
				alice = a.person()
			}
			if !r.lives(alice) {
				a.push(in.Respawn{})
				a.settle()
			}
			a.push(in.CloseContainer{})
			a.settle()
			r.do(func() {
				for i := range enderSlots {
					alice.body.Ender.Set(i, item.Stack{})
				}
				r.blocks.Break(main, usedOn)
				clean()
			})
			for _, line := range []string{"effect clear Alice", "execute in minecraft:overworld run tp Alice 8.5 4 7.5 0 60", "fill 4 4 4 12 9 12 air", "fill 4 3 4 12 3 12 bedrock", "clear Alice", "setblock 8 4 9 " + block, "give Alice diamond 5"} {
				r.Execute(line)
			}
			a.confirm()
			r.do(clean)
			var log []string
			r.do(func() {
				alice.screen.Inv.Set(0, item.Stack{})
				alice.screen.Inv.Set(20, item.Stack{Item: r.data.ID("minecraft:item", diamond), Count: 3})
				alice.screen.Inv.Set(1, item.Stack{Item: r.data.ID("minecraft:item", diamond), Count: 2})
				r.entities.Select(alice.body, 5)
				meddle, at, fired, where = meddles[way], dice.IntN(30), 0, ""
			})
			if before := total(); before != 5 {
				t.Fatalf("seed %d: %d diamonds at the beginning", seed, before)
			}
			push := func(m in.Message) { _ = a.inbox.Push(m) }
			push(in.UseOn{Pos: usedOn, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}, Seq: 1})
			a.wait(2)
			for range 14 {
				var id, slots int32
				r.do(func() {
					w := alice.screen.Window()
					if id, slots = w.ID(), int32(len(w.Slots)); id != 0 {
						opened[block]++
					}
				})
				slot := dice.Int32N(slots+1) - 1
				if slot < 0 {
					slot = -999
				} else if dice.IntN(2) == 0 { // where something is
					r.do(func() {
						w := alice.screen.Window()
						for i := range w.Slots {
							if st := w.Slots[i].Get(); diamonds(st) && dice.IntN(2) == 0 {
								slot = int32(i)
							}
						}
					})
				}
				m := in.Click{Container: id, Slot: int16(slot), Mode: in.ClickMode(dice.IntN(7)), Button: int8(dice.IntN(2))}
				if m.Mode == in.Swap {
					m.Button = []int8{0, 1, 5, 40}[dice.IntN(4)]
				}
				log = append(log, fmt.Sprintf("%d:%d/%d@%d", id, m.Mode, m.Button, m.Slot))
				push(m)
				if dice.IntN(12) == 0 {
					push(in.Dig{Action: in.DropOne})
				}
				a.wait(1)
			}
			var id int32
			r.do(func() { id = alice.screen.Window().ID() })
			push(in.CloseContainer{Container: id})
			a.wait(3)
			r.do(func() { at = -1 })
			after := total()
			lost := after < 5 && !(way == "cancels" && (where == "ItemSpawn" || where == "EntitySheds"))
			if after > 5 || lost {
				t.Errorf("seed %d: 5 diamonds became %d when a plugin %s in %s, window of a %s, clicks %v", seed, after, way, where, block, log)
			}
		}
		if len(opened) < min(rounds/4, len(stations)/2) {
			t.Errorf("only these windows were open: %v", opened)
		}
		if n := r.log.count("ERROR "); n > 0 {
			t.Errorf("%d errors: %.3000s", n, strings.Join(r.log.lines, "\n"))
		}
		r.stop(server.ExitOK)
	})
}
