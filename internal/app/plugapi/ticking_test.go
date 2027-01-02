package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func TestBlocksThatTick(t *testing.T) {
	d := blocktest.New()
	a := &API{data: d}
	arena := ok(offheap.New[world.Class, world.Ref](64<<20, nil))
	defer arena.Close()
	for _, sky := range []bool{true, false} {
		dim := &world.Dimension{Key: "minecraft:overworld", Sections: 2, SkyLight: sky}
		if err := dim.Bind(arena, ok(world.NewStates(d))); err != nil {
			t.Fatal(err)
		}
		w := world.New(dim)
		c := dim.NewColumn(geom.ChunkPos{})
		if err := w.Add(c); err != nil {
			t.Fatal(err)
		}
		l := &tick.Level{Dim: dim, Blocks: w}
		for text, want := range map[string]int32{
			"furnace[lit=false]": 1, "hopper[enabled=false]": 1, "chest": 0, "jukebox[has_record=false]": 0, "jukebox[has_record=true]": 1,
			"potent_sulfur[potent_sulfur_state=dry]": 0, "potent_sulfur[potent_sulfur_state=wet]": 1, "daylight_detector": map[bool]int32{true: 1}[sky],
		} {
			s, err := d.ParseState("minecraft:" + text)
			if err != nil {
				t.Errorf("%s: %v", text, err)
				continue
			}
			at := geom.BlockPos{X: 3, Y: 4, Z: 5}
			w.Set(at, s)
			c.RemoveEntity(at)
			c.PutEntity(&world.BlockEntity{Type: d.BlockOf(s).Entity, Pos: at})
			if got := tickingBlocks(a, l); got != want {
				t.Errorf("%s below a sky (%v): %v of them tick, want %d", text, sky, got, want)
			}
		}
	}
}
