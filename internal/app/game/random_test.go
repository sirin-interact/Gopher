package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// chaos makes messages that no usual client sends, and commands.
type chaos struct {
	*rand.Rand
	items int32
}

func (c chaos) number() int32 {
	edges := [...]int32{-1, 45, 46, 127, -128, 255, -999, math.MaxInt32, math.MinInt32}
	if c.IntN(4) > 0 {
		return c.Int32N(46)
	}
	return edges[c.IntN(len(edges))]
}

func (c chaos) block() geom.BlockPos {
	if c.IntN(20) == 0 {
		return geom.BlockPos{X: c.number(), Y: c.number(), Z: c.number()}
	}
	return geom.BlockPos{X: c.Int32N(16), Y: c.Int32N(9) - 1, Z: c.Int32N(16)}
}

func (c chaos) message() in.Message {
	n := c.number
	switch c.IntN(22) {
	case 0, 1:
		return in.Dig{Action: in.DigAction(c.IntN(12)), Pos: c.block(), Face: geom.Face(c.IntN(9)), Seq: 1}
	case 2, 3, 4:
		return in.UseOn{Off: c.IntN(4) == 0, Pos: c.block(), Face: geom.Face(c.IntN(9)), Seq: 1}
	case 5, 6, 7:
		return in.Click{Container: c.Int32N(2), State: n(), Slot: int16(n()), Button: int8(n()), Mode: in.ClickMode(c.IntN(9)),
			Changed: map[int16]in.Claim{int16(n()): {Item: registry.ID(n()), Count: n()}}}
	case 8, 9:
		return in.CreativeSlot{Slot: int16(n()), Item: item.Stack{Item: registry.ID(c.Int32N(c.items)), Count: c.Int32N(130)}}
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
		return in.Interact{Entity: n(), Off: c.IntN(4) == 0}
	case 19:
		return in.SignText{Pos: c.block(), Front: c.IntN(2) == 0, Lines: [4]string{"a", "b"}}
	case 20:
		return in.Payload{Channel: "a:b", Data: []byte("c")}
	}
	return in.Use{Seq: 1}
}

func (c chaos) command(who string) string {
	x, z := c.IntN(16), c.IntN(16)
	lines := [...]string{
		fmt.Sprintf("give %s minecraft:stone %d", who, c.IntN(300)), "clear " + who, "kill " + who, "kill @e[type=!player]", "save-all",
		fmt.Sprintf("tp %s %d 4 %d", who, x, z), fmt.Sprintf("tp %s %d ~ %d", who, c.IntN(6e7)-3e7, z), "gamemode creative " + who, "gamemode survival " + who,
		fmt.Sprintf("execute in minecraft:the_nether run tp %s %d 4 %d", who, x, z), fmt.Sprintf("setblock %d 4 %d minecraft:chest{Items:[{Slot:0b,id:\"minecraft:glass\",count:3}]}", x, z),
		fmt.Sprintf("setblock %d %d %d minecraft:air destroy", x, c.IntN(5), z), fmt.Sprintf("summon minecraft:cow %d 5 %d", x, z),
		fmt.Sprintf("xp add %s %d", who, c.Int32()), fmt.Sprintf("setworldspawn %d 4 %d", x, z), "effect give " + who + " minecraft:poison 5 2", "effect give " + who + " minecraft:absorption", "effect clear " + who, fmt.Sprintf("spawnpoint %s %d 4 %d", who, x, z),
	}
	return lines[c.IntN(len(lines))]
}

// TestAnythingAtRandom lets players do whatever they like. The server has to go on, and to save everything at the end.
func TestAnythingAtRandom(t *testing.T) {
	d := newDisk(testData())
	playAtRandom(t, d, start(t, d, nil))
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
	playAtRandom(t, d, r)
	if len(h.lines) == 0 {
		t.Error("the plugins got no commands")
	}
}

func playAtRandom(t *testing.T, d *disk, r *rig) {
	t.Helper()
	c := chaos{rand.New(rand.NewPCG(5, 6)), int32(len(d.data.Items))}
	var players []*client
	for i := range 4 {
		players = append(players, r.join(fmt.Sprint("P", i)))
	}
	rounds := 50
	if testing.Short() {
		rounds = 5
	}
	for range rounds {
		for i, p := range players {
			for range 200 {
				if p.inbox.Push(c.message()) != nil {
					players[i] = r.join(p.name)
					break
				}
			}
			r.Execute(c.command(p.name))
			p.read()
			p.got = nil
		}
		players[0].settle()
	}
	r.stop(server.ExitOK)
	if n := r.log.count("ERROR "); n != 0 {
		t.Errorf("%d errors: %q", n, r.log.lines)
	}
}
