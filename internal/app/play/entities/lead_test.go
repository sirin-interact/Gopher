package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestLeadsAcrossChunks ties a cow to a fence in the next chunk, which goes and comes at other times than that of the cow.
func TestLeadsAcrossChunks(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.place(-32, 60, -32, 31, 63, 31, "stone")
	b.place(17, 64, 2, 17, 64, 2, "oak_fence")
	fence, land := geom.ChunkPos{X: 1}, b.level.Blocks.(*world.World)
	cow, _ := b.put("cow", 14.5, 64, 2.5)
	equal(t, "tied", b.Lead(cow, b.knotAt(b.rooms[0], geom.BlockPos{X: 17, Y: 64, Z: 2})), true)
	b.pass(5)
	for range 2 {
		b.UnloadChunk(b.level, fence)
		land.Remove(fence)
		b.pass(leadWaits + 20)
		equal(t, "leads on the ground", len(b.of("item")), 0)
		if err := land.Add(b.level.Dim.NewColumn(fence)); err != nil {
			t.Fatal(err)
		}
		b.place(16, 63, 0, 31, 63, 15, "stone")
		b.place(17, 64, 2, 17, 64, 2, "oak_fence")
		b.pass(5)
		if holder := b.HolderOf(cow); holder == nil || b.Types.Info(holder.Type).Class != "LeashFenceKnotEntity" {
			t.Fatalf("the cow hangs on %v", holder)
		}
	}
	b.place(17, 64, 2, 17, 64, 2, "air")
	b.pass(leadWaits + looksEvery + 20)
	equal(t, "leads without a fence", len(b.of("item")), 1)
}
