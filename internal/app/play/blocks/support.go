package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// grounds names what the blocks of a class grow on: a tag, and what stands for it in versions without the tag.
var grounds = map[string][]string{
	"AzaleaBlock":            {"supports_azalea", "#dirt", "@FarmlandBlock", "clay"},
	"BambooSaplingBlock":     {"supports_bamboo", "#bamboo_plantable_on"},
	"BambooStalkBlock":       {"supports_bamboo", "#bamboo_plantable_on"},
	"BigDripleafBlock":       {"supports_big_dripleaf", "#big_dripleaf_placeable"},
	"BigDripleafStemBlock":   {"supports_big_dripleaf", "#big_dripleaf_placeable"},
	"CactusBlock":            {"supports_cactus", "#sand"},
	"CactusFlowerBlock":      {"support_override_cactus_flower", "@CactusBlock/FarmlandBlock"},
	"ChorusFlowerBlock":      {"supports_chorus_flower", "end_stone"},
	"ChorusPlantBlock":       {"supports_chorus_plant", "end_stone"},
	"CocoaBlock":             {"supports_cocoa", "#jungle_logs"},
	"DryVegetationBlock":     {"supports_dry_vegetation", "#dry_vegetation_may_place_on"},
	"MangrovePropaguleBlock": {"supports_mangrove_propagule", "#dirt", "@FarmlandBlock", "clay"},
	"NetherFungusBlock":      {"supports_warped_fungus", "#nylium", "#dirt", "@MyceliumBlock/SoulSandBlock/FarmlandBlock", "soul_soil"},
	"NetherRootsBlock":       {"supports_warped_roots", "#nylium", "#dirt", "@FarmlandBlock", "soul_soil"},
	"NetherSproutsBlock":     {"supports_nether_sprouts", "#nylium", "#dirt", "@FarmlandBlock", "soul_soil"},
	"NetherWartBlock":        {"supports_nether_wart", "@SoulSandBlock"},
	"PitcherCropBlock":       {"supports_crops", "@FarmlandBlock"},
	"SmallDripleafBlock":     {"supports_small_dripleaf", "#small_dripleaf_placeable"},
	"StemBlock":              {"supports_stem_crops", "@FarmlandBlock"},
	"SugarCaneBlock":         {"supports_sugar_cane", "#dirt", "#sand"},
	"WitherRoseBlock":        {"supports_wither_rose", "#dirt", "@FarmlandBlock/SoulSandBlock/NetherrackBlock", "soul_soil"},
}

func init() {
	for class, like := range map[string]string{
		"AttachedStemBlock": "StemBlock", "BeetrootBlock": "PitcherCropBlock", "CarrotBlock": "PitcherCropBlock", "CropBlock": "PitcherCropBlock",
		"PotatoBlock": "PitcherCropBlock", "TorchflowerCropBlock": "PitcherCropBlock", "ShortDryGrassBlock": "DryVegetationBlock",
		"TallDryGrassBlock": "DryVegetationBlock",
	} {
		grounds[class] = grounds[like]
	}
}

func (b *Blocks) learnSupport() {
	usual := b.group("supports_vegetation", "#dirt", "@FarmlandBlock")
	fruit := b.group("supports_stem_fruit", "#dirt", "@FarmlandBlock")
	b.vegetation = usual
	known := map[string]block.Set{}
	for i := range b.kinds {
		k, info := &b.kinds[i], &b.data.Blocks[i]
		k.support, k.soil = usual, fruit
		if own, ok := grounds[info.Class]; ok {
			if known[own[0]] == nil {
				known[own[0]] = b.group(own[0], own[1:]...)
			}
			k.support = known[own[0]]
		}
		for _, name := range [...]string{"supportBlocks", "stemSupportBlocks"} {
			if tag, ok := info.Extra[name].(string); ok && b.data.Knows(blockTags, registryKey(tag)) {
				k.support, _ = b.table.Tag(registryKey(tag))
			}
		}
		if tag, ok := info.Extra["fruitSupportBlocks"].(string); ok && b.data.Knows(blockTags, registryKey(tag)) {
			k.soil, _ = b.table.Tag(registryKey(tag))
		}
	}
}

// onGround is the rule of plants: the block below has to be one of those they grow on.
func onGround(l *level, p pos, s state) bool {
	return l.b.table.In(l.get(block.Next(p, geom.Down)), l.kind(s).support)
}

func onSturdy(l *level, p pos, _ state) bool { return l.holds(p, geom.Down, block.Full) }

func onCenter(l *level, p pos, _ state) bool { return l.holds(p, geom.Down, block.Center) }

func onRigid(l *level, p pos, _ state) bool { return l.holds(p, geom.Down, block.Rigid) }

func onAnything(l *level, p pos, _ state) bool { return !l.air(block.Next(p, geom.Down)) }

func onSolid(l *level, p pos, _ state) bool {
	return l.b.table.Any(l.get(block.Next(p, geom.Down)), registry.Solid)
}

func onSturdyOrCenter(l *level, p pos, _ state) bool {
	return l.holds(p, geom.Down, block.Center) || l.holds(p, geom.Down, block.Rigid)
}

// holds reports whether the neighbour at a side has a face something can hang on.
func (l *level) holds(p pos, side face, h block.Hold) bool {
	return l.firm(block.Next(p, side), block.Opposite(side), h)
}

func (l *level) firm(p pos, f face, h block.Hold) bool {
	s := l.get(p)
	return l.b.table.Sturdy(s, f, h) && !l.gapes(p, s, f)
}

// gapes reports whether a side of an open shulker box holds nothing. Only its back does.
func (l *level) gapes(p pos, s state, f face) bool {
	if !l.kind(s).is(shulkerBox) || f == block.Opposite(l.b.table.Facing(s)) {
		return false
	}
	d := l.peek(p)
	return d != nil && d.viewers > 0
}

// clings reports whether vines and lichen find a hold at a side. Leaves hold them, but nothing else.
func (l *level) clings(p pos, side face) bool {
	at, f := block.Next(p, side), block.Opposite(side)
	s := l.get(at)
	return l.lets(s, f) && !l.gapes(at, s, f)
}

// lets reports whether vines and lichen hold on to a face of s.
func (l *level) lets(s state, f face) bool {
	return l.b.table.Sturdy(s, f, block.Full) || l.b.table.Hides(l.b.table.Info(s).Collision, f, &block.Side)
}

// onWall is for blocks that hang on the block behind them.
func onWall(l *level, p pos, s state) bool {
	return l.holds(p, block.Opposite(l.b.table.Facing(s)), block.Full)
}

// behind returns the side at the back of a block.
func behind(l *level, s state) face { return block.Opposite(l.b.table.Facing(s)) }

func ahead(l *level, s state) face { return l.b.table.Facing(s) }

func onSolidWall(l *level, p pos, s state) bool {
	return l.b.table.Any(l.get(block.Next(p, block.Opposite(l.b.table.Facing(s)))), registry.Solid)
}

func onMount(l *level, p pos, s state) bool { return l.holds(p, l.mount(s), block.Full) }

// mount returns the side a button, lever or grindstone is fixed at.
func (l *level) mount(s state) face {
	switch l.b.table.Get(s, block.Mount) {
	case block.OnFloor:
		return geom.Down
	case block.OnCeiling:
		return geom.Up
	}
	return block.Opposite(l.b.table.Facing(s))
}

func underHold(l *level, p pos, _ state) bool { return l.holds(p, geom.Up, block.Center) }

func underSturdy(l *level, p pos, _ state) bool { return l.holds(p, geom.Up, block.Full) }

func hangsLantern(l *level, p pos, s state) bool {
	return l.holds(p, lanternSide(l, s), block.Center)
}

func lanternSide(l *level, s state) face {
	if l.b.table.Is(s, block.Hanging) {
		return geom.Up
	}
	return geom.Down
}

func holdsBell(l *level, p pos, s state) bool {
	t := l.b.table
	switch t.Get(s, block.Attachment) {
	case block.BellFloor:
		return l.holds(p, geom.Down, block.Full)
	case block.BellCeiling:
		return l.holds(p, geom.Up, block.Center)
	}
	return l.holds(p, t.Facing(s), block.Full)
}

// bellSide returns the side a bell hangs at. One between two walls has none.
func bellSide(l *level, s state) face {
	switch l.b.table.Get(s, block.Attachment) {
	case block.BellFloor:
		return geom.Down
	case block.BellCeiling:
		return geom.Up
	case block.BellWall:
		return l.b.table.Facing(s)
	}
	return noFace
}

// tallGrows is the rule of plants two blocks high.
func tallGrows(l *level, p pos, s state) bool {
	if l.b.table.Get(s, block.Half) == block.Lower {
		return onGround(l, p, s)
	}
	return l.isLowerOf(block.Next(p, geom.Down), s)
}

func (l *level) isLowerOf(p pos, s state) bool {
	below := l.get(p)
	return l.kind(below) == l.kind(s) && l.b.table.Get(below, block.Half) == block.Lower
}

func cropGrows(l *level, p pos, s state) bool { return l.rawLight(p) >= 8 && onGround(l, p, s) }

func pitcherGrows(l *level, p pos, s state) bool {
	if l.b.table.Get(s, block.Half) == block.Upper {
		return l.isLowerOf(block.Next(p, geom.Down), s)
	}
	return cropGrows(l, p, s)
}

const mushroomsInLight = 779 // since this protocol mushrooms stay in any light, on all that holds a torch

func mushroomGrows(l *level, p pos, s state) bool {
	if l.b.data.Version.Protocol >= mushroomsInLight {
		return onCenter(l, p, s)
	}
	t := l.b.table
	below := l.get(block.Next(p, geom.Down))
	return t.In(below, l.b.tags.ShadyMushrooms) || l.rawLight(p) < 13 && t.Any(below, registry.SolidRender)
}

// mushroomSpreads is stricter than mushroomGrows: new mushrooms need the dark in every version.
func mushroomSpreads(l *level, p pos, s state) bool {
	return mushroomGrows(l, p, s) && (l.rawLight(p) < 13 || l.b.table.In(l.get(block.Next(p, geom.Down)), l.b.tags.ShadyMushrooms))
}

func cactusStands(l *level, p pos, s state) bool {
	t := l.b.table
	for _, side := range block.Sides {
		beside := l.get(block.Next(p, side))
		if t.Any(beside, registry.Solid) || t.Liquid(beside) == block.Lava {
			return false
		}
	}
	below := l.get(block.Next(p, geom.Down))
	return (l.kind(below) == l.kind(s) || t.In(below, l.kind(s).support)) && !t.Any(l.get(block.Next(p, geom.Up)), registry.Liquid)
}

func cactusFlowerStands(l *level, p pos, s state) bool {
	below := l.get(block.Next(p, geom.Down))
	return l.b.table.In(below, l.kind(s).support) || l.b.table.Sturdy(below, geom.Up, block.Center)
}

func caneStands(l *level, p pos, s state) bool {
	t := l.b.table
	under := block.Next(p, geom.Down)
	below := l.get(under)
	if l.kind(below) == l.kind(s) {
		return true
	}
	if !t.In(below, l.kind(s).support) {
		return false
	}
	for _, side := range block.Sides {
		beside := l.get(block.Next(under, side))
		if l.inFluid(beside, l.b.caneFluids) || t.In(beside, l.b.tags.BesideCane) {
			return true
		}
	}
	return false
}

func lilyStands(l *level, p pos, s state) bool {
	t := l.b.table
	below := l.get(block.Next(p, geom.Down))
	return (t.Fluid(below).Source && t.Liquid(below) == block.Water || t.In(below, l.b.tags.HoldsLily)) && t.Fluid(l.get(p)).Amount == 0
}

func spawnStands(l *level, p pos, _ state) bool {
	t := l.b.table
	below := l.get(block.Next(p, geom.Down))
	return (t.Fluid(below).Source && l.inFluid(below, l.b.spawnFluids) || t.In(below, l.b.tags.HoldsSpawn)) && t.Fluid(l.get(p)).Amount == 0
}

func underwaterGrows(l *level, p pos, s state) bool {
	below := l.get(block.Next(p, geom.Down))
	return l.b.table.Sturdy(below, geom.Up, block.Full) && !l.b.table.In(below, l.b.tags.NoSeagrass)
}

func tallUnderwaterGrows(l *level, p pos, s state) bool {
	if l.b.table.Get(s, block.Half) == block.Upper {
		return l.isLowerOf(block.Next(p, geom.Down), s)
	}
	return underwaterGrows(l, p, s) && l.b.table.Fluid(l.get(p)).Amount == 8
}

// root returns the side that a vine or kelp grows from.
func root(l *level, s state) face { return block.Opposite(l.kind(s).grows) }

// vineStands is the rule of plants that grow in one direction with a head and a body.
func vineStands(l *level, p pos, s state) bool {
	k := l.kind(s)
	from := block.Opposite(k.grows)
	behind := l.get(block.Next(p, from))
	if k.is(submerged) && l.b.table.In(behind, l.b.tags.NoKelp) {
		return false
	}
	return l.sameVine(behind, s) || l.holds(p, from, block.Full)
}

func (l *level) sameVine(a, b state) bool {
	x, y := l.kind(a), l.kind(b)
	return x == y || x.other == y.id && y.other == x.id
}

func cocoaHangs(l *level, p pos, s state) bool {
	return l.b.table.In(l.get(block.Next(p, l.b.table.Facing(s))), l.kind(s).support)
}

func snowLies(l *level, p pos, _ state) bool {
	t, under := l.b.table, block.Next(p, geom.Down)
	below := l.get(under)
	if l.gapes(under, below, geom.Up) && t.Facing(below) != geom.Up { // a lid that goes up carries it
		return false
	}
	return bearsSnow(t, below, l.b.tags.NoSnow, l.b.tags.SnowAnyway) || l.kind(below).is(snowLayer) && t.Get(below, block.Layers) == 8
}

// bearsSnow also is true for leaves, which hold nothing else.
func bearsSnow(t *block.Table, below state, never, always block.Set) bool {
	return !t.In(below, never) && (t.In(below, always) || t.Sturdy(below, geom.Up, block.Full) || t.Any(below, registry.FullCollision))
}

func fireBurns(l *level, p pos, _ state) bool {
	return l.holds(p, geom.Down, block.Full) || l.feedsFire(p)
}

func (l *level) feedsFire(p pos) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if l.b.burns(l.get(block.Next(p, side))) {
			return true
		}
	}
	return false
}

func soulFireBurns(l *level, p pos, _ state) bool {
	return l.b.table.In(l.get(block.Next(p, geom.Down)), l.b.tags.SoulBase)
}

func doorStands(l *level, p pos, s state) bool {
	if l.b.table.Get(s, block.Half) == block.Lower {
		return l.holds(p, geom.Down, block.Full)
	}
	return l.completes(s, l.get(block.Next(p, geom.Down)))
}

func pistonHeadStands(l *level, p pos, s state) bool {
	t := l.b.table
	base := l.get(block.Next(p, block.Opposite(t.Facing(s))))
	return l.fitsBase(s, base) || l.kind(base).is(movingPiston) && t.Facing(base) == t.Facing(s)
}

func scaffoldStands(l *level, p pos, s state) bool { return l.distanceToFoot(p, s) < scaffoldReach }

func (l *level) distanceToFoot(p pos, s state) int {
	if j := l.surveyed(p, s, checkScaffold); j != nil {
		return int(j.value)
	}
	return l.scaffoldDistance(p)
}

const scaffoldReach = 7

// scaffoldDistance returns how far a scaffolding at p would be from its next foot.
func (l *level) scaffoldDistance(p pos) int {
	t := l.b.table
	under := l.get(block.Next(p, geom.Down))
	distance := scaffoldReach
	if l.kind(under).is(scaffold) {
		distance = t.Get(under, block.Distance)
	} else if t.Sturdy(under, geom.Up, block.Full) {
		return 0
	}
	for _, side := range block.Sides {
		if beside := l.get(block.Next(p, side)); l.kind(beside).is(scaffold) {
			if distance = min(distance, t.Get(beside, block.Distance)+1); distance == 1 {
				break
			}
		}
	}
	return distance
}

func dripleafStands(l *level, p pos, s state) bool {
	below := l.get(block.Next(p, geom.Down))
	return l.kind(below).is(dripleaf|dripleafStem) || l.b.table.In(below, l.kind(s).support)
}

func dripleafStemStands(l *level, p pos, s state) bool {
	return dripleafStands(l, p, s) && l.kind(l.get(block.Next(p, geom.Up))).is(dripleaf|dripleafStem)
}

func smallDripleafStands(l *level, p pos, s state) bool {
	t := l.b.table
	under := block.Next(p, geom.Down)
	if t.Get(s, block.Half) == block.Upper {
		return l.isLowerOf(under, s)
	}
	below := l.get(under)
	return t.In(below, l.kind(s).support) || l.b.table.Fluid(l.get(p)).Source && t.Liquid(l.get(p)) == block.Water && t.In(below, l.b.vegetation)
}

func chorusFlowerStands(l *level, p pos, s state) bool {
	t, k := l.b.table, l.kind(s)
	below := l.get(block.Next(p, geom.Down))
	if l.kind(below).is(chorus) || t.In(below, k.support) {
		return true
	}
	if !t.Any(below, registry.Air) {
		return false
	}
	stem := false
	for _, side := range block.Sides {
		switch beside := l.get(block.Next(p, side)); {
		case l.kind(beside).is(chorus):
			if stem {
				return false
			}
			stem = true
		case !t.Any(beside, registry.Air):
			return false
		}
	}
	return stem
}

func chorusPlantStands(l *level, p pos, s state) bool {
	t, k := l.b.table, l.kind(s)
	under := block.Next(p, geom.Down)
	below := l.get(under)
	enclosed := !l.air(block.Next(p, geom.Up)) && !t.Any(below, registry.Air)
	for _, side := range block.Sides {
		at := block.Next(p, side)
		if !l.kind(l.get(at)).is(chorus) {
			continue
		}
		if enclosed {
			return false
		}
		if root := l.get(block.Next(at, geom.Down)); l.kind(root).is(chorus) || t.In(root, k.support) {
			return true
		}
	}
	return l.kind(below).is(chorus) || t.In(below, k.support)
}

func mossHangs(l *level, p pos, s state) bool {
	up := l.get(block.Next(p, geom.Up))
	return l.kind(up) == l.kind(s) || l.b.table.In(up, l.b.tags.Leaves) || l.b.table.Sturdy(up, geom.Down, block.Full)
}

func propaguleStands(l *level, p pos, s state) bool {
	if l.b.table.Is(s, block.Hanging) {
		return l.b.table.In(l.get(block.Next(p, geom.Up)), l.b.tags.HoldsPropagule)
	}
	return onGround(l, p, s)
}

// facesHold is the rule of lichen and the like: every covered face needs its hold, and there has to be one.
func facesHold(l *level, p pos, s state) bool {
	any := false
	for side := geom.Down; side <= geom.East; side++ {
		if l.b.table.Is(s, block.SideProperty(side)) {
			if !l.clings(p, side) {
				return false
			}
			any = true
		}
	}
	return any
}

func spikeStands(l *level, p pos, s state) bool {
	t := l.b.table
	way := face(t.Get(s, block.Vertical))
	behind := l.get(block.Next(p, block.Opposite(way)))
	return l.holds(p, block.Opposite(way), block.Full) || l.kind(behind).is(spike) && face(t.Get(behind, block.Vertical)) == way
}

func farmlandStands(l *level, p pos, _ state) bool {
	up := l.get(block.Next(p, geom.Up))
	return !l.b.table.Any(up, registry.Solid) || l.kind(up).is(gate|movingPiston)
}

func registryKey(tag string) key.Key { return key.Key(strings.TrimPrefix(tag, "#")) }
