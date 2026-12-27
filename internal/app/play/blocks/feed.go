package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// feedFeature grows a feature of the terrain on top of a block. The block itself may name it.
func feedFeature(name string) func(*level, pos, state, Player) bool {
	return func(l *level, p pos, s state, by Player) bool {
		feature := l.kind(s).feature
		if name != "" {
			feature = key.MC(name)
		}
		up := block.Next(p, geom.Up)
		if feature == "" || !l.air(up) {
			return false
		}
		if l.b.env.Flora == nil {
			return true
		}
		if changes, ok := l.b.env.Flora.Grow(l.Level, feature, up, l.b.rand); ok {
			l.fertilized(p, s, by, changes...)
		}
		return true
	}
}

// feedGrass lets grass and flowers sprout around.
func feedGrass(l *level, p pos, s state, by Player) bool {
	up := block.Next(p, geom.Up)
	if !l.air(up) {
		return false
	}
	short, ok := l.b.table.Find("minecraft:short_grass")
	if !ok {
		return false
	}
	r := l.b.rand
	var changes []Change
	planned := map[pos]bool{}
tries:
	for i := range 128 {
		at := up
		for range i / 16 {
			at = block.Add(at, r.Int32N(3)-1, (r.Int32N(3)-1)*r.Int32N(3)/2, r.Int32N(3)-1)
			if l.kind(l.get(block.Next(at, geom.Down))) != l.kind(s) || l.b.table.Any(l.get(at), registry.FullCollision) {
				continue tries
			}
		}
		if there := l.get(at); l.air(at) && !planned[at] && l.inside(at) {
			sprout := short
			if r.IntN(8) == 0 {
				sprout = l.b.flowerFor(r.IntN(len(l.b.meadow) + 1))
			}
			if onGround(l, at, sprout) {
				planned[at] = true
				changes = append(changes, Change{at, sprout})
			}
		} else if l.kind(there) == l.kind(short) && r.IntN(10) == 0 {
			feedTallGrass(l, at, there, nil)
		}
	}
	return l.fertilized(p, s, by, changes...)
}

// flowerFor picks one of the flowers that grow on every meadow.
func (b *Blocks) flowerFor(i int) state {
	if i < len(b.meadow) {
		return b.meadow[i]
	}
	s, _ := b.table.Find("minecraft:short_grass")
	return s
}

// feedNetherrack lets the nylium beside it take over.
func feedNetherrack(l *level, p pos, s state, by Player) bool {
	if l.b.table.Any(l.get(block.Next(p, geom.Up)), registry.SolidRender) {
		return false
	}
	var near []state
	for x := int32(-1); x <= 1; x++ {
		for y := int32(-1); y <= 1; y++ {
			for z := int32(-1); z <= 1; z++ {
				if there := l.get(block.Add(p, x, y, z)); l.kind(there).is(nylium) {
					near = append(near, there)
				}
			}
		}
	}
	return len(near) > 0 && l.fertilized(p, s, by, Change{p, near[l.b.rand.IntN(len(near))]})
}

func feedAzalea(l *level, p pos, s state, by Player) bool {
	if l.chance(0.45) {
		l.growTree(p, s, treesOf(l.b.data.Blocks[l.b.table.Block(s)].Key), by)
	}
	return true
}

// feedTallGrass turns short grass and fern into the kind that is two blocks high.
func feedTallGrass(l *level, p pos, s state, by Player) bool {
	name := key.Key("minecraft:tall_grass")
	if l.b.data.Blocks[l.b.table.Block(s)].Key == "minecraft:fern" {
		name = "minecraft:large_fern"
	}
	next, ok := l.b.table.Find(name)
	up := block.Next(p, geom.Up)
	if !ok || !l.air(up) || !l.inside(up) {
		return false
	}
	t := l.b.table
	return l.fertilized(p, s, by, Change{p, t.With(next, block.Half, block.Lower)}, Change{up, t.With(next, block.Half, block.Upper)})
}

func feedPetals(l *level, p pos, s state, by Player) bool {
	t := l.b.table
	if n := t.Get(s, block.Flowers); n < t.Most(s, block.Flowers) {
		return l.fertilized(p, s, by, Change{p, t.With(s, block.Flowers, n+1)})
	}
	l.b.env.Beings.Pop(l.Level, p, one(l.b.data.Blocks[t.Block(s)].Item))
	return true
}

func feedTallFlower(l *level, p pos, s state, _ Player) bool {
	l.b.env.Beings.Pop(l.Level, p, one(l.b.data.Blocks[l.b.table.Block(s)].Item))
	return true
}

const pitcherTall = 3 // from this age on the crop has an upper half

func shapePitcher(l *level, p pos, s state, side face, beside state) state {
	if l.b.table.Get(s, block.Half) == block.Lower && l.b.table.Get(s, block.Age) < pitcherTall {
		return s
	}
	return shapeTall(l, p, s, side, beside)
}

func idlePitcher(l *level, p pos, s state) bool {
	return l.b.table.Get(s, block.Half) == block.Upper || fullyGrown(l, p, s)
}

func randomPitcher(l *level, p pos, s state) {
	if !idlePitcher(l, p, s) && l.light(p) >= plantLight && l.thrives(p, s) {
		l.growPitcher(p, s)
	}
}

func (l *level) growPitcher(p pos, s state) bool {
	t := l.b.table
	next := l.riper(s, 1)
	up := block.Next(p, geom.Up)
	if t.Get(next, block.Age) >= pitcherTall && !l.air(up) && l.kind(l.get(up)) != l.kind(s) || !l.grow(p, s, next) {
		return false
	}
	if t.Get(next, block.Age) >= pitcherTall {
		l.set(up, t.With(next, block.Half, block.Upper), notify)
	}
	return true
}

func feedPitcher(l *level, p pos, s state, _ Player) bool {
	if l.b.table.Get(s, block.Half) == block.Upper {
		p = block.Next(p, geom.Down)
		s = l.get(p)
	}
	return l.kind(s).is(tall) && !fullyGrown(l, p, s) && l.growPitcher(p, s)
}

func feedMoss(l *level, p pos, s state, by Player) bool {
	for l.kind(l.get(block.Next(p, geom.Down))) == l.kind(s) {
		p = block.Next(p, geom.Down)
		s = l.get(p)
	}
	at := block.Next(p, geom.Down)
	return l.air(at) && l.inside(at) && l.fertilized(p, s, by, Change{at, l.b.table.Put(s, block.Tip, true)})
}

func feedSeagrass(l *level, p pos, s state, by Player) bool {
	next, ok := l.b.table.Find("minecraft:tall_seagrass")
	up := block.Next(p, geom.Up)
	there := l.get(up)
	t := l.b.table
	if !ok || !l.kind(there).is(liquid) || t.Liquid(there) != block.Water || t.Fluid(there).Amount != 8 {
		return false
	}
	return l.fertilized(p, s, by, Change{p, t.With(next, block.Half, block.Lower)}, Change{up, t.With(next, block.Half, block.Upper)})
}

func pickleStands(l *level, p pos, _ state) bool {
	under := l.get(block.Next(p, geom.Down))
	for _, b := range l.b.table.Walls(under) {
		if b.Max.Y >= 1 {
			return true
		}
	}
	return false
}

// feedPickle lets sea pickles spread over a living reef.
func feedPickle(l *level, p pos, s state, by Player) bool {
	t, r := l.b.table, l.b.rand
	onReef := func(at pos) bool { return l.kind(l.get(block.Next(at, geom.Down))).is(reef) }
	if !t.Is(s, block.Waterlogged) || !onReef(p) {
		return false
	}
	changes := []Change{{p, t.With(s, block.Pickles, 4)}}
	for x := int32(-2); x <= 2; x++ {
		for z := int32(-2); z <= 2; z++ {
			if max(x, -x)+max(z, -z) > 2 || x == 0 && z == 0 {
				continue
			}
			at := block.Add(p, x, r.Int32N(3)-1, z)
			if there := l.get(at); r.IntN(6) == 0 && l.b.is(there, l.b.known.water) && t.Fluid(there).Source && onReef(at) {
				changes = append(changes, Change{at, t.Put(t.With(s, block.Pickles, 1+r.IntN(4)), block.Waterlogged, true)})
			}
		}
	}
	return l.fertilized(p, s, by, changes...)
}

// feedDripleaf makes a dripleaf one block higher.
func feedDripleaf(l *level, p pos, s state, by Player) bool {
	t := l.b.table
	for !l.kind(s).is(dripleaf) {
		p = block.Next(p, geom.Up)
		if s = l.get(p); !l.kind(s).is(dripleaf | dripleafStem) {
			return false
		}
	}
	up := block.Next(p, geom.Up)
	there := l.get(up)
	wet := l.kind(there).is(liquid) && t.Liquid(there) == block.Water
	if !l.inside(up) || !l.air(up) && !wet {
		return false
	}
	return l.fertilized(p, s, by, Change{p, t.Copy(s, t.Default(l.kind(s).other))}, Change{up, t.Put(t.With(s, block.Tilt, block.TiltNone), block.Waterlogged, wet)})
}

func shapeBamboo(l *level, _ pos, s state, side face, beside state) state {
	t := l.b.table
	if side == geom.Up && l.kind(beside) == l.kind(s) && t.Get(beside, block.Age) > t.Get(s, block.Age) {
		return t.With(s, block.Age, 1)
	}
	return s
}

func mossCarpetLies(l *level, p pos, s state) bool {
	if l.b.table.Is(s, block.Bottom) {
		return onAnything(l, p, s)
	}
	below := l.get(block.Next(p, geom.Down))
	return l.kind(below) == l.kind(s) && l.b.table.Is(below, block.Bottom)
}

func fullyGrownVine(l *level, _ pos, s state) bool { return l.b.table.Get(s, block.Age) >= maxVineAge }

func placeSoaked(l *level, c *placing, s state) (state, bool) {
	if l.b.table.Has(s, block.Facing) {
		return placeToward(l, c, s)
	}
	return s, true
}

func placedScaffold(l *level, p pos, s, _ state, _ bool) { l.schedule(p, s, 1) }

func railStands(l *level, p pos, s state) bool { return l.holds(p, geom.Down, block.Rigid) }

// silentEvent only shows the event to the players.
func silentEvent(*level, pos, state, uint8, uint8) bool { return true }

func struckButton(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if l.kind(s).wood.byArrow && !l.b.table.Is(s, block.Powered) && l.isArrow(by) {
		l.press(p, s)
	}
}

func insideCactus(l *level, _ pos, _ state, e being) {
	l.b.env.Beings.Hurt(e, "minecraft:cactus", 1, nil)
}

// shapeConcretePowder hardens in water and falls without support.
func shapeConcretePowder(l *level, p pos, s state, side face, beside state) state {
	if next := shapeConcrete(l, p, s, side, beside); next != s {
		return next
	}
	return shapeFalling(l, p, s, side, beside)
}

// tickBrushable lets the dust settle again and the block fall.
func tickBrushable(l *level, p pos, s state) {
	if n := l.b.table.Get(s, block.Dusted); n > 0 {
		l.set(p, l.b.table.With(s, block.Dusted, max(0, n-2)), notify)
		if n > 2 {
			l.schedule(p, l.get(p), 4)
		}
	}
	tickFalling(l, p, l.get(p))
}
