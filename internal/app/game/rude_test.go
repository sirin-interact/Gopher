package game

import (
	"flag"
	"fmt"
	"net/netip"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// rude is a plugin that does something nasty in one of the events that come of what Alice does. Bob is there, too.
type rude struct {
	*testing.T
	r          *rig
	h          *host
	worlds     *atlas
	a, b       *client
	alice, bob *person
	at, fired  int // the event in which it acts, and how many there have been
	which      string
	deed       func(*rude)
	turned     bool
	cow        *entity.Entity
	pearls     []*pearl
	coming     bool // Alice is about to come
}

const mostEvents = 40 // of one scene

func (x *rude) hears(name string) {
	if !x.r.server.Engine().OnTick() || x.at < 0 {
		return
	}
	if x.coming {
		who := x.present("Alice")
		if who == nil || who.session == nil {
			return
		}
		x.alice = who
	}
	if x.fired++; x.fired-1 == x.at {
		x.which = name
		x.deed(x)
	}
}

// present returns nil when nobody of that name is there.
func (x *rude) present(name string) *person {
	if s := x.r.sessions.ByName(name); s != nil {
		return x.r.personOf(s.Body())
	}
	return nil
}

func (x *rude) listens() {
	every := []event.Kind{event.KindClientTick, event.KindTracking, event.KindGameNoise, event.KindTickEnd, event.KindBodyCount}
	for kind := event.Kind(1); kind < 512; kind++ {
		if !slices.Contains(every, kind) {
			x.h.On(kind, func(e event.Event) { x.hears(reflect.TypeOf(e).Elem().Name()) })
		}
	}
	x.h.asked = func(what string) { x.hears("a question about " + what) }
}

func (x *rude) ended() bool { return len(x.r.ended) > 0 }

func (x *rude) do(f func()) {
	if !x.ended() {
		_ = x.r.server.Engine().Ask(x.Context(), f)
	}
}

func (x *rude) wait(ticks uint64) {
	from := x.r.server.Engine().Stats().Ticks
	for end := time.Now().Add(patience); x.r.server.Engine().Stats().Ticks < from+ticks && !x.ended(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			x.Fatal("the server does not go on")
		}
	}
}

func (x *rude) says(c *client, list ...in.Message) {
	for _, m := range list {
		_ = c.inbox.Push(m) // it may be gone already
	}
}

func (x *rude) orders(lines ...string) {
	x.do(func() {
		for _, line := range lines {
			x.r.execute(line)
		}
	})
}

func (x *rude) comes(c **client, p **person, name string) {
	here := false
	x.do(func() { here = *p != nil && !(*p).session.Gone() })
	if !here {
		*c = x.r.join(name)
		*p = (*c).person()
	}
	if !x.r.lives(*p) {
		x.do(func() { x.r.respawn(*p) })
		x.r.until(name+" to live", func() bool { return x.r.lives(*p) })
	}
}

// tries lets Alice join, whom the plugin may send away meanwhile.
func (x *rude) tries(name string) {
	who := port.Profile{ID: idOf(name), Name: name}
	x.r.links++
	link := &fake.Link{Num: x.r.links, Addr: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(x.r.links))}
	if a, err := x.r.Door().Admit(x.Context(), port.LoginAttempt{Profile: who, Remote: link.Addr}); err != nil || !a.OK {
		x.Errorf("%s is not let in: %+v, %v", name, a, err)
		return
	}
	if inbox, err := x.r.Door().Join(x.Context(), link, port.Player{Profile: who, Settings: in.Settings{ViewDistance: 3}}); err == nil {
		x.a = &client{r: x.r, name: name, link: link, inbox: inbox}
		x.says(x.a, in.Loaded{})
	}
}

// begins makes everything as it was.
func (x *rude) begins() {
	x.do(func() { x.at = -1 })
	x.comes(&x.a, &x.alice, "Alice")
	x.comes(&x.b, &x.bob, "Bob")
	x.do(func() {
		for _, p := range [...]*person{x.alice, x.bob} {
			p.screen.Close(container.ByPlugin)
			x.r.entities.Dismount(p.body.Entity)
			x.r.entities.WakeUp(p.body)
			p.session.SetView(0)
			for _, one := range p.pearls {
				one.letGo()
			}
			p.pearls = nil
		}
		for l := range x.r.all() {
			var list []*entity.Entity
			for e := range l.level.Ents.(*entity.Index).All() {
				if !isPlayer(e) {
					list = append(list, e)
				}
			}
			for _, e := range list {
				x.r.entities.Drop(e, entity.Discarded)
			}
		}
		clear(x.r.portals.by)
	})
	x.orders("fill 4 4 4 12 9 12 air", "fill 4 3 4 12 3 12 bedrock", "clear Alice", "effect clear Alice", "gamemode survival @a", "op Alice", "time set 6000", "gamerule players_sleeping_percentage 100",
		"execute in overworld run worldborder set 1000", "execute in overworld run tp Alice 8.5 4 7.5 0 40", "execute in overworld run tp Bob 5.5 4 5.5 0 0", "spawnpoint Alice 8 4 7", "scoreboard objectives add h health")
	x.a.confirm()
	x.b.confirm()
	x.a.got, x.b.got = nil, nil
	x.do(func() {
		x.r.entities.Select(x.alice.body, 0)
		x.alice.body.Food.Level = 5
		if x.r.landOf(x.r.main().dim) == nil {
			x.Error("no main world")
		}
	})
}

// calls lets a being appear beside Alice.
func (x *rude) calls(name string) (e *entity.Entity) {
	x.do(func() {
		var err error
		if e, err = (spawner{x.r.Game}).Summon(x.r.main().level, x.r.data.ID("minecraft:entity_type", key.MC(name)), geom.Vec3{X: 8.5, Y: 4, Z: 9.5}, geom.Rot{}, nbt.NewCompound().PutBool("NoAI", true)); err != nil {
			x.Errorf("%s: %v", name, err)
		}
	})
	return e
}

func (x *rude) being(name string) (id int32) {
	x.do(func() {
		for e := range x.r.main().level.Ents.(*entity.Index).All() {
			if x.r.data.Entities[e.Type].Key == key.MC(name) {
				id = int32(e.ID)
			}
		}
	})
	return id
}

func (x *rude) holds(what string) { x.orders("give Alice " + what) }

// audit looks for what is left of somebody who has gone, and for contradictions.
func (x *rude) audit(where string) (fine bool) {
	fine = true
	holds := func(one *pearl) bool { return one.ticket != nil }
	fails := func(format string, a ...any) { fine = false; x.Errorf(where+": "+format, a...) }
	x.do(func() {
		for _, p := range [...]*person{x.alice, x.bob} {
			in, name := 0, p.body.Name
			for l := range x.r.all() {
				if l.level.Ents.ByID(p.body.ID) != nil {
					in++
				}
				n := 0
				for _, s := range x.r.sessions.PlayersIn(l.level) {
					if s == p.session {
						n++
					}
				}
				if want := l.level == p.session.Level() && !p.session.Gone(); want && n != 1 || !want && n != 0 {
					fails("%s is %d times on the list of %s, gone %v", name, n, l.name, p.session.Gone())
				}
			}
			gone := p.session.Gone()
			if dead := !p.alive(); in > 1 || gone && in > 0 || !gone && !dead && in != 1 {
				fails("%s is in %d worlds, gone %v, dead %v", name, in, gone, dead)
			}
			if gone == slices.Contains(x.r.people, p) || gone == (x.r.sessions.ByID(p.session.Profile().ID) == p.session) || gone == (x.r.sessions.Of(p.body.ID) == p.session) {
				fails("the lists do not agree about %s, gone %v", name, gone)
			}
			if l := x.r.entities.Level(p.body.Entity); !gone && l != p.session.Level() {
				fails("%s is in %s, but its client sees %s", name, l.Dim.Key, p.session.Level().Dim.Key)
			}
			if v := p.session.Level().Ents.ByID(p.body.Vehicle); !gone && p.body.Vehicle != 0 && (v == nil || !slices.Contains(v.Riders, p.body.ID)) {
				fails("%s rides nothing", name)
			}
			if _, waits := x.r.returning[p.body.ID]; gone && waits {
				fails("%s still comes back", name)
			}
			if gone && slices.ContainsFunc(p.pearls, holds) {
				fails("the pearls of %s still hold their land", name)
			}
			if gone && x.r.portals.by[p.body.ID] != nil {
				fails("%s is still in a portal", name)
			}
		}
		for _, l := range x.r.main().level.Ents.(*entity.Index).InChunk(geom.ChunkPos{}) {
			if l.Removed != entity.Alive {
				fails("%d is removed", l.ID)
			}
		}
		if x.alice.session.Gone() {
			if slices.ContainsFunc(x.pearls, holds) {
				fails("the pearls that Alice has got back still hold their land")
			}
			for e := range x.r.main().level.Ents.(*entity.Index).All() {
				if x.r.entities.Carried(e) {
					fails("a pearl at %v belongs to somebody who is gone", e.Body.Pos)
				}
			}
		}
		for i := range int32(2 * 9) {
			at := geom.BlockPos{X: 8 + i%2, Y: 4, Z: 4 + i/2}
			bed, ok := x.r.blocks.BedAt(x.r.main().level, at)
			if !ok || !bed.Taken {
				continue
			}
			if !slices.ContainsFunc(x.r.people, func(p *person) bool { b, asleep := p.body.Asleep(); return asleep && b.Head == bed.Head }) {
				fails("nobody sleeps in the bed that is taken")
			}
		}
	})
	return fine
}

func (x *rude) opens() {
	x.do(func() {
		for l := range x.r.all() {
			if l.level.Dim.Key == arenaKey {
				return
			}
		}
		if _, err := (realm{x.r.Game}).Create(arena(stoneFloor)); err != nil {
			x.Error(err)
		}
	})
}

func (x *rude) arena() *land {
	for l := range x.r.all() {
		if l.level != nil && l.level.Dim.Key == arenaKey {
			return l
		}
	}
	return nil
}

func (x *rude) sends(p *person, name key.Key) {
	for l := range x.r.all() {
		if l.level.Dim.Key == name {
			_, _ = x.h.core.EntityTeleport(int32(p.body.ID), plugapi.Loc{W: int32(l.level.Index), X: 8.5, Y: 11, Z: 8.5}, "PLUGIN", 0)
			return
		}
	}
}

var rudeDeeds = map[string]func(*rude){
	"kicks Alice": func(x *rude) { _ = x.h.core.PlayerKick(int32(x.alice.body.ID), text.Plain("away")) },
	"kicks both": func(x *rude) {
		_ = x.h.core.PlayerKick(int32(x.alice.body.ID), text.Plain("away"))
		_ = x.h.core.PlayerKick(int32(x.bob.body.ID), text.Plain("away"))
	},
	"kicks Bob":        func(x *rude) { _ = x.h.core.PlayerKick(int32(x.bob.body.ID), text.Plain("away")) },
	"configures Alice": func(x *rude) { x.alice.session.Reconfigure() },
	"kills Alice":      func(x *rude) { x.r.entities.Kill(x.alice.body.Entity) },
	"kills and revives": func(x *rude) {
		x.r.entities.Kill(x.alice.body.Entity)
		_ = x.h.core.PlayerRespawn(int32(x.alice.body.ID))
	},
	"sends Alice away": func(x *rude) { x.sends(x.alice, theNether) },
	"sends Alice to the arena and closes it": func(x *rude) {
		if x.arena() != nil {
			x.sends(x.alice, arenaKey)
			for _, p := range [...]*person{x.alice, x.bob} {
				_, _ = x.h.core.EntityTeleport(int32(p.body.ID), plugapi.Loc{X: 8.5, Y: 4, Z: 7.5}, "PLUGIN", 0)
			}
			if l := x.arena(); l != nil {
				_, _ = x.h.core.WorldUnload(int32(l.level.Index), true)
			}
		}
	},
	"moves Alice": func(x *rude) {
		_, _ = x.h.core.EntityTeleport(int32(x.alice.body.ID), plugapi.Loc{X: 300.5, Y: 4, Z: 7.5}, "PLUGIN", 0)
	},
	"opens a window": func(x *rude) {
		if !x.alice.session.Gone() {
			x.alice.screen.Open(x.alice.screen.CraftingTable(container.Station{}), text.Plain("no"))
		}
	},
	"closes the window": func(x *rude) { x.alice.screen.Close(container.ByPlugin) },
	"clears the land": func(x *rude) {
		l := x.r.main().level
		for i := range int32(9 * 9 * 6) {
			x.r.blocks.Set(l, geom.BlockPos{X: 4 + i%9, Y: 4 + i/81, Z: 4 + i/9%9}, block.Air, true)
		}
	},
	"removes everybody": func(x *rude) {
		var list []*entity.Entity
		for e := range x.r.main().level.Ents.(*entity.Index).All() {
			if !isPlayer(e) {
				list = append(list, e)
			}
		}
		for _, e := range list {
			_ = x.h.core.EntityRemove(int32(e.ID))
		}
	},
	"takes the item": func(x *rude) { x.alice.screen.Inv.Set(x.alice.body.Held, item.Stack{}) },
	"changes the mode": func(x *rude) {
		_ = x.h.core.PlayerSetMode(int32(x.alice.body.ID), uint8(entities.Spectator))
	},
	"puts Alice on a cow": func(x *rude) {
		if x.cow == nil || x.cow.Removed != entity.Alive {
			x.cow = nil
			at := x.at
			x.at = -1
			if e, err := (spawner{x.r.Game}).Summon(x.r.main().level, x.r.data.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 6.5, Y: 4, Z: 9.5}, geom.Rot{}, nil); err == nil {
				x.cow = e
			}
			x.at = at
		}
		if x.cow != nil {
			_, _ = x.h.core.EntityRide(int32(x.cow.ID), int32(x.alice.body.ID), true)
		}
	},
}

type rudeScene struct {
	name  string
	ready func(*rude) // before the plugin listens, may be nil
	goes  func(*rude)
	ticks uint64
}

// rudest are the scenes and deeds that once ended the server or left something behind. The others need the flag.
var rudest = map[string][]string{
	"other settings":               {"kicks Alice"},
	"goes to bed":                  {"kicks Alice"},
	"changes beds":                 {"kicks Alice"},
	"both get up in the morning":   {"kicks Alice"},
	"both sleep through the night": {"kicks Bob"},
	"changes rules":                {"kicks Alice"},
	"changes the world":            {"kicks Alice", "configures Alice"},
	"looks like somebody else":     {"kicks Alice"},
	"dies and comes back":          {"kicks Alice"},
	"goes to the End":              {"kicks Alice"},
	"goes through a nether portal": {"kicks Alice"},
	"gets its pearls back":         {"kicks both"},
	"throws a pearl":               {"kicks both"},
	"hears of new settings":        {"kicks both"},
	"comes":                        {"changes the mode", "kicks Alice"},
}

var everyRudeness = flag.Bool("rudeness", false, "let the plugin do everything in every event of all scenes, which takes half an hour")

func bedAt(x *rude) {
	x.orders("setblock 8 4 10 white_bed[part=head,facing=south]", "setblock 8 4 9 white_bed[part=foot,facing=south]", "setblock 5 4 7 white_bed[part=head,facing=south]", "setblock 5 4 6 white_bed[part=foot,facing=south]", "time set 18000")
	x.wait(3)
}

func onBlock(z int32) in.Message {
	return in.UseOn{Pos: geom.BlockPos{X: 8, Y: 4, Z: z}, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}, Seq: 1}
}

var rudeScenes = []rudeScene{
	{"other settings", nil, func(x *rude) {
		x.turned = !x.turned
		s := in.Settings{ViewDistance: 3, SkinParts: 127, Locale: "de_de", LeftHanded: true}
		if x.turned {
			s = in.Settings{ViewDistance: 4, SkinParts: 1, Locale: "en_us"}
		}
		x.says(x.a, s)
	}, 3},
	{"goes to bed", bedAt, func(x *rude) { x.says(x.a, onBlock(9)) }, 4},
	{"gets up", func(x *rude) { bedAt(x); x.says(x.a, onBlock(9)); x.wait(3) }, func(x *rude) { x.says(x.a, in.Command{Action: in.StopSleeping}) }, 3},
	{"both get up in the morning", func(x *rude) {
		bedAt(x)
		x.says(x.a, onBlock(9))
		x.says(x.b, in.UseOn{Pos: geom.BlockPos{X: 5, Y: 4, Z: 6}, Face: geom.Up, Seq: 1})
		x.wait(3)
	}, func(x *rude) { x.do(func() { x.r.execute("time set 1000") }) }, 4},
	{"the beds go", func(x *rude) {
		bedAt(x)
		x.says(x.a, onBlock(9))
		x.says(x.b, in.UseOn{Pos: geom.BlockPos{X: 5, Y: 4, Z: 6}, Face: geom.Up, Seq: 1})
		x.wait(3)
	}, func(x *rude) {
		x.do(func() {
			x.r.blocks.Set(x.r.main().level, geom.BlockPos{X: 8, Y: 4, Z: 10}, block.Air, true)
			x.r.blocks.Set(x.r.main().level, geom.BlockPos{X: 5, Y: 4, Z: 7}, block.Air, true)
		})
	}, 4},
	{"both sleep through the night", func(x *rude) {
		bedAt(x)
		x.says(x.a, onBlock(9))
		x.says(x.b, in.UseOn{Pos: geom.BlockPos{X: 5, Y: 4, Z: 6}, Face: geom.Up, Seq: 1})
		x.wait(95)
	}, func(x *rude) {}, 12},
	{"opens a chest", func(x *rude) { x.orders(`setblock 8 4 9 chest{Items:[{Slot:0b,id:"minecraft:stone",count:3}]}`) }, func(x *rude) {
		x.says(x.a, onBlock(9))
		x.wait(3)
		x.says(x.a, in.CloseContainer{Container: 1}, in.CloseContainer{Container: 2}, in.CloseContainer{Container: 3})
	}, 3},
	{"digs", func(x *rude) {
		x.orders("setblock 8 4 9 stone", "give Alice netherite_pickaxe[enchantments={efficiency:5}]")
	}, func(x *rude) {
		x.says(x.a, in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 1})
		x.wait(8)
		x.says(x.a, in.Dig{Action: in.FinishDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 2})
	}, 3},
	{"digs and stops", func(x *rude) { x.orders("setblock 8 4 9 stone") }, func(x *rude) {
		x.says(x.a, in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 1})
		x.wait(2)
		x.says(x.a, in.Dig{Action: in.AbortDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 2})
	}, 3},
	{"leaves while digging", func(x *rude) {
		x.orders("setblock 8 4 9 stone")
		x.says(x.a, in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 1})
		x.wait(2)
	}, func(x *rude) { x.a.inbox.Closed(nil) }, 3},
	{"digs in creative mode", func(x *rude) { x.orders("setblock 8 4 9 chest", "gamemode creative Alice") }, func(x *rude) {
		x.says(x.a, in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Face: geom.Up, Seq: 1})
	}, 3},
	{"swings", nil, func(x *rude) { x.says(x.a, in.Swing{}, in.Swing{Off: true}) }, 3},
	{"uses the air", func(x *rude) { x.holds("bread 3") }, func(x *rude) { x.says(x.a, in.Use{Seq: 1}); x.wait(36) }, 2},
	{"shoots", func(x *rude) { x.orders("give Alice bow", "give Alice arrow 5") }, func(x *rude) {
		x.says(x.a, in.Use{Seq: 1})
		x.wait(22)
		x.says(x.a, in.Dig{Action: in.ReleaseUse})
	}, 5},
	{"places a block", func(x *rude) { x.holds("chest 3") }, func(x *rude) {
		x.says(x.a, in.UseOn{Pos: geom.BlockPos{X: 8, Y: 3, Z: 9}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 1})
	}, 3},
	{"goes by boat", func(x *rude) { x.calls("oak_boat") }, func(x *rude) {
		x.says(x.a, in.Interact{Entity: x.being("oak_boat")})
		x.wait(3)
		x.says(x.a, in.Input{Flags: 1}, in.VehicleMove{Pos: geom.Vec3{X: 8.6, Y: 4, Z: 9.6}, OnGround: true})
		x.wait(3)
		x.says(x.a, in.Input{Flags: 32})
	}, 3},
	{"rides a horse", func(x *rude) {
		horse := x.calls("horse")
		x.do(func() {
			horse.Logic.(*entities.Mob).Gear[entities.Saddle] = item.Stack{Item: x.r.items.Item("minecraft:saddle"), Count: 1}
		})
	}, func(x *rude) {
		x.says(x.a, in.Interact{Entity: x.being("horse")})
		x.wait(2)
		x.says(x.a, in.Command{Action: in.OpenVehicleInventory}, in.Command{Action: in.StartRidingJump, Data: 50}, in.VehicleMove{Pos: geom.Vec3{X: 8.6, Y: 4, Z: 9.6}, OnGround: true})
		x.wait(2)
		x.says(x.a, in.Input{Flags: 32})
	}, 3},
	{"spectates", func(x *rude) { x.orders("gamemode spectator Alice"); x.calls("cow") }, func(x *rude) {
		cow := x.being("cow")
		x.says(x.a, in.Attack{Entity: cow}, in.Spectate{Entity: cow, Named: true})
		x.wait(4)
		x.says(x.a, in.Input{Flags: 32}, in.Visit{Who: idOf("Bob")}, in.Input{})
	}, 3},
	{"spectates somebody who goes", func(x *rude) {
		x.orders("gamemode spectator Alice")
		x.do(func() { x.r.watch(x.alice, x.bob.body.Entity) })
		x.wait(3)
	}, func(x *rude) { x.do(func() { x.sends(x.bob, theNether) }) }, 4},
	{"begins a map", func(x *rude) { x.holds("map 3") }, func(x *rude) { x.says(x.a, in.Use{Seq: 1}) }, 3},
	{"changes rules", nil, func(x *rude) {
		x.turned = !x.turned
		v := fmt.Sprint(x.turned)
		x.says(x.a, in.SetRules{Rules: []in.Rule{{Name: "minecraft:mob_griefing", Value: v}, {Name: "minecraft:fire_damage", Value: v}, {Name: "minecraft:reduced_debug_info", Value: v}}}, in.WantRules{})
	}, 3},
	{"changes the mode by keys", nil, func(x *rude) { x.says(x.a, in.ChooseMode{Mode: 1}, in.ChooseMode{Mode: 3}, in.ChooseMode{Mode: 0}) }, 3},
	{"runs commands", nil, func(x *rude) {
		x.says(x.a, in.RunCommand{Line: "gamemode adventure"}, in.RunCommand{Line: "tp Alice ~ ~ ~1"}, in.RunCommand{Line: "nothing"}, in.RunCommand{Line: "greet"}, in.Suggest{ID: 1, Line: "/gamem"})
	}, 5},
	{"runs commands for everybody", nil, func(x *rude) {
		x.do(func() { x.r.execute("gamemode adventure @a") })
		x.do(func() { x.r.execute("tp @a 8 4 8") })
		x.do(func() { x.r.execute("give @a stone 3") })
		x.do(func() { x.r.execute("effect give @a speed 3") })
		x.do(func() { x.r.execute("xp add @a 300") })
		x.do(func() { x.r.execute("kill @a") })
	}, 3},
	{"chats", nil, func(x *rude) { x.says(x.a, in.Chat{Text: "hello"}, in.Chat{Text: "you"}) }, 4},
	{"writes a sign", func(x *rude) {
		x.orders("setblock 8 4 9 oak_sign")
		x.says(x.a, onBlock(9))
		x.wait(3)
	}, func(x *rude) {
		x.says(x.a, in.SignText{Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Front: true, Lines: [4]string{"a"}}, onBlock(9))
	}, 3},
	{"writes a book", func(x *rude) { x.holds("writable_book") }, func(x *rude) {
		x.says(x.a, in.BookText{Slot: 0, Pages: []string{"a"}}, in.BookText{Slot: 0, Pages: []string{"a"}, Title: "b", Signed: true})
	}, 3},
	{"throws a pearl", func(x *rude) { x.holds("ender_pearl 3") }, func(x *rude) { x.says(x.a, in.Use{Seq: 1}) }, 25},
	{"leaves with a pearl", func(x *rude) {
		x.holds("ender_pearl 3")
		x.says(x.a, in.Move{Rot: geom.Rot{Pitch: -90}, HasRot: true, OnGround: true}, in.TickEnd{})
		x.wait(2)
		x.says(x.a, in.Use{Seq: 1})
		x.wait(3)
	}, func(x *rude) { x.a.inbox.Closed(nil) }, 4},
	{"burns beyond the border", func(x *rude) { x.do(func() { x.alice.body.Health = 3 }) }, func(x *rude) { x.orders("execute in overworld run worldborder set 1", "worldborder damage buffer 0") }, 25},
	{"goes through a nether portal", func(x *rude) {
		x.orders("gamemode creative Alice", "fill 7 4 9 10 8 9 obsidian", "fill 8 5 9 9 7 9 nether_portal[axis=x]", "execute in the_nether run fill -8 4 -8 24 12 24 air")
	}, func(x *rude) { x.orders("tp Alice 9 5 9.5") }, 12},
	{"makes the portal on the other side", func(x *rude) {
		x.orders("gamemode creative Alice", "fill 7 4 9 10 8 9 obsidian", "fill 8 5 9 9 7 9 nether_portal[axis=x]", "execute in the_nether run fill -8 4 -8 24 12 24 air")
		x.do(func() { x.r.portals.known = nil; clear(x.r.portals.searches) })
	}, func(x *rude) { x.orders("tp Alice 9 5 9.5") }, 12},
	{"goes to the End", func(x *rude) { x.orders("setblock 8 4 9 end_portal") }, func(x *rude) { x.orders("tp Alice 8.5 4 9.5") }, 14},
	{"comes back from the End", func(x *rude) {
		x.do(func() { x.alice.body.Kept().PutBool(savedCredits, true); x.sends(x.alice, theEnd) })
		x.a.confirm()
		x.orders("execute in the_end run setblock 8 11 9 end_portal")
	}, func(x *rude) { x.orders("execute in the_end run tp Alice 8.5 11 9.5") }, 14},
	{"sees the credits", func(x *rude) {
		x.do(func() { x.alice.body.Kept().PutBool(savedCredits, false); x.sends(x.alice, theEnd) })
		x.a.confirm()
		x.orders("execute in the_end run setblock 8 11 9 end_portal", "execute in the_end run tp Alice 8.5 11 9.5")
		x.wait(3)
	}, func(x *rude) { x.says(x.a, in.Respawn{}) }, 14},
	{"goes through a gateway", func(x *rude) {
		x.do(func() { x.sends(x.alice, theEnd) })
		x.a.confirm()
		x.orders("execute in the_end run setblock 8 11 9 end_gateway{exit_portal:[I;40,20,40],Age:500L}")
	}, func(x *rude) { x.orders("execute in the_end run tp Alice 8.5 11 9.5") }, 14},
	{"sends animals through a nether portal", func(x *rude) {
		x.orders("fill 7 4 9 10 8 9 obsidian", "fill 8 5 9 9 7 9 nether_portal[axis=x]", "execute in the_nether run fill -8 4 -8 24 12 24 air")
	}, func(x *rude) {
		x.orders(`summon pig 9 5 9.5 {NoAI:1b,Passengers:[{id:"minecraft:cow",NoAI:1b,Passengers:[{id:"minecraft:chicken",NoAI:1b}]}]}`)
	}, 10},
	{"sends animals to the End", func(x *rude) { x.orders("setblock 8 4 9 end_portal") }, func(x *rude) {
		x.orders(`summon pig 8.5 4 9.5 {NoAI:1b,Passengers:[{id:"minecraft:cow",NoAI:1b}]}`, "summon falling_block 8.5 5 9.5")
	}, 14},
	{"walks", nil, func(x *rude) {
		x.says(x.a, in.Command{Action: in.StartSprint}, in.Input{Flags: 1}, in.TickEnd{})
		for i := range 5 {
			x.says(x.a, in.Move{Pos: geom.Vec3{X: 8.5, Y: 4.0 + float64(i%2)/2, Z: 7.5 + float64(i)/4}, HasPos: true, Rot: geom.Rot{Yaw: float32(20 * i)}, HasRot: true, OnGround: i%2 == 0}, in.TickEnd{})
		}
		x.says(x.a, in.Move{Pos: geom.Vec3{X: 8.5, Y: 4, Z: 90}, HasPos: true, OnGround: true}, in.TickEnd{})
	}, 3},
	{"walks into a wall", func(x *rude) { x.orders("fill 4 4 8 12 7 8 stone") }, func(x *rude) {
		for i := range 5 {
			x.says(x.a, in.Move{Pos: geom.Vec3{X: 8.5, Y: 4, Z: 7.5 + float64(i)/2}, HasPos: true, OnGround: true}, in.TickEnd{})
		}
	}, 3},
	{"flies", func(x *rude) { x.orders("gamemode creative Alice") }, func(x *rude) {
		x.says(x.a, in.Abilities{Flying: true}, in.Move{Pos: geom.Vec3{X: 8.5, Y: 7, Z: 7.5}, HasPos: true}, in.TickEnd{}, in.Abilities{})
	}, 3},
	{"is told to be loaded late", func(x *rude) {
		x.do(func() { x.sends(x.alice, theNether) })
	}, func(x *rude) {}, 65},
	{"leaves", func(x *rude) { x.orders(`setblock 8 4 9 chest`); x.says(x.a, onBlock(9)); x.wait(3) }, func(x *rude) { x.a.inbox.Closed(nil) }, 3},
	{"is kicked", nil, func(x *rude) { x.do(func() { x.alice.session.Kick(text.Plain("no")) }) }, 3},
	{"is configured", nil, func(x *rude) { x.do(func() { x.alice.session.Reconfigure() }) }, 3},
	{"leaves on a horse", func(x *rude) {
		horse := x.calls("horse")
		x.do(func() {
			horse.Logic.(*entities.Mob).Gear[entities.Saddle] = item.Stack{Item: x.r.items.Item("minecraft:saddle"), Count: 1}
			x.r.entities.Mount(x.alice.body.Entity, horse)
		})
	}, func(x *rude) { x.a.inbox.Closed(nil) }, 3},
	{"leaves in bed", func(x *rude) { bedAt(x); x.says(x.a, onBlock(9)); x.wait(3) }, func(x *rude) { x.a.inbox.Closed(nil) }, 3},
	{"changes the world", nil, func(x *rude) { x.do(func() { x.sends(x.alice, arenaKey) }) }, 4},
	{"changes the world with a window", func(x *rude) { x.orders(`setblock 8 4 9 chest`); x.says(x.a, onBlock(9)); x.wait(3) }, func(x *rude) { x.do(func() { x.sends(x.alice, arenaKey) }) }, 4},
	{"looks like somebody else", nil, func(x *rude) {
		x.do(func() {
			_ = x.h.core.PlayerSetProfile(int32(x.alice.body.ID), plugapi.Profile{ID: idOf("Alice"), Name: "Other"})
		})
	}, 3},
	{"loses its rights", nil, func(x *rude) { x.orders("deop Alice", "op Alice") }, 3},
	{"swaps and drops", func(x *rude) { x.holds("stone 5") }, func(x *rude) {
		x.says(x.a, in.Dig{Action: in.SwapHands}, in.HeldSlot{Slot: 3}, in.HeldSlot{Slot: 0}, in.Dig{Action: in.DropStack})
	}, 3},
	{"picks", func(x *rude) { x.orders("gamemode creative Alice", "setblock 8 4 9 stone"); x.calls("cow") }, func(x *rude) {
		x.says(x.a, in.PickBlock{Pos: geom.BlockPos{X: 8, Y: 4, Z: 9}, Data: true})
		cow := x.being("cow")
		x.says(x.a, in.PickEntity{Entity: cow}, in.Interact{Entity: cow}, in.Attack{Entity: cow})
	}, 3},
	{"learns", func(x *rude) { x.orders("advancement revoke Alice everything", "recipe take Alice *") }, func(x *rude) {
		x.do(func() { x.r.execute("advancement grant Alice only story/mine_stone") })
		x.do(func() { x.r.execute("recipe give Alice minecraft:stick") })
		x.says(x.a, in.WantStats{}, in.AdvancementTab{Tab: "minecraft:story/root"})
	}, 3},
	{"dies and comes back", func(x *rude) { x.orders(`setblock 8 4 9 chest`); x.says(x.a, onBlock(9)); x.wait(3) }, func(x *rude) {
		x.do(func() { x.r.entities.Kill(x.alice.body.Entity) })
		x.says(x.a, in.Respawn{})
	}, 6},
	{"comes back at its bed", func(x *rude) {
		bedAt(x)
		x.do(func() {
			x.r.entities.SetHome(x.alice.body, &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: geom.BlockPos{X: 8, Y: 4, Z: 10}}}, entities.HomeByBed)
		})
	}, func(x *rude) {
		x.do(func() { x.r.entities.Kill(x.alice.body.Entity) })
		x.says(x.a, in.Respawn{})
	}, 6},
	{"finds its bed gone", func(x *rude) {
		x.do(func() {
			x.r.entities.SetHome(x.alice.body, &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: geom.BlockPos{X: 8, Y: 4, Z: 10}}}, entities.HomeByBed)
		})
	}, func(x *rude) {
		x.do(func() { x.r.entities.Kill(x.alice.body.Entity) })
		x.says(x.a, in.Respawn{})
	}, 6},
	{"gets its pearls back", func(x *rude) {
		x.holds("ender_pearl 3")
		x.says(x.a, in.Move{Rot: geom.Rot{Pitch: -90}, HasRot: true, OnGround: true}, in.TickEnd{})
		x.wait(2)
		x.says(x.a, in.Use{Seq: 1})
		x.wait(2)
		x.do(func() {
			file := nbt.NewCompound()
			x.r.writePearls(x.alice, file, true)
			x.pearls = readPearls(file)
			if len(x.pearls) != 1 {
				x.Errorf("%d pearls", len(x.pearls))
				return
			}
			far := x.pearls[0].saved.Clone().Put("UUID", []int32{1, 2, 3, 4}).Put("Pos", nbt.NewList(nbt.Double, 3000., 10., 3000.)) // it has to wait for its land
			x.pearls = append(x.pearls, &pearl{saved: far})
		})
	}, func(x *rude) { x.do(func() { x.alice.pearls = x.pearls }) }, 4},
	{"changes beds", func(x *rude) {
		bedAt(x)
		x.orders("setblock 9 4 10 white_bed[part=head,facing=south]", "setblock 9 4 9 white_bed[part=foot,facing=south]")
		x.says(x.a, onBlock(9))
		x.wait(3)
	}, func(x *rude) {
		x.says(x.a, in.Command{Action: in.StopSleeping}, in.UseOn{Pos: geom.BlockPos{X: 9, Y: 4, Z: 9}, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}, Seq: 1})
	}, 4},
	{"hears of new settings", nil, func(x *rude) {
		x.do(func() { now := x.r.opt; x.r.Reconfigure(&now, &now) })
	}, 3},
	{"comes", func(x *rude) {
		x.holds("ender_pearl 3")
		x.says(x.a, in.Move{Rot: geom.Rot{Pitch: -90}, HasRot: true, OnGround: true}, in.TickEnd{})
		x.wait(2)
		x.says(x.a, in.Use{Seq: 1})
		x.wait(2)
		x.a.inbox.Closed(nil)
		x.wait(3)
	}, func(x *rude) {
		x.do(func() { x.coming = true })
		x.tries("Alice")
		x.do(func() {
			x.coming = false
			if who := x.present("Alice"); who != nil {
				x.alice = who
			}
		})
	}, 5},
	{"the arena closes", nil, func(x *rude) {
		x.do(func() {
			if l := x.arena(); l != nil {
				_, _ = x.h.core.WorldUnload(int32(l.level.Index), true)
			}
		})
	}, 6},
	{"the arena opens", func(x *rude) {
		x.do(func() {
			if l := x.arena(); l != nil {
				_, _ = x.h.core.WorldUnload(int32(l.level.Index), true)
			}
		})
		x.wait(5)
	}, func(x *rude) {
		x.do(func() { _, _ = x.h.core.WorldCreate(arena(stoneFloor)) })
	}, 6},
	{"weather and time", nil, func(x *rude) {
		x.orders("weather rain", "weather clear", "weather thunder", "weather clear", "time add 100", "worldborder set 900 1", "difficulty easy", "difficulty hard", "setworldspawn 8 4 8", "defaultgamemode creative", "defaultgamemode survival")
	}, 24},
	{"everything is saved", nil, func(x *rude) { x.orders("save-all") }, 5},
	{"the scores change", nil, func(x *rude) {
		x.orders("damage Alice 1", "scoreboard players set Alice h 3", "team add t", "team join t Alice", "team leave Alice", "team remove t")
	}, 3},
}

// TestRudePlugins has a plugin that gets in the way of what players do, in each of the events that come of it. The server goes on, and nothing
// is left of those who have gone.
func TestRudePlugins(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		if !isNewest(t) && !*everyRudeness {
			t.Skip("one version is enough")
		}
		x := &rude{T: t, r: r, worlds: &atlas{Levels: &r.disk.levels, d: r.disk, worlds: map[key.Key]*port.StoredWorld{}}, at: -1}
		x.restarts()
		chosen := func(name, by string, usual bool) bool {
			if one := os.Getenv(by); one != "" { // to look at a single one
				return regexp.MustCompile(one).MatchString(name)
			}
			return usual || *everyRudeness
		}
		for _, s := range rudeScenes {
			if !chosen(s.name, "GOPHER_SCENE", rudest[s.name] != nil) {
				continue
			}
			for way := range rudeDeeds {
				if chosen(way, "GOPHER_WAY", slices.Contains(rudest[s.name], way)) {
					x.plays(&s, way)
				}
			}
		}
		x.r.stop(server.ExitOK)
	})
}

// plays repeats a scene until the plugin has acted in each of its events.
func (x *rude) plays(s *rudeScene, way string) {
	for i, bad := 0, 0; i < mostEvents && bad < 3; i++ {
		x.opens()
		x.begins()
		if s.ready != nil {
			s.ready(x)
		}
		x.wait(1)
		x.do(func() { x.at, x.fired, x.which, x.deed = i, 0, "", rudeDeeds[way] })
		s.goes(x)
		x.wait(s.ticks)
		enough, where := false, ""
		x.do(func() { enough, where, x.at = x.fired <= i, x.which, -1 })
		x.wait(1) // what is left in the tick of the event may go in the next one
		if x.ended() {
			where = x.which
		}
		where = fmt.Sprintf("Alice %s, a plugin %s in event %d %s", s.name, way, i, where)
		if !x.ended() && !x.audit(where) {
			bad++
		}
		if x.ended() {
			x.Errorf("%s: the server ends: %s", where, x.crash())
			<-x.r.ended
			close(x.r.ended)
			x.restarts()
			bad++
			continue
		}
		if x.r.log.count("ERROR ") > 0 {
			x.Errorf("%s: %q", where, x.r.log.lines)
			x.restarts()
			bad++
		}
		if enough {
			break
		}
	}
}

// restarts begins with a new server that has the files of the last one.
func (x *rude) restarts() {
	if len(x.r.ended) == 0 && !x.crashed() {
		x.r.stop(server.ExitOK)
	}
	x.worlds.open = map[key.Key]bool{}
	x.r, x.h = x.r.reopened(x.worlds)
	x.listens()
	x.a, x.b, x.alice, x.bob, x.cow, x.pearls = nil, nil, nil, nil, nil, nil
	x.opens()
}

func (x *rude) crashed() bool { return x.r.log.count("Wrote a crash report to ") > 0 }

// crash returns the part of the report that says where it was.
func (x *rude) crash() string {
	x.r.log.mu.Lock()
	defer x.r.log.mu.Unlock()
	var found []string
	for _, line := range x.r.log.lines {
		if _, name, ok := strings.Cut(line, "Wrote a crash report to "); ok {
			report, _ := os.ReadFile(name)
			for _, l := range strings.Split(string(report), "\n") {
				if l = strings.TrimSpace(l); strings.Contains(l, "/internal/app") && strings.Contains(l, ".go:") || strings.HasPrefix(l, "panic") || strings.Contains(l, "nil pointer") {
					found = append(found, l)
				}
				if len(found) > 12 {
					break
				}
			}
		}
	}
	if len(found) == 0 {
		return fmt.Sprintf("%q", x.r.log.lines)
	}
	return strings.Join(found, " | ")
}

// TestAwayBeforeThePortalIsMade has a plugin that sends a traveller elsewhere when it hears of the new portal on the other side.
func TestAwayBeforeThePortalIsMade(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		if !isNewest(t) {
			t.Skip("one version is enough")
		}
		a := r.join("Alice")
		who, end := a.person(), r.landNamed(theEnd).level
		r.must("gamemode creative Alice")
		r.gate(14, 5, 4)
		made := hear(h, func(*event.PortalCreate) {
			r.entities.Teleport(who.body.Entity, entities.Place{Level: end, Pos: geom.Vec3{X: 0.5, Y: 50, Z: 0.5}}, byCommand)
		})
		r.must("tp Alice 15 5 4.5")
		a.confirm()
		r.until("the portal", func() (yes bool) {
			r.do(func() { yes = len(*made) > 0 })
			return yes
		})
		a.wait(3)
		r.do(func() {
			if l := r.entities.Level(who.body.Entity); l != end {
				t.Errorf("Alice is in %s", l.Dim.Key)
			}
		})
	})
}

// TestNobodyPaysAnAnchorForNothing has a plugin that kicks a player whose window closes because it comes back from the dead.
func TestNobodyPaysAnAnchorForNothing(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		if !isNewest(t) {
			t.Skip("one version is enough")
		}
		a := r.join("Alice")
		who, nether, at := a.person(), r.landNamed(theNether).level, geom.BlockPos{X: 8, Y: 4, Z: 8}
		closed := hear(h, func(*event.InventoryClose) { _ = h.core.PlayerKick(int32(who.body.ID), text.Plain("away")) })
		r.do(func() {
			if _, err := r.chunks.Load(t.Context(), nether, at.Chunk(), true); err != nil {
				t.Error(err)
			}
		})
		r.must("execute in minecraft:the_nether run setblock 8 4 8 minecraft:respawn_anchor[charges=3]")
		r.do(func() {
			who.body.Home = &entities.Home{Spot: entities.Spot{Dim: theNether, Pos: at}}
			r.entities.Kill(who.body.Entity)
			who.screen.Open(who.screen.CraftingTable(container.Station{}), text.Plain("You are dead"))
		})
		a.push(in.Respawn{})
		r.until("the end of Alice", func() bool { return len(r.sessions.Players()) == 0 })
		r.do(func() {
			if n, ok := r.blocks.AnchorAt(nether, at); !ok || n != 3 || len(*closed) != 1 {
				t.Errorf("the anchor has %d charges after %d windows", n, len(*closed))
			}
		})
	})
}
