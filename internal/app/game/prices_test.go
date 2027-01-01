package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestWhatVillagersWantFirst looks at goods that cost emeralds and something else. A discount only lowers the first of both.
func TestWhatVillagersWantFirst(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		e := r.put("minecraft:villager", geom.Vec3{X: 5.5, Y: 4, Z: 5.5})
		emerald := itemOf(r.data, "minecraft:emerald")
		coded := r.data.Version.Protocol < protocol26_1
		for what, x := range map[key.Key]struct {
			job   key.Key
			first bool // the emeralds
		}{"minecraft:tipped_arrow": {"minecraft:fletcher", r.data.Version.Protocol != protocol26_1}, "minecraft:flint": {"minecraft:fletcher", coded}, "minecraft:cooked_cod": {"minecraft:fisherman", coded}} {
			found := false
			for range 300 {
				r.do(func() {
					r.entities.SetJob(e, r.data.ID("minecraft:villager_profession", x.job), 5)
					for _, o := range r.entities.Trader(e).Offers {
						if o.Result.Item == itemOf(r.data, what) && o.Second.Count > 0 {
							if found = true; (o.First.Item == emerald) != x.first || (o.Second.Item == emerald) == x.first {
								t.Errorf("%s costs %+v and %+v", what, o.First, o.Second)
							}
						}
					}
				})
				if found {
					break
				}
			}
			if !found {
				t.Errorf("nobody sells %s", what)
			}
		}
	})
}
