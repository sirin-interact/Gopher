package game

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestThingsLeavePortalsAsTheyEnteredThem has the numbers of the official servers for a cow, which comes out in the middle between both faces of a
// portal, and for a falling block, which does not.
func TestThingsLeavePortalsAsTheyEnteredThem(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r.join("Alice")
		r.must("gamemode spectator Alice") // who pushes nobody
		ways := hear[event.PortalExit](h, nil)
		comes := func(what, in, kind, data, at string) (x event.PortalExit) {
			t.Helper()
			from := 0
			r.do(func() { from = len(*ways) })
			r.must(fmt.Sprintf("execute in %s run summon %s %s {%s,NoGravity:1b,Rotation:[30f,10f],Motion:[0.05,0.1,-0.2]}", in, kind, at, data))
			r.until(what, func() (came bool) {
				r.do(func() {
					if came = len(*ways) > from; came {
						x = (*ways)[from]
					}
				})
				return came
			})
			r.must("kill @e[type=!minecraft:player]")
			return x
		}
		compare := func(what string, x event.PortalExit, pos, speed geom.Vec3, rot geom.Rot) {
			t.Helper()
			for name, d := range map[string]float64{
				"x": x.To.X - pos.X, "y": x.To.Y - pos.Y, "z": x.To.Z - pos.Z, "speed x": x.After.X - speed.X, "speed y": x.After.Y - speed.Y, "speed z": x.After.Z - speed.Z,
				"yaw": float64(x.To.Yaw - rot.Yaw), "pitch": float64(x.To.Pitch - rot.Pitch),
			} {
				if math.Abs(d) > 0.0002 {
					t.Errorf("%s: %s is off by %.4f in %+v with %+v", what, name, d, x.To, x.After)
				}
			}
		}
		goes := func(what, in, kind, data, at string, pos, speed geom.Vec3, rot geom.Rot) {
			t.Helper()
			compare(what, comes(what, in, kind, data, at), pos, speed, rot)
		}
		below := "execute in minecraft:the_nether run "
		r.must("forceload add 0 0")
		r.must("fill 7 4 8 10 8 8 minecraft:obsidian")
		r.must("fill 8 5 8 9 7 8 minecraft:nether_portal[axis=x]")
		r.must(below + "forceload add -16 -16 15 15")
		r.must(below + "fill 0 4 -1 0 12 5 minecraft:obsidian")
		r.must(below + "fill 0 5 0 0 7 1 minecraft:nether_portal[axis=z]")
		straight, aside := geom.Vec3{X: 0.05, Y: 0.1, Z: -0.2}, geom.Vec3{X: 0.2, Y: 0.1, Z: 0.05}
		const place, still = "8.6 5.5 8.2", "NoAI:1b"
		goes("a cow, turned", "minecraft:overworld", "cow", still, place, geom.Vec3{X: 0.5, Y: 5.5, Z: 0.6}, aside, geom.Rot{Yaw: 120, Pitch: 10})
		goes("a cow at the top", "minecraft:overworld", "cow", still, "9.0 7.3 8.5", geom.Vec3{X: 0.5, Y: 6.6, Z: 1}, aside, geom.Rot{Yaw: 120, Pitch: 10})
		const sand = `BlockState:{Name:"minecraft:sand"},Time:1` // which goes one step before it is in the portal
		x := comes("sand, turned", "minecraft:overworld", "falling_block", sand, "8.6 5.5 8.6")
		compare("sand, turned", x, geom.Vec3{X: 0.4, Y: 5.6, Z: 0.65}, geom.Vec3{X: -x.Before.Z, Y: x.Before.Y, Z: x.Before.X}, geom.Rot{Yaw: 120, Pitch: 10})
		r.must(below + "fill 0 4 -1 0 12 5 minecraft:air")
		r.must(below + "fill -1 4 0 5 12 0 minecraft:obsidian")
		r.must(below + "fill 0 5 0 4 11 0 minecraft:nether_portal[axis=x]")
		goes("a cow to a larger portal", "minecraft:overworld", "cow", still, place, geom.Vec3{X: 1.0091, Y: 6.75, Z: 0.5}, straight, geom.Rot{Yaw: 30, Pitch: 10})
		goes("a ghast, too large for the first portal", "minecraft:overworld", "ghast", still, place, geom.Vec3{X: 2.5, Y: 5, Z: 0.5}, straight, geom.Rot{Yaw: 30, Pitch: 10})

		r.must("setblock 4 20 4 minecraft:end_portal")
		r.must("execute in minecraft:the_end run forceload add 96 0")
		goes("a cow to the End", "minecraft:overworld", "cow", still, "4.5 20.3 4.5", geom.Vec3{X: 100.5, Y: 50, Z: 0.5}, geom.Vec3{X: 0.1982, Y: 0.1, Z: -0.0567}, geom.Rot{Yaw: 90, Pitch: 10})
		r.must("gamerule minecraft:respawn_radius 0")
		r.must("setworldspawn 4 4 12 70 20")
		r.must("execute in minecraft:the_end run setblock 100 60 8 minecraft:end_portal")
		goes("a cow back home", "minecraft:the_end", "cow", still, "100.5 60.3 8.5", geom.Vec3{X: 4.5, Y: 4, Z: 12.5}, geom.Vec3{X: 0.1616, Y: 0.1624, Z: -0.0056}, geom.Rot{Yaw: 100, Pitch: 30})

		// How far something gets while the land on the other side is made does not matter.
		hear(h, func(*event.PortalCreate) {
			l := r.main().level
			for _, e := range slices.Collect(l.Ents.(*entity.Index).All()) {
				if at := e.Body.Pos; !isPlayer(e) {
					r.entities.Move(e, entities.Place{Level: l, Pos: geom.Vec3{X: at.X - 4, Y: at.Y + 1, Z: at.Z + 7}, Rot: e.Body.Rot})
				}
			}
		})
		r.must("forceload add 800 0")
		r.until("land far away", func() (there bool) {
			r.do(func() { there = r.main().level.Blocks.Column(geom.ChunkPos{X: 50}) != nil })
			return there
		})
		r.must("fill 807 4 8 810 8 8 minecraft:obsidian")
		r.must("fill 808 5 8 809 7 8 minecraft:nether_portal[axis=x]")
		x = comes("sand to new land", "minecraft:overworld", "falling_block", sand, "808.6 5.5 8.6")
		var corner geom.BlockPos
		r.do(func() {
			corner, _, _, _ = r.blocks.PortalAt(r.landNamed(theNether).level, geom.Vec3{X: x.To.X, Y: x.To.Y, Z: x.To.Z}.Block())
		})
		compare("sand to new land", x, geom.Vec3{X: float64(corner.X) + 0.65, Y: float64(corner.Y) + 0.6, Z: float64(corner.Z) + 0.4}, x.Before, geom.Rot{Yaw: 30, Pitch: 10})
	})
}
