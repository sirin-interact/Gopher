package landmaker

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// studio is land of the overworld that lives, with a Maker that draws in it.
type studio struct {
	*Maker
	d    *world.Dimension
	land map[geom.ChunkPos]*world.Column
}

func newStudio(tb testing.TB, radius int32) *studio {
	tb.Helper()
	data := pack(tb)
	s := &studio{New(data, &fakeOther{}, nil), overworldDim(tb, data), map[geom.ChunkPos]*world.Column{}}
	if err := s.register(s.d.Key, bareOptions(tb, data, "minecraft:overworld", "overworld", -64, 384)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			tb.Skip(err)
		}
		tb.Fatal(err)
	}
	for x := -radius; x <= radius; x++ {
		for z := -radius; z <= radius; z++ {
			p := geom.ChunkPos{X: 50 + x, Z: 50 + z} // forests on hills
			c, _, err := s.Generate(tb.Context(), s.d, p)
			if err != nil {
				tb.Fatal(err)
			}
			s.land[p] = c
		}
	}
	return s
}

func (s *studio) columns(_ context.Context, at []geom.ChunkPos) ([]port.Scene, error) {
	l := make([]port.Scene, len(at))
	for i, p := range at {
		if c := s.land[p]; c != nil {
			l[i] = c
		}
	}
	return l, nil
}

func (s *studio) images(_ context.Context, at []geom.ChunkPos) ([]port.Scene, error) {
	l := make([]port.Scene, len(at))
	for i, p := range at {
		if c := s.land[p]; c != nil {
			l[i] = world.NewImage(c, nil)
		}
	}
	return l, nil
}

// top returns the first free block of a column.
func (s *studio) top(x, z int32) geom.BlockPos {
	return geom.BlockPos{X: x, Y: s.land[geom.ChunkPos{X: x >> 4, Z: z >> 4}].Height(world.OceanFloor, x, z), Z: z}
}

func TestSketch(t *testing.T) {
	s := newStudio(t, 8)
	for _, o := range []port.Painting{
		{Kind: port.Feature, Name: "minecraft:oak", Seed: 1},
		{Kind: port.Feature, Name: "minecraft:freeze_top_layer", Seed: 1},
		{Kind: port.Structure, Name: "minecraft:igloo", Seed: 2},
		{Kind: port.Structure, Name: "minecraft:village_plains", Seed: 3},
		{Kind: port.Jigsaw, Name: "minecraft:village/plains/houses", Target: "minecraft:building_entrance", Depth: 1, Seed: 4},
	} {
		if o.Kind == port.Feature && o.Name == "minecraft:oak" {
			o.At = s.treeRoom(t)
		} else {
			o.At = s.top(808, 808)
		}
		a, err := s.Sketch(t.Context(), s.d, o, s.columns)
		if err != nil {
			t.Errorf("%s: %v", o.Name, err)
			continue
		}
		b, err := s.Sketch(t.Context(), s.d, o, s.images)
		if err != nil || !reflect.DeepEqual(a, b) {
			t.Errorf("%s: an image gives something else than the column, %v", o.Name, err)
		}
		if a == nil || o.Name != "minecraft:freeze_top_layer" && len(a.Blocks) < 5 {
			t.Errorf("%s: %+v", o.Name, a)
			continue
		}
		for _, k := range a.Blocks { // none of it is there
			if c := s.land[k.At.Chunk()]; c == nil || c.Get(k.At.X, k.At.Y, k.At.Z) == k.State {
				t.Fatalf("%s: the change at %v is none", o.Name, k.At)
			}
		}
		for _, k := range a.Tiles {
			if x, ok := k.Int32("x"); !ok || x>>4 < 42 || x>>4 > 58 {
				t.Errorf("%s: a block entity at %d", o.Name, x)
			}
		}
		t.Logf("%s: %d blocks, %d block entities, %d entities", o.Name, len(a.Blocks), len(a.Tiles), len(a.Bodies))
	}
}

// treeRoom returns a place where an oak grows.
func (s *studio) treeRoom(tb testing.TB) geom.BlockPos {
	tb.Helper()
	for i := range int32(256) {
		at := s.top(800+i&15, 800+i>>4)
		p, err := s.Sketch(tb.Context(), s.d, port.Painting{Kind: port.Feature, Name: "minecraft:oak", At: at, Seed: 1}, s.columns)
		if err != nil {
			tb.Fatal(err)
		}
		if p != nil && len(p.Blocks) > 40 {
			return at
		}
	}
	tb.Fatal("no oak grows")
	return geom.BlockPos{}
}

// TestSketchLeavesTheRest looks at what somebody else has to paint, and at what nobody paints because a chunk is not loaded.
func TestSketchLeavesTheRest(t *testing.T) {
	s := newStudio(t, 1)
	at := s.top(808, 808)
	for name, o := range map[string]struct {
		port.Painting
		why error
	}{
		"a name that is not there":     {port.Painting{Kind: port.Feature, Name: "minecraft:nope", At: at}, errors.ErrUnsupported},
		"blocks that Go cannot":        {port.Painting{Kind: port.Feature, Name: "minecraft:bonus_chest", At: at}, errors.ErrUnsupported},
		"a village on little land":     {port.Painting{Kind: port.Structure, Name: "minecraft:village_plains", At: at}, port.ErrUnsaved},
		"a feature at the edge":        {port.Painting{Kind: port.Feature, Name: "minecraft:freeze_top_layer", At: s.top(49<<4, 808)}, port.ErrUnsaved},
		"a feature where nothing is":   {port.Painting{Kind: port.Feature, Name: "minecraft:oak", At: geom.BlockPos{X: 5, Y: 70, Z: 5}}, port.ErrUnsaved},
		"a structure where nothing is": {port.Painting{Kind: port.Structure, Name: "minecraft:igloo", At: geom.BlockPos{X: 5, Y: 70, Z: 5}}, port.ErrUnsaved},
	} {
		if p, err := s.Sketch(t.Context(), s.d, o.Painting, s.columns); !errors.Is(err, o.why) || p != nil {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
	for name, o := range map[string]port.Painting{ // the game finds no way either
		"a monument without an ocean": {Kind: port.Structure, Name: "minecraft:monument", At: at},
		"a pool that is not there":    {Kind: port.Jigsaw, Name: "minecraft:nope", Target: "minecraft:bottom", Depth: 1, At: at},
	} {
		if p, err := s.Sketch(t.Context(), s.d, o, s.columns); err != nil || p != nil {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
	other := *s.d
	other.Key = "minecraft:flat"
	if _, err := s.Sketch(t.Context(), &other, port.Painting{Name: "minecraft:oak", At: at}, s.columns); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a world of somebody else: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := s.Sketch(ctx, s.d, port.Painting{Name: "minecraft:oak", At: at}, s.columns); !errors.Is(err, context.Canceled) {
		t.Errorf("nobody waits any more: %v", err)
	}
	// the chunks around those that it stands in may be away
	hut := port.Painting{Kind: port.Structure, Name: "minecraft:swamp_hut", At: s.top(51<<4, 808)}
	all, err := s.Sketch(t.Context(), s.d, hut, s.columns)
	if err != nil || all == nil {
		t.Fatalf("a hut: %+v, %v", all, err)
	}
	for p := range s.land {
		if p != hut.At.Chunk() {
			delete(s.land, p)
		}
	}
	if alone, err := s.Sketch(t.Context(), s.d, hut, s.columns); err != nil || !reflect.DeepEqual(alone, all) {
		t.Errorf("a hut in a single chunk: %+v, %v", alone, err)
	}
}

func BenchmarkSketch(b *testing.B) {
	s := newStudio(b, 9)
	for _, o := range []port.Painting{
		{Kind: port.Feature, Name: "minecraft:oak", At: s.treeRoom(b), Seed: 1},
		{Kind: port.Structure, Name: "minecraft:igloo", At: s.top(808, 808), Seed: 2},
		{Kind: port.Structure, Name: "minecraft:village_plains", At: s.top(808, 808), Seed: 3},
		{Kind: port.Structure, Name: "minecraft:mansion", At: s.top(808, 808), Seed: 3},
		{Kind: port.Structure, Name: "minecraft:ancient_city", At: s.top(808, 808), Seed: 3},
	} {
		b.Run(string(o.Name[10:]), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if p, err := s.Sketch(b.Context(), s.d, o, s.columns); err != nil || p == nil {
					b.Fatal(p, err)
				}
			}
		})
	}
	b.Run("copies of 32 chunks", func(b *testing.B) {
		var l []geom.ChunkPos
		for p := range s.land {
			if l = append(l, p); len(l) == 32 {
				break
			}
		}
		for b.Loop() {
			s.images(b.Context(), l)
		}
	})
}
