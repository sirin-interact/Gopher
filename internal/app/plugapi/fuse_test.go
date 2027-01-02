package plugapi

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
)

// TestPluginsSetFuses asks about a minecart that a plugin lights, before it burns.
func TestPluginsSetFuses(t *testing.T) {
	r := newRig(t)
	var asked []int32
	refuse := false
	r.host.On(event.KindFuseLit, func(e event.Event) {
		x := e.(*event.FuseLit)
		if v, err := r.api.Core().EntityMeta(x.ID, "fuse"); err != nil || v != int32(-1) && v != int16(-1) {
			t.Errorf("a fuse of %v, %v before it burns", v, err)
		}
		asked = append(asked, x.Fuse)
		x.Fuse, x.Cancelled = 200, refuse
	})
	r.do(func() {
		r.ether.SetRule(nil, "minecraft:tnt_explodes", 1)
		for _, refuse = range []bool{false, true} {
			cart, err := r.api.Core().WorldSpawn(r.here(3, 1, 3), r.typeOf("tnt_minecart"), nil, "CUSTOM")
			if err != nil || cart == nobody {
				t.Fatalf("no minecart: %d, %v", cart, err)
			}
			if did, err := r.api.Core().EntityOrder(cart, "light", int32(80)); err != nil || did != int8(1) {
				t.Errorf("light: %v, %v", did, err)
			}
			want := int32(200)
			if refuse {
				want = -1
			}
			if v, err := r.api.Core().EntityMeta(cart, "fuse"); err != nil || v != want && v != int16(want) {
				t.Errorf("the fuse is %v, %v, want %d", v, err, want)
			}
		}
	})
	if !slices.Equal(asked, []int32{80, 80}) {
		t.Errorf("asked %v", asked)
	}
}
