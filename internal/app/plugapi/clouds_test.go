package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
)

func TestPluginsKeepEmptyClouds(t *testing.T) {
	r := newRig(t)
	cow := r.spawnCow(r.here(0.5, 65, 0.5))
	keeps := false
	r.host.On(event.KindCloud, func(e event.Event) {
		x := e.(*event.Cloud)
		x.Bare = keeps
		x.Cancelled = !keeps
	})
	r.do(func() {
		e, _ := r.api.entity(cow)
		for _, keeps = range []bool{false, true} {
			bare := false
			if ok := r.api.Beings().Lingering(e, e, nil, &bare); ok != keeps || bare != keeps {
				t.Errorf("keeps %v: %v, %v", keeps, ok, bare)
			}
		}
	})
}
