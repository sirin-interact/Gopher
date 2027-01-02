package blocks

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// learnForms finds the blocks that belong together.
func (b *Blocks) learnForms() {
	b.hanging = make([]registry.ID, len(b.data.Items))
	for i := range b.hanging {
		b.hanging[i] = registry.None
	}
	b.candleCakes, b.potted = make([]state, len(b.data.Blocks)), make([]state, len(b.data.Blocks))
	b.snow = b.group("snow")
	b.breath, b.storm = b.data.ID("minecraft:particle_type", "minecraft:gust_emitter_small"), b.data.ID("minecraft:particle_type", "minecraft:gust_emitter_large")
	b.small, b.large = b.data.ID("minecraft:particle_type", "minecraft:explosion"), b.data.ID("minecraft:particle_type", "minecraft:explosion_emitter")
	b.tips = b.table.Class("KelpBlock", "CaveVinesBlock", "TwistingVinesBlock", "WeepingVinesBlock")
	for _, name := range [...]key.Key{"minecraft:convertable_to_mud", "minecraft:convertible_to_mud"} { // the second one since 26.3
		if set, ok := b.table.Tag(name); ok {
			b.soaks = set
		}
	}
	if b.soaks == nil {
		b.soaks = b.table.NewSet()
	}
	b.webs = b.table.Class("WebBlock")
	b.enders = b.table.Class("EnderChestBlock")
	b.unsung = b.table.Class("FlowerPotBlock", "CampfireBlock", "JukeboxBlock", "RespawnAnchorBlock")
	b.learnBeings()
	byClass := map[string]registry.ID{}
	for i := range b.data.Blocks {
		id, info, k := registry.ID(i), &b.data.Blocks[i], &b.kinds[i]
		if _, ok := byClass[info.Class]; !ok {
			byClass[info.Class] = id
		}
		if k.is(onWallForm) && info.Item > 0 && int(info.Item) < len(b.hanging) {
			b.hanging[info.Item] = id
		}
		switch info.Class {
		case "CandleCakeBlock":
			b.candleCakes[b.table.Block(k.into)] = k.base
		case "FlowerPotBlock":
			if k.into == block.Air {
				b.emptyPot = k.base
			} else {
				b.potted[b.table.Block(k.into)] = k.base
			}
		}
	}
	for head, body := range map[string]string{
		"KelpBlock": "KelpPlantBlock", "CaveVinesBlock": "CaveVinesPlantBlock", "TwistingVinesBlock": "TwistingVinesPlantBlock",
		"WeepingVinesBlock": "WeepingVinesPlantBlock", "BambooStalkBlock": "BambooSaplingBlock", "BigDripleafBlock": "BigDripleafStemBlock",
	} {
		x, ok := byClass[head]
		y, both := byClass[body]
		if ok && both {
			b.kinds[x].other, b.kinds[y].other = y, x
		}
	}
	for i, name := range [...]key.Key{"small_amethyst_bud", "medium_amethyst_bud", "large_amethyst_bud", "amethyst_cluster"} {
		b.buds[i], _ = b.table.Find(key.MC(string(name)))
	}
	for _, name := range [...]key.Key{"dandelion", "poppy"} {
		if s, ok := b.table.Find(key.MC(string(name))); ok {
			b.meadow = append(b.meadow, s)
		}
	}
	for i, name := range [...]string{"anvil", "chipped_anvil"} {
		next := [...]string{"chipped_anvil", "damaged_anvil"}[i]
		if s, ok := b.table.Find(key.MC(name)); ok {
			b.kinds[b.table.Block(s)].second, _ = b.table.Find(key.MC(next))
		}
	}
}

func (b *Blocks) learnBeings() {
	b.arrows, b.carts, b.boats = make([]bool, len(b.data.Entities)), make([]bool, len(b.data.Entities)), make([]bool, len(b.data.Entities))
	for i := range b.data.Entities {
		class := b.data.Entities[i].Class
		b.arrows[i] = b.data.Tagged("minecraft:entity_type", "minecraft:arrows", registry.ID(i)) || class == "ThrownTrident"
		b.carts[i] = strings.HasPrefix(class, "Minecart")
		b.boats[i] = b.data.Tagged("minecraft:entity_type", "minecraft:boat", registry.ID(i))
	}
}

// trees are the features a sapling may become. Those of square need four saplings, those of buzzing a flower near.
type trees struct{ alone, square, buzzing []key.Key }

const (
	plainOaks     = 9  // of ten
	tallMangroves = 17 // of twenty
)

func often(n int, name key.Key, rare ...key.Key) []key.Key {
	return append(slices.Repeat([]key.Key{name}, n), rare...)
}

var saplings = map[key.Key]trees{
	"oak_sapling": {
		alone:   often(plainOaks, "minecraft:oak", "minecraft:fancy_oak"),
		buzzing: often(plainOaks, "minecraft:oak_bees_005", "minecraft:fancy_oak_bees_005"),
	},
	"spruce_sapling":     {alone: []key.Key{"minecraft:spruce"}, square: []key.Key{"minecraft:mega_spruce", "minecraft:mega_pine"}},
	"birch_sapling":      {alone: []key.Key{"minecraft:birch"}, buzzing: []key.Key{"minecraft:birch_bees_005"}},
	"jungle_sapling":     {alone: []key.Key{"minecraft:jungle_tree_no_vine"}, square: []key.Key{"minecraft:mega_jungle_tree"}},
	"acacia_sapling":     {alone: []key.Key{"minecraft:acacia"}},
	"cherry_sapling":     {alone: []key.Key{"minecraft:cherry"}, buzzing: []key.Key{"minecraft:cherry_bees_005"}},
	"dark_oak_sapling":   {square: []key.Key{"minecraft:dark_oak"}},
	"pale_oak_sapling":   {square: []key.Key{"minecraft:pale_oak_bonemeal"}},
	"azalea":             {alone: []key.Key{"minecraft:azalea_tree"}},
	"flowering_azalea":   {alone: []key.Key{"minecraft:azalea_tree"}},
	"mangrove_propagule": {alone: append(often(tallMangroves, "minecraft:tall_mangrove"), often(20-tallMangroves, "minecraft:mangrove")...)},
	"poplar_sapling":     {alone: []key.Key{"minecraft:red_poplar", "minecraft:orange_poplar", "minecraft:yellow_poplar"}},
}

// treeRoom is how many blocks above themselves plants need within the world to take bone meal, whatever becomes of them. Mangroves
// and saplings that grow in squares only do not ask.
var treeRoom = map[string]int32{
	"crimson_fungus": 1, "warped_fungus": 1, "oak_sapling": 4, "jungle_sapling": 4, "spruce_sapling": 5, "birch_sapling": 5, "acacia_sapling": 5,
	"azalea": 6, "flowering_azalea": 6, "red_mushroom": 6, "brown_mushroom": 7, "cherry_sapling": 7, "poplar_sapling": 7,
}

// Species are the features of the trees that plugins can grow, in the order of the plugin API. Where versions differ, there are several.
var Species = [...][]key.Key{
	{"oak"}, {"fancy_oak"}, {"spruce"}, {"pine"}, {"birch"}, {"mega_jungle_tree"}, {"jungle_tree_no_vine"}, {"jungle_tree"}, {"jungle_bush"},
	{"huge_red_mushroom"}, {"huge_brown_mushroom"}, {"swamp_oak"}, {"acacia"}, {"dark_oak"}, {"mega_spruce"}, {"mega_pine"},
	{"super_birch_bees_0002", "super_birch_bees_002"}, {"chorus_plant"}, {"crimson_fungus_planted"}, {"warped_fungus_planted"}, {"azalea_tree"},
	{"mangrove"}, {"tall_mangrove"}, {"cherry"}, {"pale_oak_bonemeal"}, {"pale_oak_creaking"}, {"red_poplar"}, {"orange_poplar"}, {"yellow_poplar"},
}

// speciesOf returns the tree of the plugin API that a feature is, with or without bees, or else the first.
func speciesOf(feature key.Key) int {
	name, _, _ := strings.Cut(strings.TrimPrefix(string(feature), "minecraft:"), "_bees_")
	return max(slices.IndexFunc(Species[:], func(names []key.Key) bool { return slices.Contains(names, key.Key(name)) }), 0)
}

// Plants returns the features that saplings, mushrooms and fungi of a version become.
func Plants(d *registry.Data) (list []key.Key) {
	for i := range d.Blocks {
		b := &d.Blocks[i]
		kinds := saplings[key.Key(strings.TrimPrefix(string(b.Key), "minecraft:"))]
		list = slices.Concat(list, kinds.alone, kinds.square, kinds.buzzing)
		if f, ok := b.Extra["feature"].(string); ok && b.Class != "BonemealableFeaturePlacerBlock" {
			list = append(list, key.Key(f))
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}

var faceNames = [6]string{geom.Down: "down", geom.Up: "up", geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"}

// withOrientation turns a crafter or jigsaw.
func (b *Blocks) withOrientation(s state, front, top face) state {
	info := &b.data.Blocks[b.table.Block(s)]
	next, ok := info.With(s, "orientation", faceNames[front]+"_"+faceNames[top])
	if !ok {
		return s
	}
	return next
}
