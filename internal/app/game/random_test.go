package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// chaos makes messages that no usual client sends, and commands.
type chaos struct {
	*rand.Rand
	data  *registry.Data
	at    geom.Vec3 // of the player whose messages are made
	there []int32   // entities around it
}

func (c *chaos) number() int32 {
	edges := [...]int32{-1, 45, 46, 127, -128, 255, -999, math.MaxInt32, math.MinInt32}
	if c.IntN(4) > 0 {
		return c.Int32N(46)
	}
	return edges[c.IntN(len(edges))]
}

func (c *chaos) block() geom.BlockPos {
	if c.IntN(20) == 0 {
		return geom.BlockPos{X: c.number(), Y: c.number(), Z: c.number()}
	}
	return geom.BlockPos{X: c.Int32N(16), Y: c.Int32N(9) - 1, Z: c.Int32N(16)}
}

// entity returns an id that is often in use.
func (c *chaos) entity() int32 {
	if c.IntN(10) == 0 || len(c.there) == 0 {
		return c.number()
	}
	return c.there[c.IntN(len(c.there))]
}

func (c *chaos) message() in.Message {
	n := c.number
	at := geom.Vec3{X: c.at.X + c.Float64() - 0.5, Y: c.at.Y + c.Float64()/2, Z: c.at.Z + c.Float64() - 0.5}
	if c.IntN(900) == 0 {
		at.X, at.Y = math.NaN(), 1e300
	}
	switch c.IntN(31) {
	case 0, 1:
		return in.Dig{Action: in.DigAction(c.IntN(12)), Pos: c.block(), Face: geom.Face(c.IntN(9)), Seq: 1}
	case 2, 3, 4:
		return in.UseOn{Off: c.IntN(4) == 0, Pos: c.block(), Face: geom.Face(c.IntN(9)), Seq: 1}
	case 5, 6, 7:
		return in.Click{Container: c.Int32N(2), State: n(), Slot: int16(n()), Button: int8(n()), Mode: in.ClickMode(c.IntN(9)),
			Changed: map[int16]in.Claim{int16(n()): {Item: registry.ID(n()), Count: n()}}}
	case 8, 9:
		return in.CreativeSlot{Slot: int16(n()), Item: item.Stack{Item: registry.ID(c.IntN(len(c.data.Items))), Count: c.Int32N(130)}}
	case 10:
		return in.HeldSlot{Slot: int16(n())}
	case 11:
		return in.CloseContainer{Container: n()}
	case 12:
		return in.ContainerButton{Container: n(), Button: n()}
	case 13:
		return in.Command{Action: in.PlayerAction(c.IntN(9)), Data: n()}
	case 14:
		return in.Trade{Index: n()}
	case 15:
		return in.Beacon{Primary: registry.ID(n()), Secondary: registry.ID(n())}
	case 16:
		return in.Respawn{}
	case 17:
		return in.Swing{Off: c.IntN(4) == 0}
	case 18:
		return in.Interact{Entity: c.entity(), Off: c.IntN(4) == 0, At: at, Sneaking: c.IntN(4) == 0}
	case 19:
		return in.SignText{Pos: c.block(), Front: c.IntN(2) == 0, Lines: [4]string{"a", "b"}}
	case 20:
		return in.Payload{Channel: "a:b", Data: []byte("c")}
	case 21, 22, 23:
		return in.Attack{Entity: c.entity()}
	case 24:
		return in.Input{Flags: uint8(c.IntN(256))}
	case 25:
		return in.VehicleMove{Pos: at, Rot: geom.Rot{Yaw: float32(n())}, OnGround: true}
	case 26:
		return in.Dig{Action: in.ReleaseUse, Seq: 1}
	case 27, 28:
		return in.Move{Pos: at, HasPos: c.IntN(2) == 0, Rot: geom.Rot{Yaw: float32(n()), Pitch: float32(n())}, HasRot: true, OnGround: c.IntN(2) == 0}
	case 29:
		return in.TickEnd{}
	}
	return in.Use{Seq: 1}
}

func (c *chaos) command(who string) string {
	x, z := c.IntN(16), c.IntN(16)
	anItem := c.data.Items[c.IntN(len(c.data.Items))].Key
	kinds := []string{"cow", "zombie", "skeleton", "creeper", "slime", "villager", "enderman", "wolf", "horse", "oak_boat", "minecart", "tnt", "area_effect_cloud",
		"chest_minecart", "hopper_minecart", "furnace_minecart", "tnt_minecart", "oak_chest_boat", "firework_rocket", "fireball", "small_fireball", "wind_charge"}
	afflictions := []string{"poison", "wither", "levitation", "instant_health", "instant_damage", "invisibility", "speed"}
	if c.IntN(3) == 0 {
		fights := [...]string{
			fmt.Sprintf("give %s arrow 9", who), fmt.Sprintf("give %s %s", who, anItem), fmt.Sprintf("give %s lingering_potion[potion_contents=swiftness]", who),
			fmt.Sprintf("summon %s %d 5 %d", kinds[c.IntN(len(kinds))], x, z), fmt.Sprintf("summon %s %d 5 %d", kinds[c.IntN(len(kinds))], x, z),
			fmt.Sprintf("effect give @e %s %d %d", afflictions[c.IntN(len(afflictions))], c.IntN(9), c.IntN(256)),
			fmt.Sprintf("setblock %d 4 %d red_bed[part=head,facing=north]", x, z), fmt.Sprintf("setblock %d 4 %d red_bed[facing=north]", x, z+1),
			fmt.Sprintf("setblock %d 4 %d nether_portal", x, z), fmt.Sprintf("setblock %d 4 %d activator_rail[powered=true]", x, z), fmt.Sprintf("setblock %d 4 %d detector_rail", x, z),
			fmt.Sprintf("setblock %d 5 %d hopper{Items:[{Slot:0b,id:\"minecraft:stone\",count:9}]}", x, z), fmt.Sprintf("setblock %d 4 %d end_portal", x, z), fmt.Sprintf("setblock %d 3 %d lava", x, z),
			fmt.Sprintf("setblock %d 4 %d dispenser[facing=up]{Items:[{Slot:0b,id:\"%s\",count:9}]}", x, z, anItem), fmt.Sprintf("setblock %d 3 %d redstone_block", x, z),
			fmt.Sprintf("time set %d", c.IntN(24000)), "time set 14000", "difficulty " + []string{"peaceful", "hard"}[c.IntN(2)],
		}
		return fights[c.IntN(len(fights))]
	}
	far := c.IntN(100)
	if c.IntN(4) == 0 {
		far = c.IntN(6e7) - 3e7
	}
	lines := [...]string{
		fmt.Sprintf("give %s minecraft:stone %d", who, c.IntN(300)), "clear " + who, "kill " + who, "kill @e[type=!player]", "save-all",
		fmt.Sprintf("tp %s %d 4 %d", who, x, z), fmt.Sprintf("tp %s %d ~ %d", who, far, z), "gamemode creative " + who, "gamemode survival " + who,
		fmt.Sprintf("setblock %d 4 %d minecraft:chest{Items:[{Slot:0b,id:\"minecraft:glass\",count:3}]}", x, z),
		fmt.Sprintf("setblock %d %d %d minecraft:air destroy", x, c.IntN(5), z), fmt.Sprintf("summon minecraft:cow %d 5 %d", x, z),
		fmt.Sprintf("xp add %s %d", who, c.Int32()), fmt.Sprintf("setworldspawn %d 4 %d", x, z), "effect give " + who + " minecraft:poison 5 2", "effect give " + who + " minecraft:absorption", "effect clear " + who, fmt.Sprintf("spawnpoint %s %d 4 %d", who, x, z),
	}
	return lines[c.IntN(len(lines))]
}

// follow looks where a player is, and gives it something to fight with, as far as the version has it.
func (c *chaos) follow(r *rig, name string) {
	arms := []key.Key{"bow", "crossbow", "trident", "shield", "iron_sword", "mace", "iron_axe", "arrow", "oak_boat", "minecart", "zombie_spawn_egg", "splash_potion", "lingering_potion",
		"ender_pearl", "egg", "bread", "golden_apple", "chorus_fruit", "milk_bucket", "totem_of_undying", "dispenser", "red_bed", "flint_and_steel", "wheat", "shears", "bone",
		"firework_rocket", "wind_charge", "elytra", "iron_spear", "chest_minecart", "tnt_minecart", "oak_chest_boat", "coal", "rail"}
	r.do(func() {
		p := r.sessions.ByName(name)
		if p == nil {
			return
		}
		who := r.personOf(p.Body())
		c.at, c.there = who.body.Body.Pos, c.there[:0]
		if l := r.entities.Level(who.body.Entity); l != nil {
			l.Ents.InBox(entity.Grow(who.body.Body.Box(), 5, 5, 5), func(e *entity.Entity) bool { c.there = append(c.there, int32(e.ID)); return true })
		}
		for slot := range 9 {
			if id := itemOf(r.disk.data, "minecraft:"+arms[c.IntN(len(arms))]); id != registry.None {
				who.screen.Inv.Set(slot, item.Stack{Item: id, Count: 1 + c.Int32N(3)})
			}
		}
	})
}

// play sends some messages. It returns false when the server does not want the player any more.
func (c *chaos) play(p *client) bool {
	for _, m := range p.read() {
		if m, ok := m.(*out.Position); ok && p.inbox.Push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot}) == nil {
			_ = p.inbox.Push(in.Loaded{})
		}
	}
	p.got = nil
	for range 40 {
		m := c.message()
		err := p.inbox.Push(m)
		if _, moved := m.(in.Move); moved && c.IntN(200) > 0 {
			err = p.inbox.Push(in.TickEnd{})
		}
		if err != nil {
			return false
		}
	}
	return true
}

// TestAnythingAtRandom lets players do whatever they like. The server has to go on, and to save everything at the end.
func TestAnythingAtRandom(t *testing.T) {
	playAtRandom(t, start(t, newDisk(testData()), nil))
}

// TestAnythingWithPlugins does the same with plugins that listen to everything and refuse some of it.
func TestAnythingWithPlugins(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	random := rand.New(rand.NewPCG(7, 8))
	for kind := range event.Kind(256) {
		switch kind {
		case event.KindPlayerLogin, event.KindAsyncPlayerPreLogin, event.KindAsyncChat, event.KindAsyncTabComplete, event.KindServerListPing:
			continue
		}
		h.On(kind, func(e event.Event) {
			if c, ok := e.(interface{ SetCancelled(bool) }); ok && random.IntN(5) == 0 {
				c.SetCancelled(true)
			}
		})
	}
	h.lines = nil
	playAtRandom(t, r)
	if len(h.lines) == 0 {
		t.Error("the plugins got no commands")
	}
}

func TestAnythingOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) { playAtRandom(t, r) })
}

func playAtRandom(t *testing.T, r *rig) {
	t.Helper()
	r.must("tick rate 1000")
	c := &chaos{Rand: rand.New(rand.NewPCG(5, 6)), data: r.disk.data}
	var players []*client
	for i := range 4 {
		players = append(players, r.join(fmt.Sprint("P", i)))
	}
	rounds := 150
	if testing.Short() {
		rounds = 10
	}
	for round := range rounds {
		for i, p := range players {
			c.follow(r, p.name)
			if !c.play(p) {
				players[i] = r.join(p.name)
			}
			r.Execute(c.command(p.name))
		}
		pause := 1 + uint64(c.IntN(4))
		if round%30 == 0 { // long enough for a meal
			for _, p := range players {
				_ = p.inbox.Push(in.Use{Seq: 1})
			}
			pause = 35
		}
		players[0].wait(pause)
	}
	r.stop(server.ExitOK)
	if n := r.log.count("ERROR "); n != 0 {
		t.Errorf("%d errors: %q", n, r.log.lines)
	}
}
