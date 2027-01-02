package session

import (
	"context"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// bookkeeper counts how often the data of players is collected.
type bookkeeper struct {
	*game
	saves map[entity.ID]int
}

func (g bookkeeper) Save(e *entity.Entity) *nbt.Compound {
	g.saves[e.ID]++
	return g.game.Save(e)
}

// TestEveryWayOutIsTakenOnce: whichever two things end a session at about the same time, plugins hear once that the player leaves, its
// data is saved once, and one line of the log says why.
func TestEveryWayOutIsTakenOnce(t *testing.T) {
	type way = func(r *rig, c *client)
	ways := map[string]way{
		"closed":    func(_ *rig, c *client) { c.Closed(nil) },
		"timed out": func(_ *rig, c *client) { c.Closed(errFlood) },
		"kicked":    func(_ *rig, c *client) { c.Kick(text.Plain("kicked")) },
		"at fault":  func(_ *rig, c *client) { c.fault("disconnect.packetError") },
		"evicted": func(r *rig, c *client) {
			opening, _ := r.gate.opening()
			v := port.Admission{OK: true, Profile: c.profile}
			r.Service.admit(context.Background(), r.attempt(c.Login()), &v, opening)
		},
		"stopped":   func(r *rig, _ *client) { r.Disconnect(text.Plain("stopped")) },
		"restarted": func(r *rig, _ *client) { r.Accept(false); r.Disconnect(text.Plain("restarted")); r.Accept(true) },
		"again":     func(_ *rig, c *client) { c.Reconfigure() },
		"elsewhere": func(r *rig, c *client) {
			to := r.game.nether
			if c.Level() == to {
				to = r.game.level
			}
			c.Respawn(Place{Level: to, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}}, 0)
		},
		"moved": func(r *rig, c *client) {
			c.Teleport(Place{Level: r.game.nether, Pos: geom.Vec3{X: 9, Y: 64, Z: 9}}, "PLUGIN")
		},
	}
	moments := map[string]func(r *rig, c *client, second way) (first way){
		"right after": nil,
		"while others hear": func(r *rig, c *client, second way) way {
			r.plugin.left = func(*Player, *text.Text) { second(r, c) }
			return nil
		},
		"while others judge": func(r *rig, c *client, second way) way {
			r.plugin.kicking = func(*Player, *text.Text) bool { second(r, c); return true }
			return nil
		},
		"while others move": func(r *rig, c *client, second way) way {
			r.plugin.teleporting = func(*Player, *Place, string) bool { second(r, c); return true }
			return nil
		},
		"a tick later": nil,
	}
	for one, first := range ways {
		for other, second := range ways {
			for moment, prepare := range moments {
				t.Run(fmt.Sprintf("%s, %s %s", one, moment, other), func(t *testing.T) {
					books := bookkeeper{saves: map[entity.ID]int{}}
					r := newRig(t, func(o *Options) { books.game = o.Game.(*game); o.Game = books })
					r.game.nether = r.addLevel("minecraft:the_nether")
					c := r.ready("A")
					left, busy := 0, false
					again := func(r *rig, c *client) {
						if !busy {
							busy = true
							second(r, c)
							busy = false
						}
					}
					if prepare != nil {
						prepare(r, c, again)
					}
					hears := r.plugin.left
					r.plugin.left = func(p *Player, m *text.Text) {
						if left++; p != c.Player || p.Gone() || r.Of(p.Body().ID) != p || r.game.levelOf(p.Body()).Ents.ByID(p.Body().ID) == nil {
							t.Error("the player is gone before others hear of it")
						}
						if hears != nil {
							hears(p, m)
						}
					}
					first(r, c)
					switch moment {
					case "a tick later":
						r.steps(1)
						second(r, c)
					case "right after":
						second(r, c)
					}
					r.steps(3)
					if !c.Gone() {
						c.Kick(text.Plain("over"))
						r.steps(1)
					}
					if n := r.log.count(" lost connection: "); left != 1 || books.saves[c.body.ID] != 1 || n != 1 || !c.Gone() {
						t.Errorf("others hear %d times, %d saves, %d lines in the log, gone %v: %q", left, books.saves[c.body.ID], n, c.Gone(), r.log.lines)
					}
					r.passes.mu.Lock()
					clear(r.passes.list)
					r.passes.mu.Unlock()
					r.checkEmpty()
				})
			}
		}
	}
}
