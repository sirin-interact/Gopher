package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestPluginsSetFuses asks about a minecart while a plugin writes another fuse into it.
func TestPluginsSetFuses(t *testing.T) {
	r := newRig(t)
	var asked []any
	refuse := false
	r.host.On(event.KindCreeperLit, func(e event.Event) {
		x := e.(*event.CreeperLit)
		v, err := r.api.Core().EntityMeta(x.ID, "fuse")
		if err != nil {
			t.Error(err)
		}
		asked = append(asked, v)
		if x.Cancelled = refuse; !refuse {
			if err := r.api.Core().EntitySetMeta(x.ID, "fuse", int32(200)); err != nil {
				t.Error(err)
			}
		}
	})
	r.do(func() {
		cart, err := r.api.Core().WorldSpawn(r.here(3, 1, 3), r.typeOf("tnt_minecart"), nil, "CUSTOM")
		if err != nil || cart == nobody {
			t.Fatalf("no minecart: %d, %v", cart, err)
		}
		for _, want := range []bool{true, false} {
			fuse := int32(80)
			if burns := r.api.Beings().Igniting(r.levels[0].Ents.ByID(entity.ID(cart)), &fuse); burns != want {
				t.Errorf("burns: %v, want %v", burns, want)
			}
			refuse = true
		}
		if v, err := r.api.Core().EntityMeta(cart, "fuse"); err != nil || v != int16(200) && v != int32(200) {
			t.Errorf("the fuse is %v, %v", v, err)
		}
	})
	if len(asked) != 2 {
		t.Errorf("asked %v", asked)
	}
}
