package game

import (
	"context"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// scout finds a treasure at one place, and notes whether that has to be new land.
type scout struct {
	guide
	fresh chan bool
}

func (s *scout) Treasure(_ context.Context, _ *world.Dimension, w port.Treasure) (*port.Found, error) {
	s.fresh <- w.Fresh
	f := &port.Found{}
	f.At.X, f.At.Z = s.at.X, s.at.Z
	return f, nil
}

func TestMapsOfVillagers(t *testing.T) {
	for _, c := range []struct {
		name                 string
		change               func(*World)
		size                 float64
		leads, fresh, reachs bool
	}{
		{"as usual", func(*World) {}, 1000, true, true, true},
		{"also to where somebody has been", func(w *World) { w.OldWares = true }, 1000, true, false, true},
		{"that differ from those in chests", func(w *World) { w.OldTreasures = true }, 1000, true, true, true},
		{"without treasures", func(w *World) { w.NoTreasure = true }, 1000, false, false, false},
		{"beyond the border", func(*World) {}, 100, true, true, false},
		{"beyond the border where that may be", func(w *World) { w.WideSearch = true }, 100, true, true, true},
	} {
		s := &scout{guide: guide{at: geom.BlockPos{X: 300, Z: -20}}, fresh: make(chan bool, 1)}
		r := start(t, newDisk(testData()), func(o *Options) {
			o.Terrain = s
			o.World = func(key.Key, string) World {
				w := usualWorld()
				c.change(&w)
				return w
			}
		})
		var st item.Stack
		r.do(func() {
			l := r.lands[1]
			l.border.X, l.border.Z, l.border.Size = 0, 0, c.size
			l.structures = true
			empty := item.Stack{Item: r.items.Item("minecraft:map"), Count: 1}
			st = r.wild().Chart(l.level, geom.BlockPos{X: 5}, empty, loot.Treasure{Destination: "a", Radius: 5, Fresh: true})
			if leads := r.atlas.Of(st) != nil; leads != c.leads {
				t.Errorf("maps %s: lead somewhere %v", c.name, leads)
			}
		})
		if !c.leads {
			continue
		}
		if fresh := <-s.fresh; fresh != c.fresh {
			t.Errorf("maps %s: only new land %v", c.name, fresh)
		}
		r.until("the end of the search", func() (done bool) {
			r.do(func() { done = r.atlas.Of(st).Quest.Done })
			return done
		})
		r.do(func() {
			if vain := r.wild().Vain(st); vain == c.reachs {
				t.Errorf("maps %s: in vain %v", c.name, vain)
			}
		})
	}
}

// digger tells how far and for what it is to look.
type digger struct {
	guide
	asked chan port.Treasure
}

func (d *digger) Treasure(_ context.Context, _ *world.Dimension, w port.Treasure) (*port.Found, error) {
	d.asked <- w
	return nil, nil
}

func TestPluginsNarrowSearchesOfMaps(t *testing.T) {
	d, h := &digger{asked: make(chan port.Treasure, 1)}, &host{}
	r := startWithHost(t, newDisk(testData()), h, func(o *Options) { o.Terrain = d })
	var radius int32
	hear(h, func(*event.StructureSearch) {
		bounds := nbt.NewCompound().Put("radius", radius).PutBool("fresh", false)
		if _, err := r.API().Core().WorldFind(plugapi.Loc{W: 1}, "bounds", bounds); err != nil {
			t.Error(err)
		}
	})
	for wanted, want := range map[int32]int32{3: 3, 80: 80, 1 << 30: farSearch} {
		r.do(func() {
			radius = wanted
			l := r.lands[1]
			l.structures = true
			empty := item.Stack{Item: r.items.Item("minecraft:map"), Count: 1}
			r.wild().Chart(l.level, geom.BlockPos{X: 5}, empty, loot.Treasure{Destination: "a", Radius: 50, Fresh: true})
		})
		if got := <-d.asked; got.Radius != want || got.Fresh {
			t.Errorf("a plugin wants %d chunks: the search goes %d chunks far, only new land %v", wanted, got.Radius, got.Fresh)
		}
	}
}
