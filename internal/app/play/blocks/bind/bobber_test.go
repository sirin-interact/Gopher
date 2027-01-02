package bind

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestWhatBobbersDoToBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		others := &nothing{}
		g.hands.Beings.Others = others
		var plates, portals, lit int
		var cause uint8
		refused := false
		g.bus.On(event.KindEntityInteract, func(e event.Event) {
			plates++
			e.(*event.EntityInteract).Cancelled = refused
		})
		g.bus.On(event.KindPortalTouch, func(event.Event) { portals++ })
		g.bus.On(event.KindBlockIgnite, func(e event.Event) { lit, cause = lit+1, e.(*event.BlockIgnite).Cause })
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		bobber := g.ents.Types.New(g.ents.NewID(), entity.UUID{2}, d.ID("minecraft:entity_type", "minecraft:fishing_bobber"))
		bobber.Logic, bobber.Dim = &entities.Bobber{}, g.level.Dim.Key
		bobber.Body.Pos = geom.Vec3{X: 1.5, Y: 1, Z: 2.5}
		if err := g.ents.Enter(bobber, g.level); err != nil {
			t.Fatal(err)
		}
		for name, presses := range map[string]bool{
			"oak_pressure_plate": true, "stone_pressure_plate": false, "light_weighted_pressure_plate": true,
			"heavy_weighted_pressure_plate": true, "tripwire[attached=true]": true, "nether_portal": false,
		} {
			if kind, _, _ := strings.Cut(name, "["); d.ID("minecraft:block", key.MC(kind)) == registry.None {
				continue
			}
			for _, refused = range []bool{true, false} {
				plates, portals = 0, 0
				g.put(at, name)
				before, _ := g.world.Get(at)
				g.blocks.Inside(g.level, bobber)
				g.blocks.EndTick()
				if now, _ := g.world.Get(at); (now != before) != (presses && !refused) {
					t.Errorf("a bobber on %s, refused %t: pressed %t", name, refused, now != before)
				}
				if plates > 0 != presses {
					t.Errorf("a bobber on %s: %d questions", name, plates)
				}
				if portals > 0 != (name == "nether_portal") {
					t.Errorf("a bobber in %s: plugins hear %d times of a portal", name, portals)
				}
				g.put(at, "air")
			}
		}
		if others.portals != 0 {
			t.Error("a portal takes a bobber along")
		}

		g.ents.SetAlight(bobber, true) // which is only for the eye
		for _, burns := range []bool{false, true} {
			if burns {
				entities.SetFire(bobber, 100)
			}
			g.put(at, "tnt")
			g.blocks.Strike(g.level, at, geom.North, geom.Vec3{X: 1.5, Y: 1.5, Z: 2}, bobber)
			if now, _ := g.world.Get(at); (now == block.Air) != burns {
				t.Errorf("TNT is lit: %t, want %t", now == block.Air, burns)
			}
		}
		g.put(at, "candle[lit=false]")
		g.blocks.Strike(g.level, at, geom.North, geom.Vec3{X: 1.5, Y: 1.2, Z: 2}, bobber)
		if lit != 1 || cause != uint8(blocks.ByArrow) {
			t.Errorf("a burning bobber lights a candle: %d questions, cause %d", lit, cause)
		}
	})
}

// TestWhatBurningShotsLight: with the rule off shots of mobs only light candles.
func TestWhatBurningShotsLight(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		at, refused := geom.BlockPos{X: 1, Y: 1, Z: 2}, false
		type question struct {
			at geom.BlockPos
			by int32
		}
		var asked []question
		var why uint8
		g.bus.On(event.KindBlockIgnite, func(e event.Event) {
			x := e.(*event.BlockIgnite)
			asked, why, x.Cancelled = append(asked, question{x.Block, x.By}), x.Cause, refused
		})
		g.bus.On(event.KindEntityChangeBlock, func(e event.Event) { // TNT
			x := e.(*event.EntityChangeBlock)
			asked, x.Cancelled = append(asked, question{x.Block, x.ID}), refused
		})
		player := g.join(geom.Vec3{X: -4, Y: 1, Z: -4}).Entity
		mob := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: -8, Y: 1, Z: -8}, entities.Summoned)
		for kind, cause := range map[key.Key]blocks.Spark{"minecraft:arrow": blocks.ByArrow, "minecraft:small_fireball": blocks.ByFireball} {
			for _, by := range []*entity.Entity{nil, player, mob} {
				shot := g.ents.Shoot(g.level, entities.Shot{Kind: d.ID("minecraft:entity_type", kind), By: by, At: geom.Vec3{X: 1.5, Y: 3, Z: 1}, Way: geom.Vec3{Z: 1}, Force: 1, Fire: 100})
				if shot == nil {
					t.Fatalf("no %s", kind)
				}
				for _, text := range []string{"campfire[lit=false]", "candle[lit=false]", "candle_cake[lit=false]", "tnt"} {
					for _, rule := range []int32{1, 0} {
						for _, refused = range []bool{false, true} {
							g.rules["minecraft:mob_griefing"], asked = rule, nil
							g.put(at, text)
							before, _ := g.world.Get(at)
							g.blocks.Strike(g.level, at, geom.North, geom.Vec3{X: 1.5, Y: 1.2, Z: 2}, shot)
							now, _ := g.world.Get(at)
							asks := by != mob || rule == 1 || strings.HasPrefix(text, "candle")
							if (len(asked) == 1) != asks || (now != before) != (asks && !refused) {
								t.Errorf("%s of a mob: %t, rule %d, refused %t: %s became %s, questions %+v", kind, by == mob, rule, refused, text, g.name(at), asked)
							}
							if len(asked) > 0 && asked[0] != (question{at, int32(shot.ID)}) {
								t.Errorf("asked about %+v", asked[0])
							}
							if len(asked) > 0 && text != "tnt" && why != uint8(cause) {
								t.Errorf("%s lights %s with the cause %d, want %d", kind, text, why, cause)
							}
						}
					}
				}
			}
		}
	})
}
