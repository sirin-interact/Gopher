package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
)

func TestCartographyTable(t *testing.T) {
	const paper, glass, blank = "paper", "glass_pane", "map"
	p := newTest(t)
	for _, c := range []struct {
		what  string
		id    int32
		extra string
		maps  bool
		count int32 // of the maps that are made
		next  int32 // number of them
	}{
		{"extends", 0, paper, true, 1, 3}, {"locks", 0, glass, true, 1, 3}, {"copies", 0, blank, true, 2, 0}, {"copies a locked map", 2, blank, true, 2, 2},
		{"extends the largest map", 1, paper, true, 0, 0}, {"extends a locked map", 2, paper, true, 0, 0}, {"locks a locked map", 2, glass, true, 0, 0},
		{"copies an unknown map", 9, blank, true, 0, 0}, {"extends without maps", 0, paper, false, 0, 0}, {"copies without maps", 0, blank, false, 2, 0},
	} {
		a := &atlas{{}, {scale: 4}, {locked: true}}
		w := p.CartographyTable(Station{}, a)
		if !c.maps {
			w = p.CartographyTable(Station{}, nil)
		}
		p.Inv.Clear()
		p.open(w)
		p.put(0, p.chart(c.id).WithCount(2))
		p.put(1, p.of(c.extra, 3))
		for range 100 {
			w.Slots[2].Get()
		}
		if len(*a) != 3 {
			t.Fatalf("%s: looking at the offer made %d maps", c.what, len(*a)-3)
		}
		p.click(2, 0, in.Pickup)
		want, left := item.Stack{}, int32(2)
		if c.count > 0 {
			want, left = p.chart(c.next).WithCount(c.count), 1
		}
		if !item.Equal(p.Window().Carried, want) || p.at(0).Count != left {
			t.Errorf("%s: the cursor has %+v and %d maps are left", c.what, p.Window().Carried, p.at(0).Count)
		}
		if made := (*a)[len(*a)-1]; c.next == 3 && ((made.scale == 1) != (c.extra == paper) || made.locked != (c.extra == glass)) {
			t.Errorf("%s: the new map is %+v", c.what, made)
		}
		p.leave()
	}
	late := &atlas{}
	p.Inv.Clear()
	p.open(p.CartographyTable(Station{}, late))
	p.put(0, p.chart(0))
	p.put(1, p.of(paper, 1))
	p.Sync()
	*late = append(*late, atlas{{}}...)
	p.Sync()
	p.check("a map that was read late")
	if p.shown(2).Empty() {
		t.Error("the offer does not appear once the map is known")
	}
	p.leave()
	a := &atlas{{}}
	p.Inv.Clear()
	p.open(p.CartographyTable(Station{}, a))
	p.put(0, p.chart(0).WithCount(3))
	p.put(1, p.of(paper, 64))
	p.click(2, 0, in.QuickMove)
	if len(*a) != 4 || !p.at(0).Empty() || p.at(1).Count != 61 {
		t.Errorf("a shift-click made %d maps and left %+v", len(*a)-1, p.at(1))
	}
	p.leave()
	itemtest.Tag(p.c.Data, "item", "extendable_maps") // of a version in which no map grows
	p.Inv.Clear()
	p.open(p.CartographyTable(Station{}, a))
	p.put(0, p.chart(0))
	p.put(1, p.of(paper, 1))
	if x := p.Window().Slots[2].Get(); !x.Empty() {
		t.Errorf("a map outside the tag becomes %+v", x)
	}
}

// Whatever else lies in the first slot would be copied as well.
func TestCartographyTableTakesOnlyMaps(t *testing.T) {
	p := newTest(t)
	sword, blank, chart := p.of("netherite_sword", 1), p.of("map", 1), p.chart(0)
	for _, maps := range []Maps{nil, &atlas{{}}} {
		p.Inv.Clear()
		p.open(p.CartographyTable(Station{}, maps))
		hotbar := p.Window().hotbar.First
		p.Inv.Set(0, sword)
		p.Inv.Set(1, blank)
		for i := range 2 {
			p.click(hotbar+i, 0, in.Pickup)
			p.click(i, 0, in.Pickup)
			p.click(hotbar+i, 0, in.Pickup) // back again if it was refused
		}
		p.click(2, 0, in.QuickMove)
		p.leave()
		swords := int32(0)
		for _, x := range p.Inv.All() {
			if x.Item == sword.Item {
				swords += x.Count
			}
		}
		if swords != 1 {
			t.Errorf("one sword became %d", swords)
		}
		p.Inv.Clear()
		p.open(p.CartographyTable(Station{}, maps))
		for i, x := range []item.Stack{sword, blank, chart} {
			p.Inv.Set(i, x)
			p.click(p.Window().hotbar.First+i, 0, in.QuickMove)
		}
		p.expect("a map", 0, chart)
		p.expect("an empty map", 1, blank)
		p.put(0, sword) // as a plugin does
		p.expect("a sword beside an empty map", 2, item.Stack{})
		p.leave()
	}
}

// A plugin can put anything in place of the offer, also a map that nobody knows.
func TestCartographyTableOffersWhatAPluginWants(t *testing.T) {
	p := newTest(t)
	for _, maps := range []Maps{nil, &atlas{{}}} {
		for _, want := range []item.Stack{{}, p.of("stone", 3), p.with(p.chart(9), p.c.Types.MapPostProcessing, extended)} {
			p.Inv.Clear()
			p.open(p.CartographyTable(Station{}, maps))
			p.put(0, p.chart(0))
			p.put(1, p.of("map", 1))
			if !p.Window().Replace(2, want) {
				t.Fatal("the offer cannot be replaced")
			}
			if p.click(2, 0, in.Pickup); !item.Equal(p.Window().Carried, want) {
				t.Errorf("the cursor has %+v, want %+v", p.Window().Carried, want)
			}
			if left := p.at(0).Empty(); left == want.Empty() {
				t.Errorf("the offer %+v used up the map: %v", want, left)
			}
			p.leave()
		}
	}
}
