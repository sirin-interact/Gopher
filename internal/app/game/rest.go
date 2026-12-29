package game

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const ticksPerSecond = 20

// rest lets a server stand still in which nobody has been for a while.
type rest struct {
	after  int  // seconds, not more than 0 for never
	awake  bool // a plugin forbids it
	empty  int  // ticks without anybody
	paused bool
}

// turnRest comes before everything that stands still.
func (g *Game) turnRest(*tick.Tick) {
	r := &g.rest
	if r.empty++; g.sessions.Online() > 0 || r.after <= 0 || r.awake {
		r.empty = 0
	}
	pause := r.empty > 0 && r.empty >= r.after*ticksPerSecond
	if pause == r.paused {
		return
	}
	r.paused = pause
	g.opt.Engine.Rest(pause)
	if pause {
		g.log.Infof("Server empty for %d seconds, pausing", r.after)
		saver{g}.Save(false, func(err error) {
			if err != nil {
				g.log.Errorf("Not everything could be saved: %v", err)
			}
		})
	}
}

func dashed(id [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

// Obituaries says whose deaths the log tells.
type Obituaries struct{ Named, Villagers bool }

// mourn writes down that a being with a name or a villager has died, for those who want to know who killed it.
func (g *Game) mourn(e *entity.Entity, named bool, why func() text.Text) {
	about := &g.data.Entities[e.Type]
	villager := about.Key == "minecraft:villager" || about.Key == "minecraft:zombie_villager"
	if !(named && g.opt.Obituaries.Named) && !(villager && g.opt.Obituaries.Villagers) {
		return
	}
	place := "nowhere"
	if l := g.entities.Level(e); l != nil {
		place = g.land(l).name
	}
	at := e.Body.Pos
	who := fmt.Sprintf("%s['%s'/%d, uuid='%s', l='ServerLevel[%s]', x=%.2f, y=%.2f, z=%.2f]",
		about.Class, g.lang.Plain(g.entities.NameOf(e)), e.ID, dashed(e.UUID), place, at.X, at.Y, at.Z)
	if villager && g.opt.Obituaries.Villagers {
		g.log.Infof("Villager %s died, message: '%s'", who, g.lang.Plain(why()))
	} else {
		g.log.Infof("Named entity %s died: %s", who, g.lang.Plain(why()))
	}
}
