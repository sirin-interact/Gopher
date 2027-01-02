package game

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/chart"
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

func dataWithStructures() *registry.Data {
	data := testData()
	names := []key.Key{"minecraft:mansion", "minecraft:igloo", "minecraft:monument"}
	data.Reg[structures] = &registry.Registry{Name: structures, Keys: names, ByKey: map[key.Key]registry.ID{names[0]: 0, names[1]: 1, names[2]: 2}}
	if data.Tags == nil {
		data.Tags = map[key.Key]map[key.Key][]registry.ID{}
	}
	data.Tags[structures] = map[key.Key][]registry.ID{"minecraft:rare": {0, 1}, "minecraft:scarce": {0, 1}, "minecraft:none": {}}
	return data
}

// cartographer also knows what the land around one place looks like.
type cartographer struct {
	*surveyor
	wanted chan port.Treasure
}

func (p *cartographer) Treasure(_ context.Context, _ *world.Dimension, w port.Treasure) (*port.Found, error) {
	p.wanted <- w
	if w.Radius < 5 {
		return nil, nil
	}
	f := &port.Found{X: 320, Z: 64, Pixels: make([]byte, chart.Side*chart.Side)}
	f.At.X, f.At.Z, f.Pixels[3] = 300, 20, 9
	return f, nil
}

// TestPluginsMakeExplorerMaps has maps to structures with a tag of their own, to others and to a place that is known.
func TestPluginsMakeExplorerMaps(t *testing.T) {
	s := &cartographer{&surveyor{asked: make(chan string, 9), places: map[string]geom.BlockPos{"minecraft:monument": {X: 800, Y: 40, Z: -90}}}, make(chan port.Treasure, 9)}
	h := &host{}
	r := startWithHost(t, newDisk(dataWithStructures()), h, func(o *Options) { o.Terrain = s })
	tagged := port.Treasure{From: geom.BlockPos{X: 1, Y: 5}, Destination: "minecraft:rare", Radius: 7, Fresh: true, Zoom: 2}
	near := tagged
	near.Radius = 2
	for _, c := range []struct {
		name    string
		ruins   bool // whether the world has structures
		names   []any
		radius  int32
		at      any
		x, z    float64 // of the mark, 0 for no map
		painted bool
		wanted  []port.Treasure
		asked   []string
	}{
		{"to all with a tag", true, []any{"minecraft:igloo", "minecraft:mansion"}, 7, nil, 300, 20, true, []port.Treasure{tagged}, nil},
		{"to all with a tag, which are far", true, []any{"minecraft:igloo", "minecraft:mansion"}, 2, nil, 0, 0, false, []port.Treasure{near}, nil},
		{"to one of them", true, []any{"minecraft:igloo"}, 99, nil, 0, 0, false, nil, []string{"minecraft:igloo"}},
		{"to one without a tag", true, []any{"minecraft:monument"}, 51, nil, 800, -90, false, nil, []string{"minecraft:monument"}},
		{"to one that is far", true, []any{"minecraft:monument"}, 50, nil, 0, 0, false, nil, []string{"minecraft:monument"}},
		{"to a known place", true, []any{"minecraft:igloo", "minecraft:mansion"}, 7, []int32{70, 5, 80}, 70, 80, false, nil, nil},
		{"in a world without structures", false, []any{"minecraft:igloo", "minecraft:mansion"}, 7, nil, 0, 0, false, nil, nil},
	} {
		r.do(func() {
			l := r.lands[1]
			l.structures = c.ruins
			v := nbt.NewCompound().Put("names", nbt.NewList(nbt.String, c.names...)).Put("radius", c.radius).PutBool("fresh", true).Put("decoration", "minecraft:red_x").Put("zoom", int32(2))
			if c.at != nil {
				v.Put("pos", c.at)
			}
			made, err := h.core.WorldFind(plugapi.Loc{W: int32(l.level.Index), X: 1, Y: 5}, "treasure", v)
			if err != nil {
				t.Fatalf("a map %s: %v", c.name, err)
			}
			if c.x == 0 {
				if made.(*nbt.Compound).Len() != 0 {
					t.Errorf("a map %s is %v", c.name, made)
				}
				return
			}
			st, err := r.items.Decode(made.(*nbt.Compound))
			m := r.atlas.Of(st)
			if err != nil || m == nil || r.data.Items[st.Item].Key != "minecraft:filled_map" {
				t.Fatalf("a map %s is %v, %v", c.name, made, err)
			}
			mark, _ := m.Quest.Goal.Compound("+")
			x, _ := mark.Float64("x")
			z, _ := mark.Float64("z")
			if kind, _ := mark.String("type"); x != c.x || z != c.z || kind != "minecraft:red_x" || m.Scale != 2 || !m.Unlimited {
				t.Errorf("a map %s has the mark %v, and %+v", c.name, mark, m)
			}
			if painted := m.Pixels[3] == 9 && m.X == 320 && m.Z == 64; painted != c.painted {
				t.Errorf("a map %s shows the land %t", c.name, painted)
			}
			if math.Abs(float64(m.X)-c.x) > 256 || math.Abs(float64(m.Z)-c.z) > 256 {
				t.Errorf("a map %s is about %d %d", c.name, m.X, m.Z)
			}
		})
		if wanted := drained(s.wanted); !slices.Equal(wanted, c.wanted) {
			t.Errorf("a map %s: the terrain looks for %+v", c.name, wanted)
		}
		if asked := drained(s.asked); !slices.Equal(asked, c.asked) {
			t.Errorf("a map %s: the terrain was asked for %q", c.name, asked)
		}
	}
	r.stop(server.ExitOK)
}

func drained[T any](c chan T) (all []T) {
	for len(c) > 0 {
		all = append(all, <-c)
	}
	return all
}

// TestPluginsDecideAboutSearches has plugins that let a search be, forbid it, look for other structures, and know the answer.
func TestPluginsDecideAboutSearches(t *testing.T) {
	data := dataWithStructures()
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
			if asked := drained(s.asked); !slices.Equal(asked, c.asked) {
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
