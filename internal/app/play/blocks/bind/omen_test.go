package bind

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestItemsThatHangInTheAirFall(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := geom.Vec3{X: 3.5, Y: 40, Z: 3.5}
		form := func() *nbt.Compound {
			return nbt.NewCompound().Put("id", "minecraft:ominous_item_spawner").Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z)).Put("item", nbt.NewCompound().Put("count", int32(1)))
		}
		for _, x := range []struct {
			name  string
			saved *nbt.Compound
			lasts int
			warns bool
			drops int
		}{
			{"at once", form(), 1, false, 1},
			{"in the past", form().Put("spawn_item_after_ticks", int64(-9)), 1, false, 1},
			{"soon", form().Put("spawn_item_after_ticks", int64(36)), 36, false, 1},
			{"later", form().Put("spawn_item_after_ticks", int64(37)), 37, true, 1},
			{"nothing", func() *nbt.Compound { c := form().Put("spawn_item_after_ticks", int64(40)); c.Delete("item"); return c }(), 40, true, 0},
		} {
			g := newGame(t, d)
			index := g.level.Ents.(*entity.Index)
			e := g.load(x.saved)
			for tick := 1; e.Removed == entity.Alive; tick++ {
				if tick > 50 {
					t.Fatalf("%s: the item still hangs", x.name)
				}
				if g.tick(); e.Removed != entity.Alive && tick != x.lasts {
					t.Errorf("%s: it falls after %d ticks", x.name, tick)
				}
				if e.Body.Pos != at {
					t.Fatalf("%s: it moves to %v", x.name, e.Body.Pos)
				}
			}
			drops := 0
			for e := range index.All() {
				if it, ok := e.Logic.(*entities.Item); ok {
					if drops++; it.Delay > 0 || e.Body.Pos.X != at.X && e.Body.Vel.Y == 0 {
						t.Errorf("%s: %+v at %+v", x.name, it, e.Body)
					}
				}
			}
			warned, fell := false, false
			for _, m := range g.hall.near {
				switch m := m.(type) {
				case out.Sound:
					warned = warned || m.ID == d.ID("minecraft:sound_event", "minecraft:block.trial_spawner.about_to_spawn_item") && m.Source == 6
				case out.WorldEvent:
					fell = fell || m.Code == d.LevelEvents["PARTICLES_TRIAL_SPAWNER_SPAWN_ITEM"] && m.Data == 1
				}
			}
			if real := d.Version.Name != "test"; drops != x.drops || real && (warned != x.warns || fell != (x.drops > 0)) {
				t.Errorf("%s: %d items, warned %t, fell %t", x.name, drops, warned, fell)
			}
		}
	})
}

func TestItemsThatHangInTheAirAreSaved(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		index := g.level.Ents.(*entity.Index)
		e := g.hands.Beings.Hang(g.level, geom.Vec3{X: 3.5, Y: 40, Z: 3.5}, item.Stack{Item: 1, Count: 1}, 80)
		g.blocks.Track(g.level, e)
		for range 30 {
			g.tick()
		}
		if entities.Fleeting(e) {
			t.Error("a chunk does not keep the item")
		}
		saved := g.ents.Save(e)
		if n, ok := saved.Get("spawn_item_after_ticks"); n != int64(80) || !ok || !saved.Has("item") {
			t.Fatalf("saved as %v", saved)
		}
		index.Remove(e.ID, entity.Unloaded)
		again := g.load(saved)
		for range 79 {
			g.tick()
		}
		if again.Removed != entity.Alive {
			t.Fatal("the time does not start anew")
		}
		if g.tick(); again.Removed == entity.Alive {
			t.Error("the item of the file never falls")
		}
		bare := g.load(nbt.NewCompound().Put("id", "minecraft:ominous_item_spawner").Put("Pos", nbt.NewList(nbt.Double, 3.5, 40.0, 3.5)))
		if n, _ := g.ents.Save(bare).Get("spawn_item_after_ticks"); n != int64(0) {
			t.Errorf("a new one is saved with %v", n)
		}
	})
}

func (g *game) load(saved *nbt.Compound) *entity.Entity {
	g.t.Helper()
	e, err := g.ents.Load(saved)
	if err != nil {
		g.t.Fatal(err)
	}
	if err = g.ents.Enter(e, g.level); err != nil {
		g.t.Fatal(err)
	}
	g.blocks.Track(g.level, e)
	return e
}
