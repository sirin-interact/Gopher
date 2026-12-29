package chunks

import (
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestWhoWaitsForChunksIsRemembered(t *testing.T) {
	who := "Shop in PlayerMove"
	f := open(t)
	f.opt.Blame = func() string { return who }
	if len(f.Waits()) != 0 {
		t.Fatalf("%+v before anybody has waited", f.Waits())
	}
	over := f.level(0)
	load := func(x int32) {
		t.Helper()
		if _, err := f.Load(t.Context(), over, at(x, 0), true); err != nil {
			t.Fatal(err)
		}
	}
	f.disk.pace(func() time.Duration { return 5 * time.Millisecond })
	load(0)
	load(0) // is there already
	load(9)
	who = "time"
	load(20)
	list := f.Waits()
	if len(list) != 2 || list[0].Total < list[1].Total {
		t.Fatalf("%+v", list)
	}
	for _, w := range list {
		count, last := 2, at(9, 0)
		if w.For == "time" {
			count, last = 1, at(20, 0)
		}
		if w.Count != count || w.At != last || w.World != over.Dim.Key || w.Longest < 4*time.Millisecond || w.Total < w.Longest*time.Duration(min(count, 1)) {
			t.Errorf("%+v", w)
		}
	}
}

func TestLightIsComputedAgain(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 2, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	f.ticks(2)
	c := f.level(0).Blocks.Column(at(0, 0))
	was := c.LightAt(world.Sky, 3, 200, 3)
	if n := f.Relight(f.level(0), at(0, 0), 1); n != 9 || !c.NeedsLight() {
		t.Fatalf("%d chunks, needs light %v", n, c.NeedsLight())
	}
	var b strings.Builder
	must(t, f.Describe(&b))
	if text := b.String(); !strings.Contains(text, "minecraft:overworld: ") || !strings.Contains(text, "  0 0 loaded, ticks, wanted by 1, ") || strings.Count(text, "waits for light") != 9 {
		t.Errorf("%s", text)
	}
	f.tick()
	if c.NeedsLight() || c.LightAt(world.Sky, 3, 200, 3) != was {
		t.Error("the light is not as before")
	}
	if n := f.Relight(f.level(0), at(500, 0), 1); n != 0 {
		t.Errorf("%d chunks where none is loaded", n)
	}
}
