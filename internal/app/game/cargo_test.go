package game

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// everywhere returns the entities of a type in all levels.
func (g *Game) everywhere(name key.Key) (list []*entity.Entity) {
	kind := g.data.ID("minecraft:entity_type", name)
	for l := range g.all() {
		for e := range l.level.Ents.(*entity.Index).All() {
			if e.Type == kind {
				list = append(list, e)
			}
		}
	}
	return list
}

// sum counts an item wherever it may be: with players, on their cursors, in vehicles and on the ground.
func (g *Game) sum(name key.Key) (n int32) {
	id := itemOf(g.data, name)
	add := func(st item.Stack) {
		if st.Item == id && st.Count > 0 {
			n += st.Count
		}
	}
	for _, p := range g.people {
		for i := range p.screen.Inv.Len() {
			add(p.screen.Inv.Get(i))
		}
		add(p.screen.Window().Carried)
	}
	for l := range g.all() {
		for e := range l.level.Ents.(*entity.Index).All() {
			if it, ok := e.Logic.(*entities.Item); ok {
				add(it.Stack)
			} else if v := g.entities.Cargo(e); v != nil {
				for i := range v.Len() {
					add(v.Get(i))
				}
			}
		}
	}
	return n
}

// TestClicksIntoVehicles lets players do anything with a boat that carries things: click at random, ride and break it, leave the
// game and go to another world while its window is open. No item is lost or doubled.
func TestClicksIntoVehicles(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.must("tick rate 100") // not more, because what lies on the ground vanishes after 6000 ticks
	names := []string{"Alice", "Bob", "Carol"}
	var players []*client
	for _, name := range names {
		players = append(players, r.join(name))
	}
	boats := r.data.ID("minecraft:entity_type", "minecraft:oak_chest_boat")
	const all = 200
	r.do(func() {
		r.portals.by = map[entity.ID]*passage{}
		e := r.entities.Launch(r.main().level, boats, players[0].personHere().body.Body.Pos, 0)
		v := r.entities.Cargo(e)
		for i := range 5 {
			v.Set(i*5, item.Stack{Item: itemOf(r.data, "minecraft:stone"), Count: all / 5})
		}
	})
	c := rand.New(rand.NewPCG(3, 4))
	rounds, trips, quits, breaks := 1500, 0, 0, 0
	if testing.Short() {
		rounds = 200
	}
	for round := range rounds {
		i := c.IntN(len(players))
		p := players[i]
		var boat int32
		r.do(func() {
			if list := r.everywhere("minecraft:oak_chest_boat"); len(list) == 1 {
				boat = int32(list[0].ID)
				// Everybody stays close enough to look into it.
				for _, who := range r.people {
					if who.alive() && who.body.Vehicle == 0 && r.entities.Level(who.body.Entity) == r.entities.Level(list[0]) {
						r.entities.Move(who.body.Entity, entities.Place{Level: r.entities.Level(list[0]), Pos: list[0].Body.Pos})
					}
				}
			} else if len(list) > 1 {
				t.Fatalf("round %d: %d boats", round, len(list))
			}
		})
		window := func() (id, state int32, slots int) {
			r.do(func() {
				w := p.personHere().screen.Window()
				id, slots = w.ID(), len(w.Slots)
			})
			return id, 0, slots
		}
		switch n := c.IntN(100); {
		case n < 25:
			p.push(in.Interact{Entity: boat, Sneaking: c.IntN(4) > 0})
		case n < 30:
			p.push(in.Command{Action: in.OpenVehicleInventory})
		case n < 80:
			id, state, slots := window()
			for range 1 + c.IntN(6) {
				slot := c.IntN(slots+1) - 1
				if slot < 0 {
					slot = inventory.Outside
				}
				mode := []in.ClickMode{in.Pickup, in.Pickup, in.QuickMove, in.Swap, in.Throw, in.PickupAll}[c.IntN(6)]
				p.push(in.Click{Container: id, State: state, Slot: int16(slot), Button: int8(c.IntN(2)), Mode: mode})
			}
		case n < 84:
			p.push(in.CloseContainer{Container: func() int32 { id, _, _ := window(); return id }()})
		case n < 87:
			p.push(in.Input{Flags: 32}, in.Input{})
		case n < 91: // breaks it while others look into it
			breaks++
			r.do(func() {
				if e := r.byID(boat); e != nil {
					at := entities.Place{Level: r.entities.Level(e), Pos: e.Body.Pos}
					r.entities.Hurt(e, r.entities.Damage("minecraft:cactus"), 9)
					r.entities.Launch(at.Level, boats, at.Pos, 0)
				}
			})
		case n < 95: // takes it to another world with everybody in it
			trips++
			r.do(func() {
				e := r.byID(boat)
				if e == nil {
					return
				}
				to := r.main().level
				if r.entities.Level(e) == to {
					to = r.lands[1].level
				}
				r.arrive(e, entities.Place{Level: to, Pos: geom.Vec3{X: 8.5, Y: 4, Z: 8.5}}, entities.ThroughNether, &passage{})
			})
		case n < 98:
			quits++
			players[i] = r.join(p.name)
		default:
			r.do(func() {
				if who := p.personHere(); r.entities.Level(who.body.Entity) != r.main().level {
					home := r.start()
					who.session.Teleport(session.Place{Level: home.Level, Pos: home.Pos}, "PLUGIN")
				}
			})
		}
		for _, p := range players {
			for _, m := range p.read() {
				if m, ok := m.(*out.Position); ok {
					p.push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot}, in.Loaded{})
				}
			}
			p.got = nil
		}
		if c.IntN(3) == 0 {
			p.settle()
		}
		r.do(func() {
			if n := r.sum("minecraft:stone"); n != all {
				t.Fatalf("round %d: %d of %d stones after %d trips, %d visits and %d wrecks", round, n, all, trips, quits, breaks)
			}
		})
	}
	if testing.Verbose() {
		t.Logf("%d trips, %d quits, %d wrecks", trips, quits, breaks)
	}
	r.stop(server.ExitOK)
	if n := r.log.count("ERROR "); n != 0 {
		t.Errorf("%d errors: %q", n, r.log.lines)
	}
}

func (g *Game) byID(id int32) *entity.Entity {
	for l := range g.all() {
		if e := l.level.Ents.ByID(entity.ID(id)); e != nil {
			return e
		}
	}
	return nil
}

// personHere is person for the tick goroutine.
func (c *client) personHere() *person { return c.r.personOf(c.r.sessions.ByName(c.name).Body()) }

// TestCargoOfEveryVersion moves items between hoppers, chests and vehicles, and looks into them.
func TestCargoOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		r.must("tp Alice 3.5 4 6.5")
		a.confirm()
		moved := hear[event.InventoryMoveItem](h, nil)
		created, wrecked, placed := hear[event.CreatureSpawn](h, nil), hear[event.VehicleDestroy](h, nil), hear[event.EntityPlace](h, nil)
		holds := func(p geom.BlockPos, name key.Key) (n int32) {
			r.do(func() {
				for _, v := range r.blocks.Inventories(r.main().level, p, false) {
					for i := range v.Len() {
						if st := v.Get(i); st.Item == itemOf(r.data, name) {
							n += st.Count
						}
					}
				}
			})
			return n
		}
		carries := func(e *entity.Entity, name key.Key) (n int32) {
			r.do(func() {
				v := r.entities.Cargo(e)
				for i := range v.Len() {
					if st := v.Get(i); st.Item == itemOf(r.data, name) {
						n += st.Count
					}
				}
			})
			return n
		}

		// A hopper takes from the minecart above it and puts into the one below.
		r.must("setblock 2 5 2 minecraft:hopper[facing=down]")
		r.must("setblock 2 6 2 minecraft:rail")
		r.must("setblock 2 4 2 minecraft:rail")
		r.must(`summon minecraft:chest_minecart 2.5 6.1 2.5 {Items:[{Slot:4b,id:"minecraft:stone",count:3}]}`)
		r.must("summon minecraft:chest_minecart 2.5 4.1 2.5")
		var above, below *entity.Entity
		for _, e := range r.of("minecraft:chest_minecart") {
			if r.where(e).Y > 5 {
				above = e
			} else {
				below = e
			}
		}
		if above == nil || below == nil {
			t.Fatal("the minecarts did not appear")
		}
		r.until("the stones in the lower minecart", func() bool { return carries(below, "minecraft:stone") == 3 })
		if n := carries(above, "minecraft:stone"); n != 0 {
			t.Errorf("%d stones are left above", n)
		}
		r.do(func() {
			from, err := h.core.InvInfo((*moved)[0].From)
			if len(*moved) != 6 || err != nil || from.Holder != int32(above.ID) || from.Kind != "CHEST" || from.Size != 27 {
				t.Errorf("the plugins heard of %d moves, the first from %+v, %v", len(*moved), from, err)
			}
			id, err := h.core.EntityInventory(int32(below.ID), 0)
			if err != nil || h.core.InvSet(id, 26, item.Stack{Item: itemOf(r.data, "minecraft:diamond"), Count: 1}) != nil {
				t.Errorf("a plugin cannot use the inventory %d: %v", id, err)
			}
		})

		// A minecart presses a detector rail, and a comparator sees how full it is.
		r.must("setblock 12 4 2 minecraft:detector_rail")
		r.must("setblock 11 4 2 minecraft:comparator[facing=east]")
		r.must(`summon minecraft:chest_minecart 12.5 4.1 2.5 {Items:[{Slot:0b,id:"minecraft:stone",count:64}]}`)
		r.until("the comparator", func() bool {
			s, c := r.block(geom.BlockPos{X: 12, Y: 4, Z: 2}), r.block(geom.BlockPos{X: 11, Y: 4, Z: 2})
			pressed, _ := r.data.BlockOf(s).Value(s, "powered")
			lit, _ := r.data.BlockOf(c).Value(c, "powered")
			return pressed == "true" && lit == "true"
		})

		// A minecart with a hopper takes from a chest above it.
		r.must(`setblock 8 5 2 minecraft:chest{Items:[{Slot:0b,id:"minecraft:apple",count:2}]}`)
		r.must("setblock 8 4 2 minecraft:rail")
		r.must("summon minecraft:hopper_minecart 8.5 4.1 2.5")
		hopper := r.of("minecraft:hopper_minecart")[0]
		r.until("the apples in the minecart", func() bool { return carries(hopper, "minecraft:apple") == 2 })
		if n := holds(geom.BlockPos{X: 8, Y: 5, Z: 2}, "minecraft:apple"); n != 0 {
			t.Errorf("%d apples are left in the chest", n)
		}

		// Alice looks into the lower minecart, takes the stones, and hears when it is gone.
		a.push(in.Interact{Entity: int32(below.ID)})
		a.settle()
		window := last[*out.OpenScreen](a)
		if name := plain(window.Title); name != `{translate:"entity.minecraft.chest_minecart"}` {
			t.Errorf("the title is %s", name)
		}
		a.push(in.Click{Container: window.Container, Slot: 0, Mode: in.QuickMove})
		a.settle()
		r.do(func() {
			if r.entities.Cargo(below).Get(0).Count != 0 || who.screen.Inv.Get(8).Count != 3 {
				t.Errorf("Alice has %+v", who.screen.Inv.Get(8))
			}
			r.entities.Hurt(below, r.entities.Damage("minecraft:cactus"), 9)
		})
		a.settle()
		if m := last[*out.CloseScreen](a); m.Container != window.Container {
			t.Errorf("the window %d closes", m.Container)
		}
		if n := r.lying("minecraft:diamond"); n != 1 || len(*wrecked) != 1 {
			t.Errorf("%d diamonds lie around, the plugins heard of %d wrecks", n, len(*wrecked))
		}

		// She puts a named boat on the ground, and nobody can get one that a plugin forbids.
		r.must("clear Alice")
		r.must(`give Alice minecraft:oak_chest_boat[minecraft:custom_name="Titanic"]`)
		a.look(0, 60)
		before := len(*created)
		a.push(in.Use{})
		a.settle()
		boats := r.of("minecraft:oak_chest_boat")
		if len(boats) != 1 || len(*created) != before+1 || len(*placed) != 1 {
			t.Fatalf("%d boats, the plugins heard of %d and %d", len(boats), len(*created)-before, len(*placed))
		}
		a.push(in.Interact{Entity: int32(boats[0].ID)}, in.Command{Action: in.OpenVehicleInventory})
		a.settle()
		if m := last[*out.OpenScreen](a); m.Container == window.Container || plain(m.Title) != "Titanic" && plain(m.Title) != `"Titanic"` {
			t.Errorf("the window of the boat is %+v", m)
		}
	})
}

// TestVehiclesFollowTheirRiders takes a boat through a portal, and out of the game and back.
func TestVehiclesFollowTheirRiders(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		r.must("tp Alice 5.5 4 8.5")
		a.confirm()
		r.must(`summon minecraft:oak_chest_boat 5.5 4 8.5 {Items:[{Slot:3b,id:"minecraft:diamond",count:7}]}`)
		boat := r.of("minecraft:oak_chest_boat")[0]
		a.push(in.Interact{Entity: int32(boat.ID)})
		a.settle()
		a.push(in.Command{Action: in.OpenVehicleInventory})
		a.settle()
		window := last[*out.OpenScreen](a)
		r.must("fill 3 4 4 8 8 4 minecraft:obsidian")
		r.must("fill 4 5 4 7 7 4 minecraft:nether_portal[axis=x]")
		r.do(func() {
			r.entities.Move(boat, entities.Place{Level: r.main().level, Pos: geom.Vec3{X: 6, Y: 5, Z: 4.5}})
		})
		var there *entity.Entity
		r.until("the boat in the nether", func() bool {
			r.do(func() {
				if list := r.everywhere("minecraft:oak_chest_boat"); len(list) == 1 && list[0] != boat {
					there = list[0]
				}
			})
			return there != nil
		})
		a.confirm()
		a.settle()
		r.do(func() {
			if who.body.Vehicle != there.ID || r.entities.Level(who.body.Entity).Dim.Key != theNether {
				t.Errorf("Alice rides on %d in %s, the boat is %d", who.body.Vehicle, r.entities.Level(who.body.Entity).Dim.Key, there.ID)
			}
			if n := r.entities.Cargo(there).Get(3).Count; n != 7 {
				t.Errorf("%d diamonds arrive", n)
			}
			if w := who.screen.Window(); w.ID() == window.Container {
				t.Error("the old window is still open")
			}
		})
		if !has(a, func(m *out.Passengers) bool {
			return m.ID == int32(there.ID) && slices.Contains(m.Riders, int32(who.body.ID))
		}) {
			t.Error("the client does not learn that Alice rides")
		}
		a.push(in.Command{Action: in.OpenVehicleInventory})
		a.settle()

		// She leaves the game with the boat, and nobody else finds it.
		b := r.join("Bob")
		r.do(func() { who.session.Kick(text.Plain("bye")) })
		r.until("the end of the boat", func() (gone bool) {
			r.do(func() { gone = len(r.everywhere("minecraft:oak_chest_boat")) == 0 })
			return gone
		})
		b.settle()
		a = r.join("Alice")
		who = a.person()
		r.until("the ride", func() (rides bool) {
			r.do(func() { rides = who.body.Vehicle != 0 })
			return rides
		})
		r.do(func() {
			list := r.everywhere("minecraft:oak_chest_boat")
			if len(list) != 1 || list[0].ID != who.body.Vehicle || r.entities.Cargo(list[0]).Get(3).Count != 7 {
				t.Errorf("%d boats come back", len(list))
			}
		})
	})
}

// TestPluginsEmptyWhoLeaves has a plugin that takes the things of a player while it hears that what she rides goes with her.
func TestPluginsEmptyWhoLeaves(t *testing.T) {
	d := newDisk(testData())
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, nil)
	a := r.join("Alice")
	who := a.person()
	cow := r.put("minecraft:cow", geom.Vec3{X: 8, Y: 4, Z: 8})
	h.On(event.KindEntityLeaves, func(e event.Event) {
		if e.(*event.EntityLeaves).ID == int32(cow.ID) {
			st := who.body.Inventory.Get(0)
			who.body.Inventory.Set(0, item.Stack{})
			r.entities.DropItem(r.main().level, geom.Vec3{X: 8, Y: 4, Z: 8}, geom.Vec3{}, st, 0)
		}
	})
	r.do(func() {
		who.body.Inventory.Set(0, item.Stack{Item: r.data.ID("minecraft:item", "minecraft:stone"), Count: 3})
		if !r.entities.Seat(who.body.Entity, cow) {
			t.Fatal("Alice does not ride")
		}
		who.session.Kick(text.Plain("bye"))
	})
	saved, err := r.sessions.Saved(t.Context(), idOf("Alice"))
	if err != nil {
		t.Fatal(err)
	}
	if n := amount(saved, "minecraft:stone"); n != 0 || len(r.of("minecraft:item")) != 1 {
		t.Errorf("%d stones are in the file, although they lie on the ground", n)
	}
	if _, rides := saved.Compound("RootVehicle"); !rides {
		t.Error("the cow is not in the file")
	}
}
