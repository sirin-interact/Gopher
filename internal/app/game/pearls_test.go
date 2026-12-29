package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
			if list := r.pearlsAnywhere(); len(list) != 1 || list[0].Body.Pos != (geom.Vec3{X: 200, Y: 20, Z: 8}) {
				t.Fatalf("%s: there are %d pearls", what, len(list))
			}
		}
		stays("the pearl far away")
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
