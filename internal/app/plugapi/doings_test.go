package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestHomesOfPlayers(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	var change func(*event.PlayerHome)
	r.host.On(event.KindPlayerHome, func(e event.Event) { change(e.(*event.PlayerHome)) })
	r.do(func() {
		p, beings := bodyOf(r.sessions.ByName("Steve")), r.api.Beings()
		dim := r.levels[0].Dim.Key
		bed := entities.Home{Spot: entities.Spot{Dim: dim, Pos: geom.BlockPos{X: 4, Y: 5, Z: 6}}, Rot: geom.Rot{Yaw: 90}}
		ask := func(f func(*event.PlayerHome)) (entities.Homing, bool) {
			change = f
			home, note := bed, text.Plain("set")
			x := entities.Homing{To: &home, Why: entities.HomeByBed, Tells: true, Note: &note}
			ok := beings.Homing(p, &x)
			return x, ok
		}
		x, ok := ask(func(e *event.PlayerHome) {
			if e.At == nil || *e.At != (Loc{W: 0, X: 4, Y: 5, Z: 6, Yaw: 90}) || e.Cause != "BED" || e.Forced || !e.Tells || *e.Note != text.Plain("set") {
				t.Errorf("event %+v", e)
			}
		})
		if !ok || *x.To != bed {
			t.Errorf("unchanged: %+v", x.To)
		}
		if _, ok = ask(func(e *event.PlayerHome) { e.Cancelled = true }); ok {
			t.Error("a forbidden home counts")
		}
		if x, ok = ask(func(e *event.PlayerHome) { e.At, e.Tells = nil, false }); !ok || x.To != nil || x.Tells {
			t.Errorf("no home: %+v", x)
		}
		if x, ok = ask(func(e *event.PlayerHome) { e.Forced = true }); !ok || !x.To.Forced || x.To.Spot != bed.Spot {
			t.Errorf("forced: %+v", x.To)
		}
		if x, ok = ask(func(e *event.PlayerHome) { e.At = &Loc{X: -0.5, Y: 7, Z: 1.5} }); !ok || x.To.Pos != (geom.BlockPos{X: -1, Y: 7, Z: 1}) || x.To.Dim != dim {
			t.Errorf("another place: %+v", x.To)
		}
		if _, ok = ask(func(e *event.PlayerHome) { e.At = &Loc{W: 99} }); ok {
			t.Error("a home in a world that is not there")
		}
	})
}

func TestWhatNobodyCanHit(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	var asked []bool
	r.host.On(event.KindPreAttack, func(e event.Event) {
		x := e.(*event.PreAttack)
		asked, x.Cancelled = append(asked, x.Can), false
	})
	r.do(func() {
		p, beings := bodyOf(r.sessions.ByName("Steve")), r.api.Beings()
		if beings.Attacking(p, p.Entity, false) || !beings.Attacking(p, p.Entity, true) {
			t.Error("a plugin makes something hittable")
		}
	})
	if len(asked) != 2 || asked[0] || !asked[1] {
		t.Errorf("asked %v", asked)
	}
}
