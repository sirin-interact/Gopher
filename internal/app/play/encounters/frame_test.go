package encounters

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
)

// blocksOf returns the skulls and the base of a frame.
func (f *frame) blocksOf() []geom.BlockPos {
	return slices.Concat(f.heads[:], f.base[:], []geom.BlockPos{f.foot})
}

// buildFrame puts up a frame without any effect. base is used by turns.
func (b *lab) buildFrame(f *frame, base ...string) {
	b.t.Helper()
	for i, p := range f.blocksOf() {
		what := base[i%len(base)]
		if i < len(f.heads) {
			what = [...]string{"wither_skeleton_skull[rotation=3]", "wither_skeleton_wall_skull[facing=east]", "wither_skeleton_skull"}[i]
		}
		b.set(p.X, p.Y, p.Z, what)
	}
}

func (b *lab) clearedFrame(f *frame) bool {
	return !slices.ContainsFunc(f.blocksOf(), func(p geom.BlockPos) bool { return !b.s.air(b.land, p) })
}

// standingFrame returns the frame that everybody builds, with its foot on the ground and its row along x.
func standingFrame(x, z int32) *frame {
	for _, f := range framesAt(pos(x, ground0+2, z)) {
		if f.foot == pos(x, ground0, z) && f.yaw == 90 {
			return &f
		}
	}
	return nil
}

func TestShapesOfFrames(t *testing.T) {
	at := pos(5, 80, -7)
	way := func(a, b geom.BlockPos) geom.BlockPos { return pos(b.X-a.X, b.Y-a.Y, b.Z-a.Z) }
	unit := func(d geom.BlockPos) bool { return d.X*d.X+d.Y*d.Y+d.Z*d.Z == 1 }
	seen, shapes := map[frame]bool{}, map[[2]geom.BlockPos]bool{}
	for _, f := range framesAt(at) {
		row, down := way(f.heads[0], f.heads[1]), way(f.heads[1], f.base[1])
		if !slices.Contains(f.heads[:], at) || !unit(row) || !unit(down) || row.X*down.X+row.Y*down.Y+row.Z*down.Z != 0 {
			t.Errorf("a row along %v and a foot to %v", row, down)
		}
		if way(f.heads[1], f.heads[2]) != row || way(f.base[1], f.foot) != down || (f.yaw == 0) != (row.Z != 0) {
			t.Errorf("no T: %+v", f)
		}
		for i := range f.heads {
			below := [...]geom.BlockPos{f.air[0], f.foot, f.air[1]}[i]
			if way(f.heads[i], f.base[i]) != down || way(f.base[i], below) != down {
				t.Errorf("column %d of %+v", i, f)
			}
		}
		seen[f], shapes[[2]geom.BlockPos{row, down}] = true, true
	}
	if len(seen) != 36 || len(shapes) != 12 {
		t.Errorf("%d frames of %d shapes", len(seen), len(shapes))
	}
}

func TestFramesBecomeWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.join("Anna", at(0.5, 64, 9.5))
		last := pos(0, 90, 0)
		for _, base := range [][]string{{"soul_sand"}, {"soul_soil"}, {"soul_sand", "soul_soil"}} {
			for _, f := range framesAt(last) {
				b.buildFrame(&f, base...)
				b.deeds, b.news = nil, nil
				b.pass(1)
				if b.clearedFrame(&f) || len(b.all("wither")) != 0 {
					b.t.Fatalf("nobody has put a skull on %+v", f)
				}
				b.land.placed = append(b.land.placed, last)
				b.pass(1)
				list := b.all("wither")
				if len(list) != 1 || !b.clearedFrame(&f) || len(b.all("item")) != 0 {
					b.t.Fatalf("%d withers from %+v, whole: %t, items: %d", len(list), f, !b.clearedFrame(&f), len(b.all("item")))
				}
				e := list[0]
				if want := at(float64(f.foot.X)+0.5, float64(f.foot.Y)+0.55, float64(f.foot.Z)+0.5); e.Body.Pos != want || e.Body.Rot.Yaw != f.yaw {
					b.t.Errorf("it is at %v and looks to %v", e.Body.Pos, e.Body.Rot)
				}
				if x := entities.LivingOf(e); x.Health != 100 || witherChargeLeft(e) != witherCharge-1 {
					b.t.Errorf("it has %v health and charges for %d ticks", x.Health, witherChargeLeft(e))
				}
				broken := b.events(b.s.known.blockBreaks)
				var where []geom.BlockPos
				var air []geom.BlockPos
				for _, n := range broken {
					x := n.message.(*out.WorldEvent)
					if where = append(where, x.Pos); x.Data == int32(block.Air) {
						air = append(air, x.Pos)
					}
				}
				columns := [][]geom.BlockPos{{f.heads[0], f.base[0], f.air[0]}, {f.heads[1], f.base[1], f.foot}, {f.heads[2], f.base[2], f.air[1]}}
				if f.heads[0] != last {
					slices.Reverse(columns)
					slices.Reverse(air)
				}
				if !slices.Equal(where, slices.Concat(columns...)) || !slices.Equal(air, f.air[:]) {
					b.t.Errorf("%+v breaks at %v, air at %v", f, where, air)
				}
				if !slices.Equal(b.deeds, []string{"Anna minecraft:summoned_entity"}) {
					b.t.Errorf("deeds %v", b.deeds)
				}
				b.ents.Erase(e, entities.Erased)
			}
		}
		if n := b.ears.count("Constructing wither 9"); n != 3*36 {
			b.t.Errorf("asked %d times about what is built", n)
		}
		if n := b.ears.count("Spawning wither BUILD_WITHER"); n != 3*36 {
			b.t.Errorf("asked %d times", n)
		}
	})
}

func TestSkullsThatPlayersPutDown(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 2.5))
		p.Mode = entities.Creative
		b.holding(p, "wither_skeleton_skull", 9)
		for i := range 3 {
			f := standingFrame(0, 0)
			b.buildFrame(f, "soul_sand")
			gap, below := f.heads[i], f.base[i]
			b.set(gap.X, gap.Y, gap.Z, "air")
			if b.use(p, below, geom.Up); !b.s.isSkull(b.land.stateAt(gap)) {
				b.t.Fatalf("no skull at %v", gap)
			}
			b.pass(1)
			list := b.all("wither")
			if len(list) != 1 || !b.clearedFrame(f) {
				b.t.Fatalf("%d withers after skull %d", len(list), i)
			}
			b.ents.Erase(list[0], entities.Erased)
		}

		// One that lies on the ground, with a skull at the side of its base.
		b.set(0, 65, -1, "soul_sand")
		b.set(-1, 65, -1, "soul_sand")
		b.set(1, 65, -1, "soul_sand")
		b.set(0, 65, -2, "soul_soil")
		b.set(-1, 65, 0, "wither_skeleton_wall_skull[facing=south]")
		b.set(1, 65, 0, "wither_skeleton_skull")
		b.use(p, pos(0, 65, -1), geom.South)
		if b.pass(1); len(b.all("wither")) != 1 {
			b.t.Errorf("%d withers from a frame that lies, %s in its middle", len(b.all("wither")), b.name(0, 65, 0))
		}
	})
}

func TestWhatIsNoFrame(t *testing.T) {
	eachVersion(t, func(b *lab) {
		f := standingFrame(0, 0)
		last := f.heads[2]
		nothing := func(what string) {
			b.t.Helper()
			before := f.blocksOf()
			var states []string
			for _, p := range before {
				states = append(states, b.name(p.X, p.Y, p.Z))
			}
			b.land.placed = append(b.land.placed, last)
			b.pass(2)
			for i, p := range before {
				if b.name(p.X, p.Y, p.Z) != states[i] {
					b.t.Errorf("%s: a block is gone", what)
				}
			}
			if len(b.all("wither")) != 0 || b.ears.count("Spawning wither") != 0 {
				b.t.Fatalf("%s: a wither", what)
			}
		}
		for i, p := range f.blocksOf() {
			for _, other := range []string{"air", "creeper_head", "sand", "skeleton_skull"} {
				b.buildFrame(f, "soul_sand")
				b.set(p.X, p.Y, p.Z, other)
				nothing([...]string{"skull", "skull", "skull", "base", "base", "base", "foot"}[i] + " of " + other)
			}
		}
		b.buildFrame(f, "soul_sand")
		for _, p := range f.air {
			for _, other := range []string{"stone", "water", "torch"} {
				b.set(p.X, p.Y, p.Z, other)
				nothing(other + " beside the foot")
			}
			b.set(p.X, p.Y, p.Z, "air")
		}
		b.difficulty = peaceful
		nothing("peaceful")
		b.difficulty = easy

		p := b.join("Anna", at(3.5, 64, 2.5))
		b.holding(p, "soul_sand", 1)
		b.set(1, 65, 0, "air")
		b.set(2, 65, 0, "stone")
		if b.use(p, pos(2, 65, 0), geom.West); b.name(1, 65, 0) != "soul_sand" {
			b.t.Error("no base")
		}
		if b.pass(2); len(b.all("wither")) != 0 {
			b.t.Error("the base comes last, and there is a wither")
		}
	})
}

func TestNobodyWantsAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		f := standingFrame(0, 0)
		build := func() {
			b.buildFrame(f, "soul_soil")
			b.deeds = nil
			b.land.placed = append(b.land.placed, f.heads[0])
			b.pass(2)
		}
		b.join("Anna", at(3.5, 64, 2.5))
		b.ears.refuse = only("Spawning wither")
		if build(); len(b.all("wither")) != 0 || !b.s.wholeFrame(b.land, f, f.heads[0]) || len(b.deeds) != 0 {
			b.t.Error("a refused wither takes its frame")
		}
		b.ears.refuse = nil
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Spawning wither BUILD_WITHER" {
				e.Removed = entity.Discarded
			}
		}
		if build(); len(b.all("wither")) != 0 || !b.s.wholeFrame(b.land, f, f.heads[0]) || len(b.deeds) != 0 {
			b.t.Error("a removed wither takes its frame")
		}
		for i, p := range f.blocksOf() {
			b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
				if call == "Spawning wither BUILD_WITHER" {
					b.set(p.X, p.Y, p.Z, "air")
				}
			}
			if build(); len(b.all("wither")) != 0 || len(b.deeds) != 0 {
				b.t.Errorf("a wither although block %d is gone", i)
			}
			for j, q := range f.blocksOf() {
				if (b.name(q.X, q.Y, q.Z) == "air") != (i == j) {
					b.t.Errorf("block %d is taken, %d is %s", i, j, b.name(q.X, q.Y, q.Z))
				}
			}
		}
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			if call == "Spawning wither BUILD_WITHER" {
				b.leave(b.people["Anna"])
			}
		}
		if build(); len(b.all("wither")) != 1 || len(b.deeds) != 0 {
			b.t.Errorf("%d withers, and %v by a player who has left", len(b.all("wither")), b.deeds)
		}
	})
}

func TestWhatHangsOnAFrame(t *testing.T) {
	eachVersion(t, func(b *lab) {
		f := standingFrame(0, 0)
		b.buildFrame(f, "soul_sand")
		b.set(0, 65, 1, "wall_torch[facing=south]")
		b.land.placed = append(b.land.placed, f.heads[0])
		if b.pass(3); b.name(0, 65, 1) != "air" || b.lying("torch") != 1 || len(b.all("item")) != 1 {
			b.t.Errorf("a torch without a wall is %s, %d of %d items", b.name(0, 65, 1), b.lying("torch"), len(b.all("item")))
		}
	})
}

func TestTwoSkullsInATick(t *testing.T) {
	eachVersion(t, func(b *lab) {
		f := standingFrame(0, 0)
		b.buildFrame(f, "soul_sand")
		b.land.placed = append(b.land.placed, f.heads[:]...)
		if b.pass(1); len(b.all("wither")) != 1 {
			b.t.Errorf("%d withers", len(b.all("wither")))
		}
	})
}

func TestWhoBuiltAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		f := standingFrame(0, 0)
		// The wither is 0.9 wide and a player 0.6.
		for name, x := range map[string]float64{"Anna": 0.5 + 51.2, "Bert": 0.5 - 50.7, "Cora": 0.5} {
			b.join(name, at(x, 64, 0.5))
		}
		b.carry(b.people["Cora"], b.in(nether), at(0.5, 64, 0.5))
		b.happened = func(f feat.Feat) {
			if !b.s.here(b.land, f.Entity) || f.Entity.Type != b.s.known.wither {
				b.t.Errorf("a deed about %+v", f)
			}
		}
		b.buildFrame(f, "soul_sand")
		b.land.placed = append(b.land.placed, f.heads[1])
		if b.pass(1); !slices.Equal(b.deeds, []string{"Bert minecraft:summoned_entity"}) {
			b.t.Errorf("%v", b.deeds)
		}

		b.join("Dora", at(9.5, 64, 0.5))
		b.happened = func(f feat.Feat) { b.ents.Erase(f.Entity, entities.Erased) }
		b.buildFrame(f, "soul_sand")
		b.land.placed, b.deeds = append(b.land.placed, f.heads[1]), nil
		if b.pass(1); len(b.deeds) != 1 {
			b.t.Errorf("%v, but the first of them has removed the wither", b.deeds)
		}
	})
}

func TestDispensersCompleteWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		dispense := func(at geom.BlockPos, way geom.Face) bool {
			from := block.Next(at, block.Opposite(way))
			return b.s.DispenseSkull(blocks.Place{Level: b.land.Level, Pos: from}, way)
		}
		for i := range 3 {
			f := standingFrame(0, 0)
			b.buildFrame(f, "soul_sand")
			gap := f.heads[i]
			b.set(gap.X, gap.Y, gap.Z, "air")
			for _, what := range []string{"water", "stone", "short_grass"} {
				b.set(gap.X, gap.Y, gap.Z, what)
				if dispense(gap, geom.Down) || b.name(gap.X, gap.Y, gap.Z) != what {
					b.t.Errorf("a skull into %s", what)
				}
			}
			b.set(gap.X, gap.Y, gap.Z, "air")
			b.difficulty = peaceful
			if dispense(gap, geom.Down) {
				b.t.Error("a skull in peaceful")
			}
			b.difficulty = normal
			if !dispense(gap, geom.Down) || !b.s.isSkull(b.land.stateAt(gap)) {
				b.t.Fatalf("no skull at %v", gap)
			}
			b.pass(1)
			list := b.all("wither")
			if len(list) != 1 || !b.clearedFrame(f) {
				b.t.Fatalf("%d withers", len(list))
			}
			b.ents.Erase(list[0], entities.Erased)
		}
		if dispense(pos(0, 66, 0), geom.East) || b.name(0, 66, 0) != "air" {
			b.t.Error("a skull without a frame")
		}

		low := b.land.Dim.MinY
		for y, want := range map[int32]bool{low + 1: false, low + 2: true} {
			at := pos(40, y, 0)
			var f frame
			for _, x := range framesAt(at) {
				if x.heads[1] == at && x.base[1] == pos(40, y+1, 0) && x.yaw == 90 {
					f = x
				}
			}
			b.buildFrame(&f, "soul_sand")
			b.set(at.X, at.Y, at.Z, "air")
			if got := dispense(at, geom.East); got != want {
				b.t.Errorf("%d above the bottom: %t", y-low, got)
			}
		}
		unknown := *b.land.Level
		if b.s.DispenseSkull(blocks.Place{Level: &unknown, Pos: pos(0, 66, 0)}, geom.Up) {
			b.t.Error("a skull in a level that nobody knows")
		}
	})
}

// TestFromFrameToStar is the whole fight, with a restart or a crash between its parts.
func TestFromFrameToStar(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Hurting player")
		p := b.join("Anna", at(0.5, 64, 2.5))
		b.holding(p, "wither_skeleton_skull", 1)
		f := standingFrame(0, 0)
		b.buildFrame(f, "soul_sand", "soul_soil")
		b.set(f.heads[1].X, f.heads[1].Y, f.heads[1].Z, "air")
		b.use(p, f.base[1], geom.Up)
		b.pass(100)
		b.restart()
		b.until("it has begun", 121, func() bool { return b.ears.count("Exploding wither") == 1 })

		// The server crashes, and its files are from before that.
		again := func(old *disk) {
			b.boot(old)
			p = b.people["Anna"]
		}
		fight := func(until float32) {
			for i := 0; b.witherHealth() > until && b.ears.count("Dying wither") == 0; i++ {
				if i == 1000 {
					b.t.Fatalf("it still has %v health", b.witherHealth())
				}
				b.hit(p, b.theWither(), 12)
				b.pass(10)
			}
		}
		old := b.save()
		fight(200)
		again(old)
		if b.pass(1); b.witherHealth() < 295 || witherChargeLeft(b.theWither()) != 0 {
			b.t.Errorf("after a crash it has %v health and charges for %d ticks", b.witherHealth(), witherChargeLeft(b.theWither()))
		}
		fight(150)
		b.leave(p)
		b.pass(40)
		b.restart()
		p = b.join("Anna", at(3.5, 64, 2.5))
		b.pass(2)
		if x := b.theWither(); !b.s.witherArmored(x) || len(b.bars(p)) != 1 {
			b.t.Errorf("after a restart it has %v health, bars: %d", b.witherHealth(), len(b.bars(p)))
		}
		fight(0)
		b.restart()
		b.pass(100)
		p = b.people["Anna"]
		stars := b.lying("nether_star")
		for i := range inventory.PlayerSize {
			if st := p.Inventory.Get(i); st.Item == b.s.known.star {
				stars += st.Count
			}
		}
		if len(b.all("wither")) != 0 || stars != 1 || b.ears.count("Dying wither") != 1 || len(b.bars(p)) != 0 {
			b.t.Errorf("in the end: %d withers, %d stars, %d deaths, %d bars", len(b.all("wither")), stars, b.ears.count("Dying wither"), len(b.bars(p)))
		}
	})
}
