package game

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestPlayersGetOffAndUpAsOnPaper compares what plugins hear, in its order, with what Paper 1.21.11 and 26.4.1 tell them.
func TestPlayersGetOffAndUpAsOnPaper(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		r.must("gamerule minecraft:advance_time false")
		r.must("gamerule minecraft:spawn_mobs false")
		r.must("tp Alice 2.5 4 2.5 45 0")
		a.confirm()
		var heard []string
		places := map[string]event.PlayerTeleport{}
		h.On(event.KindPlayerTeleport, func(e event.Event) {
			x := e.(*event.PlayerTeleport)
			heard, places[x.Cause] = append(heard, x.Cause), *x
		})
		h.On(event.KindVehicleEnter, func(e event.Event) {
			heard = append(heard, map[bool]string{false: "on", true: "off"}[e.(*event.VehicleEnter).Exit])
		})
		h.On(event.KindPlayerBedLeave, func(event.Event) { heard = append(heard, "up") })
		h.On(event.KindPlayerDeath, func(event.Event) { heard = append(heard, "dies") })
		h.On(event.KindPlayerQuit, func(event.Event) { heard = append(heard, "quits") })
		hears := func(what string, does func(), want ...string) {
			t.Helper()
			r.do(func() { heard = nil })
			does()
			a.settle()
			a.settle()
			r.do(func() {
				if !slices.Equal(heard, want) {
					t.Errorf("%s: the plugins hear %v, want %v", what, heard, want)
				}
			})
		}
		boat := func() (id int32) {
			e := r.summon("minecraft:oak_boat", geom.Vec3{X: 5.5, Y: 4, Z: 5.5}, "{}")
			r.do(func() {
				if !r.entities.Ride(who.body.Entity, e) {
					t.Error("does not get in")
				}
			})
			return int32(e.ID)
		}
		free := func() {
			t.Helper()
			r.do(func() {
				if who.body.Vehicle != 0 {
					t.Error("still rides")
				}
			})
			r.must("kill @e[type=!minecraft:player]")
		}
		boat()
		hears("the boat is killed", func() { r.must("kill @e[type=minecraft:oak_boat]") }, "off", "DISMOUNT")
		free()
		boat()
		hears("a command moves the player", func() { r.must("tp Alice 2.5 4 2.5") }, "COMMAND", "off")
		a.confirm()
		free()
		boat()
		hears("a command moves the boat", func() { r.must("tp @e[type=minecraft:oak_boat] 9.5 4 5.5") }, "COMMAND")
		r.do(func() {
			if who.body.Vehicle == 0 || who.body.Body.Pos.X != 9.5 {
				t.Errorf("does not come along, is at %v", who.body.Body.Pos)
			}
		})
		r.must("kill @e[type=!minecraft:player]")
		id := boat()
		hears("a plugin moves the boat into another world", func() {
			r.do(func() {
				to := plugapi.Loc{W: int32(r.landNamed(theNether).level.Index), X: 5.5, Y: 4, Z: 5.5}
				if ok, err := r.api.Core().EntityTeleport(id, to, "PLUGIN", 0); !ok || err != nil {
					t.Errorf("it stays: %v, %v", ok, err)
				}
			})
		}, "off", "DISMOUNT", "PLUGIN", "on")
		r.do(func() {
			if l := r.entities.Level(who.body.Entity); l != r.landNamed(theNether).level || who.body.Vehicle == 0 {
				t.Errorf("is in %s, on %d", l.Dim.Key, who.body.Vehicle)
			}
		})
		r.must("execute in minecraft:overworld run tp Alice 2.5 4 2.5 45 0")
		a.settle()
		r.must("execute in minecraft:the_nether run kill @e[type=!minecraft:player]")

		end := r.landNamed(theEnd).level
		r.must("execute in minecraft:the_end run forceload add 96 -16 111 15")
		r.must("summon minecraft:minecart 9.5 10 9.5 {NoGravity:1b}")
		hears("a cart goes into a portal", func() {
			r.must("ride Alice mount @e[type=minecraft:minecart,limit=1]")
			r.must("setblock 9 10 9 minecraft:end_portal")
			r.until("the End", func() (there bool) {
				r.do(func() { there = r.entities.Level(who.body.Entity) == end })
				return there
			})
		}, "on", "off", "DISMOUNT", "END_PORTAL", "on")
		through := places["END_PORTAL"]
		if off := places["DISMOUNT"]; through.From != off.To || through.To.Yaw != off.To.Yaw+90 {
			t.Errorf("goes through the portal from %+v to %+v after %+v", through.From, through.To, off)
		}
		r.do(func() {
			if who.body.Vehicle == 0 || who.body.Body.Rot.Yaw != through.To.Yaw {
				t.Errorf("comes out on %d and looks along %v", who.body.Vehicle, who.body.Body.Rot)
			}
		})
		r.must("setblock 9 10 9 minecraft:air")
		r.must("execute in minecraft:overworld run tp Alice 2.5 4 2.5 45 0")
		a.settle()
		r.must("execute in minecraft:the_end run kill @e[type=minecraft:minecart]")

		// In bed
		foot := geom.BlockPos{X: 4, Y: 4, Z: 2}
		sleeps := func() {
			t.Helper()
			r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east] strict", foot.X, foot.Y, foot.Z))
			r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east] strict", foot.X+1, foot.Y, foot.Z))
			r.must("time set midnight")
			r.do(func() {
				if !r.sleep(who.body, foot, true) {
					t.Error("does not sleep")
				}
			})
			a.settle()
		}
		awake := func(what string, at geom.Vec3) {
			t.Helper()
			r.do(func() {
				if _, asleep := who.body.Asleep(); asleep || who.bed != nil || who.body.Body.Pos != at {
					t.Errorf("%s: asleep %v, at %v, want %v", what, asleep, who.body.Body.Pos, at)
				}
			})
		}
		sleeps()
		var lies geom.Vec3
		r.do(func() { lies = who.body.Body.Pos })
		hears("a command moves a sleeper", func() { r.must("execute as Alice at @s run tp @s ~3 ~ ~") }, "up", "EXIT_BED", "COMMAND")
		beside := places["EXIT_BED"]
		if beside.From.X != beside.To.X || beside.From.Z != beside.To.Z || beside.From.Yaw == beside.To.Yaw {
			t.Errorf("gets up from %+v to %+v", beside.From, beside.To)
		}
		side := geom.Vec3{X: beside.To.X, Y: beside.To.Y, Z: beside.To.Z}
		awake("after the command", side.Plus(geom.Vec3{X: 3}))
		r.must("tp Alice 2.5 4 2.5 45 0")
		a.confirm()
		sleeps()
		hears("a plugin moves a sleeper", func() {
			r.do(func() {
				if ok, err := r.api.Core().EntityTeleport(int32(who.body.ID), plugapi.Loc{X: 9.5, Y: 4, Z: 9.5}, "PLUGIN", 0); ok || err != nil {
					t.Errorf("it can: %v, %v", ok, err)
				}
			})
		})
		hears("the bed goes", func() {
			r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:air strict", foot.X, foot.Y, foot.Z, foot.X+1, foot.Y, foot.Z))
		}, "up")
		awake("without a bed", lies)
		r.must("tp Alice 2.5 4 2.5 45 0")
		a.confirm()
		sleeps()
		hears("becomes a spectator", func() { r.must("gamemode spectator Alice") }, "up", "EXIT_BED")
		awake("as a spectator", side)
		r.must("gamemode survival Alice")
		r.must("tp Alice 2.5 4 2.5 45 0")
		a.confirm()
		sleeps()
		hears("dies in bed", func() { r.do(func() { r.entities.Die(who.body.Entity) }) }, "dies", "up", "EXIT_BED")
		a.push(in.Respawn{})
		r.until("the new life", func() (lives bool) { r.do(func() { lives = !who.body.Dead() }); return lives })
		sleeps()
		hears("quits in bed", func() { r.do(func() { who.session.Kick(text.Plain("bye")) }) }, "up", "EXIT_BED", "quits")
		a = r.join("Alice")
		who = a.person()
		awake("again", side)
		boat()
		var seat geom.Vec3
		r.do(func() { seat = who.body.Body.Pos })
		hears("quits in a boat", func() { r.do(func() { who.session.Kick(text.Plain("bye")) }) }, "quits", "off", "DISMOUNT")
		hears("comes back", func() { a = r.join("Alice") }, "on")
		who = a.person()
		r.do(func() {
			if who.body.Vehicle == 0 || who.body.Body.Pos.X != seat.X {
				t.Errorf("sits on %d at %v", who.body.Vehicle, who.body.Body.Pos)
			}
		})
	})
}
