package entities

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// settling notes who gets off and where somebody is put, and decides about it.
type settling struct {
	Quiet
	told   []string
	from   []Place
	places []Place
	do     func(to *Place) bool                 // nil for yes
	leaves func(rider, off *entity.Entity) bool // nil for yes
	rises  bool
}

func (x *settling) Teleporting(e *entity.Entity, to *Place, cause string) bool {
	x.told, x.places, x.from = append(x.told, cause), append(x.places, *to), append(x.from, Place{Pos: e.Body.Pos, Rot: e.Body.Rot})
	return x.do == nil || x.do(to)
}

func (x *settling) Leaving(rider, off *entity.Entity) bool {
	what := "leaves"
	if rider.Vehicle != 0 || slices.Contains(off.Riders, rider.ID) {
		what = "sits"
	}
	x.told = append(x.told, what)
	return x.leaves == nil || x.leaves(rider, off)
}

func (x *settling) Boarding(_, _ *entity.Entity) bool {
	x.told = append(x.told, "boards")
	return true
}

func (x *settling) forget() { *x = settling{} }

var (
	oneBed     = Bed{Head: geom.BlockPos{X: 3, Y: 64, Z: 3}, Foot: geom.BlockPos{X: 3, Y: 64, Z: 4}}
	elsewhere  = geom.Vec3{X: 20.5, Y: 64, Z: 20.5}
	otherwise  = geom.Rot{Yaw: 45}
	intoTheBed = func(b *lab, p *Player) {
		b.t.Helper()
		equal(b.t, "goes to bed", b.PutToBed(p, oneBed), Sleeps)
	}
)

func alike(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

// Whoever gets off or up is asked about once, then stays at the place if nobody objects, or goes where a listener wants it, but never into
// another level. What listeners do themselves does not count. All of it was seen on Paper.
func TestListenersDecideWhereFeetTouchTheGround(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	below := b.addLevel("minecraft:the_nether", 1)
	for cause, lets := range map[string]func(p *Player){
		OffVehicle: func(p *Player) {
			b.Interact(p, b.launch("minecart", 3.5, 64, 3.5), Touch{})
			b.pass(1)
			x.told = nil
			b.Dismount(p.Entity)
			equal(t, "asks", x.told[0], "leaves")
			x.told = x.told[1:]
		},
		OutOfBed: func(p *Player) {
			intoTheBed(b, p)
			b.WakeUp(p)
		},
	} {
		for _, c := range []struct {
			what string
			do   func(p *Player, to *Place) bool
			at   func(asked, from Place) (geom.Vec3, geom.Rot)
			free bool
		}{
			{"nobody minds", nil, func(asked, _ Place) (geom.Vec3, geom.Rot) { return asked.Pos, asked.Rot }, cause == OffVehicle},
			{"refused", func(*Player, *Place) bool { return false }, func(_, from Place) (geom.Vec3, geom.Rot) { return from.Pos, from.Rot }, false},
			{"another place", func(_ *Player, to *Place) bool { to.Pos, to.Rot = elsewhere, otherwise; return true }, func(Place, Place) (geom.Vec3, geom.Rot) { return elsewhere, otherwise }, false},
			{"another world", func(_ *Player, to *Place) bool {
				*to = Place{Level: below, Pos: elsewhere, Rot: otherwise}
				return true
			}, func(Place, Place) (geom.Vec3, geom.Rot) { return elsewhere, otherwise }, false},
			{"another way", func(_ *Player, to *Place) bool { to.Rot = otherwise; return true }, func(asked, _ Place) (geom.Vec3, geom.Rot) { return asked.Pos, otherwise }, false},
			{"moved meanwhile", func(p *Player, _ *Place) bool { b.Move(p.Entity, Place{Level: b.level, Pos: elsewhere}); return true }, func(asked, _ Place) (geom.Vec3, geom.Rot) { return asked.Pos, asked.Rot }, cause == OffVehicle},
			{"moved and refused", func(p *Player, _ *Place) bool { b.Move(p.Entity, Place{Level: b.level, Pos: elsewhere}); return false }, func(_, from Place) (geom.Vec3, geom.Rot) { return from.Pos, from.Rot }, false},
		} {
			p, _ := b.join("Anna", 2.5, 64, 2.5)
			x.forget()
			if c.do != nil {
				x.do = func(to *Place) bool { return c.do(p, to) }
			}
			if lets(p); !slices.Equal(x.told, []string{cause}) {
				t.Fatalf("%s, %s: asked about %v", cause, c.what, x.told)
			}
			at, rot := c.at(x.places[0], x.from[0])
			if b.Level(p.Entity) != b.level || p.Body.Pos != at || p.Body.Rot != rot || p.LooksFreely() != c.free || !p.Placed() {
				t.Errorf("%s, %s: at %v %v, want %v %v", cause, c.what, p.Body.Pos, p.Body.Rot, at, rot)
			}
			if cause == OutOfBed && x.from[0].Pos != x.places[0].Pos {
				t.Errorf("%s: gets up at %v and is asked about %v", c.what, x.from[0].Pos, x.places[0].Pos)
			}
			if _, asleep := p.Asleep(); asleep || p.Vehicle != 0 {
				t.Errorf("%s, %s: the player is not free", cause, c.what)
			}
			x.forget()
			b.Leave(p)
			for _, e := range b.all() {
				b.Dismiss(e)
			}
		}
	}
}

// Without its bed a sleeper stays where it lies, and nobody is asked about a place.
func TestNobodyGetsUpBesideABedThatIsGone(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	intoTheBed(b, p)
	lies := p.Body.Pos
	b.LosesBed(p)
	_, asleep := p.Asleep()
	alike(t, "sleeps, was asked, is where it lay, its client is told", []any{asleep, len(x.told), p.Body.Pos == lies, p.Placed()}, []any{false, 0, true, true})
}

func TestListenersHearWhenVehiclesVanish(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		x := &settling{}
		b.env.Listener = x
		b.blocks.Fill(-9, 63, -9, 9, 63, 9, "grass_block")
		ends := map[string]func(*entity.Entity){
			"removed": func(e *entity.Entity) { b.Vanish(e) },
			"killed":  func(e *entity.Entity) { b.Kill(e); b.pass(25) },
		}
		for how, ends := range ends {
			for name, low := range map[string]bool{"oak_boat": true, "minecart": true, "horse": false} {
				for _, stays := range []bool{false, true} {
					what := fmt.Sprintf("%s %s, refused %v", name, how, stays)
					p, _ := b.join("Anna", 2.5, 64, 2.5)
					var mount *entity.Entity
					if low {
						mount = b.launch(name, 3.5, 64, 3.5)
					} else {
						e, m := b.put(name, 3.5, 64, 3.5)
						mount, m.Still = e, true
					}
					b.Ride(p.Entity, mount)
					b.pass(1)
					seat, floor := p.Body.Pos, mount.Body.Pos.Y
					p.Placed()
					x.forget()
					x.leaves = func(_, off *entity.Entity) bool {
						equal(t, what+": gets off", off, mount)
						seat = p.Body.Pos
						return !stays
					}
					want := []string{"leaves"}
					if low && !stays {
						want = append(want, OffVehicle)
					}
					if ends(mount); !slices.Equal(x.told, want) {
						t.Errorf("%s: the listener hears %v, want %v", what, x.told, want)
					}
					if p.Vehicle != 0 || alive(mount) || !p.Placed() {
						t.Errorf("%s: still rides on %d", what, p.Vehicle)
					}
					if at := (geom.Vec3{X: seat.X, Y: floor, Z: seat.Z}); low && !stays && p.Body.Pos != at {
						t.Errorf("%s: stands at %v, want %v", what, p.Body.Pos, at)
					} else if (!low || stays) && p.Body.Pos != seat {
						t.Errorf("%s: is at %v, want %v", what, p.Body.Pos, seat)
					}
					x.forget()
					b.Leave(p)
				}
			}
		}
	})
}

// Plugins with chairs take the chair away or send the player elsewhere as soon as it stands up.
func TestListenersActWhileSomebodyGetsOff(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	cart := b.launch("minecart", 3.5, 64, 3.5)
	b.Ride(p.Entity, cart)
	b.pass(1)
	seat := p.Body.Pos
	x.forget()
	x.leaves = func(_, off *entity.Entity) bool { b.Vanish(off); return true }
	equal(t, "gets off", b.Dismount(p.Entity), true)
	alike(t, "without the cart", []any{x.told, p.Body.Pos, p.Vehicle, alive(cart)}, []any{[]string{"leaves"}, seat, entity.ID(0), false})

	cart = b.launch("minecart", 3.5, 64, 3.5)
	b.Ride(p.Entity, cart)
	b.pass(1)
	x.forget()
	x.leaves = func(*entity.Entity, *entity.Entity) bool {
		b.Move(p.Entity, Place{Level: b.level, Pos: elsewhere})
		return true
	}
	equal(t, "gets off and goes", b.Dismount(p.Entity), true)
	alike(t, "asked", []any{x.told, x.from[0].Pos}, []any{[]string{"leaves", OffVehicle}, elsewhere})
	equal(t, "beside the cart all the same", p.Body.Pos, x.places[0].Pos)

	boat := b.launch("oak_boat", 9.5, 64, 9.5)
	cow := b.cow(9.5, 64, 9.5)
	b.Ride(cow, boat)
	b.Ride(p.Entity, boat)
	riders := slices.Clone(boat.Riders)
	x.forget()
	x.leaves = func(*entity.Entity, *entity.Entity) bool { return false }
	equal(t, "may not get off", b.Dismount(p.Entity), false)
	alike(t, "sits where it sat", []any{boat.Riders, p.Vehicle, x.told}, []any{riders, boat.ID, []string{"leaves"}})
}

// TestSeatsInTheOtherWorld puts a player onto something in another world while it gets off because it goes there.
func TestSeatsInTheOtherWorld(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	below := b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	pig, _ := b.put("pig", 2.5, 64, 2.5)
	cow := b.Spawn(below, b.Types.ID("minecraft:cow"), geom.Vec3{X: 2.5, Y: 64, Z: 2.5}, Summoned)
	b.Seat(p.Entity, pig)
	x.leaves = func(rider, _ *entity.Entity) bool {
		x.leaves = nil
		b.Move(rider, Place{Level: below, Pos: cow.Body.Pos})
		equal(t, "sits on the cow", b.Seat(rider, cow), true)
		return true
	}
	b.Move(p.Entity, Place{Level: below, Pos: geom.Vec3{X: 8.5, Y: 64, Z: 8.5}})
	equal(t, "is in the other world", b.Level(p.Entity) == below, true)
	equal(t, "sits as the cow says", p.Vehicle == cow.ID, slices.Contains(cow.Riders, p.ID))
	equal(t, "the pig carries", len(pig.Riders), 0)
}

func TestHeldKeysAskAgain(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	b.Ride(p.Entity, boat)
	x.forget()
	x.leaves = func(*entity.Entity, *entity.Entity) bool { return false }
	b.Steer(p, WantsOff)
	b.pass(3)
	alike(t, "asked in three ticks", x.told, []string{"leaves", "leaves", "leaves"})
	b.Steer(p, 0)
	b.pass(3)
	equal(t, "asked without the key", len(x.told), 3)
	x.leaves = nil
	b.Dismount(p.Entity)
	b.Steer(p, WantsOff)
	b.Ride(p.Entity, boat)
	b.pass(1)
	equal(t, "gets off at once", p.Vehicle, entity.ID(0))
}

// Riders come along, each with a question of its own, and into another level they get off before and on again after it.
func TestRidersComeAlong(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	below := b.addLevel("minecraft:the_nether", 1)
	boat, cow := b.launch("oak_boat", 0.5, 64, 0.5), b.cow(0.5, 64, 0.5)
	b.Ride(cow, boat)
	b.pass(1)
	at := cow.Body.Pos
	x.forget()
	to := Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 0.5}}
	x.do = func(to *Place) bool { return len(x.told) < 2 } // it stays on its seat
	equal(t, "goes", b.Teleport(boat, to, "PLUGIN"), boat)
	alike(t, "asked", []any{x.told, x.places[1].Pos}, []any{[]string{"PLUGIN", "PLUGIN"}, at.Plus(geom.Vec3{X: 5})})
	alike(t, "rides along", []any{cow.Vehicle, cow.Body.Pos.X}, []any{boat.ID, at.X + 5})

	x.forget()
	far := Place{Level: below, Pos: geom.Vec3{X: 2.5, Y: 70, Z: 2.5}, Rot: geom.Rot{Yaw: 90}}
	there := b.Teleport(boat, far, "PLUGIN")
	if there == nil || b.Level(there) != below || len(there.Riders) != 1 {
		t.Fatalf("the boat is now %+v", there)
	}
	rider := below.Ents.ByID(there.Riders[0])
	alike(t, "the rider", []any{rider.UUID, rider.Vehicle, alive(cow), alive(boat)}, []any{cow.UUID, there.ID, false, false})
	alike(t, "asked", x.told, []string{"PLUGIN", "leaves", "PLUGIN", "boards"})
	alike(t, "stands beside it for a moment", x.places[1], b.Along(cow, boat, there))

	x.forget()
	x.do = func(to *Place) bool { return to.Level != b.level || len(x.told) < 3 }
	home := b.Teleport(there, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}, "PLUGIN")
	alike(t, "goes home alone", []any{len(home.Riders), b.Level(rider), rider.Vehicle}, []any{0, below, entity.ID(0)})
}

func TestPearlsAskOnlyAboutTheirOwnPlace(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	b.env.Travel = func(p *Player, to Place, cause string) bool {
		x.told = append(x.told, cause)
		return b.Departs(p.Entity) && b.Move(p.Entity, to) != nil
	}
	b.Ride(p.Entity, b.launch("oak_boat", 0.5, 64, 0.5))
	b.pass(1)
	x.forget()
	pearl := b.throw("ender_pearl", 0.5, geom.Vec3{})
	l := pearl.Logic.(*Projectile)
	l.Owner, l.shooter, l.start = p.UUID, p.ID, elsewhere
	carries(b.Entities, pearl, l, nil)
	alike(t, "asked", x.told, []string{"ENDER_PEARL", "leaves"})
	alike(t, "is there", []any{p.Vehicle, p.Body.Pos}, []any{entity.ID(0), elsewhere})
}

// Its file says that a player who leaves the game sits on its vehicle, although listeners hear how it gets off.
func TestPlayersGetOffWhenTheyLeaveTheGame(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	b.Ride(p.Entity, boat)
	b.pass(1)
	seat := p.Body.Pos
	x.forget()
	file := nbt.NewCompound()
	b.TakeVehicle(p, file)
	alike(t, "asked", x.told, []string{"leaves", OffVehicle})
	alike(t, "its file", []any{file.Has(rootVehicle), p.Body.Pos, alive(boat)}, []any{true, seat, false})
}

// How high somebody sits has nothing to do with whether it holds the key for sneaking, lives or sleeps.
func TestPlayersSitAlikeInEveryPose(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-9, 63, -9, 9, 63, 9, "grass_block")
		p, _ := b.join("Anna", 2.5, 64, 2.5)
		b.Ride(p.Entity, b.launch("oak_boat", 0.5, 64, 0.5))
		b.pass(1)
		seat := p.Body.Pos
		near(t, "height", seat.Y, 64-0.4125)
		b.SetSneaking(p, true)
		b.pass(2)
		alike(t, "sneaks", p.Body.Pos, seat)
		b.Hurt(p.Entity, b.Damage("minecraft:generic_kill"), 1000)
		b.pass(2)
		alike(t, "is dead", []any{p.Dead(), p.Body.Pos}, []any{true, seat})

		q, _ := b.join("Bob", 2.5, 64, 2.5)
		intoTheBed(b, q)
		b.Ride(q.Entity, b.launch("oak_boat", 0.5, 64, 0.5))
		for range 3 {
			alike(t, "sleeps", []any{b.Sleeps(q.Entity), q.Body.Pose, q.Body.Pos}, []any{true, b.known.standing, seat})
			b.pass(1)
		}
	})
}

// Somebody can be put on a vehicle while it sleeps, with its head in the ground.
func TestSleepersAreNotStifled(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	intoTheBed(b, p)
	at := blockAt(p.Body.Pos)
	b.blocks.Fill(at.X, at.Y, at.Z, at.X, at.Y+1, at.Z, "stone")
	b.pass(20)
	_, asleep := p.Asleep()
	alike(t, "sleeps, and its health", []any{asleep, p.Health}, []any{true, float32(20)})
}

// A chunk may go while plugins hear that an item gets off something because a player has taken it.
func TestNoFileGetsWhatIsTaken(t *testing.T) {
	x := &settling{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	e := b.DropItem(b.level, geom.Vec3{X: 2.5, Y: 64, Z: 2.5}, geom.Vec3{}, b.stack("stone", 1), 1000)
	b.Ride(e, b.launch("minecart", 2.5, 64, 2.5))
	x.forget()
	var files int
	x.leaves = func(rider, _ *entity.Entity) bool {
		for _, c := range b.UnloadChunk(b.level, entity.ChunkAt(rider.Body.Pos)) {
			if id, _ := c.String("id"); id == "minecraft:item" {
				files++
			}
		}
		return true
	}
	it := e.Logic.(*Item)
	it.Delay = 0
	b.pick(p, e, it)
	alike(t, "asked, in files, is there", []any{x.told, files, alive(e)}, []any{[]string{"leaves"}, 0, false})
}
