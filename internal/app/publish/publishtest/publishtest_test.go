package publishtest

import (
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A chunk that is sent again as it was takes no more memory, and what was recorded before it changed stays.
func TestTapeSharesChunks(t *testing.T) {
	tape, at := &Tape{}, geom.ChunkPos{X: 1}
	sent := func(p geom.ChunkPos, s registry.State) map[geom.BlockPos]registry.State {
		return tape.share(p, map[geom.BlockPos]registry.State{{Y: 1}: s})
	}
	same := func(a, b map[geom.BlockPos]registry.State) bool {
		return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
	}
	first := sent(at, 5)
	if !same(sent(at, 5), first) {
		t.Error("the same chunk is kept twice")
	}
	if same(sent(geom.ChunkPos{}, 5), first) {
		t.Error("two chunks are one")
	}
	if changed := sent(at, 6); same(changed, first) || !same(sent(at, 6), changed) || first[geom.BlockPos{Y: 1}] != 5 {
		t.Errorf("after a change: %v and %v", first, changed)
	}
	for range 2 {
		if _, err := tape.AppendChunk(nil, &world.Column{Pos: geom.ChunkPos{X: 2}}); err != nil {
			t.Fatal(err)
		}
	}
	if list := tape.Record(); len(list) != 2 || list[0] == list[1] || !same(list[0].(*Chunk).Blocks, list[1].(*Chunk).Blocks) {
		t.Errorf("recorded as %v", list)
	}
}
