package game

import (
	"context"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// surveyor knows one place for each structure and notes what it is asked for.
type surveyor struct {
	guide
	places map[string]geom.BlockPos
	asked  chan string
}

func (s *surveyor) Locate(_ context.Context, _ *world.Dimension, x port.Search) (*port.Spot, error) {
	s.asked <- x.Name
	at, ok := s.places[x.Name]
	if !ok {
		return nil, nil
	}
	return &port.Spot{At: at, Name: key.Key(x.Name)}, nil
}

// TestPluginsDecideAboutSearches has plugins that let a search be, forbid it, look for other structures, and know the answer.
func TestPluginsDecideAboutSearches(t *testing.T) {
	data := testData()
	data.Reg[structures] = &registry.Registry{Name: structures, Keys: []key.Key{"minecraft:mansion", "minecraft:igloo", "minecraft:monument"}}
	if data.Tags == nil {
		data.Tags = map[key.Key]map[key.Key][]registry.ID{}
	}
	data.Tags[structures] = map[key.Key][]registry.ID{"minecraft:rare": {0, 1}}
	s := &surveyor{asked: make(chan string, 100), places: map[string]geom.BlockPos{
		"#minecraft:rare": {X: 10}, "minecraft:monument": {X: 80}, "minecraft:mansion": {X: 60},
	}}
	h := &host{}
	r := startWithHost(t, newDisk(data), h, func(o *Options) { o.Terrain = s })
	change := func(*event.StructureSearch) {}
	heard := hear(h, func(e *event.StructureSearch) { change(e) })
	bounds := func(radius int32) {
		if _, err := r.API().Core().WorldFind(plugapi.Loc{W: 1}, "bounds", nbt.NewCompound().Put("radius", radius)); err != nil {
			t.Error(err)
		}
	}
	for _, c := range []struct {
		name   string
		change func(e *event.StructureSearch)
		x      int32 // of the answer, 0 for none
		asked  []string
	}{
		{"as usual", func(*event.StructureSearch) {}, 10, []string{"#minecraft:rare"}},
		{"forbidden", func(e *event.StructureSearch) { e.Cancelled = true }, 0, nil},
		{"others", func(e *event.StructureSearch) { e.Names = []string{"minecraft:monument", "minecraft:mansion"} }, 60, []string{"minecraft:monument", "minecraft:mansion"}},
		{"none", func(e *event.StructureSearch) { e.Names = nil }, 0, nil},
		{"near enough", func(*event.StructureSearch) { bounds(1) }, 10, []string{"#minecraft:rare"}},
		{"too far", func(*event.StructureSearch) { bounds(0) }, 0, []string{"#minecraft:rare"}},
		{"known", func(e *event.StructureSearch) { e.Found, e.What = &geom.BlockPos{X: 7}, "minecraft:igloo" }, 7, nil},
	} {
		for _, eye := range []bool{false, true} { // which remembers the last answer
			answer := make(chan *geom.BlockPos, 1)
			r.do(func() {
				change = c.change
				l := r.lands[1].level
				r.lands[1].structures = true
				if eye {
					r.seek(l, geom.BlockPos{Y: 5}, "minecraft:rare", func(at *geom.BlockPos) { answer <- at })
				} else {
					r.locator().Locate(l, geom.BlockPos{Y: 5}, false, "#minecraft:rare", func(at *geom.BlockPos, _ key.Key) { answer <- at })
				}
			})
			at := <-answer
			if (at == nil) != (c.x == 0) || at != nil && at.X != c.x {
				t.Errorf("%s, by an eye %t: found %v", c.name, eye, at)
			}
			var asked []string
			for len(s.asked) > 0 {
				asked = append(asked, <-s.asked)
			}
			if !slices.Equal(asked, c.asked) {
				t.Errorf("%s, by an eye %t: the terrain was asked for %q", c.name, eye, asked)
			}
		}
	}
	r.do(func() {
		first, second := (*heard)[0], (*heard)[1]
		if len(*heard) != 14 || first.From.Y != 5 || !slices.Equal(first.Names, []string{"minecraft:mansion", "minecraft:igloo"}) || first.Radius != farSearch || second.Radius != quickSearch {
			t.Errorf("%d searches, the first ones are %+v and %+v", len(*heard), first, second)
		}
	})
	r.stop(server.ExitOK)
}
