package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestSeldomAskedOfAll asks a player, a cow and an armor stand what they all have.
func TestSeldomAskedOfAll(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var cow, stand int32
	look := func(id int32, field string) string {
		t.Helper()
		v, err := r.api.Core().EntityMeta(id, field)
		if err != nil {
			t.Errorf("%s: %v", field, err)
		}
		return nbt.Format(v)
	}
	r.do(func() {
		core := r.api.Core()
		cow = r.spawnCow(r.here(3, 1, 3))
		id, err := core.WorldSpawn(r.here(5, 1, 3), r.typeOf("armor_stand"), nil, "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		stand = id
		for _, id := range []int32{c.id, cow, stand} {
			for field, v := range map[string]any{"alone": int32(40), "hurtDirection": float32(30)} {
				if err := core.EntitySetMeta(id, field, v); err != nil {
					t.Errorf("%s: %v", field, err)
				}
			}
			if got := [2]string{look(id, "alone"), look(id, "hurtDirection")}; got != [2]string{"40", "30.0f"} {
				t.Errorf("%d has %v", id, got)
			}
		}
		if got := look(cow, "heading"); got != "{ahead:0.0f,left:0.0f,up:0.0f}" {
			t.Errorf("a cow at rest goes %s", got)
		}
		for id, want := range map[int32]string{c.id: "{}", stand: "{}"} {
			if v, err := core.EntityOrder(id, "worth", nbt.NewCompound()); err != nil || nbt.Format(v) != want {
				t.Errorf("%d is worth %v, %v", id, v, err)
			}
		}
		if v, err := core.EntityOrder(cow, "worth", nbt.NewCompound()); err != nil || v.(int32) < 1 || v.(int32) > 3 {
			t.Errorf("a cow is worth %v, %v", v, err)
		}
	})
	r.ticks(5)
	r.do(func() {
		for _, id := range []int32{c.id, stand} {
			if v, _ := r.api.Core().EntityMeta(id, "alone"); v.(int32) < 45 {
				t.Errorf("5 ticks later: %v", v)
			}
		}
	})
}
