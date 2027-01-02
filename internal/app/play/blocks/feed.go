package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// feedFeature grows a feature of the terrain on top of a block, which names it itself.
func feedFeature(l *level, p pos, s state, by Player) bool {
	return l.feedWith(p, s, by, l.kind(s).feature)
}

// feedWith grows some features on top of a block. It reports false when none of them is known.
func (l *level) feedWith(p pos, s state, by Player, features ...key.Key) bool {
	up := block.Next(p, geom.Up)
	if !l.air(up) || l.b.env.Flora == nil {
		return false
	}
	var changes []Change
	known, planned := false, map[pos]state{}
	for _, feature := range features {
		if !l.b.env.Flora.Knows(feature) {
			continue
		}
		known = true
		grown, _ := l.b.env.Flora.Grow(l.Level, feature, up, l.b.rand)
		for _, c := range grown {
			if _, taken := planned[c.Pos]; !taken && l.sprouts(c, planned) {
				planned[c.Pos] = c.State
				changes = append(changes, c)
			}
		}
	}
	if len(changes) == 0 {
		return known
	}
	changes = l.climbing(changes, planned)
	if !l.fertilized(p, s, by, changes...) {
		return false
	}
	for _, c := range changes {
		if now := l.get(c.Pos); l.kind(now) == l.kind(c.State) && l.isMossCarpet(now) {
			l.set(c.Pos, l.draped(c.Pos, now, true), notify)
		}
	}
	return true
}

// climbing adds the upper parts of the moss carpets among some changes, each right after its lower one.
func (l *level) climbing(changes []Change, planned map[pos]state) []Change {
	all := make([]Change, 0, len(changes))
	for _, c := range changes {
		if !l.isMossCarpet(c.State) {
			all = append(all, c)
			continue
		}
		c.State = l.draped(c.Pos, c.State, true)
		if _, taken := planned[block.Next(c.Pos, geom.Up)]; !taken {
			if top, ok := l.drape(c.Pos, c.State, l.halfOfThem); ok {
				for _, side := range block.Sides {
					if name := block.SideProperty(side); l.b.table.Get(top.State, name) != block.WallNone {
						c.State = l.b.table.With(c.State, name, block.WallTall)
					}
				}
				all = append(all, c, top)
				continue
			}
		}
		all = append(all, c)
	}
	return all
}

// sprouts reports whether a planned plant finds the ground it needs. What is planned below it has been chosen for it.
func (l *level) sprouts(c Change, planned map[pos]state) bool {
	stands := l.kind(c.State).stands
	if _, sown := planned[block.Next(c.Pos, geom.Down)]; stands == nil || sown || l.b.table.Get(c.State, block.Half) == block.Upper {
		return true
	}
	return stands(l, c.Pos, c.State)
}

// feedNylium lets the plants of a nether forest sprout.
func feedNylium(l *level, p pos, s state, by Player) bool {
	const whole = "minecraft:nylium_bonemeal"
	if !l.reachable(block.Next(p, geom.Up)) {
		return false
	}
	if l.b.env.Flora != nil && l.b.env.Flora.Knows(whole) {
		return l.feedWith(p, s, by, whole)
	}
	if l.b.data.Blocks[l.b.table.Block(s)].Key != "minecraft:warped_nylium" {
		return l.feedWith(p, s, by, "minecraft:crimson_forest_vegetation_bonemeal")
	}
	features := []key.Key{"minecraft:warped_forest_vegetation_bonemeal", "minecraft:nether_sprouts_bonemeal"}
	if l.oneIn(8) {
		features = append(features, "minecraft:twisting_vines_bonemeal")
	}
	return l.feedWith(p, s, by, features...)
}

// feedGrass lets grass and flowers sprout around.
func feedGrass(l *level, p pos, s state, by Player) bool {
	up := block.Next(p, geom.Up)
	if !l.air(up) || !l.reachable(up) {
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
				if sprout, ok = l.flowerFor(at); !ok {
					continue
				}
			}
			if !l.fitsGround(at, sprout) {
				continue
			}
			if up := block.Next(at, geom.Up); l.b.table.Has(sprout, block.Half) {
				if !l.air(up) || planned[up] || !l.inside(up) {
					continue
				}
				planned[up] = true
				changes = append(changes, Change{up, l.b.table.With(sprout, block.Half, block.Upper)})
				sprout = l.b.table.With(sprout, block.Half, block.Lower)
			}
			planned[at] = true
			changes = append(changes, Change{at, sprout})
		} else if l.kind(there) == l.kind(short) && r.IntN(10) == 0 && !planned[at] && !planned[block.Next(at, geom.Up)] {
			for _, c := range l.tallGrass(at, there) {
				planned[c.Pos] = true
				changes = append(changes, c)
			}
		}
	}
	return l.fertilized(p, s, by, changes...)
}

// flowerFor picks a flower of the biome.
func (l *level) flowerFor(at pos) (state, bool) {
	if l.b.env.Flora != nil {
		return l.b.env.Flora.Flower(l.Level, at, l.b.rand)
	}
	if len(l.b.meadow) == 0 {
		return block.Air, false
	}
	return l.b.meadow[l.b.rand.IntN(len(l.b.meadow))], true
}

func (l *level) fitsGround(at pos, s state) bool {
	stands := l.kind(s).stands
	return stands == nil || stands(l, at, s)
}

const waterTries = 128

// feedWater lets seagrass grow on the ground of a lake or sea, and corals too where it is warm. side is the one of a block that was clicked, or no
// face at all.
func (l *level) feedWater(p pos, side face, by Player) bool {
	t, r := l.b.table, l.b.rand
	calm := func(at pos) bool {
		s := l.get(at)
		return l.b.is(s, l.b.known.water) && t.Fluid(s).Amount == 8
	}
	grass, ok := t.Find("minecraft:seagrass")
	if !ok || !calm(p) {
		return false
	}
	var changes []Change
	planned := map[pos]bool{}
tries:
	for i := range waterTries {
		at := p
		for range i / 16 {
			at = block.Add(at, r.Int32N(3)-1, (r.Int32N(3)-1)*r.Int32N(3)/2, r.Int32N(3)-1)
			if t.Any(l.get(at), registry.FullCollision) {
				continue tries
			}
		}
		sprout := grass
		if l.reefs(at) {
			if i == 0 && side <= geom.East && block.Horizontal(side) {
				sprout = l.oneOf("minecraft:wall_corals", grass)
				if t.Has(sprout, block.Facing) {
					sprout = t.Turn(sprout, side)
				}
			} else if r.IntN(4) == 0 {
				sprout = l.oneOf("minecraft:underwater_bonemeals", grass)
			}
		}
		if t.Has(sprout, block.Facing) {
			for k := 0; k < 4 && !l.fitsGround(at, sprout); k++ {
				sprout = t.Turn(sprout, block.Sides[r.IntN(4)])
			}
		}
		switch there := l.get(at); {
		case planned[at] || !l.inside(at) || !l.fitsGround(at, sprout):
		case calm(at):
			planned[at] = true
			changes = append(changes, Change{at, t.Put(sprout, block.Waterlogged, true)})
		case l.b.is(there, grass) && r.IntN(10) == 0 && !planned[block.Next(at, geom.Up)]:
			for _, c := range l.tallSeagrass(at, there) {
				planned[c.Pos] = true
				changes = append(changes, c)
			}
		}
	}
	return l.fertilized(p, l.get(p), by, changes...)
}

// reefs reports whether corals grow in the biome of a place.
func (l *level) reefs(at pos) bool {
	c := l.world.Column(at.Chunk())
	return c != nil && l.inside(at) && l.b.data.Tagged("minecraft:worldgen/biome", "minecraft:produces_corals_from_bonemeal", c.Biome(at.X, at.Y, at.Z))
}

// oneOf returns a block with a tag.
func (l *level) oneOf(tag key.Key, fallback state) state {
	ids := l.b.data.TagsOf("minecraft:block")[tag]
	if len(ids) == 0 {
		return fallback
	}
	return l.b.table.Default(ids[l.b.rand.IntN(len(ids))])
}

// feedNetherrack lets the nylium beside it take over, where nothing above takes away any light.
func feedNetherrack(l *level, p pos, s state, by Player) bool {
	if l.b.table.Info(l.get(block.Next(p, geom.Up))).Dampening > 0 {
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
	return l.roomForTree(p, s) && (!l.chance(0.45) || l.growAnyTree(p, s, by) != refused)
}

func feedTallGrass(l *level, p pos, s state, by Player) bool {
	if !l.fitsGround(p, s) {
		return false
	}
	changes := l.tallGrass(p, s)
	return changes != nil && l.fertilized(p, s, by, changes...)
}

// tallGrass turns short grass and fern into the kind that is two blocks high. It returns nil without room.
func (l *level) tallGrass(p pos, s state) []Change {
	name := key.Key("minecraft:tall_grass")
	if l.b.data.Blocks[l.b.table.Block(s)].Key == "minecraft:fern" {
		name = "minecraft:large_fern"
	}
	next, ok := l.b.table.Find(name)
	up := block.Next(p, geom.Up)
	if !ok || !l.air(up) || !l.reachable(up) {
		return nil
	}
	return l.bothHalves(p, next)
}

func (l *level) bothHalves(p pos, s state) []Change {
	t := l.b.table
	return []Change{{p, t.With(s, block.Half, block.Lower)}, {block.Next(p, geom.Up), t.With(s, block.Half, block.Upper)}}
}

func feedPetals(l *level, p pos, s state, by Player) bool {
	t := l.b.table
	if n := t.Get(s, block.Flowers); n < t.Most(s, block.Flowers) {
		return l.fertilized(p, s, by, Change{p, t.With(s, block.Flowers, n+1)})
	}
	return feedTallFlower(l, p, s, by)
}

// feedTallFlower drops another flower and changes no block.
func feedTallFlower(l *level, p pos, s state, by Player) bool {
	if !l.fertilized(p, s, by) {
		return false
	}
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
	if idlePitcher(l, p, s) || l.rawLight(p) < plantLight || !l.thrives(p, s) {
		return
	}
	if parts := l.riperPitcher(p, s); len(parts) > 0 && l.grow(p, s, parts[0].State) {
		for _, c := range parts[1:] {
			l.set(c.Pos, c.State, notify)
		}
	}
}

// riperPitcher returns what a pitcher crop grows into, its lower part first, or nil without room.
func (l *level) riperPitcher(p pos, s state) []Change {
	next, up := l.riper(s, 1), block.Next(p, geom.Up)
	if l.b.table.Get(next, block.Age) < pitcherTall {
		return []Change{{p, next}}
	}
	if !l.air(up) && l.kind(l.get(up)) != l.kind(s) {
		return nil
	}
	return l.bothHalves(p, next)
}

func feedPitcher(l *level, p pos, s state, by Player) bool {
	if l.b.table.Get(s, block.Half) == block.Upper {
		p = block.Next(p, geom.Down)
		s = l.get(p)
	}
	if !l.kind(s).is(tall) || fullyGrown(l, p, s) || !l.reachable(block.Next(p, geom.Up)) {
		return false
	}
	parts := l.riperPitcher(p, s)
	return parts != nil && l.fertilized(p, s, by, parts...)
}

func feedMoss(l *level, p pos, s state, by Player) bool {
	for l.kind(l.get(block.Next(p, geom.Down))) == l.kind(s) {
		p = block.Next(p, geom.Down)
		s = l.get(p)
	}
	at := block.Next(p, geom.Down)
	return l.air(at) && l.reachable(at) && l.fertilized(p, s, by, Change{at, l.b.table.Put(s, block.Tip, true)})
}

func feedSeagrass(l *level, p pos, s state, by Player) bool {
	changes := l.tallSeagrass(p, s)
	return changes != nil && l.fertilized(p, s, by, changes...)
}

// tallSeagrass is tallGrass under water.
func (l *level) tallSeagrass(p pos, _ state) []Change {
	next, ok := l.b.table.Find("minecraft:tall_seagrass")
	up := block.Next(p, geom.Up)
	there := l.get(up)
	t := l.b.table
	if !ok || !l.kind(there).is(liquid) || t.Liquid(there) != block.Water {
		return nil
	}
	return l.bothHalves(p, next)
}

// pickleStands: on all that reaches up to the pickle somewhere, and on the lower blocks that hold things like a full one, such as soul sand, mud, honey
// and eight layers of snow. Measured on 30 grounds on Paper 26.4.1: farmland, dirt paths, chests, slabs and cactus are too low.
func pickleStands(l *level, p pos, _ state) bool {
	under := l.get(block.Next(p, geom.Down))
	if l.b.table.Sturdy(under, geom.Up, block.Full) {
		return true
	}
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
			for y := int32(-1); y <= 0; y++ {
				at := block.Add(p, x, y, z)
				if there := l.get(at); l.b.is(there, l.b.known.water) && t.Fluid(there).Source && onReef(at) && r.IntN(6) == 0 {
					changes = append(changes, Change{at, t.Put(t.With(s, block.Pickles, 1+r.IntN(4)), block.Waterlogged, true)})
				}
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
	if !l.reachable(up) || !l.air(up) && !wet {
		return false
	}
	if !l.inside(up) {
		return l.fertilized(p, s, by)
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

// silentEvent only shows the event to the players.
func silentEvent(*level, pos, state, uint8, uint8) bool { return true }

func struckButton(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if l.kind(s).wood.byArrow && !l.b.table.Is(s, block.Powered) && l.isArrow(by) {
		l.press(p, s)
	}
}

// shapeConcretePowder hardens in water and falls without support.
func shapeConcretePowder(l *level, p pos, s state, side face, beside state) state {
	if next := shapeConcrete(l, p, s, side, beside); next != s {
		return next
	}
	return shapeFalling(l, p, s, side, beside)
}

// --- pale moss carpets ----------------------------------------------------------------------------------------------

// draped returns a moss carpet as the walls around it want it. The upper part keeps to the sides that it has, a fresh one takes all it can.
func (l *level) draped(p pos, s state, fresh bool) state {
	t := l.b.table
	bottom := t.Is(s, block.Bottom)
	above, below := l.get(block.Next(p, geom.Up)), l.get(block.Next(p, geom.Down))
	for _, side := range block.Sides {
		name, height := block.SideProperty(side), block.WallNone
		if l.clings(p, side) {
			if height = t.Get(s, name); fresh || bottom {
				height = block.WallLow
			}
		}
		if height != block.WallNone {
			height = block.WallLow
			switch {
			case l.kind(above) == l.kind(s) && !t.Is(above, block.Bottom) && t.Get(above, name) != block.WallNone:
				height = block.WallTall
			case !bottom && l.kind(below) == l.kind(s) && t.Get(below, name) == block.WallNone:
				height = block.WallNone
			}
		}
		s = t.With(s, name, height)
	}
	return s
}

// isMossCarpet reports whether a block is the lower part of a pale moss carpet.
func (l *level) isMossCarpet(s state) bool {
	return l.b.table.Is(s, block.Bottom) && l.b.table.Has(s, block.North)
}

// halfOfThem is how many walls a new carpet climbs.
func (l *level) halfOfThem(block.Property) bool { return l.oneIn(2) }

// drape returns the upper part of a carpet, which need not lie there yet. It climbs the walls that odds does not leave out, and is false when there is none.
func (l *level) drape(p pos, s state, odds func(side block.Property) bool) (Change, bool) {
	t, up := l.b.table, block.Next(p, geom.Up)
	there := l.get(up)
	ours := l.kind(there) == l.kind(s)
	if ours && t.Is(there, block.Bottom) || !ours && !t.Any(there, registry.Replaceable|registry.Air) || !l.inside(up) {
		return Change{}, false
	}
	top, any := t.Default(t.Block(s)), false
	top = l.draped(up, t.Put(top, block.Bottom, false), true)
	for _, side := range block.Sides {
		name := block.SideProperty(side)
		if t.Get(top, name) != block.WallNone && (t.Get(s, name) == block.WallNone || !odds(name)) {
			top = t.With(top, name, block.WallNone)
		}
		any = any || t.Get(top, name) != block.WallNone
	}
	return Change{up, top}, any && top != there
}

func placeMossCarpet(l *level, c *placing, s state) (state, bool) {
	return l.draped(c.at, s, true), true
}

// followMossCarpet lets a new carpet grow up the walls that it has chosen before the listener was asked.
func followMossCarpet(l *level, p pos, s state, c *placing) {
	if c.climbs == block.Air {
		return
	}
	top, ok := l.drape(p, s, func(side block.Property) bool { return l.b.table.Get(c.climbs, side) != block.WallNone })
	if !ok {
		return
	}
	l.set(top.Pos, top.State, notify)
	if now := l.get(p); l.kind(now) == l.kind(s) {
		l.set(p, l.draped(p, now, true), notify)
	}
}

func shapeMossCarpet(l *level, p pos, s state, _ face, _ state) state {
	next := l.draped(p, s, false)
	if l.b.table.Is(next, block.Bottom) {
		return next
	}
	for _, side := range block.Sides {
		if l.b.table.Get(next, block.SideProperty(side)) != block.WallNone {
			return next
		}
	}
	return block.Air
}

func feedMossCarpet(l *level, p pos, s state, by Player) bool {
	if !l.b.table.Is(s, block.Bottom) {
		return false
	}
	top, ok := l.drape(p, s, func(block.Property) bool { return true })
	return ok && l.fertilized(p, s, by, top)
}
