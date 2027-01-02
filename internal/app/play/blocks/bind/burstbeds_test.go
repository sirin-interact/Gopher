package bind

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Plugins hear of a bed that is about to burst first as of one that somebody wants to sleep in, then as of one that it fails with.
func TestPluginsHearOfBedsThatBurst(t *testing.T) {
	note := text.Plain("Not here")
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		p := g.hands.Of(g.join(geom.Vec3{X: 1.5, Y: 1, Z: 1.5}))
		bed := blocks.Place{Level: g.level, Pos: geom.BlockPos{X: 3, Y: 1, Z: 1}}
		for _, c := range []struct {
			name   string
			enter  func(*event.PlayerBedEnter)
			fail   func(*event.BedFail)
			bursts [2]bool // one of straw, a usual one
			heard  int
		}{
			{"nobody minds", nil, nil, [2]bool{true, true}, 2},
			{"entering is cancelled", func(e *event.PlayerBedEnter) { e.Cancelled = true }, nil, [2]bool{}, 1},
			{"the bed is denied", func(e *event.PlayerBedEnter) { e.Use = resultDeny }, nil, [2]bool{}, 1},
			{"failing is cancelled", nil, func(e *event.BedFail) { e.Cancelled, e.Note = true, &note }, [2]bool{}, 2},
			{"without a bang", nil, func(e *event.BedFail) { e.Explodes, e.Note = false, &note }, [2]bool{true, false}, 2},
		} {
			for i, bang := range []bool{false, true} {
				want, heard := uint8(entities.NotHere), 0
				if bang {
					want = uint8(entities.BedExplodes)
				}
				bus := &fake.Plugins{}
				g.hall.heard = nil
				bus.On(event.KindPlayerBedEnter, func(e event.Event) {
					x := e.(*event.PlayerBedEnter)
					if heard++; heard != 1 || x.Bed != bed.Pos || x.Result != want {
						t.Errorf("%s: %+v", c.name, x)
					}
					if c.enter != nil {
						c.enter(x)
					}
				})
				bus.On(event.KindBedFail, func(e event.Event) {
					x := e.(*event.BedFail)
					if heard++; heard != 2 || x.Bed != bed.Pos || x.Result != want || x.Explodes != bang {
						t.Errorf("%s: %+v", c.name, x)
					}
					if c.fail != nil {
						c.fail(x)
					}
				})
				if got := (Events{Bus: bus, Holder: holder}).Bursting(p, bed, bang); got != c.bursts[i] || heard != c.heard {
					t.Errorf("%s: with a bang %t, bursts %t after %d events", c.name, bang, got, heard)
				}
				if told := len(g.hall.heard) == 1; told != (c.name == "without a bang") {
					t.Errorf("%s: the player is told %v", c.name, g.hall.heard)
				}
			}
		}
	})
}

// A shield stops the blast of a bed or an anchor that its owner looks at, and no other one.
func TestShieldsStopBlastsOfBlocks(t *testing.T) {
	inManor(t, map[string]func(*manor){"all": func(m *manor) {
		l := m.lands[0]
		for _, c := range []struct {
			name string
			yaw  float32
			hurt bool
		}{{"from the front", 180, false}, {"from behind", 0, true}} {
			r := m.join(c.name, l, geom.Vec3{X: 0.5, Y: 1, Z: 3.5}).gives(0, m.thing("shield", 1))
			m.ents.Look(r.Entity, geom.Rot{Yaw: c.yaw})
			r.usesAir(false)
			m.pass(10)
			if !r.Blocking() {
				m.t.Fatal("the shield is down")
			}
			m.blocks.Explode(l, blocks.Explosion{At: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, Power: 2, Spares: true, Block: m.state("respawn_anchor[charges=1]")})
			if hurt := r.Health < 20; hurt != c.hurt {
				m.t.Errorf("%s: health %v", c.name, r.Health)
			}
			r.quit()
		}
	}})
}
