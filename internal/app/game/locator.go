package game

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// teamTints are the colours of teams as RGB, in the order of scoreboard.Colors.
var teamTints = [...]int32{
	0x000000, 0x0000AA, 0x00AA00, 0x00AAAA, 0xAA0000, 0xAA00AA, 0xFFAA00, 0xAAAAAA,
	0x555555, 0x5555FF, 0x55FF55, 0x55FFFF, 0xFF5555, 0xFF55FF, 0xFFFF55, 0xFFFFFF,
}

// signal is what the locator bars of others show of a player.
func (g *Game) signal(e *entity.Entity) (s publish.Signal) {
	const sneaks, invisible = 2, 32 // in the shared flags
	p, ok := e.Logic.(*entities.Player)
	if !ok || (rules{g}).Rule(g.entities.Level(e), "minecraft:locator_bar") == 0 {
		return s
	}
	reach := func(name string) float64 {
		id := g.data.ID("minecraft:attribute", key.Key("minecraft:waypoint_"+name))
		if id == registry.None {
			return 0
		}
		return p.Value(id)
	}
	s.Color, s.Hears = -1, reach("receive_range")
	if t := g.teamOf(e); t != nil && t.Color >= 0 && int(t.Color) < len(teamTints) {
		s.Color = teamTints[t.Color]
	}
	if hides := e.Flag(g.sharedFlags, invisible) && p.Mode != entities.Spectator; !hides && !e.Flag(g.sharedFlags, sneaks) {
		s.Sends = reach("transmit_range")
	}
	return s
}
