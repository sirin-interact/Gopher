package publish

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// railway is a minecart that has gone some pieces of its way.
type railway struct{ way []out.CartStep }

func (r *railway) TakePath() ([]out.CartStep, bool) {
	way := r.way
	r.way = nil
	return way, true
}

func TestCartsFollowTheirPath(t *testing.T) {
	for _, on := range []bool{true, false} {
		r := newRig(t, 1, func(o *Options) {
			o.Data.Entities[cowType].Interval = 3
			if on {
				o.Data.Features = []key.Key{cartFeature}
			}
		})
		l := r.addLevel(1)
		r.loadAround(l, 3)
		c := r.join(l, 0, 0, 2)
		cart, rails := r.spawn(l, cowType, 3, 3), &railway{}
		cart.Logic = rails
		goes := func(steps ...float64) {
			for _, d := range steps {
				cart.Body.Pos.X += d
				rails.way = append(rails.way, out.CartStep{Pos: cart.Body.Pos, Vel: cart.Body.Vel, Rot: cart.Body.Rot, Weight: float32(d)})
			}
		}
		cart.Body.Vel.X = 0.3
		goes(0.5)
		r.settled()
		for (r.tick.Number+uint64(cart.ID))%3 != 0 {
			r.step()
		}
		// tell publishes some ticks and returns what the client hears of them.
		tell := func(ticks int, each func(tick int)) (list []out.Message) {
			for i := range ticks {
				if each != nil {
					each(i)
				}
				r.publish()
				for _, b := range c.link.Take() {
					list = append(list, r.tape.Read(b)...)
				}
			}
			return list
		}
		if list := tell(3, nil); len(list) != 0 {
			t.Fatalf("%v: a cart that has just come into sight repeats its way: %+v", on, list[0])
		}
		list := tell(3, func(int) { goes(0.1, 0.2) })
		if !on {
			if len(list) != 1 {
				t.Fatalf("without the experiment there are %d messages", len(list))
			}
			if _, ok := list[0].(*out.EntityMove); !ok {
				t.Errorf("without the experiment clients get %T", list[0])
			}
			continue
		}
		path := func(what string, list []out.Message, weights ...float32) []out.CartStep {
			t.Helper()
			if len(list) != 1 {
				t.Fatalf("%s: %d messages", what, len(list))
			}
			m, ok := list[0].(*out.CartPath)
			if !ok || m.ID != int32(cart.ID) || len(m.Steps) != len(weights) {
				t.Fatalf("%s: %+v", what, list[0])
			}
			for i, w := range weights {
				if m.Steps[i].Weight != w {
					t.Errorf("%s: piece %d weighs %v, not %v", what, i, m.Steps[i].Weight, w)
				}
			}
			return m.Steps
		}
		steps := path("way", list, 0.1, 0.2, 0.1, 0.2, 0.1, 0.2)
		if end := steps[5].Pos; end != cart.Body.Pos {
			t.Errorf("the way ends at %v, not at %v", end, cart.Body.Pos)
		}
		steps = path("almost still", tell(3, func(int) { cart.Body.Vel.X /= 1e6 }), 1, 1, 1)
		if v := steps[2].Vel.X; v != cart.Body.Vel.X {
			t.Errorf("the last speed is %v, not %v", v, cart.Body.Vel.X)
		}
		cart.Body.Vel = geom.Vec3{}
		path("stop", tell(3, nil), 1)
		if list := tell(refreshTicks-3, nil); len(list) != 0 {
			t.Errorf("a cart that stands says %+v", list[0])
		}
		path("still there", tell(3, nil), 1)
		cart.Body.Pos.Z += 5
		if steps := path("teleport", tell(3, nil), 1); steps[0].Pos != cart.Body.Pos {
			t.Errorf("the cart came to %v, not to %v", steps[0].Pos, cart.Body.Pos)
		}
		other := r.spawn(l, cowType, 3, 3)
		r.settled()
		cart.Vehicle = other.ID
		for _, m := range tell(6, func(int) { goes(0.1) }) {
			if _, ok := m.(*out.CartPath); ok {
				t.Error("a cart that rides has a way of its own")
			}
		}
	}
}
