package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const pearlType = "minecraft:ender_pearl"

// hangs has a player throw a pearl that stays where it is.
func (r *rig) hangs(who *person, at geom.Vec3) (e *entity.Entity) {
	r.Helper()
	r.do(func() {
		if e = r.entities.ShootFrom(who.body.Entity, entities.Shot{Kind: r.entities.Types.ID(pearlType), Force: 1}, 0); e == nil {
			r.Fatal("nothing flies")
		}
		r.entities.SetVelocity(e, geom.Vec3{})
		e.Set(r.entities.Types.Slot("Entity", "DATA_NO_GRAVITY"), true)
		r.entities.Move(e, entities.Place{Level: r.main().level, Pos: at})
	})
	return e
}

func (r *rig) pearlsAnywhere() (list []*entity.Entity) {
	r.Helper()
	r.do(func() { list = r.everywhere(pearlType) })
	return list
}

func TestPearlsBelongToTheirPlayer(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		alice := r.join("Alice")
		who := alice.person()
		pearl := r.hangs(who, geom.Vec3{X: 8, Y: 20, Z: 8})
		far := geom.ChunkPos{X: 12}
		for _, x := range []float64{40, 72, 104, 136, 168, 200} { // far beyond what she sees
			r.until("the land", func() (there bool) {
				at := geom.Vec3{X: x, Y: 20, Z: 8}
				r.do(func() {
					if there = r.main().level.Blocks.Column(entity.ChunkAt(at)) != nil; there {
						r.entities.Move(pearl, entities.Place{Level: r.main().level, Pos: at})
					}
				})
				return there
			})
		}
		alice.settle()
		stays := func(what string) {
			t.Helper()
			r.until(what, func() (runs bool) {
				r.do(func() { runs = r.chunks.Active(r.main().level, far) })
				return runs
			})
			if list := r.pearlsAnywhere(); len(list) != 1 || r.where(list[0]) != (geom.Vec3{X: 200, Y: 20, Z: 8}) {
				t.Fatalf("%s: there are %d pearls", what, len(list))
			}
		}
		stays("the pearl far away")
		r.until("the land around it to be as far as it runs", func() (right bool) {
			r.do(func() {
				l, x := r.main().level, far.X
				right = true
				for d := range int32(4) {
					at := geom.ChunkPos{X: x + d}
					loaded := l.Blocks.Column(at) != nil
					right = right && r.chunks.Active(l, at) == (d == 0) && r.chunks.Works(l, at) == (d <= 1) && loaded == (d <= 2)
				}
			})
			return right
		})
		r.do(func() {
			if saved := r.entities.SaveChunk(r.main().level, far); len(saved) != 0 {
				t.Error("its chunk has it as well")
			}
			who.session.Kick(text.Plain("bye"))
		})
		r.until("the end of the pearl", func() bool { return len(r.pearlsAnywhere()) == 0 })
		r.until("the end of the land", func() (gone bool) {
			r.do(func() { gone = r.main().level.Blocks.Column(far) == nil })
			return gone
		})
		alice = r.join("Alice")
		r.until("the pearl", func() bool { return len(r.pearlsAnywhere()) == 1 })
		stays("the pearl that came back")
		r.do(func() {
			x := r.everywhere(pearlType)[0].Logic.(*entities.Projectile)
			if x.Owner != idOf("Alice") {
				t.Errorf("it belongs to %x", x.Owner)
			}
		})

		r.must("gamerule ender_pearls_vanish_on_death false")
		r.must("kill Alice")
		alice.settle()
		stays("the pearl of somebody dead")
		r.must("gamerule ender_pearls_vanish_on_death true")
		r.until("the pearl to vanish", func() bool { return len(r.pearlsAnywhere()) == 0 })
	})
}

// TestPearlsFlyOn throws pearls through every kind of portal. Whoever threw them comes after them, but not before they land.
func TestPearlsFlyOn(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		gates := hear[event.EntityPortal](h, nil)
		alice := r.join("Alice")
		who := alice.person()
		r.must("gamerule fall_damage false")
		throw := func(from geom.Vec3, way geom.Vec3) {
			t.Helper()
			r.do(func() {
				if r.entities.Shoot(who.session.Level(), entities.Shot{Kind: r.entities.Types.ID(pearlType), By: who.body.Entity, At: from, Way: way, Force: 1.5}) == nil {
					t.Fatal("nothing flies")
				}
			})
		}
		in := func() (name key.Key) {
			r.do(func() { name = who.session.Level().Dim.Key })
			return name
		}
		r.gate(4, 5, 20)
		throw(geom.Vec3{X: 5, Y: 6.5, Z: 16.5}, geom.Vec3{Z: 1})
		r.until("the nether", func() bool { return in() == theNether })
		if len(r.pearlsAnywhere()) != 0 {
			t.Error("the pearl flies on")
		}
		alice.confirm()
		r.must("execute in minecraft:overworld run tp Alice 8 4 8")
		alice.confirm()

		r.must("setblock 4 4 26 minecraft:end_portal")
		throw(geom.Vec3{X: 4.5, Y: 8, Z: 26.5}, geom.Vec3{Y: -1})
		r.until("the End", func() bool { return in() == theEnd })
		alice.confirm()
		at := block.At(alice.at())
		if at.X < 97 || at.X > 103 || at.Z < -3 || at.Z > 3 {
			t.Errorf("the pearl took Alice to %v", at)
		}
		gate := geom.BlockPos{X: at.X + 6, Y: at.Y + 2, Z: at.Z}
		r.do(func() {
			end := who.session.Level()
			r.blocks.Set(end, gate, stateOf(r.data, "minecraft:end_gateway"), true)
			r.blocks.SetEntityData(end, gate, nbt.NewCompound().Put("exit_portal", []int32{600, 30, -40}))
			*gates = (*gates)[:0]
		})
		throw(geom.Vec3{X: float64(at.X) + 0.5, Y: float64(gate.Y) + 0.8, Z: float64(at.Z) + 0.5}, geom.Vec3{X: 1})
		r.until("the exit of the gateway", func() bool { return alice.at().X > 590 })
		if len(*gates) != 1 || !(*gates)[0].Gateway || (*gates)[0].Through || (*gates)[0].To.X < 590 {
			t.Errorf("the plugins heard of %+v", *gates)
		}
	})
}

func TestPearlsStopAtTheBorder(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		alice := r.join("Alice")
		who := alice.person()
		r.must("worldborder center 8 8")
		r.must("worldborder set 16")
		pearl := r.hangs(who, geom.Vec3{X: 8, Y: 20, Z: 10})
		r.do(func() { r.entities.SetVelocity(pearl, geom.Vec3{Z: 2.5}) })
		r.until("the end of the pearl", func() bool { return len(r.pearlsAnywhere()) == 0 })
		alice.confirm()
		if at := alice.at(); at.Z < 10 || at.Z > 16 {
			t.Errorf("the pearl took her to %v", at)
		}
	})
}

func TestPearlsBringBackFromOtherWorlds(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		alice := r.join("Alice")
		who := alice.person()
		pearl := r.hangs(who, geom.Vec3{X: 10, Y: 20, Z: 10})
		r.must("execute in minecraft:the_nether run tp Alice 5 100 5")
		alice.confirm()
		if who.session.Level() == r.main().level {
			t.Fatal("she did not go")
		}
		r.do(func() { r.entities.SetVelocity(pearl, geom.Vec3{Y: -2}) })
		r.until("the end of the pearl", func() bool { return len(r.pearlsAnywhere()) == 0 })
		alice.confirm()
		if at := alice.at(); who.session.Level() != r.main().level || at.X != 10 || at.Z != 10 {
			t.Errorf("the pearl left her at %v in %s", at, who.session.Level().Dim.Key)
		}
	})
}
