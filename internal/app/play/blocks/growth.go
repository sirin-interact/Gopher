package blocks

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// plantLight is what plants need. Night does not matter to crops, but it does to saplings and grass.
const plantLight = 9

func (l *level) grow(p pos, s, to state) bool { return l.turn(p, s, to, Grows, p) }

// fertilized applies the changes bone meal makes, when the listener lets it.
func (l *level) fertilized(p pos, s state, by Player, changes ...Change) bool {
	changes = slices.DeleteFunc(slices.Clone(changes), func(c Change) bool { return !l.inside(c.Pos) })
	if !l.fertilizes(p, s, by, &changes) {
		return false
	}
	for _, c := range changes {
		l.set(c.Pos, c.State, notify)
	}
	return true
}

const endsAsked = 775 // first protocol in which plants without room at an end of the world take no bone meal

// reachable reports whether bone meal works on what grows into a place. Beyond the world it did up to 1.21.11, though nothing came of it.
func (l *level) reachable(at pos) bool { return l.inside(at) || l.b.data.Version.Protocol < endsAsked }

// fertilizes asks the listener about bone meal and takes it away.
func (l *level) fertilizes(p pos, s state, by Player, changes *[]Change) bool {
	return l.b.env.Listener.Fertilizing(userOf(by), l.place(p, s), changes) && l.get(p) == s && l.feeds(by)
}

// riper returns a plant that is some steps older.
func (l *level) riper(s state, by int) state {
	t := l.b.table
	return t.With(s, block.Age, min(t.Get(s, block.Age)+by, t.Most(s, block.Age)))
}

func fullyGrown(l *level, _ pos, s state) bool {
	return l.b.table.Get(s, block.Age) == l.b.table.Most(s, block.Age)
}

// fertility tells how well a crop grows: better on wet soil with soil around, worse beside plants of its kind.
func (l *level) fertility(p pos, s state) float32 {
	rates := l.b.rates
	// Count quarters. The soil directly below is worth four times as much.
	points := 4
	for x := int32(-1); x <= 1; x++ {
		for z := int32(-1); z <= 1; z++ {
			soil := l.get(block.Add(p, x, -1, z))
			v := int(rates[soil].soil)
			if x == 0 && z == 0 {
				v *= 4
			}
			points += v
		}
	}
	t := l.b.table
	crop := t.Block(s)
	same := func(x, z int32) bool {
		next := l.get(block.Add(p, x, 0, z))
		return t.Block(next) == crop
	}
	rows := (same(-1, 0) || same(1, 0)) && (same(0, -1) || same(0, 1))
	if rows || same(-1, -1) || same(1, -1) || same(1, 1) || same(-1, 1) {
		return float32(points) / 8
	}
	return float32(points) / 4
}

func (l *level) thrives(p pos, s state) bool {
	if j := l.surveyed(p, s, checkCrop); j != nil {
		return l.oneIn(int(j.value))
	}
	return l.oneIn(int(25/l.fertility(p, s)) + 1)
}

func randomCrop(l *level, p pos, s state) {
	if l.rawLight(p) >= plantLight && l.thrives(p, s) {
		l.grow(p, s, l.riper(s, 1))
	}
}

func randomBeetroot(l *level, p pos, s state) {
	if !l.oneIn(3) {
		randomCrop(l, p, s)
	}
}

func randomTorchflower(l *level, p pos, s state) {
	if l.oneIn(3) || l.rawLight(p) < plantLight || !l.thrives(p, s) {
		return
	}
	if to, ok := l.riperTorchflower(p, s); ok {
		l.grow(p, s, to)
	}
}

func (l *level) riperTorchflower(p pos, s state) (state, bool) {
	if fullyGrown(l, p, s) {
		return l.b.table.Find("minecraft:torchflower")
	}
	return l.riper(s, 1), true
}

func feedCrop(l *level, p pos, s state, by Player) bool {
	if fullyGrown(l, p, s) {
		return false
	}
	n := 2 + l.b.rand.IntN(4)
	if l.b.table.Most(s, block.Age) == 3 {
		n /= 3
	}
	return l.fertilized(p, s, by, Change{p, l.riper(s, n)})
}

func feedTorchflower(l *level, p pos, s state, by Player) bool {
	to, ok := l.riperTorchflower(p, s)
	return ok && l.fertilized(p, s, by, Change{p, to})
}

func randomWart(l *level, p pos, s state) {
	if l.oneIn(10) {
		l.grow(p, s, l.riper(s, 1))
	}
}

func randomCocoa(l *level, p pos, s state) {
	if l.oneIn(5) {
		l.grow(p, s, l.riper(s, 1))
	}
}

func randomBerries(l *level, p pos, s state) {
	if l.oneIn(5) && l.rawLight(block.Next(p, geom.Up)) >= plantLight {
		l.grow(p, s, l.riper(s, 1))
	}
}

func feedOne(l *level, p pos, s state, by Player) bool {
	return !fullyGrown(l, p, s) && l.fertilized(p, s, by, Change{p, l.riper(s, 1)})
}

func randomStem(l *level, p pos, s state) {
	if l.rawLight(p) < plantLight || !l.thrives(p, s) {
		return
	}
	if !fullyGrown(l, p, s) {
		l.grow(p, s, l.riper(s, 1))
		return
	}
	l.bearFruit(p, s)
}

func (l *level) bearFruit(p pos, s state) {
	k, t := l.kind(s), l.b.table
	side := block.Sides[l.b.rand.IntN(4)]
	at := block.Next(p, side)
	if k.partner == block.Air || !l.air(at) || !l.loaded(at) || !t.In(l.get(block.Next(at, geom.Down)), k.soil) {
		return
	}
	if l.grow(at, l.get(at), k.partner) && l.get(p) == s {
		l.set(p, t.Turn(k.second, side), notify)
	}
}

func feedStem(l *level, p pos, s state, by Player) bool {
	if fullyGrown(l, p, s) {
		return false
	}
	next := l.riper(s, 2+l.b.rand.IntN(4))
	if !l.fertilized(p, s, by, Change{p, next}) {
		return false
	}
	if fullyGrown(l, p, next) && l.get(p) == next {
		randomStem(l, p, next)
	}
	return true
}

// column counts the blocks of a kind in a direction from p.
func (l *level) column(p pos, s state, way face, most int32) int32 {
	n := int32(0)
	for n < most && l.kind(l.get(block.Far(p, way, n+1))) == l.kind(s) {
		n++
	}
	return n
}

// randomCane tells the neighbours of each step, so that cane without water falls before it has grown. Cactus and saplings do so, too.
func randomCane(l *level, p pos, s state) {
	up := block.Next(p, geom.Up)
	if !l.inside(up) || !l.air(up) || l.column(p, s, geom.Down, l.settings.Cane) >= l.settings.Cane-1 {
		return
	}
	t := l.b.table
	if age := t.Get(s, block.Age); age < t.Most(s, block.Age) {
		l.set(p, t.With(s, block.Age, age+1), 0)
	} else if l.grow(up, l.get(up), t.Default(t.Block(s))) {
		l.swap(p, s, t.With(s, block.Age, 0), 0)
	}
}

func randomCactus(l *level, p pos, s state) {
	t, up := l.b.table, block.Next(p, geom.Up)
	if !l.inside(up) || !l.air(up) {
		return
	}
	height := l.column(p, s, geom.Down, l.settings.Cactus) + 1
	age := t.Get(s, block.Age)
	if age == 8 && l.b.known.flower != block.Air && cactusStands(l, up, t.Default(t.Block(s))) {
		chance := float32(0.1)
		if height >= l.settings.Cactus {
			chance = 0.25
		}
		if l.chance(chance) {
			l.grow(up, l.get(up), l.b.known.flower)
		}
	}
	if age < t.Most(s, block.Age) {
		l.swap(p, s, t.With(s, block.Age, age+1), 0)
		return
	}
	if height >= l.settings.Cactus {
		return
	}
	young := t.Default(t.Block(s))
	if l.grow(up, l.get(up), young) {
		l.swap(p, s, t.With(s, block.Age, 0), 0)
		l.tell(up, t.Block(young), p)
	}
}

const doneGrowing = 1

func randomBamboo(l *level, p pos, s state) {
	up := block.Next(p, geom.Up)
	if l.b.table.Get(s, block.Stage) == doneGrowing || !l.oneIn(3) || !l.inside(up) || !l.air(up) || l.rawLight(up) < plantLight {
		return
	}
	height := l.column(p, s, geom.Down, l.settings.Bamboo) + 1
	if height >= l.settings.Bamboo {
		return
	}
	changes, was := l.tallerBamboo(nil, p, s, height), l.get(up)
	if !l.b.env.Listener.Becoming(l.place(up, was), l.after(changes, up), Grows, up) || l.get(up) != was || l.get(p) != s {
		return
	}
	for _, c := range changes {
		l.set(c.Pos, c.State, notify)
	}
}

// after returns what will be at a place with some changes.
func (l *level) after(changes []Change, p pos) state {
	for _, c := range changes {
		if c.Pos == p {
			return c.State
		}
	}
	return l.get(p)
}

// tallerBamboo adds to some changes those that let bamboo grow by one block from its top p. Paper 26.4.1 names them to plugins in this order, and the
// order shows: the new block makes all below it thick, and then those further down are written as they were before. So bamboo is thick from its
// fourth block on, and all of it when it has six.
func (l *level) tallerBamboo(changes []Change, p pos, s state, height int32) []Change {
	t := l.b.table
	put := func(at pos, s state) {
		if i := slices.IndexFunc(changes, func(c Change) bool { return c.Pos == at }); i >= 0 {
			changes[i].State = s
		} else {
			changes = append(changes, Change{Pos: at, State: s})
		}
	}
	under := block.Next(p, geom.Down)
	below, lower := l.after(changes, under), l.after(changes, block.Next(under, geom.Down))
	leaf := block.BambooBare
	if height >= 1 {
		leaf = block.BambooLarge
		if l.kind(below) != l.kind(s) || t.Get(below, block.Leaves) == block.BambooBare {
			leaf = block.BambooSmall
		}
	}
	thick := t.Get(s, block.Age)
	if thick == 0 && l.kind(lower) == l.kind(s) {
		thick = 1
	}
	stage := 0
	if height >= l.settings.Tops && l.chance(0.25) || height == l.settings.Bamboo-1 {
		stage = doneGrowing
	}
	put(block.Next(p, geom.Up), t.With(t.With(t.With(t.Default(t.Block(s)), block.Age, thick), block.Leaves, leaf), block.Stage, stage))
	if leaf == block.BambooLarge && l.kind(lower) == l.kind(s) {
		put(under, t.With(below, block.Leaves, block.BambooSmall))
		put(block.Next(under, geom.Down), t.With(lower, block.Leaves, block.BambooBare))
	}
	return changes
}

func placeBamboo(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if t.Fluid(l.get(c.at)).Amount > 0 {
		return s, false
	}
	under := l.get(block.Next(c.at, geom.Down))
	switch k := l.kind(under); {
	case k.is(bambooSapling):
		return s, true
	case k == l.kind(s):
		return t.With(s, block.Age, min(t.Get(under, block.Age), 1)), true
	}
	if up := l.get(block.Next(c.at, geom.Up)); l.kind(up) == l.kind(s) {
		return t.With(s, block.Age, t.Get(up, block.Age)), true
	}
	return t.Default(l.kind(s).other), true
}

func feedBamboo(l *level, p pos, s state, by Player) bool {
	above, below := l.column(p, s, geom.Up, l.settings.Bamboo), l.column(p, s, geom.Down, l.settings.Bamboo)
	height := above + below + 1
	var changes []Change
	for range 1 + l.b.rand.IntN(2) {
		top := block.Far(p, geom.Up, above)
		tip := l.after(changes, top)
		if height >= l.settings.Bamboo || l.b.table.Get(tip, block.Stage) == doneGrowing || !l.air(block.Next(top, geom.Up)) || !l.inside(block.Next(top, geom.Up)) {
			break
		}
		changes = l.tallerBamboo(changes, top, tip, height)
		above, height = above+1, height+1
	}
	return len(changes) > 0 && l.fertilized(p, s, by, changes...)
}

func randomBambooSapling(l *level, p pos, s state) {
	up := block.Next(p, geom.Up)
	if l.oneIn(3) && l.air(up) && l.rawLight(up) >= plantLight {
		l.grow(up, l.get(up), l.firstBamboo(s))
	}
}

func (l *level) firstBamboo(s state) state {
	return l.b.table.With(l.b.table.Default(l.kind(s).other), block.Leaves, block.BambooSmall)
}

func feedBambooSapling(l *level, p pos, s state, by Player) bool {
	up := block.Next(p, geom.Up)
	return l.air(up) && l.reachable(up) && l.fertilized(p, s, by, Change{up, l.firstBamboo(s)})
}

// opens reports whether a vine finds room to grow into.
func (l *level) opens(p pos, s state) bool {
	there := l.get(p)
	if l.kind(s).is(submerged) {
		return l.kind(there).is(liquid) && l.b.table.Liquid(there) == block.Water
	}
	return l.b.table.Any(there, registry.Air)
}

// randomVine lets the head of a vine or of kelp grow.
func randomVine(l *level, p pos, s state) {
	t, k := l.b.table, l.kind(s)
	if t.Get(s, block.Age) >= maxVineAge || !l.chance(k.number) {
		return
	}
	if at := block.Next(p, k.grows); l.opens(at, s) && l.inside(at) && l.loaded(at) {
		l.grow(at, l.get(at), l.nextVine(s, 1))
	}
}

func (l *level) nextVine(s state, older int) state {
	t := l.b.table
	s = t.With(s, block.Age, min(t.Get(s, block.Age)+older, maxVineAge))
	if t.Has(s, block.Berries) {
		s = t.Put(s, block.Berries, l.chance(0.11*l.fruit))
	}
	return s
}

func feedVine(l *level, p pos, s state, by Player) bool {
	t, k := l.b.table, l.kind(s)
	if t.Has(s, block.Berries) {
		return !t.Is(s, block.Berries) && l.fertilized(p, s, by, Change{p, t.Put(s, block.Berries, true)})
	}
	for steps := int32(1); steps < 1<<9; steps++ {
		at := block.Far(p, k.grows, steps)
		there := l.get(at)
		if l.sameVine(there, s) {
			continue
		}
		if !l.opens(at, s) || !l.reachable(at) {
			return false
		}
		tip := block.Far(p, k.grows, steps-1)
		head := l.get(tip)
		if !t.Has(head, block.Age) {
			return false
		}
		more := 1
		if !k.is(submerged) && k.grows == geom.Up || k.grows == geom.Down {
			for bound := 1.0; l.b.rand.Float64() < bound; more++ {
				bound *= 0.826
			}
			more = max(more-1, 1)
		}
		changes := []Change{}
		for i := int32(0); i < int32(more) && l.opens(block.Far(at, k.grows, i), s) && l.inside(block.Far(at, k.grows, i)); i++ {
			head = l.nextVine(head, 1)
			changes = append(changes, Change{block.Far(at, k.grows, i), head})
		}
		return l.fertilized(p, s, by, changes...)
	}
	return false
}

func usePlucked(l *level, p pos, s state, c *Click) result {
	t := l.b.table
	if !t.Is(s, block.Berries) {
		return passed
	}
	drops := l.rolled(p, "minecraft:harvest/cave_vine", c.Stack, s)
	if !l.b.env.Listener.Harvesting(c.By, l.place(p, s), c.Off, &drops) || l.get(p) != s {
		return refused
	}
	l.sound(p, l.b.sounds.CaveVinesPick, 1, 0.8+l.b.rand.Float32()*0.4, 0)
	l.set(p, t.Put(s, block.Berries, false), 0)
	l.scatter(p, drops)
	return done
}

func useBerryBush(l *level, p pos, s state, c *Click) result {
	t := l.b.table
	if t.Get(s, block.Age) < 2 {
		return passed
	}
	drops := l.rolled(p, "minecraft:harvest/sweet_berry_bush", c.Stack, s)
	if !l.b.env.Listener.Harvesting(c.By, l.place(p, s), c.Off, &drops) || l.get(p) != s {
		return refused
	}
	l.sound(p, l.b.sounds.BerriesPick, 1, 0.8+l.b.rand.Float32()*0.4, 0)
	l.set(p, t.With(s, block.Age, 1), 0)
	l.scatter(p, drops)
	return done
}

// --- saplings and mushrooms -----------------------------------------------------------------------------------------

func randomSapling(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Hanging) {
		if !fullyGrown(l, p, s) {
			l.grow(p, s, l.riper(s, 1))
		}
		return
	}
	if l.light(block.Next(p, geom.Up)) >= plantLight && l.oneIn(7) {
		l.growSapling(p, s, nil)
	}
}

// growSapling is refused only by a listener.
func (l *level) growSapling(p pos, s state, by Player) result {
	t := l.b.table
	if t.Get(s, block.Stage) != 0 {
		return l.growAnyTree(p, s, by)
	}
	changes := []Change{{p, t.With(s, block.Stage, 1)}}
	if by != nil && !l.fertilizes(p, s, by, &changes) {
		return refused
	}
	for _, c := range changes {
		l.set(c.Pos, c.State, 0)
	}
	return done
}

// growAnyTree looks for four saplings in a square first. They wait for room together: none of them becomes a small tree.
func (l *level) growAnyTree(p pos, s state, by Player) result {
	kinds, squares := l.treesOf(s), l.squares(p, s)
	for _, square := range squares {
		if r := l.growTree(p, square, s, kinds.square, by); r != passed {
			return r
		}
	}
	if len(squares) > 0 {
		return passed
	}
	kind := kinds.alone
	if len(kinds.buzzing) > 0 && l.flowerNear(p) {
		kind = kinds.buzzing
	}
	return l.growTree(p, []pos{p}, s, kind, by)
}

// flowerNear reports whether bees may like a tree that grows at p.
func (l *level) flowerNear(p pos) bool {
	for x := int32(-2); x <= 2; x++ {
		for y := int32(-1); y <= 1; y++ {
			for z := int32(-2); z <= 2; z++ {
				if l.b.table.In(l.get(block.Add(p, x, y, z)), l.b.tags.Flowers) {
					return true
				}
			}
		}
	}
	return false
}

func (l *level) treesOf(sapling state) trees {
	return saplings[key.Key(l.nameOf(sapling))]
}

func (l *level) nameOf(s state) string {
	return strings.TrimPrefix(string(l.b.data.Blocks[l.b.table.Block(s)].Key), "minecraft:")
}

// squares are the four saplings around p that a large tree can take, in up to four ways.
func (l *level) squares(p pos, s state) (found [][]pos) {
	for i := int32(0); i < 4 && len(l.treesOf(s).square) > 0; i++ {
		if square := l.square(block.Add(p, -(i>>1), 0, -(i&1)), s); square != nil {
			found = append(found, square)
		}
	}
	return found
}

func (l *level) square(corner pos, s state) []pos {
	places := make([]pos, 0, 4)
	for x := range int32(2) {
		for z := range int32(2) {
			at := block.Add(corner, x, 0, z)
			if l.kind(l.get(at)) != l.kind(s) {
				return nil
			}
			places = append(places, at)
		}
	}
	return places
}

func feedSapling(l *level, p pos, s state, by Player) bool {
	if l.b.table.Is(s, block.Hanging) {
		return feedOne(l, p, s, by)
	}
	if kinds := l.treesOf(s); l.b.data.Version.Protocol >= lonelyRefuse && len(kinds.alone) == 0 && len(kinds.square) > 0 && len(l.squares(p, s)) == 0 {
		return false
	}
	return l.roomForTree(p, s) && (!l.chance(0.45) || l.growSapling(p, s, by) != refused)
}

// roomForTree reports whether a tree or large mushroom that grows at p can end below the top of the world.
func (l *level) roomForTree(p pos, s state) bool {
	return l.reachable(block.Far(p, geom.Up, treeRoom[l.nameOf(s)]))
}

const lonelyRefuse = 777 // first protocol in which saplings that grow in squares only take no bone meal without their square

func randomMushroom(l *level, p pos, s state) {
	if !l.oneIn(25) {
		return
	}
	if l.crowded(p, s) {
		return
	}
	r := l.b.rand
	step := func(from pos) pos {
		return block.Add(from, r.Int32N(3)-1, r.Int32N(2)-r.Int32N(2), r.Int32N(3)-1)
	}
	at, to := p, step(p)
	for range 4 {
		if l.air(to) && mushroomSpreads(l, to, s) {
			at = to
		}
		to = step(at)
	}
	if l.air(to) && l.loaded(to) && mushroomSpreads(l, to, s) {
		l.turn(to, l.get(to), s, Spreads, p)
	}
}

func feedMushroom(l *level, p pos, s state, by Player) bool {
	f := l.kind(s).feature
	if !l.roomForTree(p, s) || !l.onNylium(p, s) {
		return false
	}
	return f == "" || !l.chance(0.4) || l.growTree(p, []pos{p}, s, []key.Key{f}, by) != refused
}

// onNylium reports whether a fungus stands on the nylium of its forest. Mushrooms do not care.
func (l *level) onNylium(p pos, s state) bool {
	forest, fungus := strings.CutSuffix(l.nameOf(s), "_fungus")
	return !fungus || l.nameOf(l.get(block.Next(p, geom.Down))) == forest+"_nylium"
}

// growTree replaces one or four saplings by one of the given features. The first place is the corner of the trunk, and fed the sapling that
// gets the bone meal. It is passed where the feature finds no room.
func (l *level) growTree(fed pos, places []pos, s state, features []key.Key, by Player) result {
	if l.b.env.Flora == nil || len(features) == 0 {
		return passed
	}
	feature := features[l.b.rand.IntN(len(features))]
	was := make([]state, len(places))
	for i, p := range places {
		was[i] = l.get(p)
		l.world.Set(p, block.Air)
	}
	changes, ok := l.b.env.Flora.Grow(l.Level, feature, places[0], l.b.rand)
	for i, p := range places {
		l.world.Set(p, was[i])
	}
	if !ok {
		return passed
	}
	var nests []pos
	for _, c := range changes {
		if l.kind(c.State).is(hive) {
			nests = append(nests, c.Pos)
		}
	}
	g := Growth{Place: l.place(places[0], s), Species: speciesOf(feature), Fed: by != nil, By: userOf(by), Changes: changes}
	same := func() bool {
		return !slices.ContainsFunc(places, func(p pos) bool { return l.get(p) != was[slices.Index(places, p)] })
	}
	if !l.b.env.Listener.Growing(&g) || !same() {
		return refused
	}
	if by != nil && (!l.b.env.Listener.Fertilizing(g.By, l.place(fed, s), &g.Changes) || !same() || !l.feeds(by)) {
		return refused
	}
	for _, p := range places {
		l.set(p, block.Air, rigid)
	}
	for _, c := range g.Changes {
		l.set(c.Pos, c.State, notify)
	}
	for _, p := range nests {
		l.inhabit(p)
	}
	return done
}

// --- soil -----------------------------------------------------------------------------------------------------------

// grassLives reports whether grass can be below a block.
func (l *level) grassLives(above state) bool {
	t := l.b.table
	switch {
	case l.kind(above).is(snowLayer) && t.Get(above, block.Layers) == 1:
		return true
	case t.Fluid(above).Amount == 8:
		return false
	}
	return l.lightPasses(above)
}

func randomGrass(l *level, p pos, s state) {
	r, up := l.b.rand, block.Next(p, geom.Up)
	if !l.grassLives(l.get(up)) {
		l.turn(p, s, l.kind(s).into, Fades, p)
		return
	}
	if l.light(up) < plantLight {
		return
	}
	for range 4 {
		l.spreadGrass(p, s, block.Add(p, r.Int32N(3)-1, r.Int32N(5)-3, r.Int32N(3)-1))
	}
}

// soilFor returns what is at a place and above it, and whether some grass can come there.
func (l *level) soilFor(s state, at pos) (there, above state, ok bool) {
	there, ok = l.world.Get(at)
	if !ok || l.b.table.Block(there) != l.b.table.Block(l.kind(s).into) {
		return there, block.Air, false
	}
	above = l.get(block.Next(at, geom.Up))
	return there, above, l.grassLives(above) && l.b.table.Liquid(above) != block.Water
}

func (l *level) spreadGrass(p pos, s state, at pos) {
	t := l.b.table
	if there, above, ok := l.soilFor(s, at); ok {
		l.turn(at, there, shapeSnowy(l, at, t.Default(t.Block(s)), geom.Up, above), Spreads, p)
	}
}

func scoutGrass(l *level, p pos, s state, n uint64, list []pick) []pick {
	up := block.Next(p, geom.Up)
	if !l.grassLives(l.get(up)) {
		return append(list, pick{kind: pickBlock, at: p, state: s})
	}
	if l.light(up) < plantLight {
		return list
	}
	for range 4 {
		to := strideTo(lot(&n, 3)-1, lot(&n, 5)-3, lot(&n, 3)-1)
		if _, _, ok := l.soilFor(s, to.from(p)); ok {
			list = append(list, pick{pickSpread, to, p, s})
		}
	}
	return list
}

// idleGrass lets workers skip the many places that are too dark for grass to spread or have no soil near that it could take.
func idleGrass(l *level, p pos, s state) bool {
	up := block.Next(p, geom.Up)
	if !l.grassLives(l.get(up)) {
		return false
	}
	if l.light(up) < plantLight {
		return true
	}
	for x := int32(-1); x <= 1; x++ {
		for z := int32(-1); z <= 1; z++ {
			for y := int32(-3); y <= 1; y++ {
				if _, _, ok := l.soilFor(s, block.Add(p, x, y, z)); ok {
					return false
				}
			}
		}
	}
	return true
}

// lightPasses reports whether light comes through the lower side of above. Nylium asks for no more: unlike grass it lives below fluids.
func (l *level) lightPasses(above state) bool {
	t := l.b.table
	info := t.Info(above)
	return info.Dampening < 15 && !(t.Any(above, registry.ShapesLight) && t.Hides(info.Occlusion, geom.Down, &block.Side))
}

func randomNylium(l *level, p pos, s state) {
	if !idleNylium(l, p, s) {
		l.turn(p, s, l.b.known.netherrack, Fades, p)
	}
}

func idleNylium(l *level, p pos, _ state) bool {
	return l.b.known.netherrack == block.Air || l.lightPasses(l.get(block.Next(p, geom.Up)))
}

const waterReach = 4

func (l *level) waterFor(p pos) (pos, bool) {
	for y := int32(0); y <= 1; y++ {
		for x := int32(-waterReach); x <= waterReach; x++ {
			for z := int32(-waterReach); z <= waterReach; z++ {
				if at := block.Add(p, x, y, z); l.b.table.Liquid(l.get(at)) == block.Water {
					return at, true
				}
			}
		}
	}
	return pos{}, false
}

func (l *level) irrigated(p pos) bool {
	if i := l.planned.find(p); i >= 0 {
		j := &l.b.survey.jobs[i]
		if j.kind == checkWater {
			// Moistening the preceding plot changes the column. A single
			// surviving water block still proves this one is in reach.
			if j.value != 0 && l.b.table.Liquid(l.get(j.water)) == block.Water {
				return true
			}
			if j.value == 0 && l.valid(j) {
				return false
			}
		}
	}
	_, ok := l.waterFor(p)
	return ok
}

func idleFarmland(l *level, p pos, s state) bool {
	if l.b.table.Get(s, block.Moisture) < 7 {
		return false
	}
	_, ok := l.waterFor(p)
	return ok
}

func randomFarmland(l *level, p pos, s state) {
	t := l.b.table
	wet, every := t.Get(s, block.Moisture), l.settings.DryFarm
	if wet > 0 {
		every = l.settings.WetFarm
	}
	switch {
	case every <= 0 || every > 1 && !l.oneIn(int(every)):
	case l.irrigated(p) || l.rainsOn(block.Next(p, geom.Up)):
		if wet < 7 {
			l.turn(p, s, t.With(s, block.Moisture, 7), Dries, p)
		}
	case wet > 0:
		l.turn(p, s, t.With(s, block.Moisture, wet-1), Dries, p)
	case !t.In(l.get(block.Next(p, geom.Up)), l.b.tags.KeepsFarmland):
		l.crumbles(p, s)
	}
}

// crumbles turns farmland or a path into dirt.
func (l *level) crumbles(p pos, s state) {
	to := l.kind(s).into
	if l.turn(p, s, to, Fades, p) {
		l.noiseAt(noise.BlockChange, p, nil, to)
	}
	l.raise(p, s)
}

// raise puts those onto a block who stood on the lower one that was there.
func (l *level) raise(p pos, was state) {
	if l.get(p) == was {
		return
	}
	top := float64(p.Y) + 1
	l.visit(block.Placed(block.Cube, p), func(e being) bool {
		return e.Body.Pos.Y < top && e.Body.Pos.Y > top-0.5
	}, func(e being) { l.b.env.Beings.Lift(e, top-e.Body.Pos.Y) })
}

func tickSoil(l *level, p pos, s state) {
	if !farmlandStands(l, p, s) {
		l.crumbles(p, s)
	}
}

// shapeSoil lets paths and farmland collapse below solid blocks a tick later.
func shapeSoil(l *level, p pos, s state, side face, _ state) state {
	if side == geom.Up && !farmlandStands(l, p, s) {
		l.schedule(p, s, 1)
	}
	return s
}

const feetObey = 777 // first protocol in which those who may not touch the blocks at the spawn do not trample them either

// sparesFeet reports whether the protection of the spawn keeps a player's feet off a block. Beyond the border it does not.
func (l *level) sparesFeet(p pos, e being) bool {
	return l.b.data.Version.Protocol >= feetObey && l.ends.Holds(p) && !l.b.env.Beings.MayTouch(e, p)
}

func landedFarmland(l *level, p pos, s state, e being, fallen float64) {
	size := e.Body.Size
	if l.b.rand.Float64() >= fallen-0.5 || !l.b.env.Beings.Describe(e).Living || size.Width*size.Width*size.Height <= 0.512 || !l.griefs(e) || l.sparesFeet(p, e) {
		return
	}
	to := l.kind(s).into
	if l.b.env.Listener.Triggering(e, l.place(p, s)) && l.get(p) == s && l.mayBecome(p, s, to, e) {
		if l.set(p, to, notify) {
			l.noiseAt(noise.BlockChange, p, e, to)
		}
		l.raise(p, s)
	}
}

// --- ice, snow, leaves and coral ------------------------------------------------------------------------------------

func idleIce(l *level, p pos, s state) bool {
	return int(l.lamp(p)) <= 11-int(l.b.table.Info(s).Dampening)
}

func randomIce(l *level, p pos, s state) {
	if !idleIce(l, p, s) {
		l.melt(p, s)
	}
}

func (l *level) melt(p pos, s state) {
	to, heard := l.b.known.water, l.b.data.Version.Protocol >= newTools
	if l.hot(p) {
		to, heard = block.Air, l.b.data.Version.Data > lastOf263
	}
	if !l.turn(p, s, to, Fades, p) {
		return
	}
	if heard {
		l.noiseAt(noise.BlockDestroy, p, nil, s)
	}
	if to != block.Air {
		l.tell(p, l.b.table.Block(to), p)
	}
}

// thin makes frosted ice a step older, which is heard since 26.4.
func (l *level) thin(p pos, s state) {
	s = l.b.table.With(s, block.Age, l.b.table.Get(s, block.Age)+1)
	if l.set(p, s, 0) && l.b.data.Version.Data > lastOf263 {
		l.noiseAt(noise.BlockChange, p, nil, s)
	}
}

func dugIce(l *level, p pos, s state, broken *Broken, by Player) {
	if l.hot(p) || by != nil && by.Creative() || l.b.gentle(broken.Tool, "minecraft:prevents_ice_melting") {
		return
	}
	if under := l.get(block.Next(p, geom.Down)); l.b.table.In(under, l.b.tags.HoldsMelt) || l.b.table.Any(under, registry.Liquid) {
		l.set(p, l.b.known.water, notify)
	}
}

func idleSnow(l *level, p pos, _ state) bool { return l.lamp(p) <= 11 }

func randomSnow(l *level, p pos, s state) {
	if !idleSnow(l, p, s) && l.b.env.Listener.Becoming(l.place(p, s), block.Air, Fades, p) && l.get(p) == s {
		l.spoil(&Broken{Pos: p, State: s}, l.remains(s), notify)
		if l.b.data.Version.Protocol >= newTools {
			l.noiseAt(noise.BlockDestroy, p, nil, s)
		}
	}
}

func tickFrost(l *level, p pos, s state) {
	if l.settings.LastingFrost {
		return
	}
	t := l.b.table
	if (l.oneIn(3) || l.frostBeside(p, s) < 4) && int(l.light(p)) > 11-t.Get(s, block.Age)-int(t.Info(s).Dampening) {
		if t.Get(s, block.Age) < 3 {
			l.thin(p, s)
		} else {
			l.melt(p, s)
			for side := geom.Down; side <= geom.East; side++ { // in any light
				at := block.Next(p, side)
				other := l.get(at)
				switch {
				case l.kind(other) != l.kind(s):
				case t.Get(other, block.Age) < 3:
					l.thin(at, other)
				default:
					l.melt(at, other)
				}
			}
			return
		}
	}
	least, most := l.settings.FrostLeast, l.settings.FrostMost
	l.schedule(p, l.get(p), least+l.b.rand.Int32N(max(most-least, 1)))
}

func (l *level) frostBeside(p pos, s state) (n int) {
	for side := geom.Down; side <= geom.East; side++ {
		if l.kind(l.get(block.Next(p, side))) == l.kind(s) {
			n++
		}
	}
	return n
}

// updateFrost melts ice that is almost alone after other ice beside it broke or melted.
func updateFrost(l *level, p pos, s state, source registry.ID, _ bool) {
	if source == l.b.table.Block(s) && !l.settings.LastingFrost && l.frostBeside(p, s) < 2 {
		l.melt(p, s)
	}
}

func placedFrost(l *level, p pos, s, _ state, _ bool) { l.schedule(p, s, 60+l.b.rand.Int32N(60)) }

func idleLeaves(l *level, _ pos, s state) bool {
	return l.b.table.Is(s, block.Persistent) || l.b.table.Get(s, block.Distance) < farFromLog
}

func randomLeaves(l *level, p pos, s state) {
	if idleLeaves(l, p, s) || !l.b.env.Listener.Decaying(l.place(p, s)) || l.get(p) != s {
		return
	}
	l.spoil(&Broken{Pos: p, State: s}, l.remains(s), notify)
}

func (l *level) wetCoral(p pos, s state) bool {
	if l.b.table.Is(s, block.Waterlogged) {
		return true
	}
	for side := geom.Down; side <= geom.East; side++ {
		if l.b.table.Liquid(l.get(block.Next(p, side))) == block.Water {
			return true
		}
	}
	return false
}

func (l *level) checkCoral(p pos, s state) {
	if !l.wetCoral(p, s) {
		l.schedule(p, s, 60+l.b.rand.Int32N(40))
	}
}

func placedCoral(l *level, p pos, s, _ state, _ bool) { l.checkCoral(p, s) }

func shapeCoral(l *level, p pos, s state, _ face, _ state) state {
	l.checkCoral(p, s)
	return s
}

func tickCoral(l *level, p pos, s state) {
	if j := l.surveyed(p, s, checkCoral); j != nil {
		if j.value == 0 {
			return
		}
	} else if l.wetCoral(p, s) {
		return
	}
	l.turn(p, s, l.b.table.Copy(s, l.kind(s).into), Fades, p)
}

// --- vines ----------------------------------------------------------------------------------------------------------

func randomClimber(l *level, p pos, s state) {
	if !l.flag("minecraft:spread_vines") || !l.oneIn(4) {
		return
	}
	t, r := l.b.table, l.b.rand
	side := face(r.IntN(6))
	up, down := block.Next(p, geom.Up), block.Next(p, geom.Down)
	if block.Horizontal(side) && !t.Is(s, block.SideProperty(side)) {
		if l.crowded(p, s) {
			return
		}
		at := block.Next(p, side)
		there := l.get(at)
		if !t.Any(there, registry.Air) {
			if l.lets(there, block.Opposite(side)) {
				l.grow(p, s, t.Put(s, block.SideProperty(side), true))
			}
			return
		}
		turns := [2]face{block.Right(side), block.Left(side)}
		for _, turn := range turns {
			if t.Is(s, block.SideProperty(turn)) && l.clings(at, turn) {
				l.turn(at, there, t.Put(t.Default(t.Block(s)), block.SideProperty(turn), true), Spreads, p)
				return
			}
		}
		for _, turn := range turns { // around the corner of the block that holds the vine
			corner, back := block.Next(at, turn), block.Opposite(side)
			if t.Is(s, block.SideProperty(turn)) && l.air(corner) && l.loaded(corner) && l.clings(corner, back) {
				l.turn(corner, l.get(corner), t.Put(t.Default(t.Block(s)), block.SideProperty(back), true), Spreads, p)
				return
			}
		}
		if l.clings(at, geom.Up) && l.chance(0.05) {
			l.turn(at, there, t.Put(t.Default(t.Block(s)), block.Up, true), Spreads, p)
		}
		return
	}
	if side == geom.Up && l.inside(up) {
		if l.clings(p, geom.Up) {
			l.grow(p, s, t.Put(s, block.Up, true))
			return
		}
		if l.air(up) {
			if l.crowded(p, s) {
				return
			}
			next := s
			for _, d := range block.Sides {
				if r.IntN(2) == 0 || !l.clings(up, d) {
					next = t.Put(next, block.SideProperty(d), false)
				}
			}
			if !isDot(l, next) {
				l.turn(up, l.get(up), t.Put(next, block.Up, false), Spreads, p)
			}
			return
		}
	}
	if !l.inside(down) {
		return
	}
	there := l.get(down)
	if !t.Any(there, registry.Air) && l.kind(there) != l.kind(s) {
		return
	}
	from := there
	if t.Any(there, registry.Air) {
		from = t.Default(t.Block(s))
	}
	next := from
	for _, d := range block.Sides {
		if r.IntN(2) == 0 && t.Is(s, block.SideProperty(d)) {
			next = t.Put(next, block.SideProperty(d), true)
		}
	}
	if next != from && !isDot(l, next) {
		l.turn(down, there, next, Spreads, p)
	}
}

// crowded reports whether there are enough blocks of a kind around, such as vines or mushrooms.
func (l *level) crowded(p pos, s state) bool {
	left := 5
	for x := int32(-4); x <= 4; x++ {
		for z := int32(-4); z <= 4; z++ {
			for y := int32(-1); y <= 1; y++ {
				if l.kind(l.get(block.Add(p, x, y, z))) == l.kind(s) {
					if left--; left <= 0 {
						return true
					}
				}
			}
		}
	}
	return false
}

// --- the rest of what grows -----------------------------------------------------------------------------------------

func randomAmethyst(l *level, p pos, s state) {
	if !l.oneIn(5) {
		return
	}
	t := l.b.table
	side := face(l.b.rand.IntN(6))
	at := block.Next(p, side)
	there := l.get(at)
	next := block.Air
	if t.Any(there, registry.Air) || l.kind(there).is(liquid) && t.Liquid(there) == block.Water && t.Fluid(there).Amount == 8 {
		next = l.b.buds[0]
	}
	for i := range len(l.b.buds) - 1 {
		if l.b.is(there, l.b.buds[i]) && t.Facing(there) == side {
			next = l.b.buds[i+1]
		}
	}
	if next != block.Air {
		l.turn(at, there, t.Put(t.Turn(next, side), block.Waterlogged, t.Liquid(there) == block.Water), Grows, p)
	}
}

func randomChorus(l *level, p pos, s state) {
	t, k, r := l.b.table, l.kind(s), l.b.rand
	up := block.Next(p, geom.Up)
	age := t.Get(s, block.Age)
	if !l.inside(up) || !l.air(up) || age >= 5 {
		return
	}
	under := l.get(block.Next(p, geom.Down))
	rises, rooted := false, false
	switch {
	case t.In(under, k.support):
		rises = true
	case l.kind(under).is(chorus):
		height := l.column(block.Next(p, geom.Down), k.partner, geom.Down, 4) + 1
		root := l.get(block.Far(p, geom.Down, height+1))
		rooted = t.In(root, k.support)
		most := int32(4)
		if rooted {
			most = 5
		}
		rises = height < 2 || height <= r.Int32N(most)
	default:
		rises = t.Any(under, registry.Air)
	}
	free := func(at pos, except face) bool {
		for _, side := range block.Sides {
			if side != except && !l.air(block.Next(at, side)) {
				return false
			}
		}
		return true
	}
	plant := func() state {
		s := k.partner
		for side := geom.Down; side <= geom.East; side++ {
			s = shapeChorus(l, p, s, side, l.get(block.Next(p, side)))
		}
		return s
	}
	if rises && free(up, noFace) && l.air(block.Next(up, geom.Up)) {
		if l.grow(up, l.get(up), s) {
			l.swap(p, s, plant(), 0)
			l.happen(p, "SOUND_CHORUS_GROW", 0, 0)
		}
		return
	}
	grown := false
	if age < 4 {
		tries := r.IntN(4)
		if rooted {
			tries++
		}
		for range tries {
			side := block.Sides[r.IntN(4)]
			at := block.Next(p, side)
			if l.air(at) && l.air(block.Next(at, geom.Down)) && free(at, block.Opposite(side)) && l.loaded(at) {
				if l.grow(at, l.get(at), t.With(s, block.Age, age+1)) {
					l.happen(at, "SOUND_CHORUS_GROW", 0, 0)
					grown = true
				}
			}
		}
	}
	if grown {
		l.swap(p, s, plant(), 0)
	} else {
		l.swap(p, s, t.With(s, block.Age, 5), 0)
		l.happen(p, "SOUND_CHORUS_DEATH", 0, 0)
	}
}

// placedEggs lets eggs on sand glitter with every change.
func placedEggs(l *level, p pos, _, _ state, _ bool) {
	if l.b.table.In(l.get(block.Next(p, geom.Down)), l.b.tags.Sand) {
		l.happen(p, "PARTICLES_TURTLE_EGG_PLACEMENT", 15, 0)
	}
}

func randomEggs(l *level, p pos, s state) {
	t := l.b.table
	if !t.In(l.get(block.Next(p, geom.Down)), l.b.tags.Sand) {
		return
	}
	if x := l.scene(p); l.b.rand.Float64() >= l.b.says.eggs.Number(&x) {
		return
	}
	hatch := t.Get(s, block.Hatch)
	if hatch < 2 {
		l.sound(p, l.b.sounds.TurtleCrack, 0.7, 0.9+l.b.rand.Float32()*0.2, 0)
		l.set(p, t.With(s, block.Hatch, hatch+1), 0)
		l.noiseAt(noise.BlockChange, p, nil, s)
		return
	}
	l.sound(p, l.b.sounds.EggHatch, 0.7, 0.9+l.b.rand.Float32()*0.2, 0)
	l.remove(p, notify)
	l.noiseAt(noise.BlockDestroy, p, nil, s)
	for i := range t.Get(s, block.Eggs) {
		l.b.env.Beings.Hatch(l.Level, "minecraft:turtle", geom.Vec3{X: float64(p.X) + 0.3 + float64(i)*0.2, Y: float64(p.Y), Z: float64(p.Z) + 0.3}, "EGG")
	}
}

// crackEggs breaks one of the eggs somebody walks or falls on.
func (l *level) crackEggs(p pos, s state, e being, oneIn int) {
	if !l.b.env.Beings.Describe(e).Living || !l.oneIn(oneIn) || l.b.data.Entities[e.Type].Is("Turtle") || l.b.data.Entities[e.Type].Is("Bat") || !l.griefs(e) || l.sparesFeet(p, e) {
		return
	}
	if !l.b.env.Listener.Triggering(e, l.place(p, s)) || l.get(p) != s {
		return
	}
	l.sound(p, l.b.sounds.TurtleBreak, 0.7, 0.9+l.b.rand.Float32()*0.2, 0)
	l.loseEgg(p, s)
}

func (l *level) loseEgg(p pos, s state) {
	if n := l.b.table.Get(s, block.Eggs); n > 1 {
		l.set(p, l.b.table.With(s, block.Eggs, n-1), 0)
		l.b.showBreak(l, p, s, 0)
	} else {
		l.destroy(p, false)
	}
}

func steppedEggs(l *level, p pos, s state, e being) {
	if !l.b.env.Beings.Describe(e).Sneaking {
		l.crackEggs(p, s, e, 100)
	}
}

func landedEggs(l *level, p pos, s state, e being, _ float64) { l.crackEggs(p, s, e, 3) }

func dugEggs(l *level, p pos, s state, _ *Broken, by Player) {
	if by != nil && by.Creative() {
		return
	}
	l.sound(p, l.b.sounds.TurtleBreak, 0.7, 0.9+l.b.rand.Float32()*0.2, 0)
	if l.b.table.Get(s, block.Eggs) > 1 {
		l.loseEgg(p, s)
	}
}

func randomSpike(l *level, p pos, s state) {
	t := l.b.table
	if face(t.Get(s, block.Vertical)) != geom.Down || l.kind(l.get(block.Next(p, geom.Up))) == l.kind(s) {
		return
	}
	length := l.column(p, s, geom.Down, 11)
	tip := block.Far(p, geom.Down, length)
	source := block.Far(p, geom.Up, 2)
	if roll := l.b.rand.Float32(); roll < 0.17578125 && length <= dripReach {
		l.drip(tip, source, roll)
	}
	if !l.chance(spikeGrows) || l.dripping(source) != block.Water || t.Fluid(l.get(tip)).Amount > 0 || !l.b.is(l.get(block.Next(p, geom.Up)), l.b.known.dripstone) {
		return
	}
	if l.b.data.Version.Protocol < wetBlocksFeed && !l.b.is(l.get(source), l.b.known.water) {
		return
	}
	if length+1 <= 7 {
		l.growSpike(tip, s, 6)
	}
}

// growSpike adds to a spike that hangs, or to one that stands below it and is lower than most.
func (l *level) growSpike(tip pos, s state, most int32) {
	t := l.b.table
	if l.oneIn(2) {
		l.lengthen(tip, geom.Down, s)
		return
	}
	for i := int32(1); i <= 10; i++ {
		at := block.Far(tip, geom.Down, i)
		there := l.get(at)
		if t.Fluid(there).Amount > 0 {
			return
		}
		if l.kind(there) == l.kind(s) && face(t.Get(there, block.Vertical)) == geom.Up {
			if l.column(at, s, geom.Down, most+1) < most {
				l.lengthen(at, geom.Up, s)
			}
			return
		}
		if spikeStands(l, at, t.With(s, block.Vertical, int(geom.Up))) && t.Any(there, registry.Air) {
			l.lengthen(block.Next(at, geom.Down), geom.Up, s)
			return
		}
		if !t.Any(there, registry.Air) {
			return
		}
	}
}

// lengthen adds a new tip after the old one. None grows into water.
func (l *level) lengthen(tip pos, way face, s state) {
	t := l.b.table
	at := block.Next(tip, way)
	there := l.get(at)
	if !t.Any(there, registry.Air) {
		return
	}
	next := t.With(t.With(t.Default(t.Block(s)), block.Vertical, int(way)), block.Thickness, block.SpikeTip)
	if l.grow(at, there, next) && l.kind(l.get(at)) == l.kind(next) {
		l.set(at, t.With(next, block.Thickness, l.spikeForm(at, next)), notify)
	}
}

const (
	dripReach     = 10  // blocks: how far drops fall, and how far up they come from
	dripFalls     = 50  // ticks, and one for each block
	wetBlocksFeed = 775 // first protocol in which dripstone grows below blocks with water in them, and below kelp
)

// drip dries mud above the ceiling, or lets a drop of the fluid there fall into a cauldron below the tip.
func (l *level) drip(tip, source pos, roll float32) {
	t, k := l.b.table, &l.b.known
	if s := l.get(source); s == k.mud && s != block.Air && !l.hot(source) {
		if clay, ok := t.Find("minecraft:clay"); ok && l.turn(source, s, clay, Dries, source) {
			l.happen(tip, "DRIPSTONE_DRIP", 0, 0)
		}
		return
	}
	fluid := l.dripping(source)
	if fluid != block.Water && (fluid != block.Lava || roll >= 0.05859375) || t.Fluid(l.get(tip)).Amount > 0 {
		return
	}
	if at, far, ok := l.dropMeets(tip, geom.Down); ok {
		if pot := l.get(at); l.b.is(pot, k.cauldron) || l.b.is(pot, k.waterCauldron) && fluid == block.Water {
			l.happen(tip, "DRIPSTONE_DRIP", 0, 0)
			l.schedule(at, pot, dripFalls+far)
		}
	}
}

// dripping is the fluid that comes through a ceiling. What flows does not.
func (l *level) dripping(source pos) block.Liquid {
	if s := l.get(source); l.b.table.Fluid(s).Source {
		return l.b.table.Liquid(s)
	}
	return block.Dry
}

// dropMeets returns the first block in the way of a drop, and how far it is.
func (l *level) dropMeets(from pos, way face) (at pos, far int32, ok bool) {
	for far = 1; far <= dripReach; far++ {
		if at = block.Far(from, way, far); !l.dripsThrough(l.get(at)) {
			return at, far, true
		}
	}
	return at, far, false
}

// dripsThrough reports whether a block leaves room for drops in its middle.
func (l *level) dripsThrough(s state) bool {
	for _, b := range l.b.table.Walls(s) {
		if b.Min.X < 10./16 && b.Max.X > 6./16 && b.Min.Z < 10./16 && b.Max.Z > 6./16 {
			return false
		}
	}
	return l.b.table.Fluid(s).Amount == 0
}

// tickCauldron is when a drop arrives. What it is, and whether it comes at all, shows what is above by now.
func tickCauldron(l *level, p pos, s state) {
	t, k := l.b.table, &l.b.known
	tip, _, ok := l.dropMeets(p, geom.Up)
	hung := l.get(tip)
	if !ok || !l.kind(hung).is(spike) || l.kind(hung).root != k.dripstone || face(t.Get(hung, block.Vertical)) != geom.Down || t.Fluid(hung).Amount > 0 {
		return
	}
	more := l.column(tip, hung, geom.Up, dripReach)
	if more >= dripReach {
		return
	}
	above := block.Far(tip, geom.Up, more+2)
	source, fluid := l.get(above), l.dripping(above)
	wet := fluid == block.Water || source == k.mud && source != block.Air
	next, name := s, "SOUND_DRIP_WATER_INTO_CAULDRON"
	switch {
	case fluid == block.Lava && l.b.is(s, k.cauldron):
		next, name = k.lavaCauldron, "SOUND_DRIP_LAVA_INTO_CAULDRON"
	case !wet:
	case l.b.is(s, k.cauldron):
		next = k.waterCauldron
	case l.b.is(s, k.waterCauldron):
		next = t.With(s, block.Level, min(t.Get(s, block.Level)+1, 3))
	}
	if next != s && l.stir(p, s, next, NaturalFill, nil, nil) {
		l.happen(p, name, 0, 0)
	}
}

// --- copper ---------------------------------------------------------------------------------------------------------

// learnAging reads from the scraping rules of axes how copper gets older: scraping backwards.
func (b *Blocks) learnAging() {
	b.older, b.agedness = make([]registry.ID, len(b.data.Blocks)), make([]uint8, len(b.data.Blocks))
	b.younger, b.waxed = make([]registry.ID, len(b.data.Blocks)), make([]bool, len(b.data.Blocks))
	for i := range b.older {
		b.older[i], b.younger[i] = registry.None, registry.None
	}
	notNew := b.table.NewSet()
	scrape, dewax := b.data.LevelEvents["PARTICLES_SCRAPE"], b.data.LevelEvents["PARTICLES_WAX_OFF"]
	for i := range b.data.Transforms {
		t := &b.data.Transforms[i]
		if t.LevelEvent == dewax && dewax.Number != 0 {
			for _, c := range t.Changes {
				b.waxed[c.From] = true
			}
		}
		if t.LevelEvent == scrape && scrape.Number != 0 {
			for _, c := range t.Changes {
				b.younger[c.From] = b.table.Block(c.To)
				b.older[b.table.Block(c.To)] = c.From
				notNew.Add(c.From)
			}
		}
	}
	for i := range b.older {
		id := registry.ID(i)
		if b.older[id] == registry.None || b.table.In(b.table.Default(id), notNew) {
			continue
		}
		for age := uint8(1); id != registry.None; age++ {
			b.agedness[id] = age
			id = b.older[id]
		}
	}
}

// idleCopper leaves the upper half of a door to the lower one.
func idleCopper(l *level, _ pos, s state) bool {
	return l.b.older[l.b.table.Block(s)] == registry.None || l.kind(s).is(door) && l.b.table.Get(s, block.Half) == block.Upper
}

// randomCopper gets older, slower when much younger copper is near.
func randomCopper(l *level, p pos, s state) {
	id := l.b.table.Block(s)
	if idleCopper(l, p, s) || !l.chance(0.05688889) {
		return
	}
	age := l.b.agedness[id]
	same, more := 0, 0
	const reach = 4
	for x := int32(-reach); x <= reach; x++ {
		for y := int32(-reach); y <= reach; y++ {
			for z := int32(-reach); z <= reach; z++ {
				if max(x, -x)+max(y, -y)+max(z, -z) > reach || x == 0 && y == 0 && z == 0 {
					continue
				}
				switch other := l.b.agedness[l.b.table.Block(l.get(block.Add(p, x, y, z)))]; {
				case other == 0:
				case other < age:
					return
				case other > age:
					more++
				default:
					same++
				}
			}
		}
	}
	share := float32(more+1) / float32(more+same+1)
	factor := float32(1)
	if age == 1 {
		factor = 0.75
	}
	if l.chance(share * share * factor) {
		l.turn(p, s, l.b.table.Copy(s, l.b.table.Default(l.b.older[id])), Forms, p)
	}
}
