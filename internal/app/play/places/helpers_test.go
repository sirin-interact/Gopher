package places

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func equal[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func at(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }

// blocksOf are the blocks of the kinds in the small version. A bed is one only with its head.
var blocksOf = []struct{ kind, blocks string }{
	{"beehive", "beehive"}, {"toolsmith", "smithing_table"}, {"farmer", "composter"}, {"home", "white_bed"}, {"meeting", "bell"},
	{"leatherworker", "water_cauldron lava_cauldron powder_snow_cauldron cauldron"}, {"shepherd", "loom"},
}

// small returns a version without a pack.
func small() *registry.Data {
	d := blocktest.New()
	blocks := d.Reg["minecraft:block"]
	for _, name := range []string{"loom", "smithing_table", "beehive"} {
		id, s := registry.ID(len(d.Blocks)), registry.State(len(d.States))
		d.Blocks = append(d.Blocks, registry.Block{Key: key.MC(name), Class: "Block", First: s, Default: s})
		d.States = append(d.States, registry.StateInfo{Block: id, Flags: registry.Solid})
		blocks.Keys, blocks.ByKey[key.MC(name)] = append(blocks.Keys, key.MC(name)), id
	}
	var names []string
	var village []registry.ID
	for i, k := range blocksOf {
		names = append(names, k.kind)
		if k.kind != "beehive" {
			village = append(village, registry.ID(i))
		}
		var states []registry.State
		for _, name := range strings.Fields(k.blocks) {
			b := &d.Blocks[d.ID("minecraft:block", key.MC(name))]
			for s := b.First; s < b.First+b.Count(); s++ {
				if part, ok := b.Value(s, "part"); !ok || part == "head" {
					states = append(states, s)
				}
			}
		}
		d.Interests = append(d.Interests, states)
	}
	blocktest.Register(d, "point_of_interest_type", names...)
	d.Tags[interests] = map[key.Key][]registry.ID{villages: village}
	return d
}

func eachVersion(t *testing.T, f func(*testing.T, *registry.Data)) {
	itemtest.EachPack(t, func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}, f)
}

type land struct {
	*Map
	t     testing.TB
	data  *registry.Data
	world *world.World
}

const bottom = -64

// newLand has loaded chunks up to size to each side of the middle.
func newLand(t testing.TB, d *registry.Data, size int32) *land {
	t.Helper()
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: bottom, Sections: 24}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	l := &land{t: t, data: d, world: world.New(dim)}
	l.Map = NewMap(NewBook(d), l.world)
	for x := -size; x < size; x++ {
		for z := -size; z < size; z++ {
			l.come(dim.NewColumn(geom.ChunkPos{X: x, Z: z}))
		}
	}
	return l
}

func (l *land) come(c *world.Column) *world.Column {
	l.t.Helper()
	if err := l.world.Add(c); err != nil {
		l.t.Fatal(err)
	}
	l.Arrive(c)
	return c
}

// away unloads a chunk and returns a function that loads it again as it was saved.
func (l *land) away(p geom.ChunkPos) (back func() *world.Column) {
	l.t.Helper()
	c := l.world.Column(p)
	l.Pack(c)
	saved := l.world.Dim.NewColumn(p)
	saved.Extra = c.Extra.Clone()
	var cells [world.Volume]uint16
	for i := 1; i <= int(c.Dim.Sections); i++ {
		c.Blocks(i).Unpack(cells[:])
		if err := saved.Fill(i, &cells); err != nil {
			l.t.Fatal(err)
		}
	}
	l.Leave(p)
	l.world.Remove(p)
	return func() *world.Column { l.t.Helper(); return l.come(saved) }
}

// set changes a block and does not tell the store.
func (l *land) set(p geom.BlockPos, name string) {
	l.t.Helper()
	s, err := l.data.ParseState(name)
	if err != nil {
		l.t.Fatal(err)
	}
	if _, ok := l.world.Set(p, s); !ok {
		l.t.Fatalf("no block at %v", p)
	}
}

func (l *land) put(p geom.BlockPos, name string) {
	l.t.Helper()
	l.set(p, name)
	l.Follow()
}

func (l *land) kinds(names ...key.Key) Kinds {
	l.t.Helper()
	k := l.book.Set(names...)
	if k == 0 {
		l.t.Fatalf("no kinds %v", names)
	}
	return k
}

func (l *land) all() Kinds { return ^Kinds(0) }

// taken returns the tickets of a place, -1 where there is none.
func (l *land) taken(p geom.BlockPos) int {
	if x, ok := l.At(p); ok {
		return int(x.Taken)
	}
	return -1
}

func spots(list []Place) (at []geom.BlockPos) {
	for _, p := range list {
		at = append(at, p.At)
	}
	return at
}

func same(t testing.TB, what string, got, want []geom.BlockPos) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}
