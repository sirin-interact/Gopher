package game

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	debugLand  = "minecraft:debug" // the generator of a world that shows every block in all its states
	debugSpawn = 80
)

func (l *land) debug() bool {
	kind, _ := generatorOf(l.generator)
	return kind == debugLand
}

// fixed reports whether the blocks of a world stay as they are, which those of a debug world did before 26.4.
func (g *Game) fixed(l *land) bool { return l.debug() && g.data.Version.Protocol < protocol26_4 }

// beginDebug sets what a debug world begins with. In the run that makes it, whoever is new looks on.
func (g *Game) beginDebug() {
	if l := g.main(); !l.debug() || g.begun(l) {
		return
	}
	g.levels.info.Spawn = geom.BlockPos{Y: debugSpawn}
	g.levels.info.Raw.PutBool("initialized", true) // nobody looks for a better place
	g.opt.Mode = uint8(entities.Spectator)
	var off []key.Key
	if g.data.Version.Protocol >= protocol26_1 {
		off = append(off, "minecraft:advance_weather")
	}
	if g.data.Version.Protocol >= protocol26_4 {
		off = append(off, "minecraft:advance_time", "minecraft:spawn_wandering_traders", "minecraft:tnt_explodes")
	}
	for _, name := range off {
		if id := g.data.ID(ruleRegistry, name); id != registry.None {
			for _, l := range g.lands {
				l.rules[id] = 0
			}
		}
	}
}

// freezeDebug stops the time of a debug world at every start since 26.4.
func (g *Game) freezeDebug() {
	if g.main().debug() && g.data.Version.Protocol >= protocol26_4 {
		g.opt.Engine.Freeze(true)
	}
}
