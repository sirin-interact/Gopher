package world

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type ruined map[geom.ChunkPos]*Column

func TestRuins(t *testing.T) {
	piece := func(b ...int32) *nbt.Compound { return nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", b) }
	start := nbt.NewCompound().Put("id", "minecraft:village_plains").Put("ChunkX", int32(-1)).Put("ChunkZ", int32(2)).
		Put("Children", nbt.NewList(nbt.CompoundKind, piece(-16, 60, 32, -10, 70, 40), piece(-9, 60, 32, 20, 66, 40)))
	home, near := geom.ChunkPos{X: -1, Z: 2}, geom.ChunkPos{X: 0, Z: 2}
	structures := func(starts, references *nbt.Compound) *nbt.Compound {
		return nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))
	}
	around := nbt.NewCompound().Put("minecraft:village_plains", []int64{int64(uint32(home.X)) | int64(home.Z)<<32})
	land := ruined{
		home: {Pos: home, Extra: structures(nbt.NewCompound().Put("minecraft:village_plains", start).Put("minecraft:mineshaft", nbt.NewCompound().Put("id", "INVALID")), around)},
		near: {Pos: near, Extra: structures(nbt.NewCompound(), around)},
	}
	list := land[home].Ruins()
	if len(list) != 1 || len(list[0].Pieces) != 2 || list[0].Box != (Extent{geom.BlockPos{X: -16, Y: 60, Z: 32}, geom.BlockPos{X: 20, Y: 70, Z: 40}}) {
		t.Fatalf("%+v", list)
	}
	view := columns{land}
	for _, x := range []struct {
		at   geom.BlockPos
		want int
	}{{geom.BlockPos{X: 5, Y: 63, Z: 35}, 1}, {geom.BlockPos{X: 5, Y: 69, Z: 35}, 0}, {geom.BlockPos{X: -12, Y: 69, Z: 35}, 1}, {geom.BlockPos{X: 900, Y: 63, Z: 35}, 0}} {
		if got := RuinsAt(view, x.at, nil); len(got) != x.want {
			t.Errorf("%v is in %d structures", x.at, len(got))
		}
	}
	if got := RuinsAt(view, geom.BlockPos{X: 5, Y: 63, Z: 35}, func(string) bool { return false }); got != nil {
		t.Errorf("nobody asked for %v", got)
	}
}

// columns has chunks without blocks.
type columns struct{ m ruined }

func (columns) Get(geom.BlockPos) (s registry.State, ok bool)                   { return 0, false }
func (columns) Set(geom.BlockPos, registry.State) (old registry.State, ok bool) { return 0, false }
func (c columns) Column(p geom.ChunkPos) *Column                                { return c.m[p] }
