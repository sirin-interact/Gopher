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
	b.small, b.large = b.data.ID("minecraft:particle_type", "minecraft:explosion"), b.data.ID("minecraft:particle_type", "minecraft:explosion_emitter")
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

// trees are the features a sapling may become. Those of square need four saplings.
type trees struct{ alone, square []key.Key }

const nine = 9 // of ten oaks are plain ones

var saplings = map[key.Key]trees{
	"oak_sapling":        {alone: append(slices.Repeat([]key.Key{"minecraft:oak"}, nine), "minecraft:fancy_oak")},
	"spruce_sapling":     {alone: []key.Key{"minecraft:spruce"}, square: []key.Key{"minecraft:mega_spruce", "minecraft:mega_pine"}},
	"birch_sapling":      {alone: []key.Key{"minecraft:birch"}},
	"jungle_sapling":     {alone: []key.Key{"minecraft:jungle_tree_no_vine"}, square: []key.Key{"minecraft:mega_jungle_tree"}},
	"acacia_sapling":     {alone: []key.Key{"minecraft:acacia"}},
	"cherry_sapling":     {alone: []key.Key{"minecraft:cherry"}},
	"dark_oak_sapling":   {square: []key.Key{"minecraft:dark_oak"}},
	"pale_oak_sapling":   {square: []key.Key{"minecraft:pale_oak_bonemeal"}},
	"azalea":             {alone: []key.Key{"minecraft:azalea_tree"}},
	"flowering_azalea":   {alone: []key.Key{"minecraft:azalea_tree"}},
	"mangrove_propagule": {alone: []key.Key{"minecraft:mangrove", "minecraft:tall_mangrove"}},
	"poplar_sapling":     {alone: []key.Key{"minecraft:red_poplar", "minecraft:orange_poplar", "minecraft:yellow_poplar"}},
}

// Plants returns the features that saplings, mushrooms and fungi of a version become.
func Plants(d *registry.Data) (list []key.Key) {
	for i := range d.Blocks {
		b := &d.Blocks[i]
		kinds := saplings[key.Key(strings.TrimPrefix(string(b.Key), "minecraft:"))]
		list = append(append(list, kinds.alone...), kinds.square...)
		if f, ok := b.Extra["feature"].(string); ok && b.Class != "BonemealableFeaturePlacerBlock" {
			list = append(list, key.Key(f))
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}

// orientations are the words of crafters and jigsaws: front, then top.
var faceNames = [6]string{geom.Down: "down", geom.Up: "up", geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"}

func (b *Blocks) withOrientation(s state, front, top face) state {
	info := &b.data.Blocks[b.table.Block(s)]
	next, ok := info.With(s, "orientation", faceNames[front]+"_"+faceNames[top])
	if !ok {
		return s
	}
	return next
}

// frontOf returns the front of a crafter.
func (b *Blocks) frontOf(s state) face {
	word, _ := b.data.Blocks[b.table.Block(s)].Value(s, "orientation")
	front, _, _ := strings.Cut(word, "_")
	for f, name := range faceNames {
		if name == front {
			return face(f)
		}
	}
	return geom.North
}
