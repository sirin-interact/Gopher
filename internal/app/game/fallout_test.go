package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestPluginsBreakForThemselves: a plugin lets nothing fall out of one barrel and breaks another one in the middle of that, which leaves everything
// that it should, and once, whoever else wants that it drops something.
func TestPluginsBreakForThemselves(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, data := r.join("Alice"), r.disk.data
		me, l, body := a.at(), r.main().level, a.person().body
		at := geom.BlockPos{X: int32(me.X) + 2, Y: int32(me.Y) + 1, Z: int32(me.Z)}
		other := geom.BlockPos{X: at.X, Y: at.Y + 3, Z: at.Z}
		acted := false
		h.On(event.KindBlockBreak, func(e event.Event) { e.(*event.BlockBreak).Drops = false })
		h.On(event.KindBlockDestroyed, func(e event.Event) { e.(*event.BlockDestroyed).Drops = true })
		h.On(event.KindBlockPhysics, func(event.Event) {
			if now, _ := l.Blocks.Get(at); now == 0 && !acted {
				acted = true
				if ok, err := h.core.BlockBreakNaturally(0, other, item.Stack{}, true); !ok || err != nil {
					t.Errorf("the other barrel stays: %v", err)
				}
			}
		})
		r.do(func() {
			acted = true
			for p, holds := range map[geom.BlockPos]key.Key{at: "minecraft:dirt", other: "minecraft:diamond"} {
				if _, err := h.core.BlockSet(0, p, stateOf(data, "minecraft:barrel"), true); err != nil {
					t.Error(err)
				}
				r.blocks.Stow(l, p, item.Stack{Item: itemOf(data, holds), Count: 5})
			}
		})
		a.settle()
		r.do(func() {
			acted = false
			if !(works{r.Game}).Mine(body, at) || !acted {
				t.Errorf("the plugin has acted: %t", acted)
				return
			}
			lie := map[key.Key]int32{}
			for e := range l.Ents.(*entity.Index).All() {
				if it, ok := e.Logic.(*entities.Item); ok {
					lie[data.Items[it.Stack.Item].Key] += it.Stack.Count
				}
			}
			if len(lie) != 2 || lie["minecraft:diamond"] != 5 || lie["minecraft:barrel"] != 1 {
				t.Errorf("%v lies there", lie)
			}
		})
	})
}
