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
	block   string
	act     func(g *game, at geom.BlockPos, e *entity.Entity)
	ever    bool // plugins hear of it as long as somebody stands there, and not only once
	changes bool // it is also a change of the block by an entity
}{
	{"oak_pressure_plate", within, false, false},
	{"tripwire[attached=true]", within, false, false},
	{"redstone_ore[lit=false]", underfoot, true, true},
	{"farmland[moisture=7]", func(g *game, at geom.BlockPos, e *entity.Entity) { g.blocks.Land(g.level, at, e, 3) }, false, true},
	{"big_dripleaf", func(g *game, at geom.BlockPos, e *entity.Entity) {
		e.Body.Pos.Y = float64(at.Y) + 15./16
		g.blocks.Inside(g.level, e)
	}, false, true},
}

func within(g *game, _ geom.BlockPos, e *entity.Entity)     { g.blocks.Inside(g.level, e) }
func underfoot(g *game, at geom.BlockPos, e *entity.Entity) { g.blocks.Step(g.level, at, e) }

// Ways in which plugins refuse a step.
const (
	denies = 1 + iota
	cancels
	keeps // the block, which only some changes ask about
)

// footsteps lists what plugins hear of feet, and of blocks that change below them.
type footsteps struct {
	heard   []string
	refuses int
}

func (x *footsteps) listen(t *testing.T, g *game) {
	g.rules["minecraft:mob_griefing"] = 1
	g.bus.On(event.KindPlayerInteract, func(e event.Event) {
		i := e.(*event.PlayerInteract)
		if i.Action != physical || i.Hand != none || i.Face != none || !i.Held.Empty() || i.UseBlock != resultAllow {
			t.Errorf("plugins hear of %+v", i)
		}
		if x.heard = append(x.heard, "player"); x.refuses == denies {
			i.UseBlock = resultDeny
		}
		i.Cancelled = x.refuses == cancels
	})
	g.bus.On(event.KindEntityInteract, func(e event.Event) {
		x.heard = append(x.heard, "entity")
		e.(*event.EntityInteract).Cancelled = x.refuses == denies || x.refuses == cancels
	})
	g.bus.On(event.KindEntityChangeBlock, func(e event.Event) {
		x.heard = append(x.heard, "change")
		e.(*event.EntityChangeBlock).Cancelled = x.refuses == keeps
	})
}

// Plugins hear of the feet of players as of a physical action, of those of everybody else as of an entity. Both can keep a block from reacting.
func TestPluginsHearOfSteps(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g, x := newGame(t, d), &footsteps{}
		x.listen(t, g)
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 9.5, Y: 1, Z: 9.5}, "COMMAND")
		for who, e := range map[string]*entity.Entity{"player": g.join(geom.Vec3{X: 9.5, Y: 1, Z: 9.5}).Entity, "entity": cow} {
			for _, c := range treads {
				if name, _, _ := strings.Cut(c.block, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
					continue
				}
				for x.refuses = range keeps + 1 {
					want := []string{who, who, who}
					switch {
					case x.refuses == keeps && !c.changes:
						continue
					case x.refuses == keeps:
						want = []string{who, "change", who, "change", who, "change"}
					case x.refuses == 0:
						want = want[:1]
						if c.changes {
							want = append(want, "change")
						}
						if c.ever {
							want = append(want, who, who)
						}
					}
					g.put(at, c.block)
					before, _ := g.world.Get(at)
					g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 1.5, Y: 1, Z: 2.5}}, "PLUGIN")
					e.Body.OnGround, x.heard = true, nil
					for range 3 {
						c.act(g, at, e)
						g.blocks.EndTick()
					}
					if now, _ := g.world.Get(at); !slices.Equal(x.heard, want) || (now == before) != (x.refuses > 0) {
						t.Errorf("%s on %s, refused in way %d: plugins hear of %v, want %v, and it is %s", who, c.block, x.refuses, x.heard, want, g.name(at))
					}
					g.put(at, "air")
					g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 9.5, Y: 1, Z: 9.5}}, "PLUGIN")
				}
			}
		}
	})
}

// A sensor asks about everybody who steps on it while it rests, and a shrieker about players also while it shrieks.
func TestPluginsHearOfStepsOnSculk(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:sculk_shrieker") == registry.None {
			t.Skip("no sculk")
		}
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		for _, c := range []struct {
			block, who string
			heard      int
		}{{"sculk_sensor", "player", 1}, {"sculk_sensor", "entity", 1}, {"sculk_shrieker", "player", 6}, {"sculk_shrieker", "entity", 0}} {
			for refuses := range cancels + 1 {
				g, x := newGame(t, d), &footsteps{refuses: refuses}
				x.listen(t, g)
				e := g.join(geom.Vec3{X: 1.5, Y: 1.5, Z: 2.5}).Entity
				if c.who == "entity" {
					e = g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 1.5, Y: 1.5, Z: 2.5}, "COMMAND")
				}
				g.put(at, c.block)
				before, _ := g.world.Get(at)
				for range 6 {
					underfoot(g, at, e)
					g.tick()
				}
				want := c.heard
				if refuses > 0 && want > 0 {
					want = 6
				}
				now, _ := g.world.Get(at)
				if len(x.heard) != want || slices.ContainsFunc(x.heard, func(who string) bool { return who != c.who }) || (now != before) != (want > 0 && refuses == 0) {
					t.Errorf("%s on %s, refused in way %d: plugins hear of %v, and it is %s", c.who, c.block, refuses, x.heard, g.name(at))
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

// Light plates and strings ask until somebody may press them, and then not before they are free again. Weighted plates ask about everybody, and go
// on asking. A string without hooks asks nobody.
func TestWhomPlatesAskAbout(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			block        string
			first, later int  // how often plugins hear of three cows, and within 25 more ticks
			stays        bool // pressed by somebody who was refused
		}{{"oak_pressure_plate", 1, 0, true}, {"stone_pressure_plate", 1, 0, true}, {"light_weighted_pressure_plate", 3, 6, false}, {"tripwire[attached=true]", 1, 0, true}, {"tripwire", 0, 0, true}} {
			if name, _, _ := strings.Cut(c.block, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			g := newGame(t, d)
			var asked []int32
			refused := int32(-1)
			g.bus.On(event.KindEntityInteract, func(e event.Event) {
				x := e.(*event.EntityInteract)
				asked = append(asked, x.ID)
				x.Cancelled = x.ID == refused
			})
			at := geom.BlockPos{X: 1, Y: 1, Z: 2}
			g.put(at, c.block)
			free, _ := g.world.Get(at)
			pressed := func() bool { now, _ := g.world.Get(at); return now != free }
			var cows []*entity.Entity
			for range 3 {
				cows = append(cows, g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 1.5, Y: 1, Z: 2.5}, "COMMAND"))
			}
			stay := func(ticks int, on ...*entity.Entity) int {
				asked = nil
				for range ticks {
					for _, e := range on {
						g.blocks.Inside(g.level, e)
					}
					g.tick()
				}
				return len(asked)
			}
			if first, later := stay(1, cows...), stay(25, cows...); first != c.first || later != c.later || !pressed() {
				t.Errorf("%s: asked %d times and later %d times, want %d and %d", c.block, first, later, c.first, c.later)
			}
			for _, e := range cows[2:] {
				g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 9.5, Y: 1, Z: 9.5}}, "PLUGIN")
			}
			g.put(at, "air")
			g.put(at, c.block)
			refused = int32(cows[0].ID)
			stay(1, cows[:2]...)
			g.ents.Teleport(cows[1], entities.Place{Level: g.level, Pos: geom.Vec3{X: 9.5, Y: 1, Z: 9.5}}, "PLUGIN")
			if stay(45, cows[0]); pressed() != c.stays {
				t.Errorf("%s: pressed %t by one that was refused, after another one has left", c.block, pressed())
			}
		}
	})
}

// Whoever is refused is asked about once in a tick, no matter how often it moves and how many others stand there.
func TestNobodyIsRefusedTwiceInATick(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, block := range []string{"oak_pressure_plate", "light_weighted_pressure_plate", "tripwire[attached=true]", "big_dripleaf"} {
			if name, _, _ := strings.Cut(block, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			g, x := newGame(t, d), &footsteps{refuses: cancels}
			x.listen(t, g)
			at, spot := geom.BlockPos{X: 1, Y: 1, Z: 2}, geom.Vec3{X: 1.5, Y: 1, Z: 2.5}
			if g.put(at, block); block == "big_dripleaf" {
				spot.Y += 15. / 16
			}
			all := []*entity.Entity{g.join(spot).Entity}
			for range 3 {
				all = append(all, g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), spot, "COMMAND"))
			}
			for tick := range 3 {
				x.heard = nil
				for range 2 {
					for _, e := range all {
						e.Body.OnGround = true
						g.blocks.Inside(g.level, e)
					}
				}
				if slices.Sort(x.heard); !slices.Equal(x.heard, []string{"entity", "entity", "entity", "player"}) {
					t.Errorf("%s in tick %d: plugins hear of %v", block, tick, x.heard)
				}
				g.tick()
			}
		}
	})
}

// A step counts also when a listener kills the player or takes the mob away. The block comes up again, and of those who are gone nobody hears.
func TestStepsOfThoseWhoGo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			block string
			act   func(g *game, at geom.BlockPos, e *entity.Entity)
			up    bool
		}{{"oak_pressure_plate", within, true}, {"light_weighted_pressure_plate", within, true}, {"tripwire[attached=true]", within, true}, {"redstone_ore", underfoot, false}, {"farmland", treads[3].act, false}} {
			if name, _, _ := strings.Cut(c.block, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			for _, who := range []string{"player", "entity"} {
				g, x := newGame(t, d), &footsteps{}
				x.listen(t, g)
				at, spot := geom.BlockPos{X: 1, Y: 1, Z: 2}, geom.Vec3{X: 1.5, Y: 1, Z: 2.5}
				g.put(at, c.block)
				free, _ := g.world.Get(at)
				var e *entity.Entity
				if who == "player" {
					e = g.join(spot).Entity
				} else {
					e = g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), spot, "COMMAND")
				}
				g.bus.On(event.KindPlayerInteract, func(event.Event) { g.ents.SetHealth(e, 0) })
				g.bus.On(event.KindEntityInteract, func(event.Event) { g.ents.Dismiss(e) })
				c.act(g, at, e)
				if now, _ := g.world.Get(at); now == free || x.heard[0] != who || who == "entity" && len(x.heard) > 1 {
					t.Errorf("%s on %s: plugins hear of %v, and it is %s", who, c.block, x.heard, g.name(at))
				}
				if who == "player" {
					g.ents.Teleport(e, entities.Place{Level: g.level, Pos: geom.Vec3{X: 9.5, Y: 1, Z: 9.5}}, "PLUGIN")
				}
				for range 25 {
					g.tick()
				}
				if now, _ := g.world.Get(at); c.up && now != free {
					t.Errorf("%s on %s: it is %s long after", who, c.block, g.name(at))
				}
			}
		}
	})
}

// A sensor hears the step of somebody whom a listener sends far away, and not one that comes from there.
func TestSensorsHearWhoIsSentAway(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:sculk_sensor") == registry.None {
			t.Skip("no sculk")
		}
		g := newGame(t, d)
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		g.put(at, "sculk_sensor")
		cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 1.5, Y: 1.5, Z: 2.5}, "COMMAND")
		g.bus.On(event.KindEntityInteract, func(event.Event) {
			g.ents.Teleport(cow, entities.Place{Level: g.level, Pos: geom.Vec3{X: 30.5, Y: 1, Z: 30.5}}, "PLUGIN")
		})
		underfoot(g, at, cow)
		for range 5 {
			g.tick()
		}
		now, _ := g.world.Get(at)
		if name := string(d.AppendState(nil, now)); !strings.Contains(name, "sculk_sensor_phase=active") {
			t.Errorf("it is %s", name)
		}
	})
}
