package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestPluginsChangeFights lets a plugin change everything it may change in the events of a fight.
func TestPluginsChangeFights(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	on := func(e event.Event, change func(event.Event)) { r.host.On(e.Kind(), change) }
	r.do(func() {
		cow, _ := r.api.entity(r.spawnCow(r.here(3, 1, 3)))
		p, beings := bodyOf(r.sessions.ByName("Steve")), r.api.Beings()

		on(&event.EntityTarget{}, func(e event.Event) {
			x := e.(*event.EntityTarget)
			if x.ID != int32(cow.ID) || x.Target != c.id || x.Reason != "CLOSEST_PLAYER" {
				t.Errorf("target %+v", x)
			}
			x.Target = nobody
		})
		to := p.Entity
		if !beings.Targeting(cow, &to, entities.AtPlayer) || to != nil {
			t.Errorf("the target is %+v", to)
		}

		on(&event.EntityShootBow{}, func(e event.Event) {
			x := e.(*event.EntityShootBow)
			x.Consume = false
			if x.ID != c.id || x.Hand != 1 || x.Force != 0.5 || !r.api.known.kinds[cow.Type].living {
				t.Errorf("shot %+v", x)
			}
		})
		shot := entities.BowShot{Bow: r.stones(1), Off: true, Force: 0.5, Uses: true}
		if !beings.Bending(p.Entity, cow, &shot) || shot.Uses {
			t.Errorf("the arrow is used up: %+v", shot)
		}

		on(&event.PotionSplash{}, func(e event.Event) {
			x := e.(*event.PotionSplash)
			x.Intensity[0], x.Intensity[1] = 7, 0.25
		})
		wet := []entities.Splash{{Entity: p.Entity, Share: 0.5}, {Entity: cow, Share: 1}}
		if !beings.Splashing(cow, wet) || wet[0].Share != 1 || wet[1].Share != 0.25 {
			t.Errorf("the shares are %+v", wet)
		}

		on(&event.PlayerItemConsume{}, func(e event.Event) {
			x := e.(*event.PlayerItemConsume)
			left := r.stones(3)
			x.Left = &left
			x.Cancelled = x.Hand == 1
		})
		meal, left := r.stones(1), (*item.Stack)(nil)
		if !beings.Consuming(p, &meal, false, &left) || left == nil || left.Count != 3 || beings.Consuming(p, &meal, true, &left) {
			t.Errorf("left of the meal: %+v", left)
		}

		on(&event.VehicleDamage{}, func(e event.Event) { e.(*event.VehicleDamage).Damage *= 2 })
		points := float32(3)
		if !beings.Cracking(cow, nil, &points) || points != 6 {
			t.Errorf("damage %v", points)
		}

		use := uint8(ResultDefault)
		on(&event.PlayerBedEnter{}, func(e event.Event) { e.(*event.PlayerBedEnter).Use = use })
		for _, x := range []struct {
			use       Result
			how, want entities.BedResult
		}{{ResultDefault, entities.Sleeps, entities.Sleeps}, {ResultDefault, entities.NotNow, entities.NotNow}, {ResultDeny, entities.Sleeps, entities.NoReason},
			{ResultAllow, entities.NotNow, entities.Sleeps}, {ResultAllow, entities.NotHere, entities.NotHere}} {
			use = uint8(x.use)
			if got := beings.Resting(p, geom.BlockPos{}, x.how, false); got != x.want {
				t.Errorf("a bed with %d where the plugin says %d gives %d", x.how, x.use, got)
			}
		}

		on(&event.PlayerPortal{}, func(e event.Event) {
			x := e.(*event.PlayerPortal)
			x.To.X, x.Search, x.Create, x.Reach = 77, 5, false, x.Reach+1
		})
		passage := Passage{To: entities.Place{Level: r.levels[0]}, Create: true, Search: 128, Reach: 16}
		way, want := passage, Passage{To: entities.Place{Level: r.levels[0], Pos: geom.Vec3{X: 77}}, Search: 5, Reach: 17}
		if !r.api.Porting(p, &way, entities.ThroughNether) || way != want {
			t.Errorf("the passage leads to %+v", way)
		}

		refuse := false
		var portals []event.EntityPortal
		on(&event.EntityPortal{}, func(e event.Event) {
			x := e.(*event.EntityPortal)
			portals = append(portals, *x)
			x.To.X, x.Search, x.Create, x.Reach, x.Cancelled = 77, 5, false, x.Reach+1, refuse
		})
		for _, cause := range []string{entities.ThroughNether, entities.ThroughEnd} {
			portals, way, refuse = nil, passage, false
			if !r.api.Sending(cow, &way, cause) || way != want {
				t.Errorf("the passage of a cow with %s leads to %+v", cause, way)
			}
			if x := portals[0]; x.ID != int32(cow.ID) || !x.Through || x.Gateway || x.End != (cause == entities.ThroughEnd) || !x.Create || x.Search != 128 || x.Reach != 16 {
				t.Errorf("a cow with %s: %+v", cause, x)
			}
			if refuse = true; r.api.Sending(cow, &way, cause) {
				t.Errorf("a cow goes with %s although a plugin forbids it", cause)
			}
			portals, refuse = nil, false
			if to := passage.To; !beings.Teleporting(cow, &to, cause) || len(portals) != 1 || portals[0].Through || portals[0].Gateway || to.Pos.X != 77 {
				t.Errorf("where a cow with %s comes out plugins hear of %+v", cause, portals)
			}
		}

		var way2 []event.VehicleMove
		on(&event.VehicleMove{}, func(e event.Event) { way2 = append(way2, *e.(*event.VehicleMove)) })
		if beings.Rolled(cow, entity.Body{Pos: geom.Vec3{X: 1}}); !beings.Rolls() || len(way2) != 1 || way2[0].From.X != 1 {
			t.Errorf("ways %+v", way2)
		}
	})
}
