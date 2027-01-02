package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// kinds returns the beings of a type in a land. Only for the tick.
func (r *rig) kinds(l *land, kind key.Key) (all []*entity.Entity) {
	population{r.Game}.Each(l.level, func(e *entity.Entity) bool {
		if r.data.Entities[e.Type].Key == kind {
			all = append(all, e)
		}
		return true
	})
	return all
}

// TestHowLongPortalsRestForThings: vehicles are ready much sooner than everything else, and shots at once.
func TestHowLongPortalsRestForThings(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		for kind, want := range map[key.Key]uint64{
			"minecraft:cow": 300, "minecraft:item": 300, "minecraft:tnt": 300, "minecraft:experience_orb": 300, "minecraft:minecart": 10, "minecraft:chest_minecart": 10, "minecraft:tnt_minecart": 10,
			"minecraft:oak_boat": 10, "minecraft:oak_chest_boat": 10, "minecraft:bamboo_raft": 10, "minecraft:arrow": 2, "minecraft:snowball": 2, "minecraft:ender_pearl": 2, "minecraft:small_fireball": 2,
			"minecraft:trident": 2, "minecraft:splash_potion": 2, "minecraft:wind_charge": 2, "minecraft:firework_rocket": 2,
		} {
			more := ""
			if kind == "minecraft:item" {
				more = `,Item:{id:"minecraft:stone",count:1}`
			}
			r.must("summon " + string(kind) + " 8.5 20 8.5 {NoGravity:1b" + more + "}")
			r.do(func() {
				l := r.main().level
				all := r.kinds(r.main(), kind)
				if len(all) != 1 {
					t.Errorf("%d of %s", len(all), kind)
					return
				}
				e := all[0]
				x := &passage{}
				r.portals.by = map[entity.ID]*passage{}
				r.arrived(e, l, x)
				if got := x.rests - r.thisTick(); got != want {
					t.Errorf("portals rest %d ticks for %s, not %d", got, kind, want)
				}
				x.last, x.rests = 0, r.thisTick()+1
				(others{r.Game}).InPortal(e, blocks.Place{Level: l, Pos: geom.BlockPos{X: 8, Y: 20, Z: 8}, State: stateOf(r.data, "minecraft:nether_portal")})
				if got := x.rests - r.thisTick(); got != want || x.away {
					t.Errorf("inside of a portal it is %d ticks for %s, not %d", got, kind, want)
				}
				r.entities.Vanish(e)
			})
		}
	})
}

// TestWhoRidesThroughAPortalNeedNotWait: only the vehicle does.
func TestWhoRidesThroughAPortalNeedNotWait(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("execute in minecraft:the_end run forceload add 0 0")
		r.until("land in the End", func() (there bool) {
			r.do(func() { there = r.landNamed(theEnd).level.Blocks.Column(geom.ChunkPos{}) != nil })
			return there
		})
		r.must(`summon minecraft:minecart 8.5 20 8.5 {NoGravity:1b,Passengers:[{id:"minecraft:cow"}]}`)
		r.do(func() {
			carts := r.kinds(r.main(), "minecraft:minecart")
			if len(carts) != 1 {
				t.Errorf("%d carts", len(carts))
				return
			}
			end := r.landNamed(theEnd)
			r.portals.by = map[entity.ID]*passage{}
			r.arrive(carts[0], entities.Place{Level: end.level, Pos: geom.Vec3{X: 8.5, Y: 40, Z: 8.5}}, entities.ThroughEnd, &passage{})
			carts, cows := r.kinds(end, "minecraft:minecart"), r.kinds(end, "minecraft:cow")
			if len(carts) != 1 || len(cows) != 1 || cows[0].Vehicle != carts[0].ID {
				t.Errorf("%d carts and %d cows arrive, not one on the other", len(carts), len(cows))
				return
			}
			if got := r.portals.by[carts[0].ID].rests - r.thisTick(); got != 10 {
				t.Errorf("the cart waits %d ticks", got)
			}
			if x := r.portals.by[cows[0].ID]; x != nil && x.rests > r.thisTick() {
				t.Errorf("the cow waits %d ticks", x.rests-r.thisTick())
			}
		})
	})
}

// TestBossesRideThroughPortals: as measured, a wither or a dragon goes through no portal by itself, but along with what it rides on. A plugin can
// let a wither pass.
func TestBossesRideThroughPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		alice := r.join("Alice")
		r.must("setblock 8 20 8 minecraft:end_portal")
		r.must("execute in minecraft:the_end run forceload add 100 0")
		for _, c := range []struct {
			boss, mount key.Key
			more        string
			goes        bool
		}{
			{"minecraft:wither", "minecraft:minecart", "", true}, {"minecraft:wither", "", "", false}, {"minecraft:wither", "", `,"Gopher.Travels":1b`, true},
			{"minecraft:ender_dragon", "minecraft:minecart", "", true}, {"minecraft:ender_dragon", "", "", false}, {"minecraft:ender_dragon", "", `,"Gopher.Travels":1b`, false},
		} {
			what, one := string(c.boss)+" on "+string(c.mount)+c.more, "summon "+string(c.boss)+" 8.5 20 8.5 {NoAI:1b,NoGravity:1b"+c.more+"}"
			if c.mount != "" {
				one = "summon " + string(c.mount) + ` 8.5 20 8.5 {NoGravity:1b,Passengers:[{id:"` + string(c.boss) + `",NoAI:1b}]}`
			}
			r.must(one)
			all := func() (here, there []*entity.Entity) {
				return r.kinds(r.main(), c.boss), r.kinds(r.landNamed(theEnd), c.boss)
			}
			if c.goes {
				r.until(what+" in the End", func() (arrived bool) {
					r.do(func() { _, there := all(); arrived = len(there) == 1 })
					return arrived
				})
			} else {
				alice.wait(20)
			}
			r.do(func() {
				here, there := all()
				if (len(here) == 0) != c.goes || (len(there) == 1) != c.goes {
					t.Errorf("%s: %d stay and %d arrive", what, len(here), len(there))
				}
				if on := r.kinds(r.landNamed(theEnd), c.mount); c.mount != "" && (len(on) != 1 || len(there) != 1 || there[0].Vehicle != on[0].ID) {
					t.Errorf("%s: %d arrive, but not one on the other", what, len(on))
				}
				for _, e := range append(append(here, there...), r.kinds(r.landNamed(theEnd), "minecraft:minecart")...) {
					r.entities.Vanish(e)
				}
			})
		}
	})
}

// TestRidersHearOnceOfPortals: plugins are asked once about a player on a cart, and only about its teleport.
func TestRidersHearOnceOfPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		passages, teleports := hear[event.PlayerPortal](h, nil), hear[event.PlayerTeleport](h, nil)
		end := r.landNamed(theEnd).level
		r.must("execute in minecraft:the_end run forceload add 96 -16 111 15")
		r.must("summon minecraft:minecart 4.5 10 4.5 {NoGravity:1b}")
		r.must("ride Alice mount @e[type=minecart,limit=1]")
		r.must("setblock 4 10 4 minecraft:end_portal")
		r.until("the End", func() (there bool) {
			r.do(func() { there = r.entities.Level(who.body.Entity) == end })
			return there
		})
		a.settle()
		r.do(func() {
			asked := 0
			for _, x := range *teleports {
				if x.Cause == entities.ThroughEnd && x.To.W == int32(end.Index) {
					asked++
				}
			}
			if asked != 1 || len(*passages) != 0 || who.body.Vehicle == 0 {
				t.Errorf("plugins hear of the teleports %+v and of %d portals, Alice rides on %d", *teleports, len(*passages), who.body.Vehicle)
			}
		})
	})
}

// TestCartsStayWhereTheLandDoesNotRunYet: new land behind a portal can take longer than a cart has to wait.
func TestCartsStayWhereTheLandDoesNotRunYet(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		nether := r.landNamed(theNether)
		var ticket *chunks.Ticket
		r.do(func() { ticket = r.chunks.Ticket(nether.level, geom.ChunkPos{}, 2, -1) })
		r.until("land in the Nether", func() (there bool) {
			r.do(func() {
				there = true
				for i := range int32(25) {
					there = there && nether.level.Blocks.Column(geom.ChunkPos{X: i%5 - 2, Z: i/5 - 2}) != nil
				}
			})
			return there
		})
		r.must("execute in minecraft:the_nether run fill 3 4 4 6 8 4 minecraft:obsidian")
		r.must("execute in minecraft:the_nether run fill 4 5 4 5 7 4 minecraft:nether_portal[axis=x] strict")
		r.must("summon minecraft:minecart 8.5 20 8.5")
		r.do(func() {
			r.portals.by = map[entity.ID]*passage{}
			r.arrive(r.kinds(r.main(), "minecraft:minecart")[0], entities.Place{Level: nether.level, Pos: geom.Vec3{X: 5, Y: 5, Z: 4.5}}, entities.ThroughNether, &passage{})
		})
		stays := func(when string) (age int32) {
			r.do(func() {
				for _, cart := range r.kinds(nether, "minecraft:minecart") {
					if x := r.portals.by[cart.ID]; x != nil && !x.away {
						age = cart.Age
						return
					}
				}
				t.Errorf("%s the cart is on its way back", when)
			})
			return age
		}
		a.wait(2 * forgetPortal)
		before := stays("before the land runs")
		r.do(func() { ticket.Resize(2, 1) })
		a.wait(2 * coolVehicles)
		if stays("when the land runs") <= before {
			t.Error("the cart does not get older")
		}
	})
}
