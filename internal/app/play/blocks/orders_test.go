package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestEveryBlockTakesOrders wants everything from every state of every version. Whatever a block cannot do does nothing.
func TestEveryBlockTakesOrders(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		at := p3(4, 20, 4)
		for id := range d.Blocks {
			b := &d.Blocks[id]
			for _, state := range []registry.State{b.First, b.Default, b.First + b.Count() - 1} {
				for _, what := range []string{"tick", "randomTick", "fluidTick", "ring", "swings", "dispense", "drop", "wobble", "contest", "nonsense"} {
					s.l.set(at, state, notify)
					if _, ok := s.b.Order(s.l.Level, at, what, nbt.NewCompound().Put("face", int32(9)).Put("by", int32(-1))); ok && what == "nonsense" {
						t.Fatalf("%s does %s", b.Key, what)
					}
				}
			}
		}
	})
}

func TestBellsSwingForAWhile(t *testing.T) {
	s := newScene(t)
	at := p3(0, 0, 0)
	s.put(at, "bell")
	swings := func() int64 {
		left, ok := s.b.Order(s.l.Level, at, "swings", nil)
		if !ok {
			t.Fatal("there is no bell")
		}
		return left.(int64)
	}
	if swings() != 0 {
		t.Error("the bell swings from the start")
	}
	if rings, _ := s.b.Order(s.l.Level, at, "ring", nil); rings != true || swings() != bellSwings {
		t.Errorf("rings %v, for %d ticks", rings, swings())
	}
	s.l.world.Time += 20
	if swings() != bellSwings-20 {
		t.Errorf("it swings for %d more ticks", swings())
	}
	s.l.world.Time += 100
	if swings() != 0 {
		t.Error("the bell never stops")
	}
}
