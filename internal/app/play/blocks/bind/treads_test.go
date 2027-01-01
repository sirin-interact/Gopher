package bind

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// treads are blocks that react to somebody who stands on them, falls on them or is inside of them.
var treads = []struct {
	block string
	act   func(g *game, at geom.BlockPos, e *entity.Entity)
}{
	{"oak_pressure_plate", within},
	{"tripwire", within},
	{"redstone_ore[lit=false]", func(g *game, at geom.BlockPos, e *entity.Entity) { g.blocks.Step(g.level, at, e) }},
	{"farmland[moisture=7]", func(g *game, at geom.BlockPos, e *entity.Entity) { g.blocks.Land(g.level, at, e, 3) }},
	{"big_dripleaf", func(g *game, at geom.BlockPos, e *entity.Entity) {
		e.Body.Pos.Y = float64(at.Y) + 15./16
		g.blocks.Inside(g.level, e)
	}},
}

func within(g *game, _ geom.BlockPos, e *entity.Entity) { g.blocks.Inside(g.level, e) }

// Plugins hear of the feet of players as of a physical action, of those of everybody else as of an entity. Both can keep a block from reacting.
func TestPluginsHearOfSteps(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		g.rules["minecraft:mob_griefing"] = 1
		var heard []string
		refuses := 0
		g.bus.On(event.KindPlayerInteract, func(e event.Event) {
			x := e.(*event.PlayerInteract)
			if x.Action != physical || x.Hand != none || x.Face != none || !x.Held.Empty() || x.UseBlock != resultAllow {
				t.Errorf("plugins hear of %+v", x)
			}
			heard = append(heard, "player")
			if refuses == 1 {
				x.UseBlock = resultDeny
			}
			x.Cancelled = refuses == 2
		})
		g.bus.On(event.KindEntityInteract, func(e event.Event) {
			heard = append(heard, "entity")
			e.(*event.EntityInteract).Cancelled = refuses > 0
		})
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 9.5, Y: 1, Z: 9.5}, "COMMAND")
		for who, e := range map[string]*entity.Entity{"player": g.join(geom.Vec3{X: 9.5, Y: 1, Z: 9.5}).Entity, "entity": cow} {
			for _, c := range treads {
				if name, _, _ := strings.Cut(c.block, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
					continue
				}
				for refuses = range 3 {
					heard = nil
					g.put(at, c.block)
					before, _ := g.world.Get(at)
					g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 1.5, Y: 1, Z: 2.5}}, "PLUGIN")
					e.Body.OnGround = true
					for range 3 {
						c.act(g, at, e)
					}
					switch now, _ := g.world.Get(at); {
					case refuses > 0 && (now != before || len(heard) != 3):
						t.Errorf("%s on %s: refused %d times, and it is %s", who, c.block, len(heard), g.name(at))
					case refuses == 0 && (now == before || len(heard) != 1):
						t.Errorf("%s on %s: asked %d times, and it is %s", who, c.block, len(heard), g.name(at))
					}
					if slices.ContainsFunc(heard, func(x string) bool { return x != who }) {
						t.Errorf("%s on %s: plugins hear of %v", who, c.block, heard)
					}
					g.put(at, "air")
					g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 9.5, Y: 1, Z: 9.5}}, "PLUGIN")
				}
			}
		}
	})
}

// Few steps crack an egg, and only of those plugins hear. An egg that they spare stays.
func TestPluginsHearOfCrackedEggs(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:turtle_egg") == registry.None {
			t.Skip("no eggs")
		}
		g := newGame(t, d)
		heard, refuses := 0, true
		g.bus.On(event.KindPlayerInteract, func(e event.Event) {
			heard++
			e.(*event.PlayerInteract).Cancelled = refuses
		})
		p, at := g.join(geom.Vec3{X: 1.5, Y: 2, Z: 2.5}), geom.BlockPos{X: 1, Y: 1, Z: 2}
		g.put(at, "turtle_egg[eggs=4]")
		whole, _ := g.world.Get(at)
		stays := func() bool { now, _ := g.world.Get(at); return now == whole }
		for range 3000 {
			g.blocks.Step(g.level, at, p.Entity)
		}
		if heard == 0 || !stays() {
			t.Errorf("asked %d times, and it is %s", heard, g.name(at))
		}
		for heard, refuses = 0, false; heard == 0 && stays(); {
			g.blocks.Step(g.level, at, p.Entity)
		}
		if stays() {
			t.Error("the eggs stay whole although nobody minds")
		}
	})
}

// Everybody who steps on a plate is heard once, also when others press it already, and again after having left it.
func TestPlatesAskOnceAboutEverybody(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, block := range []string{"oak_pressure_plate", "light_weighted_pressure_plate", "tripwire"} {
			if d.ID("minecraft:block", key.MC(block)) == registry.None {
				continue
			}
			g := newGame(t, d)
			asked := map[int32]int{}
			g.bus.On(event.KindEntityInteract, func(e event.Event) { asked[e.(*event.EntityInteract).ID]++ })
			at := geom.BlockPos{X: 1, Y: 1, Z: 2}
			g.put(at, block)
			free, _ := g.world.Get(at)
			var cows [2]*entity.Entity
			moves := func(e *entity.Entity, on bool) {
				to := geom.Vec3{X: 9.5, Y: 1, Z: 9.5}
				if on {
					to = geom.Vec3{X: 1.5, Y: 1, Z: 2.5}
				}
				g.ents.Teleport(e, entities.Place{Level: g.level, Pos: to}, "PLUGIN")
			}
			for i := range cows {
				cows[i] = g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 9.5, Y: 1, Z: 9.5}, "COMMAND")
			}
			stay := func(ticks int, on ...*entity.Entity) {
				for range ticks {
					for _, e := range on {
						g.blocks.Inside(g.level, e)
					}
					g.tick()
				}
			}
			moves(cows[0], true)
			stay(50, cows[0])
			if now, _ := g.world.Get(at); now == free {
				t.Errorf("%s is not pressed", block)
			}
			moves(cows[1], true)
			stay(1, cows[:]...)
			if a, b := asked[int32(cows[0].ID)], asked[int32(cows[1].ID)]; a != 1 || b != 1 {
				t.Errorf("%s: asked %d times about the first and %d times about the second one", block, a, b)
			}
			moves(cows[0], false)
			stay(50, cows[1])
			moves(cows[1], false)
			stay(50)
			if now, _ := g.world.Get(at); now != free {
				t.Errorf("%s is still pressed", block)
			}
			moves(cows[0], true)
			stay(50, cows[0])
			if a, b := asked[int32(cows[0].ID)], asked[int32(cows[1].ID)]; a != 2 || b != 1 {
				t.Errorf("%s: asked %d times about the one that came back and %d times about the other one", block, a, b)
			}
		}
	})
}
