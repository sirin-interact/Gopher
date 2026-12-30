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
	data := b.EntityData(l, at)
	var e *world.BlockEntity
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		e = c.Entity(at)
	}
	keep := func(components ...key.Key) {
		if e == nil || data == nil {
			return
		}
		for _, name := range components {
			if v, ok := g.kept(e, data, name); ok {
				x = g.Items.With(x, g.Items.ID(componentTypes, name), v)
			}
		}
	}
	switch info.Class {
	case "LightBlock":
		states("level")
	case "TestBlock":
		states("mode")
	case "CopperGolemStatueBlock", "WeatheringCopperGolemStatueBlock":
		states("copper_golem_pose")
		keep(customName)
	case "BeehiveBlock":
		if honey, _ := info.Value(s, "honey_level"); whole && honey != "0" {
			states("honey_level")
		}
	case "BannerBlock", "WallBannerBlock":
		whole = true
	case "DecoratedPotBlock":
		keep("minecraft:pot_decorations")
	}
	if !whole || data == nil || e == nil {
		return x
	}
	rest, _ := data.Compound("components")
	for name := range rest.All() {
		keep(key.Key(name))
	}
	for _, h := range g.homesOf(e.Type) {
		if keep(h.component); h.field == "LootTable" {
			data.Delete("LootTableSeed")
		}
		data.Delete(h.field)
	}
	keep(customName)
	data.Delete("CustomName")
	if allowed, said := data.Bool("allow_op_features"); said && !allowed {
		data.Delete("allow_op_features")
	}
	if forget(data); data.Len() > 0 {
		data.Put("id", string(g.Items.Name(entityTypes, e.Type)))
		x = g.Items.With(x, g.Items.ID(componentTypes, rawData), data)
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
	if b.Entity != nil {
		if bees, ok := g.kept(b.Entity, blocks.SavedEntity(b.Entity), "minecraft:bees"); ok {
			x = g.Items.With(x, g.Items.Types.Bees, bees)
		}
	}
	return x
}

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
