package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
)

// host has functions of a test in the place of plugins. The tick goroutine calls everything here.
type host struct {
	fake.Plugins
	worlds, players []string
	lines           []string
	touched         int
	own             string // the only command that the plugins have
	dead            bool   // it runs no commands any more
	run             func(sender int32)
	added           func(world string)
	under           *string // the generator below that of the plugins, nil when they have none
	core            plugapi.Core
	asked           func(about string) // may be nil
}

func (h *host) asks(about string) {
	if h.asked != nil {
		h.asked(about)
	}
}

func (*host) Boot([]byte, string, string) error                            { return nil }
func (*host) Load() ([]string, error)                                      { return nil, nil }
func (*host) Discover([]plugapi.PackInfo) (d plugapi.Discovery, err error) { return d, nil }
func (*host) Fits(int32, item.Stack) (bool, error)                         { return false, nil }
func (*host) Compose([]byte, bool) ([]byte, error)                         { return nil, nil }
func (*host) Enable(bool) error                                            { return nil }
func (*host) Heartbeat(int64) error                                        { return nil }
func (*host) Disable() error                                               { return nil }
func (*host) WorldRemoved(int32) error                                     { return nil }
func (h *host) Generator(_, name, wanted string) (*string, error) {
	h.lines = append(h.lines, wanted+" for "+name)
	h.asks("the generator of " + name)
	return h.under, nil
}
func (h *host) SignCommand(p int32, _ geom.BlockPos, _ bool, line string) (*string, error) {
	if h.lines = append(h.lines, "sign: "+line); line == h.own {
		h.run(p)
		return nil, nil
	}
	return &line, nil
}
func (*host) EntityGone(int32, plugapi.Why, plugapi.EntityInfo, float64, float64) error { return nil }
func (*host) Done(int64, bool) error                                                    { return nil }
func (*host) Turn() error                                                               { return nil }
func (*host) Dump() error                                                               { return nil }
func (*host) OpChanged([16]byte, bool) error                                            { return nil }
func (h *host) WorldAdded(w plugapi.WorldInfo) error {
	if h.worlds = append(h.worlds, w.Name); h.added != nil {
		h.added(w.Name)
	}
	return nil
}
func (h *host) PlayerAdded(p plugapi.PlayerInfo) error {
	h.players = append(h.players, p.Name)
	return nil
}
func (h *host) Tree(int32) ([]plugapi.Node, error) { h.asks("commands"); return nil, nil }
func (h *host) Complete(_ int32, line string) ([]string, error) {
	h.asks("words")
	return []string{line + "!"}, nil
}
func (h *host) Touch(int32, int32, int32, int32) uint32 { h.touched++; return uint32(h.touched) }
func (h *host) Command(sender int32, line string) (bool, error) {
	if h.dead {
		return false, errors.New("the plugins are gone")
	}
	h.lines = append(h.lines, line)
	if line == h.own {
		if h.run != nil {
			h.run(sender)
		}
		return true, nil
	}
	list, err := h.core.ServerCommands()
	if err != nil || !slices.ContainsFunc(list, func(c plugapi.CoreCommand) bool { return c.Name == labelOf(line) }) {
		return false, err
	}
	_, err = h.core.ServerDispatch(sender, line)
	return true, err
}

func startWithPlugins(t *testing.T, d *disk) (*rig, *host) {
	t.Helper()
	h := &host{own: "greet"}
	return startWithHost(t, d, h, nil), h
}

func startWithHost(t *testing.T, d *disk, h *host, change func(*Options)) *rig {
	t.Helper()
	return startWith(t, d, func(o *Options) {
		o.Plugins = &Plugins{Bus: h, Host: func() plugapi.Host { return h }, Touch: h.Touch, Properties: plugapi.Properties{Port: 25565}}
		if change != nil {
			change(o)
		}
	}, func(g *Game) { h.core = g.API().Core() })
}

// hear keeps the events of a kind. change may be nil and runs before the event is kept.
func hear[E any, P interface {
	*E
	event.Event
}](h *host, change func(P)) *[]E {
	var heard []E
	h.On(P(new(E)).Kind(), func(e event.Event) {
		if change != nil {
			change(e.(P))
		}
		heard = append(heard, *e.(P))
	})
	return &heard
}

func (r *rig) hold(who *person, slot int, name key.Key, n int32) {
	r.Helper()
	r.do(func() { who.screen.Inv.Set(slot, item.Stack{Item: itemOf(r.disk.data, name), Count: n}) })
}

func TestPluginsSeeThePreviousKeys(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	p := a.person().body
	reported := int32(-1)
	r.do(func() {
		r.sessions.ReportPlayers(port.PlayerReports{Input: func(id, keys, slot int32) {
			if id == int32(p.ID) {
				reported = keys
			}
		}})
	})
	check := func() {
		if reported != int32(p.Keys) {
			t.Errorf("reported %d, current keys %d", reported, p.Keys)
		}
	}
	var events []string
	h.On(event.KindPlayerInput, func(e event.Event) {
		check()
		events = append(events, fmt.Sprintf("input %d to %d", p.Keys, e.(*event.PlayerInput).Keys))
	})
	h.On(event.KindPlayerToggle, func(e event.Event) {
		x := e.(*event.PlayerToggle)
		if plugapi.Toggle(x.What) == plugapi.ToggleSneak {
			check()
			events = append(events, fmt.Sprintf("sneak %t at %d", x.On, p.Keys))
			x.Cancelled = x.On
		}
	})
	a.settle()
	// The cancelled key stays down. Holding it or changing another key must not try again.
	a.push(in.Input{Flags: 32}, in.Input{Flags: 32}, in.Input{Flags: 33}, in.Input{Flags: 33 | 128})
	a.settle()
	r.do(func() {
		if p.Keys != 33 || p.Flag(r.sharedFlags, bitSneaking) {
			t.Errorf("keys %d after cancelling sneak", p.Keys)
		}
	})
	a.push(in.Input{Flags: 1}, in.Input{Flags: 65})
	a.settle()
	r.do(func() {
		check()
		r.sessions.ReportPlayers(port.PlayerReports{})
	})
	want := []string{"input 0 to 32", "sneak true at 0", "input 32 to 33", "input 33 to 1", "sneak false at 33", "input 1 to 65"}
	if !slices.Equal(events, want) {
		t.Errorf("got %v, want %v", events, want)
	}
}

func TestPluginsGuardBlocks(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	who, p := a.person(), a.at()
	stone := stateOf(d.data, "minecraft:stone")
	at := geom.BlockPos{X: int32(p.X) + 1, Y: 3, Z: int32(p.Z)}
	refuse := true

	clicks := hear(h, func(e *event.PlayerInteract) { e.Cancelled = refuse })
	broken := hear(h, func(e *event.BlockBreak) { e.Cancelled = refuse })
	placed := hear(h, func(e *event.BlockPlace) { e.Cancelled = refuse })
	r.run("gamemode creative Alice")
	dig := func() { a.push(in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up, Seq: 1}, in.Swing{}); a.settle() }
	a.read()
	a.got = nil
	dig()
	if len(*clicks) != 1 || (*clicks)[0].Action != uint8(plugapi.ActionLeftClickBlock) || (*clicks)[0].Block != at || len(*broken) != 0 {
		t.Fatalf("the plugins heard of the clicks %+v and the blocks %+v", *clicks, *broken)
	}
	if r.block(at) != stone || !has(a, func(m *out.BlockChange) bool { return m.Pos == at && m.State == stone }) {
		t.Error("the refused block is gone, or the client believes so")
	}
	refuse = false
	h.On(event.KindBlockBreak, func(e event.Event) { e.(*event.BlockBreak).Cancelled = true })
	if dig(); len(*broken) != 1 || r.block(at) != stone {
		t.Errorf("the block is %d after %+v", r.block(at), *broken)
	}

	r.hold(who, 0, "minecraft:stone", 5)
	*clicks, refuse = nil, true
	use := in.UseOn{Pos: at, Face: geom.Up, Seq: 2}
	a.push(use, in.Use{Seq: 3})
	a.settle()
	if len(*clicks) != 1 || (*clicks)[0].Action != uint8(plugapi.ActionRightClickBlock) || len(*placed) != 0 {
		t.Errorf("one click on a block is heard as %+v and %+v", *clicks, *placed)
	}
	refuse = false
	h.On(event.KindBlockPlace, func(e event.Event) { e.(*event.BlockPlace).Cancelled = true })
	a.got = nil
	a.push(use)
	a.settle()
	above := geom.BlockPos{X: at.X, Y: 4, Z: at.Z}
	if len(*placed) != 1 || (*placed)[0].Block != above || r.block(above) != 0 || !has(a, func(*out.Contents) bool { return true }) {
		t.Errorf("a refused block stands there or was taken from the client: %+v", *placed)
	}
}

// TestPluginsDoNotHearOfFarBlocks: they would sell from any shop and load any land for a client that only claims to click there.
func TestPluginsDoNotHearOfFarBlocks(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	clicks := hear[event.PlayerInteract](h, nil)
	at := a.at()
	for _, far := range []geom.BlockPos{{X: int32(at.X) + 12, Y: 3, Z: int32(at.Z)}, {X: 29_000_000, Y: 3}, {X: int32(at.X), Y: -2000, Z: int32(at.Z)}} {
		a.push(in.Dig{Action: in.StartDig, Pos: far, Seq: 1}, in.Dig{Action: in.FinishDig, Pos: far, Seq: 2}, in.UseOn{Pos: far, Seq: 3})
	}
	a.settle()
	if len(*clicks) != 0 {
		t.Errorf("the plugins hear of %+v", *clicks)
	}
	a.push(in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: int32(at.X), Y: int32(at.Y) - 1, Z: int32(at.Z)}, Seq: 4})
	a.settle()
	if len(*clicks) != 1 {
		t.Errorf("the plugins hear of %+v, not of the block below the feet", *clicks)
	}
}

func TestPluginsSeeAttributeChanges(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		current := map[int32]int32{}
		reports := port.PlayerReports{Attributes: func(id, revision int32) { current[id] = revision }}
		r.do(func() { r.sessions.ReportPlayers(reports) })
		a := r.join("Alice")
		who := a.person()
		id := int32(who.body.ID)
		damage := r.disk.data.ID("minecraft:attribute", "minecraft:attack_damage")
		var last int32
		advanced := func(what string) {
			t.Helper()
			if current[id] <= last {
				t.Errorf("%s: revision %d after %d", what, current[id], last)
			}
			last = current[id]
		}
		r.do(func() {
			advanced("join")
			if err := h.core.EntitySetAttribute(id, int32(damage), 2); err != nil {
				t.Error(err)
			}
			advanced("base")
		})
		r.hold(who, 0, "minecraft:diamond_sword", 1)
		a.settle()
		r.do(func() {
			advanced("equip")
			if who.body.Value(damage) <= 2 {
				t.Error("the sword did not increase attack damage")
			}
			r.entities.Select(who.body, 1)
		})
		a.settle()
		r.do(func() {
			defer r.sessions.ReportPlayers(port.PlayerReports{})
			advanced("switch slots")
			if who.body.Value(damage) != 2 {
				t.Error("attack damage survived the sword")
			}
			who.session.Kick(text.Plain("away"))
			if current[id] != -1 {
				t.Error("attributes survived the player")
			}
		})
	})
}

func TestPluginsSeeInventoryChanges(t *testing.T) {
	d := newDisk(testData())
	r, _ := startWithPlugins(t, d)
	current := map[int32]int32{}
	reports := port.PlayerReports{Inventory: func(id, revision int32) { current[id] = revision }}
	r.do(func() { r.sessions.ReportPlayers(reports) })
	a := r.join("Alice")
	who := a.person()
	r.do(func() {
		defer r.sessions.ReportPlayers(port.PlayerReports{})
		inv := who.screen.Inv
		id := int32(who.session.Body().ID)
		check := func() {
			t.Helper()
			if got := current[id]; got != int32(inv.Rev())+1 {
				t.Errorf("reported %d, revision %d", got, inv.Rev())
			}
		}
		check()
		before := current[id]
		inv.Set(4, inv.Get(4))
		check()
		if current[id] == before {
			t.Error("an equal replacement did not advance the revision")
		}
		if mask := who.session.ReplacedSlots(uint64(before)); mask != 1<<4 {
			t.Errorf("slots after replacement: %x", mask)
		}
		r.sessions.ReportPlayers(port.PlayerReports{})
		inv.Set(inventory.Offhand, item.Stack{})
		if current[id] != before+1 {
			t.Error("a closed host received an update")
		}
		r.sessions.ReportPlayers(reports)
		check()
		who.session.Kick(text.Plain("away"))
		if current[id] != -1 {
			t.Error("revision survived the player")
		}
	})
}

// TestHandsInEvents changes what a player holds, or kills it, while plugins hear of its deed.
func TestHandsInEvents(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	who, at := a.person(), a.at()
	stone := stateOf(d.data, "minecraft:stone")
	var during func()
	hear(h, func(*event.PlayerSwapHands) { during() })
	hear(h, func(*event.BlockPlace) { during() })
	holds := func(slot int, want int32) {
		t.Helper()
		r.do(func() {
			if n := who.screen.Inv.Get(slot).Count; n != want {
				t.Errorf("slot %d has %d, not %d", slot, n, want)
			}
		})
	}
	r.hold(who, 0, "minecraft:stone", 5)
	r.hold(who, inventory.Offhand, "minecraft:glass", 2)
	during = func() { who.screen.Inv.Set(0, item.Stack{}) }
	a.push(in.Dig{Action: in.SwapHands})
	a.settle()
	holds(0, 2)
	holds(inventory.Offhand, 0)

	place := func(z int32) bool {
		on := geom.BlockPos{X: int32(at.X), Y: 3, Z: int32(at.Z) + z}
		a.push(in.UseOn{Pos: on, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 1})
		a.settle()
		on.Y++
		return r.block(on) == stone
	}
	r.hold(who, 0, "minecraft:stone", 5)
	r.hold(who, 3, "minecraft:glass", 5)
	during = func() { r.entities.Select(who.body, 3) }
	if !place(2) {
		t.Error("the block is not there")
	}
	holds(0, 4)
	holds(3, 5)
	r.do(func() { r.entities.Select(who.body, 0) })
	during = func() { r.entities.Kill(who.body.Entity) }
	if place(3) {
		t.Error("somebody dead places a block")
	}
	a.push(in.Respawn{})
	a.confirm()
	at = a.at()
	r.hold(who, 0, "minecraft:stone", 5)
	during = func() { who.session.Kick(text.Plain("away")) }
	if place(1) {
		t.Error("somebody places a block who was kicked for it")
	}
	if who := r.sessions.ByName("Alice"); who != nil {
		t.Error("Alice is still here")
	}
}

// TestBlocksAreUsedUpBeforeAnybodyHears kills or kicks somebody who places a block, in the events that come before and after it is there.
func TestBlocksAreUsedUpBeforeAnybodyHears(t *testing.T) {
	for _, kills := range []bool{false, true} {
		for _, kind := range []event.Kind{event.KindBlockFits, event.KindBlockPhysics, event.KindStatisticGrow} {
			t.Run(fmt.Sprint(kind, " kills ", kills), func(t *testing.T) {
				d := newDisk(testData())
				r, h := startWithPlugins(t, d)
				a := r.join("Alice")
				who, at, stone := a.person(), a.at(), stateOf(d.data, "minecraft:stone")
				armed, heard := false, false
				on := geom.BlockPos{X: int32(at.X), Y: 3, Z: int32(at.Z) + 2}
				r.hold(who, 0, "minecraft:stone", 5)
				h.On(kind, func(event.Event) {
					if heard || !armed {
						return
					}
					if heard = true; kills {
						r.entities.Kill(who.body.Entity)
					} else {
						who.session.Kick(text.Plain("away"))
					}
				})
				a.settle() // the rarer events are only told once the server knows that somebody listens
				r.do(func() { armed = true })
				a.push(in.UseOn{Pos: on, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 1})
				n := 0
				if kills {
					a.settle()
				} else {
					r.until("the inventory", func() bool { c, _ := d.players.Load(t.Context(), idOf("Alice")); return c != nil })
					c, _ := d.players.Load(t.Context(), idOf("Alice"))
					n = amount(c, "minecraft:stone")
				}
				on.Y++
				if r.block(on) == stone {
					n++
				}
				r.do(func() {
					r.main().level.Ents.InBox(everywhere, func(e *entity.Entity) bool {
						if e != who.body.Entity {
							n += amount(population{r.Game}.Save(e), "minecraft:stone")
						}
						return true
					})
				})
				if !heard || n != 5 {
					t.Errorf("5 stones became %d, heard: %v", n, heard)
				}
			})
		}
	}
}

// TestKickedWhileDropping sends a player away while plugins hear that it drops something. Afterwards everything is there once.
func TestKickedWhileDropping(t *testing.T) {
	for name, deed := range map[string][]in.Message{
		"out of the hand":   {in.Dig{Action: in.DropOne}},
		"out of the window": {in.Click{Container: 0, Slot: 36, Mode: in.Throw}},
		"from the cursor":   {in.Click{Container: 0, Slot: 36, Mode: in.Pickup}, in.CloseContainer{}},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDisk(testData())
			r, h := startWithPlugins(t, d)
			a := r.join("Alice")
			who, main := a.person(), r.main().level
			kick := func() { who.session.Kick(text.Plain("away")) }
			hear(h, func(*event.InventoryClick) {
				if len(deed) == 1 {
					kick()
				}
			})
			hear(h, func(*event.InventoryClose) { kick() })
			hear(h, func(*event.PlayerDropItem) { kick() })
			r.hold(who, 0, "minecraft:stone", 5)
			a.push(deed...)
			r.until("the inventory", func() bool { c, _ := d.players.Load(t.Context(), idOf("Alice")); return c != nil })
			c, _ := d.players.Load(t.Context(), idOf("Alice"))
			n := amount(c, "minecraft:stone")
			r.do(func() {
				main.Ents.InBox(everywhere, func(e *entity.Entity) bool { n += amount(population{r.Game}.Save(e), "minecraft:stone"); return true })
			})
			if n != 5 {
				t.Errorf("5 stones became %d", n)
			}
		})
	}
}

func TestPluginsHearOfHands(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a, b := r.join("Alice"), r.join("Bob")
	who := a.person()
	if len(h.players) != 2 || len(h.worlds) != 2 {
		t.Errorf("the plugins know the players %q and the worlds %q", h.players, h.worlds)
	}
	clicks := hear[event.PlayerInteract](h, nil)
	met := hear[event.PlayerInteractEntity](h, nil)
	sent := hear[event.PluginMessage](h, nil)
	selected := int32(-1)
	r.do(func() {
		r.sessions.ReportPlayers(port.PlayerReports{Input: func(id, keys, slot int32) {
			if id == int32(who.body.ID) {
				selected = slot
			}
		}})
		if selected != 0 {
			t.Errorf("initial hotbar slot %d", selected)
		}
	})
	hear(h, func(e *event.PlayerItemHeld) {
		if selected != int32(who.body.Held) {
			t.Errorf("slot changed before the event")
		}
		e.Cancelled = e.To == 4
	})
	swapped := hear(h, func(e *event.PlayerSwapHands) { e.Off = item.Stack{} })

	a.push(in.HeldSlot{Slot: 3}, in.HeldSlot{Slot: 4})
	a.settle()
	r.do(func() {
		defer r.sessions.ReportPlayers(port.PlayerReports{})
		if selected != 3 {
			t.Errorf("selected %d after cancelled change", selected)
		}
		for _, slot := range []int32{6, 3} {
			if err := h.core.EntitySetNumber(int32(who.body.ID), uint16(plugapi.NumHeldSlot), float64(slot)); err != nil || selected != slot {
				t.Errorf("set slot %d: reported %d, %v", slot, selected, err)
			}
		}
	})
	if who.body.Held != 3 || last[*out.HeldSlot](a).Slot != 3 {
		t.Errorf("Alice holds slot %d and believes in %d", who.body.Held, last[*out.HeldSlot](a).Slot)
	}
	r.hold(who, 3, "minecraft:stone", 5)
	r.hold(who, inventory.Offhand, "minecraft:glass", 2)
	a.push(in.Dig{Action: in.SwapHands})
	a.settle()
	r.do(func() {
		main, off := who.screen.Inv.Get(3), who.screen.Inv.Get(inventory.Offhand)
		if len(*swapped) != 1 || main.Item != itemOf(d.data, "minecraft:glass") || !off.Empty() {
			t.Errorf("Alice holds %+v and %+v", main, off)
		}
	})

	a.push(in.Move{Rot: geom.Rot{Pitch: -90}, HasRot: true, OnGround: true}, in.TickEnd{})
	a.settle()
	*clicks = nil
	a.push(in.Swing{})
	a.settle()
	a.push(in.Use{})
	a.settle()
	a.push(in.Swing{Off: true})
	a.settle()
	if len(*clicks) != 2 || (*clicks)[0].Action != uint8(plugapi.ActionLeftClickAir) || (*clicks)[1].Action != uint8(plugapi.ActionRightClickAir) {
		t.Errorf("a look into the sky: %+v", *clicks)
	}
	a.push(in.Move{Rot: geom.Rot{Pitch: 90}, HasRot: true, OnGround: true}, in.TickEnd{})
	a.settle()
	*clicks = nil
	a.push(in.Swing{})
	a.settle()
	if len(*clicks) != 0 {
		t.Errorf("a look at the ground: %+v", *clicks)
	}

	other := b.person()
	a.push(in.Interact{Entity: int32(other.body.ID)}, in.Interact{Entity: int32(who.body.ID)}, in.Interact{Entity: 4711})
	a.settle()
	if len(*met) != 2 || (*met)[0].ID != int32(other.body.ID) {
		t.Errorf("Alice has met %+v", *met)
	}
	r.run("tp Bob 30 4 30")
	a.push(in.Interact{Entity: int32(other.body.ID)}, in.Payload{Channel: "minecraft:register", Data: []byte("a:b")})
	a.settle()
	if len(*met) != 2 || len(*sent) != 1 || (*sent)[0].Channel != "minecraft:register" {
		t.Errorf("Alice reaches too far, or her message was lost: %+v, %+v", *met, *sent)
	}
}

// The plugin host has to ask for every block in chunks that it does not find.
func TestPluginsSeeTheWorlds(t *testing.T) {
	front := make([]uint64, world.DirectorySize(1<<20)/8)
	b := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(front))), 8*len(front))
	h := &host{own: "greet"}
	r := startWithHost(t, newDisk(testData()), h, func(o *Options) {
		listed, err := world.NewDirectory(b, o.Slots)
		if err != nil {
			t.Fatal(err)
		}
		o.Plugins.Worlds = listed
	})
	a := r.join("Alice")
	at := a.at().Chunk()
	seen, err := worldtest.NewReader(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.do(func() {
		if _, _, listed := seen.Listed(0, at); !listed {
			t.Errorf("chunk %v is not listed", at)
		}
		if _, _, listed := seen.Listed(1, at); listed {
			t.Errorf("chunk %v is also listed in the nether", at)
		}
	})
}

func TestPluginsChangeBlocks(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	stone, chest := stateOf(d.data, "minecraft:stone"), stateOf(d.data, "minecraft:chest")
	at := geom.BlockPos{X: int32(a.at().X) + 2, Y: 4, Z: int32(a.at().Z)}
	opened := hear[event.InventoryOpen](h, nil)
	r.do(func() {
		core := r.API().Core()
		before := h.touched
		if _, err := core.BlockSet(0, at, chest, true); err != nil || h.touched == before {
			t.Errorf("the chest: %v, %d changes", err, h.touched-before)
		}
		id, err := core.BlockInventory(0, at, true)
		if err != nil || id < 0 {
			t.Fatalf("the inventory of the chest is %d, %v", id, err)
		}
		if err := core.InvSet(id, 3, item.Stack{Item: itemOf(d.data, "minecraft:glass"), Count: 7}); err != nil {
			t.Error(err)
		}
		saved := r.blocks.Saved(r.main().level, at)
		if list, _ := saved.List("Items"); list.Len() != 1 {
			t.Errorf("the chest is saved as %v", nbt.Format(saved))
		}
		if v, err := core.BlockView(0, at); err != nil || v.Data == nil {
			t.Errorf("the plugins see %+v, %v", v, err)
		}
		if n, err := core.BlockSetMany(0, []plugapi.BlockSet{{X: at.X, Y: 6, Z: at.Z, S: stone}, {X: at.X, Y: 7, Z: at.Z, S: stone}}, true); n != 2 || err != nil {
			t.Errorf("%d blocks changed, %v", n, err)
		}
		if drops, err := core.BlockDrops(0, geom.BlockPos{X: at.X, Y: 6, Z: at.Z}, item.Stack{}, true, -1); len(drops) != 1 || err != nil {
			t.Errorf("a stone leaves %v, %v", drops, err)
		}
		if ok, err := core.BlockBreakNaturally(0, geom.BlockPos{X: at.X, Y: 6, Z: at.Z}, item.Stack{}, true); !ok || err != nil {
			t.Errorf("a stone breaks: %v, %v", ok, err)
		}
		if ok, err := core.WorldExplode(plugapi.Loc{X: float64(at.X), Y: 30, Z: float64(at.Z)}, 1, false, false, -1); !ok || err != nil {
			t.Errorf("an explosion: %v, %v", ok, err)
		}
	})
	a.push(in.UseOn{Pos: at, Face: geom.Up, Seq: 1})
	a.settle()
	if len(*opened) != 1 || last[*out.OpenScreen](a).Menu != d.data.ID("minecraft:menu", "minecraft:generic_9x3") {
		t.Fatalf("the chest opens as %+v", *opened)
	}
	r.do(func() {
		core := r.API().Core()
		view, err := core.ViewInfo(int32(a.r.people[0].body.ID))
		if err != nil {
			t.Fatal(err)
		}
		info, err := core.InvInfo(view.Top)
		if err != nil || info.Kind != "CHEST" || info.At == nil || info.At.X != float64(at.X) {
			t.Errorf("the plugins see the window over %+v, %v", info, err)
		}
		r.people[0].screen.Close(container.ByPlugin)
	})
}

// TestPluginsKeepChestsOfChunksThatLeave has a plugin that holds the inventory of a chest all the time.
func TestPluginsKeepChestsOfChunksThatLeave(t *testing.T) {
	d := newDisk(testData())
	r, _ := startWithPlugins(t, d)
	at, glass := geom.BlockPos{X: 404, Y: 4, Z: 4}, itemOf(d.data, "minecraft:glass")
	inside := func(what string, id int32, want ...int32) {
		t.Helper()
		all, err := r.API().Core().InvAll(id)
		var got []int32
		for _, s := range all {
			if !s.Empty() {
				got = append(got, s.Count)
			}
		}
		if !slices.Equal(got, want) || err != nil {
			t.Errorf("%s the plugin sees %v, %v", what, got, err)
		}
	}
	var id int32
	r.do(func() {
		core := r.API().Core()
		if _, err := core.BlockSet(0, at, stateOf(d.data, "minecraft:chest"), true); err != nil {
			t.Fatal(err)
		}
		id, _ = core.BlockInventory(0, at, true)
		if err := core.InvSet(id, 3, item.Stack{Item: glass, Count: 7}); err != nil {
			t.Error(err)
		}
		if gone, err := core.WorldChunk(0, at.X>>4, at.Z>>4, false); !gone || err != nil {
			t.Fatalf("the chunk goes: %t, %v", gone, err)
		}
	})
	r.until("the end of the chunk", func() bool { return !r.hasChunk(at.Chunk()) })
	r.do(func() {
		core := r.API().Core()
		inside("without the chunk", id, 7)
		if err := core.InvSet(id, 5, item.Stack{Item: glass, Count: 2}); err != nil {
			t.Error(err)
		}
		inside("with the chunk", id, 7, 2)
		if saved := r.blocks.Saved(r.main().level, at); saved == nil {
			t.Error("the chest has not come back")
		} else if list, _ := saved.List("Items"); list.Len() != 2 {
			t.Errorf("the chest is saved as %v", nbt.Format(saved))
		}
		if now, err := core.BlockInventory(0, at, true); now != id || err != nil {
			t.Errorf("the inventory %d has become %d, %v", id, now, err)
		}
		if ok, err := core.BlockBreakNaturally(0, at, item.Stack{}, true); !ok || err != nil {
			t.Errorf("the chest breaks: %t, %v", ok, err)
		}
		inside("once it is broken", id)
	})
}

func TestPluginsUseBlocksAndLoot(t *testing.T) {
	d := newDisk(testData())
	r, _ := startWithPlugins(t, d)
	a := r.join("Alice")
	at := geom.BlockPos{X: int32(a.at().X) + 2, Y: 4, Z: int32(a.at().Z)}
	id := int32(a.person().body.ID)
	const none = -1
	r.do(func() {
		core := r.API().Core()
		if _, err := core.BlockSet(0, at, stateOf(d.data, "minecraft:chest"), true); err != nil {
			t.Error(err)
		}
		if ok, err := core.PlayerEditSign(id, at, true); ok || err != nil {
			t.Errorf("a chest as a sign: %v, %v", ok, err)
		}
		if ok, err := core.BlockLid(0, at, true); !ok || err != nil {
			t.Errorf("the lid of a chest: %v, %v", ok, err)
		}
		if ok, err := core.BlockFertilize(0, at); ok || err != nil {
			t.Errorf("a chest grows: %v, %v", ok, err)
		}
		if n, err := core.BlockPower(0, at, 255, false); n != 0 || err != nil {
			t.Errorf("a chest has the power %d, %v", n, err)
		}
		if ok, _ := core.LootKnown("minecraft:blocks/stone"); !ok {
			t.Error("a loot table is unknown")
		}
		if ok, _ := core.LootKnown("minecraft:nothing"); ok {
			t.Error("a loot table that does not exist is known")
		}
		if v, err := core.ServerGet("lootValues:minecraft:nothing"); err != nil || nbt.Format(v) != "{}" {
			t.Errorf("a loot table that does not exist needs %v, %v", v, err)
		}
		where := plugapi.Loc{X: float64(at.X), Y: 4, Z: float64(at.Z)}
		if list, err := core.LootRoll("minecraft:blocks/stone", where, 5, none, id, 1); len(list) != 1 || err != nil {
			t.Errorf("loot %v, %v", list, err)
		}
		if _, err := core.LootRoll("minecraft:nothing", where, 5, none, none, 0); !errors.Is(err, plugapi.ErrArgument) {
			t.Errorf("loot of nothing: %v", err)
		}
		if _, err := core.WorldTree(where, 200, 1); !errors.Is(err, plugapi.ErrUnsupported) {
			t.Errorf("a tree that does not exist: %v", err)
		}
	})
}

// TestPluginsOpenChestsWithTheirLids: a window that a plugin opens over a chest moves its lid as on Paper, but not for spectators.
func TestPluginsOpenChestsWithTheirLids(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a, b := r.join("Alice"), r.join("Bob")
	here := geom.BlockPos{X: int32(a.at().X) + 2, Y: 4, Z: int32(a.at().Z)}
	a.push(in.BatchDone{ChunksPerTick: 64})
	alice, bob := a.person(), b.person()
	r.until("the land", func() (there bool) {
		r.do(func() { there = alice.session.Viewer().Has(here.Chunk()) })
		return there
	})
	var chest int32
	r.do(func() {
		r.blocks.Set(r.main().level, here, stateOf(d.data, "minecraft:chest"), true)
		r.entities.SetMode(bob.body, entities.Spectator)
		var err error
		if chest, err = h.core.BlockInventory(0, here, true); err != nil {
			t.Error(err)
		}
	})
	opens := func(p *person) {
		t.Helper()
		r.do(func() {
			if view, err := h.core.ViewOpen(int32(p.body.ID), chest, text.Plain("Chest")); view <= 0 || err != nil {
				t.Errorf("the window %d: %v", view, err)
			}
		})
	}
	lid := func() (seen []uint8) {
		a.settle()
		for _, m := range a.read() {
			if m, ok := m.(*out.BlockEvent); ok && m.Pos == here && m.A == 1 {
				seen = append(seen, m.B)
			}
		}
		return seen
	}
	opens(bob)
	if seen := lid(); len(seen) != 0 {
		t.Errorf("a spectator moves the lid: %v", seen)
	}
	opens(alice)
	if seen := lid(); !slices.Equal(seen, []uint8{1}) {
		t.Errorf("the lid is at %v when Alice looks in", seen)
	}
	r.do(func() { bob.screen.Close(container.Died); alice.screen.Close(container.Died) })
	if seen := lid(); !slices.Equal(seen, []uint8{1, 0}) {
		t.Errorf("the lid is at %v when nobody looks in any more", seen)
	}
}

func TestPluginsCountForThoseWhoAreAway(t *testing.T) {
	r := startWithHost(t, newDisk(testData()), &host{}, func(o *Options) { o.Statistics = true })
	id := r.join("Alice").person().body.UUID
	const kind, walked = "minecraft:custom", "minecraft:walk_one_cm"
	r.do(func() {
		core := r.API().Core()
		if err := core.ServerSetStat(id, kind, walked, 5); err != nil {
			t.Error(err)
		}
		if n, err := core.PlayerStat(int32(r.people[0].body.ID), kind, walked); n != 5 || err != nil {
			t.Errorf("%d while she is here, %v", n, err)
		}
	})
	count := func(want int32) {
		t.Helper()
		r.do(func() {
			core := r.API().Core()
			if err := core.ServerSetStat(id, kind, walked, want); err != nil {
				t.Error(err)
			}
			file, err := core.ServerOffline(id)
			c, _ := file.(*nbt.Compound)
			all, _ := c.Compound("stats")
			counts, _ := all.Compound(kind)
			if n, _ := counts.Int32(walked); n != want || err != nil {
				t.Errorf("%d, not %d, %v", n, want, err)
			}
			if err := core.ServerSetStat([16]byte{1}, kind, walked, 1); !errors.Is(err, plugapi.ErrState) {
				t.Errorf("somebody who was never here: %v", err)
			}
		})
	}
	r.run("kick Alice")
	r.until("the goodbye", func() bool { return r.log.count("left the game") > 0 })
	count(12)
}

func TestConsoleOfPlugins(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	r.Execute("greet")
	r.Execute("nonsense")
	r.until("the answer", func() bool { return r.log.count("command.unknown.command") == 1 })
	if !slices.Equal(h.lines, []string{"greet", "nonsense"}) {
		t.Errorf("the plugins got %q", h.lines)
	}
	if list := r.Complete(t.Context(), "gre"); !slices.Equal(list, []string{"gre!"}) {
		t.Errorf("completed to %q", list)
	}
	r.Execute("/stop")
	r.until("the end", func() bool { return r.log.count("Everything is saved") == 1 })
	if slices.Contains(h.lines, "/stop") {
		t.Error("the end of the server depends on the plugins")
	}
}

// TestAnswersToSomebodyOutside: plugins answer at once, a moment later from another thread, or when nobody listens any more.
func TestAnswersToSomebodyOutside(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	tell := func(to plugapi.Core, sender int32, words string) {
		if err := to.PlayerMessage(sender, text.Plain(words), false); err != nil {
			t.Error(err)
		}
	}
	var guests []int32
	r.do(func() {
		h.run = func(sender int32) {
			guests = append(guests, sender)
			tell(h.core, sender, "Hello")
			go func() {
				time.Sleep(20 * time.Millisecond)
				tell(r.API().Async(), sender, "Goodbye")
			}()
		}
	})
	for range 2 {
		said := r.Remote(t.Context(), "greet")
		for n := 0; n < 10 && said == "Hello\n"; n++ { // a busy machine was too late with the other one
			said = r.Remote(t.Context(), "greet")
		}
		if said != "Hello\nGoodbye\n" {
			t.Errorf("greet answers %q", said)
		}
	}
	if said := r.Remote(t.Context(), "nonsense"); !strings.Contains(said, "command.unknown.command") {
		t.Errorf("nonsense answers %q", said)
	}
	if said := r.Remote(t.Context(), "list"); !strings.HasPrefix(said, "There are 0 of") {
		t.Errorf("list answers %q", said)
	}
	if len(guests) < 2 || guests[0] == guests[1] {
		t.Fatalf("the plugins know the senders as %v", guests)
	}
	tell(r.API().Async(), guests[0], "Too late")
	if r.log.count("Too late") != 1 || r.log.count("Hello") != 0 {
		t.Errorf("the log says %q", r.log.lines)
	}
	if said := r.Remote(t.Context(), "stop"); said == "" || slices.Contains(h.lines, "stop") {
		t.Errorf("stop answers %q after the plugins got %q", said, h.lines)
	}
}

func TestPrivateSky(t *testing.T) {
	t.Run("clocks", func(t *testing.T) { testPrivateSky(t, testData(), 0) })
	t.Run("only the time of day", func(t *testing.T) {
		data := testData()
		delete(data.Reg, clockRegistry)
		testPrivateSky(t, data, registry.None)
	})
}

func testPrivateSky(t *testing.T, data *registry.Data, clock registry.ID) {
	r, _ := startWithPlugins(t, newDisk(data))
	a, b := r.join("Alice"), r.join("Bob")
	r.run("gamerule advance_time false")
	r.run("time set 1000")
	b.settle()
	b.read()
	b.got = nil
	time := func(c *client) (ticks int64) {
		c.settle()
		for _, m := range c.read() {
			if m, ok := m.(*out.Time); ok && len(m.Clocks) > 0 && m.Clocks[0].ID == clock {
				ticks = m.Clocks[0].Ticks
			}
		}
		return ticks
	}
	core, id := r.API().Core(), int32(a.person().body.ID)
	r.do(func() {
		if now, err := core.WorldTime(0); now != 1000 || err != nil {
			t.Errorf("the plugins read the time %d, %v", now, err)
		}
		if err := core.PlayerClientTime(id, 500, false, false); err != nil {
			t.Error(err)
		}
	})
	if got := time(a); got != 1500 {
		t.Errorf("Alice sees the time %d", got)
	}
	r.do(func() {
		if err := core.PlayerClientTime(id, 18000, true, false); err != nil {
			t.Error(err)
		}
	})
	r.run("time set 2000")
	if got := time(a); got != 18000 {
		t.Errorf("Alice sees the time %d after the one of the world has changed", got)
	}
	if got := time(b); got != 2000 {
		t.Errorf("Bob sees the time %d", got)
	}
	r.do(func() {
		if err := core.PlayerClientTime(id, 0, false, true); err != nil {
			t.Error(err)
		}
		if err := core.PlayerClientWeather(id, 1); err != nil {
			t.Error(err)
		}
	})
	if got := time(a); got != 2000 {
		t.Errorf("Alice sees the time %d without her own", got)
	}
	rains := func(m *out.Event) bool { return m.Code == eventRainLevel && m.Value == 1 }
	if !has(a, rains) || has(b, rains) {
		t.Error("it does not rain for Alice alone")
	}
	r.do(func() {
		if err := core.PlayerClientWeather(id, -1); err != nil {
			t.Error(err)
		}
	})
	if a.settle(); last[*out.Event](a).Value != 0 || !has(a, func(m *out.Event) bool { return m.Code == eventNoRain }) {
		t.Error("the rain of Alice does not end")
	}
}

// People can sleep from a darkness of 4 on, and monsters come. The hours are those of the day in the data files.
func TestDarkness(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	for _, c := range []struct {
		time      int64
		wet, dark float32
		want      uint8
	}{{6000, 0, 0, 0}, {18000, 0, 0, 11}, {24000 + 6000, 0, 0, 0}, {-6000, 0, 0, 11}, {6000, 1, 0, 3}, {6000, 1, 1, 5}, {1000, 0, 0, 0}, {6000, 0.5, 0.5, 2}, {6000, 0, 1, 0},
		{12522, 0, 0, 3}, {12523, 0, 0, 4}, {13669, 0, 0, 10}, {13670, 0, 0, 11}, {23477, 0, 0, 4}, {23478, 0, 0, 3}, {12001, 1, 0, 3}, {12002, 1, 0, 4},
	} {
		var got uint8
		r.do(func() {
			l := r.main()
			was, sky := l.clocks[0].Ticks, l.sky
			l.clocks[0].Ticks, l.sky.wet, l.sky.dark = c.time, c.wet, c.dark
			got = r.darkness(l.level)
			l.clocks[0].Ticks, l.sky = was, sky
		})
		if got != c.want {
			t.Errorf("at %d with %v rain and %v thunder: %d, want %d", c.time, c.wet, c.dark, got, c.want)
		}
	}
}

type spotIn struct {
	loot.World
	level *tick.Level
}

func (s spotIn) Place() *tick.Level { return s.level }

// Conditions of datapacks hear of rain as far as it has come.
func TestAttributesInTheRain(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.do(func() {
		l := r.main()
		l.clocks[0].Ticks = 6000
		for _, c := range []struct {
			wet   float32
			light float64
			bees  bool
		}{{0, 15, false}, {0.36, 13.7625, true}, {1, 11.5625, true}} {
			l.sky.wet = c.wet
			about := func(name key.Key) any { return facts{r.Game}.Attribute(spotIn{level: l.level}, geom.Vec3{Y: 64}, name) }
			if light, _ := about("minecraft:gameplay/sky_light_level").(float64); math.Abs(light-c.light) > 0.00001 || about("minecraft:gameplay/bees_stay_in_hive") != c.bees {
				t.Errorf("with %v rain: light %v, bees stay inside: %v", c.wet, light, about("minecraft:gameplay/bees_stay_in_hive"))
			}
		}
	})
}

func TestEffects(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	who := a.person()
	id := func(name key.Key) registry.ID { return d.data.ID("minecraft:mob_effect", name) }
	speed := d.data.ID("minecraft:attribute", "minecraft:movement_speed")
	usual := who.body.Value(speed)
	if said := r.run("effect give Alice minecraft:speed 100 1"); strings.Contains(said, "failed") {
		t.Fatal(said)
	}
	a.settle()
	if m := last[*out.Effect](a); m.Effect != id("minecraft:speed") || m.Amplifier != 1 {
		t.Errorf("the client heard of %+v", m)
	}

	a.inbox.Closed(nil)
	r.until("the end of Alice", func() bool { return r.log.count("Alice left the game") > 0 })
	a = r.join("Alice")
	who = a.person()
	r.do(func() {
		list := ailments{r.Game}.All(who.body.Entity)
		if got := who.body.Value(speed); len(list) != 1 || list[0].Amplifier != 1 || list[0].Ticks > 2000 || got < usual*1.39 || got > usual*1.41 {
			t.Errorf("Alice comes back with %+v and a pace of %v", list, got)
		}
	})
	if !has(a, func(m *out.Effect) bool { return m.Effect == id("minecraft:speed") }) {
		t.Error("the client does not know what works after a new login")
	}
	r.run("effect clear Alice")
	r.do(func() {
		if len(who.body.Effects()) != 0 || who.body.Value(speed) != usual {
			t.Error("something is left of the effects")
		}
	})
}

// TestEffectsOnOthers gives an effect to somebody while the effects of somebody else work.
func TestEffectsOnOthers(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	alice, bob := r.join("Alice").person(), r.join("Bob").person()
	poison, speed := d.data.ID("minecraft:mob_effect", "minecraft:poison"), d.data.ID("minecraft:mob_effect", "minecraft:speed")
	hear(h, func(e *event.EntityDamage) {
		if e.ID == int32(alice.body.ID) {
			r.entities.AddEffect(bob.body.Entity, entities.Effect{ID: speed, Ticks: 20}, entities.ByUnknown, nil)
		}
	})
	left := func() (ticks int32) {
		r.do(func() {
			for _, x := range bob.body.Effects() {
				ticks = x.Ticks
			}
		})
		return ticks
	}
	r.do(func() {
		r.entities.AddEffect(alice.body.Entity, entities.Effect{ID: poison, Ticks: 26}, entities.ByUnknown, nil)
	})
	r.until("the effect on Bob", func() bool { return left() > 0 })
	r.until("its end", func() bool { return left() == 0 })
}

// TestPluginsHearOfClients tells what a client says about itself, and lets a plugin keep a player on the ground.
func TestPluginsHearOfClients(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	loaded, settings := hear[event.ClientState](h, nil), hear[event.PlayerSettings](h, nil)
	jumps := hear(h, func(e *event.PlayerJump) { e.Cancelled = true })
	swings := hear(h, func(e *event.PlayerSwing) { e.Cancelled = true })
	a := r.join("Alice")
	a.settle()
	ticks := hear(h, func(e *event.ClientTick) {
		if !r.server.Engine().OnTick() || r.server.Engine().InParallel() {
			t.Error("client tick on a worker")
		}
	})
	a.push(in.TickEnd{}, in.TickEnd{})
	a.settle()
	if id := int32(a.person().body.ID); len(*ticks) != 2 || (*ticks)[0].P != id || (*ticks)[1].P != id {
		t.Errorf("client ticks for %d: %v", id, *ticks)
	}
	a.push(in.Settings{Locale: "de_de", ViewDistance: 3, SkinParts: 127}, in.Settings{Locale: "de_de", ViewDistance: 3, LeftHanded: true}, in.Settings{Locale: "de_de", ViewDistance: 4, LeftHanded: true},
		in.ResourcePack{ID: [16]byte{7}, Status: 3})
	a.settle()
	if len(*settings) != 2 || (*settings)[0].Locale != "de_de" || (*settings)[0].Hand != noHand || (*settings)[1].Locale != "" || (*settings)[1].Hand != 1 {
		t.Errorf("the plugins heard of the settings %+v", *settings)
	}
	if n := len(*loaded); n != 2 || !(*loaded)[0].Loaded || (*loaded)[0].Late || (*loaded)[1].Loaded || (*loaded)[1].Pack != [16]byte{7} || (*loaded)[1].Status != 3 {
		t.Errorf("the plugins heard %+v from the client", *loaded)
	}

	at := a.at()
	up := at
	up.Y += 0.4
	a.push(in.Move{Pos: at, HasPos: true, OnGround: true}, in.TickEnd{})
	a.settle()
	a.push(in.Move{Pos: up, HasPos: true}, in.TickEnd{})
	a.settle()
	if len(*jumps) != 1 || a.at() != at {
		t.Errorf("Alice is at %v after %d jumps that a plugin forbids", a.at(), len(*jumps))
	}
	a.push(in.Swing{Off: true})
	a.settle()
	if len(*swings) != 1 || (*swings)[0].Hand != 1 {
		t.Errorf("the plugins saw the arm move like %+v", *swings)
	}
}

func TestPluginCommandsBehindOthers(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	r.join("Alice")
	r.join("Bob")
	var senders []int32
	h.run = func(sender int32) { senders = append(senders, sender) }
	r.run("scoreboard objectives add done dummy")
	r.run("execute as @a store success score @s done run greet")
	if r.score("done", "Alice") != 1 || r.score("done", "Bob") != 1 {
		t.Error("what a plugin did counts for nothing")
	}
	r.run("return run greet")
	r.do(func() {
		if len(senders) != 3 || senders[0] != senders[1] {
			t.Errorf("the command ran for %v", senders)
		}
	})
	if answer := r.run("execute as @a run nonsense 1 2"); strings.Count(answer, "command.unknown.command") != 1 || !strings.Contains(answer, "nonsense 1 2") {
		t.Errorf("a command of nobody: %q", answer)
	}
}

// TestPluginsHearOfKeysAndCounts follows the keys, the statistics and the hands of a player.
func TestPluginsHearOfKeysAndCounts(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	a.settle()
	who := a.person()
	keys := hear[event.PlayerInput](h, nil)
	counts := hear(h, func(e *event.StatisticGrow) { e.Cancelled = e.Name == "minecraft:drop" })
	slots := hear[event.SlotChange](h, nil)
	a.push(in.Input{Flags: 5}, in.Input{Flags: 5}, in.Input{Flags: 0})
	a.settle()
	if len(*keys) != 2 || (*keys)[0].Keys != 5 || (*keys)[1].Keys != 0 {
		t.Errorf("the plugins heard of the keys %+v", *keys)
	}
	r.hold(who, 0, "minecraft:stone", 3)
	a.settle()
	if s := *slots; len(s) != 1 || s[0].Raw != 36 || s[0].Was.Count != 0 || s[0].Now.Count != 3 {
		t.Errorf("the plugins heard of the slots %+v", s)
	}
	a.push(in.Dig{Action: in.DropOne})
	a.settle()
	r.do(func() {
		if got := r.statistic(who.body, custom, "minecraft:drop"); got != 0 {
			t.Errorf("a statistic that a plugin forbids is %d", got)
		}
	})
	var named []string
	for _, c := range *counts {
		named = append(named, fmt.Sprintf("%s %s %d", c.Kind_, c.Name, c.Now-c.Was))
	}
	if want := []string{"minecraft:custom minecraft:drop 1", "minecraft:dropped minecraft:stone 1"}; !slices.Equal(named, want) {
		t.Errorf("counted %q, want %q", named, want)
	}
	a.walk(0.1, 0, 0)
	a.settle()
	for _, c := range (*counts)[2:] {
		t.Errorf("a step counts as %s", c.Name)
	}
}

// TestPluginsLostWhileTwoShareAWindow: Bob has taken what Alice has put into an inventory of a plugin.
func TestPluginsLostWhileTwoShareAWindow(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a, b := r.join("Alice"), r.join("Bob")
	alice, bob := a.person(), b.person()
	r.hold(alice, 0, "minecraft:stone", 10)
	r.do(func() {
		shared, _ := h.core.InvCreate(27, -1, text.Plain("Trade"))
		for _, p := range []*person{alice, bob} {
			if view, err := h.core.ViewOpen(int32(p.body.ID), shared, text.Plain("Trade")); view <= 0 || err != nil {
				t.Errorf("a plugin opens window %d: %v", view, err)
			}
		}
	})
	a.click(-9, in.QuickMove)
	b.click(0, in.QuickMove)
	if n := r.carried(bob, "minecraft:stone"); n != 10 {
		t.Fatalf("Bob has taken %d stones", n)
	}
	r.do(r.PluginsLost)
	if mine, other := r.carried(alice, "minecraft:stone"), r.carried(bob, "minecraft:stone"); mine != 10 || other != 0 {
		t.Errorf("without the plugins Alice has %d stones and Bob %d, want 10 and 0", mine, other)
	}
}
