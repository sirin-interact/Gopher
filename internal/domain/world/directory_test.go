package world

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// askedSlots tells when somebody needs memory.
type askedSlots struct {
	*heapSlots
	asked func(Class)
}

func (s *askedSlots) Alloc(c Class) Ref {
	s.asked(c)
	return s.heapSlots.Alloc(c)
}

// listedWorld is testWorld in a directory. What it calls for memory can be changed later.
func listedWorld(t *testing.T, sections int32) (*World, *askedSlots) {
	t.Helper()
	slots := &askedSlots{newSlots(64 << 20), func(Class) {}}
	d := &Dimension{Key: "minecraft:test", MinY: -64, Sections: sections, SkyLight: true}
	must(t, d.Bind(slots, testStatesOf(t, Volume)))
	front := testFront()
	listed, err := NewDirectory(front, slots)
	must(t, err)
	w := New(d)
	w.Publish(listed, 1)
	return w, slots
}

// settled fails when another process would have to wait for one of the sections, or sees something else than there is.
func settled(t *testing.T, c *Column) {
	t.Helper()
	for i := range c.Sec {
		r, s := &c.rows[i], &c.Sec[i]
		if r.content.n.Load()&1 != 0 || r.light.n.Load()&1 != 0 {
			t.Fatalf("section %d is still being changed", i)
		}
		if r.blocks != s.Blocks || r.kind != s.Kind || r.biomeAt != s.Biomes || r.biomes != s.biomeKind() ||
			r.sky != s.lightWord(Sky) || r.glow != s.lightWord(Glow) || s.Kind == uniform && r.single != s.Single {
			t.Fatalf("section %d is listed as %+v, but is %+v", i, r, s)
		}
	}
}

// A change for which there is no memory must not leave a section that looks as if it was still being changed.
func TestListedWithoutMemory(t *testing.T) {
	w, slots := listedWorld(t, 4)
	c := addColumn(t, w, 0, 0)
	for i := range int32(16) {
		_, ok := w.Set(geom.BlockPos{X: i, Y: w.Dim.MinY}, registry.State(i))
		if i < 4 {
			ok = ok && c.SetBiome(i*4, w.Dim.MinY, 0, registry.ID(i))
		}
		if !ok {
			t.Fatal("no memory at the start")
		}
	}
	settled(t, c)
	slots.Reclaim()
	slots.free = [Classes][]Ref{}
	slots.mem = slots.mem[:slots.next*8]
	var few, many [Volume]uint16
	c.Blocks(1).Unpack(few[:])
	few[100], few[200] = 3, 16
	for i := range many {
		many[i] = uint16(i % 20)
	}
	for name, change := range map[string]func() bool{
		"a block": func() bool { _, ok := w.Set(geom.BlockPos{X: 1, Y: w.Dim.MinY + 5}, 16); return ok },
		"few":     func() bool { _, ok := c.Replace(1, &few); return ok },
		"many":    func() bool { _, ok := c.Replace(1, &many); return ok },
		"a biome": func() bool { return c.SetBiome(1, w.Dim.MinY+5, 0, 9) },
		"light":   func() bool { return c.SetLevels(Glow, 1, &Levels{5: 3}) == nil },
	} {
		if change() {
			t.Fatalf("%s: there was memory", name)
		}
		settled(t, c)
	}
}

// Who reads meanwhile waits while a section is being changed, so memory has to be there before that.
func TestListedChangesAreShort(t *testing.T) {
	w, slots := listedWorld(t, 4)
	c := addColumn(t, w, 0, 0)
	asked := 0
	slots.asked = func(Class) {
		asked++
		settled(t, c)
	}
	var cells [Volume]uint16
	for i := range cells {
		cells[i] = uint16(i % 20)
	}
	if _, ok := c.Replace(1, &cells); !ok {
		t.Fatal("no memory")
	}
	must(t, c.SetLevels(Sky, 1, &Levels{5: 3}))
	if asked != 2 {
		t.Fatalf("asked for memory %d times", asked)
	}
	settled(t, c)
}

// Nobody may see many new blocks and then still take an older copy for right. After single writes, and the few of a small Replace, the
// counter follows a moment later.
func TestSeenBeforeHeard(t *testing.T) {
	w, _ := listedWorld(t, 4)
	c := addColumn(t, w, 0, 0)
	heard := 0
	w.Watch(func(_, _, _ int32) {
		if heard++; c.rows[1].content.n.Load()&1 == 0 {
			t.Error("the blocks could be seen before")
		}
	})
	var cells [Volume]uint16
	for i := range cells {
		cells[i] = uint16(i % 20)
	}
	if _, ok := c.Replace(1, &cells); !ok || heard != 1 {
		t.Fatalf("heard of %d changes, %v", heard, ok)
	}
	settled(t, c)
}

// Light that is computed from nothing stays hidden until the end, whatever happens to it until then.
func TestHiddenLight(t *testing.T) {
	w, _ := listedWorld(t, 4)
	c := addColumn(t, w, 0, 0)
	hidden := func(want bool) {
		t.Helper()
		for i := range c.rows {
			if c.rows[i].light.n.Load()&1 != 0 != want {
				t.Fatalf("the light of section %d is hidden: %v", i, !want)
			}
		}
	}
	c.ShowLight()
	hidden(false)
	c.HideLight()
	must(t, c.SetLevels(Glow, 1, &Levels{5: 3}))
	e, err := c.BeginLight(Sky, 2)
	must(t, err)
	c.Levels(Sky, 2)[7] = 9
	c.EndLight(e)
	if e, err = c.BeginLight(Glow, 1); err != nil {
		t.Fatal(err)
	}
	c.CancelLight(e)
	hidden(true)
	if _, ok := w.Set(geom.BlockPos{Y: w.Dim.MinY}, 3); !ok || c.rows[1].content.n.Load()&1 != 0 {
		t.Fatal("the blocks are hidden as well")
	}
	c.ShowLight()
	hidden(false)
	settled(t, c)
	if words := []uint32{c.rows[1].glow, c.rows[2].sky}; slices.Min(words) <= uint32(LightFull) {
		t.Fatalf("the light is listed as %v", words)
	}
}
