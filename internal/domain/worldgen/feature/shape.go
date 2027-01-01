package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// forms are the blocks that change with their neighbours.
type forms struct {
	fences, wooden, gates, walls, panes, stairs, snowy, snow, doors *Set
	aloof                                                           *Set // what fences and the like never reach out to
	post                                                            *Set // what a wall has a post below
	some                                                            *Set // all blocks that have a form
	vines                                                           *Set
	pods                                                            *Set // cocoa
	sunken                                                          *Set // tall seagrass
	tall                                                            *Set // the lower halves of plants of two blocks
}

func (f *Facts) learnForms() {
	k := &f.forms
	k.fences, k.gates, k.walls = f.Classes("FenceBlock"), f.Classes("FenceGateBlock"), f.Classes("WallBlock")
	k.panes = f.Classes("IronBarsBlock", "StainedGlassPaneBlock", "WeatheringCopperBarsBlock")
	k.stairs = f.Classes("StairBlock", "WeatheringCopperStairBlock")
	k.snowy = f.Classes("GrassBlock", "MyceliumBlock", "SnowyBlock", "SnowyDirtBlock")
	k.doors = f.Classes("DoorBlock", "WeatheringCopperDoorBlock")
	k.vines = f.Classes("VineBlock")
	k.pods = f.Classes("CocoaBlock")
	k.sunken = f.Classes("TallSeagrassBlock")
	k.tall = f.empty()
	for b, double := range f.Data.States {
		switch f.Data.Blocks[double.Block].Class {
		case "DoublePlantBlock", "TallFlowerBlock", "SmallDripleafBlock", "TallSeagrassBlock":
			if f.Table.Get(registry.State(b), block.Half) == block.Lower {
				k.tall.words[b>>6] |= 1 << (b & 63)
			}
		}
	}
	k.tall = f.one(k.tall)
	k.wooden, k.snow, k.post = f.Tag("minecraft:wooden_fences"), f.Tag("minecraft:snow"), f.Tag("minecraft:wall_post_override")
	or := func(a, b uint64) uint64 { return a | b }
	k.aloof = f.merge(f.Tag("minecraft:leaves"), f.Classes("ShulkerBoxBlock", "CarvedPumpkinBlock", "EquipableCarvedPumpkinBlock", "PumpkinBlock", "BarrierBlock"), or)
	if melon := f.Data.ID(blocks, "minecraft:melon"); melon != registry.None {
		k.aloof = f.merge(k.aloof, f.Blocks([]registry.ID{melon}), or)
	}
	if lantern := f.Data.ID(blocks, "minecraft:jack_o_lantern"); lantern != registry.None {
		k.aloof = f.merge(k.aloof, f.Blocks([]registry.ID{lantern}), or)
	}
	k.some = f.Blocks(nil)
	for _, s := range []*Set{k.fences, k.walls, k.panes, k.stairs, k.snowy, k.doors, k.tall} {
		k.some = f.merge(k.some, s, or)
	}
}

// joins reports whether fences, panes and walls reach out to a neighbour that offers a full side.
func (f *Facts) joins(beside State, side geom.Face) bool {
	return f.Table.Sturdy(registry.State(beside), block.Opposite(side), block.Full) && !f.forms.aloof.Has(beside)
}

func (f *Facts) reaches(s, beside State, side geom.Face) bool {
	k := &f.forms
	across := k.gates.Has(beside) && block.AxisOf(f.Table.Facing(registry.State(beside))) != block.AxisOf(side)
	switch {
	case k.fences.Has(s):
		return k.fences.Has(beside) && k.wooden.Has(s) == k.wooden.Has(beside) || across || f.joins(beside, side)
	case k.walls.Has(s):
		return across || k.walls.Has(beside) || k.panes.Has(beside) || f.joins(beside, side)
	}
	return k.walls.Has(beside) || k.panes.Has(beside) || f.joins(beside, side)
}

// without returns what is left when a block goes: the water that it stood in, or air.
func (a *Area) without(s State) State {
	if f := a.Fluid(s); f.Amount > 0 {
		return State(f.Block)
	}
	return a.Air
}

// FitSide returns the form of a block after something at one of its sides has changed.
func (a *Area) FitSide(s State, x, y, z int32, side geom.Face) State {
	if n := a.needs[a.Block(s)]; n != nil && !n(a, s, x, y, z) {
		if a.forms.sunken.Has(s) {
			return a.Air // four of four whose lower half a root of a mangrove took left a hole in the water (swamps of 26.3, src/measure/old_trace.py of the oracle)
		}
		return a.without(s)
	}
	k := &a.forms
	if !k.some.Has(s) {
		return s
	}
	t, r := a.Table, registry.State(s)
	switch {
	case k.snowy.Has(s):
		if side == geom.Up {
			r = t.Put(r, block.Snowy, k.snow.Has(a.Get(x, y+1, z)))
		}
	case k.doors.Has(s):
		half, other := t.Get(r, block.Half), geom.Up
		if half == block.Upper {
			other = geom.Down
		}
		if side == other {
			o := a.near(x, y, z, side)
			if !k.doors.Has(o) || a.get(o, block.Half) == half {
				return a.Air
			}
			r = t.With(registry.State(o), block.Half, half)
		}
	case k.tall.Has(s): // a tree that takes the upper half takes the lower one too (7 of 7 kinds, pale_hold.py)
		if side == geom.Up {
			if o := a.Get(x, y+1, z); a.Block(o) != a.Block(s) || k.tall.Has(o) {
				return a.without(s)
			}
		}
	case k.stairs.Has(s):
		if block.Horizontal(side) {
			r = t.With(r, block.Shape, a.corner(s, x, y, z))
		}
	case k.walls.Has(s):
		if side != geom.Down {
			r = a.wall(r, x, y, z)
		}
	case block.Horizontal(side):
		r = t.Put(r, block.SideProperty(side), a.reaches(s, a.near(x, y, z, side), side))
	}
	return State(r)
}

// Fit gives a block the form that its neighbours ask for.
func (a *Area) Fit(x, y, z int32) {
	before := a.Get(x, y, z)
	if !a.forms.some.Has(before) && a.needs[a.Block(before)] == nil {
		return
	}
	s := before
	for _, side := range [6]geom.Face{geom.West, geom.East, geom.North, geom.South, geom.Down, geom.Up} {
		s = a.FitSide(s, x, y, z, side)
	}
	if s != before {
		a.Set(x, y, z, s)
	}
}

// corner finds the form of stairs from the stairs in front of and behind them.
func (a *Area) corner(s State, x, y, z int32) int {
	t, stairs := a.Table, a.forms.stairs
	way, half := a.facing(s), a.get(s, block.Half)
	turned := func(side geom.Face) (geom.Face, bool) {
		o := a.near(x, y, z, side)
		if !stairs.Has(o) || a.get(o, block.Half) != half || block.AxisOf(a.facing(o)) == block.AxisOf(way) {
			return 0, false
		}
		return t.Facing(registry.State(o)), true
	}
	open := func(side geom.Face) bool {
		o := a.near(x, y, z, side)
		return !stairs.Has(o) || a.facing(o) != way || a.get(o, block.Half) != half
	}
	if to, ok := turned(way); ok && open(block.Opposite(to)) {
		if to == block.Left(way) {
			return block.StairOuterLeft
		}
		return block.StairOuterRight
	}
	if to, ok := turned(block.Opposite(way)); ok && open(to) {
		if to == block.Left(way) {
			return block.StairInnerLeft
		}
		return block.StairInnerRight
	}
	return block.StairStraight
}

var (
	wallArms = [6]block.Rect{
		geom.North: {A0: 7. / 16, B0: 0, A1: 9. / 16, B1: 9. / 16}, geom.South: {A0: 7. / 16, B0: 7. / 16, A1: 9. / 16, B1: 1},
		geom.West: {A0: 0, B0: 7. / 16, A1: 9. / 16, B1: 9. / 16}, geom.East: {A0: 7. / 16, B0: 7. / 16, A1: 1, B1: 9. / 16},
	}
	wallMiddle = block.Rect{A0: 7. / 16, B0: 7. / 16, A1: 9. / 16, B1: 9. / 16}
)

func (a *Area) wall(s registry.State, x, y, z int32) registry.State {
	t, up := a.Table, a.Get(x, y+1, z)
	lid := t.Walls(registry.State(up))
	for _, d := range block.Sides {
		height := block.WallNone
		if a.reaches(State(s), a.near(x, y, z, d), d) {
			height = block.WallLow
			if block.Covers(wallArms[d], geom.Down, lid, nil) {
				height = block.WallTall
			}
		}
		s = t.With(s, block.SideProperty(d), height)
	}
	north, south, west, east := t.Get(s, block.North), t.Get(s, block.South), t.Get(s, block.West), t.Get(s, block.East)
	post := false
	switch {
	case a.forms.walls.Has(up) && t.Is(registry.State(up), block.Up), (north == 0) != (south == 0), (west == 0) != (east == 0), north+south+west+east == 0:
		post = true
	case north == block.WallTall && south == block.WallTall, west == block.WallTall && east == block.WallTall:
	default:
		post = a.forms.post.Has(up) || block.Covers(wallMiddle, geom.Down, lid, nil)
	}
	return t.Put(s, block.Up, post)
}
