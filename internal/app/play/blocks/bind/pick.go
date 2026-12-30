package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// stems are blocks without an item of their own, which grow on the plant whose item stands for them.
var stems = map[string]key.Key{
	"TallSeagrassBlock": "minecraft:seagrass", "KelpPlantBlock": "minecraft:kelp", "BambooSaplingBlock": "minecraft:bamboo", "CandleCakeBlock": "minecraft:cake",
	"CaveVinesPlantBlock": "minecraft:glow_berries", "WeepingVinesPlantBlock": "minecraft:weeping_vines", "TwistingVinesPlantBlock": "minecraft:twisting_vines",
}

// Pick returns the item that stands for the block at a place, or nothing. whole adds everything that the block entity knows.
func (g *Goods) Pick(b *blocks.Blocks, l *tick.Level, at geom.BlockPos, whole bool) item.Stack {
	s, ok := l.Blocks.Get(at)
	if !ok {
		return item.Stack{}
	}
	info := &g.table.Data.Blocks[g.table.Block(s)]
	x := g.Items.Clean(item.Stack{Item: g.itemFor(info, s), Count: 1})
	if x.Empty() {
		return x
	}
	states := func(name string) {
		if v, ok := info.Value(s, name); ok {
			x = g.Items.With(x, g.Items.Types.BlockState, nbt.NewCompound().Put(name, v))
		}
	}
	types := &g.Items.Types
	data := b.EntityData(l, at)
	var e *world.BlockEntity
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		e = c.Entity(at)
	}
	keep := func(list ...registry.ID) {
		for _, t := range list {
			if v, ok := g.kept(e, t); ok {
				x = g.Items.With(x, t, v)
			}
		}
	}
	switch info.Class {
	case "LightBlock":
		states("level")
	case "TestBlock":
		states("mode")
	case "BeehiveBlock":
		if whole {
			states("honey_level")
		}
	case "BannerBlock", "WallBannerBlock":
		keep(types.BannerPatterns, types.CustomName, g.Items.ID(componentTypes, "minecraft:item_name"), g.Items.ID(componentTypes, "minecraft:rarity"))
	case "DecoratedPotBlock":
		keep(types.PotDecorations)
	}
	if !whole || data == nil || e == nil {
		return x
	}
	keep(types.Container, types.CustomName, types.BannerPatterns, types.PotDecorations, types.Bees, g.Items.ID(componentTypes, "minecraft:profile"), g.Items.ID(componentTypes, "minecraft:note_block_sound"))
	if table, ok := data.String("LootTable"); ok {
		loot := nbt.NewCompound().Put("loot_table", table)
		if seed, _ := data.Int64("LootTableSeed"); seed != 0 {
			loot.Put("seed", seed)
		}
		x = g.Items.With(x, types.ContainerLoot, loot)
	}
	if rest, ok := data.Compound("components"); ok {
		if with, err := g.Items.WithSaved(x, rest); err == nil {
			x = with
		}
	}
	for _, name := range [...]string{"id", "x", "y", "z", "keepPacked", "components", "Items", blockName, headName, "note_block_sound", "patterns", "sherds", "bees", "profile", "LootTable", "LootTableSeed"} {
		data.Delete(name)
	}
	if data.Len() > 0 {
		data.Put("id", string(g.Items.Name("minecraft:block_entity_type", e.Type)))
		x = g.Items.With(x, g.Items.ID(componentTypes, "minecraft:block_entity_data"), data)
	}
	return x
}

// Entire returns a hive as an item with its bees and its honey.
func (g *Goods) Entire(b *blocks.Broken) item.Stack {
	info := &g.table.Data.Blocks[g.table.Block(b.State)]
	x := g.Items.Clean(item.Stack{Item: g.itemFor(info, b.State), Count: 1})
	if honey, ok := info.Value(b.State, "honey_level"); ok {
		x = g.Items.With(x, g.Items.Types.BlockState, nbt.NewCompound().Put("honey_level", honey))
	}
	if bees, ok := g.kept(b.Entity, g.Items.Types.Bees); ok {
		x = g.Items.With(x, g.Items.Types.Bees, bees)
	}
	return x
}

const componentTypes = "minecraft:data_component_type"

func (g *Goods) itemFor(info *registry.Block, s registry.State) registry.ID {
	if info.Item > 0 {
		return info.Item
	}
	if name, ok := stems[info.Class]; ok {
		return g.Items.Item(name)
	}
	switch info.Class {
	case "FlowerPotBlock":
		if plant, ok := info.Extra["potted"].(string); ok {
			if of, ok := g.table.Find(key.Key(plant)); ok {
				return g.table.Data.Blocks[g.table.Block(of)].Item
			}
		}
	case "AttachedStemBlock":
		if seed, ok := info.Extra["seed"].(string); ok {
			return g.Items.Item(key.Key(seed))
		}
	case "PistonHeadBlock":
		if kind, _ := info.Value(s, "type"); kind == "sticky" {
			return g.Items.Item("minecraft:sticky_piston")
		}
		return g.Items.Item("minecraft:piston")
	}
	return registry.None
}
